package web

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/billing/billingtest"
	"github.com/roketag33/syncsave/web/landing"
)

// namedProvider is the test provider under the name of a real one, so that
// the pages behave as with Polar or Paddle.
type namedProvider struct {
	*billingtest.Fake
	name string
}

func (p namedProvider) Name() string { return p.name }

type preorderServer struct {
	*testServer
	provider *billingtest.Fake
}

// newPreorderServer serves the pages with the preorders open, the provider
// named name.
func newPreorderServer(t *testing.T, name string, configure ...func(*Options)) *preorderServer {
	t.Helper()
	fake := billingtest.NewFake(billingtest.Secret)
	opts := append([]func(*Options){func(o *Options) {
		o.PublicURL = "https://syncsave.example"
		o.Billing = &Billing{Provider: namedProvider{fake, name}, Refs: &fakeRefs{}, Preorders: true}
	}}, configure...)
	return &preorderServer{testServer: newTestServer(t, opts...), provider: fake}
}

// Without a provider, or with a provider whose preorder ids are not both
// set, the page offers no preorder and its routes do not exist.
func TestPreorderAbsentWhenClosed(t *testing.T) {
	closed := map[string]*testServer{
		"no provider": newTestServer(t),
		"no preorder ids": newTestServer(t, func(o *Options) {
			o.Billing = &Billing{Provider: billingtest.NewFake(billingtest.Secret), Refs: &fakeRefs{}}
		}),
	}
	for name, ts := range closed {
		for _, target := range []string{"/en/preorder", "/fr/preorder?formula=hosted", "/fr/preorder/confirmed", "/fr/preorder/checkout"} {
			if rec := ts.get(target); rec.Code != http.StatusNotFound {
				t.Errorf("%s: GET %s = %d, want 404", name, target, rec.Code)
			}
		}
		if rec := ts.post("/fr/preorder/checkout", url.Values{"formula": {"licence"}}); rec.Code != http.StatusNotFound {
			t.Errorf("%s: POST checkout = %d, want 404", name, rec.Code)
		}
		body := ts.get("/fr").Body.String()
		if strings.Contains(body, "/preorder") || strings.Contains(body, ts.cat.T("fr", "preorder.cta")) {
			t.Errorf("%s: the page offers a preorder", name)
		}
	}
}

// E01-REQ-18: the hero and each formula of the Pricing section lead to
// ECR-04, the choice and the summary of the formula; both cards keep the
// same component; the home page loads no script, even with Polar
// (E01-REQ-17).
func TestLandingOffersThePreorder(t *testing.T) {
	ps := newPreorderServer(t, "polar")
	for _, lang := range i18n.Languages {
		rec := ps.get("/" + lang + "?c=test")
		body := rec.Body.String()
		hero := section(t, body, "hero")
		if !strings.Contains(hero, `href="/`+lang+`/preorder?c=test"`) || !strings.Contains(html2text(hero), ps.cat.T(lang, "preorder.cta")) {
			t.Errorf("%s: the hero does not lead to the choice: %s", lang, hero)
		}
		pricing := section(t, body, "pricing")
		for _, plan := range []string{"licence", "hosted"} {
			if !strings.Contains(pricing, `href="/`+lang+`/preorder?c=test&amp;formula=`+plan+`"`) {
				t.Errorf("%s: the %s card does not lead to its summary", lang, plan)
			}
		}
		cards := priceCardPattern.FindAllStringSubmatch(pricing, -1)
		if len(cards) != 2 {
			t.Fatalf("%s: %d price cards", lang, len(cards))
		}
		classes := func(fragment string) []string {
			var out []string
			for _, m := range classAttrPattern.FindAllStringSubmatch(fragment, -1) {
				out = append(out, strings.Fields(m[1])...)
			}
			slices.Sort(out)
			return slices.Compact(out)
		}
		if a, b := classes(cards[0][2]), classes(cards[1][2]); !slices.Equal(a, b) {
			t.Errorf("%s: the cards differ once the preorder is open: %v and %v", lang, a, b)
		}
		if strings.Contains(strings.ToLower(body), "<script") {
			t.Errorf("%s: the home page loads a script", lang)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); csp != contentSecurityPolicy {
			t.Errorf("%s: home CSP %q", lang, csp)
		}
	}
}

