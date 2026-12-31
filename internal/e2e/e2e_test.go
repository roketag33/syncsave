// Package e2e runs the Daemon operations against the real Service: /v1 API,
// Postgres (embedded, pgtest) and the file driver of the BlobStore. It is
// the Verify of the ticket in a test, with synthetic save folders only.
package e2e

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

type service struct {
	url      string
	st       *store.Store
	pool     *pgxpool.Pool
	blobRoot string
	h        http.Handler
	srv      *httptest.Server
	addr     string
	// requests records every request the Service received.
	requests *requestLog
	// licencePub is the public key of the licence tokens the Service signs
	// (story 7.2); its private key is generated in memory for the test.
	licencePub ed25519.PublicKey
	// releases is the folder of the published version, empty at first
	// (startAccountServiceWith only).
	releases string
}

// request is a request the Service received: its method, its path, its
// query and the device token it carried.
type request struct {
	method, path, query, token string
}

// requestLog records the requests of the Service, so that a test can tell
// which routes a device called. It only records: the answers are those of
// the Service.
type requestLog struct {
	mu   sync.Mutex
	list []request
	// before, when set, runs before the Service answers a request: a test
	// changes the world at that moment, or answers in place of the Service
	// (it then returns true).
	before func(w http.ResponseWriter, r *http.Request) bool
}

func (l *requestLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		l.mu.Lock()
		l.list = append(l.list, request{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, token: token})
		before := l.before
		l.mu.Unlock()
		if before != nil && before(w, r) {
			return
		}
		h.ServeHTTP(w, r)
	})
}

// setBefore sets the hook that runs before the Service answers; nil
// removes it.
func (l *requestLog) setBefore(f func(w http.ResponseWriter, r *http.Request) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.before = f
}

// of returns the requests with this method and path that the device of
// token sent, in the order the Service received them.
func (l *requestLog) of(token, method, path string) []request {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []request
	for _, r := range l.list {
		if r.token == token && r.method == method && r.path == path {
			out = append(out, r)
		}
	}
	return out
}

