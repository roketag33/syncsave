package store_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// recordPlayerBlob records the archive of id as kept in the storage of the
// Player (story 8.1).
func recordPlayerBlob(t *testing.T, st *store.Store, player, id string) {
	t.Helper()
	if _, err := st.RecordBlob(context.Background(), player, store.BlobRecord{
		VersionID: id, CompressedBytes: 10, SizeBytes: 100, FileCount: 1, Location: protocol.BlobLocationPlayer,
	}); err != nil {
		t.Fatalf("RecordBlob: %v", err)
	}
}

// pushPlayer records the archive of version in the storage of the Player of
// dev, then commits it from dev.
func pushPlayer(t *testing.T, st *store.Store, dev store.Device, key protocol.SaveKey, version string, base *string) (store.CommitResult, error) {
	t.Helper()
	recordPlayerBlob(t, st, dev.PlayerID, version)
	return st.Commit(context.Background(), store.CommitInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: key, VersionID: version, BaseVersionID: base,
	})
}

// sweepRecorder is the delete function given to SweepPlayerBlobs: it
// records the archives it was given and fails for those in fail.
type sweepRecorder struct {
	calls []store.SweptBlob
	fail  map[string]bool
}

var errStorageDown = errors.New("storage unavailable")

func (r *sweepRecorder) del(_ context.Context, b store.SweptBlob) error {
	r.calls = append(r.calls, b)
	if r.fail[b.VersionID] {
		return errStorageDown
	}
	return nil
}

