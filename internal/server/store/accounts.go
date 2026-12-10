package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/roketag33/syncsave/internal/protocol"
)

// TrialDays is the length of the trial of a new Player (E07-REQ-03). The end
// of the trial is computed from trial_started_at, never stored.
const TrialDays = 14

// pairingRetention is how long an expired pairing row is kept before
// CreatePairing deletes it (AD-18).
const pairingRetention = 24 * time.Hour

// Errors of the accounts, pairing and Devices store.
var (
	// ErrPairingCodeTaken: another pairing row holds the same code digest;
	// the caller draws another code.
	ErrPairingCodeTaken = errors.New("store: pairing code already in use")
	// ErrPairingNotFound: no pairing row has this code or wait token digest.
	ErrPairingNotFound = errors.New("store: pairing not found")
	// ErrPairingUsed: the code was already approved (ApprovePairing), or the
	// device token was already collected (CollectPairing).
	ErrPairingUsed = errors.New("store: pairing already used")
	// ErrPairingExpired: the code is past its expiry, by the Service clock.
	ErrPairingExpired = errors.New("store: pairing expired")
	// ErrDeviceNotFound: no Device of this id for the Player.
	ErrDeviceNotFound = errors.New("store: device not found for this player")
	// ErrCurrentDevice: a Device cannot remove itself.
	ErrCurrentDevice = errors.New("store: the device of the token cannot remove itself")
)

// NewAccount is the first Device of a new Player. TokenSHA256 is the digest
// of its device token: the store never sees the token itself.
type NewAccount struct {
	Name        string
	Type        string
	TokenSHA256 []byte
}

// Account is a created account: its first Device and the start of the trial
// of its Player, by the Service clock.
type Account struct {
	Device         Device
	TrialStartedAt time.Time
}

// CreateAccount records a new Player in trial from now, by the Service clock
// (INV-16), and its first Device, whose last activity is now (E07-REQ-01,
// E07-REQ-02). An empty type is "pc".
func (s *Store) CreateAccount(ctx context.Context, in NewAccount) (Account, error) {
	if len(in.TokenSHA256) != 32 {
		return Account{}, errors.New("store: token digest must be 32 bytes")
	}
	playerID, err := uuid.NewV7()
	if err != nil {
		return Account{}, err
	}
	deviceID, err := uuid.NewV7()
	if err != nil {
		return Account{}, err
	}
	typ := in.Type
	if typ == "" {
		typ = protocol.DeviceTypePC
	}
	now := s.now().UTC()
	acc := Account{Device: Device{ID: deviceID.String(), PlayerID: playerID.String(), Name: in.Name, Type: typ}}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			`INSERT INTO players (id, created_at, trial_started_at) VALUES ($1, $2, $2) RETURNING trial_started_at`,
			acc.Device.PlayerID, now,
		).Scan(&acc.TrialStartedAt); err != nil {
			return fmt.Errorf("insert player: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (id, player_id, name, token_sha256, created_at, type, last_seen_at)
			VALUES ($1, $2, $3, $4, $5, $6, $5)`,
			acc.Device.ID, acc.Device.PlayerID, acc.Device.Name, in.TokenSHA256, now, typ,
		); err != nil {
			return fmt.Errorf("insert device: %w", err)
		}
		return nil
	})
	if err != nil {
		return Account{}, err
	}
	acc.TrialStartedAt = acc.TrialStartedAt.UTC()
	return acc, nil
}

// NewPairing is a pairing code asked by a Device that wants to join an
// account. CodeSHA256 and WaitSHA256 are the digests of the code and of the
// wait token: the store never sees them (E07-REQ-13).
type NewPairing struct {
	CodeSHA256 []byte
	WaitSHA256 []byte
	Name       string
	Type       string
	// TTL is the validity of the code from now, by the Service clock.
	TTL time.Duration
}

// Pairing is a recorded pairing code.
type Pairing struct {
	ID        string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// CreatePairing records a pairing code valid for in.TTL from now, by the
// Service clock. It first deletes the pairing rows expired for more than a
// day. A code digest already held by another row answers
// ErrPairingCodeTaken: the caller draws another code.
func (s *Store) CreatePairing(ctx context.Context, in NewPairing) (Pairing, error) {
	if len(in.CodeSHA256) != 32 || len(in.WaitSHA256) != 32 {
		return Pairing{}, errors.New("store: code and wait token digests must be 32 bytes")
	}
	if in.TTL <= 0 {
		return Pairing{}, errors.New("store: the pairing TTL must be positive")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Pairing{}, err
	}
	typ := in.Type
	if typ == "" {
		typ = protocol.DeviceTypePC
	}
	now := s.now().UTC()
	p := Pairing{ID: id.String()}
	taken := false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		taken = false
		if _, err := tx.Exec(ctx, `DELETE FROM pairing_codes WHERE expires_at < $1`, now.Add(-pairingRetention)); err != nil {
			return fmt.Errorf("delete expired pairings: %w", err)
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO pairing_codes (id, code_sha256, wait_sha256, device_name, device_type, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (code_sha256) DO NOTHING
			RETURNING created_at, expires_at`,
			p.ID, in.CodeSHA256, in.WaitSHA256, in.Name, typ, now, now.Add(in.TTL),
		).Scan(&p.CreatedAt, &p.ExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			taken = true
			return nil
		}
		if err != nil {
			return fmt.Errorf("insert pairing: %w", err)
		}
		return nil
	})
	if err != nil {
		return Pairing{}, err
	}
	if taken {
		return Pairing{}, ErrPairingCodeTaken
	}
	p.CreatedAt, p.ExpiresAt = p.CreatedAt.UTC(), p.ExpiresAt.UTC()
	return p, nil
}

