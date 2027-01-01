package store_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

var testKey = protocol.SaveKey{System: "switch", TitleID: "0400000000AB1000", FormatFamily: "switch-save-fs", Slot: "account"}

func vid(s string) string {
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("sha256:%x", sum)
}

func tokenDigest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func ptr[T any](v T) *T { return &v }

func enroll(t *testing.T, st *store.Store, player, name string) store.Device {
	t.Helper()
	d, err := st.EnrollDevice(context.Background(), store.NewDevice{PlayerID: player, Name: name, TokenSHA256: tokenDigest(name + player)})
	if err != nil {
		t.Fatalf("EnrollDevice: %v", err)
	}
	return d
}

func recordBlob(t *testing.T, st *store.Store, player, id string) {
	t.Helper()
	if _, err := st.RecordBlob(context.Background(), player, store.BlobRecord{VersionID: id, CompressedBytes: 10, SizeBytes: 100, FileCount: 1}); err != nil {
		t.Fatalf("RecordBlob: %v", err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// E02-REQ-18: enrolment creates the Player when asked, keeps only the token
// digest, and refuses an unknown Player.
func TestEnrollDevice(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	d, err := st.EnrollDevice(ctx, store.NewDevice{Name: "PC", TokenSHA256: tokenDigest("ssd_secret")})
	if err != nil {
		t.Fatalf("EnrollDevice: %v", err)
	}
	if d.PlayerID == "" || d.ID == "" || d.Name != "PC" {
		t.Fatalf("device = %+v", d)
	}
	got, err := st.DeviceByToken(ctx, tokenDigest("ssd_secret"))
	if err != nil || got != d {
		t.Fatalf("DeviceByToken = %+v, %v; want %+v", got, err, d)
	}
	if _, err := st.DeviceByToken(ctx, tokenDigest("other")); !errors.Is(err, store.ErrUnknownToken) {
		t.Errorf("unknown token: err = %v", err)
	}
	second, err := st.EnrollDevice(ctx, store.NewDevice{PlayerID: d.PlayerID, Name: "Deck", TokenSHA256: tokenDigest("ssd_2")})
	if err != nil || second.PlayerID != d.PlayerID {
		t.Fatalf("second device = %+v, %v", second, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM players`); n != 1 {
		t.Errorf("%d players, want 1", n)
	}
	_, err = st.EnrollDevice(ctx, store.NewDevice{PlayerID: "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", Name: "X", TokenSHA256: tokenDigest("x")})
	if !errors.Is(err, store.ErrPlayerNotFound) {
		t.Errorf("unknown player: err = %v, want ErrPlayerNotFound", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM devices WHERE position($1::bytea in token_sha256) > 0`, []byte("ssd_secret")); n != 0 {
		t.Error("a token was stored in clear")
	}
}

// E02-REQ-10, E02-REQ-14: a commit on the expected base moves the Head and
// records the Device, an unknown session duration and the Service time.
func TestCommitMovesHead(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	fixed := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	store.SetClock(st, func() time.Time { return fixed })
	dev := enroll(t, st, "", "PC")
	v1, v2 := vid("one"), vid("two")
	recordBlob(t, st, dev.PlayerID, v1)
	recordBlob(t, st, dev.PlayerID, v2)

	res, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v1})
	if err != nil || res.Head != v1 || !res.Changed || res.SaveID == "" {
		t.Fatalf("first commit = %+v, %v", res, err)
	}
	var deviceID string
	var duration *int64
	var received time.Time
	var parent *string
	if err := pool.QueryRow(ctx, `SELECT device_id::text, session_duration_ms, received_at, parent_version_id FROM versions WHERE version_id = $1`, v1).
		Scan(&deviceID, &duration, &received, &parent); err != nil {
		t.Fatal(err)
	}
	if deviceID != dev.ID || duration != nil || !received.Equal(fixed) || parent != nil {
		t.Errorf("version row: device %s, duration %v, received %v, parent %v", deviceID, duration, received, parent)
	}

	// Same Version again: success, no change, no Conflict.
	again, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v1})
	if err != nil || again.Changed || again.Head != v1 || again.SaveID != res.SaveID {
		t.Fatalf("repeated commit = %+v, %v", again, err)
	}

	next, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v2,
		BaseVersionID: ptr(v1), SessionDurationMS: ptr(int64(90000))})
	if err != nil || next.Head != v2 || !next.Changed {
		t.Fatalf("second commit = %+v, %v", next, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts`); n != 0 {
		t.Errorf("%d conflicts, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE version_id = $1 AND session_duration_ms = 90000 AND parent_version_id = $2`, v2, v1); n != 1 {
		t.Error("second version metadata not recorded")
	}

	// AD-25: the Head says when the Service received it and from which Device,
	// in the answer to the commit as in the lists.
	want := protocol.HeadInfo{DeviceID: dev.ID, DeviceName: "PC", ReceivedAt: fixed}
	if next.HeadInfo == nil || *next.HeadInfo != want || again.HeadInfo == nil || *again.HeadInfo != want {
		t.Errorf("origin of the Head after a commit = %+v, then %+v, want %+v", again.HeadInfo, next.HeadInfo, want)
	}
	// Restored from another Device a day later: the progress keeps its date.
	deck := enroll(t, st, dev.PlayerID, "Deck")
	store.SetClock(st, func() time.Time { return fixed.Add(24 * time.Hour) })
	back, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: deck.ID, Key: testKey, VersionID: v1, BaseVersionID: ptr(v2)})
	if err != nil || back.HeadInfo == nil || *back.HeadInfo != want {
		t.Errorf("origin of a restored Head = %+v, %v, want %+v", back.HeadInfo, err, want)
	}
	saves, err := st.Saves(ctx, dev.PlayerID)
	if err != nil || len(saves) != 1 || saves[0].HeadInfo == nil || *saves[0].HeadInfo != want {
		t.Errorf("saves = %+v, %v, want the origin %+v", saves, err, want)
	}
}

