package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Errors of the resolution of Conflicts and of the history.
var (
	ErrConflictNotFound = errors.New("store: conflict not found for this player")
	ErrConflictClosed   = errors.New("store: conflict already resolved")
	ErrInvalidChoice    = errors.New("store: the chosen version is not one of the conflict")
	ErrSaveNotFound     = errors.New("store: save not found for this player")
)

const (
	// KeepLatestVersions is how many of the latest Versions of a Save
	// pruning always keeps (AD-04, INV-8, OQ-14).
	KeepLatestVersions = 10
	// KeepVersionsYoungerThan keeps every Version received less than 30
	// days ago, by the Service clock (AD-04, AD-16).
	KeepVersionsYoungerThan = 30 * 24 * time.Hour
)

// pruneLockKey is the pg_try_advisory_xact_lock key under which one Service
// instance prunes a Save at a time ("PRUNEHIS" in ASCII). It differs from
// migrationLockKey.
const pruneLockKey int64 = 0x5052554E45484953

// ResolveInput is the choice of the player for an open Conflict (INV-5).
type ResolveInput struct {
	PlayerID   string
	DeviceID   string
	ConflictID string
	// VersionID is the chosen Version: the Head of the Conflict or its
	// incoming Version.
	VersionID string
	// BaseVersionID is the Head of the Save the Device saw; a Head that
	// moved since refuses the resolution.
	BaseVersionID *string
}

// ResolveResult is a resolved Conflict and the Head of its Save.
type ResolveResult struct {
	SaveID     string
	ConflictID string
	Head       string
}

// Resolve closes an open Conflict with the Version the player chose, in one
// transaction:
//   - the Conflict must belong to the Player (ErrConflictNotFound);
//   - the Save, then the Conflict, are locked (the lock order of Commit);
//   - a closed Conflict answers ErrConflictClosed, a Version that is neither
//     the Head nor the incoming Version of the Conflict ErrInvalidChoice;
//   - when the Head of the Save is not BaseVersionID, nothing changes and
//     Resolve returns *HeadChangedError with the current Head: the player
//     chose without seeing the latest Head (INV-3);
//   - otherwise advanceHead makes the chosen Version the Head unless it
//     already is, the Conflict is marked resolved with the Service time,
//     the Device and the chosen Version, and the changes cursor advances.
//
// No Version is deleted: both Versions of the Conflict stay in the history
// (INV-4, INV-8). Other open Conflicts of the Save stay open: only an
// explicit choice closes a Conflict (INV-5).
func (s *Store) Resolve(ctx context.Context, in ResolveInput) (ResolveResult, error) {
	parsed, err := uuid.Parse(in.ConflictID)
	if err != nil {
		return ResolveResult{}, ErrConflictNotFound
	}
	conflictID := parsed.String()
	now := s.now().UTC()
	var res ResolveResult
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var saveID string
		err := tx.QueryRow(ctx,
			`SELECT save_id::text FROM conflicts WHERE id = $1 AND player_id = $2`,
			conflictID, in.PlayerID,
		).Scan(&saveID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflictNotFound
		}
		if err != nil {
			return fmt.Errorf("find conflict: %w", err)
		}
		var head *string
		if err := tx.QueryRow(ctx,
			`SELECT head_version_id FROM saves WHERE id = $1 AND player_id = $2 FOR UPDATE`,
			saveID, in.PlayerID,
		).Scan(&head); err != nil {
			return fmt.Errorf("lock save: %w", err)
		}
		var status, conflictHead, incoming string
		err = tx.QueryRow(ctx, `
			SELECT status, head_version_id, incoming_version_id FROM conflicts
			WHERE id = $1 AND player_id = $2 AND save_id = $3
			FOR UPDATE`,
			conflictID, in.PlayerID, saveID,
		).Scan(&status, &conflictHead, &incoming)
		if errors.Is(err, pgx.ErrNoRows) {
			// Read without a lock above, then deleted by PruneHistory, which
			// deletes resolved Conflicts only: it was closed meanwhile.
			return ErrConflictClosed
		}
		if err != nil {
			return fmt.Errorf("lock conflict: %w", err)
		}
		switch {
		case status != "open":
			return ErrConflictClosed
		case in.VersionID != conflictHead && in.VersionID != incoming:
			return ErrInvalidChoice
		case !sameVersion(head, in.BaseVersionID):
			current := ""
			if head != nil {
				current = *head
			}
			return &HeadChangedError{SaveID: saveID, Head: current, ConflictID: conflictID, ConflictVersions: []string{conflictHead, incoming}}
		}
		if head == nil || *head != in.VersionID {
			if err := advanceHead(ctx, tx, in.PlayerID, saveID, head, in.VersionID, now); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `
			UPDATE conflicts
			SET status = 'resolved', resolved_at = $3, resolved_by_device_id = $4, resolved_version_id = $5
			WHERE id = $1 AND player_id = $2 AND status = 'open'`,
			conflictID, in.PlayerID, now, in.DeviceID, in.VersionID)
		if err != nil {
			return fmt.Errorf("resolve conflict: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return errors.New("store: open conflict matched no row")
		}
		if err := bumpCursor(ctx, tx, in.PlayerID, saveID); err != nil {
			return err
		}
		res = ResolveResult{SaveID: saveID, ConflictID: conflictID, Head: in.VersionID}
		return nil
	})
	if err != nil {
		return ResolveResult{}, err
	}
	return res, nil
}

