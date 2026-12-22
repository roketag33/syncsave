package web

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Story 8.4: the Storage panel of the web account space, against the real
// store, the WebDAV test server and a fake Login Flow. Synthetic data only;
// the clock of the limiter and of the Login Flow is moved by hand.

// fakeResolver resolves every host to fixed addresses, and counts the
// lookups.
type fakeResolver struct {
	ips     map[string][]string
	lookups int
}

func (f *fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	f.lookups++
	list, ok := f.ips[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	var out []net.IPAddr
	for _, s := range list {
		out = append(out, net.IPAddr{IP: net.ParseIP(s)})
	}
	return out, nil
}

type storageEnv struct {
	*accountEnv
	wd       *webdavtest.Server
	clock    *moveClock
	resolver *fakeResolver
	sess     *http.Cookie
	// panel is the Storage panel the account space built.
	panel *accountStorage
}

// waitingLogins is the number of Login Flows the panel keeps in memory.
func (e *storageEnv) waitingLogins() int {
	e.panel.mu.Lock()
	defer e.panel.mu.Unlock()
	return len(e.panel.logins)
}

// newStorageEnv is the account space with the Storage panel, reaching the
// WebDAV test server by the guarded client (loopback allowed for the test
// server only), and a session open in English.
func newStorageEnv(t *testing.T, sealed bool, mods ...func(*AccountStorage)) *storageEnv {
	t.Helper()
	wd := webdavtest.New(t)
	clock := &moveClock{now: accountStart}
	resolver := &fakeResolver{ips: map[string][]string{
		"internal.example": {"10.0.0.5"},
		"cgnat.example":    {"100.64.0.1"},
	}}
	tlsConfig := wd.Client().Transport.(*http.Transport).TLSClientConfig
	var sealer *credentials.Sealer
	if sealed {
		s, err := credentials.NewSealer(bytes.Repeat([]byte{0x5a}, credentials.KeySize))
		if err != nil {
			t.Fatal(err)
		}
		sealer = s
	}
	var panel *accountStorage
	e := newAccountEnv(t, func(a *Account) {
		a.Storage = &AccountStorage{
			built:      func(as *accountStorage) { panel = as },
			Store:      a.Store.(AccountStorageStore),
			Sealer:     sealer,
			HTTPClient: webdav.NewGuardedHTTPClient(webdav.GuardOptions{Resolver: resolver, AllowLoopback: true, TLSConfig: tlsConfig}),
			Attempts:   NewAttemptLimiter(0, clock.Now),
			Now:        clock.Now,
		}
		for _, mod := range mods {
			mod(a.Storage)
		}
	})
	se := &storageEnv{accountEnv: e, wd: wd, clock: clock, resolver: resolver, panel: panel}
	se.sess = e.open("en")
	return se
}

func (e *storageEnv) webdavForm(lang, rawURL, username, password string, confirm bool) *httptest.ResponseRecorder {
	f := url.Values{"url": {rawURL}, "username": {username}, "password": {password}}
	if confirm {
		f.Set("confirm_other", "yes")
	}
	return e.form("/"+lang+"/account/storage/webdav", e.sess, f)
}

func (e *storageEnv) rows() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM storage_connections`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *storageEnv) kept() store.StorageConnection {
	e.t.Helper()
	c, err := e.st.StorageConnection(context.Background(), e.player)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

var (
	storageStatePattern = regexp.MustCompile(`data-storage-state="([a-z]+)"`)
	passwordFieldValue  = regexp.MustCompile(`<input type="password"[^>]*value=`)
)

func storageState(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	m := storageStatePattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no Storage panel in the page (%d)", rec.Code)
	}
	return m[1]
}

// noSecret checks that none of the secrets is in a page or in the logs.
func (e *storageEnv) noSecret(pages []*httptest.ResponseRecorder, secrets ...string) {
	e.t.Helper()
	for _, s := range secrets {
		for _, p := range pages {
			if strings.Contains(p.Body.String(), s) || strings.Contains(p.Header().Get("Location"), s) {
				e.t.Errorf("a page holds a password (%d)", p.Code)
			}
		}
		if strings.Contains(e.logs.String(), s) {
			e.t.Error("the log holds a password")
		}
	}
	for _, p := range pages {
		if passwordFieldValue.MatchString(p.Body.String()) {
			e.t.Errorf("the password field of a page has a value (%d)", p.Code)
		}
	}
}

// E08-REQ-36, E08-REQ-37, E08-REQ-39, INV-9, INV-20: disconnected at first;
// a wrong password shows failure.storage, keeps nothing and never comes
// back in the page; the right one connects, sealed, and the panel shows the
// address and the user name; a refusal marked by a Device shows the error.
func TestStorageConnectWebDAV(t *testing.T) {
	e := newStorageEnv(t, true)
	board := e.get("/en/account", e.sess)
	if got := storageState(t, board); got != storageDisconnected {
		t.Fatalf("state = %q, want disconnected", got)
	}
	if !strings.Contains(text(board), e.cat.T("en", "storage.later")) {
		t.Error("Google Drive and Dropbox are not shown as coming later")
	}

	wrong := "wrong-" + e.wd.Password
	pages := []*httptest.ResponseRecorder{board}
	for _, lang := range []string{"en", "fr", "es"} {
		rec := e.webdavForm(lang, e.wd.URL, e.wd.User, wrong, false)
		pages = append(pages, rec)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(text(rec), e.cat.T(lang, "failure.storage")) {
			t.Fatalf("%s: wrong password: %d\n%s", lang, rec.Code, rec.Body.String())
		}
		if !strings.Contains(text(rec), e.wd.User) {
			t.Errorf("%s: the user name typed is not given back", lang)
		}
	}
	if n := e.rows(); n != 0 {
		t.Fatalf("%d storage rows after refused tests, want 0", n)
	}

	rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false)
	pages = append(pages, rec)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account?done=storage_connected" {
		t.Fatalf("right password: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	c := e.kept()
	if c.URL != e.wd.URL || c.Username != e.wd.User || c.ErrorCode != "" || bytes.Contains(c.PasswordSealed, []byte(e.wd.Password)) {
		t.Errorf("kept = %+v", c)
	}
	board = e.get("/en/account?done=storage_connected", e.sess)
	pages = append(pages, board)
	if got := storageState(t, board); got != storageConnected {
		t.Errorf("state = %q, want connected", got)
	}
	for _, want := range []string{e.cat.T("en", "account.done_storage_connected"), e.wd.URL, e.wd.User} {
		if !strings.Contains(text(board), want) {
			t.Errorf("dashboard lacks %q", want)
		}
	}

	// A Device reported that the storage refuses this credential.
	if ok, err := e.st.MarkStorageError(context.Background(), e.player, store.StorageErrorAuthFailed, c.PasswordSealed); err != nil || !ok {
		t.Fatalf("MarkStorageError = %v, %v", ok, err)
	}
	for _, lang := range []string{"en", "fr", "es"} {
		board = e.get("/"+lang+"/account", e.sess)
		pages = append(pages, board)
		if got := storageState(t, board); got != storageInError || !strings.Contains(text(board), e.cat.T(lang, "failure.storage")) {
			t.Errorf("%s: state = %q, want error with failure.storage", lang, got)
		}
	}
	// The reconnection clears the error.
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("reconnection: %d", rec.Code)
	}
	if c := e.kept(); c.ErrorCode != "" || c.ErrorAt != nil {
		t.Errorf("error kept after the reconnection: %+v", c)
	}
	e.noSecret(pages, wrong, e.wd.Password)
}

// E08-REQ-39: every cause is translated and records nothing; an internal
// address is never connected to; ten failed tests block the address.
func TestStorageCauses(t *testing.T) {
	e := newStorageEnv(t, true)
	var redirected atomic.Int64
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Add(1)
		http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
	}))
	t.Cleanup(redirect.Close)
	pw := e.wd.Password
	cases := []struct {
		name, url string
		prepare   func()
		status    int
		key       string
		// guarded: refused by the guard of addresses, after a lookup and
		// before any request.
		guarded bool
	}{
		{"http", "http://cloud.example/dav/", nil, http.StatusUnprocessableEntity, "account.storage_not_https", false},
		{"loopback http", "http://127.0.0.1/dav/", nil, http.StatusUnprocessableEntity, "account.storage_not_https", false},
		{"invalid", "not an address", nil, http.StatusUnprocessableEntity, "account.storage_url_invalid", false},
		{"private", "https://internal.example/dav/", nil, http.StatusUnprocessableEntity, "account.storage_address_forbidden", true},
		{"cgnat", "https://cgnat.example/dav/", nil, http.StatusUnprocessableEntity, "account.storage_address_forbidden", true},
		{"down", e.wd.URL, e.wd.Down, http.StatusUnprocessableEntity, "account.storage_unreachable", false},
		{"write refused", e.wd.URL, func() { e.wd.Up(); e.wd.RefuseWrites(http.StatusInsufficientStorage) }, http.StatusUnprocessableEntity, "account.storage_write_refused", false},
		{"redirect", redirect.URL + "/dav/", func() { e.wd.RefuseWrites(0) }, http.StatusUnprocessableEntity, "account.storage_test_failed", false},
	}
	var pages []*httptest.ResponseRecorder
	for _, c := range cases {
		// Three failed tests per case: an hour between cases keeps the
		// limiter of failed tests (10 an hour) out of the way.
		e.clock.Add(time.Hour + time.Second)
		lookups, sent, redirects := e.resolver.lookups, e.wd.Requests(""), redirected.Load()
		if c.prepare != nil {
			c.prepare()
		}
		for _, lang := range []string{"en", "fr", "es"} {
			rec := e.webdavForm(lang, c.url, e.wd.User, pw, false)
			pages = append(pages, rec)
			if rec.Code != c.status || !strings.Contains(text(rec), e.cat.T(lang, c.key)) {
				t.Errorf("%s in %s: %d, want %d with %s", c.name, lang, rec.Code, c.status, c.key)
			}
		}
		if c.guarded {
			if e.resolver.lookups == lookups {
				t.Errorf("%s: the guard of addresses was not consulted", c.name)
			}
			if e.wd.Requests("") != sent || redirected.Load() != redirects {
				t.Errorf("%s: a request reached a test server", c.name)
			}
		}
	}
	if n := e.rows(); n != 0 {
		t.Errorf("%d storage rows after refused tests, want 0", n)
	}
	rec := e.form("/en/account/storage/webdav", e.sess, url.Values{"url": {e.wd.URL}, "username": {""}, "password": {pw}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(text(rec), e.cat.T("en", "account.storage_fields_invalid")) {
		t.Errorf("empty user name: %d", rec.Code)
	}
	e.noSecret(pages, pw)
}

// 10 failed tests an hour per address, then 429 before any request leaves
// the Service; an hour later the address may try again.
func TestStorageTestsAreLimited(t *testing.T) {
	e := newStorageEnv(t, true)
	wrong := "wrong-" + e.wd.Password
	for i := 0; i < MaxWrongAttemptsPerHour; i++ {
		if rec := e.webdavForm("en", e.wd.URL, e.wd.User, wrong, false); rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("attempt %d: %d", i+1, rec.Code)
		}
	}
	before := e.wd.Requests("")
	rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" ||
		!strings.Contains(text(rec), e.cat.T("en", "account.storage_limit")) {
		t.Fatalf("11th attempt: %d", rec.Code)
	}
	if n := e.wd.Requests(""); n != before {
		t.Errorf("%d requests reached the storage while the address is blocked", n-before)
	}
	e.clock.Add(time.Hour + time.Second)
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false); rec.Code != http.StatusSeeOther {
		t.Errorf("an hour later: %d", rec.Code)
	}
}

// E08-REQ-41: another address needs the confirmation box, which says the
// Versions already sent stay in the former storage; with archives kept in
// the storage connected, it is refused before any test.
func TestStorageOtherAddress(t *testing.T) {
	e := newStorageEnv(t, true)
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("connection: %d", rec.Code)
	}
	board := e.get("/en/account", e.sess)
	if !strings.Contains(board.Body.String(), `name="confirm_other"`) {
		t.Error("no confirmation box while a storage is connected")
	}
	other := strings.TrimSuffix(e.wd.URL, "/") + "-other/"
	for _, lang := range []string{"en", "fr", "es"} {
		rec := e.webdavForm(lang, other, e.wd.User, e.wd.Password, false)
		if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T(lang, "account.storage_confirm_required")) {
			t.Errorf("%s: without confirmation: %d", lang, rec.Code)
		}
	}
	if c := e.kept(); c.URL != e.wd.URL {
		t.Errorf("kept = %q after a refused change", c.URL)
	}
	// With the box the test runs: here the folder does not exist, so the
	// test fails and nothing changes.
	if rec := e.webdavForm("en", other, e.wd.User, e.wd.Password, true); rec.Code == http.StatusConflict {
		t.Errorf("with confirmation: %d, want the test to run", rec.Code)
	}
	// The same address with another password needs no confirmation.
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false); rec.Code != http.StatusSeeOther {
		t.Errorf("same address: %d", rec.Code)
	}

	// An archive is kept in the storage: another address is refused before
	// any request.
	e.exec(`INSERT INTO blobs (player_id, version_id, compressed_bytes, size_bytes, file_count, location, created_at)
		VALUES ($1, 'sha256:'||repeat('a', 64), 10, 10, 1, 'player', now())`, e.player)
	before := e.wd.Requests("")
	for _, lang := range []string{"en", "fr", "es"} {
		rec := e.webdavForm(lang, other, e.wd.User, e.wd.Password, true)
		if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T(lang, "account.storage_change_unsupported")) {
			t.Errorf("%s: with archives kept: %d", lang, rec.Code)
		}
	}
	if n := e.wd.Requests(""); n != before {
		t.Errorf("%d requests reached the storage for a refused change", n-before)
	}
}

// E08-REQ-38: the Nextcloud Login Flow led by the Service: the link is
// shown, "Continue" before the approval waits, after it the credential is
// tested and kept; a Login older than 20 minutes expires.
func TestStorageNextcloudLogin(t *testing.T) {
	e := newStorageEnv(t, true)
	e.wd.LoginFlow(e.wd.User, e.wd.Password)
	var pages []*httptest.ResponseRecorder

	if rec := e.form("/en/account/storage/nextcloud/continue", e.sess, nil); rec.Code != http.StatusConflict ||
		!strings.Contains(text(rec), e.cat.T("en", "account.storage_login_none")) {
		t.Errorf("continue without a login: %d", rec.Code)
	}
	rec := e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {"http://cloud.example/"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("http server: %d", rec.Code)
	}
	rec = e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {e.wd.Origin}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account" {
		t.Fatalf("start: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	board := e.get("/en/account", e.sess)
	pages = append(pages, board)
	if !strings.Contains(board.Body.String(), `href="`+e.wd.Origin+`/login/v2/flow/`) ||
		!strings.Contains(board.Body.String(), `rel="noopener noreferrer"`) {
		t.Fatalf("no login link:\n%s", board.Body.String())
	}

	rec = e.form("/en/account/storage/nextcloud/continue", e.sess, nil)
	pages = append(pages, rec)
	if rec.Code != http.StatusOK || !strings.Contains(text(rec), e.cat.T("en", "account.storage_login_pending")) {
		t.Fatalf("continue before the approval: %d", rec.Code)
	}
	if n := e.rows(); n != 0 {
		t.Fatalf("%d rows before the approval", n)
	}
	e.wd.ApproveLogin()
	rec = e.form("/en/account/storage/nextcloud/continue", e.sess, nil)
	pages = append(pages, rec)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account?done=storage_connected" {
		t.Fatalf("continue after the approval: %d\n%s", rec.Code, rec.Body.String())
	}
	if c := e.kept(); c.URL != e.wd.URL || c.Username != e.wd.User {
		t.Errorf("kept = %+v", c)
	}
	board = e.get("/en/account", e.sess)
	pages = append(pages, board)
	if strings.Contains(board.Body.String(), `data-storage="login"`) {
		t.Error("the login is still shown after the connection")
	}

	// A Login not approved within 20 minutes expires.
	if rec := e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {e.wd.Origin}, "confirm_other": {"yes"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("second start: %d", rec.Code)
	}
	e.clock.Add(21 * time.Minute)
	rec = e.form("/en/account/storage/nextcloud/continue", e.sess, nil)
	if rec.Code != http.StatusGone || !strings.Contains(text(rec), e.cat.T("en", "account.storage_login_expired")) {
		t.Errorf("expired login: %d", rec.Code)
	}
	// Cancel forgets a Login.
	if rec := e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {e.wd.Origin}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("third start: %d", rec.Code)
	}
	if rec := e.form("/en/account/storage/nextcloud/cancel", e.sess, nil); rec.Code != http.StatusSeeOther {
		t.Errorf("cancel: %d", rec.Code)
	}
	if strings.Contains(e.get("/en/account", e.sess).Body.String(), `data-storage="login"`) {
		t.Error("the login is still shown after cancel")
	}
	e.noSecret(pages, e.wd.Password)
}

