package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/billing"
)

// The preorder (story 1.2): ECR-04 chooses a formula, then shows its
// summary; "Pay" creates a payment session at the provider, carrying the
// formula and the price shown, and opens it in the embedded checkout of
// Polar, or by redirection without JavaScript or with another provider. The
// signed webhook records the preorder; ECR-05 confirms it. The Service never
// sees a card number nor any means of payment (E01-REQ-20), and a payment
// never touches the waitlist.

// PolarEmbedScriptFile is the embedded checkout of Polar: the file
// dist/embed.global.js of the npm package @polar-sh/checkout 0.6.1
// (Apache-2.0), copied byte for byte under the static files of the Service
// (see static/vendor/NOTICE.txt). It loads only on the summary of ECR-04 and
// only when the provider is Polar. Served by the Service, it reaches no CDN:
// no page loads a script from another origin (E01-REQ-17, INV-10). A new
// version of the script is a new file with a new digest.
const PolarEmbedScriptFile = "vendor/polar-checkout-0.6.1.embed.js"

// PolarEmbedScriptSHA384 is the base64 SHA-384 of PolarEmbedScriptFile as
// published on npm; a test pins it, so that the file is never edited by
// mistake.
const PolarEmbedScriptSHA384 = "e96p3bMSNUJbavzl83jvbh/LCSQfSkbXCpnzovVeJvZR7Cs9PJEEIlJnmC3khotO"

// polarSummaryCSP is the policy of the summary when the provider is Polar:
// the scripts of the Service only (Polar's included), the checkout in a
// frame of polar.sh, the inline styles Polar's script injects, and the form
// that may still lead to the https payment page by redirection.
const polarSummaryCSP = "default-src 'self'; script-src 'self'; " +
	"frame-src https://polar.sh https://*.polar.sh; connect-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; base-uri 'none'; form-action 'self' https:; frame-ancestors 'none'; object-src 'none'"

// preorderStep is the screen of the preorder.
type preorderStep string

const (
	stepChoice    preorderStep = "choice"
	stepSummary   preorderStep = "summary"
	stepConfirmed preorderStep = "confirmed"
)

// preorderPage is the state of ECR-04 and ECR-05.
type preorderPage struct {
	Step    preorderStep
	Formula billing.Formula
	// Embed: the summary loads the embedded checkout of Polar.
	Embed bool
	// FormulaError: the checkout came without a known formula.
	FormulaError bool
	// ProviderError: the provider gave no payment link.
	ProviderError bool
	// LimitError: this connection asked for too many payment links.
	LimitError bool
}

// IsChoice, IsSummary and IsConfirmed tell the screen to the template.
func (p *preorderPage) IsChoice() bool    { return p.Step == stepChoice }
func (p *preorderPage) IsSummary() bool   { return p.Step == stepSummary }
func (p *preorderPage) IsConfirmed() bool { return p.Step == stepConfirmed }

// preorderChoice is one formula of ECR-04; both render through the same
// component, with the same weight, none recommended.
type preorderChoice struct {
	Formula  billing.Formula
	TitleKey string
	BodyKey  string
	Amount   int
	Href     string
}

// PreorderChoices returns the two formulas at the preorder amounts of the
// pricing, the same for everyone (E01-REQ-40).
func (v *view) PreorderChoices() []preorderChoice {
	out := make([]preorderChoice, 0, 2)
	for _, f := range []billing.Formula{billing.FormulaLicence, billing.FormulaHosted} {
		out = append(out, v.preorderChoice(f))
	}
	return out
}

// PreorderSummary returns the formula of the summary.
func (v *view) PreorderSummary() preorderChoice {
	f := billing.FormulaLicence
	if v.Preorder != nil && v.Preorder.Formula.Valid() {
		f = v.Preorder.Formula
	}
	return v.preorderChoice(f)
}

func (v *view) preorderChoice(f billing.Formula) preorderChoice {
	c := preorderChoice{
		Formula: f,
		Href:    v.PreorderHref(string(f)),
		Amount:  preorderAmount(v.Pricing, f),
	}
	if f == billing.FormulaHosted {
		c.TitleKey, c.BodyKey = "pricing.hosted_title", "preorder.hosted_gets"
	} else {
		c.TitleKey, c.BodyKey = "pricing.licence_title", "preorder.licence_gets"
	}
	return c
}

// PreorderHref returns the address of ECR-04: the choice for an empty
// formula, the summary of formula otherwise; it keeps the community.
func (v *view) PreorderHref(formula string) string {
	u := v.Link("/preorder")
	if formula == "" {
		return u
	}
	return withExtraQuery(u, "formula="+url.QueryEscape(formula))
}

// PolarScript is the address of the embedded checkout of Polar.
func (v *view) PolarScript() string { return v.polarScriptURL }

// preorderAmount is the price shown for the preorder of formula f.
func preorderAmount(p Pricing, f billing.Formula) int {
	if f == billing.FormulaHosted {
		return p.HostedPreorder
	}
	return p.LicencePreorder
}

func (s *server) preordersOpen() bool { return s.billing != nil && s.billing.Preorders }

func (s *server) registerPreorder(mux *http.ServeMux) {
	if !s.preordersOpen() {
		return
	}
	mux.HandleFunc("GET /{lang}/preorder", s.handlePreorder)
	mux.HandleFunc("POST /{lang}/preorder/checkout", s.handlePreorderCheckout)
	mux.HandleFunc("GET /{lang}/preorder/checkout", s.handlePreorderCheckoutAddress)
	mux.HandleFunc("GET /{lang}/preorder/confirmed", s.handlePreorderConfirmed)
}

