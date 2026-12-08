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

// Errors of the synchronisation store.
var (
	ErrUnknownToken   = errors.New("store: unknown device token")
	ErrPlayerNotFound = errors.New("store: player not found")
	ErrBlobMissing    = errors.New("store: version archive missing for this player")
)

// HeadChangedError reports a commit whose base is no longer the Head: the
// Version is kept and a Conflict is open (AD-06, INV-4).
type HeadChangedError struct {
	SaveID     string
	Head       string
	ConflictID string
}

func (e *HeadChangedError) Error() string {
	return fmt.Sprintf("store: head of save %s changed to %s (conflict %s)", e.SaveID, e.Head, e.ConflictID)
}

// Device is an enrolled Device.
type Device struct {
	ID       string
	PlayerID string
	Name     string
}

// NewDevice is a Device to enrol. TokenSHA256 is the digest of the token:
// the store never sees the token itself.
type NewDevice struct {
	// PlayerID is an existing Player, or empty to create one.
	PlayerID    string
	Name        string
	TokenSHA256 []byte
}

// EnrollDevice records a Device, and a new Player when in.PlayerID is empty.
func (s *Store) EnrollDevice(ctx context.Context, in NewDevice) (Device, error) {
	if len(in.TokenSHA256) != 32 {
		return Device{}, errors.New("store: token digest must be 32 bytes")
	}
	deviceID, err := uuid.NewV7()
	if err != nil {
		return Device{}, err
	}
	now := s.now().UTC()
	dev := Device{ID: deviceID.String(), PlayerID: in.PlayerID, Name: in.Name}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if dev.PlayerID == "" {
			playerID, err := uuid.NewV7()
			if err != nil {
				return err
			}
			dev.PlayerID = playerID.String()
			if _, err := tx.Exec(ctx, `INSERT INTO players (id, created_at) VALUES ($1, $2)`, dev.PlayerID, now); err != nil {
				return fmt.Errorf("insert player: %w", err)
			}
		} else {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = $1)`, dev.PlayerID).Scan(&exists); err != nil {
				return fmt.Errorf("find player: %w", err)
			}
			if !exists {
				return ErrPlayerNotFound
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO devices (id, player_id, name, token_sha256, created_at)
			VALUES ($1, $2, $3, $4, $5)`,
			dev.ID, dev.PlayerID, dev.Name, in.TokenSHA256, now)
		if err != nil {
			return fmt.Errorf("insert device: %w", err)
		}
		return nil
	})
	if err != nil {
		return Device{}, err
	}
	return dev, nil
}