// E02-REQ-11, E02-REQ-12, INV-4: a stale base keeps the Version, opens one
// Conflict with both Versions, and a repeated push reuses it.
func TestCommitStaleBaseOpensConflict(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	dev := enroll(t, st, "", "PC")
	other := enroll(t, st, dev.PlayerID, "Laptop")
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	for _, v := range []string{v1, v2, v3} {
		recordBlob(t, st, dev.PlayerID, v)
	}
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v1}); err != nil {
		t.Fatal(err)
	}
	head, err := st.Commit(ctx, store.CommitInput{PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: testKey, VersionID: v2, BaseVersionID: ptr(v1)})
	if err != nil {
		t.Fatal(err)
	}

	stale := store.CommitInput{PlayerID: dev.PlayerID, DeviceID: other.ID, Key: testKey, VersionID: v3, BaseVersionID: ptr(v1)}
	_, err = st.Commit(ctx, stale)
	var hc *store.HeadChangedError
	if !errors.As(err, &hc) {
		t.Fatalf("stale commit: err = %v, want *HeadChangedError", err)
	}
	if hc.Head != v2 || hc.SaveID != head.SaveID || hc.ConflictID == "" {
		t.Errorf("HeadChangedError = %+v", hc)
	}
	_, err = st.Commit(ctx, stale)
	var again *store.HeadChangedError
	if !errors.As(err, &again) || again.ConflictID != hc.ConflictID {
		t.Fatalf("repeated stale commit: err = %v, want the same conflict %s", err, hc.ConflictID)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts WHERE status = 'open'`); n != 1 {
		t.Errorf("%d open conflicts, want 1", n)
	}
	var current string
	if err := pool.QueryRow(ctx, `SELECT head_version_id FROM saves WHERE id = $1`, head.SaveID).Scan(&current); err != nil || current != v2 {
		t.Errorf("head = %s, %v; want %s unchanged", current, err, v2)
	}

	saves, err := st.Saves(ctx, dev.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saves) != 1 || saves[0].Head == nil || *saves[0].Head != v2 || len(saves[0].OpenConflicts) != 1 {
		t.Fatalf("saves = %+v", saves)
	}
	c := saves[0].OpenConflicts[0]
	if c.ConflictID != hc.ConflictID || c.BaseVersionID == nil || *c.BaseVersionID != v1 || len(c.Versions) != 2 {
		t.Fatalf("conflict = %+v", c)
	}
	got := map[string]string{c.Versions[0].VersionID: c.Versions[0].DeviceID, c.Versions[1].VersionID: c.Versions[1].DeviceID}
	if got[v2] != dev.ID || got[v3] != other.ID {
		t.Errorf("conflict versions = %v", got)
	}
	if c.Versions[0].ReceivedAt.After(c.Versions[1].ReceivedAt) {
		t.Error("conflict versions are not ordered by reception")
	}

	// A Version of an open Conflict cannot be deleted.
	if _, err := pool.Exec(ctx, `DELETE FROM versions WHERE version_id = $1`, v3); err == nil {
		t.Error("deleting a version of an open conflict must fail")
	}
}

// Follow-up (3) of the 2.1 review, INV-18: a commit that names an open
// Conflict whose incoming Version is its base takes the place of that
// incoming Version, parent = base, and the Head does not move; a different
// base changes nothing; a closed or unknown Conflict leaves the usual
// conditional path.
func TestCommitAttachesToOpenConflict(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	dev := enroll(t, st, "", "PC")
	other := enroll(t, st, dev.PlayerID, "Laptop")
	v1, v2, v3, v4, v5 := vid("one"), vid("two"), vid("three"), vid("four"), vid("five")
	for _, v := range []string{v1, v2, v3, v4, v5} {
		recordBlob(t, st, dev.PlayerID, v)
	}
	commit := func(in store.CommitInput) (store.CommitResult, error) {
		in.PlayerID, in.Key = dev.PlayerID, testKey
		if in.DeviceID == "" {
			in.DeviceID = dev.ID
		}
		return st.Commit(ctx, in)
	}
	if _, err := commit(store.CommitInput{VersionID: v1}); err != nil {
		t.Fatal(err)
	}
	first, err := commit(store.CommitInput{VersionID: v2, BaseVersionID: ptr(v1)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = commit(store.CommitInput{DeviceID: other.ID, VersionID: v3, BaseVersionID: ptr(v1)})
	var hc *store.HeadChangedError
	if !errors.As(err, &hc) {
		t.Fatalf("stale commit: %v", err)
	}
	headOf := func() string {
		t.Helper()
		var h string
		if err := pool.QueryRow(ctx, `SELECT head_version_id FROM saves WHERE id = $1`, first.SaveID).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	incomingOf := func(id string) string {
		t.Helper()
		var v string
		if err := pool.QueryRow(ctx, `SELECT incoming_version_id FROM conflicts WHERE id = $1`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// The Laptop played on from v3 while the Conflict is open: v4 replaces v3.
	_, err = commit(store.CommitInput{DeviceID: other.ID, VersionID: v4, BaseVersionID: ptr(v3), ConflictID: ptr(hc.ConflictID)})
	var attached *store.HeadChangedError
	if !errors.As(err, &attached) || attached.ConflictID != hc.ConflictID || attached.Head != v2 || attached.SaveID != first.SaveID {
		t.Fatalf("attached commit: err = %v, want the conflict %s with head %s", err, hc.ConflictID, v2)
	}
	if got := incomingOf(hc.ConflictID); got != v4 {
		t.Errorf("incoming version = %s, want %s", got, v4)
	}
	if h := headOf(); h != v2 {
		t.Errorf("head moved to %s", h)
	}
	var parent *string
	if err := pool.QueryRow(ctx, `SELECT parent_version_id FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v4).Scan(&parent); err != nil || parent == nil || *parent != v3 {
		t.Errorf("parent of v4 = %v, %v; want %s", parent, err, v3)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts WHERE status = 'open'`); n != 1 {
		t.Errorf("%d open conflicts, want 1", n)
	}
	saves, err := st.Saves(ctx, dev.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saves) != 1 || len(saves[0].OpenConflicts) != 1 || len(saves[0].OpenConflicts[0].Versions) != 2 {
		t.Fatalf("saves = %+v", saves)
	}
	got := map[string]bool{}
	for _, v := range saves[0].OpenConflicts[0].Versions {
		got[v.VersionID] = true
	}
	if !got[v2] || !got[v4] {
		t.Errorf("conflict versions = %v, want %s and %s", got, v2, v4)
	}

	// A repeat changes nothing and answers the same Conflict.
	_, err = commit(store.CommitInput{DeviceID: other.ID, VersionID: v4, BaseVersionID: ptr(v3), ConflictID: ptr(hc.ConflictID)})
	if !errors.As(err, &attached) || attached.ConflictID != hc.ConflictID {
		t.Fatalf("repeated attached commit: %v", err)
	}

	// A base that is not the incoming Version: the Version is kept, 409,
	// nothing else changes.
	_, err = commit(store.CommitInput{DeviceID: other.ID, VersionID: v5, BaseVersionID: ptr(v1), ConflictID: ptr(hc.ConflictID)})
	if !errors.As(err, &attached) || attached.ConflictID != hc.ConflictID {
		t.Fatalf("other base: err = %v, want the conflict %s", err, hc.ConflictID)
	}
	if got := incomingOf(hc.ConflictID); got != v4 {
		t.Errorf("incoming version = %s after another base, want %s", got, v4)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v5); n != 1 {
		t.Errorf("v5 not kept")
	}
	if h := headOf(); h != v2 {
		t.Errorf("head moved to %s", h)
	}

	// A closed Conflict, or an unknown one: the usual conditional path.
	if _, err := pool.Exec(ctx, `UPDATE conflicts SET status = 'resolved' WHERE id = $1`, hc.ConflictID); err != nil {
		t.Fatal(err)
	}
	res, err := commit(store.CommitInput{VersionID: v5, BaseVersionID: ptr(v2), ConflictID: ptr(hc.ConflictID)})
	if err != nil || !res.Changed || res.Head != v5 {
		t.Fatalf("closed conflict: %+v, %v; want v5 as Head", res, err)
	}
	res, err = commit(store.CommitInput{VersionID: v1, BaseVersionID: ptr(v5), ConflictID: ptr("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")})
	if err != nil || res.Head != v1 {
		t.Fatalf("unknown conflict: %+v, %v; want v1 as Head", res, err)
	}
	_, err = commit(store.CommitInput{VersionID: v3, BaseVersionID: ptr(v5), ConflictID: ptr("not-a-uuid")})
	var stale *store.HeadChangedError
	if !errors.As(err, &stale) || stale.Head != v1 {
		t.Fatalf("malformed conflict id with a stale base: err = %v, want a new conflict", err)
	}
}

// AD-06: two Devices creating the same Save at once end with one Save and
// one Conflict.
func TestCommitConcurrentCreation(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	a := enroll(t, st, "", "A")
	b := enroll(t, st, a.PlayerID, "B")
	va, vb := vid("from A"), vid("from B")
	recordBlob(t, st, a.PlayerID, va)
	recordBlob(t, st, a.PlayerID, vb)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, in := range []store.CommitInput{
		{PlayerID: a.PlayerID, DeviceID: a.ID, Key: testKey, VersionID: va},
		{PlayerID: a.PlayerID, DeviceID: b.ID, Key: testKey, VersionID: vb},
	} {
		wg.Add(1)
		go func(i int, in store.CommitInput) {
			defer wg.Done()
			_, errs[i] = st.Commit(ctx, in)
		}(i, in)
	}
	wg.Wait()
	conflicts := 0
	for _, err := range errs {
		var hc *store.HeadChangedError
		switch {
		case err == nil:
		case errors.As(err, &hc):
			conflicts++
		default:
			t.Fatalf("commit: %v", err)
		}
	}
	if conflicts != 1 {
		t.Errorf("%d conflicts reported, want 1 (errors %v)", conflicts, errs)
	}
	if n := count(t, pool, `SELECT count(*) FROM saves`); n != 1 {
		t.Errorf("%d saves, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts`); n != 1 {
		t.Errorf("%d conflicts, want 1", n)
	}
}

