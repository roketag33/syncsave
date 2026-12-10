package e2e

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// startBillingService starts the Service with the test provider: /v1 with
// the purchases, and the webhooks of the provider on POST
// /webhooks/billing, signed by billingtest.Secret.
func startBillingService(t *testing.T) *service {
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
	sync, err := api.New(api.Options{Store: st, Blobs: blobs, LicenceKey: licenceKey, Purchases: st})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/", sync)
	mux.Handle(billing.WebhookPath, billing.NewWebhookHandler(billingtest.NewFake(billingtest.Secret), st, nil, nil))
	requests := &requestLog{}
	h := requests.wrap(mux)
	s := &service{st: st, pool: pool, blobRoot: root, h: h, srv: httptest.NewServer(h), requests: requests, licencePub: licencePub}
	s.url, s.addr = s.srv.URL, s.srv.Listener.Addr().String()
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// sendWebhook signs w for the test provider with secret and posts it to the
// Service; it returns the status and the problem code.
func sendWebhook(t *testing.T, svc *service, w billingtest.Webhook, secret string) (int, string) {
	t.Helper()
	header, body := billingtest.FakeSigner{}.Sign(w, secret, time.Now())
	req, err := http.NewRequest(http.MethodPost, svc.url+billing.WebhookPath, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var p protocol.Problem
	_ = json.NewDecoder(resp.Body).Decode(&p)
	return resp.StatusCode, p.Code
}

func licenceState(t *testing.T, svc *service, player string) string {
	t.Helper()
	var state string
	if err := svc.pool.QueryRow(context.Background(), `SELECT licence_state FROM players WHERE id = $1`, player).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

// Verify of the ticket (E07-REQ-47, E07-REQ-51 to E07-REQ-53, E07-REQ-57,
// E07-REQ-59, INV-15): syncsave licence buy gives a link; the trial ends
// and the upload is suspended; a webhook with a wrong signature is refused;
// the test provider confirms the purchase with the reference of the link;
// the licence becomes active and the Daemon uploads again; a replay counts
// once; a refund suspends the upload, and the Saves stay.
func TestE2EPurchaseActivatesThenRefundSuspends(t *testing.T) {
	svc := startBillingService(t)
	ctx := context.Background()
	token, player := svc.enroll(t, "", "PC")
	app := t.TempDir()
	synthtest.EdenAndLichii(t, app)
	dev, dir := licensedDaemon(t, svc, app, token, &wall{})
	if _, err := dev.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	link, err := dev.PurchaseLink(ctx)
	if err != nil {
		t.Fatalf("PurchaseLink: %v", err)
	}
	u, err := url.Parse(link.URL)
	if err != nil || !strings.HasPrefix(link.URL, svc.url+"/buy?ref=") {
		t.Fatalf("link = %q", link.URL)
	}
	ref := u.Query().Get("ref")
	if !billing.WellFormedReference(ref) || strings.Contains(ref, player) {
		t.Fatalf("reference %q", ref)
	}
	if exp, err := time.Parse(time.RFC3339, link.ExpiresAt); err != nil || exp.Before(time.Now().Add(23*time.Hour)) {
		t.Errorf("expires_at = %q", link.ExpiresAt)
	}

	if _, err := svc.pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '15 days' WHERE id = $1`, player); err != nil {
		t.Fatal(err)
	}
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress after the trial"})
	res, err := dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pending := itemA(t, res, "eden")
	if pending.State != daemon.StateLocalChanges || pending.Cause != protocol.CodeLicenceTrialEnded {
		t.Fatalf("after the trial: %+v", pending)
	}

	purchase := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_buy", OrderID: "ord_buy", Product: billing.ProductLicence, Reference: ref, LicenceKey: "SYNC-TEST-0001"}
	if code, p := sendWebhook(t, svc, purchase, billingtest.WrongSecret); code != http.StatusBadRequest || p != protocol.CodeWebhookSignatureInvalid {
		t.Fatalf("wrong signature: %d %s", code, p)
	}
	if s := licenceState(t, svc, player); s != protocol.LicenceTrialEnded {
		t.Fatalf("a refused webhook changed the licence to %s", s)
	}
	for i := 0; i < 2; i++ {
		if code, p := sendWebhook(t, svc, purchase, billingtest.Secret); code != http.StatusOK {
			t.Fatalf("delivery %d: %d %s", i+1, code, p)
		}
	}
	if s := licenceState(t, svc, player); s != protocol.LicenceActive {
		t.Fatalf("licence after the purchase = %s", s)
	}
	if c, err := svc.st.SalesCounters(ctx); err != nil || c.Licences != 1 {
		t.Errorf("counters after a replay = %+v, %v", c, err)
	}
	if ok, err := svc.st.PurchaseRefUsable(ctx, billing.HashReference(ref)); err != nil || ok {
		t.Errorf("the reference is still usable (%v, %v)", ok, err)
	}

	res, err = dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	eden := itemA(t, res, "eden")
	if eden.State != daemon.StateUpToDate || eden.VersionID != pending.VersionID {
		t.Errorf("after the purchase: %+v, want %s up to date", eden, pending.VersionID)
	}
	if !svc.blobExists(t, player, pending.VersionID) {
		t.Error("the Version did not reach the Service after the purchase")
	}
	if c := heldClaims(t, svc, dir); c.LicenceState != protocol.LicenceActive || c.Rights.UploadUntil == nil {
		t.Errorf("token after the purchase: %+v", c)
	}

	refund := billingtest.Webhook{What: billingtest.Refund, EventID: "evt_refund", OrderID: "ord_buy"}
	if code, p := sendWebhook(t, svc, refund, billingtest.Secret); code != http.StatusOK {
		t.Fatalf("refund: %d %s", code, p)
	}
	synthtest.SwitchSave(t, app, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress after the refund"})
	res, err = dev.Sync(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if it := itemA(t, res, "eden"); it.State != daemon.StateLocalChanges || it.Cause != protocol.CodeLicenceRefunded {
		t.Errorf("after the refund: %+v", it)
	}
	saves, err := dev.Saves(ctx)
	if err != nil || len(saves.Saves) != 2 {
		t.Errorf("saves after the refund: %+v, %v", saves, err)
	}
	if c, err := svc.st.SalesCounters(ctx); err != nil || c != (store.SalesCounters{Licences: 1, Refunds: 1}) {
		t.Errorf("counters = %+v, %v", c, err)
	}
}