// DeviceByToken returns the Device whose token has this digest.
func (s *Store) DeviceByToken(ctx context.Context, tokenSHA256 []byte) (Device, error) {
	var d Device
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, player_id::text, name FROM devices WHERE token_sha256 = $1`, tokenSHA256,
	).Scan(&d.ID, &d.PlayerID, &d.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrUnknownToken
	}
	if err != nil {
		return Device{}, fmt.Errorf("find device: %w", err)
	}
	return d, nil
}

// BlobRecord is a checked archive of a Player.
type BlobRecord struct {
	VersionID       string
	CompressedBytes int64
	SizeBytes       int64
	FileCount       int
}

// RecordBlob records a checked archive. created is false when the Player
// already had it; the first record is kept.
func (s *Store) RecordBlob(ctx context.Context, playerID string, b BlobRecord) (created bool, err error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO blobs (player_id, version_id, compressed_bytes, size_bytes, file_count, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (player_id, version_id) DO NOTHING`,
		playerID, b.VersionID, b.CompressedBytes, b.SizeBytes, b.FileCount, s.now().UTC())
	if err != nil {
		return false, fmt.Errorf("record blob: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Blob returns the archive record of a Player, or ErrBlobMissing.
func (s *Store) Blob(ctx context.Context, playerID, versionID string) (BlobRecord, error) {
	b := BlobRecord{VersionID: versionID}
	err := s.pool.QueryRow(ctx, `
		SELECT compressed_bytes, size_bytes, file_count FROM blobs
		WHERE player_id = $1 AND version_id = $2`, playerID, versionID,
	).Scan(&b.CompressedBytes, &b.SizeBytes, &b.FileCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return BlobRecord{}, ErrBlobMissing
	}
	if err != nil {
		return BlobRecord{}, fmt.Errorf("find blob: %w", err)
	}
	return b, nil
}

// CommitInput asks to make VersionID the Head of the Save of Key.
type CommitInput struct {
	PlayerID          string
	DeviceID          string
	Key               protocol.SaveKey
	VersionID         string
	BaseVersionID     *string
	SessionDurationMS *int64
	// ConflictID attaches the commit to an open Conflict of the Save
	// (INV-18); nil for a plain conditional commit.
	ConflictID *string
}

// CommitResult is a successful commit.
type CommitResult struct {
	SaveID string
	Head   string
	// Changed is false when the Version already was the Head.
	Changed bool
}

// Commit validates a Version in one transaction (AD-06):
//   - the archive of the Version must be recorded for the Player
//     (ErrBlobMissing otherwise);
//   - the Save of the key is created if needed, then locked;
//   - the Version is recorded, immutable;
//   - if it already is the Head, nothing changes;
//   - if the Head is the expected base, a single conditional update makes the
//     Version the Head: it is the only statement that writes a Head;
//   - with a ConflictID naming an open Conflict of this Save and Player
//     whose incoming Version is BaseVersionID, the Version takes the place
//     of that incoming Version (the Player played on from it) and the Head
//     does not move; with an open Conflict whose incoming Version is another
//     one, nothing changes; both answer *HeadChangedError with that Conflict
//     (INV-18). A closed or unknown Conflict leaves the commit to the usual
//     path below;
//   - otherwise the Version stays, a Conflict opposes it to the Head (reused
//     if already open) and Commit returns *HeadChangedError after COMMIT.
//
// A Save without Head has nothing to lose: the Version becomes its Head
// whatever the base. Assumption, to be confirmed by the user: a defensive
// case, since a committed Save always has a Head.
func (s *Store) Commit(ctx context.Context, in CommitInput) (CommitResult, error) {
	var res CommitResult
	var conflict *HeadChangedError
	now := s.now().UTC()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		conflict = nil
		var size int64
		err := tx.QueryRow(ctx,
			`SELECT size_bytes FROM blobs WHERE player_id = $1 AND version_id = $2`,
			in.PlayerID, in.VersionID).Scan(&size)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBlobMissing
		}
		if err != nil {
			return fmt.Errorf("find blob: %w", err)
		}

		newSaveID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO saves (id, player_id, system, title_id, format_family, slot, head_version_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, NULL, $7, $7)
			ON CONFLICT (player_id, system, title_id, format_family, slot) DO NOTHING`,
			newSaveID.String(), in.PlayerID, in.Key.System, in.Key.TitleID, in.Key.FormatFamily, in.Key.Slot, now,
		); err != nil {
			return fmt.Errorf("insert save: %w", err)
		}
		var head *string
		if err := tx.QueryRow(ctx, `
			SELECT id::text, head_version_id FROM saves
			WHERE player_id = $1 AND system = $2 AND title_id = $3 AND format_family = $4 AND slot = $5
			FOR UPDATE`,
			in.PlayerID, in.Key.System, in.Key.TitleID, in.Key.FormatFamily, in.Key.Slot,
		).Scan(&res.SaveID, &head); err != nil {
			return fmt.Errorf("lock save: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO versions (save_id, version_id, player_id, parent_version_id, device_id, session_duration_ms, size_bytes, received_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (save_id, version_id) DO NOTHING`,
			res.SaveID, in.VersionID, in.PlayerID, in.BaseVersionID, in.DeviceID, in.SessionDurationMS, size, now,
		); err != nil {
			return fmt.Errorf("insert version: %w", err)
		}

		if head != nil && *head != in.VersionID {
			attached, err := attachToConflict(ctx, tx, in, res.SaveID)
			if err != nil {
				return err
			}
			if attached != "" {
				conflict = &HeadChangedError{SaveID: res.SaveID, Head: *head, ConflictID: attached}
				return nil
			}
		}

		switch {
		case head != nil && *head == in.VersionID:
			res.Head, res.Changed = in.VersionID, false
			return nil
		case head == nil || sameVersion(head, in.BaseVersionID):
			tag, err := tx.Exec(ctx, `
				UPDATE saves SET head_version_id = $3, updated_at = $4
				WHERE id = $1 AND player_id = $2 AND head_version_id IS NOT DISTINCT FROM $5`,
				res.SaveID, in.PlayerID, in.VersionID, now, head)
			if err != nil {
				return fmt.Errorf("update head: %w", err)
			}
			if tag.RowsAffected() != 1 {
				return errors.New("store: conditional head update matched no row")
			}
			res.Head, res.Changed = in.VersionID, true
			return nil
		}

		conflictID, err := openConflict(ctx, tx, in, res.SaveID, *head, now)
		if err != nil {
			return err
		}
		conflict = &HeadChangedError{SaveID: res.SaveID, Head: *head, ConflictID: conflictID}
		return nil
	})
	if err != nil {
		return CommitResult{}, err
	}
	if conflict != nil {
		return CommitResult{}, conflict
	}
	return res, nil
}