// E08-REQ-27, E08-REQ-29, E08-REQ-30, AD-20: 15 Versions kept in the storage
// of the Player, 31 days old: pruning removes 5 rows and deletes no archive;
// one day after, SweepPlayerBlobs hands the 5 archives to del, removes the
// records of those deleted and keeps the one whose deletion failed, which
// the next pass deletes. A marked archive at the Service is never handed to
// del, and SweepBlobs never returns an archive of the Player.
func TestSweepPlayerBlobsWaitsOneDayAndKeepsFailures(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	other := enroll(t, st, "", "Other")
	v := make([]string, 15)
	var base *string
	var saveID string
	for i := range v {
		v[i] = vid(fmt.Sprintf("player version %d", i))
		res, err := pushPlayer(t, st, pc, testKey, v[i], base)
		if err != nil {
			t.Fatalf("commit %d: %v", i, err)
		}
		saveID = res.SaveID
		base = &v[i]
		clock.Add(time.Second)
	}
	// A hosted archive of the Player, marked long ago, and an archive of
	// another Player in their storage, marked long ago too: only the
	// latter is a candidate, under its own Player.
	hosted, foreign := vid("hosted, marked"), vid("archive of another player")
	recordBlob(t, st, pc.PlayerID, hosted)
	recordPlayerBlob(t, st, other.PlayerID, foreign)
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE version_id = ANY($2)`,
		t0.Add(-48*time.Hour), []string{hosted, foreign}); err != nil {
		t.Fatal(err)
	}

	clock.Add(31 * 24 * time.Hour)
	stats, err := st.PruneHistory(ctx)
	if err != nil || stats != (store.PruneStats{Saves: 1, Versions: 5}) {
		t.Fatalf("prune = %+v, %v; want 5 versions of one save", stats, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, saveID); n != 10 {
		t.Fatalf("%d versions left, want 10", n)
	}

	rec := &sweepRecorder{fail: map[string]bool{}}
	sweep := func(step string) store.PlayerSweepStats {
		t.Helper()
		rec.calls = nil
		stats, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, rec.del)
		if err != nil && !errors.Is(err, errStorageDown) {
			t.Fatalf("%s: SweepPlayerBlobs: %v", step, err)
		}
		if (err != nil) != (stats.Failed > 0) {
			t.Errorf("%s: error %v with %d failures", step, err, stats.Failed)
		}
		return stats
	}

	// Right after pruning, only the archive of the other Player is due.
	if got := sweep("right after"); got != (store.PlayerSweepStats{Deleted: 1}) ||
		len(rec.calls) != 1 || rec.calls[0] != (store.SweptBlob{PlayerID: other.PlayerID, VersionID: foreign}) {
		t.Fatalf("right after pruning: %+v, calls %+v; want only the archive of the other Player", got, rec.calls)
	}
	clock.Add(24 * time.Hour)
	if got := sweep("after exactly a day"); got != (store.PlayerSweepStats{}) || len(rec.calls) != 0 {
		t.Fatalf("after exactly a day: %+v, calls %+v", got, rec.calls)
	}

	clock.Add(time.Second)
	rec.fail[v[2]] = true
	got := sweep("after a day and a second")
	if got != (store.PlayerSweepStats{Deleted: 4, Failed: 1}) {
		t.Fatalf("after a day and a second: %+v, want 4 deleted and 1 failed", got)
	}
	var given []string
	for _, c := range rec.calls {
		if c.PlayerID != pc.PlayerID {
			t.Errorf("del got an archive of another Player: %+v", c)
		}
		given = append(given, c.VersionID)
	}
	slices.Sort(given)
	want := slices.Clone(v[:5])
	slices.Sort(want)
	if !slices.Equal(given, want) {
		t.Errorf("archives given to del: %v, want the 5 pruned ones %v", given, want)
	}
	for i, id := range v {
		wantRows := 1
		if i < 5 && i != 2 {
			wantRows = 0
		}
		if n := count(t, pool, `SELECT count(*) FROM blobs WHERE player_id = $1 AND version_id = $2`, pc.PlayerID, id); n != wantRows {
			t.Errorf("version %d: %d archive records, want %d", i, n, wantRows)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, hosted); n != 1 {
		t.Error("the record of a hosted archive was removed")
	}
	if swept, err := st.SweepBlobs(ctx, 24*time.Hour); err != nil || len(swept) != 1 || swept[0].VersionID != hosted {
		t.Errorf("SweepBlobs = %+v, %v; want only the hosted archive", swept, err)
	}

	// The storage is back: the failed archive goes at the next pass.
	delete(rec.fail, v[2])
	if got := sweep("next pass"); got != (store.PlayerSweepStats{Deleted: 1}) || len(rec.calls) != 1 || rec.calls[0].VersionID != v[2] {
		t.Fatalf("next pass: %+v, calls %+v; want the archive that failed", got, rec.calls)
	}
	if got := sweep("again"); got != (store.PlayerSweepStats{}) || len(rec.calls) != 0 {
		t.Errorf("again: %+v, calls %+v", got, rec.calls)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE player_id = $1`, pc.PlayerID); n != 10 {
		t.Errorf("%d archive records of the Player, want the 10 kept", n)
	}
	if _, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, nil); err == nil {
		t.Error("SweepPlayerBlobs without a delete function: expected an error")
	}
}

