package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Caps of the rows of a library, archived entries included, against an
// abusive Device: protocol.MaxProfiles and protocol.MaxPlaythroughs leave
// the archived entries out, and the number of Games has no bound. They also
// bound the answer of GET /v1/library, which has no pagination.
const (
	MaxProfileRows     = 100
	MaxPlaythroughRows = 5000
)

// Refusals of a write to the library (AD-25). Nothing changed.
var (
	// ErrTooManyProfiles: protocol.MaxProfiles, or MaxProfileRows.
	ErrTooManyProfiles = errors.New("store: too many profiles")
	// ErrTooManyPlaythroughs: protocol.MaxPlaythroughs for this Game in
	// this Profile, or MaxPlaythroughRows.
	ErrTooManyPlaythroughs = errors.New("store: too many playthroughs")
	// ErrLibraryIDTaken: the id names another entry of the account.
	ErrLibraryIDTaken = errors.New("store: library id taken")
	// ErrUnknownProfile: the Player has no such Profile.
	ErrUnknownProfile = errors.New("store: unknown profile")
	// ErrUnknownPlaythrough: this Game has no such Playthrough in this
	// Profile, or it is archived.
	ErrUnknownPlaythrough = errors.New("store: unknown playthrough")
	// ErrMainProfile: the main Profile cannot be archived.
	ErrMainProfile = errors.New("store: the main profile cannot be archived")
)

// Library returns the library of the Player, or nil when known is its
// revision. The revision and the lists are those of one instant. Profiles
// and Playthroughs come in the order of their creation, the active ones by
// Profile then key; no list is nil.
func (s *Store) Library(ctx context.Context, playerID string, known *int64) (*protocol.Library, error) {
	var out *protocol.Library
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		var revision int64
		if err := tx.QueryRow(ctx, `SELECT library_revision FROM players WHERE id = $1`, playerID).Scan(&revision); err != nil {
			return fmt.Errorf("read library revision: %w", err)
		}
		if known != nil && *known == revision {
			return nil
		}
		lib, err := readLibrary(ctx, tx, playerID, revision)
		out = &lib
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PutProfile creates or replaces a Profile of the Player, already validated
// by the caller, and returns the whole library. Refusals: ErrMainProfile,
// ErrLibraryIDTaken, ErrTooManyProfiles.
func (s *Store) PutProfile(ctx context.Context, playerID string, p protocol.Profile) (protocol.Library, error) {
	return s.writeLibrary(ctx, playerID, func(tx pgx.Tx, next int64) (bool, error) {
		if p.ID == protocol.MainID && p.Archived {
			return false, ErrMainProfile
		}
		old := protocol.Profile{ID: p.ID}
		err := tx.QueryRow(ctx,
			`SELECT name, archived FROM library_profiles WHERE player_id = $1 AND id = $2`, playerID, p.ID,
		).Scan(&old.Name, &old.Archived)
		exists := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Errorf("read profile: %w", err)
		}
		if exists && old == p {
			return false, nil // a write sent again after a lost answer
		}
		if !exists && p.ID != protocol.MainID {
			var taken bool
			if err := tx.QueryRow(ctx,
				`SELECT EXISTS (SELECT 1 FROM library_playthroughs WHERE player_id = $1 AND id = $2)`, playerID, p.ID,
			).Scan(&taken); err != nil {
				return false, fmt.Errorf("read library id: %w", err)
			}
			if taken {
				return false, ErrLibraryIDTaken
			}
		}
		if p.ID != protocol.MainID {
			// Main always counts for one, with or without a row.
			var shown, rows int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FILTER (WHERE NOT archived), count(*)
				FROM library_profiles WHERE player_id = $1 AND id <> 'main'`, playerID,
			).Scan(&shown, &rows); err != nil {
				return false, fmt.Errorf("count profiles: %w", err)
			}
			wasShown := exists && !old.Archived
			if !p.Archived && !wasShown && shown+1 >= protocol.MaxProfiles || !exists && rows >= MaxProfileRows {
				return false, ErrTooManyProfiles
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO library_profiles (player_id, id, name, archived, created_revision)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (player_id, id) DO UPDATE
			SET name = EXCLUDED.name, archived = EXCLUDED.archived`,
			playerID, p.ID, p.Name, p.Archived, next,
		); err != nil {
			return false, fmt.Errorf("write profile: %w", err)
		}
		return true, nil
	})
}

