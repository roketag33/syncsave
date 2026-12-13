package billing_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
)

// E07-REQ-44, E07-REQ-45, E07-REQ-51: the same scenario signed for the test
// provider, Paddle and Polar gives the same normalised events; a wrong
// secret, a stale timestamp or a tampered body is refused.
func TestConformance(t *testing.T) {
	for _, s := range billingtest.Signers() {
		t.Run(s.Name(), func(t *testing.T) { billingtest.RunConformance(t, s) })
	}
}

// E07-REQ-51: the timestamp of a signature is within the tolerance of the
// Service clock, bounds included; a timestamp centuries away, where now.Sub
// saturates, is refused too.
func TestWithinTolerance(t *testing.T) {
	now := billingtest.ConformanceNow
	for _, c := range []struct {
		ts   time.Time
		want bool
	}{
		{now, true},
		{now.Add(billing.SignatureTolerance), true},
		{now.Add(-billing.SignatureTolerance), true},
		{now.Add(billing.SignatureTolerance + time.Nanosecond), false},
		{now.Add(-billing.SignatureTolerance - time.Nanosecond), false},
		{time.Unix(1<<62, 0), false},
		{time.Unix(-(1 << 62), 0), false},
	} {
		if got := billing.WithinTolerance(c.ts, now); got != c.want {
			t.Errorf("WithinTolerance(%v) = %v, want %v", c.ts, got, c.want)
		}
	}
}

func TestNormalizeKey(t *testing.T) {
	for _, in := range []string{"SYNC-AAAA-BBBB", "sync aaaa bbbb", " Sync-aaaa-BBBB\t", "SYNCAAAABBBB"} {
		if got := billing.NormalizeKey(in); got != "SYNCAAAABBBB" {
			t.Errorf("NormalizeKey(%q) = %q", in, got)
		}
	}
	if billing.HashKey("sync-aaaa-bbbb") != billing.HashKey("SYNC AAAA BBBB") {
		t.Error("HashKey differs for the same key written differently")
	}
}

func TestReference(t *testing.T) {
	a, da := billing.NewReference()
	b, _ := billing.NewReference()
	if a == b {
		t.Fatal("two references are equal")
	}
	if !strings.HasPrefix(a, billing.ReferencePrefix) || !billing.WellFormedReference(a) {
		t.Errorf("reference %q is not well formed", a)
	}
	if da != billing.HashReference(a) {
		t.Error("digest of NewReference differs from HashReference")
	}
	for _, bad := range []string{"", "spr_", "spr_short", "xyz_" + a[4:], a + "A", a[:len(a)-1] + "!"} {
		if billing.WellFormedReference(bad) {
			t.Errorf("WellFormedReference(%q) = true", bad)
		}
	}
}

func TestAdaptersNeedTheirSecrets(t *testing.T) {
	full := billing.Config{APIKey: "k", WebhookSecret: "s", Prices: billingtest.Prices}
	for _, cfg := range []billing.Config{
		{WebhookSecret: "s", Prices: billingtest.Prices},
		{APIKey: "k", Prices: billingtest.Prices},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Licence: "l"}},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Hosting: "h"}},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Licence: "x", Hosting: "x"}},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Licence: "l", Preorder: "l", Hosting: "h"}},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Licence: "l", Hosting: "h", PreorderHosted: "h"}},
		{APIKey: "k", WebhookSecret: "s", Prices: billing.Prices{Licence: "l", Preorder: "p", Hosting: "h", PreorderHosted: "p"}},
	} {
		if _, err := billing.NewPaddle(cfg); err == nil {
			t.Errorf("NewPaddle(%+v) accepted", cfg.Prices)
		}
		if _, err := billing.NewPolar(cfg); err == nil {
			t.Errorf("NewPolar(%+v) accepted", cfg.Prices)
		}
	}
	if _, err := billing.NewPaddle(full); err != nil {
		t.Errorf("NewPaddle: %v", err)
	}
	if _, err := billing.NewPolar(full); err != nil {
		t.Errorf("NewPolar: %v", err)
	}
}

