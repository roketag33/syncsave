package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// testClock is a Service clock that tests move by hand: no real waiting.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock(st *store.Store, start time.Time) *testClock {
	c := &testClock{now: start}
	store.SetClock(st, c.Now)
	return c
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Add moves the clock forward and returns the new time.
func (c *testClock) Add(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	return c.now
}

func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// push records the archive of version for the Player of dev, then commits
// it from dev.
func push(t *testing.T, st *store.Store, dev store.Device, key protocol.SaveKey, version string, base, conflictID *string) (store.CommitResult, error) {
	t.Helper()
	recordBlob(t, st, dev.PlayerID, version)
	return st.Commit(context.Background(), store.CommitInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID, Key: key, VersionID: version, BaseVersionID: base, ConflictID: conflictID,
	})
}

// mustPush commits a Version that must be accepted.
func mustPush(t *testing.T, st *store.Store, dev store.Device, key protocol.SaveKey, version string, base *string) store.CommitResult {
	t.Helper()
	res, err := push(t, st, dev, key, version, base, nil)
	if err != nil {
		t.Fatalf("commit %s: %v", version, err)
	}
	return res
}

// pushStale commits a Version that must answer *HeadChangedError.
func pushStale(t *testing.T, st *store.Store, dev store.Device, key protocol.SaveKey, version string, base, conflictID *string) *store.HeadChangedError {
	t.Helper()
	_, err := push(t, st, dev, key, version, base, conflictID)
	var hc *store.HeadChangedError
	if !errors.As(err, &hc) {
		t.Fatalf("commit %s: err = %v, want *HeadChangedError", version, err)
	}
	return hc
}

func headOf(t *testing.T, pool *pgxpool.Pool, saveID string) string {
	t.Helper()
	var h string
	if err := pool.QueryRow(context.Background(), `SELECT head_version_id FROM saves WHERE id = $1`, saveID).Scan(&h); err != nil {
		t.Fatalf("read head: %v", err)
	}
	return h
}

type conflictState struct {
	status          string
	resolvedAt      *time.Time
	resolvedBy      *string
	resolvedVersion *string
}

func readConflict(t *testing.T, pool *pgxpool.Pool, id string) conflictState {
	t.Helper()
	var c conflictState
	if err := pool.QueryRow(context.Background(), `
		SELECT status, resolved_at, resolved_by_device_id::text, resolved_version_id
		FROM conflicts WHERE id = $1`, id,
	).Scan(&c.status, &c.resolvedAt, &c.resolvedBy, &c.resolvedVersion); err != nil {
		t.Fatalf("read conflict %s: %v", id, err)
	}
	return c
}

func unreferencedSince(t *testing.T, pool *pgxpool.Pool, player, version string) *time.Time {
	t.Helper()
	var since *time.Time
	if err := pool.QueryRow(context.Background(),
		`SELECT unreferenced_since FROM blobs WHERE player_id = $1 AND version_id = $2`, player, version,
	).Scan(&since); err != nil {
		t.Fatalf("read blob %s: %v", version, err)
	}
	return since
}

func cursorOf(t *testing.T, c protocol.ChangesResponse) int64 {
	t.Helper()
	n, err := strconv.ParseInt(c.Cursor, 10, 64)
	if err != nil {
		t.Fatalf("cursor %q: %v", c.Cursor, err)
	}
	return n
}