// E01-REQ-64: without a formula, ECR-04 shows the two formulas at the
// configured amounts, same component, each leading to its summary; an
// unknown formula shows the choice too.
func TestPreorderChoice(t *testing.T) {
	ps := newPreorderServer(t, "polar", func(o *Options) {
		o.Pricing = &Pricing{LicencePreorder: 10, LicenceLaunch: 13, HostedPreorder: 25, HostedLaunch: 28, HostedYearly: 12}
	})
	for _, lang := range i18n.Languages {
		for _, target := range []string{"/" + lang + "/preorder", "/" + lang + "/preorder?formula=lifetime"} {
			rec := ps.get(target)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d", target, rec.Code)
			}
			page := text(rec)
			for _, want := range []string{
				ps.cat.T(lang, "preorder.choose_title"),
				ps.cat.T(lang, "pricing.licence_title"), ps.cat.T(lang, "pricing.hosted_title"),
				ps.cat.T(lang, "pricing.amount", "amount", "10"), ps.cat.T(lang, "pricing.amount", "amount", "25"),
			} {
				if !strings.Contains(page, want) {
					t.Errorf("GET %s lacks %q", target, want)
				}
			}
			body := rec.Body.String()
			for _, f := range []string{"licence", "hosted"} {
				if !strings.Contains(body, `href="/`+lang+`/preorder?formula=`+f+`"`) {
					t.Errorf("GET %s: no link to the summary of %s", target, f)
				}
			}
			if strings.Contains(body, "<form") || strings.Contains(strings.ToLower(body), "<script") {
				t.Errorf("GET %s: the choice holds a form or a script", target)
			}
			if strings.Contains(body, "button-primary") {
				t.Errorf("GET %s: a formula is put forward", target)
			}
		}
	}
	if len(ps.provider.Checkouts()) != 0 {
		t.Error("the choice asked the provider")
	}
}

// E01-REQ-65, E01-REQ-19, E01-REQ-20: the summary shows the formula, its
// price, the delivery and the refund until delivery in the language of the
// page, and a form with the formula alone; with Polar it loads the pinned
// script of Polar and the local script, under a policy that allows them;
// no card field.
func TestPreorderSummary(t *testing.T) {
	ps := newPreorderServer(t, "polar")
	for _, lang := range i18n.Languages {
		rec := ps.get("/" + lang + "/preorder?formula=hosted")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", lang, rec.Code)
		}
		page := text(rec)
		for _, key := range []string{
			"preorder.summary_title", "pricing.hosted_title", "preorder.hosted_gets", "preorder.delivery_title",
			"preorder.delivery_body", "preorder.refund_body", "preorder.pay", "preorder.no_card", "preorder.waitlist_kept",
		} {
			if !strings.Contains(page, ps.cat.T(lang, key)) {
				t.Errorf("%s: the summary lacks %s", lang, key)
			}
		}
		if !strings.Contains(page, ps.cat.T(lang, "pricing.amount", "amount", "21")) {
			t.Errorf("%s: the summary lacks the price of 21 €", lang)
		}
		body := rec.Body.String()
		if strings.Count(body, "<form") != 1 || !strings.Contains(body, `action="/`+lang+`/preorder/checkout"`) ||
			!strings.Contains(body, `name="formula" value="hosted"`) {
			t.Errorf("%s: summary form: %s", lang, body)
		}
		if strings.Contains(body, "preorder_price") || strings.Contains(body, `name="price`) {
			t.Errorf("%s: the form carries a price", lang)
		}
		if !strings.Contains(body, `<script src="/static/`+PolarEmbedScriptFile+`?v=`) ||
			!strings.Contains(body, `<script src="/static/preorder.js?v=`) {
			t.Errorf("%s: the summary does not load the checkout of Polar", lang)
		}
		if strings.Contains(body, "jsdelivr") || strings.Contains(body, `src="https:`) || strings.Contains(body, `src="//`) {
			t.Errorf("%s: the summary loads a script from another origin", lang)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		for _, want := range []string{"script-src 'self';", "frame-src https://polar.sh https://*.polar.sh", "form-action 'self' https:", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: CSP %q lacks %q", lang, csp, want)
			}
		}
		if strings.Contains(csp, "jsdelivr") {
			t.Errorf("%s: CSP %q still allows jsDelivr", lang, csp)
		}
		if rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: Referrer-Policy %q", lang, rec.Header().Get("Referrer-Policy"))
		}
		lower := strings.ToLower(body)
		for _, banned := range []string{"card_number", "cardnumber", "iban", "cvc", `name="card`, `autocomplete="cc-`} {
			if strings.Contains(lower, banned) {
				t.Errorf("%s: the summary contains %q", lang, banned)
			}
		}
		if !strings.Contains(body, `href="/fr/preorder?formula=hosted"`) {
			t.Errorf("%s: the language links lose the formula", lang)
		}
	}
	licence := text(ps.get("/en/preorder?formula=licence"))
	if !strings.Contains(licence, ps.cat.T("en", "preorder.licence_gets")) || !strings.Contains(licence, "€9") {
		t.Errorf("licence summary: %s", licence)
	}
	if len(ps.provider.Checkouts()) != 0 {
		t.Error("the summary asked the provider")
	}
}

