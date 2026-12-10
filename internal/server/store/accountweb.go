package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
)

// The web account space and the licence key (story 7.3, AD-14). A web
// session is a row of devices of type web, named "web", whose token digest
// is the digest of the session token; it holds no seat (Entitlement) and is
// not listed by Devices. Its age is read from its created_at, by the Service
// clock (INV-16). The Service keeps only the digests of the access links,
// of the session tokens and of the licence keys.

const (
	// AccountLinkTTL is the validity of an access link to the web account
	// space, by the Service clock (E07-REQ-61).
	AccountLinkTTL = 10 * time.Minute
	// WebSessionTTL is the longest life of a web session, by the Service
	// clock (E07-REQ-64).
	WebSessionTTL = 24 * time.Hour
	// WebDeviceName names every web session.
	WebDeviceName = "web"
	// MaxWebSessions is the number of web sessions of a Player open at
	// once: opening one more closes the oldest.
	MaxWebSessions = 10
	// accountLinkRetention is how long an expired access link is kept
	// before CreateAccountLink deletes it.
	accountLinkRetention = 24 * time.Hour
)

// Errors of the web account space and of the licence key.
var (
	// ErrAccountLinkInvalid: the access link is unknown, already used,
	// expired by the Service clock, or its issuing Device was removed.
	ErrAccountLinkInvalid = errors.New("store: access link unknown, used or expired")
	// ErrLicenceKeyUnknown: no licence nor preorder has this key, or its
	// only purchase was refunded before it was attached (E07-REQ-74).
	ErrLicenceKeyUnknown = errors.New("store: unknown licence key")
	// ErrLicenceKeyOtherAccount: the key is attached to another account
	// (E07-REQ-72).
	ErrLicenceKeyOtherAccount = errors.New("store: licence key attached to another account")
	// ErrLicenceKeyNotAttached: the key is usable but attached to no
	// account; a browser without a session cannot open a session with it.
	ErrLicenceKeyNotAttached = errors.New("store: licence key attached to no account")
	// ErrAccountCreationRefused: the key would create an account, which
	// the caller does not allow now (limit of account creations).
	ErrAccountCreationRefused = errors.New("store: account creation refused")
)

// WebSession is an open web session: its Device of type web and its end,
// by the Service clock.
type WebSession struct {
	Device    Device
	ExpiresAt time.Time
}

// KeyResult is the outcome of a licence key given by an account: one of
// protocol.KeyAttached or protocol.KeyAlreadyAttached, and the licence
// state of the account after it.
type KeyResult struct {
	Outcome      string
	LicenceState string
}

// Recovery is the outcome of a licence key given by a Device without an
// account: protocol.KeyJoined or protocol.KeyCreated, the new Device and
// the licence state of its account.
type Recovery struct {
	Outcome      string
	Device       Device
	LicenceState string
}

// CreateAccountLink records the digest of a new access link issued by the
// active Device issuer, valid AccountLinkTTL from the Service time, and
// returns its expiry in UTC. It first deletes the links expired for more
// than a day. A removed or unknown issuer answers ErrUnknownToken.
func (s *Store) CreateAccountLink(ctx context.Context, issuer Device, digest [32]byte) (time.Time, error) {
	now := s.now().UTC()
	expires := now.Add(AccountLinkTTL)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM account_links WHERE expires_at < $1`, now.Add(-accountLinkRetention)); err != nil {
			return fmt.Errorf("delete expired access links: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO account_links (link_sha256, player_id, device_id, created_at, expires_at)
			SELECT $1, player_id, id, $3, $4 FROM devices
			WHERE id = $2 AND removed_at IS NULL AND type <> 'web'`,
			digest[:], issuer.ID, now, expires)
		if err != nil {
			return fmt.Errorf("create access link: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrUnknownToken
		}
		return nil
	})
	if err != nil {
		return time.Time{}, err
	}
	return expires, nil
}