// PairingInfo is the Device that will join, as the approving Device sees it.
type PairingInfo struct {
	DeviceName string
	DeviceType string
}

// ApprovePairing approves the pairing code of this digest for the Player of
// approver (E07-REQ-06). An unknown code answers ErrPairingNotFound, a code
// already approved ErrPairingUsed (E07-REQ-08), a code past its expiry by the
// Service clock ErrPairingExpired (E07-REQ-09). A code with less than
// minLeft of validity left answers ErrPairingExpired too: an approval the
// joining Device could not collect before the expiry would never be
// handed over. No Device is created here: only CollectPairing creates it.
func (s *Store) ApprovePairing(ctx context.Context, codeSHA256 []byte, approver Device, minLeft time.Duration) (PairingInfo, error) {
	now := s.now().UTC()
	var info PairingInfo
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id string
		var expires time.Time
		var approved *time.Time
		err := tx.QueryRow(ctx, `
			SELECT id::text, device_name, device_type, expires_at, approved_at FROM pairing_codes
			WHERE code_sha256 = $1
			FOR UPDATE`, codeSHA256,
		).Scan(&id, &info.DeviceName, &info.DeviceType, &expires, &approved)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrPairingNotFound
		case err != nil:
			return fmt.Errorf("find pairing: %w", err)
		case approved != nil:
			return ErrPairingUsed
		case expires.Sub(now) < minLeft, now.After(expires):
			return ErrPairingExpired
		}
		tag, err := tx.Exec(ctx, `
			UPDATE pairing_codes SET player_id = $2, approved_by_device_id = $3, approved_at = $4
			WHERE id = $1 AND approved_at IS NULL`,
			id, approver.PlayerID, approver.ID, now)
		if err != nil {
			return fmt.Errorf("approve pairing: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errors.New("store: pending pairing matched no row")
		}
		return nil
	})
	if err != nil {
		return PairingInfo{}, err
	}
	return info, nil
}

// Collected is the answer of CollectPairing: Approved is false while no
// linked Device approved the code; then Device is the new Device.
type Collected struct {
	Approved bool
	Device   Device
}

// CollectPairing hands over the device token of the joining Device once
// (E07-REQ-07). An unknown wait token answers ErrPairingNotFound, a token
// already collected ErrPairingUsed, a code past its expiry ErrPairingExpired
// even when it was approved: the Device is then never created and the
// token, never handed over, expires with the code. A code not approved yet
// answers Approved false and writes nothing. Otherwise the Device is created
// for the Player of the approval, with the name and type of the request and
// the digest of the token drawn by the caller, its creation and last
// activity now, by the Service clock.
func (s *Store) CollectPairing(ctx context.Context, waitSHA256, tokenSHA256 []byte) (Collected, error) {
	if len(tokenSHA256) != 32 {
		return Collected{}, errors.New("store: token digest must be 32 bytes")
	}
	deviceID, err := uuid.NewV7()
	if err != nil {
		return Collected{}, err
	}
	now := s.now().UTC()
	var out Collected
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		out = Collected{}
		var id, name, typ string
		var expires time.Time
		var playerID *string
		var delivered *time.Time
		err := tx.QueryRow(ctx, `
			SELECT id::text, device_name, device_type, expires_at, player_id::text, delivered_at FROM pairing_codes
			WHERE wait_sha256 = $1
			FOR UPDATE`, waitSHA256,
		).Scan(&id, &name, &typ, &expires, &playerID, &delivered)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrPairingNotFound
		case err != nil:
			return fmt.Errorf("find pairing: %w", err)
		case delivered != nil:
			return ErrPairingUsed
		case now.After(expires):
			return ErrPairingExpired
		case playerID == nil:
			return nil
		}
		dev := Device{ID: deviceID.String(), PlayerID: *playerID, Name: name, Type: typ}
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (id, player_id, name, token_sha256, created_at, type, last_seen_at)
			VALUES ($1, $2, $3, $4, $5, $6, $5)`,
			dev.ID, dev.PlayerID, dev.Name, tokenSHA256, now, dev.Type,
		); err != nil {
			return fmt.Errorf("insert device: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE pairing_codes SET device_id = $2, delivered_at = $3
			WHERE id = $1 AND delivered_at IS NULL`,
			id, dev.ID, now)
		if err != nil {
			return fmt.Errorf("deliver pairing: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errors.New("store: undelivered pairing matched no row")
		}
		out = Collected{Approved: true, Device: dev}
		return nil
	})
	if err != nil {
		return Collected{}, err
	}
	return out, nil
}

