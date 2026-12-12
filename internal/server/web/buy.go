package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/billing"
)

// PurchaseRefs reads the purchase references issued to the Devices.
type PurchaseRefs interface {
	PurchaseRefUsable(ctx context.Context, digest [32]byte) (bool, error)
}

// Billing configures the purchase page (story 7.4): the payment provider
// and the purchase references. Options.Billing nil (no provider
// configured): the purchase page does not exist (E07-REQ-46).
type Billing struct {
	Provider billing.Provider
	Refs     PurchaseRefs
	// Preorders opens the preorder of the two formulas (story 1.2, ECR-04):
	// set when the provider knows both preorder products. False: the page
	// offers no preorder and its routes do not exist.
	Preorders bool
}

// buyCSP is the policy of the purchase page: the page of the landing, but
// its form may lead to the https payment page of the provider, whose
// address the provider gives at each purchase.
const buyCSP = "default-src 'self'; base-uri 'none'; form-action 'self' https:; frame-ancestors 'none'; object-src 'none'"

// buyPage is the state of the purchase page.
type buyPage struct {
	// Ref is the usable purchase reference of the link, or empty.
	Ref string
	// Gone: the reference of the link was used by a confirmed purchase,
	// or has expired.
	Gone bool
	// ProviderError: the provider gave no payment link.
	ProviderError bool
	// LimitError: this connection asked for too many payment links.
	LimitError bool
}

// CheckoutLimitPerHour caps the payment links one client address asks for
// in an hour. Each one is a call to the API of the provider (a transaction
// created at Paddle, a checkout session at Polar) that anybody may trigger
// without an account: without a cap, one client could fill the account of
// the merchant with abandoned transactions and spend its API quota, and
// real buyers would get no payment page. Assumption: 30 an hour, enough for
// a household behind one address that retries a few times.
const CheckoutLimitPerHour = 30

// buyCard is one product of the purchase page; both render through the
// same component, with the same weight.
type buyCard struct {
	Product  billing.Product
	TitleKey string
	BodyKey  string
	Amount   int
	Yearly   bool
	// NeedsDevice: the product belongs to an account and is bought only
	// from the link of a linked Device.
	NeedsDevice bool
}

// BuyCards returns the licence and the hosted option, at the amounts of the
// pricing, the same for every buyer (E07-REQ-48, E07-REQ-49).
func (v *view) BuyCards() []buyCard {
	noRef := v.Buy == nil || v.Buy.Ref == ""
	return []buyCard{
		{Product: billing.ProductLicence, TitleKey: "buy.licence_title", BodyKey: "buy.licence_body", Amount: v.Pricing.LicenceLaunch},
		{Product: billing.ProductHosting, TitleKey: "buy.hosting_title", BodyKey: "buy.hosting_body", Amount: v.Pricing.HostedYearly, Yearly: true, NeedsDevice: noRef},
	}
}

func (s *server) registerBuy(mux *http.ServeMux) {
	if s.billing == nil {
		return
	}
	mux.HandleFunc("GET /buy", s.handleBuyRoot)
	mux.HandleFunc("GET /{lang}/buy", s.handleBuy)
	mux.HandleFunc("POST /{lang}/buy/checkout", s.handleCheckout)
	mux.HandleFunc("GET /{lang}/buy/checkout", s.handleCheckoutAddress)
}

// handleBuyRoot redirects /buy, the address of the link a Device gives, to
// the purchase page in the language the browser prefers, keeping the
// reference.
func (s *server) handleBuyRoot(w http.ResponseWriter, r *http.Request) {
	lang := negotiateLanguage(r.Header.Get("Accept-Language"))
	h := w.Header()
	h.Add("Vary", "Accept-Language")
	h.Set("Cache-Control", "no-store")
	h.Set("Location", withQuery("/"+lang+"/buy", r.URL.RawQuery))
	w.WriteHeader(http.StatusFound)
}

// handleCheckoutAddress sends a reload of the form address back to the
// purchase page.
func (s *server) handleCheckoutAddress(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	w.Header().Set("Location", withQuery("/"+lang+"/buy", r.URL.RawQuery))
	w.WriteHeader(http.StatusSeeOther)
}

