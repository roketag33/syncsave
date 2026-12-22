package e2e

// Verify of story 8.1 with the real Service and a WebDAV test server: the
// player connects their own storage once from A, B gets it without any
// input, the archives of the new Versions go to the storage of the Player
// and the Service only commits them (AD-06, AD-13). Synthetic save folders
// only; simulated monotonic clocks; the WebDAV server is in memory, behind
// TLS.

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	svcclient "github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// storageTestKey seals the storage credentials in these tests only.
var storageTestKey = bytes.Repeat([]byte{0x5a}, credentials.KeySize)

// storageLog is the JSON log of the Service and of the Daemons of a test,
// written by several goroutines.
type storageLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *storageLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *storageLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// startStorageService is startService with a key to seal the storage
// credentials and a JSON log into logw.
func startStorageService(t *testing.T, logw io.Writer) *service {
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
	sealer, err := credentials.NewSealer(storageTestKey)
	if err != nil {
		t.Fatal(err)
	}
	h, err := api.New(api.Options{
		Store: st, Blobs: blobs, Catalogs: st, Storage: st, Sealer: sealer,
		Logger: slog.New(slog.NewJSONHandler(logw, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	requests := &requestLog{}
	h = requests.wrap(h)
	s := &service{st: st, pool: pool, blobRoot: root, h: h, srv: httptest.NewServer(h), requests: requests}
	s.url, s.addr = s.srv.URL, s.srv.Listener.Addr().String()
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// newStorageDaemon is newDaemonClock with the client of the WebDAV test
// server and a JSON log into logw.
func newStorageDaemon(t *testing.T, appdata string, hc *http.Client, logw io.Writer, mods ...func(*daemon.Config)) (*daemon.Ops, string, *fakeClock) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	clock := &fakeClock{}
	cfg := daemon.Config{
		StateDir:          dir,
		GOOS:              "windows",
		Getenv:            synthtest.Env(appdata),
		Clock:             clock,
		Processes:         func() (map[string]bool, error) { return map[string]bool{}, nil },
		Logger:            slog.New(slog.NewJSONHandler(logw, &slog.HandlerOptions{Level: slog.LevelDebug})),
		StorageHTTPClient: hc,
	}
	for _, mod := range mods {
		mod(&cfg)
	}
	ops, err := daemon.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return ops, dir, clock
}

// storageEnv is one Player made as in story 7.1 (A created the account and
// sent game A to the Service, B joined by a pairing code), with a WebDAV
// storage not connected yet.
type storageEnv struct {
	svc    *service
	wd     *webdavtest.Server
	log    *storageLog
	player string
	a, b   *device
	// head is the Version of game A that A sent to the Service before any
	// storage was connected (E08-REQ-25).
	head string
}

func newStorageEnv(t *testing.T) *storageEnv {
	t.Helper()
	ctx := context.Background()
	log := &storageLog{}
	wd := webdavtest.New(t)
	svc := startStorageService(t, log)

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	opsA, dirA, clockA := newStorageDaemon(t, appA, wd.Client(), log)
	acc, err := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"})
	if err != nil {
		t.Fatal(err)
	}
	stA, err := state.Load(dirA)
	if err != nil {
		t.Fatal(err)
	}
	a := &device{ops: opsA, appdata: appA, profile: synthtest.ProfileA, stateDir: dirA, clock: clockA, token: stA.DeviceToken}
	res, err := opsA.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := itemA(t, res, "eden").VersionID
	if !protocol.ValidVersionID(head) || !svc.blobExists(t, acc.PlayerID, head) {
		t.Fatalf("first sync of A: game A not at the Service: %+v", res)
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileB, synthtest.TitleA, nil)
	opsB, dirB, clockB := newStorageDaemon(t, appB, wd.Client(), log)
	waiting, err := opsB.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opsA.Pair(ctx, waiting.PairingCode); err != nil {
		t.Fatal(err)
	}
	clockB.advance(30 * time.Second)
	if linked, err := opsB.JoinStatus(ctx); err != nil || linked.State != daemon.JoinLinked || linked.PlayerID != acc.PlayerID {
		t.Fatalf("link of B: %+v, %v", linked, err)
	}
	stB, err := state.Load(dirB)
	if err != nil {
		t.Fatal(err)
	}
	b := &device{ops: opsB, appdata: appB, profile: synthtest.ProfileB, stateDir: dirB, clock: clockB, token: stB.DeviceToken}
	return &storageEnv{svc: svc, wd: wd, log: log, player: acc.PlayerID, a: a, b: b, head: head}
}

// connectA connects the storage from A with the password of the WebDAV
// server.
func (e *storageEnv) connectA(t *testing.T) {
	t.Helper()
	st, err := e.a.ops.ConnectStorage(context.Background(), daemon.StorageRequest{URL: e.wd.URL, Username: e.wd.User, Password: e.wd.Password})
	if err != nil {
		t.Fatalf("connection from A: %v", err)
	}
	if st.State != daemon.StorageConnected || st.URL != e.wd.URL || st.Username != e.wd.User {
		t.Fatalf("connection from A: %+v", st)
	}
}

// changeA changes game A in Eden on A and synchronises A.
func (e *storageEnv) changeA(t *testing.T, text string) (daemon.SyncItem, string) {
	t.Helper()
	synthtest.SwitchSave(t, e.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": text})
	res, err := e.a.ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := content(t, e.a.folderA("eden"))
	return itemA(t, res, "eden"), id
}

// key is the blob key of Version id of the Player, the same at the Service
// and in the storage of the Player.
func (e *storageEnv) key(t *testing.T, id string) string {
	t.Helper()
	k, err := version.BlobKey(e.player, id)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// location reads where the Service says the archive of id is kept.
func (e *storageEnv) location(t *testing.T, id string) string {
	t.Helper()
	var loc string
	if err := e.svc.pool.QueryRow(context.Background(),
		`SELECT location FROM blobs WHERE player_id::text = $1 AND version_id = $2`, e.player, id).Scan(&loc); err != nil {
		t.Fatalf("location of %s: %v", id, err)
	}
	return loc
}

// serviceHead is the Head of game A at the Service.
func (e *storageEnv) serviceHead(t *testing.T) string {
	t.Helper()
	c, err := svcclient.New(e.svc.url, e.a.token, nil)
	if err != nil {
		t.Fatal(err)
	}
	saves, err := c.Saves(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, sv := range saves.Saves {
		if sv.Key == switchKey(synthtest.TitleA) && sv.Head != nil {
			return *sv.Head
		}
	}
	t.Fatalf("no Head of game A at the Service: %+v", saves)
	return ""
}

// queue is the queue of a device, read from its state.json.
func queue(t *testing.T, d *device) []state.QueueEntry {
	t.Helper()
	st, err := state.Load(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return st.Queue
}

// storageOf is the storage kept in the state.json of a device.
func storageOf(t *testing.T, d *device) *state.StorageState {
	t.Helper()
	st, err := state.Load(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return st.Storage
}

// checkNoSecret (E08-REQ-10, INV-20): no password of the test appears in
// the logs of the Service and of the Daemons, nor in a path or a query
// the Service received.
func (e *storageEnv) checkNoSecret(t *testing.T, secrets ...string) {
	t.Helper()
	logs := e.log.String()
	if !strings.Contains(logs, "/v1/storage") {
		t.Errorf("the log of the Service has no line for /v1/storage:\n%s", logs)
	}
	e.svc.requests.mu.Lock()
	defer e.svc.requests.mu.Unlock()
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if strings.Contains(logs, s) {
			t.Errorf("a log holds the app password")
		}
		for _, r := range e.svc.requests.list {
			if strings.Contains(r.path, s) || strings.Contains(r.query, s) {
				t.Errorf("%s %s holds the app password", r.method, r.path)
			}
		}
	}
}

// TestE2EStorageConnectAndSecondDevice (E08-REQ-01 to E08-REQ-03,
// E08-REQ-05, E08-REQ-06, E08-REQ-08, E08-REQ-09, E08-REQ-11,
// E08-REQ-13, E08-REQ-16 to E08-REQ-18, E08-REQ-25): a refused attempt
// keeps nothing; A connects its storage, which the Service keeps sealed; B
// is connected without any input; a Device of another account is not. The
// Version sent before stays at the Service and is still served; the new one
// goes to the storage of the Player, read back before the commit, and the
// Service takes no archive of this Player any more.
func TestE2EStorageConnectAndSecondDevice(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	wrong := "wrong-" + e.wd.Password

	// Refusals keep nothing, neither at the Service nor in state.json.
	_, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{URL: "http://cloud.example/remote.php/dav/files/x/", Username: e.wd.User, Password: e.wd.Password})
	if codeOf(err) != daemon.CodeStorageURLInsecure {
		t.Errorf("plain http towards a public host: %v, want storage_url_insecure", err)
	}
	_, err = e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{URL: e.wd.URL, Username: e.wd.User, Password: wrong})
	if codeOf(err) != daemon.CodeStorageAuthFailed {
		t.Errorf("wrong password: %v, want storage_auth_failed", err)
	}
	if err != nil && (strings.Contains(err.Error(), wrong) || strings.Contains(err.Error(), e.wd.Password)) {
		t.Errorf("the error of a refused connection holds the password: %v", err)
	}
	var rows int
	if err := e.svc.pool.QueryRow(ctx, `SELECT count(*) FROM storage_connections`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d storage connections after the refusals (%v)", rows, err)
	}
	if s := storageOf(t, e.a); s != nil {
		t.Errorf("state.json of A keeps a storage after the refusals: %s %s", s.URL, s.Username)
	}

	// A connects: the test file was written, read back and removed.
	puts, gets := e.wd.Requests(http.MethodPut), e.wd.Requests(http.MethodGet)
	e.connectA(t)
	if e.wd.Requests(http.MethodPut) <= puts || e.wd.Requests(http.MethodGet) <= gets || e.wd.Requests(http.MethodDelete) == 0 {
		t.Errorf("connection test: PUT %d, GET %d, DELETE %d requests", e.wd.Requests(http.MethodPut), e.wd.Requests(http.MethodGet), e.wd.Requests(http.MethodDelete))
	}
	if files := e.wd.Files(); len(files) != 0 {
		t.Errorf("the connection test left files in the storage: %v", keysOf(files))
	}
	if s := storageOf(t, e.a); s == nil || s.Kind != protocol.StorageKindWebDAV || s.URL != e.wd.URL || s.Username != e.wd.User || s.Password != e.wd.Password || s.Error != "" {
		t.Errorf("storage in state.json of A: %+v", s)
	}
	// E08-REQ-06: the Service keeps the password sealed only.
	var url, username string
	var sealed []byte
	if err := e.svc.pool.QueryRow(ctx, `SELECT url, username, password_sealed FROM storage_connections WHERE player_id::text = $1`, e.player).
		Scan(&url, &username, &sealed); err != nil {
		t.Fatal(err)
	}
	if url != e.wd.URL || username != e.wd.User || len(sealed) == 0 || bytes.Contains(sealed, []byte(e.wd.Password)) {
		t.Errorf("storage row: %s %s, %d sealed bytes holding the password: %v", url, username, len(sealed), bytes.Contains(sealed, []byte(e.wd.Password)))
	}

	// E08-REQ-09, OKR-5: B, paired by code, is connected without any input.
	stB, err := e.b.ops.StorageStatus(ctx)
	if err != nil || stB.State != daemon.StorageConnected || stB.URL != e.wd.URL || stB.Username != e.wd.User {
		t.Fatalf("storage of B: %+v, %v", stB, err)
	}
	if s := storageOf(t, e.b); s == nil || s.Password != e.wd.Password {
		t.Errorf("state.json of B does not keep the credential: %+v", s != nil)
	}
	// A Device of another account: no storage.
	otherToken, _ := e.svc.enroll(t, "", "Other")
	otherOps, _, _ := newStorageDaemon(t, t.TempDir(), e.wd.Client(), e.log)
	if _, err := otherOps.Enroll(ctx, e.svc.url, otherToken); err != nil {
		t.Fatal(err)
	}
	if st, err := otherOps.StorageStatus(ctx); err != nil || st.State != daemon.StorageNotConnected || st.URL != "" {
		t.Errorf("storage of a device of another account: %+v, %v", st, err)
	}
	if c, err := svcclient.New(e.svc.url, otherToken, nil); err != nil {
		t.Fatal(err)
	} else if _, err := c.GetStorage(ctx); !svcclient.IsCode(err, protocol.CodeStorageNotConnected) {
		t.Errorf("GET /v1/storage by another account: %v, want 404 storage_not_connected", err)
	}

	// E08-REQ-25: the Version sent before stays at the Service and is
	// still served there.
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != e.head {
		t.Errorf("prepare of B: %+v, want the hosted Version %s", it, e.head)
	}
	if !e.svc.blobExists(t, e.player, e.head) || e.location(t, e.head) != protocol.BlobLocationService {
		t.Error("the Version sent before the connection left the Service")
	}

	// E08-REQ-13, E08-REQ-16 to E08-REQ-18: the new Version goes to the
	// storage of the Player, read back before the commit.
	propfinds := e.wd.Requests("PROPFIND")
	hosted := tree(t, filepath.Join(e.svc.blobRoot, "syncsave", e.player))
	it, versionA := e.changeA(t, "progress of game A, kept in the storage of the player")
	if it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A: %+v, want Head %s", it, versionA)
	}
	if _, ok := e.wd.Files()[e.key(t, versionA)]; !ok {
		t.Errorf("no archive under %s in the storage: %v", e.key(t, versionA), keysOf(e.wd.Files()))
	}
	if e.wd.Requests("PROPFIND") <= propfinds {
		t.Error("the archive was not read back (PROPFIND) before the commit")
	}
	if e.location(t, versionA) != protocol.BlobLocationPlayer || e.serviceHead(t) != versionA {
		t.Errorf("Version of A at the Service: location %s, Head %s", e.location(t, versionA), e.serviceHead(t))
	}
	// E08-REQ-17: nothing of the new Version under the root of fsblob.
	if e.svc.blobExists(t, e.player, versionA) {
		t.Error("the archive of the new Version is under the root of fsblob")
	}
	// Only the archives sent before the connection (games A and B) stay
	// there.
	files := tree(t, filepath.Join(e.svc.blobRoot, "syncsave", e.player))
	if len(files) != len(hosted) || len(hosted) == 0 {
		t.Errorf("files of the Player under the root of fsblob: %d, want the %d hosted before the connection", len(files), len(hosted))
	}
	for p := range files {
		if _, ok := hosted[p]; !ok {
			t.Errorf("new file %s of the Player under the root of fsblob", p)
		}
	}
	// The history tells where each archive is kept.
	c, err := svcclient.New(e.svc.url, e.a.token, nil)
	if err != nil {
		t.Fatal(err)
	}
	saves, err := c.Saves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	locations := map[string]string{}
	for _, sv := range saves.Saves {
		if sv.Key != switchKey(synthtest.TitleA) {
			continue
		}
		h, err := c.History(ctx, sv.SaveID)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range h.Versions {
			locations[v.VersionID] = v.BlobLocation
		}
	}
	if locations[e.head] != protocol.BlobLocationService || locations[versionA] != protocol.BlobLocationPlayer {
		t.Errorf("blob_location in the history: %v", locations)
	}
	// The Service takes no archive of this Player any more.
	if _, err := c.PutBlob(ctx, versionA, strings.NewReader("x"), 1); !svcclient.IsCode(err, protocol.CodePlayerStorageConnected) {
		t.Errorf("PUT /v1/blobs with a storage connected: %v, want 409 player_storage_connected", err)
	}
	e.checkNoSecret(t, e.wd.Password, wrong)
}

// TestE2EStoragePrepareAndTamperedArchive (E08-REQ-20): B gets the Version
// of A from the storage of the Player after the Service answered 409
// blob_in_player_storage, checked and written; an altered archive is
// refused (fetch_invalid) and the folder of B stays as it was.
func TestE2EStoragePrepareAndTamperedArchive(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	_, versionA := e.changeA(t, "progress of game A on the PC, in the storage")

	gets := e.wd.Requests(http.MethodGet)
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA {
		t.Fatalf("prepare of B: %+v, want %s written", it, versionA)
	}
	if id, _ := content(t, e.b.folderA("eden")); id != versionA {
		t.Errorf("folder of game A on B holds %s, want %s", id, versionA)
	}
	if n := len(e.svc.requests.of(e.b.token, http.MethodGet, "/v1/blobs/"+versionA)); n != 1 {
		t.Errorf("B asked the Service for the archive %d times, want 1 (answered 409)", n)
	}
	if e.wd.Requests(http.MethodGet) <= gets {
		t.Error("B did not read the archive in the storage of the Player")
	}
	if s := storageOf(t, e.b); s == nil || s.Password != e.wd.Password {
		t.Error("B did not keep the credential it got from the Service")
	}

	// An altered archive in the storage: refused, nothing written.
	_, versionA2 := e.changeA(t, "second progress of game A on the PC")
	before := tree(t, e.b.folderA("eden"))
	e.wd.Tamper(e.key(t, versionA2), []byte("this is not the archive of the version"))
	res, err = e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateBehind || it.Cause != daemon.CauseFetchInvalid || it.Written || it.Head != versionA2 {
		t.Errorf("prepare of B with an altered archive: %+v, want behind (fetch_invalid)", it)
	}
	after := tree(t, e.b.folderA("eden"))
	if len(after) != len(before) {
		t.Errorf("the folder of B changed: %d files, had %d", len(after), len(before))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("file %s of B changed after a refused archive", p)
		}
	}
	e.checkNoSecret(t, e.wd.Password)
}

// TestE2EStorageConflict (E08-REQ-19, INV-4): A and B change game A from
// the same base; B gets the storage from the Service when it is refused an
// upload (409 player_storage_connected). Both archives are in the storage
// of the Player, two Versions, one open Conflict.
func TestE2EStorageConflict(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	if res, err := e.b.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	} else if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || it.VersionID != e.head {
		t.Fatalf("first sync of B: %+v", it)
	}
	if s := storageOf(t, e.b); s != nil {
		t.Fatal("B knows the storage before it needs it")
	}
	_, versionA := e.changeA(t, "progress of game A on the PC")
	synthtest.SwitchSave(t, e.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": "progress of game A on the Deck"})
	resB, err := e.b.ops.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versionB, _ := content(t, e.b.folderA("eden"))
	if it := itemA(t, resB, "eden"); it.State != daemon.StateConflict || it.VersionID != versionB {
		t.Fatalf("sync of B: %+v, want a conflict", it)
	}
	if s := storageOf(t, e.b); s == nil || s.URL != e.wd.URL {
		t.Error("B did not take the storage from the Service")
	}
	files := e.wd.Files()
	for _, id := range []string{versionA, versionB} {
		if _, ok := files[e.key(t, id)]; !ok {
			t.Errorf("no archive of %s in the storage", id)
		}
		if loc := e.location(t, id); loc != protocol.BlobLocationPlayer {
			t.Errorf("location of %s: %s", id, loc)
		}
		if e.svc.blobExists(t, e.player, id) {
			t.Errorf("the archive of %s is under the root of fsblob", id)
		}
	}
	cs := e.svc.openConflicts(t)
	if len(cs) != 1 || cs[0].head != versionA || cs[0].incoming != versionB {
		t.Errorf("open conflicts %+v, want one between %s and %s", cs, versionA, versionB)
	}
	e.checkNoSecret(t, e.wd.Password)
}

// TestE2EStorageOutageThenTick (E08-REQ-21, E08-REQ-22, OKR-3, INV-3,
// INV-9): the storage does not answer during a sync: the Binding fails
// with storage_unavailable, the Version stays queued, the folder intact;
// when the storage answers again, the next tick 30 s later commits it
// without any command.
func TestE2EStorageOutageThenTick(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)

	e.wd.Down()
	it, versionA := e.changeA(t, "progress of game A while the storage is down")
	if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageUnavailable {
		t.Fatalf("sync with the storage down: %+v, want failed (storage_unavailable)", it)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v, want %s", q, versionA)
	}
	if id, _ := content(t, e.a.folderA("eden")); id != versionA {
		t.Errorf("folder of A holds %s, want %s", id, versionA)
	}
	if e.serviceHead(t) != e.head {
		t.Error("the Service moved its Head while the storage was down")
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageUnavailable {
		t.Errorf("storage of A during the outage: %+v, %v", st, err)
	}
	if b := bindingOf(t, mustState(t, e.a), "eden", synthtest.ProfileA, synthtest.TitleA); b.State != daemon.StateFailed || b.Cause != daemon.CauseStorageUnavailable {
		t.Errorf("Binding of A: %s (%s)", b.State, b.Cause)
	}

	e.wd.Up()
	e.a.clock.advance(30 * time.Second)
	if err := e.a.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A after the tick: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service after the tick: %s, want %s", head, versionA)
	}
	if _, ok := e.wd.Files()[e.key(t, versionA)]; !ok {
		t.Error("no archive in the storage after the tick")
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of A after the tick: %+v, %v", st, err)
	}
	e.checkNoSecret(t, e.wd.Password)
}

func mustState(t *testing.T, d *device) *state.State {
	t.Helper()
	st, err := state.Load(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// TestE2EStorageRefusedThenReconnect (E08-REQ-23): the storage refuses the
// credential during a sync: the storage is in error (storage_auth_failed)
// and is not contacted again while it lasts; a reconnection with the new
// app password connects it again and the queue leaves; B takes the new
// credential from the Service.
func TestE2EStorageRefusedThenReconnect(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.connectA(t)
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Fatalf("storage of B: %+v, %v", st, err)
	}
	old := e.wd.Password
	fresh := "renewed-" + old
	e.wd.SetPassword(fresh)

	it, versionA := e.changeA(t, "progress of game A after the password changed")
	if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageAuthFailed {
		t.Fatalf("sync with a refused password: %+v, want failed (storage_auth_failed)", it)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageError || st.Code != daemon.CodeStorageAuthFailed {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
	// No call to the storage while the refusal lasts.
	calls := e.wd.Requests("")
	e.a.clock.advance(30 * time.Second)
	if err := e.a.ops.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.wd.Requests(""); n != calls {
		t.Errorf("%d requests to the storage while it refuses the credential, want none", n-calls)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v", q)
	}

	st, err := e.a.ops.ReconnectStorage(ctx, daemon.StorageRequest{Password: fresh})
	if err != nil || st.State != daemon.StorageConnected || st.Code != "" {
		t.Fatalf("reconnection of A: %+v, %v", st, err)
	}
	if s := storageOf(t, e.a); s == nil || s.Password != fresh || s.Error != "" {
		t.Error("state.json of A does not keep the new password")
	}
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A after the reconnection: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service: %s, want %s", head, versionA)
	}
	// B still holds the old password; a reconnection without a password
	// takes the new one from the Service.
	if st, err := e.b.ops.ReconnectStorage(ctx, daemon.StorageRequest{}); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("reconnection of B: %+v, %v", st, err)
	}
	if s := storageOf(t, e.b); s == nil || s.Password != fresh {
		t.Error("B did not take the new password from the Service")
	}
	e.checkNoSecret(t, old, fresh)
}

// TestE2EStorageNextcloudLogin (E08-REQ-04): a Nextcloud Login Flow
// started from A waits for the approval, then connects the credential it
// gives; a login not approved within 20 minutes on the monotonic clock
// expires.
func TestE2EStorageNextcloudLogin(t *testing.T) {
	ctx := context.Background()
	e := newStorageEnv(t)
	e.wd.LoginFlow(e.wd.User, e.wd.Password)

	st, err := e.a.ops.ConnectStorage(ctx, daemon.StorageRequest{Nextcloud: e.wd.Origin})
	if err != nil || st.State != daemon.StorageWaitingLogin || !strings.HasPrefix(st.LoginURL, e.wd.Origin+"/") {
		t.Fatalf("start of the login: %+v, %v", st, err)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageWaitingLogin {
		t.Errorf("login not approved yet: %+v, %v", st, err)
	}
	if s := storageOf(t, e.a); s != nil {
		t.Error("state.json keeps a storage before the approval")
	}
	e.wd.ApproveLogin()
	st, err = e.a.ops.StorageStatus(ctx)
	if err != nil || st.State != daemon.StorageConnected || st.URL != e.wd.URL || st.Username != e.wd.User {
		t.Fatalf("approved login: %+v, %v", st, err)
	}
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of B after the login of A: %+v, %v", st, err)
	}

	// A new login, never approved, expires after 20 minutes; the storage
	// already connected stays.
	if st, err := e.a.ops.ReconnectStorage(ctx, daemon.StorageRequest{Nextcloud: e.wd.Origin}); err != nil || st.State != daemon.StorageWaitingLogin {
		t.Fatalf("second login: %+v, %v", st, err)
	}
	e.a.clock.advance(21 * time.Minute)
	if _, err := e.a.ops.StorageStatus(ctx); codeOf(err) != daemon.CodeStorageLoginExpired {
		t.Errorf("login after 21 minutes: %v, want storage_login_expired", err)
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of A after the expired login: %+v, %v", st, err)
	}
	e.checkNoSecret(t, e.wd.Password)
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
