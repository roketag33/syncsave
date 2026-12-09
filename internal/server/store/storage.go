package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrStorageNotConnected reports a Player without a storage of their own.
var ErrStorageNotConnected = errors.New("store: the player has no storage connection")

// ErrStorageChangeUnsupported reports a new address or user name for a
// storage that already keeps archives of the Player (blobs.location
// 'player'): those archives would no longer be found.
var ErrStorageChangeUnsupported = errors.New("store: the storage keeps archives of the player; only its password may change")

// StorageConnection is the storage a Player connected for all their Devices
// (E08-REQ-08). The store never sees the application password: only its
// sealed form, which the caller seals and opens (INV-20).
type StorageConnection struct {
	PlayerID string
	// Kind is protocol.StorageKindWebDAV, the only kind of this version.
	Kind string
	// URL is the base address of the storage, normalised by
	// protocol.ValidateStorageURL.
	URL      string
	Username string
	// PasswordSealed is the application password sealed with
	// player_id|kind|url|username as additional data.
	PasswordSealed []byte
	// ConnectedAt is the first connection and UpdatedAt the last change of
	// the credential, by the Service clock (INV-16).
	ConnectedAt time.Time
	UpdatedAt   time.Time
}

// PutStorageConnection records the storage of a Player, or replaces its
// credential: one row per Player. The dates come from the Service clock;
// an update keeps connected_at and refreshes updated_at. It returns the
// stored row. An unknown Player answers ErrPlayerNotFound. Another kind,
// address or user name than the stored ones, while the Player has an
// archive kept in their storage (blobs.location 'player'), answers
// ErrStorageChangeUnsupported and changes nothing: only the password of
// such a storage may be replaced (follow-up review of story 8.1).
func (s *Store) PutStorageConnection(ctx context.Context, c StorageConnection) (StorageConnection, error) {
	now := s.now().UTC()
	var out StorageConnection
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The row of the Player is locked, so that two changes are decided
		// one after the other.
		var kind, url, username string
		err := tx.QueryRow(ctx, `
			SELECT kind, url, username FROM storage_connections WHERE player_id = $1 FOR UPDATE`, c.PlayerID,
		).Scan(&kind, &url, &username)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case kind != c.Kind || url != c.URL || username != c.Username:
			var kept bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM blobs WHERE player_id = $1 AND location = 'player')`, c.PlayerID,
			).Scan(&kept); err != nil {
				return err
			}
			if kept {
				return ErrStorageChangeUnsupported
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO storage_connections (player_id, kind, url, username, password_sealed, connected_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $6)
			ON CONFLICT (player_id) DO UPDATE
			SET kind = EXCLUDED.kind, url = EXCLUDED.url, username = EXCLUDED.username,
			    password_sealed = EXCLUDED.password_sealed, updated_at = EXCLUDED.updated_at
			RETURNING player_id::text, kind, url, username, password_sealed, connected_at, updated_at`,
			c.PlayerID, c.Kind, c.URL, c.Username, c.PasswordSealed, now,
		).Scan(&out.PlayerID, &out.Kind, &out.URL, &out.Username, &out.PasswordSealed, &out.ConnectedAt, &out.UpdatedAt)
	})
	var pe *pgconn.PgError
	switch {
	case errors.Is(err, ErrStorageChangeUnsupported):
		return StorageConnection{}, err
	case errors.As(err, &pe) && pe.Code == foreignKeyViolation:
		return StorageConnection{}, ErrPlayerNotFound
	case err != nil:
		return StorageConnection{}, fmt.Errorf("put storage connection: %w", err)
	}
	out.ConnectedAt = out.ConnectedAt.UTC()
	out.UpdatedAt = out.UpdatedAt.UTC()
	return out, nil
}

// StorageConnection returns the storage of a Player, or
// ErrStorageNotConnected. Only the row of this Player is read (AD-14).
func (s *Store) StorageConnection(ctx context.Context, playerID string) (StorageConnection, error) {
	var c StorageConnection
	err := s.pool.QueryRow(ctx, `
		SELECT player_id::text, kind, url, username, password_sealed, connected_at, updated_at
		FROM storage_connections WHERE player_id = $1`, playerID,
	).Scan(&c.PlayerID, &c.Kind, &c.URL, &c.Username, &c.PasswordSealed, &c.ConnectedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StorageConnection{}, ErrStorageNotConnected
	}
	if err != nil {
		return StorageConnection{}, fmt.Errorf("find storage connection: %w", err)
	}
	c.ConnectedAt = c.ConnectedAt.UTC()
	c.UpdatedAt = c.UpdatedAt.UTC()
	return c, nil
}
