package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
)

// fakeRefs is a set of usable purchase references.
type fakeRefs struct {
	mu     sync.Mutex
	usable map[[32]byte]bool
	fail   bool
}

func (f *fakeRefs) PurchaseRefUsable(_ context.Context, digest [32]byte) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return false, errors.New("database down")
	}
	return f.usable[digest], nil
}

// issue returns a new usable reference.
func (f *fakeRefs) issue() string {
	ref, digest := billing.NewReference()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.usable == nil {
		f.usable = map[[32]byte]bool{}
	}
	f.usable[digest] = true
	return ref
}

func (f *fakeRefs) consume(ref string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.usable, billing.HashReference(ref))
}

type buyServer struct {
	*testServer
	refs     *fakeRefs
	provider *billingtest.Fake
}

func newBuyServer(t *testing.T) *buyServer {
	t.Helper()
	refs := &fakeRefs{}
	provider := billingtest.NewFake(billingtest.Secret)
	ts := newTestServer(t, func(o *Options) { o.Billing = &Billing{Provider: provider, Refs: refs} })
	return &buyServer{testServer: ts, refs: refs, provider: provider}
}

// E07-REQ-46: without a payment provider the purchase page does not exist.
func TestBuyAbsentWithoutProvider(t *testing.T) {
	ts := newTestServer(t)
	for _, target := range []string{"/buy", "/buy?ref=x", "/en/buy", "/fr/buy"} {
		if rec := ts.get(target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
	if rec := ts.post("/en/buy/checkout", url.Values{"product": {"licence"}}); rec.Code != http.StatusNotFound {
		t.Errorf("POST checkout = %d, want 404", rec.Code)
	}
	if rec := ts.get("/en"); rec.Code != http.StatusOK {
		t.Errorf("GET /en = %d", rec.Code)
	}
}

func TestNewRefusesIncompleteBilling(t *testing.T) {
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*Billing{{Refs: &fakeRefs{}}, {Provider: billingtest.NewFake("s")}} {
		if _, err := New(Options{Store: newFakeStore(), Catalog: cat, Billing: b}); err == nil {
			t.Errorf("New accepted %+v", b)
		}
	}
}

// The link of a Device lands on /buy: it goes to the page in the language
// of the browser, with its reference.
func TestBuyRootRedirectsKeepingTheReference(t *testing.T) {
	bs := newBuyServer(t)
	req, _ := http.NewRequest(http.MethodGet, "/buy?ref=spr_abc", nil)
	req.Header.Set("Accept-Language", "es-ES,es;q=0.9")
	rec := bs.do(req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/es/buy?ref=spr_abc" {
		t.Errorf("GET /buy = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

var formValue = regexp.MustCompile(` value="[^"]*"`)

// E07-REQ-48, E07-REQ-49, E07-REQ-60: in each language, the licence at 12 €
// and the option at 12 € a year, the same for two visitors, every text from
// the catalogue; the terms and the publisher are marked to be provided.
func TestBuyPage(t *testing.T) {
	bs := newBuyServer(t)
	for _, lang := range i18n.Languages {
		first := bs.get("/" + lang + "/buy?ref=" + bs.refs.issue())
		second := bs.get("/" + lang + "/buy?ref=" + bs.refs.issue())
		if first.Code != http.StatusOK || second.Code != http.StatusOK {
			t.Fatalf("%s: %d, %d", lang, first.Code, second.Code)
		}
		for _, rec := range []string{text(first), text(second)} {
			price := bs.cat.T(lang, "pricing.amount", "amount", "12")
			if n := strings.Count(rec, price); n < 2 {
				t.Errorf("%s: %q shown %d times, want the licence and the option", lang, price, n)
			}
			for _, key := range []string{"buy.title", "buy.licence_title", "buy.hosting_title", "buy.per_year", "buy.once",
				"buy.same_price", "buy.no_card", "buy.saves_kept", "buy.terms_to_provide", "legal.to_provide_publisher", "buy.action"} {
				if !strings.Contains(rec, bs.cat.T(lang, key)) {
					t.Errorf("%s: the page lacks %s", lang, key)
				}
			}
		}
		if n := strings.Count(first.Body.String(), "<form"); n != 2 {
			t.Errorf("%s: %d forms, want one per product", lang, n)
		}
		if csp := first.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "form-action 'self' https:") {
			t.Errorf("%s: CSP %q", lang, csp)
		}
		if first.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: Referrer-Policy %q", lang, first.Header().Get("Referrer-Policy"))
		}
		// The values are drawn at random, and may spell anything.
		lower := strings.ToLower(formValue.ReplaceAllString(first.Body.String(), ""))
		for _, banned := range []string{"<script", "card_number", "cardnumber", "iban", "cvc", "name=\"card"} {
			if strings.Contains(lower, banned) {
				t.Errorf("%s: the page contains %q", lang, banned)
			}
		}
	}
	if rec := bs.get("/de/buy"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /de/buy = %d", rec.Code)
	}
}

// Without a reference the licence is sold unattached; the option asks for
// the link of a linked Device.
func TestBuyPageWithoutReference(t *testing.T) {
	bs := newBuyServer(t)
	rec := bs.get("/fr/buy")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d", rec.Code)
	}
	body := text(rec)
	if n := strings.Count(rec.Body.String(), "<form"); n != 1 {
		t.Errorf("%d forms, want only the licence", n)
	}
	if !strings.Contains(body, bs.cat.T("fr", "buy.needs_device")) {
		t.Error("the option does not say to open the link of a Device")
	}
	if strings.Contains(rec.Body.String(), `name="ref"`) {
		t.Error("a reference field without a reference")
	}
}

// E07-REQ-47: a used, expired or malformed reference answers 410 and offers
// no payment.
func TestBuyRefusesUnusableReference(t *testing.T) {
	bs := newBuyServer(t)
	used := bs.refs.issue()
	bs.refs.consume(used)
	unknown, _ := billing.NewReference()
	for _, ref := range []string{used, unknown, "spr_short", "nope"} {
		rec := bs.get("/en/buy?ref=" + url.QueryEscape(ref))
		if rec.Code != http.StatusGone {
			t.Errorf("ref %q: %d, want 410", ref, rec.Code)
			continue
		}
		if strings.Contains(rec.Body.String(), "<form") {
			t.Errorf("ref %q: the page offers a payment", ref)
		}
		if !strings.Contains(text(rec), bs.cat.T("en", "buy.gone_body")) {
			t.Errorf("ref %q: no explanation", ref)
		}
		post := bs.post("/en/buy/checkout", url.Values{"product": {"licence"}, "ref": {ref}})
		if post.Code != http.StatusGone || post.Header().Get("Location") != "" {
			t.Errorf("checkout with ref %q: %d %q", ref, post.Code, post.Header().Get("Location"))
		}
	}
	if len(bs.provider.Checkouts()) != 0 {
		t.Errorf("payment links asked: %+v", bs.provider.Checkouts())
	}
	bs.refs.fail = true
	if rec := bs.get("/en/buy?ref=" + bs.refs.issue()); rec.Code != http.StatusInternalServerError {
		t.Errorf("database down: %d", rec.Code)
	}
}

// The checkout sends the buyer to the https page of the provider, with the
// reference of the link; the option needs a reference.
func TestCheckout(t *testing.T) {
	bs := newBuyServer(t)
	ref := bs.refs.issue()
	rec := bs.post("/fr/buy/checkout", url.Values{"product": {"hosting"}, "ref": {ref}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("checkout = %d %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, billingtest.FakeCheckoutBase+"hosting") || !strings.Contains(loc, url.QueryEscape(ref)) {
		t.Errorf("Location = %q", loc)
	}
	rec = bs.post("/en/buy/checkout", url.Values{"product": {"licence"}})
	if rec.Code != http.StatusSeeOther {
		t.Errorf("licence without reference = %d", rec.Code)
	}
	got := bs.provider.Checkouts()
	want := []billingtest.Checkout{{Product: billing.ProductHosting, Reference: ref}, {Product: billing.ProductLicence}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("checkouts = %+v, want %+v", got, want)
	}

	if rec := bs.post("/en/buy/checkout", url.Values{"product": {"hosting"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("option without reference = %d", rec.Code)
	}
	for _, product := range []string{"preorder", "", "card"} {
		if rec := bs.post("/en/buy/checkout", url.Values{"product": {product}}); rec.Code != http.StatusBadRequest {
			t.Errorf("product %q = %d", product, rec.Code)
		}
	}
	if len(bs.provider.Checkouts()) != 2 {
		t.Errorf("refused checkouts asked the provider: %+v", bs.provider.Checkouts())
	}

	bs.provider.FailCheckout(true)
	rec = bs.post("/es/buy/checkout", url.Values{"product": {"licence"}, "ref": {ref}})
	if rec.Code != http.StatusBadGateway || !strings.Contains(text(rec), bs.cat.T("es", "buy.provider_error_title")) {
		t.Errorf("provider down = %d", rec.Code)
	}

	if rec := bs.get("/en/buy/checkout?ref=" + ref); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/buy?ref="+ref {
		t.Errorf("GET checkout = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// Each payment link is a call to the API of the provider that anybody may
// trigger: one client address gets a bounded number of them an hour; the
// refusal is translated, carries Retry-After and asks nothing of the
// provider; a refused request (bad product) does not count; another address
// is not affected.
func TestCheckoutIsRateLimited(t *testing.T) {
	refs := &fakeRefs{}
	provider := billingtest.NewFake(billingtest.Secret)
	ts := newTestServer(t, func(o *Options) {
		o.Billing = &Billing{Provider: provider, Refs: refs}
		o.checkoutLimit = 2
	})
	from := func(remote string, form url.Values) *httptest.ResponseRecorder {
		req := newPost("/fr/buy/checkout", form)
		req.RemoteAddr = remote
		return ts.do(req)
	}
	licence := url.Values{"product": {"licence"}}
	if rec := from("198.51.100.7:4000", url.Values{"product": {"card"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad product = %d", rec.Code)
	}
	for i := 0; i < 2; i++ {
		if rec := from("198.51.100.7:4000", licence); rec.Code != http.StatusSeeOther {
			t.Fatalf("checkout %d = %d", i, rec.Code)
		}
	}
	ref := refs.issue()
	rec := from("198.51.100.7:4001", url.Values{"product": {"hosting"}, "ref": {ref}})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third checkout = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" || rec.Header().Get("Location") != "" {
		t.Errorf("Retry-After %q, Location %q", rec.Header().Get("Retry-After"), rec.Header().Get("Location"))
	}
	if !strings.Contains(text(rec), ts.cat.T("fr", "buy.limit_title")) {
		t.Error("the refusal is not explained")
	}
	// The page keeps the reference, so the buyer can try again later.
	if !strings.Contains(rec.Body.String(), `value="`+ref+`"`) {
		t.Error("the refusal loses the reference")
	}
	if n := len(provider.Checkouts()); n != 2 {
		t.Errorf("%d payment links asked, want 2", n)
	}
	if rec := from("203.0.113.9:4000", licence); rec.Code != http.StatusSeeOther {
		t.Errorf("another address = %d", rec.Code)
	}
	if strings.Contains(ts.logs.String(), "198.51.100.7") {
		t.Error("the log holds the client address")
	}
}

// The language links of the purchase page keep its reference.
func TestBuyLanguageLinksKeepTheReference(t *testing.T) {
	bs := newBuyServer(t)
	ref := bs.refs.issue()
	body := bs.get("/en/buy?ref=" + ref).Body.String()
	if !strings.Contains(body, `href="/fr/buy?ref=`+ref+`"`) {
		t.Error("the French link loses the reference")
	}
}