// PutPlaythrough creates or replaces a Playthrough of the Player, already
// validated by the caller, and returns the whole library. A Playthrough
// never moves: its id under another Profile or key is ErrLibraryIDTaken.
// The other refusals are ErrUnknownProfile (an archived Profile is known)
// and ErrTooManyPlaythroughs.
//
// Archiving the active Playthrough of a Game activates main or, when main is
// archived too, the oldest Playthrough of the same Game and Profile that is
// not. When none is left, main stays the active one, archived as it is: a
// Game always has an active Playthrough, and archiving hides without
// deleting anything.
func (s *Store) PutPlaythrough(ctx context.Context, playerID string, p protocol.Playthrough) (protocol.Library, error) {
	return s.writeLibrary(ctx, playerID, func(tx pgx.Tx, next int64) (bool, error) {
		if err := checkProfile(ctx, tx, playerID, p.ProfileID); err != nil {
			return false, err
		}
		old := protocol.Playthrough{ID: p.ID, ProfileID: p.ProfileID, Key: p.Key}
		exists := false
		if p.ID == protocol.MainID {
			row, err := playthroughOf(ctx, tx, playerID, p.ProfileID, p.Key, p.ID)
			if err != nil {
				return false, err
			}
			if row != nil {
				old, exists = *row, true
			}
		} else {
			err := tx.QueryRow(ctx, `
				SELECT profile_id, system, title_id, format_family, slot, name, archived
				FROM library_playthroughs WHERE player_id = $1 AND id = $2`, playerID, p.ID,
			).Scan(&old.ProfileID, &old.Key.System, &old.Key.TitleID, &old.Key.FormatFamily, &old.Key.Slot, &old.Name, &old.Archived)
			exists = err == nil
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return false, fmt.Errorf("read playthrough: %w", err)
			}
			if exists && (old.ProfileID != p.ProfileID || old.Key != p.Key) {
				return false, ErrLibraryIDTaken
			}
			if !exists {
				var taken bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM library_profiles WHERE player_id = $1 AND id = $2)`, playerID, p.ID,
				).Scan(&taken); err != nil {
					return false, fmt.Errorf("read library id: %w", err)
				}
				if taken {
					return false, ErrLibraryIDTaken
				}
			}
		}
		if exists && old == p {
			return false, nil // a write sent again after a lost answer
		}
		// Main is there, not archived, before its first row.
		wasShown := (exists || p.ID == protocol.MainID) && !old.Archived
		if err := checkPlaythroughCaps(ctx, tx, playerID, p, !p.Archived && !wasShown, !exists); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO library_playthroughs
			    (player_id, profile_id, system, title_id, format_family, slot, id, name, archived, created_revision)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (player_id, profile_id, system, title_id, format_family, slot, id) DO UPDATE
			SET name = EXCLUDED.name, archived = EXCLUDED.archived`,
			playerID, p.ProfileID, p.Key.System, p.Key.TitleID, p.Key.FormatFamily, p.Key.Slot,
			p.ID, p.Name, p.Archived, next,
		); err != nil {
			return false, fmt.Errorf("write playthrough: %w", err)
		}
		if p.Archived && wasShown {
			return true, replaceArchivedActive(ctx, tx, playerID, p)
		}
		return true, nil
	})
}

// PutActive makes a Playthrough the active one of its Game in its Profile,
// for every Device of the Player, and returns the whole library. Refusals:
// ErrUnknownProfile, ErrUnknownPlaythrough.
func (s *Store) PutActive(ctx context.Context, playerID string, a protocol.ActivePlaythrough) (protocol.Library, error) {
	return s.writeLibrary(ctx, playerID, func(tx pgx.Tx, _ int64) (bool, error) {
		if err := checkProfile(ctx, tx, playerID, a.ProfileID); err != nil {
			return false, err
		}
		p, err := playthroughOf(ctx, tx, playerID, a.ProfileID, a.Key, a.PlaythroughID)
		if err != nil {
			return false, err
		}
		if p == nil && a.PlaythroughID != protocol.MainID || p != nil && p.Archived {
			return false, ErrUnknownPlaythrough
		}
		return setActive(ctx, tx, playerID, a)
	})
}

