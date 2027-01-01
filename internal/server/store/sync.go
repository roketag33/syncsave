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
// Version is kept and a Conflict is open (AD-06, INV-4). Resolve returns it
// too when the Head moved since the player chose: the Conflict stays open
// and nothing changes.
type HeadChangedError struct {
	SaveID     string
	Head       string
	ConflictID string
	// ConflictVersions are the two sides of the Conflict: its Head side,
	// then its incoming side.
	ConflictVersions []string
}

func (e *HeadChangedError) Error() string {
	return fmt.Sprintf("store: head of save %s changed to %s (conflict %s)", e.SaveID, e.Head, e.ConflictID)
}

// Device is an enrolled Device.
type Device struct {
	ID       string
	PlayerID string
	Name     string
	// Type is the kind of Device: pc, steam_deck, handheld or android
	// (protocol.DeviceType*); "pc" for a Device of EnrollDevice.
	Type string
}

// lastSeenEvery spaces the writes of devices.last_seen_at: an authenticated
// request stamps it only when it is unset or older than this.
const lastSeenEvery = time.Minute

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
	// The type column defaults to 'pc', the only type of an enrolled Device.
	dev := Device{ID: deviceID.String(), PlayerID: in.PlayerID, Name: in.Name, Type: protocol.DeviceTypePC}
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