// readOnlySnapshot opens a REPEATABLE READ, READ ONLY transaction: every
// query in it sees the same committed state.
var readOnlySnapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// Changes answers the changes feed of a Player (AD-17): the Saves whose
// Head, open Conflicts or resolutions changed after the cursor since, with
// their open Conflicts, in the shape and order of Saves. Cursor is the
// position of the Player now. Full is true, and every Save is listed, when
// since is 0 or below, or beyond the cursor of the Service (a Service
// restored from an older copy). All of it is read from one snapshot, so a
// change is never skipped between two calls.
func (s *Store) Changes(ctx context.Context, playerID string, since int64) (protocol.ChangesResponse, error) {
	var out protocol.ChangesResponse
	err := pgx.BeginTxFunc(ctx, s.pool, readOnlySnapshot, func(tx pgx.Tx) error {
		var cursor int64
		err := tx.QueryRow(ctx, `SELECT change_seq FROM players WHERE id = $1`, playerID).Scan(&cursor)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPlayerNotFound
		}
		if err != nil {
			return fmt.Errorf("read changes cursor: %w", err)
		}
		full := since <= 0 || since > cursor
		after := since
		if full {
			after = allSaves
		}
		saves, err := readSaves(ctx, tx, playerID, after)
		if err != nil {
			return err
		}
		out = protocol.ChangesResponse{Cursor: strconv.FormatInt(cursor, 10), Full: full, Saves: saves}
		return nil
	})
	if err != nil {
		return protocol.ChangesResponse{}, err
	}
	return out, nil
}

// History returns every Version the Service keeps for a Save of the Player
// (AD-04), newest reception first, then by version id, each with the name
// of its Device and whether it is the Head or in an open Conflict, which
// pruning never removes (INV-8), and where its archive is kept
// (E08-REQ-18). A Save of another Player, unknown, or a malformed id
// answers ErrSaveNotFound.
func (s *Store) History(ctx context.Context, playerID, saveID string) (protocol.HistoryResponse, error) {
	parsed, err := uuid.Parse(saveID)
	if err != nil {
		return protocol.HistoryResponse{}, ErrSaveNotFound
	}
	var out protocol.HistoryResponse
	err = pgx.BeginTxFunc(ctx, s.pool, readOnlySnapshot, func(tx pgx.Tx) error {
		out = protocol.HistoryResponse{}
		err := tx.QueryRow(ctx, `
			SELECT id::text, system, title_id, format_family, slot, head_version_id
			FROM saves WHERE id = $1 AND player_id = $2`,
			parsed.String(), playerID,
		).Scan(&out.SaveID, &out.Key.System, &out.Key.TitleID, &out.Key.FormatFamily, &out.Key.Slot, &out.Head)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSaveNotFound
		}
		if err != nil {
			return fmt.Errorf("find save: %w", err)
		}
		rows, err := tx.Query(ctx, `
			SELECT v.version_id, v.parent_version_id, v.device_id::text, d.name,
			       v.session_duration_ms, v.received_at, v.size_bytes,
			       EXISTS (
			           SELECT 1 FROM conflicts c
			           WHERE c.save_id = v.save_id AND c.player_id = $2 AND c.status = 'open'
			             AND v.version_id IN (c.head_version_id, c.incoming_version_id)
			       ),
			       COALESCE(b.location, 'service')
			FROM versions v
			JOIN devices d ON d.id = v.device_id AND d.player_id = $2
			LEFT JOIN blobs b ON b.player_id = $2 AND b.version_id = v.version_id
			WHERE v.save_id = $1 AND v.player_id = $2
			ORDER BY v.received_at DESC, v.version_id DESC`,
			out.SaveID, playerID)
		if err != nil {
			return fmt.Errorf("list versions: %w", err)
		}
		versions, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (protocol.HistoryVersion, error) {
			var v protocol.HistoryVersion
			err := r.Scan(&v.VersionID, &v.ParentVersionID, &v.DeviceID, &v.DeviceName,
				&v.SessionDurationMS, &v.ReceivedAt, &v.SizeBytes, &v.InOpenConflict, &v.BlobLocation)
			v.ReceivedAt = v.ReceivedAt.UTC()
			v.Head = out.Head != nil && *out.Head == v.VersionID
			return v, err
		})
		if err != nil {
			return fmt.Errorf("list versions: %w", err)
		}
		if versions == nil {
			versions = []protocol.HistoryVersion{}
		}
		out.Versions = versions
		return nil
	})
	if err != nil {
		return protocol.HistoryResponse{}, err
	}
	return out, nil
}