// writeLibrary runs one write to the library of the Player and returns the
// library after it. The row of the Player is locked first: the writes of two
// Devices follow each other, the last one wins, and none passes a cap nor
// takes an id beside the other. change gets the revision the write gives to
// the library and reports whether it changed anything: the revision grows
// only then.
func (s *Store) writeLibrary(ctx context.Context, playerID string, change func(tx pgx.Tx, next int64) (bool, error)) (protocol.Library, error) {
	var out protocol.Library
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var revision int64
		if err := tx.QueryRow(ctx, `SELECT library_revision FROM players WHERE id = $1 FOR UPDATE`, playerID).Scan(&revision); err != nil {
			return fmt.Errorf("lock player: %w", err)
		}
		changed, err := change(tx, revision+1)
		if err != nil {
			return err
		}
		if changed {
			revision++
			if _, err := tx.Exec(ctx, `UPDATE players SET library_revision = $2 WHERE id = $1`, playerID, revision); err != nil {
				return fmt.Errorf("write library revision: %w", err)
			}
		}
		out, err = readLibrary(ctx, tx, playerID, revision)
		return err
	})
	if err != nil {
		return protocol.Library{}, err
	}
	return out, nil
}

// checkProfile answers ErrUnknownProfile unless id is main or a Profile of
// the Player, archived or not: a Device still on an archived Profile keeps
// its Playthroughs.
func checkProfile(ctx context.Context, tx pgx.Tx, playerID, id string) error {
	if id == protocol.MainID {
		return nil
	}
	var known bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM library_profiles WHERE player_id = $1 AND id = $2)`, playerID, id,
	).Scan(&known); err != nil {
		return fmt.Errorf("read profile: %w", err)
	}
	if !known {
		return ErrUnknownProfile
	}
	return nil
}

// playthroughOf reads the row of a Playthrough of a Game in a Profile; nil
// when there is none.
func playthroughOf(ctx context.Context, tx pgx.Tx, playerID, profileID string, key protocol.SaveKey, id string) (*protocol.Playthrough, error) {
	p := protocol.Playthrough{ID: id, ProfileID: profileID, Key: key}
	err := tx.QueryRow(ctx, `
		SELECT name, archived FROM library_playthroughs
		WHERE player_id = $1 AND profile_id = $2
		  AND system = $3 AND title_id = $4 AND format_family = $5 AND slot = $6 AND id = $7`,
		playerID, profileID, key.System, key.TitleID, key.FormatFamily, key.Slot, id,
	).Scan(&p.Name, &p.Archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read playthrough: %w", err)
	}
	return &p, nil
}

// checkPlaythroughCaps answers ErrTooManyPlaythroughs when p, shown again or
// for the first time (shows), or added as a row (adds), passes a cap.
func checkPlaythroughCaps(ctx context.Context, tx pgx.Tx, playerID string, p protocol.Playthrough, shows, adds bool) error {
	if shows {
		// Main counts for one unless its row is archived.
		var shown int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE id <> 'main' AND NOT archived)
			     + CASE WHEN bool_or(id = 'main' AND archived) THEN 0 ELSE 1 END
			FROM library_playthroughs
			WHERE player_id = $1 AND profile_id = $2
			  AND system = $3 AND title_id = $4 AND format_family = $5 AND slot = $6`,
			playerID, p.ProfileID, p.Key.System, p.Key.TitleID, p.Key.FormatFamily, p.Key.Slot,
		).Scan(&shown); err != nil {
			return fmt.Errorf("count playthroughs: %w", err)
		}
		if shown >= protocol.MaxPlaythroughs {
			return ErrTooManyPlaythroughs
		}
	}
	if adds {
		var rows int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM library_playthroughs WHERE player_id = $1`, playerID).Scan(&rows); err != nil {
			return fmt.Errorf("count playthroughs: %w", err)
		}
		if rows >= MaxPlaythroughRows {
			return ErrTooManyPlaythroughs
		}
	}
	return nil
}

// replaceArchivedActive gives its Game another active Playthrough when p,
// just archived, was the active one (see PutPlaythrough).
func replaceArchivedActive(ctx context.Context, tx pgx.Tx, playerID string, p protocol.Playthrough) error {
	active, err := activeOf(ctx, tx, playerID, p.ProfileID, p.Key)
	if err != nil {
		return err
	}
	if active != p.ID {
		return nil
	}
	next := protocol.MainID
	main, err := playthroughOf(ctx, tx, playerID, p.ProfileID, p.Key, protocol.MainID)
	if err != nil {
		return err
	}
	if main != nil && main.Archived {
		err := tx.QueryRow(ctx, `
			SELECT id FROM library_playthroughs
			WHERE player_id = $1 AND profile_id = $2
			  AND system = $3 AND title_id = $4 AND format_family = $5 AND slot = $6 AND NOT archived
			ORDER BY created_revision LIMIT 1`,
			playerID, p.ProfileID, p.Key.System, p.Key.TitleID, p.Key.FormatFamily, p.Key.Slot,
		).Scan(&next)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read next playthrough: %w", err)
		}
	}
	_, err = setActive(ctx, tx, playerID, protocol.ActivePlaythrough{ProfileID: p.ProfileID, Key: p.Key, PlaythroughID: next})
	return err
}

// activeOf reads the active Playthrough of a Game in a Profile, main when
// it has no row.
func activeOf(ctx context.Context, tx pgx.Tx, playerID, profileID string, key protocol.SaveKey) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT playthrough_id FROM library_active
		WHERE player_id = $1 AND profile_id = $2
		  AND system = $3 AND title_id = $4 AND format_family = $5 AND slot = $6`,
		playerID, profileID, key.System, key.TitleID, key.FormatFamily, key.Slot,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return protocol.MainID, nil
	}
	if err != nil {
		return "", fmt.Errorf("read active playthrough: %w", err)
	}
	return id, nil
}