// DeviceByToken returns the Device whose token has this digest. The token
// of a removed Device is unknown (E07-REQ-17), and so is the token of a web
// session (story 7.3): a session never acts as a Device on /v1. It stamps the last activity
// of the Device with the Service time (INV-16) when it is unset or older
// than a minute, with one conditional write. The stamp is bookkeeping only:
// its failure does not refuse the request (a read keeps working on a
// database that refuses writes).
func (s *Store) DeviceByToken(ctx context.Context, tokenSHA256 []byte) (Device, error) {
	var d Device
	var lastSeen *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, player_id::text, name, type, last_seen_at FROM devices
		WHERE token_sha256 = $1 AND removed_at IS NULL AND type <> 'web'`, tokenSHA256,
	).Scan(&d.ID, &d.PlayerID, &d.Name, &d.Type, &lastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrUnknownToken
	}
	if err != nil {
		return Device{}, fmt.Errorf("find device: %w", err)
	}
	now := s.now().UTC()
	stale := now.Add(-lastSeenEvery)
	if lastSeen == nil || lastSeen.Before(stale) {
		_, _ = s.pool.Exec(ctx, `
			UPDATE devices SET last_seen_at = $2
			WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < $3)`,
			d.ID, now, stale)
	}
	return d, nil
}

// BlobRecord is a checked archive of a Player.
type BlobRecord struct {
	VersionID       string
	CompressedBytes int64
	SizeBytes       int64
	FileCount       int
	// Location is where the archive is kept (E08-REQ-18):
	// protocol.BlobLocationService, or protocol.BlobLocationPlayer for an
	// archive in the storage of the Player. RecordBlob takes "" as
	// BlobLocationService; Blob always fills it.
	Location string
	// StorageURL and StorageUsername, when one of them is set on an archive
	// kept in the storage of the Player, name the storage the archive was
	// written to (the normalised address): RecordBlob checks, with the row
	// of that storage locked, that the Player still keeps this storage,
	// else answers ErrStorageChanged and records nothing (follow-up review
	// of story 8.4). An empty field is not compared. Blob never fills them.
	StorageURL      string
	StorageUsername string
}

// ErrStorageChanged reports an archive declared in another storage than
// the one the Player keeps now (story 8.4): nothing was recorded.
var ErrStorageChanged = errors.New("store: the archive was written to another storage than the one the player keeps")

// RecordBlob records a checked archive. created is false when the Player
// already had it; the first record is kept, its location included. An
// archive in the storage of the Player that names its storage
// (BlobRecord.StorageURL, StorageUsername) is recorded only while that
// storage is still the one kept, decided under the lock of its row: a
// change of storage (PutStorageConnection) runs either before, and the
// archive is refused with ErrStorageChanged, or after, and then sees the
// archive and refuses the change.
func (s *Store) RecordBlob(ctx context.Context, playerID string, b BlobRecord) (created bool, err error) {
	location := b.Location
	if location == "" {
		location = protocol.BlobLocationService
	}
	if location != protocol.BlobLocationService && location != protocol.BlobLocationPlayer {
		return false, errors.New("store: unknown blob location")
	}
	const insert = `
		INSERT INTO blobs (player_id, version_id, compressed_bytes, size_bytes, file_count, created_at, location)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (player_id, version_id) DO NOTHING`
	args := []any{playerID, b.VersionID, b.CompressedBytes, b.SizeBytes, b.FileCount, s.now().UTC(), location}
	if location != protocol.BlobLocationPlayer || (b.StorageURL == "" && b.StorageUsername == "") {
		tag, err := s.pool.Exec(ctx, insert, args...)
		if err != nil {
			return false, fmt.Errorf("record blob: %w", err)
		}
		return tag.RowsAffected() == 1, nil
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var url, username string
		err := tx.QueryRow(ctx, `
			SELECT url, username FROM storage_connections WHERE player_id = $1 FOR SHARE`, playerID,
		).Scan(&url, &username)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrStorageChanged
		case err != nil:
			return err
		case b.StorageURL != "" && b.StorageURL != url, b.StorageUsername != "" && b.StorageUsername != username:
			return ErrStorageChanged
		}
		tag, err := tx.Exec(ctx, insert, args...)
		if err != nil {
			return err
		}
		created = tag.RowsAffected() == 1
		return nil
	})
	switch {
	case errors.Is(err, ErrStorageChanged):
		return false, err
	case err != nil:
		return false, fmt.Errorf("record blob: %w", err)
	}
	return created, nil
}

// Blob returns the archive record of a Player, or ErrBlobMissing.
func (s *Store) Blob(ctx context.Context, playerID, versionID string) (BlobRecord, error) {
	b := BlobRecord{VersionID: versionID}
	err := s.pool.QueryRow(ctx, `
		SELECT compressed_bytes, size_bytes, file_count, location FROM blobs
		WHERE player_id = $1 AND version_id = $2`, playerID, versionID,
	).Scan(&b.CompressedBytes, &b.SizeBytes, &b.FileCount, &b.Location)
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
	// DenyNew, when set, is the licence code that refuses a Version the
	// Save does not keep yet (INV-15): Commit then answers
	// *UploadDeniedError and writes nothing. A Version already kept by the
	// Save (a restoration) is still validated. Empty: no licence check.
	DenyNew string
}

// CommitResult is a successful commit.
type CommitResult struct {
	SaveID string
	Head   string
	// HeadInfo is the origin of Head.
	HeadInfo *protocol.HeadInfo
	// Changed is false when the Version already was the Head.
	Changed bool
}

// Commit validates a Version in one transaction (AD-06):
//   - the archive of the Version must be recorded for the Player
//     (ErrBlobMissing otherwise);
//   - the Save of the key is created if needed, then locked;
//   - with DenyNew set, a Version the Save does not keep yet is refused
//     with *UploadDeniedError and nothing is written (INV-15);
//   - the Version is recorded, immutable: a Version already recorded in the
//     Save keeps its first reception time, so restoring an older Version
//     (E02-REQ-54) does not make it look new; its archive is no longer
//     marked for deletion;
//   - if it already is the Head, nothing changes;
//   - if the Head is the expected base, advanceHead makes the Version the
//     Head;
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
// A moved Head, a new Conflict and a Version attached to a Conflict advance
// the changes cursor of the Player (AD-17).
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
		if in.DenyNew != "" {
			var kept bool
			if err := tx.QueryRow(ctx,
				`SELECT EXISTS (SELECT 1 FROM versions WHERE save_id = $1 AND version_id = $2)`,
				res.SaveID, in.VersionID,
			).Scan(&kept); err != nil {
				return fmt.Errorf("find version: %w", err)
			}
			if !kept {
				// The transaction rolls back: a Save created above for this
				// commit disappears with it.
				return &UploadDeniedError{Code: in.DenyNew}
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO versions (save_id, version_id, player_id, parent_version_id, device_id, session_duration_ms, size_bytes, received_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (save_id, version_id) DO NOTHING`,
			res.SaveID, in.VersionID, in.PlayerID, in.BaseVersionID, in.DeviceID, in.SessionDurationMS, size, now,
		); err != nil {
			return fmt.Errorf("insert version: %w", err)
		}
		// A Version row names the archive again: SweepBlobs must keep it
		// (AD-20), even if pruning marked it before.
		if _, err := tx.Exec(ctx, `
			UPDATE blobs SET unreferenced_since = NULL
			WHERE player_id = $1 AND version_id = $2 AND unreferenced_since IS NOT NULL`,
			in.PlayerID, in.VersionID,
		); err != nil {
			return fmt.Errorf("keep blob: %w", err)
		}

		if head != nil && *head != in.VersionID {
			attached, moved, sides, err := attachToConflict(ctx, tx, in, res.SaveID)
			if err != nil {
				return err
			}
			if attached != "" {
				if moved {
					if err := bumpCursor(ctx, tx, in.PlayerID, res.SaveID); err != nil {
						return err
					}
				}
				conflict = &HeadChangedError{SaveID: res.SaveID, Head: *head, ConflictID: attached, ConflictVersions: sides}
				return nil
			}
		}

		switch {
		case head != nil && *head == in.VersionID:
			res.Head, res.Changed = in.VersionID, false
			res.HeadInfo, err = headInfo(ctx, tx, in.PlayerID, res.SaveID, in.VersionID)
			return err
		case head == nil || sameVersion(head, in.BaseVersionID):
			if err := advanceHead(ctx, tx, in.PlayerID, res.SaveID, head, in.VersionID, now); err != nil {
				return err
			}
			if err := bumpCursor(ctx, tx, in.PlayerID, res.SaveID); err != nil {
				return err
			}
			res.Head, res.Changed = in.VersionID, true
			res.HeadInfo, err = headInfo(ctx, tx, in.PlayerID, res.SaveID, in.VersionID)
			return err
		}

		conflictID, opened, err := openConflict(ctx, tx, in, res.SaveID, *head, now)
		if err != nil {
			return err
		}
		if opened {
			if err := bumpCursor(ctx, tx, in.PlayerID, res.SaveID); err != nil {
				return err
			}
		}
		conflict = &HeadChangedError{SaveID: res.SaveID, Head: *head, ConflictID: conflictID, ConflictVersions: []string{*head, in.VersionID}}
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