// A secret rotation at Paddle sends two h1: either one is enough.
func TestPaddleSecretRotation(t *testing.T) {
	p, err := billingtest.PaddleSigner{}.Provider()
	if err != nil {
		t.Fatal(err)
	}
	w := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_r", OrderID: "ord_r", Product: billing.ProductLicence}
	now := billingtest.ConformanceNow
	good, body := billingtest.PaddleSigner{}.Sign(w, billingtest.Secret, now)
	bad, _ := billingtest.PaddleSigner{}.Sign(w, billingtest.WrongSecret, now)
	_, goodH1, _ := strings.Cut(good.Get(billing.PaddleSignatureHeader), ";")
	h := http.Header{}
	h.Set(billing.PaddleSignatureHeader, bad.Get(billing.PaddleSignatureHeader)+";"+goodH1)
	if _, err := p.ParseWebhook(h, body, now); err != nil {
		t.Errorf("rotation: %v", err)
	}
	h.Set(billing.PaddleSignatureHeader, "")
	if _, err := p.ParseWebhook(h, body, now); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Errorf("no signature: err = %v", err)
	}
}

// Polar takes a Standard Webhooks secret "whsec_<base64>" decoded.
func TestPolarStandardWebhooksSecret(t *testing.T) {
	raw := "raw-test-key-bytes"
	secret := "whsec_" + b64(raw)
	p, err := billing.NewPolar(billing.Config{APIKey: "k", WebhookSecret: secret, Prices: billingtest.Prices})
	if err != nil {
		t.Fatal(err)
	}
	w := billingtest.Webhook{What: billingtest.Other, EventID: "evt_w"}
	h, body := billingtest.PolarSigner{}.Sign(w, raw, billingtest.ConformanceNow)
	if _, err := p.ParseWebhook(h, body, billingtest.ConformanceNow); err != nil {
		t.Errorf("whsec secret: %v", err)
	}
	// Signed with the secret as it is, as the SDKs of Polar do.
	h, body = billingtest.PolarSigner{}.Sign(w, secret, billingtest.ConformanceNow)
	if _, err := p.ParseWebhook(h, body, billingtest.ConformanceNow); err != nil {
		t.Errorf("whsec secret used as it is: %v", err)
	}
}

// capturedRequest is a request the fake API of a provider received.
type capturedRequest struct {
	method, path, auth string
	body               map[string]any
}

func fakeAPI(t *testing.T, answer string, status int) (*httptest.Server, func() []capturedRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []capturedRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		mu.Lock()
		got = append(got, capturedRequest{r.Method, r.URL.Path, r.Header.Get("Authorization"), m})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []capturedRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedRequest(nil), got...)
	}
}