func sameVersion(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// attachToConflict handles the ConflictID of a commit (INV-18). It returns
// the id of the open Conflict the commit answers with, or "" when the
// Conflict is not open for this Save and Player (the usual path applies).
// When the incoming Version of the Conflict is the base of the commit, the
// Version becomes the incoming Version, unless that pair is already open in
// another Conflict, which is then returned unchanged.
func attachToConflict(ctx context.Context, tx pgx.Tx, in CommitInput, saveID string) (string, error) {
	if in.ConflictID == nil {
		return "", nil
	}
	id, err := uuid.Parse(*in.ConflictID)
	if err != nil {
		return "", nil
	}
	var head, incoming string
	err = tx.QueryRow(ctx, `
		SELECT head_version_id, incoming_version_id FROM conflicts
		WHERE id = $1 AND player_id = $2 AND save_id = $3 AND status = 'open'
		FOR UPDATE`,
		id.String(), in.PlayerID, saveID,
	).Scan(&head, &incoming)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find conflict: %w", err)
	}
	if in.BaseVersionID == nil || *in.BaseVersionID != incoming || in.VersionID == incoming {
		return id.String(), nil
	}
	var other string
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM conflicts
		WHERE player_id = $1 AND save_id = $2 AND head_version_id = $3 AND incoming_version_id = $4 AND status = 'open'`,
		in.PlayerID, saveID, head, in.VersionID,
	).Scan(&other)
	if err == nil {
		return other, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("find open conflict: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conflicts SET incoming_version_id = $3
		WHERE id = $1 AND player_id = $2 AND status = 'open'`,
		id.String(), in.PlayerID, in.VersionID,
	); err != nil {
		return "", fmt.Errorf("attach to conflict: %w", err)
	}
	return id.String(), nil
}

