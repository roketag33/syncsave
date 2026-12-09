package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrCatalogNotNewer: a different catalogue with this version, or a higher
// one, is already published (E03-REQ-12: catalogues only move forward).
var ErrCatalogNotNewer = errors.New("store: catalogue not newer than the published one")

// ErrNoCatalog: no catalogue was published yet.
var ErrNoCatalog = errors.New("store: no catalogue published")

// catalogLockKey is the pg_advisory_xact_lock key under which catalogues are
// published one at a time ("CATALOGS" in ASCII), distinct from
// migrationLockKey and pruneLockKey.
const catalogLockKey int64 = 0x434154414C4F4753

// CatalogRecord is a signed catalogue, already checked by the caller.
type CatalogRecord struct {
	// Version is the catalog_version of the catalogue, at least 1.
	Version int
	// KeyID is the key_id of the key that signed it.
	KeyID string
	// Envelope is the signed envelope, kept byte for byte.
	Envelope []byte
	// PublishedAt comes from the Service clock; set by the store.
	PublishedAt time.Time
}

// PublishCatalog keeps a checked catalogue (E03-REQ-05). It returns false,
// nil when the same envelope is already published under this version, and
// ErrCatalogNotNewer when another catalogue holds this version or a higher
// one. Publications are serialised by an advisory lock.
func (s *Store) PublishCatalog(ctx context.Context, rec CatalogRecord) (bool, error) {
	if rec.Version < 1 {
		return false, fmt.Errorf("store: catalog_version %d is below 1", rec.Version)
	}
	stored := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, catalogLockKey); err != nil {
			return fmt.Errorf("lock catalogues: %w", err)
		}
		var same []byte
		err := tx.QueryRow(ctx, `SELECT envelope FROM catalogs WHERE catalog_version = $1`, rec.Version).Scan(&same)
		switch {
		case err == nil:
			if bytes.Equal(same, rec.Envelope) {
				return nil
			}
			return ErrCatalogNotNewer
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("read catalogue: %w", err)
		}
		var highest *int32
		if err := tx.QueryRow(ctx, `SELECT max(catalog_version) FROM catalogs`).Scan(&highest); err != nil {
			return fmt.Errorf("read catalogues: %w", err)
		}
		if highest != nil && int(*highest) >= rec.Version {
			return ErrCatalogNotNewer
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO catalogs (catalog_version, key_id, envelope, published_at) VALUES ($1, $2, $3, $4)`,
			rec.Version, rec.KeyID, rec.Envelope, s.now().UTC(),
		); err != nil {
			return fmt.Errorf("insert catalogue: %w", err)
		}
		stored = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return stored, nil
}

// LatestCatalog returns the published catalogue of the highest version, or
// ErrNoCatalog.
func (s *Store) LatestCatalog(ctx context.Context) (CatalogRecord, error) {
	var (
		rec     CatalogRecord
		version int32
	)
	err := s.pool.QueryRow(ctx,
		`SELECT catalog_version, key_id, envelope, published_at FROM catalogs ORDER BY catalog_version DESC LIMIT 1`,
	).Scan(&version, &rec.KeyID, &rec.Envelope, &rec.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CatalogRecord{}, ErrNoCatalog
	}
	if err != nil {
		return CatalogRecord{}, fmt.Errorf("read latest catalogue: %w", err)
	}
	rec.Version = int(version)
	rec.PublishedAt = rec.PublishedAt.UTC()
	return rec, nil
}