// E02-REQ-17: every query filters on the Player: B neither sees A's Saves
// nor commits A's archives.
func TestCommitIsolatesPlayers(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	a := enroll(t, st, "", "A")
	b := enroll(t, st, "", "B")
	v := vid("A's save")
	recordBlob(t, st, a.PlayerID, v)
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: a.PlayerID, DeviceID: a.ID, Key: testKey, VersionID: v}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: b.PlayerID, DeviceID: b.ID, Key: testKey, VersionID: v}); !errors.Is(err, store.ErrBlobMissing) {
		t.Errorf("B commits A's archive: err = %v, want ErrBlobMissing", err)
	}
	saves, err := st.Saves(ctx, b.PlayerID)
	if err != nil || len(saves) != 0 {
		t.Errorf("B's saves = %+v, %v; want none", saves, err)
	}
	if _, err := st.Blob(ctx, b.PlayerID, v); !errors.Is(err, store.ErrBlobMissing) {
		t.Errorf("B reads A's blob record: err = %v", err)
	}
}

func TestRecordBlobKeepsTheFirstRecord(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	dev := enroll(t, st, "", "PC")
	v := vid("x")
	created, err := st.RecordBlob(ctx, dev.PlayerID, store.BlobRecord{VersionID: v, CompressedBytes: 5, SizeBytes: 9, FileCount: 2})
	if err != nil || !created {
		t.Fatalf("first record: %v, %v", created, err)
	}
	created, err = st.RecordBlob(ctx, dev.PlayerID, store.BlobRecord{VersionID: v, CompressedBytes: 6, SizeBytes: 9, FileCount: 2})
	if err != nil || created {
		t.Fatalf("second record: %v, %v", created, err)
	}
	b, err := st.Blob(ctx, dev.PlayerID, v)
	if err != nil || b.CompressedBytes != 5 || b.FileCount != 2 || !strings.HasPrefix(b.VersionID, "sha256:") {
		t.Errorf("blob = %+v, %v", b, err)
	}
}