func TestPaddleCheckout(t *testing.T) {
	srv, got := fakeAPI(t, `{"data":{"id":"txn_1","checkout":{"url":"https://pay.example.test/checkout?_ptxn=txn_1"}}}`, http.StatusCreated)
	p, err := billing.NewPaddle(billing.Config{APIKey: billingtest.APIKey, WebhookSecret: "s", Prices: billingtest.Prices, BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	link, err := p.Checkout(context.Background(), billing.CheckoutRequest{Product: billing.ProductLicence, Reference: "spr_ref"})
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if link != "https://pay.example.test/checkout?_ptxn=txn_1" {
		t.Errorf("link = %q", link)
	}
	reqs := got()
	if len(reqs) != 1 || reqs[0].method != http.MethodPost || reqs[0].path != "/transactions" || reqs[0].auth != "Bearer "+billingtest.APIKey {
		t.Fatalf("requests = %+v", reqs)
	}
	custom, _ := reqs[0].body["custom_data"].(map[string]any)
	if custom["purchase_ref"] != "spr_ref" {
		t.Errorf("custom_data = %v", reqs[0].body["custom_data"])
	}
	items, _ := reqs[0].body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["price_id"] != billingtest.Prices.Licence {
		t.Errorf("items = %v", reqs[0].body["items"])
	}
	for k := range reqs[0].body {
		if k != "items" && k != "custom_data" {
			t.Errorf("unexpected field %q sent to Paddle", k)
		}
	}
}

func TestPolarCheckout(t *testing.T) {
	srv, got := fakeAPI(t, `{"id":"co_1","url":"https://buy.example.test/co_1"}`, http.StatusCreated)
	p, err := billing.NewPolar(billing.Config{APIKey: billingtest.APIKey, WebhookSecret: "s", Prices: billingtest.Prices, BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	link, err := p.Checkout(context.Background(), billing.CheckoutRequest{Product: billing.ProductHosting, Reference: "spr_ref"})
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if link != "https://buy.example.test/co_1" {
		t.Errorf("link = %q", link)
	}
	reqs := got()
	if len(reqs) != 1 || reqs[0].path != "/v1/checkouts/" || reqs[0].auth != "Bearer "+billingtest.APIKey {
		t.Fatalf("requests = %+v", reqs)
	}
	meta, _ := reqs[0].body["metadata"].(map[string]any)
	if meta["purchase_ref"] != "spr_ref" {
		t.Errorf("metadata = %v", reqs[0].body["metadata"])
	}
	products, _ := reqs[0].body["products"].([]any)
	if len(products) != 1 || products[0] != billingtest.Prices.Hosting {
		t.Errorf("products = %v", reqs[0].body["products"])
	}
	for _, k := range []string{"success_url", "embed_origin", "locale"} {
		if _, ok := reqs[0].body[k]; ok {
			t.Errorf("%s sent without a value", k)
		}
	}
}

// E01-REQ-19: the session of a preorder carries the product of its
// formula, the formula and the price seen in its metadata, the success
// address, the embedding origin and the locale; the reference of the
// request wins over a purchase_ref of the metadata.
func TestPolarPreorderCheckout(t *testing.T) {
	srv, got := fakeAPI(t, `{"id":"co_2","url":"https://buy.example.test/co_2"}`, http.StatusCreated)
	p, err := billing.NewPolar(billing.Config{APIKey: billingtest.APIKey, WebhookSecret: "s", Prices: billingtest.Prices, BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	link, err := p.Checkout(context.Background(), billing.CheckoutRequest{
		Product: billing.FormulaHosted.PreorderProduct(),
		Metadata: map[string]string{
			billing.MetadataPreorderFormula: "hosted", billing.MetadataPreorderPriceEUR: "21", billing.MetadataPurchaseRef: "spr_meta",
		},
		Reference:   "spr_ref",
		SuccessURL:  "https://pages.example.test/fr/preorder/confirmed?checkout_id={CHECKOUT_ID}",
		EmbedOrigin: "https://pages.example.test",
		Locale:      "fr",
	})
	if err != nil || link != "https://buy.example.test/co_2" {
		t.Fatalf("Checkout = %q, %v", link, err)
	}
	reqs := got()
	if len(reqs) != 1 {
		t.Fatalf("requests = %+v", reqs)
	}
	body := reqs[0].body
	products, _ := body["products"].([]any)
	if len(products) != 1 || products[0] != billingtest.Prices.PreorderHosted {
		t.Errorf("products = %v", body["products"])
	}
	meta, _ := body["metadata"].(map[string]any)
	want := map[string]any{"preorder_formula": "hosted", "preorder_price_eur": "21", "purchase_ref": "spr_ref"}
	if len(meta) != len(want) {
		t.Errorf("metadata = %v, want %v", meta, want)
	}
	for k, v := range want {
		if meta[k] != v {
			t.Errorf("metadata[%s] = %v, want %v", k, meta[k], v)
		}
	}
	for k, v := range map[string]string{
		"success_url":  "https://pages.example.test/fr/preorder/confirmed?checkout_id={CHECKOUT_ID}",
		"embed_origin": "https://pages.example.test",
		"locale":       "fr",
	} {
		if body[k] != v {
			t.Errorf("%s = %v, want %q", k, body[k], v)
		}
	}
}

// Paddle, the fallback without an embedded checkout, puts the metadata in
// custom_data and sends nothing else.
func TestPaddlePreorderCheckout(t *testing.T) {
	srv, got := fakeAPI(t, `{"data":{"id":"txn_2","checkout":{"url":"https://pay.example.test/checkout?_ptxn=txn_2"}}}`, http.StatusCreated)
	p, err := billing.NewPaddle(billing.Config{APIKey: billingtest.APIKey, WebhookSecret: "s", Prices: billingtest.Prices, BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Checkout(context.Background(), billing.CheckoutRequest{
		Product:     billing.FormulaLicence.PreorderProduct(),
		Metadata:    map[string]string{billing.MetadataPreorderFormula: "licence", billing.MetadataPreorderPriceEUR: "9"},
		SuccessURL:  "https://pages.example.test/en/preorder/confirmed",
		EmbedOrigin: "https://pages.example.test",
		Locale:      "en",
	}); err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	reqs := got()
	if len(reqs) != 1 {
		t.Fatalf("requests = %+v", reqs)
	}
	custom, _ := reqs[0].body["custom_data"].(map[string]any)
	if len(custom) != 2 || custom["preorder_formula"] != "licence" || custom["preorder_price_eur"] != "9" {
		t.Errorf("custom_data = %v", reqs[0].body["custom_data"])
	}
	items, _ := reqs[0].body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["price_id"] != billingtest.Prices.Preorder {
		t.Errorf("items = %v", reqs[0].body["items"])
	}
	for k := range reqs[0].body {
		if k != "items" && k != "custom_data" {
			t.Errorf("unexpected field %q sent to Paddle", k)
		}
	}
}

// E01-REQ-21: the price seen is a whole number of euros from 1 to the
// bound, as a string or a JSON number, and counts only for its formula.
func TestPreorderPriceCents(t *testing.T) {
	meta := func(formula string, price any) map[string]any {
		return map[string]any{billing.MetadataPreorderFormula: formula, billing.MetadataPreorderPriceEUR: price}
	}
	for _, c := range []struct {
		formula billing.Formula
		meta    map[string]any
		want    int
	}{
		{billing.FormulaHosted, meta("hosted", "21"), 2100},
		{billing.FormulaLicence, meta("licence", "9"), 900},
		{billing.FormulaLicence, meta("licence", float64(9)), 900},
		{billing.FormulaLicence, meta("licence", "10000"), 1000000},
		{billing.FormulaLicence, meta("hosted", "9"), 0},
		{billing.FormulaLicence, meta("", "9"), 0},
		{billing.FormulaLicence, meta("licence", "0"), 0},
		{billing.FormulaLicence, meta("licence", "-9"), 0},
		{billing.FormulaLicence, meta("licence", "10001"), 0},
		{billing.FormulaLicence, meta("licence", "9.5"), 0},
		{billing.FormulaLicence, meta("licence", float64(9.5)), 0},
		{billing.FormulaLicence, meta("licence", float64(1e30)), 0},
		{billing.FormulaLicence, meta("licence", " 9"), 0},
		{billing.FormulaLicence, meta("licence", true), 0},
		{billing.FormulaLicence, map[string]any{billing.MetadataPreorderFormula: "licence"}, 0},
		{billing.FormulaLicence, nil, 0},
		{"", meta("", "9"), 0},
	} {
		if got := billing.PreorderPriceCents(c.formula, c.meta); got != c.want {
			t.Errorf("PreorderPriceCents(%q, %v) = %d, want %d", c.formula, c.meta, got, c.want)
		}
	}
}

// The id of each preorder gives the product recorded and its formula.
func TestPricesProduct(t *testing.T) {
	p := billingtest.Prices
	for _, c := range []struct {
		id      string
		product billing.Product
		formula billing.Formula
		ok      bool
	}{
		{p.Licence, billing.ProductLicence, "", true},
		{p.Hosting, billing.ProductHosting, "", true},
		{p.Preorder, billing.ProductPreorder, billing.FormulaLicence, true},
		{p.PreorderHosted, billing.ProductPreorder, billing.FormulaHosted, true},
		{"", "", "", false},
		{"pri_unknown", "", "", false},
	} {
		product, formula, ok := p.Product(c.id)
		if product != c.product || formula != c.formula || ok != c.ok {
			t.Errorf("Product(%q) = %q, %q, %v", c.id, product, formula, ok)
		}
	}
	if !p.Preorders() || (billing.Prices{Licence: "l", Hosting: "h", Preorder: "p"}).Preorders() {
		t.Error("Preorders must need both preorder ids")
	}
	if billing.ProductPreorderHosted.Valid() {
		t.Error("the preorder with hosting is only sold, never recorded")
	}
}

// A provider that answers an error, no link or a link that is not https
// gives no payment link; the error never quotes the API key.
func TestCheckoutFailures(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer string
		status int
	}{
		{"error status", `{"error":"bad"}`, http.StatusBadRequest},
		{"not JSON", `nope`, http.StatusOK},
		{"no link", `{"data":{"checkout":{"url":""}},"url":""}`, http.StatusOK},
		{"http link", `{"data":{"checkout":{"url":"http://pay.example.test/x"}},"url":"http://pay.example.test/x"}`, http.StatusOK},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeAPI(t, c.answer, c.status)
			cfg := billing.Config{APIKey: billingtest.APIKey, WebhookSecret: "s", Prices: billingtest.Prices, BaseURL: srv.URL, HTTPClient: srv.Client()}
			pa, _ := billing.NewPaddle(cfg)
			po, _ := billing.NewPolar(cfg)
			for _, p := range []billing.Provider{pa, po} {
				_, err := p.Checkout(context.Background(), billing.CheckoutRequest{Product: billing.ProductLicence})
				if err == nil {
					t.Errorf("%s: no error", p.Name())
					continue
				}
				if strings.Contains(err.Error(), billingtest.APIKey) {
					t.Errorf("%s: the error quotes the API key", p.Name())
				}
			}
		})
	}
}

// memStore is an EventStore in memory.
type memStore struct {
	mu     sync.Mutex
	seen   map[string]bool
	events []billing.Event
	fail   bool
}

func (m *memStore) ApplyBillingEvent(_ context.Context, provider string, ev billing.Event) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return false, errors.New("database down")
	}
	if m.seen == nil {
		m.seen = map[string]bool{}
	}
	if m.seen[provider+"/"+ev.ID] {
		return true, nil
	}
	m.seen[provider+"/"+ev.ID] = true
	m.events = append(m.events, ev)
	return false, nil
}

func post(t *testing.T, h http.Handler, header http.Header, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, billing.WebhookPath, strings.NewReader(string(body)))
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p protocol.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem: %v (%s)", err, rec.Body.String())
	}
	return p.Code
}

// E07-REQ-51, E07-REQ-52: a wrong signature is refused without any write;
// a valid webhook is applied once, a replay answers 200 too; a database
// error answers 500 so that the provider tries again.
func TestWebhookHandler(t *testing.T) {
	now := billingtest.ConformanceNow
	clock := func() time.Time { return now }
	for _, s := range billingtest.Signers() {
		t.Run(s.Name(), func(t *testing.T) {
			p, err := s.Provider()
			if err != nil {
				t.Fatal(err)
			}
			st := &memStore{}
			h := billing.NewWebhookHandler(p, st, clock, nil)
			w := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_h", OrderID: "ord_h", Product: billing.ProductLicence, LicenceKey: "K-1"}

			hdr, body := s.Sign(w, billingtest.WrongSecret, now)
			rec := post(t, h, hdr, body)
			if rec.Code != http.StatusBadRequest || problemCode(t, rec) != protocol.CodeWebhookSignatureInvalid {
				t.Fatalf("wrong secret: %d %s", rec.Code, rec.Body.String())
			}
			if len(st.events) != 0 {
				t.Fatalf("wrong secret wrote %v", st.events)
			}

			hdr, body = s.Sign(w, billingtest.Secret, now)
			for i := 0; i < 2; i++ {
				if rec := post(t, h, hdr, body); rec.Code != http.StatusOK {
					t.Fatalf("delivery %d: %d %s", i+1, rec.Code, rec.Body.String())
				}
			}
			if len(st.events) != 1 || st.events[0].OrderID != "ord_h" {
				t.Errorf("events = %+v, want one", st.events)
			}

			st.fail = true
			w.EventID = "evt_h2"
			hdr, body = s.Sign(w, billingtest.Secret, now)
			if rec := post(t, h, hdr, body); rec.Code != http.StatusInternalServerError {
				t.Errorf("database down: %d", rec.Code)
			}
		})
	}
}

func TestWebhookHandlerLimits(t *testing.T) {
	p := billingtest.NewFake(billingtest.Secret)
	h := billing.NewWebhookHandler(p, &memStore{}, nil, nil)
	req := httptest.NewRequest(http.MethodGet, billing.WebhookPath, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost {
		t.Errorf("GET: %d %q", rec.Code, rec.Header().Get("Allow"))
	}
	big := strings.Repeat("a", billing.MaxWebhookBytes+1)
	rec = post(t, h, http.Header{}, []byte(big))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d", rec.Code)
	}
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// A paid order whose product the configuration does not know answers 500
// and records nothing: the provider tries again once the ids are fixed, and
// the purchase is never lost.
func TestWebhookUnknownProductIsRetried(t *testing.T) {
	now := billingtest.ConformanceNow
	st := &memStore{}
	h := billing.NewWebhookHandler(billingtest.NewFake(billingtest.Secret), st, func() time.Time { return now }, nil)
	w := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_u", OrderID: "ord_u", Product: "unknown"}
	hdr, body := billingtest.FakeSigner{}.Sign(w, billingtest.Secret, now)
	if rec := post(t, h, hdr, body); rec.Code != http.StatusInternalServerError {
		t.Errorf("unknown product: %d", rec.Code)
	}
	if len(st.events) != 0 || len(st.seen) != 0 {
		t.Errorf("unknown product recorded: %+v", st.events)
	}
}

// The list price of an order is compared with the price the buyer saw only
// when both are known; a price in another currency is a mismatch too.
func TestPriceMismatch(t *testing.T) {
	paid := func(seen int, list int64, currency string) billing.Event {
		ev := billing.Event{Kind: billing.KindPaid, PriceCents: seen}
		ev.SetList(list, currency)
		return ev
	}
	for name, c := range map[string]struct {
		ev   billing.Event
		want bool
	}{
		"same price":              {paid(900, 900, "EUR"), false},
		"other price":             {paid(900, 1900, "eur"), true},
		"other currency":          {paid(900, 900, "usd"), true},
		"price seen unknown":      {paid(0, 1900, "eur"), false},
		"list price unknown":      {paid(900, 0, ""), false},
		"negative list price":     {paid(900, -5, "eur"), false},
		"list price out of bound": {paid(900, billing.MaxPreorderPriceEUR*100+1, "eur"), false},
		"malformed currency":      {paid(900, 1900, "e1r"), false},
		"refund":                  {billing.Event{Kind: billing.KindRefund, PriceCents: 900, ListCents: 1900, Currency: "eur"}, false},
	} {
		if got := c.ev.PriceMismatch(); got != c.want {
			t.Errorf("%s: PriceMismatch = %v, want %v (%+v)", name, got, c.want, c.ev)
		}
	}
}

// A preorder paid at a list price other than the one shown is still
// recorded (the buyer paid), and the log says so, with both amounts.
func TestWebhookLogsPriceMismatch(t *testing.T) {
	now := billingtest.ConformanceNow
	for _, s := range billingtest.Signers() {
		t.Run(s.Name(), func(t *testing.T) {
			p, err := s.Provider()
			if err != nil {
				t.Fatal(err)
			}
			var logs strings.Builder
			st := &memStore{}
			h := billing.NewWebhookHandler(p, st, func() time.Time { return now }, slog.New(slog.NewJSONHandler(&logs, nil)))
			same := billingtest.Webhook{What: billingtest.Paid, EventID: "evt_s", OrderID: "ord_s", Product: billing.ProductPreorder,
				Formula: billing.FormulaLicence, PriceEUR: 9, ListCents: 900, Currency: "EUR"}
			hdr, body := s.Sign(same, billingtest.Secret, now)
			if rec := post(t, h, hdr, body); rec.Code != http.StatusOK {
				t.Fatalf("same price: %d %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(logs.String(), "price shown") {
				t.Errorf("same price logged a mismatch: %s", logs.String())
			}
			drift := same
			drift.EventID, drift.OrderID, drift.ListCents = "evt_d", "ord_d", 1900
			hdr, body = s.Sign(drift, billingtest.Secret, now)
			if rec := post(t, h, hdr, body); rec.Code != http.StatusOK {
				t.Fatalf("other price: %d %s", rec.Code, rec.Body.String())
			}
			out := logs.String()
			if !strings.Contains(out, "price shown") || !strings.Contains(out, `"price_shown_cents":900`) || !strings.Contains(out, `"list_cents":1900`) {
				t.Errorf("other price not logged: %s", out)
			}
			if len(st.events) != 2 || !st.events[1].PriceMismatch() {
				t.Errorf("events = %+v, want both recorded", st.events)
			}
		})
	}
}

// Polar (Standard Webhooks) may send several space-separated signatures:
// one valid v1 among them is enough; a valid signature under another
// version, or without the webhook-id, is refused.
func TestPolarSignatureList(t *testing.T) {
	now := billingtest.ConformanceNow
	p, err := billingtest.PolarSigner{}.Provider()
	if err != nil {
		t.Fatal(err)
	}
	w := billingtest.Webhook{What: billingtest.Other, EventID: "evt_list"}
	good, body := billingtest.PolarSigner{}.Sign(w, billingtest.Secret, now)
	bad, _ := billingtest.PolarSigner{}.Sign(w, billingtest.WrongSecret, now)
	sig := good.Get(billing.WebhookSignatureHeader)

	h := good.Clone()
	h.Set(billing.WebhookSignatureHeader, bad.Get(billing.WebhookSignatureHeader)+" "+sig)
	if _, err := p.ParseWebhook(h, body, now); err != nil {
		t.Errorf("one valid signature among two: %v", err)
	}
	h.Set(billing.WebhookSignatureHeader, "v2,"+strings.TrimPrefix(sig, "v1,"))
	if _, err := p.ParseWebhook(h, body, now); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Errorf("v2 signature: err = %v", err)
	}
	h = good.Clone()
	h.Del(billing.WebhookIDHeader)
	if _, err := p.ParseWebhook(h, body, now); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Errorf("no webhook-id: err = %v", err)
	}
	h = good.Clone()
	h.Set(billing.WebhookIDHeader, "evt_other")
	if _, err := p.ParseWebhook(h, body, now); !errors.Is(err, billing.ErrInvalidSignature) {
		t.Errorf("another webhook-id: err = %v", err)
	}
}