// PruneStats counts what PruneHistory removed: the Saves that lost at least
// one Version, and the Version rows removed.
type PruneStats struct {
	Saves    int
	Versions int
}

// PruneHistory removes the Versions the Service no longer keeps (AD-04,
// INV-8). It keeps, for each Save, the KeepLatestVersions latest Versions
// (by reception, then version id), every Version received less than
// KeepVersionsYoungerThan ago by the Service clock, every Version that
// became the Head less than KeepVersionsYoungerThan ago (last_head_at: a
// restored or chosen old Version), the Head, and every Version of an open
// Conflict of the Save; it removes the others.
//
// Each Save with more than KeepLatestVersions Versions is pruned in its own
// transaction, under pg_try_advisory_xact_lock(pruneLockKey) (a Save is
// skipped while another instance prunes) and the row lock of the Save, so
// that no commit or resolution moves the Head meanwhile. The resolved
// Conflicts that name a removed Version are deleted first (the foreign keys
// require it; an open Conflict never names one). An archive that no Version
// row of the Player names any more is marked with the Service time:
// SweepBlobs deletes it after a grace period, never at once (AD-20).
//
// A failure on one Save does not stop the others; the errors are joined.
func (s *Store) PruneHistory(ctx context.Context) (PruneStats, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT save_id::text FROM versions
		GROUP BY save_id HAVING count(*) > $1
		ORDER BY save_id`, KeepLatestVersions)
	if err != nil {
		return PruneStats{}, fmt.Errorf("find saves to prune: %w", err)
	}
	saveIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return PruneStats{}, fmt.Errorf("find saves to prune: %w", err)
	}
	var stats PruneStats
	var errs []error
	for _, saveID := range saveIDs {
		if err := ctx.Err(); err != nil {
			return stats, errors.Join(append(errs, err)...)
		}
		removed, err := s.pruneSave(ctx, saveID)
		if err != nil {
			errs = append(errs, fmt.Errorf("prune save %s: %w", saveID, err))
			continue
		}
		if removed > 0 {
			stats.Saves++
			stats.Versions += removed
		}
	}
	return stats, errors.Join(errs...)
}

// pruneSave prunes one Save and returns the number of Version rows removed.
func (s *Store) pruneSave(ctx context.Context, saveID string) (int, error) {
	now := s.now().UTC()
	cutoff := now.Add(-KeepVersionsYoungerThan)
	removed := 0
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		removed = 0
		var locked bool
		if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, pruneLockKey).Scan(&locked); err != nil {
			return fmt.Errorf("take prune lock: %w", err)
		}
		if !locked {
			return nil
		}
		var playerID string
		var head *string
		err := tx.QueryRow(ctx,
			`SELECT player_id::text, head_version_id FROM saves WHERE id = $1 FOR UPDATE`, saveID,
		).Scan(&playerID, &head)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock save: %w", err)
		}
		rows, err := tx.Query(ctx, `
			SELECT ranked.version_id FROM (
			    SELECT v.version_id, v.received_at, v.last_head_at,
			           row_number() OVER (ORDER BY v.received_at DESC, v.version_id DESC) AS recency
			    FROM versions v
			    WHERE v.save_id = $1 AND v.player_id = $2
			) ranked
			WHERE ranked.recency > $3
			  AND ranked.received_at < $4
			  AND (ranked.last_head_at IS NULL OR ranked.last_head_at < $4)
			  AND ranked.version_id IS DISTINCT FROM $5
			  AND NOT EXISTS (
			      SELECT 1 FROM conflicts c
			      WHERE c.save_id = $1 AND c.player_id = $2 AND c.status = 'open'
			        AND ranked.version_id IN (c.head_version_id, c.incoming_version_id)
			  )
			ORDER BY ranked.version_id`,
			saveID, playerID, KeepLatestVersions, cutoff, head)
		if err != nil {
			return fmt.Errorf("find versions to prune: %w", err)
		}
		victims, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("find versions to prune: %w", err)
		}
		if len(victims) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM conflicts
			WHERE save_id = $1 AND player_id = $2 AND status <> 'open'
			  AND (head_version_id = ANY($3) OR incoming_version_id = ANY($3))`,
			saveID, playerID, victims,
		); err != nil {
			return fmt.Errorf("delete resolved conflicts: %w", err)
		}
		tag, err := tx.Exec(ctx,
			`DELETE FROM versions WHERE save_id = $1 AND player_id = $2 AND version_id = ANY($3)`,
			saveID, playerID, victims)
		if err != nil {
			return fmt.Errorf("delete versions: %w", err)
		}
		removed = int(tag.RowsAffected())
		// The grace period counts from the removal of the last row that
		// names the archive: a mark left by an earlier pass is renewed.
		if _, err := tx.Exec(ctx, `
			UPDATE blobs b SET unreferenced_since = $3
			WHERE b.player_id = $1 AND b.version_id = ANY($2)
			  AND NOT EXISTS (
			      SELECT 1 FROM versions v
			      WHERE v.player_id = b.player_id AND v.version_id = b.version_id
			  )`,
			playerID, victims, now,
		); err != nil {
			return fmt.Errorf("mark unreferenced blobs: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}

// SweptBlob is an archive record deleted by SweepBlobs, whose file the
// caller deletes from the blob store.
type SweptBlob struct {
	PlayerID  string
	VersionID string
}

// SweepBlobs deletes the records of the archives that pruning marked more
// than grace ago, by the Service clock, and that no Version row names
// again, and returns them. The caller then deletes their files (AD-20: the
// file of an archive outlives the row of its last Version by at least the
// grace period, so a database dump never names a missing archive). An
// archive never committed, or named again by a Version row, is kept. Only
// archives at the Service are swept: a record whose archive is in the
// storage of the Player (location 'player') is never returned, since the
// Service never deletes anything there (story 8.3 prunes it).
//
// Each archive is deleted by its own statement, a short transaction: a
// commit that names an archive again while the pass runs makes only that
// deletion fail on the foreign key of versions (23503); that archive stays
// (the commit cleared its mark) and the pass goes on with the others. Other
// failures are joined and returned with the archives already swept, whose
// files the caller still deletes.
func (s *Store) SweepBlobs(ctx context.Context, grace time.Duration) ([]SweptBlob, error) {
	cutoff := s.now().UTC().Add(-grace)
	rows, err := s.pool.Query(ctx, `
		SELECT b.player_id::text, b.version_id FROM blobs b
		WHERE b.unreferenced_since < $1 AND b.location = 'service'
		  AND NOT EXISTS (
		      SELECT 1 FROM versions v
		      WHERE v.player_id = b.player_id AND v.version_id = b.version_id
		  )
		ORDER BY b.player_id, b.version_id`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("sweep blobs: %w", err)
	}
	candidates, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SweptBlob, error) {
		var b SweptBlob
		err := r.Scan(&b.PlayerID, &b.VersionID)
		return b, err
	})
	if err != nil {
		return nil, fmt.Errorf("sweep blobs: %w", err)
	}
	swept := []SweptBlob{}
	var errs []error
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return swept, errors.Join(append(errs, err)...)
		}
		tag, err := s.pool.Exec(ctx, `
			DELETE FROM blobs b
			WHERE b.player_id = $1 AND b.version_id = $2 AND b.unreferenced_since < $3
			  AND b.location = 'service'
			  AND NOT EXISTS (
			      SELECT 1 FROM versions v
			      WHERE v.player_id = b.player_id AND v.version_id = b.version_id
			  )`, c.PlayerID, c.VersionID, cutoff)
		var pe *pgconn.PgError
		switch {
		case errors.As(err, &pe) && pe.Code == foreignKeyViolation:
			// A concurrent commit names the archive again: it stays.
			continue
		case err != nil:
			errs = append(errs, fmt.Errorf("sweep blob %s: %w", c.VersionID, err))
		case tag.RowsAffected() == 1:
			swept = append(swept, c)
		}
	}
	return swept, errors.Join(errs...)
}