// handleBuy renders the purchase page (E07-REQ-48 to E07-REQ-50,
// E07-REQ-60). A link whose reference was used or has expired answers 410
// and offers no payment.
func (s *server) handleBuy(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	ref, status, ok := s.buyReference(w, r, r.URL.Query()["ref"])
	if !ok {
		return
	}
	s.renderBuy(w, r, lang, status, &buyPage{Ref: ref, Gone: status == http.StatusGone})
}

// buyReference checks the reference of a request: none is fine; a usable
// one is returned; a malformed, used or expired one answers status 410. On
// a database failure it answers 500 itself and returns ok false.
func (s *server) buyReference(w http.ResponseWriter, r *http.Request, values []string) (ref string, status int, ok bool) {
	if len(values) == 0 || (len(values) == 1 && values[0] == "") {
		return "", http.StatusOK, true
	}
	if len(values) != 1 || !billing.WellFormedReference(values[0]) {
		return "", http.StatusGone, true
	}
	usable, err := s.billing.Refs.PurchaseRefUsable(r.Context(), billing.HashReference(values[0]))
	if err != nil {
		s.logError(r, "read purchase reference", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return "", 0, false
	}
	if !usable {
		return "", http.StatusGone, true
	}
	return values[0], http.StatusOK, true
}

// handleCheckout sends the buyer to the payment page of the provider (303).
// The licence is sold with or without a reference; the hosted option only
// with a usable one, as it belongs to an account. The Service never sees a
// card number nor any means of payment (E07-REQ-50).
func (s *server) handleCheckout(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return
	}
	product := billing.Product(r.PostForm.Get("product"))
	if product != billing.ProductLicence && product != billing.ProductHosting {
		s.renderError(w, r, http.StatusBadRequest, errBadRequest)
		return
	}
	ref, status, ok := s.buyReference(w, r, r.PostForm["ref"])
	if !ok {
		return
	}
	if status == http.StatusGone {
		s.renderBuy(w, r, lang, http.StatusGone, &buyPage{Gone: true})
		return
	}
	if product == billing.ProductHosting && ref == "" {
		s.renderBuy(w, r, lang, http.StatusUnprocessableEntity, &buyPage{})
		return
	}
	// Only a request that would reach the provider counts; the address is
	// kept in memory only, as for the waitlist (E01-REQ-54).
	if ok, retryAfter, full := s.checkoutLimiter.allow(clientKey(clientIP(r, s.trustedProxies))); !ok {
		msg := "checkout limit reached"
		if full {
			msg = "checkout limiter full, new client refused"
		}
		s.log.LogAttrs(r.Context(), slog.LevelWarn, msg,
			slog.String("request_id", RequestID(r.Context())),
		)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retryAfter)))
		s.renderBuy(w, r, lang, http.StatusTooManyRequests, &buyPage{Ref: ref, LimitError: true})
		return
	}
	link, err := s.billing.Provider.Checkout(r.Context(), billing.CheckoutRequest{Product: product, Reference: ref})
	if err != nil {
		s.logNoPaymentLink(r, err)
		s.renderBuy(w, r, lang, http.StatusBadGateway, &buyPage{Ref: ref, ProviderError: true})
		return
	}
	if !httpsLink(link) {
		s.logError(r, "payment link", errNotHTTPS)
		s.renderBuy(w, r, lang, http.StatusBadGateway, &buyPage{Ref: ref, ProviderError: true})
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Location", link)
	w.WriteHeader(http.StatusSeeOther)
}

// logNoPaymentLink logs a payment link the provider did not give.
func (s *server) logNoPaymentLink(r *http.Request, err error) {
	s.log.LogAttrs(r.Context(), slog.LevelError, "no payment link from the provider",
		slog.String("request_id", RequestID(r.Context())),
		slog.String("provider", s.billing.Provider.Name()),
		slog.String("error", err.Error()),
	)
}

// httpsLink reports whether link, a payment link of the provider, is an
// absolute https address with a host: the only kind the pages send a buyer
// to.
func httpsLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

type webError string

func (e webError) Error() string { return string(e) }

const errNotHTTPS = webError("the provider gave a payment link that is not https")

func (s *server) renderBuy(w http.ResponseWriter, r *http.Request, lang string, status int, page *buyPage) {
	v := s.newView(lang, "/buy", "")
	if page.Ref != "" {
		v.query = "ref=" + url.QueryEscape(page.Ref)
	}
	v.Buy = page
	// The page leaves no reference in the Referer of the payment page.
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", buyCSP)
	s.render(w, r, status, pageBuy, v)
}
