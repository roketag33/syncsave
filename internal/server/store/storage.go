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

// StorageErrorAuthFailed is the only error of a storage the Service keeps:
// the storage refused the credential (story 8.4).
const StorageErrorAuthFailed = "storage_auth_failed"

// StorageConnection is the storage a Player connected for all their Devices
// (E08-REQ-08). The store never sees the application password: only its
// sealed form, which the caller seals and opens (INV-20).
type StorageConnection struct {
	PlayerID string
	// Kind is protocol.StorageKindWebDAV or protocol.StorageKindGoogleDrive.
	Kind string
	// URL is the base address of the storage, normalised by
	// protocol.ValidateStorageURL.
	URL      string
	Username string
	// PasswordSealed is the application password sealed with
	// player_id|kind|url|username as additional data; for an OAuth kind, the
	// refresh token, sealed with credentials.OAuthStorageAAD.
	PasswordSealed []byte
	// AccountLabel names the account of an OAuth storage for display only
	// (an email address); empty for WebDAV.
	AccountLabel string
	// ConnectedAt is the first connection and UpdatedAt the last change of
	// the credential, by the Service clock (INV-16).
	ConnectedAt time.Time
	UpdatedAt   time.Time
	// ErrorCode is StorageErrorAuthFailed when a Device or the pruning saw
	// the storage refuse this credential, else empty; ErrorAt is when, by
	// the Service clock (story 8.4). PutStorageConnection clears both.
	ErrorCode string
	ErrorAt   *time.Time
}

// PutStorageConnection records the storage of a Player, or replaces its
// credential: one row per Player. The dates come from the Service clock;
// an update keeps connected_at, refreshes updated_at and clears the error
// of the storage. It returns the stored row. An unknown Player answers
// ErrPlayerNotFound. Another kind, address or user name than the stored
// ones, while the Player has an archive kept in their storage
// (blobs.location 'player'), answers ErrStorageChangeUnsupported and
// changes nothing: only the password of such a storage may be replaced
// (follow-up review of story 8.1).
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
			kept, err := archivesKept(ctx, tx, c.PlayerID)
			if err != nil {
				return err
			}
			if kept {
				return ErrStorageChangeUnsupported
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO storage_connections (player_id, kind, url, username, password_sealed, connected_at, updated_at, account_label)
			VALUES ($1, $2, $3, $4, $5, $6, $6, NULLIF($7, ''))
			ON CONFLICT (player_id) DO UPDATE
			SET kind = EXCLUDED.kind, url = EXCLUDED.url, username = EXCLUDED.username,
			    password_sealed = EXCLUDED.password_sealed, updated_at = EXCLUDED.updated_at,
			    error_code = NULL, error_at = NULL, account_label = EXCLUDED.account_label
			RETURNING `+storageColumns,
			c.PlayerID, c.Kind, c.URL, c.Username, c.PasswordSealed, now, c.AccountLabel,
		).Scan(out.fields()...)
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
	out.utc()
	return out, nil
}

// storageColumns are the columns of a StorageConnection, in the order of
// its fields.
const storageColumns = `player_id::text, kind, url, username, password_sealed, connected_at, updated_at,
	COALESCE(error_code, ''), error_at, COALESCE(account_label, '')`

func (c *StorageConnection) fields() []any {
	return []any{&c.PlayerID, &c.Kind, &c.URL, &c.Username, &c.PasswordSealed, &c.ConnectedAt, &c.UpdatedAt,
		&c.ErrorCode, &c.ErrorAt, &c.AccountLabel}
}

func (c *StorageConnection) utc() {
	c.ConnectedAt = c.ConnectedAt.UTC()
	c.UpdatedAt = c.UpdatedAt.UTC()
	if c.ErrorAt != nil {
		t := c.ErrorAt.UTC()
		c.ErrorAt = &t
	}
}

// rowQuerier is a pool or a transaction.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// archivesKept reports whether an archive of the Player is kept in their
// storage (blobs.location 'player').
func archivesKept(ctx context.Context, q rowQuerier, playerID string) (bool, error) {
	var kept bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM blobs WHERE player_id = $1 AND location = 'player')`, playerID,
	).Scan(&kept)
	return kept, err
}

// StorageConnection returns the storage of a Player, or
// ErrStorageNotConnected. Only the row of this Player is read (AD-14).
func (s *Store) StorageConnection(ctx context.Context, playerID string) (StorageConnection, error) {
	var c StorageConnection
	err := s.pool.QueryRow(ctx, `
		SELECT `+storageColumns+` FROM storage_connections WHERE player_id = $1`, playerID,
	).Scan(c.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return StorageConnection{}, ErrStorageNotConnected
	}
	if err != nil {
		return StorageConnection{}, fmt.Errorf("find storage connection: %w", err)
	}
	c.utc()
	return c, nil
}

// MarkStorageError records that the storage of the Player refused the
// credential sealed as sealed (code StorageErrorAuthFailed), by the Service
// clock. Only a row that still holds this very sealed credential is marked:
// a refusal reported late, after a reconnection, does not mark the new
// credential. It reports whether a row was marked; an error already
// recorded keeps its first date.
func (s *Store) MarkStorageError(ctx context.Context, playerID, code string, sealed []byte) (bool, error) {
	if code != StorageErrorAuthFailed {
		return false, fmt.Errorf("mark storage error: unknown code %q", code)
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE storage_connections
		SET error_code = $3, error_at = COALESCE(error_at, $4)
		WHERE player_id = $1 AND password_sealed = $2`,
		playerID, sealed, code, s.now().UTC())
	if err != nil {
		return false, fmt.Errorf("mark storage error: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// StorageArchivesKept reports whether an archive of a Version of the Player
// is kept in their storage: the address and the user name of that storage
// may then not change (ErrStorageChangeUnsupported).
func (s *Store) StorageArchivesKept(ctx context.Context, playerID string) (bool, error) {
	kept, err := archivesKept(ctx, s.pool, playerID)
	if err != nil {
		return false, fmt.Errorf("storage archives kept: %w", err)
	}
	return kept, nil
}