// headInfo reads the origin of a Version of a Save: its first commit there.
func headInfo(ctx context.Context, q querier, playerID, saveID, versionID string) (*protocol.HeadInfo, error) {
	var h protocol.HeadInfo
	if err := q.QueryRow(ctx, `
		SELECT v.device_id::text, d.name, v.received_at
		FROM versions v
		JOIN devices d ON d.id = v.device_id AND d.player_id = $1
		WHERE v.player_id = $1 AND v.save_id = $2 AND v.version_id = $3`,
		playerID, saveID, versionID,
	).Scan(&h.DeviceID, &h.DeviceName, &h.ReceivedAt); err != nil {
		return nil, fmt.Errorf("read head origin: %w", err)
	}
	h.ReceivedAt = h.ReceivedAt.UTC()
	return &h, nil
}

func sameVersion(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// advanceHead makes newHead the Head of the Save if its Head is still head.
// It holds the only statement of the Service that writes a Head (AD-06):
// Commit and Resolve both go through it, under the row lock of the Save. A
// Head that moved in between matches no row and fails the transaction: the
// conditional update never replaces a Head it did not see (INV-3, INV-4).
//
// It also stamps versions.last_head_at of the new Head with the Service
// time: pruning keeps a Version that became the Head in the last
// KeepVersionsYoungerThan, so that a restored or chosen old Version is not
// pruned as soon as it is passed (AD-04, INV-8). A Version committed as the
// Head gets its reception time, which changes nothing for it. Service time
// only (INV-6, INV-16).
func advanceHead(ctx context.Context, tx pgx.Tx, playerID, saveID string, head *string, newHead string, now time.Time) error {
	tag, err := tx.Exec(ctx, `
		UPDATE saves SET head_version_id = $3, updated_at = $4
		WHERE id = $1 AND player_id = $2 AND head_version_id IS NOT DISTINCT FROM $5`,
		saveID, playerID, newHead, now, head)
	if err != nil {
		return fmt.Errorf("update head: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("store: conditional head update matched no row")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE versions SET last_head_at = $4
		WHERE save_id = $1 AND player_id = $2 AND version_id = $3`,
		saveID, playerID, newHead, now); err != nil {
		return fmt.Errorf("stamp head time: %w", err)
	}
	return nil
}

// bumpCursor advances the changes cursor of the Player and stamps the Save
// with it (AD-17). It runs last in its transaction: the locks are always
// taken on the Save row, then on Conflicts, then on the Player row, so that
// two writers never wait on each other in a cycle. The row lock of the
// Player orders the writers of one Player until COMMIT, so a reader never
// sees a cursor value whose earlier values are not committed yet.
func bumpCursor(ctx context.Context, tx pgx.Tx, playerID, saveID string) error {
	var seq int64
	if err := tx.QueryRow(ctx,
		`UPDATE players SET change_seq = change_seq + 1 WHERE id = $1 RETURNING change_seq`, playerID,
	).Scan(&seq); err != nil {
		return fmt.Errorf("advance changes cursor: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE saves SET change_seq = $3 WHERE id = $1 AND player_id = $2`, saveID, playerID, seq)
	if err != nil {
		return fmt.Errorf("stamp save change: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("store: changed save not found")
	}
	return nil
}

// attachToConflict handles the ConflictID of a commit (INV-18). It returns
// the id of the open Conflict the commit answers with, or "" when the
// Conflict is not open for this Save and Player (the usual path applies).
// When the incoming Version of the Conflict is the base of the commit, the
// Version becomes the incoming Version (moved is then true), unless that
// pair is already open in another Conflict, which is then returned
// unchanged. sides are the Head side and the incoming side of the returned
// Conflict after the call: a Version not among them did not join it.
func attachToConflict(ctx context.Context, tx pgx.Tx, in CommitInput, saveID string) (id string, moved bool, sides []string, err error) {
	if in.ConflictID == nil {
		return "", false, nil, nil
	}
	parsed, err := uuid.Parse(*in.ConflictID)
	if err != nil {
		return "", false, nil, nil
	}
	id = parsed.String()
	var head, incoming string
	err = tx.QueryRow(ctx, `
		SELECT head_version_id, incoming_version_id FROM conflicts
		WHERE id = $1 AND player_id = $2 AND save_id = $3 AND status = 'open'
		FOR UPDATE`,
		id, in.PlayerID, saveID,
	).Scan(&head, &incoming)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil, nil
	}
	if err != nil {
		return "", false, nil, fmt.Errorf("find conflict: %w", err)
	}
	if in.BaseVersionID == nil || *in.BaseVersionID != incoming || in.VersionID == incoming {
		return id, false, []string{head, incoming}, nil
	}
	var other string
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM conflicts
		WHERE player_id = $1 AND save_id = $2 AND head_version_id = $3 AND incoming_version_id = $4 AND status = 'open'`,
		in.PlayerID, saveID, head, in.VersionID,
	).Scan(&other)
	if err == nil {
		return other, false, []string{head, in.VersionID}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil, fmt.Errorf("find open conflict: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conflicts SET incoming_version_id = $3
		WHERE id = $1 AND player_id = $2 AND status = 'open'`,
		id, in.PlayerID, in.VersionID,
	); err != nil {
		return "", false, nil, fmt.Errorf("attach to conflict: %w", err)
	}
	return id, true, []string{head, in.VersionID}, nil
}

// openConflict opens the Conflict between head and the incoming Version, or
// returns the one already open: a repeated push opens no duplicate. opened
// is true when a new Conflict row was created.
func openConflict(ctx context.Context, tx pgx.Tx, in CommitInput, saveID, head string, now time.Time) (conflictID string, opened bool, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", false, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO conflicts (id, player_id, save_id, base_version_id, head_version_id, incoming_version_id, status, opened_by_device_id, opened_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'open', $7, $8)
		ON CONFLICT (save_id, head_version_id, incoming_version_id) WHERE status = 'open' DO NOTHING
		RETURNING id::text`,
		id.String(), in.PlayerID, saveID, in.BaseVersionID, head, in.VersionID, in.DeviceID, now,
	).Scan(&conflictID)
	if err == nil {
		return conflictID, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("insert conflict: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM conflicts
		WHERE player_id = $1 AND save_id = $2 AND head_version_id = $3 AND incoming_version_id = $4 AND status = 'open'`,
		in.PlayerID, saveID, head, in.VersionID,
	).Scan(&conflictID)
	if err != nil {
		return "", false, fmt.Errorf("find open conflict: %w", err)
	}
	return conflictID, false, nil
}