// PlayerSweepStats counts what SweepPlayerBlobs did: the archives deleted
// from the storage of their Player, whose records are gone, and those whose
// deletion failed, whose records stay for the next pass.
type PlayerSweepStats struct {
	Deleted int
	Failed  int
}

// errSweepSkipped ends the transaction of an archive that is no longer a
// candidate (named again, or being committed): nothing is deleted.
var errSweepSkipped = errors.New("store: archive no longer swept")

// SweepPlayerBlobs deletes the archives kept in the storage of their
// Player (location 'player') that pruning marked more than grace ago, by
// the Service clock, and that no Version row names again (E08-REQ-27,
// AD-20). For each one, in its own transaction, the record is locked
// (SELECT … FOR UPDATE SKIP LOCKED, under the same conditions), del deletes
// the archive from the storage of the Player, then the record is deleted:
// the record goes only after a deletion del reports as done (a missing
// file included). While the lock is held, a commit that names the archive
// again waits, then fails on the foreign key of versions, and its Device
// sends the archive again; a commit in progress makes the record skipped
// (SKIP LOCKED). del failing keeps the record, which is tried again at the
// next pass (E08-REQ-29); its errors are joined and returned. A foreign key
// violation on the deletion of the record keeps it and is returned as an
// error: the archive is already gone from the storage. A commit that
// clears the mark of the record after the candidates were listed makes the
// locking SELECT skip it (its WHERE is checked again on the updated row).
// Archives at the Service are never given to del (SweepBlobs sweeps them).
func (s *Store) SweepPlayerBlobs(ctx context.Context, grace time.Duration, del func(context.Context, SweptBlob) error) (PlayerSweepStats, error) {
	var stats PlayerSweepStats
	if del == nil {
		return stats, errors.New("store: sweeping the storage of the players needs a delete function")
	}
	cutoff := s.now().UTC().Add(-grace)
	rows, err := s.pool.Query(ctx, `
		SELECT b.player_id::text, b.version_id FROM blobs b
		WHERE b.unreferenced_since < $1 AND b.location = 'player'
		  AND NOT EXISTS (
		      SELECT 1 FROM versions v
		      WHERE v.player_id = b.player_id AND v.version_id = b.version_id
		  )
		ORDER BY b.player_id, b.version_id`, cutoff)
	if err != nil {
		return stats, fmt.Errorf("sweep player blobs: %w", err)
	}
	candidates, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SweptBlob, error) {
		var b SweptBlob
		err := r.Scan(&b.PlayerID, &b.VersionID)
		return b, err
	})
	if err != nil {
		return stats, fmt.Errorf("sweep player blobs: %w", err)
	}
	var errs []error
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return stats, errors.Join(append(errs, err)...)
		}
		var delErr error
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var one int
			err := tx.QueryRow(ctx, `
				SELECT 1 FROM blobs b
				WHERE b.player_id = $1 AND b.version_id = $2 AND b.unreferenced_since < $3
				  AND b.location = 'player'
				  AND NOT EXISTS (
				      SELECT 1 FROM versions v
				      WHERE v.player_id = b.player_id AND v.version_id = b.version_id
				  )
				FOR UPDATE OF b SKIP LOCKED`, c.PlayerID, c.VersionID, cutoff).Scan(&one)
			if errors.Is(err, pgx.ErrNoRows) {
				return errSweepSkipped
			}
			if err != nil {
				return fmt.Errorf("lock blob: %w", err)
			}
			if err := del(ctx, c); err != nil {
				delErr = err
				return err
			}
			if _, err := tx.Exec(ctx,
				`DELETE FROM blobs WHERE player_id = $1 AND version_id = $2 AND location = 'player'`,
				c.PlayerID, c.VersionID); err != nil {
				return fmt.Errorf("delete blob record: %w", err)
			}
			return nil
		})
		var pe *pgconn.PgError
		switch {
		case err == nil:
			stats.Deleted++
		case errors.Is(err, errSweepSkipped):
		case delErr != nil:
			stats.Failed++
			errs = append(errs, fmt.Errorf("delete player blob %s: %w", c.VersionID, delErr))
		case errors.As(err, &pe) && pe.Code == foreignKeyViolation:
			// A Version row names the archive again although its record was
			// locked: the record stays, but the archive is already deleted
			// from the storage. The lock makes it unreachable (a commit takes
			// a key share lock on the record, and its UPDATE of the mark makes
			// the locking SELECT skip it); should it happen, it is reported,
			// not hidden (INV-9, follow-up review of story 8.3).
			errs = append(errs, fmt.Errorf("sweep player blob %s: named again by a version after its deletion from the storage: %w", c.VersionID, err))
		default:
			errs = append(errs, fmt.Errorf("sweep player blob %s: %w", c.VersionID, err))
		}
	}
	return stats, errors.Join(errs...)
}

// foreignKeyViolation is the SQLSTATE of a foreign key violation.
const foreignKeyViolation = "23503"