// handlePreorder renders ECR-04: the summary of a known formula
// (E01-REQ-65), the choice of the two formulas otherwise (E01-REQ-64).
func (s *server) handlePreorder(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	community := normalizeCommunity(r.URL.Query().Get("c"))
	f := billing.Formula(r.URL.Query().Get("formula"))
	if !f.Valid() {
		s.renderPreorder(w, r, lang, community, http.StatusOK, &preorderPage{Step: stepChoice})
		return
	}
	s.renderPreorder(w, r, lang, community, http.StatusOK, &preorderPage{Step: stepSummary, Formula: f})
}

// handlePreorderCheckoutAddress sends a reload of the form address back to
// ECR-04.
func (s *server) handlePreorderCheckoutAddress(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	w.Header().Set("Location", withQuery("/"+lang+"/preorder", r.URL.RawQuery))
	w.WriteHeader(http.StatusSeeOther)
}

// handlePreorderCheckout creates the payment session of the formula of the
// form (E01-REQ-19). The product of the formula, the formula and the price
// shown travel to the provider, which copies them to the order; the price
// comes from the Service, never from the form. In order: no known formula
// answers 422 with the choice and asks nothing of the provider; a client
// over the limit answers 429; a provider that gives no https link answers
// 502. Then it answers 303 to the payment page, or, asked with Accept:
// application/json by the script of the summary, 200 with its address.
func (s *server) handlePreorderCheckout(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return
	}
	community := normalizeCommunity(r.PostForm.Get("c"))
	f := billing.Formula(r.PostForm.Get("formula"))
	if !f.Valid() {
		s.renderPreorder(w, r, lang, community, http.StatusUnprocessableEntity, &preorderPage{Step: stepChoice, FormulaError: true})
		return
	}
	summary := func(status int, page preorderPage) {
		page.Step, page.Formula = stepSummary, f
		s.renderPreorder(w, r, lang, community, status, &page)
	}
	// Only a request that would reach the provider counts, as for the
	// purchase page; the address is kept in memory only (E01-REQ-54).
	if ok, retryAfter, full := s.checkoutLimiter.allow(clientKey(clientIP(r, s.trustedProxies))); !ok {
		msg := "preorder checkout limit reached"
		if full {
			msg = "checkout limiter full, new client refused"
		}
		s.log.LogAttrs(r.Context(), slog.LevelWarn, msg,
			slog.String("request_id", RequestID(r.Context())),
		)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retryAfter)))
		summary(http.StatusTooManyRequests, preorderPage{LimitError: true})
		return
	}
	link, err := s.billing.Provider.Checkout(r.Context(), s.preorderRequest(lang, f))
	if err != nil {
		s.logNoPaymentLink(r, err)
		summary(http.StatusBadGateway, preorderPage{ProviderError: true})
		return
	}
	if !httpsLink(link) {
		s.logError(r, "payment link", errNotHTTPS)
		summary(http.StatusBadGateway, preorderPage{ProviderError: true})
		return
	}
	s.log.LogAttrs(r.Context(), slog.LevelInfo, "preorder checkout created",
		slog.String("request_id", RequestID(r.Context())),
		slog.String("provider", s.billing.Provider.Name()),
		slog.String("formula", string(f)),
	)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if wantsJSON(r) {
		h.Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			CheckoutURL string `json:"checkout_url"`
		}{link})
		return
	}
	h.Set("Location", link)
	w.WriteHeader(http.StatusSeeOther)
}

// preorderRequest is the payment session of the preorder of formula f: its
// product, the formula and the price shown in the metadata, ECR-05 as the
// success address and the origin of the page for the embedded checkout. An
// empty public address sends neither: the provider keeps its defaults.
func (s *server) preorderRequest(lang string, f billing.Formula) billing.CheckoutRequest {
	req := billing.CheckoutRequest{
		Product: f.PreorderProduct(),
		Metadata: map[string]string{
			billing.MetadataPreorderFormula:  string(f),
			billing.MetadataPreorderPriceEUR: strconv.Itoa(preorderAmount(s.pricing, f)),
		},
		Locale: lang,
	}
	if s.publicURL != "" {
		req.SuccessURL = s.publicURL + "/" + lang + "/preorder/confirmed?checkout_id={CHECKOUT_ID}"
		if u, err := url.Parse(s.publicURL); err == nil {
			req.EmbedOrigin = u.Scheme + "://" + u.Host
		}
	}
	return req
}

// wantsJSON reports whether the request asks for a JSON answer.
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

// handlePreorderConfirmed renders ECR-05 after a preorder. The page states
// what comes next; the preorder itself is recorded by the signed webhook,
// never by this address, which anybody may open.
func (s *server) handlePreorderConfirmed(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	s.renderPreorder(w, r, lang, normalizeCommunity(r.URL.Query().Get("c")), http.StatusOK, &preorderPage{Step: stepConfirmed})
}

func (s *server) renderPreorder(w http.ResponseWriter, r *http.Request, lang, community string, status int, page *preorderPage) {
	path := "/preorder"
	if page.Step == stepConfirmed {
		path = "/preorder/confirmed"
	}
	v := s.newView(lang, path, community)
	v.Preorder = page
	if page.Step == stepConfirmed {
		v.ShareURL = s.publicURL + "/" + lang
	}
	if page.Step == stepSummary {
		v.query = "formula=" + url.QueryEscape(string(page.Formula))
		// The summary leaves nothing in the Referer of the payment page.
		w.Header().Set("Referrer-Policy", "no-referrer")
		if s.billing.Provider.Name() == "polar" {
			page.Embed = true
			w.Header().Set("Content-Security-Policy", polarSummaryCSP)
		} else {
			w.Header().Set("Content-Security-Policy", buyCSP)
		}
	}
	s.render(w, r, status, pagePreorder, v)
}