// Paddle, the fallback, has no embedded checkout: its summary loads no
// script and keeps the policy of the purchase page (redirection).
func TestPreorderSummaryWithoutPolar(t *testing.T) {
	ps := newPreorderServer(t, "paddle")
	rec := ps.get("/fr/preorder?formula=licence")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d", rec.Code)
	}
	if strings.Contains(strings.ToLower(rec.Body.String()), "<script") {
		t.Error("the summary loads a script without Polar")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != buyCSP {
		t.Errorf("CSP %q, want %q", csp, buyCSP)
	}
}

// E01-REQ-64: a checkout without a known formula answers 422 with the
// choice and its message, and asks nothing of the provider.
func TestPreorderCheckoutNeedsAFormula(t *testing.T) {
	ps := newPreorderServer(t, "polar")
	for _, form := range []url.Values{{}, {"formula": {""}}, {"formula": {"lifetime"}}, {"formula": {"preorder_hosted"}}} {
		rec := ps.post("/es/preorder/checkout", form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("form %v: %d, want 422", form, rec.Code)
			continue
		}
		if !strings.Contains(text(rec), ps.cat.T("es", "preorder.error_formula")) || rec.Header().Get("Location") != "" {
			t.Errorf("form %v: no message", form)
		}
	}
	if len(ps.provider.Checkouts()) != 0 {
		t.Errorf("payment links asked: %+v", ps.provider.Checkouts())
	}
}