// Saves returns the Saves of a Player with their Head and open Conflicts.
// Versions of a Conflict are ordered by reception at the Service (INV-16).
func (s *Store) Saves(ctx context.Context, playerID string) ([]protocol.SaveInfo, error) {
	return readSaves(ctx, s.pool, playerID, allSaves)
}

// querier runs queries on the pool or in a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// allSaves asks readSaves for every Save: change_seq is never negative.
const allSaves int64 = -1

// readSaves returns the Saves of a Player whose change_seq is above after
// (allSaves for every Save), ordered by key, with their Head, its origin and
// their open Conflicts; each Version of a Conflict carries the name of its Device and
// the location of its archive (E08-REQ-18).
// Every query filters on the Player (AD-14). Run it in a REPEATABLE READ
// transaction for a consistent picture.
func readSaves(ctx context.Context, q querier, playerID string, after int64) ([]protocol.SaveInfo, error) {
	rows, err := q.Query(ctx, `
		SELECT s.id::text, s.system, s.title_id, s.format_family, s.slot, s.head_version_id,
		       v.device_id::text, d.name, v.received_at
		FROM saves s
		LEFT JOIN versions v ON v.save_id = s.id AND v.version_id = s.head_version_id AND v.player_id = $1
		LEFT JOIN devices d ON d.id = v.device_id AND d.player_id = $1
		WHERE s.player_id = $1 AND s.change_seq > $2
		ORDER BY s.system, s.title_id, s.format_family, s.slot`, playerID, after)
	if err != nil {
		return nil, fmt.Errorf("list saves: %w", err)
	}
	saves, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.SaveInfo, error) {
		var si protocol.SaveInfo
		var deviceID, deviceName *string
		var receivedAt *time.Time
		err := r.Scan(&si.SaveID, &si.Key.System, &si.Key.TitleID, &si.Key.FormatFamily, &si.Key.Slot, &si.Head,
			&deviceID, &deviceName, &receivedAt)
		if deviceID != nil && deviceName != nil && receivedAt != nil {
			si.HeadInfo = &protocol.HeadInfo{DeviceID: *deviceID, DeviceName: *deviceName, ReceivedAt: receivedAt.UTC()}
		}
		si.OpenConflicts = []protocol.ConflictInfo{}
		return si, err
	})
	if err != nil {
		return nil, fmt.Errorf("list saves: %w", err)
	}
	if len(saves) == 0 {
		return []protocol.SaveInfo{}, nil
	}
	index := make(map[string]int, len(saves))
	for i, si := range saves {
		index[si.SaveID] = i
	}

	rows, err = q.Query(ctx, `
		SELECT c.id::text, c.save_id::text, c.base_version_id, c.opened_at
		FROM conflicts c
		JOIN saves s ON s.id = c.save_id AND s.player_id = $1
		WHERE c.player_id = $1 AND c.status = 'open' AND s.change_seq > $2
		ORDER BY c.opened_at, c.id`, playerID, after)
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

	rows, err = q.Query(ctx, `
		SELECT c.id::text, v.version_id, v.parent_version_id, v.device_id::text, d.name,
		       v.session_duration_ms, v.received_at, v.size_bytes,
		       COALESCE(b.location, 'service')
		FROM conflicts c
		JOIN saves s ON s.id = c.save_id AND s.player_id = $1
		JOIN versions v ON v.save_id = c.save_id
		                AND v.version_id IN (c.head_version_id, c.incoming_version_id)
		JOIN devices d ON d.id = v.device_id AND d.player_id = $1
		LEFT JOIN blobs b ON b.player_id = $1 AND b.version_id = v.version_id
		WHERE c.player_id = $1 AND c.status = 'open' AND v.player_id = $1 AND s.change_seq > $2
		ORDER BY v.received_at, v.version_id`, playerID, after)
	if err != nil {
		return nil, fmt.Errorf("list conflict versions: %w", err)
	}
	type versionRow struct {
		conflictID string
		info       protocol.VersionInfo
	}
	versions, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (versionRow, error) {
		var v versionRow
		err := r.Scan(&v.conflictID, &v.info.VersionID, &v.info.ParentVersionID, &v.info.DeviceID, &v.info.DeviceName,
			&v.info.SessionDurationMS, &v.info.ReceivedAt, &v.info.SizeBytes, &v.info.BlobLocation)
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
