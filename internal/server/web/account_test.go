package web

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
)

var csrfFieldPattern = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

// accountStart is the start of the clock of the limiters.
var accountStart = time.Date(2031, 5, 6, 7, 8, 9, 0, time.UTC)

// moveClock is the clock of the limiters, moved by hand: no real waiting.
// The Service keeps the clock of the machine; the tests move rows back in
// time instead (INV-16: every comparison is made by the Service clock).
type moveClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *moveClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *moveClock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type accountEnv struct {
	*testServer
	t      *testing.T
	st     *store.Store
	pool   *pgxpool.Pool
	blobs  *fsblob.Store
	clock  *moveClock
	desk   store.Device
	player string
}

// newAccountEnv starts the pages with the account space on a fresh
// database, with an account whose first Device is "Desk".
func newAccountEnv(t *testing.T, configure ...func(*Account)) *accountEnv {
	t.Helper()
	ctx := context.Background()
	dbURL := pgtest.NewDatabase(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	blobs, err := fsblob.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clock := &moveClock{now: accountStart}
	ts := newTestServer(t, func(o *Options) {
		o.Store = st
		o.Account = &Account{
			Store: st, Blobs: blobs,
			KeyAttempts:  NewAttemptLimiter(0, clock.Now),
			PairAttempts: NewAttemptLimiter(0, clock.Now),
		}
		for _, c := range configure {
			c(o.Account)
		}
	})
	digest := sha256.Sum256([]byte("ssd_desk_token"))
	acc, err := st.CreateAccount(ctx, store.NewAccount{Name: "Desk", Type: "pc", TokenSHA256: digest[:]})
	if err != nil {
		t.Fatal(err)
	}
	return &accountEnv{testServer: ts, t: t, st: st, pool: pool, blobs: blobs, clock: clock, desk: acc.Device, player: acc.Device.PlayerID}
}

// link issues an access link of the Desk and returns its token.
func (e *accountEnv) link() string {
	e.t.Helper()
	token, digest := NewAccountLinkToken()
	if _, err := e.st.CreateAccountLink(context.Background(), e.desk, digest); err != nil {
		e.t.Fatal(err)
	}
	return token
}

func cookieOf(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func csrfOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	m := csrfFieldPattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no anti-forgery field in the page (%d):\n%s", rec.Code, rec.Body.String())
	}
	return m[1]
}

// open opens a web session in lang by the access link and returns its
// cookie.
func (e *accountEnv) open(lang string) *http.Cookie {
	e.t.Helper()
	token := e.link()
	page := e.get("/" + lang + "/account/open?t=" + token)
	csrf := cookieOf(page, csrfCookie)
	if page.Code != http.StatusOK || csrf == nil {
		e.t.Fatalf("confirmation page: %d", page.Code)
	}
	rec := e.post("/"+lang+"/account/open", url.Values{"csrf": {csrfOf(e.t, page)}, "t": {token}}, csrf)
	sess := cookieOf(rec, sessionCookie)
	if rec.Code != http.StatusSeeOther || sess == nil {
		e.t.Fatalf("open: %d %s", rec.Code, rec.Body.String())
	}
	return sess
}

// form posts form with the anti-forgery token of the session and, unless
// form says otherwise, the box "this account is mine" of the storage forms
// ticked (story 8.6; ignored by the other forms).
func (e *accountEnv) form(target string, sess *http.Cookie, form url.Values) *httptest.ResponseRecorder {
	if form == nil {
		form = url.Values{}
	}
	form.Set("csrf", sessionCSRF(sess.Value))
	if !form.Has(ownAccountField) {
		form.Set(ownAccountField, "yes")
	}
	return e.post(target, form, sess)
}

func (e *accountEnv) sell(order string, product billing.Product, key, ref string) {
	e.t.Helper()
	ev := billing.Event{ID: "evt_" + order, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{product}, LicenceKey: key, Reference: ref}
	if _, err := e.st.ApplyBillingEvent(context.Background(), "fake", ev); err != nil {
		e.t.Fatal(err)
	}
}

