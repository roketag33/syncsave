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
