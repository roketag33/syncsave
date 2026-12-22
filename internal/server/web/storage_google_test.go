package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
)

// Story 8.2: Google Drive in the Storage panel, against the real store and
// a fake Google. Nothing reaches Google.

const googlePublicURL = "https://syncsave.example"

type googleEnv struct {
	*storageEnv
	g *gdrivetest.Server
	// pages are the pages answered since the start, where no token may be.
	pages []*httptest.ResponseRecorder
}

func newGoogleEnv(t *testing.T) *googleEnv {
	t.Helper()
	g := gdrivetest.New(t)
	client, err := storageoauth.NewGoogle(storageoauth.GoogleConfig{
		ClientID: gdrivetest.ClientID, ClientSecret: gdrivetest.ClientSecret, PublicURL: googlePublicURL,
		HTTPClient: g.Client(), Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
		Endpoints: storageoauth.Endpoints{AuthURL: g.AuthURL(), TokenURL: g.TokenURL(),
			Drive: gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &googleEnv{storageEnv: newStorageEnv(t, true, func(a *AccountStorage) { a.Google = client }), g: g}
}

var (
	googleLinkPattern = regexp.MustCompile(`(?s)data-storage="google-login".*?<a href="([^"]+)"`)
	hiddenPattern     = regexp.MustCompile(`<input type="hidden" name="(state|code|error)" value="([^"]*)">`)
)

// start starts a connection and returns the consent page the panel links.
func (e *googleEnv) start(lang string, sess *http.Cookie, confirm bool) string {
	e.t.Helper()
	f := url.Values{}
	if confirm {
		f.Set("confirm_other", "yes")
	}
	rec := e.form("/"+lang+"/account/storage/google", sess, f)
	if rec.Code != http.StatusSeeOther {
		e.t.Fatalf("start: %d\n%s", rec.Code, rec.Body.String())
	}
	board := e.get("/"+lang+"/account", sess)
	e.pages = append(e.pages, board)
	m := googleLinkPattern.FindStringSubmatch(text(board))
	if m == nil {
		e.t.Fatalf("no link to Google on the dashboard:\n%s", board.Body.String())
	}
	return m[1]
}

// back opens the return address without any cookie, as the browser does
// when Google sends it back, and returns the values of the form of the page.
func (e *googleEnv) back(address string) (string, url.Values) {
	e.t.Helper()
	path, ok := strings.CutPrefix(address, googlePublicURL)
	if !ok || !strings.HasPrefix(path, "/oauth/google/callback?") {
		e.t.Fatalf("return address %q", address)
	}
	rec := e.get(path)
	if rec.Code != http.StatusOK || rec.Header().Get("Referrer-Policy") != "no-referrer" || rec.Header().Get("Cache-Control") != "no-store" {
		e.t.Fatalf("return page: %d %v\n%s", rec.Code, rec.Header(), rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		e.t.Error("the return page sets a cookie")
	}
	m := regexp.MustCompile(`action="(/[a-z]{2}/account/storage/google/finish)[^"]*"`).FindStringSubmatch(rec.Body.String())
	if m == nil {
		e.t.Fatalf("the return page leads nowhere:\n%s", rec.Body.String())
	}
	form := url.Values{}
	for _, h := range hiddenPattern.FindAllStringSubmatch(text(rec), -1) {
		form.Set(h[1], h[2])
	}
	return m[1], form
}

func (e *googleEnv) finish(target string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	rec := e.post(target, form, cookies...)
	e.pages = append(e.pages, rec)
	return rec
}

// connect goes through the whole path.
func (e *googleEnv) connect(lang string, sess *http.Cookie, confirm bool, c gdrivetest.Consent) *httptest.ResponseRecorder {
	e.t.Helper()
	target, form := e.back(e.g.Approve(e.t, e.start(lang, sess, confirm), c))
	return e.finish(target, form, sess)
}

func (e *googleEnv) mustConnect(confirm bool) {
	e.t.Helper()
	rec := e.connect("en", e.sess, confirm, gdrivetest.Consent{})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account?done=storage_connected" {
		e.t.Fatalf("connection: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
}

func (e *googleEnv) keepArchive() {
	e.t.Helper()
	if _, err := e.st.RecordBlob(context.Background(), e.player, store.BlobRecord{
		VersionID: "sha256:" + strings.Repeat("ab", 32), CompressedBytes: 1, SizeBytes: 1, FileCount: 1, Location: protocol.BlobLocationPlayer}); err != nil {
		e.t.Fatal(err)
	}
}

// noToken (E08-REQ-63): no code, token nor client secret in a page nor in
// the logs.
func (e *googleEnv) noToken() {
	e.t.Helper()
	e.noSecret(e.pages, e.g.Secrets()...)
}

// E08-REQ-43, E08-REQ-49, E08-REQ-51, INV-20: the consent page gets the only
// scope drive.file and an S256 challenge (checked by Approve), fresh at every
// start; the test file is written, read back and deleted; the database holds
// the account and the refresh token sealed, bound to the Player and not
// readable as a password.
func TestGoogleConnect(t *testing.T) {
	e := newGoogleEnv(t)
	first, second := e.start("en", e.sess, false), e.start("en", e.sess, false)
	for _, k := range []string{"state", "code_challenge"} {
		a, _ := url.Parse(first)
		b, _ := url.Parse(second)
		if a.Query().Get(k) == b.Query().Get(k) {
			t.Errorf("two starts share the same %s", k)
		}
	}
	e.mustConnect(false)
	if e.g.Requests("POST /upload/") != 1 || e.g.Requests("GET /drive/v3/files/") == 0 || e.g.Requests("DELETE /drive/v3/files/") != 1 {
		t.Error("the test file was not written, read back and deleted")
	}
	if n := len(e.g.Files()); n != 0 {
		t.Errorf("%d files left by the test, want 0", n)
	}
	acc := e.g.Account()
	c := e.kept()
	if c.Kind != protocol.StorageKindGoogleDrive || c.URL != protocol.GoogleDriveStorageURL || c.Username != acc.ID || c.AccountLabel != acc.Email || c.ErrorCode != "" {
		t.Errorf("kept = %s %s %s %s %s", c.Kind, c.URL, c.Username, c.AccountLabel, c.ErrorCode)
	}
	var row string
	if err := e.pool.QueryRow(context.Background(), `SELECT row_to_json(s)::text || encode(password_sealed, 'escape') FROM storage_connections s`).Scan(&row); err != nil {
		t.Fatal(err)
	}
	for _, s := range e.g.Secrets() {
		if strings.Contains(row, s) {
			t.Error("the database holds a token in clear")
		}
	}
	plain, err := e.panel.sealer.Open(c.PasswordSealed, credentials.OAuthStorageAAD(e.player, c.Kind, c.Username))
	if err != nil || !strings.HasPrefix(string(plain), "1//refresh-") {
		t.Errorf("the refresh token does not open: %v", err)
	}
	if _, err := e.panel.sealer.Open(c.PasswordSealed, credentials.StorageAAD(e.player, c.Kind, c.URL, c.Username)); err == nil {
		t.Error("the refresh token opens as a password: an older image would give it to a Device")
	}
	for _, lang := range i18n.Languages {
		board := e.get("/"+lang+"/account", e.sess)
		e.pages = append(e.pages, board)
		if storageState(t, board) != storageConnected || !strings.Contains(text(board), e.cat.T(lang, "account.storage_google_line")) ||
			!strings.Contains(text(board), acc.Email) || !strings.Contains(text(board), e.cat.T(lang, "account.storage_google_reconnect")) {
			t.Errorf("%s: the panel does not show Google Drive connected:\n%s", lang, board.Body.String())
		}
	}
	e.noToken()
}

// E08-REQ-48: a state that is false, replayed, of another session or 21
// minutes old is refused and nothing is kept; without a cookie, the page of
// the return leads to the step of the session, which asks for one.
func TestGoogleStateBoundToSession(t *testing.T) {
	e := newGoogleEnv(t)
	refused := func(what string, rec *httptest.ResponseRecorder, status int, key string) {
		t.Helper()
		if rec.Code != status || !strings.Contains(text(rec), e.cat.T("en", key)) {
			t.Errorf("%s: %d, want %d with %s\n%s", what, rec.Code, status, key, rec.Body.String())
		}
		if n := e.rows(); n != 0 {
			t.Fatalf("%s: %d storage rows, want 0", what, n)
		}
	}

	target, form := e.back(e.g.Approve(t, e.start("en", e.sess, false), gdrivetest.Consent{}))
	exchanges := e.g.Requests("POST /token")
	wrong := url.Values{"state": {storageoauth.RandomToken()}, "code": {form.Get("code")}}
	refused("false state", e.finish(target, wrong, e.sess), http.StatusConflict, googleInvalidKey)
	refused("no state", e.finish(target, url.Values{"code": {form.Get("code")}}, e.sess), http.StatusConflict, googleInvalidKey)

	other := e.open("en")
	refused("another session", e.finish(target, form, other), http.StatusConflict, googleInvalidKey)

	// Without a session cookie, the step sends to the entry.
	if rec := e.finish(target, form); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account" {
		t.Errorf("finish without a session: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if n := e.g.Requests("POST /token"); n != exchanges {
		t.Errorf("%d codes traded for refused returns, want 0", n-exchanges)
	}
	if n := e.rows(); n != 0 {
		t.Fatalf("%d storage rows, want 0", n)
	}

	// The refusals left the flow of the session alone; it serves once.
	if rec := e.finish(target, form, e.sess); rec.Code != http.StatusSeeOther {
		t.Fatalf("the right return: %d\n%s", rec.Code, rec.Body.String())
	}
	e.exec(`DELETE FROM storage_connections`)
	refused("replayed state", e.finish(target, form, e.sess), http.StatusConflict, googleInvalidKey)

	target, form = e.back(e.g.Approve(t, e.start("en", e.sess, false), gdrivetest.Consent{}))
	e.storageEnv.clock.Add(21 * time.Minute)
	refused("after 21 minutes", e.finish(target, form, e.sess), http.StatusGone, googleExpiredKey)

	// A closed session forgets its flow.
	target, form = e.back(e.g.Approve(t, e.start("en", e.sess, false), gdrivetest.Consent{}))
	if rec := e.form("/en/account/logout", e.sess, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := e.finish(target, form, e.sess); rec.Code != http.StatusSeeOther || e.rows() != 0 {
		t.Errorf("finish after the logout: %d, %d rows", rec.Code, e.rows())
	}
	e.panel.mu.Lock()
	if len(e.panel.flows) != 0 {
		t.Errorf("%d flows left in memory, want 0", len(e.panel.flows))
	}
	e.panel.mu.Unlock()
	e.noToken()
}

// The return address accepts no value it cannot carry, and never redirects.
func TestGoogleReturnMalformed(t *testing.T) {
	e := newGoogleEnv(t)
	state := storageoauth.RandomToken()
	for _, q := range []string{"", "?code=x", "?state=" + state, "?state=short&code=x", "?state=" + state + "&code=" + strings.Repeat("x", maxOAuthCodeBytes+1)} {
		if rec := e.get("/oauth/google/callback" + q); rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
			t.Errorf("callback%.40s: %d %q, want 400", q, rec.Code, rec.Header().Get("Location"))
		}
	}
	rec := e.get("/oauth/google/callback?state=" + state + "&code=%22%3E%3Cscript%3E")
	if strings.Contains(rec.Body.String(), "<script>") {
		t.Error("the return page does not escape the code")
	}
	// A cross-site POST never reaches the step of the session.
	req := httptest.NewRequest(http.MethodPost, "/en/account/storage/google/finish", strings.NewReader("state="+state))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site finish: %d, want 403", w.Code)
	}
}

// E08-REQ-50, E08-REQ-53, INV-9, INV-13: a refused access, a scope or a
// refresh token missing, and a failing token server show their cause in the
// three languages and keep nothing.
func TestGoogleRefusals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		consent gdrivetest.Consent
		status  int
		oauth   string
		code    int
		key     string
	}{
		{"denied", gdrivetest.Consent{Deny: true}, 0, "", http.StatusUnprocessableEntity, googleDeniedKey},
		{"scope", gdrivetest.Consent{Scope: "openid"}, 0, "", http.StatusUnprocessableEntity, googleScopeKey},
		{"refresh token", gdrivetest.Consent{NoRefreshToken: true}, 0, "", http.StatusUnprocessableEntity, googleNoRefreshKey},
		{"token server down", gdrivetest.Consent{}, http.StatusServiceUnavailable, "", http.StatusServiceUnavailable, googleUnavailableKey},
		{"wrong client", gdrivetest.Consent{}, http.StatusUnauthorized, "invalid_client", http.StatusServiceUnavailable, googleUnavailableKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newGoogleEnv(t)
			for _, lang := range i18n.Languages {
				e.g.FailTokens(tc.status, tc.oauth)
				rec := e.connect(lang, e.sess, false, tc.consent)
				if rec.Code != tc.code || !strings.Contains(text(rec), e.cat.T(lang, tc.key)) {
					t.Errorf("%s: %d, want %d with %s\n%s", lang, rec.Code, tc.code, tc.key, rec.Body.String())
				}
			}
			if n := e.rows(); n != 0 {
				t.Errorf("%d storage rows, want 0", n)
			}
			if tc.oauth != "" && !strings.Contains(e.logs.String(), "invalid_client") {
				t.Error("the wrong configuration is not in the log of the operator")
			}
			e.noToken()
		})
	}
}

// E08-REQ-51: a Google Drive that alters or refuses the test file is not
// kept.
func TestGoogleTestFails(t *testing.T) {
	e := newGoogleEnv(t)
	e.g.CorruptUploads(1)
	if rec := e.connect("en", e.sess, false, gdrivetest.Consent{}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("altered test file: %d", rec.Code)
	}
	e.g.Fail(1, "PUT /upload/", http.StatusForbidden, "storageQuotaExceeded")
	rec := e.connect("en", e.sess, false, gdrivetest.Consent{})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(text(rec), e.cat.T("en", "account.storage_write_refused")) {
		t.Errorf("full quota: %d\n%s", rec.Code, rec.Body.String())
	}
	if n := e.rows(); n != 0 || len(e.g.Files()) != 0 {
		t.Errorf("%d rows, %d files, want none", n, len(e.g.Files()))
	}
	e.noToken()
}

// E08-REQ-59, E08-REQ-41: the same account reconnects, archives kept or not,
// and clears the error; another account is refused while archives are kept,
// needs the confirmation otherwise, and nothing is written there before.
func TestGoogleOtherAccount(t *testing.T) {
	e := newGoogleEnv(t)
	e.mustConnect(false)
	mine := e.g.Account()
	before := e.kept()

	e.g.SignIn(gdrivetest.Account{ID: "99887766554433221100", Email: "other@example.test"})
	uploads := e.g.Requests("POST /upload/")
	rec := e.connect("en", e.sess, false, gdrivetest.Consent{})
	if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T("en", "account.storage_confirm_required")) {
		t.Errorf("another account without the confirmation: %d\n%s", rec.Code, rec.Body.String())
	}
	e.keepArchive()
	rec = e.connect("en", e.sess, true, gdrivetest.Consent{})
	if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T("en", googleOtherKey)) {
		t.Errorf("another account with archives kept: %d\n%s", rec.Code, rec.Body.String())
	}
	if c := e.kept(); c.Username != mine.ID || !bytes.Equal(c.PasswordSealed, before.PasswordSealed) {
		t.Error("a refused account changed the storage kept")
	}
	if n := e.g.Requests("POST /upload/"); n != uploads {
		t.Error("a file was written to a refused account")
	}

	// The same account, archives kept, clears the error.
	if ok, err := e.st.MarkStorageError(context.Background(), e.player, store.StorageErrorAuthFailed, before.PasswordSealed); err != nil || !ok {
		t.Fatalf("mark: %v %v", ok, err)
	}
	if got := storageState(t, e.get("/en/account", e.sess)); got != storageInError {
		t.Errorf("state = %q, want error", got)
	}
	e.g.SignIn(mine)
	e.mustConnect(false)
	if c := e.kept(); c.Username != mine.ID || c.ErrorCode != "" {
		t.Errorf("after the reconnection: %s %q", c.Username, c.ErrorCode)
	}

	// Without archives, the confirmation is enough.
	e.exec(`DELETE FROM blobs`)
	e.g.SignIn(gdrivetest.Account{ID: "99887766554433221100", Email: "other@example.test"})
	e.mustConnect(true)
	if c := e.kept(); c.Username == mine.ID {
		t.Error("the confirmed account was not kept")
	}

	// A WebDAV in the place of a Google Drive that keeps archives.
	e.keepArchive()
	rec = e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, true)
	if rec.Code != http.StatusConflict || !strings.Contains(text(rec), e.cat.T("en", googleOtherKey)) {
		t.Errorf("WebDAV over a Google Drive with archives: %d", rec.Code)
	}
	e.noToken()
}

