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
	// PasswordSealed is the application password sealed with the Player id
	// as additional data.
	PasswordSealed []byte
	// ConnectedAt is the first connection and UpdatedAt the last change of
	// the credential, by the Service clock (INV-16).
	ConnectedAt time.Time
	UpdatedAt   time.Time
}

// PutStorageConnection records the storage of a Player, or replaces its
// credential: one row per Player. The dates come from the Service clock;
// an update keeps connected_at and refreshes updated_at. It returns the
// stored row. An unknown Player answers ErrPlayerNotFound.
func (s *Store) PutStorageConnection(ctx context.Context, c StorageConnection) (StorageConnection, error) {
	now := s.now().UTC()
	var out StorageConnection
	err := s.pool.QueryRow(ctx, `
		INSERT INTO storage_connections (player_id, kind, url, username, password_sealed, connected_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
		ON CONFLICT (player_id) DO UPDATE
		SET kind = EXCLUDED.kind, url = EXCLUDED.url, username = EXCLUDED.username,
		    password_sealed = EXCLUDED.password_sealed, updated_at = EXCLUDED.updated_at
		RETURNING player_id::text, kind, url, username, password_sealed, connected_at, updated_at`,
		c.PlayerID, c.Kind, c.URL, c.Username, c.PasswordSealed, now,
	).Scan(&out.PlayerID, &out.Kind, &out.URL, &out.Username, &out.PasswordSealed, &out.ConnectedAt, &out.UpdatedAt)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == foreignKeyViolation {
		return StorageConnection{}, ErrPlayerNotFound
	}
	if err != nil {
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