// Nextcloud gives the app password once: an approved Login refused for a
// missing confirmation keeps it, and "Continue" with the box ticked then
// connects without a new approval.
func TestStorageNextcloudLoginKeepsCredential(t *testing.T) {
	e := newStorageEnv(t, true)
	other := strings.TrimSuffix(e.wd.URL, "/") + "-other/"
	if _, err := e.st.PutStorageConnection(context.Background(), store.StorageConnection{
		PlayerID: e.player, Kind: "webdav", URL: other, Username: e.wd.User, PasswordSealed: []byte("sealed"),
	}); err != nil {
		t.Fatal(err)
	}
	e.wd.LoginFlow(e.wd.User, e.wd.Password)
	if rec := e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {e.wd.Origin}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("start: %d\n%s", rec.Code, rec.Body.String())
	}
	e.wd.ApproveLogin()
	rec := e.form("/en/account/storage/nextcloud/continue", e.sess, nil)
	if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T("en", "account.storage_confirm_required")) {
		t.Fatalf("continue without confirmation: %d\n%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `data-storage="login"`) {
		t.Fatal("the login is no longer shown after a refusal worth retrying")
	}
	if c := e.kept(); c.URL != other {
		t.Fatalf("kept = %q after a refused change", c.URL)
	}
	pages := []*httptest.ResponseRecorder{rec}
	rec = e.form("/en/account/storage/nextcloud/continue", e.sess, url.Values{"confirm_other": {"yes"}})
	pages = append(pages, rec)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account?done=storage_connected" {
		t.Fatalf("continue with confirmation: %d\n%s", rec.Code, rec.Body.String())
	}
	if c := e.kept(); c.URL != e.wd.URL || c.Username != e.wd.User {
		t.Errorf("kept = %+v", c)
	}
	e.noSecret(pages, e.wd.Password)
}