// openConflict opens the Conflict between head and the incoming Version, or
// returns the one already open: a repeated push opens no duplicate.
func openConflict(ctx context.Context, tx pgx.Tx, in CommitInput, saveID, head string, now time.Time) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	var conflictID string
	err = tx.QueryRow(ctx, `
		INSERT INTO conflicts (id, player_id, save_id, base_version_id, head_version_id, incoming_version_id, status, opened_by_device_id, opened_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'open', $7, $8)
		ON CONFLICT (save_id, head_version_id, incoming_version_id) WHERE status = 'open' DO NOTHING
		RETURNING id::text`,
		id.String(), in.PlayerID, saveID, in.BaseVersionID, head, in.VersionID, in.DeviceID, now,
	).Scan(&conflictID)
	if err == nil {
		return conflictID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("insert conflict: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM conflicts
		WHERE player_id = $1 AND save_id = $2 AND head_version_id = $3 AND incoming_version_id = $4 AND status = 'open'`,
		in.PlayerID, saveID, head, in.VersionID,
	).Scan(&conflictID)
	if err != nil {
		return "", fmt.Errorf("find open conflict: %w", err)
	}
	return conflictID, nil
}

// Saves returns the Saves of a Player with their Head and open Conflicts.
// Versions of a Conflict are ordered by reception at the Service (INV-16).
func (s *Store) Saves(ctx context.Context, playerID string) ([]protocol.SaveInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, system, title_id, format_family, slot, head_version_id
		FROM saves WHERE player_id = $1
		ORDER BY system, title_id, format_family, slot`, playerID)
	if err != nil {
		return nil, fmt.Errorf("list saves: %w", err)
	}
	saves, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.SaveInfo, error) {
		var si protocol.SaveInfo
		err := r.Scan(&si.SaveID, &si.Key.System, &si.Key.TitleID, &si.Key.FormatFamily, &si.Key.Slot, &si.Head)
		si.OpenConflicts = []protocol.ConflictInfo{}
		return si, err
	})
	if err != nil {
		return nil, fmt.Errorf("list saves: %w", err)
	}
	if saves == nil {
		saves = []protocol.SaveInfo{}
	}
	index := make(map[string]int, len(saves))
	for i, si := range saves {
		index[si.SaveID] = i
	}

	rows, err = s.pool.Query(ctx, `
		SELECT id::text, save_id::text, base_version_id, opened_at
		FROM conflicts WHERE player_id = $1 AND status = 'open'
		ORDER BY opened_at, id`, playerID)
	if err != nil {
		return nil, fmt.Errorf("list conflicts: %w", err)
	}
	type conflictRow struct {
		saveID string
		info   protocol.ConflictInfo
	}
	conflicts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (conflictRow, error) {
		var c conflictRow
		err := r.Scan(&c.info.ConflictID, &c.saveID, &c.info.BaseVersionID, &c.info.OpenedAt)
		c.info.OpenedAt = c.info.OpenedAt.UTC()
		c.info.Versions = []protocol.VersionInfo{}
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("list conflicts: %w", err)
	}
	if len(conflicts) == 0 {
		return saves, nil
	}

	rows, err = s.pool.Query(ctx, `
		SELECT c.id::text, v.version_id, v.parent_version_id, v.device_id::text,
		       v.session_duration_ms, v.received_at, v.size_bytes
		FROM conflicts c
		JOIN versions v ON v.save_id = c.save_id
		                AND v.version_id IN (c.head_version_id, c.incoming_version_id)
		WHERE c.player_id = $1 AND c.status = 'open' AND v.player_id = $1
		ORDER BY v.received_at, v.version_id`, playerID)
	if err != nil {
		return nil, fmt.Errorf("list conflict versions: %w", err)
	}
	type versionRow struct {
		conflictID string
		info       protocol.VersionInfo
	}
	versions, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (versionRow, error) {
		var v versionRow
		err := r.Scan(&v.conflictID, &v.info.VersionID, &v.info.ParentVersionID, &v.info.DeviceID,
			&v.info.SessionDurationMS, &v.info.ReceivedAt, &v.info.SizeBytes)
		v.info.ReceivedAt = v.info.ReceivedAt.UTC()
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("list conflict versions: %w", err)
	}
	byConflict := map[string][]protocol.VersionInfo{}
	for _, v := range versions {
		byConflict[v.conflictID] = append(byConflict[v.conflictID], v.info)
	}
	for _, c := range conflicts {
		i, ok := index[c.saveID]
		if !ok {
			continue
		}
		if vs := byConflict[c.info.ConflictID]; vs != nil {
			c.info.Versions = vs
		}
		saves[i].OpenConflicts = append(saves[i].OpenConflicts, c.info)
	}
	return saves, nil
}