// DeviceDetails is a Device of a Player as GET /v1/devices lists it. Dates
// are the Service clock, in UTC; LastSeenAt is nil when the Device never
// called the Service, RemovedAt nil while the Device is active.
type DeviceDetails struct {
	Device
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RemovedAt  *time.Time
}

const deviceDetailsColumns = `id::text, player_id::text, name, type, created_at, last_seen_at, removed_at`

func scanDeviceDetails(row pgx.Row) (DeviceDetails, error) {
	var d DeviceDetails
	err := row.Scan(&d.ID, &d.PlayerID, &d.Name, &d.Type, &d.CreatedAt, &d.LastSeenAt, &d.RemovedAt)
	d.CreatedAt = d.CreatedAt.UTC()
	if d.LastSeenAt != nil {
		t := d.LastSeenAt.UTC()
		d.LastSeenAt = &t
	}
	if d.RemovedAt != nil {
		t := d.RemovedAt.UTC()
		d.RemovedAt = &t
	}
	return d, err
}

// Devices returns every Device of the Player, removed ones included,
// ordered by creation then id (E07-REQ-15). The web sessions (type web,
// story 7.3) are not listed: they are no Device of the player. Never nil.
func (s *Store) Devices(ctx context.Context, playerID string) ([]DeviceDetails, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+deviceDetailsColumns+` FROM devices
		WHERE player_id = $1 AND type <> 'web'
		ORDER BY created_at, id`, playerID)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	devices, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeviceDetails, error) {
		return scanDeviceDetails(r)
	})
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	if devices == nil {
		devices = []DeviceDetails{}
	}
	return devices, nil
}

// RenameDevice gives a Device of the Player a new name (E07-REQ-16). The
// Versions of the Device then carry the new name, in the Saves and in the
// history. A removed Device may be renamed: its name stays the origin of
// its Versions. A Device of another Player, unknown, or a malformed id
// answers ErrDeviceNotFound.
func (s *Store) RenameDevice(ctx context.Context, playerID, deviceID, name string) (DeviceDetails, error) {
	parsed, err := uuid.Parse(deviceID)
	if err != nil {
		return DeviceDetails{}, ErrDeviceNotFound
	}
	d, err := scanDeviceDetails(s.pool.QueryRow(ctx, `
		UPDATE devices SET name = $3
		WHERE id = $1 AND player_id = $2
		RETURNING `+deviceDetailsColumns,
		parsed.String(), playerID, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return DeviceDetails{}, ErrDeviceNotFound
	}
	if err != nil {
		return DeviceDetails{}, fmt.Errorf("rename device: %w", err)
	}
	return d, nil
}

// RemoveDevice removes a Device of the Player (E07-REQ-17): its token is
// refused from now on, while its row and token digest stay, since its
// Versions name it (E07-REQ-18). Removing a removed Device changes nothing
// and returns it. The Device of the token (currentDeviceID) cannot remove
// itself: ErrCurrentDevice. A Device of another Player, unknown, or a
// malformed id answers ErrDeviceNotFound. The web sessions opened by the
// access links of the Device are closed with it, but the current one: a
// session opened from a lost Device does not outlive its removal.
func (s *Store) RemoveDevice(ctx context.Context, playerID, deviceID, currentDeviceID string) (DeviceDetails, error) {
	parsed, err := uuid.Parse(deviceID)
	if err != nil {
		return DeviceDetails{}, ErrDeviceNotFound
	}
	var currentArg *string
	if current, err := uuid.Parse(currentDeviceID); err == nil {
		if current == parsed {
			return DeviceDetails{}, ErrCurrentDevice
		}
		c := current.String()
		currentArg = &c
	}
	now := s.now().UTC()
	var out DeviceDetails
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE devices SET removed_at = $3
			WHERE id = $1 AND player_id = $2 AND removed_at IS NULL`,
			parsed.String(), playerID, now); err != nil {
			return fmt.Errorf("remove device: %w", err)
		}
		// The web sessions its access links opened close with it (story
		// 7.3), but the session asking, which removes the Device itself.
		if _, err := tx.Exec(ctx, `
			UPDATE devices SET removed_at = $3
			WHERE issuer_device_id = $1 AND player_id = $2 AND type = 'web'
			  AND removed_at IS NULL AND ($4::uuid IS NULL OR id <> $4::uuid)`,
			parsed.String(), playerID, now, currentArg); err != nil {
			return fmt.Errorf("close web sessions of the device: %w", err)
		}
		d, err := scanDeviceDetails(tx.QueryRow(ctx, `
			SELECT `+deviceDetailsColumns+` FROM devices
			WHERE id = $1 AND player_id = $2`,
			parsed.String(), playerID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrDeviceNotFound
		}
		if err != nil {
			return fmt.Errorf("find device: %w", err)
		}
		out = d
		return nil
	})
	if err != nil {
		return DeviceDetails{}, err
	}
	return out, nil
}