// setActive writes the active Playthrough of a Game in a Profile and
// reports whether it changed. Main on a Game without a row changes nothing
// and adds none: the rows stay fewer than those of the Playthroughs.
func setActive(ctx context.Context, tx pgx.Tx, playerID string, a protocol.ActivePlaythrough) (bool, error) {
	current, err := activeOf(ctx, tx, playerID, a.ProfileID, a.Key)
	if err != nil {
		return false, err
	}
	if current == a.PlaythroughID {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO library_active (player_id, profile_id, system, title_id, format_family, slot, playthrough_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (player_id, profile_id, system, title_id, format_family, slot) DO UPDATE
		SET playthrough_id = EXCLUDED.playthrough_id`,
		playerID, a.ProfileID, a.Key.System, a.Key.TitleID, a.Key.FormatFamily, a.Key.Slot, a.PlaythroughID,
	); err != nil {
		return false, fmt.Errorf("write active playthrough: %w", err)
	}
	return true, nil
}

// readLibrary reads the lists of the library in tx.
func readLibrary(ctx context.Context, tx pgx.Tx, playerID string, revision int64) (protocol.Library, error) {
	out := protocol.Library{Revision: revision}
	rows, err := tx.Query(ctx, `
		SELECT id, name, archived FROM library_profiles
		WHERE player_id = $1 ORDER BY created_revision`, playerID)
	if err != nil {
		return out, fmt.Errorf("list profiles: %w", err)
	}
	out.Profiles, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.Profile, error) {
		var p protocol.Profile
		err := r.Scan(&p.ID, &p.Name, &p.Archived)
		return p, err
	})
	if err != nil {
		return out, fmt.Errorf("list profiles: %w", err)
	}
	rows, err = tx.Query(ctx, `
		SELECT id, profile_id, system, title_id, format_family, slot, name, archived FROM library_playthroughs
		WHERE player_id = $1 ORDER BY created_revision`, playerID)
	if err != nil {
		return out, fmt.Errorf("list playthroughs: %w", err)
	}
	out.Playthroughs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.Playthrough, error) {
		var p protocol.Playthrough
		err := r.Scan(&p.ID, &p.ProfileID, &p.Key.System, &p.Key.TitleID, &p.Key.FormatFamily, &p.Key.Slot, &p.Name, &p.Archived)
		return p, err
	})
	if err != nil {
		return out, fmt.Errorf("list playthroughs: %w", err)
	}
	rows, err = tx.Query(ctx, `
		SELECT profile_id, system, title_id, format_family, slot, playthrough_id FROM library_active
		WHERE player_id = $1
		ORDER BY profile_id COLLATE "C", system COLLATE "C", title_id COLLATE "C", format_family COLLATE "C", slot COLLATE "C"`, playerID)
	if err != nil {
		return out, fmt.Errorf("list active playthroughs: %w", err)
	}
	out.Active, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.ActivePlaythrough, error) {
		var a protocol.ActivePlaythrough
		err := r.Scan(&a.ProfileID, &a.Key.System, &a.Key.TitleID, &a.Key.FormatFamily, &a.Key.Slot, &a.PlaythroughID)
		return a, err
	})
	if err != nil {
		return out, fmt.Errorf("list active playthroughs: %w", err)
	}
	return out, nil
}
