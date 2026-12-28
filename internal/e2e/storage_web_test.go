package e2e

// Verify of story 8.4 with the real Service, its web account space and
// WebDAV test servers: the player connects their storage from the Storage
// panel (generic WebDAV or the Nextcloud Login Flow led by the Service),
// sees it in error once a Device reports that it refused the credential,
// reconnects it there, and replaces it before any archive is kept; the
// Daemons take the credential the web kept without any input, and a
// Daemon that still writes to the former storage is told so by the commit
// (storage_changed). Synthetic save folders only; simulated monotonic
// clocks; no password in a page, a log, a path or a query (INV-20).

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// startWebStorageService starts the Service as roketlab runs it for story
// 8.4: /v1 with a key to seal the storage credentials, and the pages with
// the web account space and its Storage panel, which reaches the storage
// through the guarded client hc. Both log in JSON into logw.
func startWebStorageService(t *testing.T, logw io.Writer, hc *http.Client, google *storageoauth.Google) *service {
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
	sealer, err := credentials.NewSealer(storageTestKey)
	if err != nil {
		t.Fatal(err)
	}
	keys := web.NewAttemptLimiter(web.MaxWrongAttemptsPerHour, nil)
	sync, err := api.New(api.Options{
		Store: st, Blobs: blobs, Catalogs: st, GameBindings: st, LicenceKey: licenceKey,
		AccountWeb: st, KeyAttempts: keys, Storage: st, Sealer: sealer, Google: google,
		Logger: slog.New(slog.NewJSONHandler(logw, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := web.New(web.Options{
		Store: st, Catalog: cat, Logger: web.NewLogger(logw),
		Account: &web.Account{Store: st, Blobs: blobs, KeyAttempts: keys,
			Storage: &web.AccountStorage{Store: st, Sealer: sealer, HTTPClient: hc, Google: google}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/", sync)
	mux.Handle("/", pages)
	requests := &requestLog{}
	h := requests.wrap(mux)
	s := &service{st: st, pool: pool, blobRoot: root, h: h, srv: httptest.NewServer(h), requests: requests, licencePub: licencePub}
	s.url, s.addr = s.srv.URL, s.srv.Listener.Addr().String()
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// guardedClientOf is the client the Storage panel uses in these tests: the
// guarded client of story 8.3, allowed to reach the loopback address of the
// WebDAV test servers, trusting their certificate. Every httptest TLS
// server serves the same test certificate, so the client of one WebDAV test
// server trusts them all (trustsAll checks it).
func guardedClientOf(wd *webdavtest.Server) *http.Client {
	tr := wd.Client().Transport.(*http.Transport)
	return webdav.NewGuardedHTTPClient(webdav.GuardOptions{AllowLoopback: true, TLSConfig: tr.TLSClientConfig.Clone()})
}

// trustsAll fails the test at once when the client of wds[0] does not
// trust the certificate of the other servers.
func trustsAll(t *testing.T, wds ...*webdavtest.Server) {
	t.Helper()
	hc := wds[0].Client()
	for _, wd := range wds[1:] {
		resp, err := hc.Get(wd.Origin + "/")
		if err != nil {
			t.Fatalf("the client of one WebDAV test server does not reach another one: %v", err)
		}
		_ = resp.Body.Close()
	}
}

// newWebStorageEnv is newStorageEnv on the Service of startWebStorageService:
// A created the account and sent game A to the Service, B joined by a
// pairing code; no storage is connected. wds[0] is env.wd; the Daemons and
// the Storage panel trust every server of wds.
func newWebStorageEnv(t *testing.T, wds ...*webdavtest.Server) *storageEnv {
	t.Helper()
	return newWebStorageEnvWith(t, nil, nil, wds...)
}

// newWebStorageEnvWith is newWebStorageEnv with Google Drive offered by
// google (nil: hidden) and the configuration of the Daemons changed by mod.
func newWebStorageEnvWith(t *testing.T, google *storageoauth.Google, mod func(*daemon.Config), wds ...*webdavtest.Server) *storageEnv {
	t.Helper()
	var mods []func(*daemon.Config)
	if mod != nil {
		mods = append(mods, mod)
	}
	ctx := context.Background()
	trustsAll(t, wds...)
	log := &storageLog{}
	wd := wds[0]
	svc := startWebStorageService(t, log, guardedClientOf(wd), google)

	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	opsA, dirA, clockA := newStorageDaemon(t, appA, wd.Client(), log, mods...)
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
	opsB, dirB, clockB := newStorageDaemon(t, appB, wd.Client(), log, mods...)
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

// webStorage drives the Storage panel of the account space for an env and
// keeps every page the Service answered, to look for secrets in them.
type webStorage struct {
	t     *testing.T
	e     *storageEnv
	cat   *i18n.Catalog
	pages []string
}

func newWebStorage(t *testing.T, e *storageEnv) *webStorage {
	t.Helper()
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	return &webStorage{t: t, e: e, cat: cat}
}

// open opens the account space in lang by an access link of A.
func (w *webStorage) open(lang string) *browser {
	w.t.Helper()
	b := newBrowser(w.t, w.e.svc)
	w.pages = append(w.pages, b.open(w.e.a.ops, lang))
	return b
}

// board is the dashboard of b in lang.
func (w *webStorage) board(b *browser, lang string) string {
	w.t.Helper()
	status, _, page := b.do(http.MethodGet, "/"+lang+"/account", nil)
	w.pages = append(w.pages, page)
	if status != http.StatusOK {
		w.t.Fatalf("dashboard in %s: %d\n%s", lang, status, page)
	}
	return page
}

// post posts a form of the Storage panel of lang with the anti-forgery
// field of the dashboard and the box "this account is mine" (story 8.6), and
// returns the answer as it is.
func (w *webStorage) post(b *browser, lang, path string, form url.Values) (int, string, string) {
	w.t.Helper()
	form.Set("csrf", b.csrf(w.board(b, lang)))
	form.Set("own_account", "yes")
	status, h, page := b.do(http.MethodPost, "/"+lang+"/account/storage"+path, form)
	w.pages = append(w.pages, page)
	return status, h.Get("Location"), page
}

// connected posts a form that must connect the storage.
func (w *webStorage) connected(b *browser, lang, path string, form url.Values) {
	w.t.Helper()
	status, loc, page := w.post(b, lang, path, form)
	if status != http.StatusSeeOther || loc != "/"+lang+"/account?done=storage_connected" {
		w.t.Fatalf("POST storage%s in %s: %d %q, want 303 done=storage_connected\n%s", path, lang, status, loc, page)
	}
}

// text is the message key of lang as html/template writes it in a text
// node of a page.
func (w *webStorage) text(lang, key string, args ...string) string {
	return templateText.Replace(w.cat.T(lang, key, args...))
}

// templateText escapes as html/template does in a text node.
var templateText = strings.NewReplacer(`&`, "&amp;", `'`, "&#39;", `"`, "&#34;", `+`, "&#43;", `<`, "&lt;", `>`, "&gt;")

var (
	storagePanelRe  = regexp.MustCompile(`(?s)<section class="info-section" data-account="storage" data-storage-state="([a-z]+)">(.*?)</section>`)
	passwordInputRe = regexp.MustCompile(`<input type="password" name="password"[^>]*>`)
	loginLinkRe     = regexp.MustCompile(`(?s)<div data-storage="login">.*?<a href="([^"]+)"`)
)

// panelOf returns the state and the content of the Storage panel of page.
func panelOf(t *testing.T, page string) (string, string) {
	t.Helper()
	m := storagePanelRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no Storage panel in:\n%s", page)
	}
	return m[1], m[2]
}

// checkPasswordInput checks that the password input of the panel is empty.
func checkPasswordInput(t *testing.T, panel string) {
	t.Helper()
	in := passwordInputRe.FindString(panel)
	if in == "" {
		t.Errorf("no password input in the Storage panel:\n%s", panel)
	} else if strings.Contains(in, "value=") {
		t.Errorf("the password input has a value: %s", in)
	}
}

// storageRow is the storage the Service keeps for the Player of e.
type storageRow struct {
	url, username, errorCode string
	sealed                   []byte
}

// rowOf reads the storage the Service keeps; ok is false without one.
func rowOf(t *testing.T, e *storageEnv) (storageRow, bool) {
	t.Helper()
	var r storageRow
	err := e.svc.pool.QueryRow(context.Background(),
		`SELECT url, username, COALESCE(error_code, ''), password_sealed FROM storage_connections WHERE player_id::text = $1`, e.player).
		Scan(&r.url, &r.username, &r.errorCode, &r.sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return storageRow{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return r, true
}

// checkSecrets (E08-REQ-10, INV-20): no password appears in a page the
// Service answered, in the logs of the Service and of the Daemons, nor in a
// path or a query the Service received.
func (w *webStorage) checkSecrets(secrets ...string) {
	t := w.t
	t.Helper()
	logs := w.e.log.String()
	if logs == "" {
		t.Error("the Service and the Daemons logged nothing")
	}
	w.e.svc.requests.mu.Lock()
	defer w.e.svc.requests.mu.Unlock()
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if strings.Contains(logs, s) {
			t.Error("a log holds an app password")
		}
		for i, p := range w.pages {
			if strings.Contains(p, s) {
				t.Errorf("page %d holds an app password", i)
			}
		}
		for _, r := range w.e.svc.requests.list {
			if strings.Contains(r.path, s) || strings.Contains(r.query, s) {
				t.Errorf("%s %s holds an app password", r.method, r.path)
			}
		}
	}
}

// TestE2EWebStorageConnectWebDAV (E08-REQ-35 to E08-REQ-37, E08-REQ-39,
// E08-REQ-41, INV-9, INV-20): the Storage panel shows no storage; a wrong
// app password is refused with the translated cause in English, French and
// Spanish, keeps nothing and is not given back; the right one connects the
// storage, sealed. A then sends its next Version to the storage without any
// input on it, and B receives it.
func TestE2EWebStorageConnectWebDAV(t *testing.T) {
	ctx := context.Background()
	wd := webdavtest.New(t)
	e := newWebStorageEnv(t, wd)
	w := newWebStorage(t, e)
	wrong := "wrong-" + wd.Password

	var en *browser
	for _, lang := range []string{"en", "fr", "es"} {
		b := w.open(lang)
		if lang == "en" {
			en = b
		}
		ps, panel := panelOf(t, w.board(b, lang))
		if ps != "disconnected" || !strings.Contains(panel, w.text(lang, "account.storage_state_disconnected")) {
			t.Errorf("Storage panel in %s before any connection: %s\n%s", lang, ps, panel)
		}
		status, _, page := w.post(b, lang, "/webdav", url.Values{"url": {wd.URL}, "username": {wd.User}, "password": {wrong}})
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("wrong password in %s: %d, want 422\n%s", lang, status, page)
		}
		ps, panel = panelOf(t, page)
		if ps != "disconnected" || !strings.Contains(panel, `data-storage="error"`) || !strings.Contains(panel, w.text(lang, "failure.storage")) {
			t.Errorf("refused connection in %s: state %s, the cause %q is not shown\n%s", lang, ps, w.cat.T(lang, "failure.storage"), panel)
		}
		// What was typed comes back, except the password.
		if !strings.Contains(panel, `name="url" value="`+wd.URL+`"`) || !strings.Contains(panel, `name="username" value="`+wd.User+`"`) {
			t.Errorf("the address and the username typed in %s are not given back:\n%s", lang, panel)
		}
		checkPasswordInput(t, panel)
		if strings.Contains(page, wrong) {
			t.Errorf("the refused page in %s holds the password typed", lang)
		}
		if _, ok := rowOf(t, e); ok {
			t.Fatalf("a refused connection in %s kept a storage", lang)
		}
	}
	if !strings.Contains(e.log.String(), "storage test failed") {
		t.Error("the refused connection test is not in the log of the Service")
	}

	w.connected(en, "en", "/webdav", url.Values{"url": {wd.URL}, "username": {wd.User}, "password": {wd.Password}})
	row, ok := rowOf(t, e)
	if !ok || row.url != wd.URL || row.username != wd.User || row.errorCode != "" || len(row.sealed) == 0 || bytes.Contains(row.sealed, []byte(wd.Password)) {
		t.Fatalf("storage kept: %v %s %s %q, %d sealed bytes, holding the password: %v",
			ok, row.url, row.username, row.errorCode, len(row.sealed), bytes.Contains(row.sealed, []byte(wd.Password)))
	}
	if files := wd.Files(); len(files) != 0 {
		t.Errorf("the connection test left files in the storage: %v", keysOf(files))
	}
	_, _, notice := en.do(http.MethodGet, "/en/account?done=storage_connected", nil)
	w.pages = append(w.pages, notice)
	if !strings.Contains(notice, w.text("en", "account.done_storage_connected")) {
		t.Error("no notice of the connection on the dashboard")
	}
	board := w.board(en, "en")
	ps, panel := panelOf(t, board)
	if ps != "connected" || !strings.Contains(panel, w.text("en", "account.storage_state_connected")) ||
		!strings.Contains(panel, w.text("en", "account.storage_url_line", "url", wd.URL)) ||
		!strings.Contains(panel, w.text("en", "account.storage_username_line", "username", wd.User)) {
		t.Errorf("Storage panel once connected: %s\n%s", ps, panel)
	}
	checkPasswordInput(t, panel)

	// A did not know the storage: refused an upload (409
	// player_storage_connected), it takes the credential the web kept.
	if s := storageOf(t, e.a); s != nil {
		t.Fatal("A knows the storage before it needs it")
	}
	it, versionA := e.changeA(t, "progress of game A, in the storage connected on the web")
	if it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A: %+v, want Head %s", it, versionA)
	}
	if _, ok := wd.Files()[e.key(t, versionA)]; !ok {
		t.Errorf("no archive under %s in the storage: %v", e.key(t, versionA), keysOf(wd.Files()))
	}
	if loc := e.location(t, versionA); loc != protocol.BlobLocationPlayer {
		t.Errorf("location of %s: %s", versionA, loc)
	}
	if e.svc.blobExists(t, e.player, versionA) {
		t.Error("the archive of the new Version is under the root of fsblob")
	}
	if s := storageOf(t, e.a); s == nil || s.URL != wd.URL || s.Username != wd.User || s.Password != wd.Password {
		t.Error("A did not keep the credential the web connected")
	}
	if n := len(e.svc.requests.of(e.a.token, http.MethodGet, "/v1/storage")); n == 0 {
		t.Error("A did not ask the Service for the credential")
	}

	// B receives the Version from the storage.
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
	w.checkSecrets(wd.Password, wrong)
}

// TestE2EWebStorageReconnectAfterRefusal (E08-REQ-36, E08-REQ-40,
// E08-REQ-23, INV-3): the storage takes a new app password; A is refused
// during a sync and reports it, so the web shows the storage in error; the
// player gives the new app password on the web; A then sends its queue at
// the next sync, without any input on it.
func TestE2EWebStorageReconnectAfterRefusal(t *testing.T) {
	ctx := context.Background()
	wd := webdavtest.New(t)
	e := newWebStorageEnv(t, wd)
	w := newWebStorage(t, e)
	b := w.open("fr")
	old := wd.Password
	w.connected(b, "fr", "/webdav", url.Values{"url": {wd.URL}, "username": {wd.User}, "password": {old}})
	if it, first := e.changeA(t, "first progress of game A, in the storage"); it.State != daemon.StateUpToDate || e.location(t, first) != protocol.BlobLocationPlayer {
		t.Fatalf("first sync of A to the storage: %+v", it)
	}

	fresh := "renewed-" + old
	wd.SetPassword(fresh)
	it, versionA := e.changeA(t, "progress of game A after the password changed")
	if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageAuthFailed {
		t.Fatalf("sync with a refused password: %+v, want failed (storage_auth_failed)", it)
	}
	if q := queue(t, e.a); len(q) != 1 || q[0].VersionID != versionA {
		t.Fatalf("queue of A: %+v, want %s", q, versionA)
	}
	if n := len(e.svc.requests.of(e.a.token, http.MethodPost, "/v1/storage/refusal")); n == 0 {
		t.Error("A did not report the refusal to the Service")
	}
	if row, ok := rowOf(t, e); !ok || row.errorCode != store.StorageErrorAuthFailed {
		t.Fatalf("storage at the Service after the refusal: %v %q, want %s", ok, row.errorCode, store.StorageErrorAuthFailed)
	}
	for _, lang := range []string{"fr", "en"} {
		viewer := b
		if lang != "fr" {
			viewer = w.open(lang)
		}
		ps, panel := panelOf(t, w.board(viewer, lang))
		if ps != "error" || !strings.Contains(panel, `data-storage="failure"`) || !strings.Contains(panel, w.text(lang, "failure.storage")) ||
			!strings.Contains(panel, w.text(lang, "account.storage_state_error")) {
			t.Errorf("Storage panel in %s after the refusal: %s\n%s", lang, ps, panel)
		}
	}

	// The same address and username with the new app password: no
	// confirmation needed, the error is cleared.
	w.connected(b, "fr", "/webdav", url.Values{"url": {wd.URL}, "username": {wd.User}, "password": {fresh}})
	row, ok := rowOf(t, e)
	if !ok || row.errorCode != "" || row.url != wd.URL || row.username != wd.User || bytes.Contains(row.sealed, []byte(fresh)) {
		t.Errorf("storage after the reconnection on the web: %v %s %s %q", ok, row.url, row.username, row.errorCode)
	}
	if ps, panel := panelOf(t, w.board(b, "fr")); ps != "connected" || strings.Contains(panel, `data-storage="failure"`) {
		t.Errorf("Storage panel after the reconnection: %s\n%s", ps, panel)
	}

	// A takes the new credential from the Service at its next sync.
	if _, err := e.a.ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A after the reconnection on the web: %+v", q)
	}
	if head := e.serviceHead(t); head != versionA {
		t.Errorf("Head at the Service: %s, want %s", head, versionA)
	}
	if _, ok := wd.Files()[e.key(t, versionA)]; !ok || e.location(t, versionA) != protocol.BlobLocationPlayer {
		t.Errorf("the Version is not kept in the storage: %v", keysOf(wd.Files()))
	}
	if s := storageOf(t, e.a); s == nil || s.Password != fresh || s.Error != "" {
		t.Error("ps.json of A does not keep the new app password without error")
	}
	if st, err := e.a.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected {
		t.Errorf("storage of A: %+v, %v", st, err)
	}
	w.checkSecrets(old, fresh)
}

// TestE2EWebStorageChangeOfAddress (E08-REQ-39, E08-REQ-40): with no
// archive kept yet, another storage needs the confirmation box, then
// replaces the first one; A, which still keeps the first credential, is
// refused its commit (storage_changed), reads the credential again and
// sends the Version to the new storage. Once an archive is kept there,
// another address is refused before any request to it.
func TestE2EWebStorageChangeOfAddress(t *testing.T) {
	ctx := context.Background()
	wd1, wd2 := webdavtest.New(t), webdavtest.New(t)
	e := newWebStorageEnv(t, wd1, wd2)
	w := newWebStorage(t, e)
	b := w.open("en")
	w.connected(b, "en", "/webdav", url.Values{"url": {wd1.URL}, "username": {wd1.User}, "password": {wd1.Password}})
	// A and B take the first storage, without any archive in it yet.
	for name, d := range map[string]*device{"A": e.a, "B": e.b} {
		if st, err := d.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected || st.URL != wd1.URL {
			t.Fatalf("storage of %s: %+v, %v", name, st, err)
		}
	}

	// Another storage without the confirmation: refused before any test.
	calls := wd2.Requests("")
	for _, lang := range []string{"en", "fr", "es"} {
		viewer := b
		if lang != "en" {
			viewer = w.open(lang)
		}
		status, _, page := w.post(viewer, lang, "/webdav", url.Values{"url": {wd2.URL}, "username": {wd2.User}, "password": {wd2.Password}})
		if status != http.StatusConflict {
			t.Fatalf("another storage without the confirmation in %s: %d, want 409\n%s", lang, status, page)
		}
		ps, panel := panelOf(t, page)
		if ps != "connected" || !strings.Contains(panel, w.text(lang, "account.storage_confirm_required")) ||
			!strings.Contains(panel, `name="url" value="`+wd2.URL+`"`) {
			t.Errorf("refusal without the confirmation in %s: %s\n%s", lang, ps, panel)
		}
		checkPasswordInput(t, panel)
	}
	if n := wd2.Requests(""); n != calls {
		t.Errorf("%d requests to the second storage before the confirmation, want none", n-calls)
	}
	if row, _ := rowOf(t, e); row.url != wd1.URL || row.username != wd1.User {
		t.Errorf("storage after the refusal: %s %s, want the first one", row.url, row.username)
	}

	w.connected(b, "en", "/webdav", url.Values{"url": {wd2.URL}, "username": {wd2.User}, "password": {wd2.Password}, "confirm_other": {"yes"}})
	if row, _ := rowOf(t, e); row.url != wd2.URL || row.username != wd2.User {
		t.Fatalf("storage after the confirmation: %s %s, want the second one", row.url, row.username)
	}
	if s := storageOf(t, e.a); s == nil || s.URL != wd1.URL {
		t.Fatal("A no longer keeps the first storage: the test does not try storage_changed")
	}

	// A writes to the first storage, is refused the commit, reads the
	// credential again and writes to the second one.
	commits := len(e.svc.requests.of(e.a.token, http.MethodPost, "/v1/commits"))
	it, versionA := e.changeA(t, "progress of game A after the change of storage")
	if it.State != daemon.StateUpToDate || it.Head != versionA {
		t.Fatalf("sync of A: %+v, want Head %s", it, versionA)
	}
	if _, ok := wd2.Files()[e.key(t, versionA)]; !ok {
		t.Errorf("no archive in the second storage: %v", keysOf(wd2.Files()))
	}
	if loc := e.location(t, versionA); loc != protocol.BlobLocationPlayer {
		t.Errorf("location of %s: %s", versionA, loc)
	}
	if e.serviceHead(t) != versionA {
		t.Errorf("Head at the Service: %s, want %s", e.serviceHead(t), versionA)
	}
	if s := storageOf(t, e.a); s == nil || s.URL != wd2.URL || s.Username != wd2.User || s.Password != wd2.Password {
		t.Error("A did not keep the credential of the second storage")
	}
	if q := queue(t, e.a); len(q) != 0 {
		t.Errorf("queue of A: %+v", q)
	}
	if n := len(e.svc.requests.of(e.a.token, http.MethodPost, "/v1/commits")) - commits; n != 2 {
		t.Errorf("A sent %d commits, want 2 (storage_changed, then to the second storage)", n)
	}

	// B, still with the first credential, receives the Version. A wrote
	// the archive to the first storage before its commit was refused: that
	// copy is removed, so that B must find the Version in the second
	// storage, with the credential it reads again from the Service.
	if _, ok := wd1.Files()[e.key(t, versionA)]; ok {
		wd1.Remove(e.key(t, versionA))
	}
	if s := storageOf(t, e.b); s == nil || s.URL != wd1.URL {
		t.Fatal("B no longer keeps the first storage: the test does not try the new credential")
	}
	res, err := e.b.ops.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateUpToDate || !it.Written || it.VersionID != versionA {
		t.Errorf("prepare of B: %+v, want %s written", it, versionA)
	}
	if s := storageOf(t, e.b); s == nil || s.URL != wd2.URL || s.Username != wd2.User {
		t.Error("B did not take the credential of the second storage from the Service")
	}

	// An archive is kept in the second storage: the first one is refused
	// before any request leaves the Service.
	calls = wd1.Requests("")
	status, _, page := w.post(b, "en", "/webdav", url.Values{"url": {wd1.URL}, "username": {wd1.User}, "password": {wd1.Password}, "confirm_other": {"yes"}})
	if status != http.StatusConflict {
		t.Fatalf("the first storage again with an archive kept: %d, want 409\n%s", status, page)
	}
	if _, panel := panelOf(t, page); !strings.Contains(panel, w.text("en", "account.storage_change_unsupported")) {
		t.Errorf("refusal of a change with an archive kept:\n%s", panel)
	}
	if n := wd1.Requests(""); n != calls {
		t.Errorf("%d requests to the first storage for a refused change, want none", n-calls)
	}
	if row, _ := rowOf(t, e); row.url != wd2.URL {
		t.Errorf("storage after the refused change: %s, want the second one", row.url)
	}
	w.checkSecrets(wd1.Password, wd2.Password)
}

// TestE2EWebStorageNextcloud (E08-REQ-38): the Service leads the Nextcloud
// Login Flow: the dashboard shows the link of the login; Continue before
// the approval waits; a cancelled login is forgotten; once approved, the
// credential Nextcloud gives is tested, sealed and kept.
func TestE2EWebStorageNextcloud(t *testing.T) {
	ctx := context.Background()
	wd := webdavtest.New(t)
	e := newWebStorageEnv(t, wd)
	w := newWebStorage(t, e)
	wd.LoginFlow(wd.User, wd.Password)
	b := w.open("es")

	// A login cancelled is forgotten.
	if status, loc, page := w.post(b, "es", "/nextcloud", url.Values{"server_url": {wd.Origin}}); status != http.StatusSeeOther || loc != "/es/account" {
		t.Fatalf("start of the login: %d %q\n%s", status, loc, page)
	}
	if status, loc, _ := w.post(b, "es", "/nextcloud/cancel", url.Values{}); status != http.StatusSeeOther || loc != "/es/account" {
		t.Fatalf("cancel of the login: %d %q", status, loc)
	}
	if _, panel := panelOf(t, w.board(b, "es")); strings.Contains(panel, `data-storage="login"`) {
		t.Errorf("the cancelled login is still shown:\n%s", panel)
	}
	if status, _, page := w.post(b, "es", "/nextcloud/continue", url.Values{}); status != http.StatusConflict ||
		!strings.Contains(page, w.text("es", "account.storage_login_none")) {
		t.Errorf("continue after the cancel: %d\n%s", status, page)
	}

	if status, loc, page := w.post(b, "es", "/nextcloud", url.Values{"server_url": {wd.Origin}}); status != http.StatusSeeOther || loc != "/es/account" {
		t.Fatalf("start of the login: %d %q\n%s", status, loc, page)
	}
	ps, panel := panelOf(t, w.board(b, "es"))
	m := loginLinkRe.FindStringSubmatch(panel)
	if ps != "disconnected" || m == nil || !strings.HasPrefix(m[1], wd.Origin+"/login/v2/flow/") {
		t.Fatalf("Storage panel while the login waits: %s\n%s", ps, panel)
	}
	if !strings.Contains(panel, w.text("es", "account.storage_login_body")) {
		t.Errorf("the login is not explained:\n%s", panel)
	}

	status, _, page := w.post(b, "es", "/nextcloud/continue", url.Values{})
	if status != http.StatusOK {
		t.Fatalf("continue before the approval: %d, want 200\n%s", status, page)
	}
	if _, panel := panelOf(t, page); !strings.Contains(panel, `data-storage="notice"`) || !strings.Contains(panel, w.text("es", "account.storage_login_pending")) ||
		!strings.Contains(panel, `data-storage="login"`) {
		t.Errorf("continue before the approval:\n%s", panel)
	}
	if _, ok := rowOf(t, e); ok {
		t.Fatal("a storage is kept before the approval")
	}

	wd.ApproveLogin()
	w.connected(b, "es", "/nextcloud/continue", url.Values{})
	row, ok := rowOf(t, e)
	if !ok || row.url != wd.URL || row.username != wd.User || len(row.sealed) == 0 || bytes.Contains(row.sealed, []byte(wd.Password)) {
		t.Fatalf("storage kept after the login: %v %s %s", ok, row.url, row.username)
	}
	ps, panel = panelOf(t, w.board(b, "es"))
	if ps != "connected" || strings.Contains(panel, `data-storage="login"`) || !strings.Contains(panel, wd.URL) {
		t.Errorf("Storage panel after the login: %s\n%s", ps, panel)
	}
	checkPasswordInput(t, panel)

	// The Daemons take the credential the login gave.
	if st, err := e.b.ops.StorageStatus(ctx); err != nil || st.State != daemon.StorageConnected || st.URL != wd.URL || st.Username != wd.User {
		t.Errorf("storage of B after the login on the web: %+v, %v", st, err)
	}
	w.checkSecrets(wd.Password)
}