func sameText(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// unknownID is a well-formed UUID that names nothing.
const unknownID = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

// Follow-up of the 2.1 review, E02-REQ-50, INV-4, INV-5: choosing a Version
// of an open Conflict makes it the Head, closes the Conflict with the
// Service time, the Device and the choice, and keeps both Versions.
// Choosing the current Head closes the Conflict and leaves the Head.
func TestResolveClosesConflictKeepsBothVersions(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3, v4 := vid("one"), vid("two"), vid("three"), vid("four")
	first := mustPush(t, st, pc, testKey, v1, nil)
	mustPush(t, st, pc, testKey, v2, ptr(v1))
	hc := pushStale(t, st, laptop, testKey, v3, ptr(v1), nil)

	resolvedAt := clock.Add(time.Minute)
	res, err := st.Resolve(ctx, store.ResolveInput{
		PlayerID: pc.PlayerID, DeviceID: laptop.ID, ConflictID: hc.ConflictID, VersionID: v3, BaseVersionID: ptr(v2),
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res != (store.ResolveResult{SaveID: first.SaveID, ConflictID: hc.ConflictID, Head: v3}) {
		t.Errorf("Resolve = %+v", res)
	}
	if h := headOf(t, pool, first.SaveID); h != v3 {
		t.Errorf("head = %s, want the chosen %s", h, v3)
	}
	c := readConflict(t, pool, hc.ConflictID)
	if c.status != "resolved" || c.resolvedAt == nil || !c.resolvedAt.Equal(resolvedAt) ||
		!sameText(c.resolvedBy, &laptop.ID) || !sameText(c.resolvedVersion, &v3) {
		t.Errorf("conflict = status %s, at %v, by %v, version %v", c.status, c.resolvedAt, c.resolvedBy, c.resolvedVersion)
	}
	for _, v := range []string{v1, v2, v3} {
		if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v); n != 1 {
			t.Errorf("version %s: %d rows, want it kept", v, n)
		}
	}
	saves, err := st.Saves(ctx, pc.PlayerID)
	if err != nil || len(saves) != 1 || saves[0].Head == nil || *saves[0].Head != v3 || len(saves[0].OpenConflicts) != 0 {
		t.Fatalf("saves = %+v, %v; want head %s and no open conflict", saves, err, v3)
	}

	// Choosing the current Head: the Head stays, the Conflict closes.
	hc2 := pushStale(t, st, pc, testKey, v4, ptr(v2), nil)
	if hc2.Head != v3 {
		t.Fatalf("second conflict against head %s, want %s", hc2.Head, v3)
	}
	res, err = st.Resolve(ctx, store.ResolveInput{
		PlayerID: pc.PlayerID, DeviceID: pc.ID, ConflictID: hc2.ConflictID, VersionID: v3, BaseVersionID: ptr(v3),
	})
	if err != nil || res.Head != v3 || res.ConflictID != hc2.ConflictID {
		t.Fatalf("Resolve keeping the head = %+v, %v", res, err)
	}
	if h := headOf(t, pool, first.SaveID); h != v3 {
		t.Errorf("head = %s, want %s unchanged", h, v3)
	}
	c = readConflict(t, pool, hc2.ConflictID)
	if c.status != "resolved" || !sameText(c.resolvedBy, &pc.ID) || !sameText(c.resolvedVersion, &v3) {
		t.Errorf("second conflict = status %s, by %v, version %v", c.status, c.resolvedBy, c.resolvedVersion)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v4); n != 1 {
		t.Error("the version not chosen was deleted")
	}
	saves, err = st.Saves(ctx, pc.PlayerID)
	if err != nil || len(saves) != 1 || len(saves[0].OpenConflicts) != 0 {
		t.Fatalf("saves = %+v, %v; want no open conflict", saves, err)
	}
}

// E02-REQ-50: a resolution is refused, and changes nothing, for a Version
// outside the Conflict, a Head that moved since the Daemon read it, a
// Conflict of another Player, unknown or malformed, and a closed Conflict.
// The checks come in this order: closed, then choice, then base.
func TestResolveRefusals(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3, v4 := vid("one"), vid("two"), vid("three"), vid("four")
	first := mustPush(t, st, pc, testKey, v1, nil)
	mustPush(t, st, pc, testKey, v2, ptr(v1))
	hc := pushStale(t, st, laptop, testKey, v3, ptr(v1), nil)
	recordBlob(t, st, pc.PlayerID, v4) // uploaded, never committed
	resolve := func(in store.ResolveInput) (store.ResolveResult, error) {
		if in.PlayerID == "" {
			in.PlayerID = pc.PlayerID
		}
		if in.DeviceID == "" {
			in.DeviceID = pc.ID
		}
		if in.ConflictID == "" {
			in.ConflictID = hc.ConflictID
		}
		return st.Resolve(ctx, in)
	}
	unchanged := func(step string) {
		t.Helper()
		if h := headOf(t, pool, first.SaveID); h != v2 {
			t.Errorf("%s: head = %s, want %s unchanged", step, h, v2)
		}
		if c := readConflict(t, pool, hc.ConflictID); c.status != "open" || c.resolvedAt != nil || c.resolvedBy != nil || c.resolvedVersion != nil {
			t.Errorf("%s: conflict = %+v, want it open and untouched", step, c)
		}
	}

	// A Version of the Save outside the Conflict, or of no Save.
	for _, v := range []string{v1, v4} {
		if _, err := resolve(store.ResolveInput{VersionID: v, BaseVersionID: ptr(v2)}); !errors.Is(err, store.ErrInvalidChoice) {
			t.Errorf("choice %s: err = %v, want ErrInvalidChoice", v, err)
		}
	}
	// The choice is checked before the base.
	if _, err := resolve(store.ResolveInput{VersionID: v1, BaseVersionID: ptr(v1)}); !errors.Is(err, store.ErrInvalidChoice) {
		t.Errorf("invalid choice on a stale base: err = %v, want ErrInvalidChoice", err)
	}
	unchanged("invalid choice")

	// A stale base, or none: the current Head comes back, nothing changes.
	for _, base := range []*string{ptr(v1), nil} {
		_, err := resolve(store.ResolveInput{VersionID: v3, BaseVersionID: base})
		var changed *store.HeadChangedError
		if !errors.As(err, &changed) {
			t.Fatalf("base %v: err = %v, want *HeadChangedError", base, err)
		}
		if changed.Head != v2 || changed.SaveID != first.SaveID || changed.ConflictID != hc.ConflictID {
			t.Errorf("base %v: HeadChangedError = %+v", base, changed)
		}
	}
	unchanged("stale base")

	// Another Player's Conflict, an unknown one and a malformed id.
	other := enroll(t, st, "", "Other")
	if _, err := resolve(store.ResolveInput{PlayerID: other.PlayerID, DeviceID: other.ID, VersionID: v3, BaseVersionID: ptr(v2)}); !errors.Is(err, store.ErrConflictNotFound) {
		t.Errorf("another player: err = %v, want ErrConflictNotFound", err)
	}
	for _, id := range []string{unknownID, "not-a-uuid"} {
		if _, err := resolve(store.ResolveInput{ConflictID: id, VersionID: v3, BaseVersionID: ptr(v2)}); !errors.Is(err, store.ErrConflictNotFound) {
			t.Errorf("conflict %q: err = %v, want ErrConflictNotFound", id, err)
		}
	}
	unchanged("not found")

	// Once resolved, the Conflict refuses any choice, valid or not.
	if _, err := resolve(store.ResolveInput{VersionID: v2, BaseVersionID: ptr(v2)}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	for name, in := range map[string]store.ResolveInput{
		"same choice":    {VersionID: v2, BaseVersionID: ptr(v2)},
		"other version":  {VersionID: v3, BaseVersionID: ptr(v2)},
		"invalid choice": {VersionID: v4, BaseVersionID: ptr(v2)},
		"stale base":     {VersionID: v3, BaseVersionID: ptr(v1)},
	} {
		if _, err := resolve(in); !errors.Is(err, store.ErrConflictClosed) {
			t.Errorf("%s on a closed conflict: err = %v, want ErrConflictClosed", name, err)
		}
	}
	if h := headOf(t, pool, first.SaveID); h != v2 {
		t.Errorf("head = %s, want %s", h, v2)
	}
	if c := readConflict(t, pool, hc.ConflictID); c.status != "resolved" || !sameText(c.resolvedVersion, &v2) {
		t.Errorf("conflict = %+v, want resolved for %s", c, v2)
	}
}

// The unique index of open Conflicts is partial: once a Conflict is
// resolved, the same stale push opens a new one instead of reusing it.
func TestResolveThenStaleCommitOpensANewConflict(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	mustPush(t, st, pc, testKey, v1, nil)
	clock.Add(time.Second)
	mustPush(t, st, pc, testKey, v2, ptr(v1))
	clock.Add(time.Second)
	hc := pushStale(t, st, laptop, testKey, v3, ptr(v1), nil)
	if _, err := st.Resolve(ctx, store.ResolveInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, ConflictID: hc.ConflictID, VersionID: v2, BaseVersionID: ptr(v2)}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	clock.Add(time.Second)
	again := pushStale(t, st, laptop, testKey, v3, ptr(v1), nil)
	if again.ConflictID == hc.ConflictID {
		t.Fatal("the stale push reused the resolved conflict")
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts`); n != 2 {
		t.Errorf("%d conflicts, want 2", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts WHERE status = 'open'`); n != 1 {
		t.Errorf("%d open conflicts, want 1", n)
	}
	saves, err := st.Saves(ctx, pc.PlayerID)
	if err != nil || len(saves) != 1 || len(saves[0].OpenConflicts) != 1 || saves[0].OpenConflicts[0].ConflictID != again.ConflictID {
		t.Fatalf("saves = %+v, %v; want the new conflict %s", saves, err, again.ConflictID)
	}
	if vs := saves[0].OpenConflicts[0].Versions; len(vs) != 2 || vs[0].VersionID != v2 || vs[1].VersionID != v3 {
		t.Errorf("conflict versions = %+v, want %s then %s", vs, v2, v3)
	}
}

// E02-REQ-55, AD-17: the changes feed lists the Saves whose Head, Conflicts
// or resolutions changed after the cursor, with their open Conflicts and the
// names of the Devices; every Save when the cursor is 0 or beyond the
// Service; never the Saves of another Player.
func TestChangesCursor(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	// Each change happens one second after the previous one, so that the
	// Versions of a Conflict have distinct reception times.
	clock := newTestClock(st, time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC))
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	other := enroll(t, st, "", "Other")
	key2 := testKey
	key2.TitleID = "0400000000AB2000"
	changes := func(player string, since int64) protocol.ChangesResponse {
		t.Helper()
		clock.Add(time.Second)
		c, err := st.Changes(ctx, player, since)
		if err != nil {
			t.Fatalf("Changes(%d): %v", since, err)
		}
		if c.Saves == nil {
			t.Fatalf("Changes(%d): nil saves, want a list", since)
		}
		return c
	}

	c := changes(pc.PlayerID, 0)
	if c.Cursor != "0" || !c.Full || len(c.Saves) != 0 {
		t.Fatalf("empty account: %+v", c)
	}

	v1, v2, v3, v4, v5, v6 := vid("one"), vid("two"), vid("three"), vid("four"), vid("five"), vid("six")
	s1 := mustPush(t, st, pc, testKey, v1, nil)
	clock.Add(time.Second)
	s2 := mustPush(t, st, pc, key2, v2, nil)
	c = changes(pc.PlayerID, 0)
	if c.Cursor != "2" || !c.Full || len(c.Saves) != 2 || c.Saves[0].SaveID != s1.SaveID || c.Saves[1].SaveID != s2.SaveID {
		t.Fatalf("since 0: %+v", c)
	}
	if c.Saves[0].Key != testKey || c.Saves[1].Key != key2 || *c.Saves[0].Head != v1 || *c.Saves[1].Head != v2 {
		t.Errorf("since 0: saves %+v", c.Saves)
	}

	// A commit lists only its Save and advances the cursor.
	mustPush(t, st, pc, testKey, v3, ptr(v1))
	c = changes(pc.PlayerID, 2)
	if c.Cursor != "3" || c.Full || len(c.Saves) != 1 || c.Saves[0].SaveID != s1.SaveID || *c.Saves[0].Head != v3 {
		t.Fatalf("after a commit: %+v", c)
	}

	// No change: an empty list and the same cursor; a repeated commit of
	// the Head is no change.
	mustPush(t, st, pc, testKey, v3, ptr(v1))
	c = changes(pc.PlayerID, 3)
	if c.Cursor != "3" || c.Full || len(c.Saves) != 0 {
		t.Fatalf("no change: %+v", c)
	}

	// Opening a Conflict lists the Save with it and the Device names.
	hc := pushStale(t, st, laptop, key2, v4, nil, nil)
	c = changes(pc.PlayerID, 3)
	if c.Cursor != "4" || c.Full || len(c.Saves) != 1 || c.Saves[0].SaveID != s2.SaveID || len(c.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("after a conflict: %+v", c)
	}
	conflict := c.Saves[0].OpenConflicts[0]
	if conflict.ConflictID != hc.ConflictID || len(conflict.Versions) != 2 ||
		conflict.Versions[0].VersionID != v2 || conflict.Versions[0].DeviceName != "PC" ||
		conflict.Versions[1].VersionID != v4 || conflict.Versions[1].DeviceName != "Laptop" {
		t.Errorf("conflict = %+v, want %s from PC then %s from Laptop", conflict, v2, v4)
	}

	// A Version attached to the Conflict lists the Save again.
	pushStale(t, st, laptop, key2, v5, ptr(v4), ptr(hc.ConflictID))
	c = changes(pc.PlayerID, 4)
	if c.Cursor != "5" || len(c.Saves) != 1 || len(c.Saves[0].OpenConflicts) != 1 {
		t.Fatalf("after an attached version: %+v", c)
	}
	if vs := c.Saves[0].OpenConflicts[0].Versions; len(vs) != 2 || vs[1].VersionID != v5 || vs[1].DeviceName != "Laptop" {
		t.Errorf("attached conflict versions = %+v, want %s last", vs, v5)
	}

	// Resolving lists the Save with its new Head and no open Conflict.
	if _, err := st.Resolve(ctx, store.ResolveInput{PlayerID: pc.PlayerID, DeviceID: laptop.ID, ConflictID: hc.ConflictID, VersionID: v5, BaseVersionID: ptr(v2)}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	c = changes(pc.PlayerID, 5)
	if c.Cursor != "6" || len(c.Saves) != 1 || c.Saves[0].SaveID != s2.SaveID || *c.Saves[0].Head != v5 || len(c.Saves[0].OpenConflicts) != 0 {
		t.Fatalf("after the resolution: %+v", c)
	}

	// A cursor beyond the Service (restored from an older copy): everything.
	c = changes(pc.PlayerID, 100)
	if c.Cursor != "6" || !c.Full || len(c.Saves) != 2 {
		t.Fatalf("cursor beyond the service: %+v", c)
	}

	// Another Player neither sees these Saves nor moves this cursor.
	c = changes(other.PlayerID, 0)
	if c.Cursor != "0" || !c.Full || len(c.Saves) != 0 {
		t.Fatalf("other player: %+v", c)
	}
	mustPush(t, st, other, testKey, v6, nil)
	if c = changes(other.PlayerID, 0); c.Cursor != "1" || len(c.Saves) != 1 {
		t.Fatalf("other player after a commit: %+v", c)
	}
	if c = changes(pc.PlayerID, 6); c.Cursor != "6" || len(c.Saves) != 0 {
		t.Fatalf("first player after the other's commit: %+v", c)
	}
}

// E02-REQ-53: the history lists every Version of the Save, newest
// reception first, with the Device name and whether it is the Head or in an
// open Conflict; a Save of another Player is not found.
func TestHistoryListsVersionsWithDeviceNames(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	first := mustPush(t, st, pc, testKey, v1, nil)
	clock.Add(time.Second)
	recordBlob(t, st, pc.PlayerID, v2)
	if _, err := st.Commit(ctx, store.CommitInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, Key: testKey, VersionID: v2,
		BaseVersionID: ptr(v1), SessionDurationMS: ptr(int64(7200000))}); err != nil {
		t.Fatal(err)
	}
	clock.Add(time.Second)
	hc := pushStale(t, st, laptop, testKey, v3, ptr(v1), nil)

	h, err := st.History(ctx, pc.PlayerID, first.SaveID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h.SaveID != first.SaveID || h.Key != testKey || h.Head == nil || *h.Head != v2 || len(h.Versions) != 3 {
		t.Fatalf("history = %+v", h)
	}
	want := []struct {
		id, device, name string
		parent           *string
		received         time.Time
		head, inConflict bool
	}{
		{v3, laptop.ID, "Laptop", ptr(v1), t0.Add(2 * time.Second), false, true},
		{v2, pc.ID, "PC", ptr(v1), t0.Add(time.Second), true, true},
		{v1, pc.ID, "PC", nil, t0, false, false},
	}
	for i, w := range want {
		got := h.Versions[i]
		if got.VersionID != w.id || got.DeviceID != w.device || got.DeviceName != w.name || !sameText(got.ParentVersionID, w.parent) ||
			!got.ReceivedAt.Equal(w.received) || got.ReceivedAt.Location() != time.UTC ||
			got.Head != w.head || got.InOpenConflict != w.inConflict || got.SizeBytes != 100 {
			t.Errorf("version %d = %+v, want %s from %s received %v head %v in conflict %v", i, got, w.id, w.name, w.received, w.head, w.inConflict)
		}
	}
	if d := h.Versions[1].SessionDurationMS; d == nil || *d != 7200000 {
		t.Errorf("session duration of %s = %v, want 7200000", v2, d)
	}
	if h.Versions[0].SessionDurationMS != nil {
		t.Errorf("session duration of %s = %v, want unknown", v3, *h.Versions[0].SessionDurationMS)
	}

	// After the resolution both Versions stay, none in an open Conflict.
	if _, err := st.Resolve(ctx, store.ResolveInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, ConflictID: hc.ConflictID, VersionID: v3, BaseVersionID: ptr(v2)}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	h, err = st.History(ctx, pc.PlayerID, first.SaveID)
	if err != nil || h.Head == nil || *h.Head != v3 || len(h.Versions) != 3 {
		t.Fatalf("history after the resolution = %+v, %v", h, err)
	}
	for _, v := range h.Versions {
		if v.InOpenConflict || v.Head != (v.VersionID == v3) {
			t.Errorf("after the resolution: %s head %v in conflict %v", v.VersionID, v.Head, v.InOpenConflict)
		}
	}

	// Another Player, an unknown Save, a malformed id: not found.
	other := enroll(t, st, "", "Other")
	for _, c := range []struct{ player, save string }{
		{other.PlayerID, first.SaveID},
		{pc.PlayerID, unknownID},
		{pc.PlayerID, "not-a-uuid"},
	} {
		if _, err := st.History(ctx, c.player, c.save); !errors.Is(err, store.ErrSaveNotFound) {
			t.Errorf("History(%s, %s): err = %v, want ErrSaveNotFound", c.player, c.save, err)
		}
	}
}

// E02-REQ-54: committing an older Version on the Head restores it; it keeps
// its first reception time (assumption of the plan) and the changes feed
// reports the Save.
func TestCommitRestoresAnOlderVersion(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	v1, v2, v3 := vid("one"), vid("two"), vid("three")
	first := mustPush(t, st, pc, testKey, v1, nil)
	clock.Add(time.Second)
	mustPush(t, st, pc, testKey, v2, ptr(v1))
	clock.Add(time.Second)
	mustPush(t, st, pc, testKey, v3, ptr(v2))
	before, err := st.Changes(ctx, pc.PlayerID, 0)
	if err != nil {
		t.Fatal(err)
	}

	clock.Add(time.Hour)
	res, err := st.Commit(ctx, store.CommitInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, Key: testKey, VersionID: v1, BaseVersionID: ptr(v3)})
	if err != nil || res.Head != v1 || !res.Changed || res.SaveID != first.SaveID {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	var received time.Time
	var parent *string
	if err := pool.QueryRow(ctx, `SELECT received_at, parent_version_id FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v1).
		Scan(&received, &parent); err != nil {
		t.Fatal(err)
	}
	if !received.Equal(t0) || parent != nil {
		t.Errorf("restored version: received %v, parent %v; want its first reception %v and no parent", received, parent, t0)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, first.SaveID); n != 3 {
		t.Errorf("%d versions, want 3", n)
	}
	c, err := st.Changes(ctx, pc.PlayerID, cursorOf(t, before))
	if err != nil {
		t.Fatal(err)
	}
	if cursorOf(t, c) != cursorOf(t, before)+1 || len(c.Saves) != 1 || c.Saves[0].Head == nil || *c.Saves[0].Head != v1 {
		t.Errorf("changes after the restore = %+v (before: cursor %s)", c, before.Cursor)
	}
	h, err := st.History(ctx, pc.PlayerID, first.SaveID)
	if err != nil || len(h.Versions) != 3 || h.Versions[2].VersionID != v1 || !h.Versions[2].Head {
		t.Errorf("history after the restore = %+v, %v; want %s last and Head", h, err, v1)
	}
}

// E02-REQ-53, INV-8, AD-04, AD-20: 13 Versions, two of them in an open
// Conflict; 31 days later pruning keeps the 10 latest, the Head and the
// Versions of the open Conflict, and removes the row of the 13th only, with
// the resolved Conflict that names it; its archive is swept one day later.
func TestPruneKeepsTenLastHeadAndOpenConflict(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v := make([]string, 14)
	for i := 1; i <= 13; i++ {
		v[i] = vid(fmt.Sprintf("version %d", i))
	}

	// v1 from the PC; v2 from the Laptop without base opens a Conflict with
	// v1, resolved for v2: a resolved Conflict names v1.
	first := mustPush(t, st, pc, testKey, v[1], nil)
	clock.Add(time.Second)
	closed := pushStale(t, st, laptop, testKey, v[2], nil, nil)
	if _, err := st.Resolve(ctx, store.ResolveInput{PlayerID: pc.PlayerID, DeviceID: laptop.ID, ConflictID: closed.ConflictID, VersionID: v[2], BaseVersionID: ptr(v[1])}); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	// v3 from the PC on the old base v1: the Conflict between v2 and v3
	// stays open.
	clock.Add(time.Second)
	open := pushStale(t, st, pc, testKey, v[3], ptr(v[1]), nil)
	// v4 to v13 follow the Head, one per second.
	base := v[2]
	for i := 4; i <= 13; i++ {
		clock.Add(time.Second)
		mustPush(t, st, pc, testKey, v[i], ptr(base))
		base = v[i]
	}
	versionsLeft := func() int {
		t.Helper()
		return count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, first.SaveID)
	}
	if n := versionsLeft(); n != 13 {
		t.Fatalf("%d versions, want 13", n)
	}

	// Within 30 days, nothing goes.
	clock.Add(29 * 24 * time.Hour)
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune within 30 days = %+v, %v; want nothing", stats, err)
	}

	// 31 days later, only the row of v1 goes.
	pruned := clock.Add(2 * 24 * time.Hour)
	stats, err := st.PruneHistory(ctx)
	if err != nil || stats != (store.PruneStats{Saves: 1, Versions: 1}) {
		t.Fatalf("prune = %+v, %v; want one version of one save", stats, err)
	}
	if n := versionsLeft(); n != 12 {
		t.Errorf("%d versions left, want 12", n)
	}
	for i := 1; i <= 13; i++ {
		want := 1
		if i == 1 {
			want = 0
		}
		if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, first.SaveID, v[i]); n != want {
			t.Errorf("v%d: %d rows, want %d", i, n, want)
		}
	}
	if h := headOf(t, pool, first.SaveID); h != v[13] {
		t.Errorf("head = %s, want %s", h, v[13])
	}
	if n := count(t, pool, `SELECT count(*) FROM conflicts WHERE id = $1`, closed.ConflictID); n != 0 {
		t.Error("the resolved conflict naming v1 was kept")
	}
	if c := readConflict(t, pool, open.ConflictID); c.status != "open" {
		t.Errorf("open conflict status = %s", c.status)
	}
	if since := unreferencedSince(t, pool, pc.PlayerID, v[1]); since == nil || !since.Equal(pruned) {
		t.Errorf("archive of v1 marked at %v, want %v", since, pruned)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE unreferenced_since IS NOT NULL`); n != 1 {
		t.Errorf("%d archives marked, want only v1", n)
	}

	// A second pass removes nothing more.
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("second prune = %+v, %v; want nothing", stats, err)
	}

	// The archive of v1 waits one day after its row.
	sweep := func(step string) []store.SweptBlob {
		t.Helper()
		swept, err := st.SweepBlobs(ctx, 24*time.Hour)
		if err != nil {
			t.Fatalf("%s: SweepBlobs: %v", step, err)
		}
		if swept == nil {
			t.Fatalf("%s: SweepBlobs returned nil, want a list", step)
		}
		return swept
	}
	if swept := sweep("right after"); len(swept) != 0 {
		t.Fatalf("right after pruning: swept %+v", swept)
	}
	clock.Add(24 * time.Hour)
	if swept := sweep("after exactly a day"); len(swept) != 0 {
		t.Fatalf("after exactly a day: swept %+v", swept)
	}
	clock.Add(time.Second)
	swept := sweep("after a day and a second")
	if len(swept) != 1 || swept[0] != (store.SweptBlob{PlayerID: pc.PlayerID, VersionID: v[1]}) {
		t.Fatalf("after a day and a second: swept %+v, want the archive of v1", swept)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, v[1]); n != 0 {
		t.Error("the archive record of v1 is still there")
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs`); n != 12 {
		t.Errorf("%d archive records, want 12", n)
	}
	if swept := sweep("again"); len(swept) != 0 {
		t.Errorf("second sweep: %+v", swept)
	}
}

// INV-8: a Head restored from an old Version is kept whatever its age and
// rank; once the Head moves on, it goes like the others.
func TestPruneKeepsAnOldHead(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	clock := newTestClock(st, time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC))
	pc := enroll(t, st, "", "PC")
	u := make([]string, 13)
	var base *string
	var saveID string
	for i := 1; i <= 11; i++ {
		u[i] = vid(fmt.Sprintf("old head %d", i))
		saveID = mustPush(t, st, pc, testKey, u[i], base).SaveID
		base = ptr(u[i])
		clock.Add(time.Second)
	}
	// Restore u1: the Head is the oldest Version, eleventh by reception.
	mustPush(t, st, pc, testKey, u[1], ptr(u[11]))
	clock.Add(31 * 24 * time.Hour)
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune = %+v, %v; want the old Head kept", stats, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, saveID); n != 11 {
		t.Errorf("%d versions, want 11", n)
	}

	// A new Head: u1 and u2 are now beyond the 10 latest and old.
	u[12] = vid("new head")
	mustPush(t, st, pc, testKey, u[12], ptr(u[1]))
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{Saves: 1, Versions: 2}) {
		t.Fatalf("prune after a new head = %+v, %v; want two versions", stats, err)
	}
	for _, gone := range []string{u[1], u[2]} {
		if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, saveID, gone); n != 0 {
			t.Errorf("version %s kept", gone)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, saveID); n != 10 {
		t.Errorf("%d versions, want 10", n)
	}
}

// E02-REQ-53: 12 Versions received over 12 days are all kept; the 30 days
// are counted on the Service clock, strictly; a Save that another instance
// is pruning is skipped.
func TestPruneKeepsVersionsYoungerThan30Days(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 10, 1, 20, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	v := make([]string, 13)
	var base *string
	var saveID string
	for i := 1; i <= 12; i++ {
		if i > 1 {
			clock.Add(24 * time.Hour)
		}
		v[i] = vid(fmt.Sprintf("day %d", i))
		saveID = mustPush(t, st, pc, testKey, v[i], base).SaveID
		base = ptr(v[i])
	}
	versionsLeft := func() int {
		t.Helper()
		return count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1`, saveID)
	}

	clock.Add(24 * time.Hour)
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune after 12 days = %+v, %v; want nothing", stats, err)
	}
	if n := versionsLeft(); n != 12 {
		t.Fatalf("%d versions, want the 12 kept", n)
	}

	// Exactly 30 days after v1: still kept.
	clock.Set(t0.Add(30 * 24 * time.Hour))
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune at exactly 30 days = %+v, %v; want nothing", stats, err)
	}

	// One second later v1 may go, but not while another instance holds the
	// prune lock.
	clock.Add(time.Second)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, store.PruneLockKey); err != nil {
		t.Fatal(err)
	}
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune under another instance's lock = %+v, %v; want the save skipped", stats, err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, store.PruneLockKey); err != nil {
		t.Fatal(err)
	}
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{Saves: 1, Versions: 1}) {
		t.Fatalf("prune after 30 days and a second = %+v, %v; want v1 only", stats, err)
	}
	if n := versionsLeft(); n != 11 {
		t.Errorf("%d versions, want 11", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE version_id = $1`, v[1]); n != 0 {
		t.Error("v1 kept")
	}
}

// AD-20: an archive still named by a Version row, here of another Save, is
// not marked by pruning, never swept even if marked, and a commit that
// names it again clears a mark.
func TestPruneKeepsBlobsStillNamed(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	key2 := testKey
	key2.TitleID = "0400000000AB2000"
	w := make([]string, 12)
	var base *string
	for i := 1; i <= 11; i++ {
		w[i] = vid(fmt.Sprintf("shared %d", i))
		mustPush(t, st, pc, testKey, w[i], base)
		base = ptr(w[i])
		clock.Add(time.Second)
	}
	// The same content is a Version of another Save too.
	mustPush(t, st, pc, key2, w[1], nil)

	clock.Add(31 * 24 * time.Hour)
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{Saves: 1, Versions: 1}) {
		t.Fatalf("prune = %+v, %v; want w1 removed from the first save", stats, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE version_id = $1`, w[1]); n != 1 {
		t.Fatalf("%d rows of w1, want the one of the other save", n)
	}
	if since := unreferencedSince(t, pool, pc.PlayerID, w[1]); since != nil {
		t.Errorf("archive of w1 marked at %v although a version names it", since)
	}

	// Marked anyway (a race with a commit): never swept while named.
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE player_id = $2 AND version_id = $3`, t0, pc.PlayerID, w[1]); err != nil {
		t.Fatal(err)
	}
	swept, err := st.SweepBlobs(ctx, 24*time.Hour)
	if err != nil || len(swept) != 0 {
		t.Fatalf("SweepBlobs = %+v, %v; want nothing", swept, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, w[1]); n != 1 {
		t.Error("the archive record of w1 was swept")
	}

	// A commit naming it again clears the mark, even with nothing to change.
	if res := mustPush(t, st, pc, key2, w[1], nil); res.Changed {
		t.Errorf("repeated commit changed the head: %+v", res)
	}
	if since := unreferencedSince(t, pool, pc.PlayerID, w[1]); since != nil {
		t.Errorf("archive of w1 still marked at %v after a commit", since)
	}
}

// AD-20: SweepBlobs deletes an archive record only once it has been
// unreferenced for longer than the grace, and never one that was uploaded
// but not yet committed.
func TestSweepBlobsWaitsOneDay(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	marked, fresh := vid("marked"), vid("fresh")
	recordBlob(t, st, pc.PlayerID, marked)
	recordBlob(t, st, pc.PlayerID, fresh) // uploaded, not committed yet
	if _, err := pool.Exec(ctx, `UPDATE blobs SET unreferenced_since = $1 WHERE player_id = $2 AND version_id = $3`, t0, pc.PlayerID, marked); err != nil {
		t.Fatal(err)
	}
	sweep := func() []store.SweptBlob {
		t.Helper()
		swept, err := st.SweepBlobs(ctx, 24*time.Hour)
		if err != nil {
			t.Fatalf("SweepBlobs: %v", err)
		}
		return swept
	}

	if swept := sweep(); len(swept) != 0 {
		t.Fatalf("at once: swept %+v", swept)
	}
	clock.Add(24 * time.Hour)
	if swept := sweep(); len(swept) != 0 {
		t.Fatalf("after exactly the grace: swept %+v", swept)
	}
	clock.Add(time.Second)
	swept := sweep()
	if len(swept) != 1 || swept[0] != (store.SweptBlob{PlayerID: pc.PlayerID, VersionID: marked}) {
		t.Fatalf("after the grace: swept %+v, want %s", swept, marked)
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, marked); n != 0 {
		t.Error("the swept record is still there")
	}
	if n := count(t, pool, `SELECT count(*) FROM blobs WHERE version_id = $1`, fresh); n != 1 {
		t.Error("an uploaded archive not yet committed was swept")
	}
	clock.Add(365 * 24 * time.Hour)
	if swept := sweep(); len(swept) != 0 {
		t.Errorf("a year later: swept %+v; an unmarked archive is never swept", swept)
	}
}

// AD-04, INV-8, follow-up review M-9: a Version restored (made the Head
// again) keeps its reception time, so the history keeps its order, but
// pruning keeps it for 30 days after it became the Head, even once passed
// and older than the 10 latest; then it may go like any other.
func TestPruneKeepsAVersionRecentlyMadeHead(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	t0 := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
	clock := newTestClock(st, t0)
	pc := enroll(t, st, "", "PC")
	v := make([]string, 14)
	var saveID string
	var base *string
	for i := 1; i <= 12; i++ {
		if i > 1 {
			clock.Add(24 * time.Hour)
		}
		v[i] = vid(fmt.Sprintf("restored day %d", i))
		saveID = mustPush(t, st, pc, testKey, v[i], base).SaveID
		base = ptr(v[i])
	}

	// 40 days after v1, v1 is restored, then passed by v13 an hour later.
	restored := t0.Add(40 * 24 * time.Hour)
	clock.Set(restored)
	if res, err := st.Commit(ctx, store.CommitInput{PlayerID: pc.PlayerID, DeviceID: pc.ID, Key: testKey, VersionID: v[1], BaseVersionID: ptr(v[12])}); err != nil || res.Head != v[1] {
		t.Fatalf("restore v1 = %+v, %v", res, err)
	}
	var lastHead *time.Time
	if err := pool.QueryRow(ctx, `SELECT last_head_at FROM versions WHERE save_id = $1 AND version_id = $2`, saveID, v[1]).Scan(&lastHead); err != nil {
		t.Fatal(err)
	}
	if lastHead == nil || !lastHead.Equal(restored) {
		t.Fatalf("last_head_at of v1 = %v, want %v", lastHead, restored)
	}
	clock.Add(time.Hour)
	v[13] = vid("restored day 41")
	mustPush(t, st, pc, testKey, v[13], ptr(v[1]))

	// The history keeps the order of reception: v1 stays the oldest.
	h, err := st.History(ctx, pc.PlayerID, saveID)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(h.Versions); n != 13 || h.Versions[n-1].VersionID != v[1] || h.Versions[0].VersionID != v[13] {
		t.Fatalf("history order after the restore: %+v", h.Versions)
	}

	// v2 and v3 go (older than 30 days, beyond the 10 latest); v1, passed
	// an hour ago but the Head 30 days ago at most, stays.
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{Saves: 1, Versions: 2}) {
		t.Fatalf("prune an hour after v1 was passed = %+v, %v; want v2 and v3", stats, err)
	}
	for i, want := range map[int]int{1: 1, 2: 0, 3: 0} {
		if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, saveID, v[i]); n != want {
			t.Errorf("v%d: %d rows, want %d", i, n, want)
		}
	}

	// Exactly 30 days after it became the Head: still kept; one second
	// later it goes.
	clock.Set(restored.Add(30 * 24 * time.Hour))
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{}) {
		t.Fatalf("prune 30 days after the restore = %+v, %v; want nothing", stats, err)
	}
	clock.Add(time.Second)
	if stats, err := st.PruneHistory(ctx); err != nil || stats != (store.PruneStats{Saves: 1, Versions: 1}) {
		t.Fatalf("prune 30 days and a second after the restore = %+v, %v; want v1", stats, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM versions WHERE save_id = $1 AND version_id = $2`, saveID, v[1]); n != 0 {
		t.Error("v1 kept more than 30 days after it was the Head")
	}
}