func startService(t *testing.T) *service {
	t.Helper()
	ctx := context.Background()
	dbURL := pgtest.NewDatabase(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	root := t.TempDir()
	blobs, err := fsblob.New(root)
	if err != nil {
		t.Fatal(err)
	}
	licencePub, licenceKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{Store: st, Blobs: blobs, Catalogs: st, GameBindings: st, LicenceKey: licenceKey})
	if err != nil {
		t.Fatal(err)
	}
	requests := &requestLog{}
	h = requests.wrap(h)
	s := &service{st: st, pool: pool, blobRoot: root, h: h, srv: httptest.NewServer(h), requests: requests, licencePub: licencePub}
	s.url, s.addr = s.srv.URL, s.srv.Listener.Addr().String()
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// stop stops the Service: its address refuses every connection, as when
// roketlab or the network is down.
func (s *service) stop() { s.srv.Close() }

// restart serves the Service again at the same address.
func (s *service) restart(t *testing.T) {
	t.Helper()
	var ln net.Listener
	var err error
	for range 50 {
		if ln, err = net.Listen("tcp", s.addr); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("listen again on %s: %v", s.addr, err)
	}
	srv := httptest.NewUnstartedServer(s.h)
	_ = srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	s.srv = srv
}

// enroll creates a Device of player (a new Player when empty) and returns
// its token, as `syncsave-server admin enroll` does.
func (s *service) enroll(t *testing.T, player, name string) (token, playerID string) {
	t.Helper()
	token, digest := api.NewDeviceToken()
	d, err := s.st.EnrollDevice(context.Background(), store.NewDevice{PlayerID: player, Name: name, TokenSHA256: digest[:]})
	if err != nil {
		t.Fatal(err)
	}
	return token, d.PlayerID
}

func (s *service) blobExists(t *testing.T, player, id string) bool {
	t.Helper()
	key, err := version.BlobKey(player, id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(s.blobRoot, filepath.FromSlash(key)))
	return err == nil
}

// fakeClock is a simulated monotonic clock: Sleep moves time forward at
// once, so no test waits for a stability window.
type fakeClock struct {
	mu  sync.Mutex
	now time.Duration
}

func (c *fakeClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.advance(d)
	return ctx.Err()
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
}

// newDaemon returns the operations of a Windows device whose APPDATA is a
// temporary folder, with a simulated clock and no emulator running.
func newDaemon(t *testing.T, appdata string) (*daemon.Ops, string) {
	ops, dir, _ := newDaemonClock(t, appdata)
	return ops, dir
}

func newDaemonClock(t *testing.T, appdata string) (*daemon.Ops, string, *fakeClock) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	clock := &fakeClock{}
	ops, err := daemon.New(daemon.Config{
		StateDir:  dir,
		GOOS:      "windows",
		Getenv:    synthtest.Env(appdata),
		Clock:     clock,
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return ops, dir, clock
}

func byKey(res daemon.PushResult) map[string]daemon.PushItem {
	out := map[string]daemon.PushItem{}
	for _, it := range res.Items {
		out[it.Adapter+"/"+it.Key.TitleID] = it
	}
	return out
}

// Verify of the ticket: device A scans Eden and Lichii and pushes; device B
// of the same Player pushes another content for game A from a base that is
// no longer the Head: 409, a Conflict with both Versions, both archives
// kept; the same push again reuses the Conflict; game B, identical, stays
// a single Version.
func TestE2EScanPushConflict(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Deck")

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	devA, _ := newDaemon(t, appA)
	if _, err := devA.Enroll(ctx, svc.url, tokenA); err != nil {
		t.Fatal(err)
	}
	scan, err := devA.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Emulators) != 2 || len(scan.Saves) != 2 || len(scan.Saves[0].Bindings) != 2 {
		t.Fatalf("scan of A: %+v", scan)
	}
	resA, err := devA.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	itemsA := byKey(resA)
	if len(itemsA) != 4 {
		t.Fatalf("push of A: %+v", resA)
	}
	for k, it := range itemsA {
		// Eden sends each Version; Lichii holds the same ones.
		want := daemon.ActionUpload
		if it.Adapter == "lichii" {
			want = daemon.ActionNothing
		}
		if it.State != daemon.StateUpToDate || it.Action != want || it.Head != it.VersionID {
			t.Errorf("push of A, %s: %+v", k, it)
		}
	}
	headA := itemsA["eden/"+synthtest.TitleA].VersionID
	if !svc.blobExists(t, player, headA) {
		t.Errorf("archive of %s is not at its blob key", headA)
	}
	resA, err = devA.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(resA) {
		if it.State != daemon.StateUpToDate || it.Action != daemon.ActionNothing {
			t.Errorf("second push of A, %s: %+v", k, it)
		}
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{
		"save.bin": "progress of game A on the Deck", "prod.keys": "never sent",
	})
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	devB, stateB := newDaemon(t, appB)
	if _, err := devB.Enroll(ctx, svc.url, tokenB); err != nil {
		t.Fatal(err)
	}
	if _, err := devB.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	resB, err := devB.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	itemsB := byKey(resB)
	conflictA := itemsB["eden/"+synthtest.TitleA]
	if conflictA.State != daemon.StateConflict || conflictA.Head != headA || conflictA.ConflictID == "" {
		t.Fatalf("stale push of B: %+v", conflictA)
	}
	// Game B on B is the Head already: nothing to send.
	if itB := itemsB["eden/"+synthtest.TitleB]; itB.State != daemon.StateUpToDate || itB.VersionID != itemsA["eden/"+synthtest.TitleB].VersionID || itB.Head != itB.VersionID {
		t.Errorf("identical game B on B: %+v", itB)
	}
	if !svc.blobExists(t, player, conflictA.VersionID) || !svc.blobExists(t, player, headA) {
		t.Error("an archive of the Conflict is missing")
	}

	again, err := devB.Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := byKey(again)["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict || it.ConflictID != conflictA.ConflictID {
		t.Errorf("repeated push: %+v, want conflict %s", it, conflictA.ConflictID)
	}

	saves, err := devB.Saves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keyA := protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
	var found bool
	for _, s := range saves.Saves {
		if s.Key != keyA {
			if len(s.OpenConflicts) != 0 {
				t.Errorf("%s has a conflict", s.Key.TitleID)
			}
			continue
		}
		found = true
		if s.Head == nil || *s.Head != headA {
			t.Errorf("Head of A moved: %v", s.Head)
		}
		if len(s.OpenConflicts) != 1 || len(s.OpenConflicts[0].Versions) != 2 {
			t.Fatalf("conflicts of A: %+v", s.OpenConflicts)
		}
		c := s.OpenConflicts[0]
		ids := map[string]bool{c.Versions[0].VersionID: true, c.Versions[1].VersionID: true}
		if c.ConflictID != conflictA.ConflictID || !ids[headA] || !ids[conflictA.VersionID] {
			t.Errorf("conflict %+v", c)
		}
		for _, v := range c.Versions {
			if v.ReceivedAt.IsZero() || v.SessionDurationMS != nil {
				t.Errorf("version %+v: received_at set by the Service, session duration unknown", v)
			}
		}
	}
	if !found || len(saves.Saves) != 2 {
		t.Errorf("saves %+v", saves)
	}

	var conflicts int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM conflicts WHERE status = 'open'`).Scan(&conflicts); err != nil || conflicts != 1 {
		t.Errorf("%d open conflicts (%v), want 1", conflicts, err)
	}

	// INV-4: the conflict left the base of B unchanged (none yet).
	stB, err := state.Load(stateB)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range stB.Bindings {
		if b.TitleID == synthtest.TitleA && b.BaseVersionID != nil {
			t.Errorf("the conflict moved the base of B to %s", *b.BaseVersionID)
		}
	}
}

// Verify of story 2.2 with the real Service: the Service is stopped; the
// player plays in Eden and closes it; finish writes the progress into
// Lichii at once and keeps the Version in the queue. The Service comes
// back: the loop of the Daemon sends the queue without a command, and the
// upload delay is measured on the monotonic clock.
func TestE2EOfflineFinishThenCatchUp(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, player := svc.enroll(t, "", "PC")
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	dev, stateDir, clock := newDaemonClock(t, app)
	if _, err := dev.Enroll(ctx, svc.url, token); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, it := range byKey(first) {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync %s: %+v", k, it)
		}
	}

	svc.stop()
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress made offline"})
	res, err := dev.Finish(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	items := byKey(res)
	eden, lichii := items["eden/"+synthtest.TitleA], items["lichii/"+synthtest.TitleA]
	if eden.State != daemon.StateUploadPending || eden.Action != daemon.ActionUpload {
		t.Errorf("eden offline: %+v", eden)
	}
	if !lichii.Written || lichii.State != daemon.StateUploadPending || lichii.VersionID != eden.VersionID {
		t.Errorf("lichii offline: %+v", lichii)
	}
	lichiiSave := filepath.Join(app, "lichii", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileA, synthtest.TitleA, "save.bin")
	if b, err := os.ReadFile(lichiiSave); err != nil || string(b) != "progress made offline" {
		t.Errorf("Lichii save.bin = %q, %v", b, err)
	}
	if svc.blobExists(t, player, eden.VersionID) {
		t.Error("the archive reached the stopped Service")
	}

	svc.restart(t)
	clock.advance(30 * time.Second)
	if err := dev.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if !svc.blobExists(t, player, eden.VersionID) {
		t.Fatal("the queue was not sent once the Service came back")
	}
	saves, err := dev.Saves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range saves.Saves {
		if s.Key.TitleID == synthtest.TitleA && (s.Head == nil || *s.Head != eden.VersionID) {
			t.Errorf("Head of A %v, want %s", s.Head, eden.VersionID)
		}
	}
	st, err := state.Load(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Queue) != 0 {
		t.Errorf("queue %+v", st.Queue)
	}
	// 10 s of stability window, then 30 s until the next try.
	if n := len(st.UploadDelays); n != 1 || st.UploadDelays[0] != (state.UploadDelay{VersionID: eden.VersionID, DelayMS: 40_000}) {
		t.Errorf("delays %+v", st.UploadDelays)
	}
	status, err := dev.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range status.Saves {
		for _, b := range s.Bindings {
			if b.State != daemon.StateUpToDate {
				t.Errorf("%s/%s: %+v", b.Adapter, s.Key.TitleID, b)
			}
		}
	}
	// No vault archive is named after a path of the device.
	for _, b := range st.Bindings {
		for _, v := range b.Vault {
			if strings.Contains(v, app) {
				t.Errorf("vault entry %q holds a path of the device", v)
			}
		}
	}
}
