package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// MaxGameBindings caps the confirmed game bindings of a Player, against an
// abusive Device (story 3.3).
const MaxGameBindings = 5000

// ErrTooManyGameBindings: the Player already has MaxGameBindings bindings
// and the write adds a new reference.
var ErrTooManyGameBindings = errors.New("store: too many game bindings")

// GameBindingInput is a binding a Device of the Player confirmed, already
// validated by the caller.
type GameBindingInput struct {
	PlayerID string
	DeviceID string
	System   string
	Ref      string
	GameID   string
	Name     string
}

// GameBindingRecord is a kept binding. UpdatedAt comes from the Service
// clock (INV-16) and is informative only.
type GameBindingRecord struct {
	PlayerID  string
	DeviceID  string
	System    string
	Ref       string
	GameID    string
	Name      string
	UpdatedAt time.Time
}

// PutGameBinding keeps the binding of a Save reference of the Player,
// replacing the one of the same (system, ref): the last write wins, in the
// order of the Service. The row of the Player is locked so that two Devices
// cannot both pass the cap; a new reference beyond MaxGameBindings answers
// ErrTooManyGameBindings.
func (s *Store) PutGameBinding(ctx context.Context, in GameBindingInput) (GameBindingRecord, error) {
	rec := GameBindingRecord{
		PlayerID: in.PlayerID, DeviceID: in.DeviceID,
		System: in.System, Ref: in.Ref, GameID: in.GameID, Name: in.Name,
		// Postgres keeps microseconds: the answer matches what a read gives.
		UpdatedAt: s.now().UTC().Truncate(time.Microsecond),
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, `SELECT id FROM players WHERE id = $1 FOR UPDATE`, in.PlayerID).Scan(&locked); err != nil {
			return fmt.Errorf("lock player: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM game_bindings WHERE player_id = $1 AND system = $2 AND ref = $3)`,
			in.PlayerID, in.System, in.Ref,
		).Scan(&exists); err != nil {
			return fmt.Errorf("read game binding: %w", err)
		}
		if !exists {
			var count int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM game_bindings WHERE player_id = $1`, in.PlayerID).Scan(&count); err != nil {
				return fmt.Errorf("count game bindings: %w", err)
			}
			if count >= MaxGameBindings {
				return ErrTooManyGameBindings
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_bindings (player_id, system, ref, game_id, name, device_id, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (player_id, system, ref) DO UPDATE
			SET game_id = EXCLUDED.game_id, name = EXCLUDED.name,
			    device_id = EXCLUDED.device_id, updated_at = EXCLUDED.updated_at`,
			in.PlayerID, in.System, in.Ref, in.GameID, in.Name, in.DeviceID, rec.UpdatedAt,
		); err != nil {
			return fmt.Errorf("write game binding: %w", err)
		}
		return nil
	})
	if err != nil {
		return GameBindingRecord{}, err
	}
	return rec, nil
}

// GameBindings returns every binding of the Player, ordered by system then
// ref (byte order); never nil.
func (s *Store) GameBindings(ctx context.Context, playerID string) ([]GameBindingRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT player_id, device_id, system, ref, game_id, name, updated_at
		FROM game_bindings
		WHERE player_id = $1
		ORDER BY system COLLATE "C", ref COLLATE "C"`, playerID)
	if err != nil {
		return nil, fmt.Errorf("list game bindings: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (GameBindingRecord, error) {
		var rec GameBindingRecord
		err := r.Scan(&rec.PlayerID, &rec.DeviceID, &rec.System, &rec.Ref, &rec.GameID, &rec.Name, &rec.UpdatedAt)
		rec.UpdatedAt = rec.UpdatedAt.UTC()
		return rec, err
	})
	if err != nil {
		return nil, fmt.Errorf("list game bindings: %w", err)
	}
	if out == nil {
		out = []GameBindingRecord{}
	}
	return out, nil
}