// E08-REQ-27: an archive named again by a commit while it waits is kept,
// its mark cleared; one being committed is skipped (SKIP LOCKED).
func TestSweepPlayerBlobsKeepsAnArchiveNamedAgain(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	again := vid("named again")
	recordPlayerBlob(t, st, pc.PlayerID, again)
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE version_id = $2`, t0, again); err != nil {
		t.Fatal(err)
	}
	clock.Add(48 * time.Hour)
	if _, err := pushPlayer(t, st, pc, testKey, again, nil); err != nil {
		t.Fatal(err)
	}
	rec := &sweepRecorder{}
	if stats, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, rec.del); err != nil || stats != (store.PlayerSweepStats{}) || len(rec.calls) != 0 {
		t.Errorf("sweep of an archive named again = %+v, %v, calls %+v", stats, err, rec.calls)
	}

	// A transaction that holds the row lock, as a commit in progress does:
	// the archive is skipped, not waited for.
	locked := vid("being committed")
	recordPlayerBlob(t, st, pc.PlayerID, locked)
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE version_id = $2`, t0, locked); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM blobs WHERE version_id = $1 FOR KEY SHARE`, locked); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var stats store.PlayerSweepStats
	go func() {
		defer close(done)
		stats, err = st.SweepPlayerBlobs(ctx, 24*time.Hour, rec.del)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("SweepPlayerBlobs waited for a locked archive")
	}
	if err != nil || stats != (store.PlayerSweepStats{}) || len(rec.calls) != 0 {
		t.Errorf("sweep of a locked archive = %+v, %v, calls %+v", stats, err, rec.calls)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if stats, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, rec.del); err != nil || stats.Deleted != 1 {
		t.Errorf("sweep once unlocked = %+v, %v", stats, err)
	}
}

// Follow-up review of story 8.3: an archive listed as a candidate and
// committed again while the pass deletes another one is not handed to del:
// its locking SELECT sees the commit, and the record stays, its mark
// cleared.
func TestSweepPlayerBlobsSkipsAnArchiveCommittedDuringThePass(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	ids := []string{vid("first candidate"), vid("second candidate")}
	slices.Sort(ids) // the order of the pass
	for _, id := range ids {
		recordPlayerBlob(t, st, pc.PlayerID, id)
	}
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE version_id = ANY($2)`, t0, ids); err != nil {
		t.Fatal(err)
	}
	clock.Add(48 * time.Hour)
	var calls []string
	del := func(_ context.Context, b store.SweptBlob) error {
		calls = append(calls, b.VersionID)
		if b.VersionID == ids[0] {
			// The same content as the second candidate comes back meanwhile.
			if _, err := pushPlayer(t, st, pc, testKey, ids[1], nil); err != nil {
				t.Errorf("commit during the pass: %v", err)
			}
		}
		return nil
	}
	stats, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, del)
	if err != nil || stats != (store.PlayerSweepStats{Deleted: 1}) {
		t.Errorf("pass = %+v, %v; want one archive deleted", stats, err)
	}
	if !slices.Equal(calls, ids[:1]) {
		t.Errorf("del was given %v, want only %s", calls, ids[0])
	}
	var marked *time.Time
	if err := pool.QueryRow(ctx, `SELECT unreferenced_since FROM blobs WHERE version_id = $1`, ids[1]).Scan(&marked); err != nil {
		t.Fatalf("record of the archive committed again: %v", err)
	}
	if marked != nil {
		t.Errorf("the archive committed again is still marked: %v", marked)
	}
}

