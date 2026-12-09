package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Seats is the number of Devices of a licence that may upload: the oldest
// active Devices that are not web sessions (E07-REQ-37).
const Seats = 3

// ErrInvalidLicenceChange: a licence change names an unknown state, a
// negative number of hosting days, or nothing to change.
var ErrInvalidLicenceChange = errors.New("store: invalid licence change")

// UploadDeniedError refuses a new Version for a licence reason (INV-15):
// Code is a stable code of protocol.CodeLicence*. Nothing was written.
type UploadDeniedError struct {
	Code string
}

func (e *UploadDeniedError) Error() string { return "store: upload denied: " + e.Code }

// Entitlement is the licence of a Player seen from one of its Devices, read
// at Now by the Service clock (INV-16).
type Entitlement struct {
	// State is one of protocol.Licence*, after the lazy end of the trial.
	State string
	// TrialEndsAt is the start of the trial plus TrialDays; zero when the
	// Player has no trial start (a licence set by hand on an enrolled
	// Player).
	TrialEndsAt time.Time
	// HostingEndsAt is the end of the hosted option, nil without one.
	HostingEndsAt *time.Time
	// Seated is true when the Device is one of the Seats oldest active
	// Devices of the Player that are not web sessions.
	Seated bool
	// Now is the Service time of the reading.
	Now time.Time
}

// UploadUntil returns the end of the right to upload of a token that
// expires at expires: nil without a seat; expires for an active or
// preordered licence (assumption: a preorder gives the right to upload);
// the earliest of the end of the trial and expires for a trial; nil
// otherwise.
func (e Entitlement) UploadUntil(expires time.Time) *time.Time {
	if !e.Seated {
		return nil
	}
	switch e.State {
	case protocol.LicenceActive, protocol.LicencePreordered:
		t := expires
		return &t
	case protocol.LicenceTrial:
		t := expires
		if !e.TrialEndsAt.IsZero() && e.TrialEndsAt.Before(t) {
			t = e.TrialEndsAt
		}
		return &t
	}
	return nil
}

// Denial returns "" when the Device may add a Version, else the stable code
// of the refusal. The state comes before the seat: a refunded licence
// answers licence_refunded on a Device without a seat too.
func (e Entitlement) Denial() string {
	switch e.State {
	case protocol.LicenceTrialEnded:
		return protocol.CodeLicenceTrialEnded
	case protocol.LicenceRefunded:
		return protocol.CodeLicenceRefunded
	}
	if !e.Seated {
		return protocol.CodeLicenceDeviceLimit
	}
	return ""
}