// insertWebSession creates the web session of the Player, whose token
// digest is session, at now; issuer is the Device whose access link opened
// it, or nil for a licence key. It first deletes the closed and expired web
// sessions of the Player that nothing names any more, and afterwards
// closes the oldest open ones beyond MaxWebSessions, so that the rows of
// the web sessions of a Player stay bounded.
func insertWebSession(ctx context.Context, tx pgx.Tx, playerID string, issuer *string, session [32]byte, now time.Time) (WebSession, error) {
	if err := purgeWebSessions(ctx, tx, playerID, now); err != nil {
		return WebSession{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return WebSession{}, err
	}
	d := Device{ID: id.String(), PlayerID: playerID, Name: WebDeviceName, Type: protocol.DeviceTypeWeb}
	if _, err := tx.Exec(ctx, `
		INSERT INTO devices (id, player_id, name, token_sha256, created_at, type, last_seen_at, issuer_device_id)
		VALUES ($1, $2, $3, $4, $5, 'web', $5, $6)`,
		d.ID, d.PlayerID, d.Name, session[:], now, issuer); err != nil {
		return WebSession{}, fmt.Errorf("insert web session: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE devices SET removed_at = $2
		WHERE id IN (
			SELECT id FROM devices
			WHERE player_id = $1 AND type = 'web' AND removed_at IS NULL
			ORDER BY created_at DESC, id DESC
			OFFSET $3)`,
		playerID, now, MaxWebSessions); err != nil {
		return WebSession{}, fmt.Errorf("close old web sessions: %w", err)
	}
	return WebSession{Device: d, ExpiresAt: now.Add(WebSessionTTL)}, nil
}

// purgeWebSessions deletes the web sessions of the Player closed, or
// expired at now, that no pairing code names (a web session may approve
// one). It runs in a savepoint: a row some other table still names stays,
// and the session being opened is not refused for it.
func purgeWebSessions(ctx context.Context, tx pgx.Tx, playerID string, now time.Time) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("purge web sessions: %w", err)
	}
	if _, err := sp.Exec(ctx, `
		DELETE FROM devices d
		WHERE d.player_id = $1 AND d.type = 'web'
		  AND (d.removed_at IS NOT NULL OR d.created_at <= $2)
		  AND NOT EXISTS (
			SELECT 1 FROM pairing_codes p
			WHERE p.approved_by_device_id = d.id OR p.device_id = d.id)`,
		playerID, now.Add(-WebSessionTTL)); err != nil {
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("purge web sessions: %w", rbErr)
		}
		return nil
	}
	if err := sp.Commit(ctx); err != nil {
		return fmt.Errorf("purge web sessions: %w", err)
	}
	return nil
}

// OpenAccountLink consumes the access link whose digest is link, in one
// transaction, and opens a web session on the account of its issuing
// Device, whose token digest is session (E07-REQ-62). An unknown, used or
// expired link, or one whose issuer was removed, answers
// ErrAccountLinkInvalid and opens nothing.
func (s *Store) OpenAccountLink(ctx context.Context, link, session [32]byte) (WebSession, error) {
	now := s.now().UTC()
	var out WebSession
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var player, issuer string
		var expires time.Time
		var used, removed *time.Time
		err := tx.QueryRow(ctx, `
			SELECT l.player_id::text, l.device_id::text, l.expires_at, l.used_at, d.removed_at
			FROM account_links l JOIN devices d ON d.id = l.device_id
			WHERE l.link_sha256 = $1
			FOR UPDATE OF l`, link[:],
		).Scan(&player, &issuer, &expires, &used, &removed)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrAccountLinkInvalid
		case err != nil:
			return fmt.Errorf("find access link: %w", err)
		case used != nil, removed != nil, !now.Before(expires):
			return ErrAccountLinkInvalid
		}
		if _, err := tx.Exec(ctx, `UPDATE account_links SET used_at = $2 WHERE link_sha256 = $1`, link[:], now); err != nil {
			return fmt.Errorf("use access link: %w", err)
		}
		out, err = insertWebSession(ctx, tx, player, &issuer, session, now)
		return err
	})
	if err != nil {
		return WebSession{}, err
	}
	return out, nil
}

// WebSession returns the open web session whose token digest is session.
// An unknown or closed session answers ErrUnknownToken; a session of
// WebSessionTTL or more by the Service clock is closed now and answers
// ErrUnknownToken too (E07-REQ-64).
func (s *Store) WebSession(ctx context.Context, session [32]byte) (WebSession, error) {
	now := s.now().UTC()
	var d Device
	var created time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, player_id::text, name, type, created_at FROM devices
		WHERE token_sha256 = $1 AND type = 'web' AND removed_at IS NULL`, session[:],
	).Scan(&d.ID, &d.PlayerID, &d.Name, &d.Type, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return WebSession{}, ErrUnknownToken
	}
	if err != nil {
		return WebSession{}, fmt.Errorf("find web session: %w", err)
	}
	expires := created.UTC().Add(WebSessionTTL)
	if !now.Before(expires) {
		if err := s.CloseWebSession(ctx, d.ID); err != nil {
			return WebSession{}, err
		}
		return WebSession{}, ErrUnknownToken
	}
	return WebSession{Device: d, ExpiresAt: expires}, nil
}

// CloseWebSession closes the web session deviceID: its token is refused
// from now on. Closing a closed or unknown session changes nothing.
func (s *Store) CloseWebSession(ctx context.Context, deviceID string) error {
	parsed, err := uuid.Parse(deviceID)
	if err != nil {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE devices SET removed_at = $2
		WHERE id = $1 AND type = 'web' AND removed_at IS NULL`, parsed.String(), s.now().UTC()); err != nil {
		return fmt.Errorf("close web session: %w", err)
	}
	return nil
}

// keyPurchase is a purchase of a licence or of a preorder that holds a
// licence key.
type keyPurchase struct {
	provider, orderID, product, state string
	player                            *string
}

// keyDigest normalises a licence key as typed (E07-REQ-73); false when it
// is empty after normalisation or longer than protocol.MaxLicenceKeyLength.
func keyDigest(key string) ([32]byte, bool) {
	if len(key) > protocol.MaxLicenceKeyLength || billing.NormalizeKey(key) == "" {
		return [32]byte{}, false
	}
	return billing.HashKey(key), true
}

// keyPurchases returns, locked, the attached purchase of the key, or else
// the first one that can still be attached (not refunded); both nil when
// none can serve.
func keyPurchases(ctx context.Context, tx pgx.Tx, digest [32]byte) (attached, usable *keyPurchase, err error) {
	rows, err := tx.Query(ctx, `
		SELECT provider, order_id, product, state, player_id::text FROM purchases
		WHERE licence_key_sha256 = $1 AND product IN ('licence', 'preorder')
		ORDER BY created_at, provider, order_id, product
		FOR UPDATE`, digest[:])
	if err != nil {
		return nil, nil, fmt.Errorf("find licence key: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (keyPurchase, error) {
		var p keyPurchase
		err := r.Scan(&p.provider, &p.orderID, &p.product, &p.state, &p.player)
		return p, err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("find licence key: %w", err)
	}
	for i := range list {
		p := &list[i]
		if p.player != nil && attached == nil {
			attached = p
		}
		if p.player == nil && p.state != protocol.LicenceRefunded && usable == nil {
			usable = p
		}
	}
	return attached, usable, nil
}

// attachPurchase attaches p to the Player and makes its licence active:
// the purchase is active, stamped attached, and converted when it was a
// preorder (E07-REQ-70, E07-REQ-71).
func attachPurchase(ctx context.Context, tx pgx.Tx, p *keyPurchase, playerID string, now time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE purchases SET player_id = $4, state = 'active', attached_at = $5,
			converted_at = CASE WHEN product = 'preorder' THEN $5 ELSE converted_at END
		WHERE provider = $1 AND order_id = $2 AND product = $3`,
		p.provider, p.orderID, p.product, playerID, now); err != nil {
		return fmt.Errorf("attach purchase: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE players SET licence_state = $2, licence_changed_at = $3
		WHERE id = $1 AND licence_state <> $2`, playerID, protocol.LicenceActive, now); err != nil {
		return fmt.Errorf("activate licence: %w", err)
	}
	return nil
}

// licenceStateOf reads the licence state of the Player as it stands at
// now: a trial past its end reads trial_ended (Entitlement writes it).
func licenceStateOf(ctx context.Context, tx pgx.Tx, playerID string, now time.Time) (string, error) {
	var state string
	var trialStart *time.Time
	if err := tx.QueryRow(ctx, `SELECT licence_state, trial_started_at FROM players WHERE id = $1`, playerID).Scan(&state, &trialStart); err != nil {
		return "", fmt.Errorf("read licence: %w", err)
	}
	if state == protocol.LicenceTrial && trialStart != nil && !now.Before(trialStart.UTC().AddDate(0, 0, TrialDays)) {
		state = protocol.LicenceTrialEnded
	}
	return state, nil
}

// RedeemLicenceKey gives a licence key to the account of the Player, from
// a linked Device or a web session (E07-REQ-71, E07-REQ-72). A key attached
// to this account answers protocol.KeyAlreadyAttached; to another account
// ErrLicenceKeyOtherAccount, nothing changed; a key that can be attached is
// attached, the licence of the Player made active (protocol.KeyAttached);
// otherwise ErrLicenceKeyUnknown.
func (s *Store) RedeemLicenceKey(ctx context.Context, playerID, key string) (KeyResult, error) {
	digest, ok := keyDigest(key)
	if !ok {
		return KeyResult{}, ErrLicenceKeyUnknown
	}
	now := s.now().UTC()
	var out KeyResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		attached, usable, err := keyPurchases(ctx, tx, digest)
		if err != nil {
			return err
		}
		switch {
		case attached != nil && *attached.player != playerID:
			return ErrLicenceKeyOtherAccount
		case attached != nil:
			out.Outcome = protocol.KeyAlreadyAttached
		case usable != nil:
			if err := attachPurchase(ctx, tx, usable, playerID, now); err != nil {
				return err
			}
			out.Outcome = protocol.KeyAttached
		default:
			return ErrLicenceKeyUnknown
		}
		out.LicenceState, err = licenceStateOf(ctx, tx, playerID, now)
		return err
	})
	if err != nil {
		return KeyResult{}, err
	}
	return out, nil
}

// RecoverByKey gives a licence key from a Device without an account
// (E07-REQ-69, E07-REQ-70): a key attached to an account, even refunded
// (INV-15), adds the Device in to that account (protocol.KeyJoined); a key
// that can be attached creates a Player whose licence is active, without a
// trial, attaches the key to it and adds the Device (protocol.KeyCreated);
// otherwise ErrLicenceKeyUnknown. The Device is created as by
// CreateAccount, its creation and last activity now by the Service clock.
func (s *Store) RecoverByKey(ctx context.Context, key string, in NewAccount) (Recovery, error) {
	return s.RecoverByKeyLimited(ctx, key, in, true)
}

// RecoverByKeyLimited is RecoverByKey; with allowCreate false, a key that
// would create an account answers ErrAccountCreationRefused and changes
// nothing, while a key attached to an account still joins it.
func (s *Store) RecoverByKeyLimited(ctx context.Context, key string, in NewAccount, allowCreate bool) (Recovery, error) {
	if len(in.TokenSHA256) != 32 {
		return Recovery{}, errors.New("store: token digest must be 32 bytes")
	}
	digest, ok := keyDigest(key)
	if !ok {
		return Recovery{}, ErrLicenceKeyUnknown
	}
	deviceID, err := uuid.NewV7()
	if err != nil {
		return Recovery{}, err
	}
	newPlayer, err := uuid.NewV7()
	if err != nil {
		return Recovery{}, err
	}
	typ := in.Type
	if typ == "" {
		typ = protocol.DeviceTypePC
	}
	now := s.now().UTC()
	var out Recovery
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		attached, usable, err := keyPurchases(ctx, tx, digest)
		if err != nil {
			return err
		}
		var player string
		switch {
		case attached != nil:
			player = *attached.player
			out.Outcome = protocol.KeyJoined
		case usable != nil && !allowCreate:
			return ErrAccountCreationRefused
		case usable != nil:
			player = newPlayer.String()
			if _, err := tx.Exec(ctx, `
				INSERT INTO players (id, created_at, trial_started_at, licence_state, licence_changed_at)
				VALUES ($1, $2, NULL, $3, $2)`, player, now, protocol.LicenceActive); err != nil {
				return fmt.Errorf("insert player: %w", err)
			}
			if err := attachPurchase(ctx, tx, usable, player, now); err != nil {
				return err
			}
			out.Outcome = protocol.KeyCreated
		default:
			return ErrLicenceKeyUnknown
		}
		out.Device = Device{ID: deviceID.String(), PlayerID: player, Name: in.Name, Type: typ}
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (id, player_id, name, token_sha256, created_at, type, last_seen_at)
			VALUES ($1, $2, $3, $4, $5, $6, $5)`,
			out.Device.ID, player, in.Name, in.TokenSHA256, now, typ); err != nil {
			return fmt.Errorf("insert device: %w", err)
		}
		out.LicenceState, err = licenceStateOf(ctx, tx, player, now)
		return err
	})
	if err != nil {
		return Recovery{}, err
	}
	return out, nil
}

// WebSessionByKey opens a web session, whose token digest is session, on
// the account of the licence key (E07-REQ-63): a key attached to an
// account, even refunded (INV-15). A key that could be attached but is not
// answers ErrLicenceKeyNotAttached; otherwise ErrLicenceKeyUnknown.
func (s *Store) WebSessionByKey(ctx context.Context, key string, session [32]byte) (WebSession, error) {
	digest, ok := keyDigest(key)
	if !ok {
		return WebSession{}, ErrLicenceKeyUnknown
	}
	now := s.now().UTC()
	var out WebSession
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		attached, usable, err := keyPurchases(ctx, tx, digest)
		if err != nil {
			return err
		}
		switch {
		case attached != nil:
			out, err = insertWebSession(ctx, tx, *attached.player, nil, session, now)
			return err
		case usable != nil:
			return ErrLicenceKeyNotAttached
		}
		return ErrLicenceKeyUnknown
	})
	if err != nil {
		return WebSession{}, err
	}
	return out, nil
}