// From WebDAV to Google Drive: refused at the start, before the player goes
// to Google.
func TestGoogleOverWebDAV(t *testing.T) {
	e := newGoogleEnv(t)
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, false); rec.Code != http.StatusSeeOther {
		t.Fatalf("WebDAV: %d", rec.Code)
	}
	if rec := e.form("/en/account/storage/google", e.sess, nil); rec.Code != http.StatusConflict {
		t.Errorf("start without the confirmation: %d, want 409", rec.Code)
	}
	e.mustConnect(true)
	if c := e.kept(); c.Kind != protocol.StorageKindGoogleDrive {
		t.Errorf("kind = %s", c.Kind)
	}
	if rec := e.webdavForm("en", e.wd.URL, e.wd.User, e.wd.Password, true); rec.Code != http.StatusSeeOther {
		t.Fatalf("back to WebDAV: %d", rec.Code)
	}
	if c := e.kept(); c.Kind != protocol.StorageKindWebDAV || c.AccountLabel != "" {
		t.Errorf("kept = %s %q", c.Kind, c.AccountLabel)
	}
	e.keepArchive()
	if rec := e.form("/en/account/storage/google", e.sess, url.Values{"confirm_other": {"yes"}}); rec.Code != http.StatusConflict ||
		!strings.Contains(text(rec), e.cat.T("en", googleOtherKey)) {
		t.Errorf("start with archives kept in WebDAV: %d", rec.Code)
	}
}