// Entitlement reads the licence of the Player for its Device deviceID, in
// one transaction, at the Service time. It ends a trial lazily: a Player in
// trial without a start gets now as its start (E07-REQ-42), and a trial that
// started TrialDays or more ago becomes trial_ended, written with its time of
// change (E07-REQ-20, E07-REQ-21). An unknown Player answers
// ErrPlayerNotFound.
func (s *Store) Entitlement(ctx context.Context, playerID, deviceID string) (Entitlement, error) {
	now := s.now().UTC()
	var e Entitlement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		e = Entitlement{Now: now}
		var trialStart *time.Time
		err := tx.QueryRow(ctx, `
			SELECT licence_state, trial_started_at, hosting_ends_at FROM players
			WHERE id = $1
			FOR UPDATE`, playerID,
		).Scan(&e.State, &trialStart, &e.HostingEndsAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPlayerNotFound
		}
		if err != nil {
			return fmt.Errorf("read licence: %w", err)
		}
		if e.State == protocol.LicenceTrial && trialStart == nil {
			if _, err := tx.Exec(ctx, `UPDATE players SET trial_started_at = $2 WHERE id = $1`, playerID, now); err != nil {
				return fmt.Errorf("start trial: %w", err)
			}
			trialStart = &now
		}
		if trialStart != nil {
			e.TrialEndsAt = trialStart.UTC().AddDate(0, 0, TrialDays)
		}
		if e.State == protocol.LicenceTrial && !now.Before(e.TrialEndsAt) {
			if _, err := tx.Exec(ctx, `
				UPDATE players SET licence_state = $2, licence_changed_at = $3
				WHERE id = $1`, playerID, protocol.LicenceTrialEnded, now); err != nil {
				return fmt.Errorf("end trial: %w", err)
			}
			e.State = protocol.LicenceTrialEnded
		}
		if e.HostingEndsAt != nil {
			t := e.HostingEndsAt.UTC()
			e.HostingEndsAt = &t
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM devices
			WHERE player_id = $1 AND removed_at IS NULL AND type <> 'web'
			ORDER BY created_at, id
			LIMIT $2`, playerID, Seats)
		if err != nil {
			return fmt.Errorf("read seats: %w", err)
		}
		seated, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("read seats: %w", err)
		}
		e.Seated = slices.Contains(seated, deviceID)
		return nil
	})
	if err != nil {
		return Entitlement{}, err
	}
	return e, nil
}

// LicenceChange is a change asked by "syncsave-server admin licence set": a
// nil field is left as it is.
type LicenceChange struct {
	// State is one of protocol.Licence*. Setting trial keeps the start of
	// the trial, unless RestartTrial is set.
	State *string
	// RestartTrial sets the start of the trial to the Service time, so that
	// a trial set again after its end runs TrialDays more. It needs State
	// set to trial. Assumption, to be confirmed by the user: an explicit
	// option (admin licence set --restart-trial), the default keeping the
	// start of the trial.
	RestartTrial bool
	// HostingDays sets the end of the hosted option to now plus this many
	// days, by the Service clock; 0 removes it.
	HostingDays *int
}

// Licence is the licence of a Player as recorded. Dates are the Service
// clock, in UTC; nil when unset.
type Licence struct {
	PlayerID       string
	State          string
	TrialStartedAt *time.Time
	ChangedAt      *time.Time
	HostingEndsAt  *time.Time
}

// SetLicence applies a licence change to the Player (E07-REQ-40,
// E07-REQ-41) and returns the licence recorded. A change of state stamps
// licence_changed_at with the Service time. An unknown or malformed Player
// id answers ErrPlayerNotFound; an unknown state, negative hosting days,
// RestartTrial without the state trial, or an empty change
// ErrInvalidLicenceChange.
func (s *Store) SetLicence(ctx context.Context, playerID string, ch LicenceChange) (Licence, error) {
	if ch.State == nil && ch.HostingDays == nil {
		return Licence{}, ErrInvalidLicenceChange
	}
	if ch.State != nil && !protocol.ValidLicenceState(*ch.State) {
		return Licence{}, ErrInvalidLicenceChange
	}
	if ch.HostingDays != nil && *ch.HostingDays < 0 {
		return Licence{}, ErrInvalidLicenceChange
	}
	if ch.RestartTrial && (ch.State == nil || *ch.State != protocol.LicenceTrial) {
		return Licence{}, ErrInvalidLicenceChange
	}
	parsed, err := uuid.Parse(playerID)
	if err != nil {
		return Licence{}, ErrPlayerNotFound
	}
	now := s.now().UTC()
	var out Licence
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var state string
		err := tx.QueryRow(ctx, `SELECT licence_state FROM players WHERE id = $1 FOR UPDATE`, parsed.String()).Scan(&state)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPlayerNotFound
		}
		if err != nil {
			return fmt.Errorf("read licence: %w", err)
		}
		if ch.State != nil && *ch.State != state {
			if _, err := tx.Exec(ctx, `
				UPDATE players SET licence_state = $2, licence_changed_at = $3
				WHERE id = $1`, parsed.String(), *ch.State, now); err != nil {
				return fmt.Errorf("set licence state: %w", err)
			}
		}
		if ch.RestartTrial {
			if _, err := tx.Exec(ctx, `UPDATE players SET trial_started_at = $2 WHERE id = $1`, parsed.String(), now); err != nil {
				return fmt.Errorf("restart trial: %w", err)
			}
		}
		if ch.HostingDays != nil {
			var ends *time.Time
			if *ch.HostingDays > 0 {
				t := now.AddDate(0, 0, *ch.HostingDays)
				ends = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE players SET hosting_ends_at = $2 WHERE id = $1`, parsed.String(), ends); err != nil {
				return fmt.Errorf("set hosting: %w", err)
			}
		}
		out = Licence{PlayerID: parsed.String()}
		if err := tx.QueryRow(ctx, `
			SELECT licence_state, trial_started_at, licence_changed_at, hosting_ends_at FROM players
			WHERE id = $1`, parsed.String(),
		).Scan(&out.State, &out.TrialStartedAt, &out.ChangedAt, &out.HostingEndsAt); err != nil {
			return fmt.Errorf("read licence: %w", err)
		}
		return nil
	})
	if err != nil {
		return Licence{}, err
	}
	out.TrialStartedAt = utcPtr(out.TrialStartedAt)
	out.ChangedAt = utcPtr(out.ChangedAt)
	out.HostingEndsAt = utcPtr(out.HostingEndsAt)
	return out, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
