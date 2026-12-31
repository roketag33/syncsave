package e2e

// Verify of story 7.3 with the real Service: a new Daemon given a licence
// key joins the account of the key and gets its Saves back; a preorder key
// on a Device without an account makes an active account without a trial;
// an access link from a Device opens the web account space, where the
// player renames, pairs and removes Devices in English, French and
// Spanish. Synthetic save folders only; simulated monotonic clocks; no
// password, no email address (INV-20).

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/releases"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// startAccountService starts the Service as roketlab runs it for story
// 7.3: /v1, the webhooks of the test provider, and the pages with the web
// account space, sharing one count of unknown licence keys.
func startAccountService(t *testing.T) *service {
	t.Helper()
	_, licenceKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return startAccountServiceWith(t, licenceKey)
}

// startAccountServiceWith is startAccountService signing the licence tokens
// with licenceKey.
func startAccountServiceWith(t *testing.T, licenceKey ed25519.PrivateKey) *service {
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
	releasesDir := t.TempDir()
	licencePub := licenceKey.Public().(ed25519.PublicKey)
	keys := web.NewAttemptLimiter(web.MaxWrongAttemptsPerHour, nil)
	sync, err := api.New(api.Options{Store: st, Blobs: blobs, Catalogs: st, GameBindings: st, LicenceKey: licenceKey,
		Purchases: st, AccountWeb: st, KeyAttempts: keys, Releases: releases.New(releasesDir)})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	pages, err := web.New(web.Options{Store: st, Catalog: cat, Account: &web.Account{Store: st, Blobs: blobs, KeyAttempts: keys}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/", sync)
	mux.Handle(billing.WebhookPath, billing.NewWebhookHandler(billingtest.NewFake(billingtest.Secret), st, nil, nil))
	mux.Handle("/", pages)
	requests := &requestLog{}
	h := requests.wrap(mux)
	s := &service{st: st, pool: pool, blobRoot: root, h: h, srv: httptest.NewServer(h), requests: requests, licencePub: licencePub, releases: releasesDir}
	s.url, s.addr = s.srv.URL, s.srv.Listener.Addr().String()
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// sellKey confirms a paid order of product holding key by a webhook of the
// test provider, attached to no account.
func sellKey(t *testing.T, svc *service, order string, product billing.Product, key string) {
	t.Helper()
	w := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_" + order, OrderID: order, Product: product, LicenceKey: key}
	if status, code := sendWebhook(t, svc, w, billingtest.Secret); status != http.StatusOK {
		t.Fatalf("webhook %s: %d %s", order, status, code)
	}
}

func conversions(t *testing.T, svc *service) int64 {
	t.Helper()
	c, err := svc.st.SalesCounters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c.Conversions
}

// TestE2EKeyBringsTheSavesToANewDevice (E07-REQ-69, E07-REQ-71): A creates
// the account, synchronises and attaches its licence key; B, a new Daemon
// without an account, gives the same key, typed otherwise: it joins the
// account of A and gets the Head of game A.
func TestE2EKeyBringsTheSavesToANewDevice(t *testing.T) {
	ctx := context.Background()
	svc := startAccountService(t)
	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	opsA, _, _ := newDaemonClock(t, appA)
	acc, err := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := opsA.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := itemA(t, res, "eden").VersionID
	if !protocol.ValidVersionID(head) {
		t.Fatalf("first sync of A: %+v", res)
	}
	sellKey(t, svc, "ord_licence", billing.ProductLicence, "SSLK-ABCD-EFGH-2345")
	attached, err := opsA.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: "sslk abcd efgh 2345"})
	if err != nil || attached.Outcome != protocol.KeyAttached || attached.LicenceState != protocol.LicenceActive {
		t.Fatalf("key on A: %+v, %v", attached, err)
	}

	appB := t.TempDir()
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileB, synthtest.TitleA, nil)
	opsB, _, _ := newDaemonClock(t, appB)
	joined, err := opsB.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{
		ServerURL: svc.url, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck, LicenceKey: "SSLK-ABCD-EFGH-2345",
	})
	if err != nil || joined.Outcome != protocol.KeyJoined || joined.PlayerID != acc.PlayerID || joined.LicenceState != protocol.LicenceActive {
		t.Fatalf("key on B: %+v, %v (player of A %s)", joined, err, acc.PlayerID)
	}
	prep, err := opsB.Prepare(ctx, "eden")
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, prep, "eden"); it.VersionID != head || !it.Written {
		t.Errorf("prepare of B: %+v, want %s written", it, head)
	}
	if n := conversions(t, svc); n != 0 {
		t.Errorf("conversions = %d, want 0 (a licence is not a preorder)", n)
	}
	svc.requests.mu.Lock()
	defer svc.requests.mu.Unlock()
	for _, r := range svc.requests.list {
		if strings.Contains(strings.ToUpper(r.path+r.query), "EFGH") {
			t.Errorf("the licence key travelled in an address: %s %s?%s", r.method, r.path, r.query)
		}
	}
}