// protectedVersions is what pruning must keep of a Save now (AD-04, INV-8):
// the 10 latest Versions, those received or made the Head less than 30
// days ago, the Head and the Versions of an open Conflict.
func protectedVersions(t *testing.T, pool *pgxpool.Pool, saveID string, now time.Time) map[string]bool {
	t.Helper()
	ctx := context.Background()
	cutoff := now.Add(-store.KeepVersionsYoungerThan)
	keep := map[string]bool{}
	rows, err := pool.Query(ctx, `
		SELECT version_id, received_at, last_head_at FROM versions WHERE save_id = $1
		ORDER BY received_at DESC, version_id DESC`, saveID)
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for rows.Next() {
		var id string
		var received time.Time
		var lastHead *time.Time
		if err := rows.Scan(&id, &received, &lastHead); err != nil {
			t.Fatal(err)
		}
		if i < store.KeepLatestVersions || !received.Before(cutoff) || (lastHead != nil && !lastHead.Before(cutoff)) {
			keep[id] = true
		}
		i++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var head *string
	if err := pool.QueryRow(ctx, `SELECT head_version_id FROM saves WHERE id = $1`, saveID).Scan(&head); err != nil {
		t.Fatal(err)
	}
	if head != nil {
		keep[*head] = true
	}
	rows, err = pool.Query(ctx, `SELECT head_version_id, incoming_version_id FROM conflicts WHERE save_id = $1 AND status = 'open'`, saveID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var a, b string
		if err := rows.Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		keep[a], keep[b] = true, true
	}
	rows.Close()
	return keep
}

// versionRows lists the Version rows of a Save.
func versionRows(t *testing.T, pool *pgxpool.Pool, saveID string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT version_id FROM versions WHERE save_id = $1`, saveID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// allVersionRows lists the Version rows of every Player, as pairs of
// Player and Version.
func allVersionRows(t *testing.T, pool *pgxpool.Pool) map[[2]string]struct{} {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT player_id::text, version_id FROM versions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[[2]string]struct{}{}
	for rows.Next() {
		var p, v string
		if err := rows.Scan(&p, &v); err != nil {
			t.Fatal(err)
		}
		out[[2]string{p, v}] = struct{}{}
	}
	return out
}

// E08-REQ-28, INV-8 (property, risk high): over random histories of
// Versions kept in the storage of the Player (commits, Conflicts opened
// and resolved, restorations, random gaps on the Service clock) and random
// failures of the storage, no archive given to the delete function belongs
// to a Version pruning must keep (the 10 latest, those younger than 30
// days, the Head, an open Conflict), each is given at least one day after
// its row went, and only archives of pruned Versions of this Player are.
// The seed is logged to replay a failure.
func TestSweepPlayerBlobsNeverDeletesAKeptVersion(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	seed := uint64(time.Now().UnixNano())
	t.Logf("seed %d", seed)
	rng := rand.New(rand.NewPCG(seed, seed^0x5eed))
	clock := newTestClock(st, time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC))
	// The sweep covers every Player: an archive of an earlier iteration whose
	// deletion failed is tried again in a later one. removedBefore keeps the
	// pruned Versions of the Players of the earlier iterations.
	removedBefore := map[string]map[string]time.Time{}

	for iter := range 12 {
		dev := enroll(t, st, "", fmt.Sprintf("PC %d", iter))
		var saveID string
		var head *string
		var history []string // every Version committed, in order
		openConflict := ""
		removedAt := map[string]time.Time{}
		removedBefore[dev.PlayerID] = removedAt
		deleted := map[string]bool{}
		protected := map[string]bool{}

		del := func(_ context.Context, b store.SweptBlob) error {
			if b.PlayerID != dev.PlayerID {
				// Only an archive pruned in an earlier iteration, more
				// than a day ago, may come back for another Player.
				at, pruned := removedBefore[b.PlayerID][b.VersionID]
				switch {
				case !pruned:
					t.Errorf("iteration %d: del got an archive of another Player, never pruned: %+v", iter, b)
				case clock.Now().Sub(at) <= 24*time.Hour:
					t.Errorf("iteration %d: del got %+v %v after its row went, within a day", iter, b, clock.Now().Sub(at))
				}
				if rng.IntN(5) == 0 {
					return errStorageDown
				}
				return nil
			}
			at, pruned := removedAt[b.VersionID]
			switch {
			case !pruned:
				t.Errorf("iteration %d: del got %s, never pruned", iter, b.VersionID)
			case clock.Now().Sub(at) <= 24*time.Hour:
				t.Errorf("iteration %d: del got %s %v after its row went, within a day", iter, b.VersionID, clock.Now().Sub(at))
			}
			if protected[b.VersionID] {
				t.Errorf("iteration %d: del got %s, a Version pruning keeps", iter, b.VersionID)
			}
			if rng.IntN(5) == 0 {
				return errStorageDown // tried again at the next pass
			}
			deleted[b.VersionID] = true
			return nil
		}
		pass := func() {
			t.Helper()
			if saveID == "" {
				return
			}
			before := versionRows(t, pool, saveID)
			allBefore := allVersionRows(t, pool)
			protected = protectedVersions(t, pool, saveID, clock.Now())
			if _, err := st.PruneHistory(ctx); err != nil {
				t.Fatalf("iteration %d: PruneHistory: %v", iter, err)
			}
			after := versionRows(t, pool, saveID)
			// PruneHistory covers every Player: a Version of a Player of an
			// earlier iteration pruned now is recorded as pruned now.
			allAfter := allVersionRows(t, pool)
			for pv := range allBefore {
				if _, ok := allAfter[pv]; !ok && pv[0] != dev.PlayerID {
					if m := removedBefore[pv[0]]; m != nil {
						m[pv[1]] = clock.Now()
					}
				}
			}
			for _, id := range before {
				if !slices.Contains(after, id) {
					if protected[id] {
						t.Errorf("iteration %d: pruning removed %s, a Version it keeps", iter, id)
					}
					removedAt[id] = clock.Now()
				}
			}
			if _, err := st.SweepPlayerBlobs(ctx, 24*time.Hour, del); err != nil && !errors.Is(err, errStorageDown) {
				t.Fatalf("iteration %d: SweepPlayerBlobs: %v", iter, err)
			}
		}

		steps := 12 + rng.IntN(25)
		for step := range steps {
			clock.Add(time.Duration(rng.IntN(4*24*3600)) * time.Second)
			id := vid(fmt.Sprintf("iteration %d step %d", iter, step))
			switch r := rng.IntN(10); {
			case r == 0 && openConflict == "" && len(history) > 2:
				// A stale commit on an older base opens a Conflict.
				old := history[rng.IntN(len(history)-1)]
				res, err := pushPlayer(t, st, dev, testKey, id, &old)
				var hc *store.HeadChangedError
				switch {
				case errors.As(err, &hc):
					openConflict = hc.ConflictID
				case err != nil:
					t.Fatalf("iteration %d: stale commit: %v", iter, err)
				default:
					// old was the Head (restored meanwhile): a plain commit.
					head = &res.Head
				}
				history = append(history, id)
			case r == 1 && openConflict != "":
				// The player chooses one side.
				var sides []string
				if err := pool.QueryRow(ctx, `SELECT ARRAY[head_version_id, incoming_version_id] FROM conflicts WHERE id = $1`, openConflict).Scan(&sides); err != nil {
					t.Fatal(err)
				}
				res, err := st.Resolve(ctx, store.ResolveInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, ConflictID: openConflict, VersionID: sides[rng.IntN(2)], BaseVersionID: head})
				if err != nil {
					t.Fatalf("iteration %d: Resolve: %v", iter, err)
				}
				head = &res.Head
				openConflict = ""
			case r == 2 && saveID != "":
				// A restoration of a Version the Service still keeps.
				rows := versionRows(t, pool, saveID)
				old := rows[rng.IntN(len(rows))]
				res, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: old, BaseVersionID: head})
				if err != nil {
					t.Fatalf("iteration %d: restore: %v", iter, err)
				}
				head = &res.Head
			default:
				res, err := pushPlayer(t, st, dev, testKey, id, head)
				if err != nil {
					t.Fatalf("iteration %d: commit: %v", iter, err)
				}
				saveID, head = res.SaveID, &res.Head
				history = append(history, id)
			}
			if rng.IntN(3) == 0 {
				pass()
			}
		}
		// Time goes on: several passes over two months.
		for range 8 {
			clock.Add(time.Duration(rng.IntN(10*24*3600)) * time.Second)
			pass()
		}
		for id := range deleted {
			if n := count(t, pool, `SELECT count(*) FROM versions WHERE player_id = $1 AND version_id = $2`, dev.PlayerID, id); n != 0 {
				t.Errorf("iteration %d: %s was deleted from the storage but its Version is kept", iter, id)
			}
			if n := count(t, pool, `SELECT count(*) FROM blobs WHERE player_id = $1 AND version_id = $2`, dev.PlayerID, id); n != 0 {
				t.Errorf("iteration %d: %s was deleted from the storage but its record stays", iter, id)
			}
		}
		if saveID != "" {
			for id := range protectedVersions(t, pool, saveID, clock.Now()) {
				if deleted[id] {
					t.Errorf("iteration %d: a kept Version %s lost its archive", iter, id)
				}
			}
		}
	}
}