// E01-REQ-19: the checkout sends the buyer to the https link of the
// provider (303), or gives it in JSON to the script of the summary; the
// provider receives the product of the formula, the formula and the price
// shown, ECR-05 as success address, the origin of the page and the locale.
func TestPreorderCheckout(t *testing.T) {
	ps := newPreorderServer(t, "polar", func(o *Options) {
		o.Pricing = &Pricing{LicencePreorder: 9, LicenceLaunch: 12, HostedPreorder: 25, HostedLaunch: 28, HostedYearly: 12}
	})
	rec := ps.post("/fr/preorder/checkout", url.Values{"formula": {"licence"}, "price": {"1"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != billingtest.FakeCheckoutBase+"preorder" {
		t.Fatalf("checkout = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	req := newPost("/en/preorder/checkout", url.Values{"formula": {"hosted"}})
	req.Header.Set("Accept", "application/json")
	rec = ps.do(req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("JSON checkout = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var answer struct {
		CheckoutURL string `json:"checkout_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || answer.CheckoutURL != billingtest.FakeCheckoutBase+"preorder_hosted" {
		t.Errorf("JSON answer %s (%v)", rec.Body.String(), err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("the answer may be cached")
	}

	got := ps.provider.Requests()
	if len(got) != 2 {
		t.Fatalf("requests = %+v", got)
	}
	for i, want := range []struct {
		lang    string
		product billing.Product
		formula string
		price   string
	}{
		{"fr", billing.ProductPreorder, "licence", "9"},
		{"en", billing.ProductPreorderHosted, "hosted", "25"},
	} {
		r := got[i]
		if r.Product != want.product || r.Reference != "" {
			t.Errorf("request %d: product %q, reference %q", i, r.Product, r.Reference)
		}
		if len(r.Metadata) != 2 || r.Metadata[billing.MetadataPreorderFormula] != want.formula || r.Metadata[billing.MetadataPreorderPriceEUR] != want.price {
			t.Errorf("request %d: metadata %v", i, r.Metadata)
		}
		if r.SuccessURL != "https://syncsave.example/"+want.lang+"/preorder/confirmed?checkout_id={CHECKOUT_ID}" {
			t.Errorf("request %d: success address %q", i, r.SuccessURL)
		}
		if r.EmbedOrigin != "https://syncsave.example" || r.Locale != want.lang {
			t.Errorf("request %d: origin %q, locale %q", i, r.EmbedOrigin, r.Locale)
		}
	}

	if rec := ps.get("/en/preorder/checkout?formula=hosted"); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/en/preorder?formula=hosted" {
		t.Errorf("GET checkout = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := ps.post("/de/preorder/checkout", url.Values{"formula": {"licence"}}); rec.Code != http.StatusNotFound {
		t.Errorf("unknown language = %d", rec.Code)
	}
}

// A provider that cannot be reached, or gives no https link, leaves the
// summary with a message (502); the buyer is charged nothing and the
// waitlist is not touched.
func TestPreorderCheckoutProviderDown(t *testing.T) {
	ps := newPreorderServer(t, "polar")
	ps.provider.FailCheckout(true)
	for _, accept := range []string{"", "application/json"} {
		req := newPost("/fr/preorder/checkout", url.Values{"formula": {"hosted"}})
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		rec := ps.do(req)
		if rec.Code != http.StatusBadGateway || rec.Header().Get("Location") != "" {
			t.Fatalf("provider down (%q) = %d %q", accept, rec.Code, rec.Header().Get("Location"))
		}
		page := text(rec)
		if !strings.Contains(page, ps.cat.T("fr", "buy.provider_error_title")) || !strings.Contains(page, ps.cat.T("fr", "preorder.summary_title")) {
			t.Errorf("provider down: the summary does not explain it")
		}
	}
	if ps.store.createCalls != 0 || ps.store.saveCalls != 0 {
		t.Error("a payment touched the waitlist")
	}
	if !strings.Contains(ps.logs.String(), "no payment link from the provider") {
		t.Error("the failure is not logged")
	}
}

// The checkout of a preorder counts in the limit of payment links of a
// client address: over it, 429 with Retry-After, and nothing is asked of
// the provider.
func TestPreorderCheckoutIsRateLimited(t *testing.T) {
	ps := newPreorderServer(t, "polar", func(o *Options) { o.checkoutLimit = 1 })
	from := func(remote string) *httptest.ResponseRecorder {
		req := newPost("/fr/preorder/checkout", url.Values{"formula": {"licence"}})
		req.RemoteAddr = remote
		return ps.do(req)
	}
	if rec := from("198.51.100.7:4000"); rec.Code != http.StatusSeeOther {
		t.Fatalf("first checkout = %d", rec.Code)
	}
	rec := from("198.51.100.7:4001")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("second checkout = %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	if !strings.Contains(text(rec), ps.cat.T("fr", "buy.limit_title")) {
		t.Error("the refusal is not explained")
	}
	if n := len(ps.provider.Checkouts()); n != 1 {
		t.Errorf("%d payment links asked, want 1", n)
	}
	if strings.Contains(ps.logs.String(), "198.51.100.7") {
		t.Error("the log holds the client address")
	}
}

// ECR-05: after a preorder, the confirmation says what comes next in the
// language of the page, with the share link and no other action.
func TestPreorderConfirmed(t *testing.T) {
	ps := newPreorderServer(t, "polar")
	for _, lang := range i18n.Languages {
		rec := ps.get("/" + lang + "/preorder/confirmed?checkout_id=co_1")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", lang, rec.Code)
		}
		page := text(rec)
		for _, key := range []string{"preorder.confirmed_title", "preorder.confirmed_next", "preorder.confirmed_refund"} {
			if !strings.Contains(page, ps.cat.T(lang, key)) {
				t.Errorf("%s: the confirmation lacks %s", lang, key)
			}
		}
		body := rec.Body.String()
		if !strings.Contains(body, `href="https://syncsave.example/`+lang+`"`) {
			t.Errorf("%s: no share link", lang)
		}
		lower := strings.ToLower(body)
		if strings.Contains(lower, "<form") || strings.Contains(lower, "<script") || strings.Contains(body, "co_1") {
			t.Errorf("%s: the confirmation holds a form, a script or the checkout id", lang)
		}
	}
}

// The embedded checkout of Polar is served by the Service itself, byte for
// byte the file published on npm: its SHA-384 is pinned, its NOTICE names
// its licence, and the summary points at it with a hash of its content.
func TestPolarScriptIsVendored(t *testing.T) {
	data, err := fs.ReadFile(landing.Static(), PolarEmbedScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha512.Sum384(data)
	if got := base64.StdEncoding.EncodeToString(sum[:]); got != PolarEmbedScriptSHA384 {
		t.Fatalf("SHA-384 of %s = %s, want %s: the vendored script was modified", PolarEmbedScriptFile, got, PolarEmbedScriptSHA384)
	}
	notice, err := fs.ReadFile(landing.Static(), "vendor/NOTICE.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{path.Base(PolarEmbedScriptFile), "@polar-sh/checkout", "Apache License 2.0", PolarEmbedScriptSHA384} {
		if !strings.Contains(string(notice), want) {
			t.Errorf("NOTICE.txt lacks %q", want)
		}
	}
	ps := newPreorderServer(t, "polar")
	m := regexp.MustCompile(`<script src="(/static/` + regexp.QuoteMeta(PolarEmbedScriptFile) + `\?v=[0-9a-f]{12})" defer>`).
		FindStringSubmatch(ps.get("/en/preorder?formula=licence").Body.String())
	if m == nil {
		t.Fatal("the summary does not load the vendored script")
	}
	rec := ps.get(m[1])
	if rec.Code != http.StatusOK || rec.Body.String() != string(data) {
		t.Fatalf("GET %s = %d, body of %d bytes", m[1], rec.Code, rec.Body.Len())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") && !strings.HasPrefix(ct, "application/javascript") {
		t.Errorf("Content-Type %q", ct)
	}
}