func (e *accountEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *accountEnv) deviceRemoved(id string) bool {
	e.t.Helper()
	var removed *time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT removed_at FROM devices WHERE id = $1`, id).Scan(&removed); err != nil {
		e.t.Fatal(err)
	}
	return removed != nil
}

// The account space does not exist without Options.Account.
func TestAccountAbsentWithoutOption(t *testing.T) {
	ts := newTestServer(t)
	for _, target := range []string{"/account", "/pair", "/en/account", "/en/account/open?t=x"} {
		if rec := ts.get(target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", target, rec.Code)
		}
	}
}

// The consoles and the Steam Deck send the player to /pair to type a pairing
// code: it leads to the account space.
func TestPairLeadsToTheAccount(t *testing.T) {
	e := newAccountEnv(t)
	for lang, want := range map[string]string{"fr": "/fr/account", "": "/en/account"} {
		req := httptest.NewRequest(http.MethodGet, "/pair", nil)
		req.Header.Set("Accept-Language", lang)
		rec := e.do(req)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != want {
			t.Errorf("language %q: %d %q, want %s", lang, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

// E07-REQ-62, E07-REQ-79: /account/open goes to the language keeping the
// link; the GET only shows a confirmation; the POST opens a session on the
// account of the issuer with a strict HttpOnly cookie; the same link again
// answers 410.
func TestAccountLinkOpensASession(t *testing.T) {
	e := newAccountEnv(t)
	token := e.link()
	req := httptest.NewRequest(http.MethodGet, "/account/open?t="+token, nil)
	req.Header.Set("Accept-Language", "fr")
	rec := e.do(req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/fr/account/open?t="+token {
		t.Fatalf("redirect: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	page := e.get("/fr/account/open?t=" + token)
	again := e.get("/fr/account/open?t=" + token)
	if page.Code != http.StatusOK || again.Code != http.StatusOK || !strings.Contains(text(page), "Ouvrir votre compte") {
		t.Fatalf("confirmation: %d %d", page.Code, again.Code)
	}
	for _, h := range []struct{ name, want string }{{"Referrer-Policy", "no-referrer"}, {"Cache-Control", "no-store"}} {
		if got := page.Header().Get(h.name); got != h.want {
			t.Errorf("%s = %q", h.name, got)
		}
	}
	if csp := page.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self'") || strings.Contains(csp, "script-src") {
		t.Errorf("CSP = %q", csp)
	}
	if strings.Contains(strings.ToLower(page.Body.String()), "<script") {
		t.Error("the page holds a script")
	}
	csrf := cookieOf(page, csrfCookie)
	if rec := e.post("/fr/account/open", url.Values{"t": {token}}, csrf); rec.Code != http.StatusForbidden {
		t.Errorf("without the anti-forgery field: %d", rec.Code)
	}
	rec = e.post("/fr/account/open", url.Values{"csrf": {csrfOf(t, page)}, "t": {token}}, csrf)
	sess := cookieOf(rec, sessionCookie)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/fr/account" || sess == nil {
		t.Fatalf("open: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if !sess.HttpOnly || sess.SameSite != http.SameSiteStrictMode || sess.Path != "/" || sess.MaxAge != 24*3600 || !strings.HasPrefix(sess.Value, SessionPrefix) {
		t.Errorf("session cookie = %+v", sess)
	}
	if loc := rec.Header().Get("Location"); strings.Contains(loc, sess.Value) {
		t.Error("the session token is in an address")
	}
	ws, err := e.st.WebSession(context.Background(), HashToken(sess.Value))
	if err != nil || ws.Device.PlayerID != e.player {
		t.Fatalf("session = %+v, %v", ws, err)
	}
	board := e.get("/fr/account", sess)
	if board.Code != http.StatusOK || !strings.Contains(text(board), "Appareils") || !strings.Contains(text(board), "Desk") {
		t.Errorf("dashboard: %d\n%s", board.Code, text(board))
	}
	if strings.Contains(board.Body.String(), sess.Value) {
		t.Error("the page holds the session token")
	}
	if rec := e.post("/fr/account/open", url.Values{"csrf": {csrfOf(t, page)}, "t": {token}}, csrf); rec.Code != http.StatusGone || !strings.Contains(text(rec), "Ce lien ne peut plus servir") {
		t.Errorf("second use: %d", rec.Code)
	}
	if logs := e.logs.String(); strings.Contains(logs, token) || strings.Contains(logs, sess.Value) {
		t.Error("a token is in the logs")
	}
}

// E07-REQ-62, INV-16: a link is refused after 10 minutes by the Service
// clock, and when its Device was removed.
func TestAccountLinkExpiresAndDiesWithItsDevice(t *testing.T) {
	e := newAccountEnv(t)
	token := e.link()
	page := e.get("/en/account/open?t=" + token)
	e.exec(`UPDATE account_links SET created_at = created_at - interval '10 minutes 1 second', expires_at = expires_at - interval '10 minutes 1 second'`)
	if rec := e.post("/en/account/open", url.Values{"csrf": {csrfOf(t, page)}, "t": {token}}, cookieOf(page, csrfCookie)); rec.Code != http.StatusGone {
		t.Errorf("after 10 minutes: %d", rec.Code)
	}
	digest := sha256.Sum256([]byte("ssd_other"))
	other, err := e.st.EnrollDevice(context.Background(), store.NewDevice{PlayerID: e.player, Name: "Other", TokenSHA256: digest[:]})
	if err != nil {
		t.Fatal(err)
	}
	linkToken, linkDigest := NewAccountLinkToken()
	if _, err := e.st.CreateAccountLink(context.Background(), other, linkDigest); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.RemoveDevice(context.Background(), e.player, other.ID, e.desk.ID); err != nil {
		t.Fatal(err)
	}
	page = e.get("/en/account/open?t=" + linkToken)
	if rec := e.post("/en/account/open", url.Values{"csrf": {csrfOf(t, page)}, "t": {linkToken}}, cookieOf(page, csrfCookie)); rec.Code != http.StatusGone {
		t.Errorf("link of a removed device: %d", rec.Code)
	}
	if rec := e.get("/en/account/open?t=garbage"); rec.Code != http.StatusGone {
		t.Errorf("malformed link: %d", rec.Code)
	}
}

// E07-REQ-64: a session of 24 h 1 min is closed: the entry is shown and the
// cookie cleared.
func TestAccountSessionClosesAfterADay(t *testing.T) {
	e := newAccountEnv(t)
	sess := e.open("en")
	e.exec(`UPDATE devices SET created_at = created_at - interval '24 hours 1 minute' WHERE type = 'web'`)
	rec := e.get("/en/account", sess)
	if rec.Code != http.StatusOK || !strings.Contains(text(rec), "With your licence key") || strings.Contains(text(rec), "Log out") {
		t.Fatalf("after 24 h 1 min: %d\n%s", rec.Code, text(rec))
	}
	if c := cookieOf(rec, sessionCookie); c == nil || c.MaxAge >= 0 {
		t.Errorf("the session cookie is not cleared: %+v", c)
	}
	if rec := e.form("/en/account/logout", sess, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account" {
		t.Errorf("a form of the closed session: %d", rec.Code)
	}
}

// E07-REQ-65, INV-16: three days into the trial, with the hosted option,
// the page shows 11 days left and the end of the option, in the language.
func TestAccountShowsTheLicence(t *testing.T) {
	e := newAccountEnv(t)
	var ends time.Time
	if err := e.pool.QueryRow(context.Background(), `
		UPDATE players SET trial_started_at = now() - interval '3 days', hosting_ends_at = now() + interval '400 days'
		WHERE id = $1 RETURNING hosting_ends_at`, e.player).Scan(&ends); err != nil {
		t.Fatal(err)
	}
	ends = ends.UTC()
	frMonths := []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
	frDate := fmt.Sprintf("%d %s %d", ends.Day(), frMonths[ends.Month()-1], ends.Year())
	sess := e.open("fr")
	rec := e.get("/fr/account", sess)
	body := text(rec)
	if !strings.Contains(body, "11 jours d'essai restants") || !strings.Contains(body, "Option hébergée jusqu'au "+frDate) {
		t.Errorf("licence, want the end %s:\n%s", frDate, body)
	}
	en := text(e.get("/en/account", sess))
	if enDate := ends.Format("2 January 2006"); !strings.Contains(en, "11 trial days left") || !strings.Contains(en, "Hosted option until "+enDate) {
		t.Errorf("licence in English, want the end %s:\n%s", enDate, en)
	}

	// INV-15: a refunded licence keeps the account space and the export.
	refunded := protocol.LicenceRefunded
	if _, err := e.st.SetLicence(context.Background(), e.player, store.LicenceChange{State: &refunded}); err != nil {
		t.Fatal(err)
	}
	es := text(e.get("/es/account", sess))
	if !strings.Contains(es, "Reembolsada") || !strings.Contains(es, "Descargar el archivo") {
		t.Errorf("refunded:\n%s", es)
	}
}

// E07-REQ-63, E07-REQ-73, E07-REQ-74, INV-15: the key of an attached
// licence, even refunded, opens a session on its account; an unknown key
// answers 404 with licence.key_invalid in the language; a key attached to
// no account sends the player to a device.
func TestAccountLoginByKey(t *testing.T) {
	e := newAccountEnv(t)
	ref, digest := billing.NewReference()
	if _, err := e.st.CreatePurchaseRef(context.Background(), e.player, digest); err != nil {
		t.Fatal(err)
	}
	e.sell("ord_a", billing.ProductLicence, "ATTA-CHED-0001", ref)
	if _, err := e.st.ApplyBillingEvent(context.Background(), "fake", billing.Event{ID: "evt_refund", Kind: billing.KindRefund, OrderID: "ord_a"}); err != nil {
		t.Fatal(err)
	}
	e.sell("ord_b", billing.ProductPreorder, "LOOSE-0001", "")

	entry := e.get("/es/account")
	csrf := cookieOf(entry, csrfCookie)
	field := csrfOf(t, entry)
	rec := e.post("/es/account/login", url.Values{"csrf": {field}, "licence_key": {"inventada"}}, csrf)
	if rec.Code != http.StatusNotFound || !strings.Contains(text(rec), "No reconocemos esta clave. Revisa el correo del vendedor.") {
		t.Errorf("unknown key: %d\n%s", rec.Code, text(rec))
	}
	rec = e.post("/es/account/login", url.Values{"csrf": {field}, "licence_key": {"loose 0001"}}, csrf)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(text(rec), "Introdúcela en uno de tus dispositivos") {
		t.Errorf("unattached key: %d\n%s", rec.Code, text(rec))
	}
	if rec := e.post("/es/account/login", url.Values{"licence_key": {"atta-ched-0001"}}, csrf); rec.Code != http.StatusForbidden {
		t.Errorf("without the anti-forgery field: %d", rec.Code)
	}
	rec = e.post("/es/account/login", url.Values{"csrf": {field}, "licence_key": {" atta ched-0001 "}}, csrf)
	sess := cookieOf(rec, sessionCookie)
	if rec.Code != http.StatusSeeOther || sess == nil {
		t.Fatalf("attached key: %d %s", rec.Code, text(rec))
	}
	if ws, err := e.st.WebSession(context.Background(), HashToken(sess.Value)); err != nil || ws.Device.PlayerID != e.player {
		t.Errorf("session = %+v, %v", ws, err)
	}
}

// E07-REQ-75: 11 unknown keys from one address in an hour: the 11th is
// refused with 429, even a good one; it is accepted an hour later.
func TestAccountKeysAreLimited(t *testing.T) {
	e := newAccountEnv(t)
	sess := e.open("en")
	e.sell("ord_k", billing.ProductLicence, "GOOD-KEY", "")
	for i := 0; i < 10; i++ {
		if rec := e.form("/en/account/key", sess, url.Values{"licence_key": {"WRONG"}}); rec.Code != http.StatusNotFound {
			t.Fatalf("wrong key %d: %d", i+1, rec.Code)
		}
	}
	rec := e.form("/en/account/key", sess, url.Values{"licence_key": {"GOOD-KEY"}})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "3600" {
		t.Errorf("11th key: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	e.clock.Add(time.Hour)
	if rec := e.form("/en/account/key", sess, url.Values{"licence_key": {"GOOD-KEY"}}); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/account?done=key_attached" {
		t.Errorf("an hour later: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	board := text(e.get("/en/account?done=key_attached", sess))
	if !strings.Contains(board, "Licence key accepted: your licence is active.") || !strings.Contains(board, "Active") {
		t.Errorf("after the key:\n%s", board)
	}
}

// E07-REQ-66, E07-REQ-76: rename then remove a Device; a form without the
// anti-forgery token, or with the token of another session, answers 403
// and changes nothing; sessions are not listed.
func TestAccountManagesDevices(t *testing.T) {
	e := newAccountEnv(t)
	sess := e.open("en")
	other := e.open("en")
	target := "/en/account/devices/" + e.desk.ID
	if rec := e.post(target+"/remove", url.Values{}, sess); rec.Code != http.StatusForbidden {
		t.Errorf("remove without the token: %d", rec.Code)
	}
	if rec := e.post(target+"/remove", url.Values{"csrf": {sessionCSRF(other.Value)}}, sess); rec.Code != http.StatusForbidden {
		t.Errorf("remove with the token of another session: %d", rec.Code)
	}
	if e.deviceRemoved(e.desk.ID) {
		t.Fatal("a forged form removed the device")
	}
	if rec := e.form(target+"/rename", sess, url.Values{"name": {"  "}}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty name: %d", rec.Code)
	}
	if rec := e.form(target+"/rename", sess, url.Values{"name": {"Living room PC"}}); rec.Code != http.StatusSeeOther {
		t.Errorf("rename: %d", rec.Code)
	}
	board := text(e.get("/en/account", sess))
	if !strings.Contains(board, "Living room PC") || strings.Contains(board, ">web<") {
		t.Errorf("after the rename:\n%s", board)
	}
	if n := strings.Count(e.get("/en/account", sess).Body.String(), "data-device="); n != 1 {
		t.Errorf("%d devices listed, want 1 (sessions are not devices)", n)
	}
	if rec := e.form(target+"/remove", sess, nil); rec.Code != http.StatusSeeOther {
		t.Errorf("remove: %d", rec.Code)
	}
	if !e.deviceRemoved(e.desk.ID) {
		t.Error("the device is still active")
	}
	digest := sha256.Sum256([]byte("ssd_desk_token"))
	if _, err := e.st.DeviceByToken(context.Background(), digest[:]); err == nil {
		t.Error("the token of the removed device still works")
	}
	if rec := e.form("/en/account/devices/not-a-uuid/remove", sess, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown device: %d", rec.Code)
	}
}

// E07-REQ-67: the pairing code a new Device shows, typed in the account
// space, approves it for the account; a wrong code is refused and counted.
func TestAccountApprovesAPairingCode(t *testing.T) {
	e := newAccountEnv(t)
	sess := e.open("fr")
	code := "ABCD2345"
	codeDigest := sha256.Sum256([]byte(code))
	waitDigest := sha256.Sum256([]byte("wait"))
	if _, err := e.st.CreatePairing(context.Background(), store.NewPairing{CodeSHA256: codeDigest[:], WaitSHA256: waitDigest[:], Name: "Deck", Type: "steam_deck", TTL: 10 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	if rec := e.form("/fr/account/pair", sess, url.Values{"pairing_code": {"ZZZZ-ZZZZ"}}); rec.Code != http.StatusNotFound || !strings.Contains(text(rec), "Aucun appareil n'affiche ce code") {
		t.Errorf("wrong code: %d", rec.Code)
	}
	if rec := e.form("/fr/account/pair", sess, url.Values{"pairing_code": {"abcd-2345"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("code: %d %s", rec.Code, text(rec))
	}
	tokenDigest := sha256.Sum256([]byte("ssd_deck"))
	got, err := e.st.CollectPairing(context.Background(), waitDigest[:], tokenDigest[:])
	if err != nil || !got.Approved || got.Device.PlayerID != e.player {
		t.Errorf("collect = %+v, %v", got, err)
	}
	if rec := e.form("/fr/account/pair", sess, url.Values{"pairing_code": {"ABCD-2345"}}); rec.Code != http.StatusConflict {
		t.Errorf("used code: %d", rec.Code)
	}
}

// writeVersion records a real Version of files as the Head of key.
func (e *accountEnv) writeVersion(key protocol.SaveKey, files map[string]string, location string) string {
	e.t.Helper()
	dir := e.t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			e.t.Fatal(err)
		}
	}
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		e.t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		e.t.Fatal(err)
	}
	ctx := context.Background()
	if location == protocol.BlobLocationService {
		var buf bytes.Buffer
		if err := version.WriteArchive(&buf, dir, m); err != nil {
			e.t.Fatal(err)
		}
		blobKey, err := version.BlobKey(e.player, id)
		if err != nil {
			e.t.Fatal(err)
		}
		if _, err := e.blobs.Put(ctx, blobKey, &buf); err != nil {
			e.t.Fatal(err)
		}
	}
	var size int64
	for _, content := range files {
		size += int64(len(content))
	}
	// The table checks compressed_bytes > 0: the sizes are those of the
	// files, the test reads no size back.
	rec := store.BlobRecord{VersionID: id, CompressedBytes: size, SizeBytes: size, FileCount: len(files), Location: location}
	if _, err := e.st.RecordBlob(ctx, e.player, rec); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.st.Commit(ctx, store.CommitInput{PlayerID: e.player, DeviceID: e.desk.ID, Key: key, VersionID: id}); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// E07-REQ-68, INV-15: with a refunded licence, the export is a zip of the
// Head of every hosted Save under <system>/<format_family>/<title_id>
// [--<slot>]; a Save kept in the storage of the player is listed in
// export-missing.txt.
func TestAccountExport(t *testing.T) {
	e := newAccountEnv(t)
	hosted := protocol.SaveKey{System: "switch", TitleID: "0100000000010000", FormatFamily: "switch-save-fs", Slot: "user1"}
	plain := protocol.SaveKey{System: "gba", TitleID: "POKEMON_EMER", FormatFamily: "gba-sram", Slot: "default"}
	kept := protocol.SaveKey{System: "ps2", TitleID: "SLUS-20946", FormatFamily: "ps2-memcard", Slot: "card1"}
	e.writeVersion(hosted, map[string]string{"save/main.bin": "first", "save/extra.dat": "second"}, protocol.BlobLocationService)
	e.writeVersion(plain, map[string]string{"game.sav": "sram"}, protocol.BlobLocationService)
	e.writeVersion(kept, map[string]string{"card.ps2": "memory card"}, protocol.BlobLocationPlayer)
	refunded := protocol.LicenceRefunded
	if _, err := e.st.SetLicence(context.Background(), e.player, store.LicenceChange{State: &refunded}); err != nil {
		t.Fatal(err)
	}
	sess := e.open("en")
	if rec := e.post("/en/account/export", url.Values{}, sess); rec.Code != http.StatusForbidden {
		t.Errorf("export without the token: %d", rec.Code)
	}
	rec := e.form("/en/account/export", sess, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("export: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(b)
	}
	want := map[string]string{
		"switch/switch-save-fs/0100000000010000--user1/save/main.bin":  "first",
		"switch/switch-save-fs/0100000000010000--user1/save/extra.dat": "second",
		"gba/gba-sram/POKEMON_EMER--default/game.sav":                  "sram",
	}
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s = %q, want %q", name, got[name], content)
		}
	}
	missing := got[exportMissingName]
	if !strings.Contains(missing, "ps2/ps2-memcard/SLUS-20946") || !strings.Contains(missing, "own storage") {
		t.Errorf("%s = %q", exportMissingName, missing)
	}
	if len(got) != len(want)+1 {
		t.Errorf("zip entries = %v", got)
	}
}

// E07-REQ-68, AD-25: each Playthrough of a Game is a Save of its own, whose
// slot ends with an id: the export gives each its folder, even when they hold
// the same files or the same Version, and lists the ones kept elsewhere.
func TestAccountExportPlaythroughs(t *testing.T) {
	e := newAccountEnv(t)
	const profile, run, kept = "aaaaaaaa", "bbbbbbbb", "cccccccc"
	key := func(title, profileID, id string) protocol.SaveKey {
		return protocol.SaveKey{System: "nds", TitleID: title, FormatFamily: "nds-raw-sram",
			Slot: protocol.PlaythroughSlot("battery", profileID, id)}
	}
	e.writeVersion(key("SYNTH-1", protocol.MainID, protocol.MainID), map[string]string{"game.sav": "main"}, protocol.BlobLocationService)
	e.writeVersion(key("SYNTH-1", protocol.MainID, run), map[string]string{"game.sav": "second run"}, protocol.BlobLocationService)
	e.writeVersion(key("SYNTH-1", profile, protocol.MainID), map[string]string{"game.sav": "main"}, protocol.BlobLocationService)
	e.writeVersion(key("SYNTH-2", profile, protocol.MainID), map[string]string{"game.sav": "other game"}, protocol.BlobLocationService)
	e.writeVersion(key("SYNTH-1", profile, kept), map[string]string{"game.sav": "elsewhere"}, protocol.BlobLocationPlayer)

	rec := e.form("/en/account/export", e.open("en"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("export: %d", rec.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"nds/nds-raw-sram/SYNTH-1--battery/game.sav":          "main",
		"nds/nds-raw-sram/SYNTH-1--battery_bbbbbbbb/game.sav": "second run",
		"nds/nds-raw-sram/SYNTH-1--battery_aaaaaaaa/game.sav": "main",
		"nds/nds-raw-sram/SYNTH-2--battery_aaaaaaaa/game.sav": "other game",
	}
	// Counted from the entries: a map would hide two of the same name.
	if len(zr.File) != len(want)+1 {
		t.Errorf("%d zip entries, want %d", len(zr.File), len(want)+1)
	}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == exportMissingName {
			if !strings.Contains(string(b), "nds/nds-raw-sram/SYNTH-1--battery_cccccccc\n") {
				t.Errorf("%s = %q", exportMissingName, b)
			}
			continue
		}
		if content, ok := want[f.Name]; !ok || content != string(b) {
			t.Errorf("%s = %q, want %q", f.Name, b, content)
		}
	}
}

// E07-REQ-68: without a BlobStore the export answers 503 and says to export
// from a device.
func TestAccountExportWithoutBlobs(t *testing.T) {
	e := newAccountEnv(t, func(a *Account) { a.Blobs = nil })
	sess := e.open("en")
	rec := e.form("/en/account/export", sess, nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(text(rec), "Export from one of your devices.") {
		t.Errorf("export without blobs: %d\n%s", rec.Code, text(rec))
	}
}

// E07-REQ-68: when the exports at once are all taken, another answers 503
// and asks to try again.
func TestAccountExportBusy(t *testing.T) {
	full := make(chan struct{}, 1)
	full <- struct{}{}
	e := newAccountEnv(t, func(a *Account) { a.exportSem = full })
	sess := e.open("en")
	rec := e.form("/en/account/export", sess, nil)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(text(rec), "Other exports are running. Try again in a few minutes.") {
		t.Errorf("busy export: %d\n%s", rec.Code, text(rec))
	}
	<-full
	if rec := e.form("/en/account/export", sess, nil); rec.Code != http.StatusOK {
		t.Errorf("export once free: %d", rec.Code)
	}
}

// untranslatedKey matches a catalogue key left in a page (account.title,
// licence.key_invalid), not a sentence that ends with "account.".
var untranslatedKey = regexp.MustCompile(`\b(account|licence)\.[a-z_]`)

// E07-REQ-77, INV-13: the account space speaks English, French and
// Spanish; an unknown language answers 404.
func TestAccountLanguages(t *testing.T) {
	e := newAccountEnv(t)
	for lang, title := range map[string]string{"en": "Your account", "fr": "Votre compte", "es": "Tu cuenta"} {
		rec := e.get("/" + lang + "/account")
		if rec.Code != http.StatusOK || !strings.Contains(text(rec), title) {
			t.Errorf("%s: %d", lang, rec.Code)
		}
		if untranslatedKey.MatchString(rec.Body.String()) {
			t.Errorf("%s: an untranslated key in the page:\n%s", lang, rec.Body.String())
		}
		sess := e.open(lang)
		board := e.get("/"+lang+"/account", sess)
		if untranslatedKey.MatchString(board.Body.String()) {
			t.Errorf("%s: an untranslated key in the dashboard:\n%s", lang, board.Body.String())
		}
	}
	if rec := e.get("/de/account"); rec.Code != http.StatusNotFound {
		t.Errorf("/de/account: %d", rec.Code)
	}
}

// INV-20: no form of the account space asks for a password or an email
// address.
func TestAccountAsksNoPasswordNorEmail(t *testing.T) {
	e := newAccountEnv(t)
	pages := []string{e.get("/en/account").Body.String(), e.get("/en/account", e.open("en")).Body.String()}
	for _, page := range pages {
		lower := strings.ToLower(page)
		for _, bad := range []string{`type="password"`, `type="email"`, `name="email"`, `name="password"`} {
			if strings.Contains(lower, bad) {
				t.Errorf("the page holds %s", bad)
			}
		}
	}
}