// Without a sealing key the panel shows the state and its forms answer
// 503; the forms need the anti-forgery token of the session.
func TestStorageWithoutKeyAndForgery(t *testing.T) {
	e := newStorageEnv(t, false)
	rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(text(rec), e.cat.T("en", "account.storage_unavailable_here")) {
		t.Errorf("without key: %d", rec.Code)
	}
	if n := e.wd.Requests(""); n != 0 {
		t.Errorf("%d requests reached the storage without a key", n)
	}
	forged := e.post("/en/account/storage/webdav", url.Values{"url": {e.wd.URL}, "username": {e.wd.User}, "password": {e.wd.Password}, "csrf": {"x"}}, e.sess)
	if forged.Code != http.StatusForbidden {
		t.Errorf("forged form: %d, want 403", forged.Code)
	}
	if forged.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", forged.Header().Get("Cache-Control"))
	}
	if n := e.rows(); n != 0 {
		t.Errorf("%d rows", n)
	}
}

// Follow-up review of story 8.4, INV-20: nothing of a Login Flow, the app
// password an approved one keeps included, outlives storageLoginTTL: an
// expired Login is purged at the next use of the table, its link is no
// longer shown, and a timer forgets it even when nobody uses the table;
// the timer of a former Login leaves the next one of the session alone.
func TestStorageLoginsDoNotOutliveTheirTTL(t *testing.T) {
	clock := &moveClock{now: accountStart}
	var timers []func()
	as := newAccountStorage(&AccountStorage{Now: clock.Now})
	as.afterFunc = func(d time.Duration, f func()) {
		if d != storageLoginTTL {
			t.Errorf("timer of %v, want %v", d, storageLoginTTL)
		}
		timers = append(timers, f)
	}
	approved := &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/a"}, started: clock.Now(),
		cred: &webdav.Credentials{URL: "https://cloud.example/dav/", Username: "alice", Password: "app-password"}}
	if !as.startLogin("a", approved) {
		t.Fatal("startLogin a refused")
	}
	if as.loginURL("a") == "" {
		t.Fatal("no link for a waiting Login")
	}
	clock.Add(storageLoginTTL)
	if u := as.loginURL("a"); u != "" {
		t.Errorf("link of an expired Login = %q", u)
	}
	if !as.startLogin("b", &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/b"}, started: clock.Now()}) {
		t.Fatal("startLogin b refused")
	}
	if _, ok := as.logins["a"]; ok || approved.cred != nil {
		t.Errorf("expired Login still kept (%v) or its credential still held (%v)", ok, approved.cred != nil)
	}
	// An expired Login is not put back after a "Continue".
	stale := &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/s"}, started: clock.Now().Add(-storageLoginTTL),
		cred: &webdav.Credentials{Password: "app-password"}}
	if !as.putLogin("s", stale) || as.logins["s"] != nil || stale.cred != nil {
		t.Error("an expired Login was put back")
	}

	// The timer forgets a Login nobody asks for again; the timer of a
	// former Login of the session leaves the next one alone.
	first := &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/c1"}, started: clock.Now()}
	second := &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/c2"}, started: clock.Now(),
		cred: &webdav.Credentials{Password: "app-password"}}
	as.startLogin("c", first)
	as.startLogin("c", second)
	timers[len(timers)-2]()
	if as.logins["c"] != second {
		t.Fatal("the timer of a former Login dropped the next one")
	}
	timers[len(timers)-1]()
	if as.logins["c"] != nil || second.cred != nil {
		t.Error("the timer did not forget the Login and its credential")
	}

	// forgetLogin drops the credential too.
	kept := &storageLogin{login: &webdav.Login{URL: "https://cloud.example/login/v2/flow/d"}, started: clock.Now(),
		cred: &webdav.Credentials{Password: "app-password"}}
	as.startLogin("d", kept)
	as.forgetLogin("d")
	if as.logins["d"] != nil || kept.cred != nil {
		t.Error("forgetLogin kept the Login or its credential")
	}
}

// Follow-up review of story 8.4: closing the web session forgets its
// Nextcloud Login Flow at once.
func TestStorageLogoutForgetsLogin(t *testing.T) {
	e := newStorageEnv(t, true)
	e.wd.LoginFlow(e.wd.User, e.wd.Password)
	if rec := e.form("/en/account/storage/nextcloud", e.sess, url.Values{"server_url": {e.wd.Origin}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("start: %d\n%s", rec.Code, rec.Body.String())
	}
	if n := e.waitingLogins(); n != 1 {
		t.Fatalf("%d Logins waiting, want 1", n)
	}
	if rec := e.form("/en/account/logout", e.sess, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("logout: %d", rec.Code)
	}
	if n := e.waitingLogins(); n != 0 {
		t.Errorf("%d Logins waiting after the logout, want 0", n)
	}
}