// TestE2EPreorderKeyMakesAnActiveAccount (E07-REQ-70, E07-REQ-74): a
// Device without an account gives a preorder key attached to no account:
// a new account is created, active, without a trial; the preorder counts
// as converted, once.
func TestE2EPreorderKeyMakesAnActiveAccount(t *testing.T) {
	ctx := context.Background()
	svc := startAccountService(t)
	sellKey(t, svc, "ord_preorder", billing.ProductPreorder, "PRE-0001-ABCD")
	ops, _, _ := newDaemonClock(t, t.TempDir())
	created, err := ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: svc.url, DeviceName: "PC", LicenceKey: "pre0001abcd"})
	if err != nil || created.Outcome != protocol.KeyCreated || created.LicenceState != protocol.LicenceActive {
		t.Fatalf("preorder key: %+v, %v", created, err)
	}
	if got := licenceState(t, svc, created.PlayerID); got != protocol.LicenceActive {
		t.Errorf("licence = %s, want active", got)
	}
	var trial *time.Time
	if err := svc.pool.QueryRow(ctx, `SELECT trial_started_at FROM players WHERE id = $1`, created.PlayerID).Scan(&trial); err != nil {
		t.Fatal(err)
	}
	if trial != nil {
		t.Errorf("trial started at %v, want none", trial)
	}
	again, err := ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: "PRE-0001-ABCD"})
	if err != nil || again.Outcome != protocol.KeyAlreadyAttached {
		t.Errorf("the same key again: %+v, %v", again, err)
	}
	if n := conversions(t, svc); n != 1 {
		t.Errorf("conversions = %d, want 1", n)
	}
}

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

// browser is a browser without script: it keeps its cookies and does not
// follow redirections.
type browser struct {
	t   *testing.T
	svc *service
	c   *http.Client
}

func newBrowser(t *testing.T, svc *service) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, svc: svc, c: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}}
}