// INV-18, follow-up review M-3: a 409 names the two sides of its Conflict;
// a Version attached to a Conflict whose incoming side moved is kept
// without becoming a side, and the answer shows it.
func TestHeadChangedNamesTheSidesOfTheConflict(t *testing.T) {
	st, _ := setup(t)
	pc := enroll(t, st, "", "PC")
	laptop := enroll(t, st, pc.PlayerID, "Laptop")
	v1, v2, v3, v4 := vid("sides 1"), vid("sides 2"), vid("sides 3"), vid("sides 4")
	mustPush(t, st, pc, testKey, v1, nil)
	opened := pushStale(t, st, laptop, testKey, v2, nil, nil)
	if !slices.Equal(opened.ConflictVersions, []string{v1, v2}) {
		t.Errorf("new conflict: sides %v, want [v1 v2]", opened.ConflictVersions)
	}
	moved := pushStale(t, st, laptop, testKey, v3, ptr(v2), ptr(opened.ConflictID))
	if moved.ConflictID != opened.ConflictID || !slices.Equal(moved.ConflictVersions, []string{v1, v3}) {
		t.Errorf("attached: %+v, want sides [v1 v3]", moved)
	}
	late := pushStale(t, st, laptop, testKey, v4, ptr(v2), ptr(opened.ConflictID))
	if late.ConflictID != opened.ConflictID || !slices.Equal(late.ConflictVersions, []string{v1, v3}) || slices.Contains(late.ConflictVersions, v4) {
		t.Errorf("attached on a moved incoming side: %+v, want sides [v1 v3] without v4", late)
	}
}