// E08-REQ-47: without the OAuth application, or without the key that seals,
// Google Drive is not on the page and its routes do nothing; WebDAV stays.
func TestGoogleHidden(t *testing.T) {
	client, err := storageoauth.NewGoogle(storageoauth.GoogleConfig{ClientID: "x", ClientSecret: "y", PublicURL: googlePublicURL})
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]*storageEnv{
		"no application": newStorageEnv(t, true),
		"no key":         newStorageEnv(t, false, func(a *AccountStorage) { a.Google = client }),
	} {
		board := e.get("/en/account", e.sess)
		if strings.Contains(board.Body.String(), "Google") {
			t.Errorf("%s: the dashboard names Google", name)
		}
		if !strings.Contains(board.Body.String(), `data-storage="webdav"`) {
			t.Errorf("%s: WebDAV is not offered", name)
		}
		if rec := e.form("/en/account/storage/google", e.sess, nil); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: start: %d, want 503", name, rec.Code)
		}
		if rec := e.get("/oauth/google/callback?state=" + storageoauth.RandomToken() + "&code=x"); rec.Code != http.StatusNotFound {
			t.Errorf("%s: callback: %d, want 404", name, rec.Code)
		}
	}
}

// E08-REQ-64: the privacy page tells what is read, kept and deleted, and
// how to withdraw the access.
func TestPrivacyGoogleDrive(t *testing.T) {
	ts := newTestServer(t)
	for _, lang := range i18n.Languages {
		page := text(ts.get("/" + lang + "/privacy"))
		for _, key := range []string{"title", "read", "kept", "deleted", "withdraw"} {
			if !strings.Contains(page, ts.cat.T(lang, "privacy.drive_"+key)) {
				t.Errorf("%s: the privacy page lacks privacy.drive_%s", lang, key)
			}
		}
	}
}