func (b *browser) do(method, target string, form url.Values) (int, http.Header, string) {
	b.t.Helper()
	if !strings.HasPrefix(target, "http") {
		target = b.svc.url + target
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		b.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", b.svc.url)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, string(raw)
}

func (b *browser) csrf(page string) string {
	b.t.Helper()
	m := csrfField.FindStringSubmatch(page)
	if m == nil {
		b.t.Fatalf("no anti-forgery field in:\n%s", page)
	}
	return m[1]
}

// open follows the access link of ops in lang and confirms it.
func (b *browser) open(ops *daemon.Ops, lang string) string {
	b.t.Helper()
	link, err := ops.AccountLink(context.Background())
	if err != nil {
		b.t.Fatal(err)
	}
	return b.follow(link.URL, lang)
}

// follow opens the access link at address in lang and confirms it.
func (b *browser) follow(address, lang string) string {
	b.t.Helper()
	if !strings.HasPrefix(address, b.svc.url+"/account/open?t=") {
		b.t.Fatalf("link = %q", address)
	}
	status, h, _ := b.do(http.MethodGet, address, nil)
	if status != http.StatusFound || !strings.HasPrefix(h.Get("Location"), "/en/account/open?t=") {
		b.t.Fatalf("redirect of the link: %d %q", status, h.Get("Location"))
	}
	target := "/" + lang + strings.TrimPrefix(h.Get("Location"), "/en")
	status, _, page := b.do(http.MethodGet, target, nil)
	if status != http.StatusOK {
		b.t.Fatalf("confirmation in %s: %d", lang, status)
	}
	token := strings.TrimPrefix(address, b.svc.url+"/account/open?t=")
	status, h, _ = b.do(http.MethodPost, "/"+lang+"/account/open", url.Values{"csrf": {b.csrf(page)}, "t": {token}})
	if status != http.StatusSeeOther || h.Get("Location") != "/"+lang+"/account" {
		b.t.Fatalf("open in %s: %d %q", lang, status, h.Get("Location"))
	}
	status, _, board := b.do(http.MethodGet, "/"+lang+"/account", nil)
	if status != http.StatusOK {
		b.t.Fatalf("dashboard in %s: %d", lang, status)
	}
	return board
}

// submit posts a form of the dashboard of lang and expects 303.
func (b *browser) submit(lang, path string, form url.Values) {
	b.t.Helper()
	_, _, board := b.do(http.MethodGet, "/"+lang+"/account", nil)
	form.Set("csrf", b.csrf(board))
	status, h, page := b.do(http.MethodPost, "/"+lang+"/account"+path, form)
	if status != http.StatusSeeOther {
		b.t.Fatalf("POST %s in %s: %d %q\n%s", path, lang, status, h.Get("Location"), page)
	}
}

// TestE2EWebAccountSpace (E07-REQ-61 to E07-REQ-67, E07-REQ-77): A opens
// the account space by its access link in English, French and Spanish;
// renames itself in French; approves in Spanish the code B shows, and B
// joins the account; removes B in English: its token is refused.
func TestE2EWebAccountSpace(t *testing.T) {
	ctx := context.Background()
	svc := startAccountService(t)
	appA := t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	opsA, _, _ := newDaemonClock(t, appA)
	acc, err := opsA.CreateAccount(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := opsA.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := itemA(t, res, "eden").VersionID
	titles := map[string]string{"en": "Devices", "fr": "Appareils", "es": "Dispositivos"}
	browsers := map[string]*browser{}
	for lang, title := range titles {
		b := newBrowser(t, svc)
		board := b.open(opsA, lang)
		if !strings.Contains(board, title) || !strings.Contains(board, "PC") {
			t.Errorf("dashboard in %s:\n%s", lang, board)
		}
		browsers[lang] = b
	}

	browsers["fr"].submit("fr", "/devices/"+acc.DeviceID+"/rename", url.Values{"name": {"PC du salon"}})
	if _, _, board := browsers["en"].do(http.MethodGet, "/en/account", nil); !strings.Contains(board, "PC du salon") {
		t.Errorf("after the rename:\n%s", board)
	}

	opsB, _, clockB := newDaemonClock(t, t.TempDir())
	waiting, err := opsB.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck})
	if err != nil {
		t.Fatal(err)
	}
	browsers["es"].submit("es", "/pair", url.Values{"pairing_code": {strings.ToLower(waiting.PairingCode)}})
	clockB.advance(30 * time.Second)
	linked, err := opsB.JoinStatus(ctx)
	if err != nil || linked.State != daemon.JoinLinked || linked.PlayerID != acc.PlayerID {
		t.Fatalf("join of B: %+v, %v", linked, err)
	}

	browsers["en"].submit("en", "/devices/"+linked.DeviceID+"/remove", url.Values{})
	var removed *time.Time
	if err := svc.pool.QueryRow(ctx, `SELECT removed_at FROM devices WHERE id = $1`, linked.DeviceID).Scan(&removed); err != nil || removed == nil {
		t.Errorf("B is not removed: %v, %v", removed, err)
	}
	if _, err := opsB.AccountLink(ctx); err == nil {
		t.Error("the removed Device still gets an access link")
	}
	var sessions int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE player_id = $1 AND type = 'web'`, acc.PlayerID).Scan(&sessions); err != nil || sessions != 3 {
		t.Errorf("web sessions = %d, %v; want 3", sessions, err)
	}

	// Removing A, which made the Versions, keeps them and their archives.
	countVersions := func() int {
		var n int
		if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM versions WHERE player_id = $1`, acc.PlayerID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := countVersions()
	browsers["fr"].submit("fr", "/devices/"+acc.DeviceID+"/remove", url.Values{})
	if after := countVersions(); before == 0 || after != before || !svc.blobExists(t, acc.PlayerID, head) {
		t.Errorf("versions %d then %d; archive of %s kept: %v", before, after, head, svc.blobExists(t, acc.PlayerID, head))
	}
	if _, _, board := browsers["fr"].do(http.MethodGet, "/fr/account", nil); !strings.Contains(board, "· retiré</p>") {
		t.Errorf("the removed PC is not shown as removed:\n%s", board)
	}
	// The other sessions A's access links opened closed with A; the one
	// that removed it stays open.
	if _, _, board := browsers["es"].do(http.MethodGet, "/es/account", nil); strings.Contains(board, `data-account="logout"`) {
		t.Errorf("a session opened by the removed PC is still open:\n%s", board)
	}
}
