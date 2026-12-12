// Package billing isolates the payment provider of the Service (AD-15,
// story 7.4): one Provider interface gives the payment link of a product and
// turns a signed webhook into a normalised Event. Paddle is the main
// provider, Polar the fallback; the configuration chooses one of them, or
// none. A test provider lives in package billingtest only, and no
// configuration can select it.
//
// The package never stores anything: the webhook handler hands each Event to
// an EventStore. No date of the provider reaches an Event: the Service dates
// everything with its own clock (INV-16). No card number nor any means of
// payment is read (E07-REQ-50).
package billing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Product is what a purchase buys.
type Product string

// Products sold through the provider.
const (
	// ProductLicence is the licence at the launch price.
	ProductLicence Product = "licence"
	// ProductPreorder is the licence bought before the launch; it always
	// stays unattached (its conversion belongs to story 7.3).
	ProductPreorder Product = "preorder"
	// ProductHosting is one year of the hosted option.
	ProductHosting Product = "hosting"
	// ProductPreorderHosted is the preorder of the licence with one year of
	// the hosted option (story 1.2), a product of its own at the provider.
	// It is only sold: a paid order of it is recorded as a ProductPreorder
	// of FormulaHosted, never as a year of the hosted option (the year is
	// attached at the conversion, E07).
	ProductPreorderHosted Product = "preorder_hosted"
)

// Formula is the plan of a preorder (E01-REQ-21): the licence alone, or the
// licence with one year of the hosted option.
type Formula string

// Formulas of a preorder.
const (
	FormulaLicence Formula = "licence"
	FormulaHosted  Formula = "hosted"
)

// Valid reports whether f is one of the two formulas.
func (f Formula) Valid() bool { return f == FormulaLicence || f == FormulaHosted }

// PreorderProduct returns the product sold for the preorder of formula f.
func (f Formula) PreorderProduct() Product {
	if f == FormulaHosted {
		return ProductPreorderHosted
	}
	return ProductPreorder
}

// Metadata keys the Service puts on a payment session; the provider copies
// them to the order and sends them back in its webhooks.
const (
	// MetadataPurchaseRef carries the purchase reference.
	MetadataPurchaseRef = "purchase_ref"
	// MetadataPreorderFormula carries the formula of a preorder.
	MetadataPreorderFormula = "preorder_formula"
	// MetadataPreorderPriceEUR carries the price of a preorder the buyer
	// saw, in whole euros.
	MetadataPreorderPriceEUR = "preorder_price_eur"
)

// MaxPreorderPriceEUR bounds the price of a preorder read from the
// metadata of an order.
const MaxPreorderPriceEUR = 10000

// PreorderPriceCents returns the price the buyer saw, in cents, from the
// metadata of a paid order of a preorder of formula f. The metadata
// preorder_price_eur, a whole number from 1 to MaxPreorderPriceEUR written
// as a string or a JSON number, counts only when preorder_formula names f.
// Otherwise (a payment link made elsewhere, a discordant formula) it
// returns 0: price unknown.
func PreorderPriceCents(f Formula, meta map[string]any) int {
	if !f.Valid() {
		return 0
	}
	if got, _ := meta[MetadataPreorderFormula].(string); Formula(got) != f {
		return 0
	}
	var eur int64
	switch v := meta[MetadataPreorderPriceEUR].(type) {
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0
		}
		eur = n
	case float64:
		if v < 1 || v > MaxPreorderPriceEUR || v != float64(int64(v)) {
			return 0
		}
		eur = int64(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0
		}
		eur = n
	default:
		return 0
	}
	if eur < 1 || eur > MaxPreorderPriceEUR {
		return 0
	}
	return int(eur) * 100
}

// Valid reports whether p is one of the three products.
func (p Product) Valid() bool {
	switch p {
	case ProductLicence, ProductPreorder, ProductHosting:
		return true
	}
	return false
}

// Kind is what a webhook event means for the Service.
type Kind string

// Kinds of a normalised event.
const (
	// KindPaid: an order was paid.
	KindPaid Kind = "paid"
	// KindRefund: an order was refunded in full.
	KindRefund Kind = "refund"
	// KindIgnored: any other event, a partial refund included; it is only
	// recorded.
	KindIgnored Kind = "ignored"
)

// Event is a webhook of the provider, normalised. It carries no date: the
// Service dates it on reception (INV-16).
type Event struct {
	// ID is the id of the event at the provider; a replay has the same id.
	ID   string
	Kind Kind
	// OrderID is the order (transaction) paid or refunded.
	OrderID string
	// SubscriptionID is the subscription of the hosted option, if any.
	SubscriptionID string
	// Products are the products of a paid order whose price the
	// configuration knows; empty for a refund.
	Products []Product
	// Reference is the purchase reference the payment link carried, or
	// empty.
	Reference string
	// LicenceKey is the licence key the provider sent the buyer, or empty.
	LicenceKey string
	// Formula is the formula of a paid preorder, from the product id the
	// order bought; empty for any other product.
	Formula Formula
	// PriceCents is the price of a paid preorder the buyer saw, from the
	// metadata the Service put on the payment session (PreorderPriceCents);
	// 0 when unknown.
	PriceCents int
	// ListCents and Currency are the list price of the order at the
	// provider, before discount and tax, in the minor unit of Currency
	// (lower case, "eur"): subtotal_amount at Polar, details.totals.subtotal
	// at Paddle. 0 and "" when the webhook does not give them. Compared with
	// PriceCents, they show a price at the provider that drifted from the
	// price shown (PriceMismatch).
	ListCents int
	Currency  string
}

// PriceMismatch reports whether a paid preorder was bought at a list price
// other than the price the buyer saw: both are known and differ, or the
// order is not in euros. The order stays recorded: the buyer paid, and only
// the founder can settle it (refund, or align the prices). Assumption: the
// list price before discount and tax is the price to compare, since the
// page shows the price of the product and a discount code is chosen at the
// provider.
func (ev Event) PriceMismatch() bool {
	if ev.Kind != KindPaid || ev.PriceCents <= 0 || ev.ListCents <= 0 {
		return false
	}
	return ev.Currency != "eur" || ev.ListCents != ev.PriceCents
}

// SetList sets the list price of the order, ignoring a negative amount, an
// amount above MaxPreorderPriceEUR euros in minor units, or a currency that
// is not three ASCII letters.
func (ev *Event) SetList(cents int64, currency string) {
	currency = strings.ToLower(currency)
	if cents <= 0 || cents > MaxPreorderPriceEUR*100 || len(currency) != 3 {
		return
	}
	for _, r := range currency {
		if r < 'a' || r > 'z' {
			return
		}
	}
	ev.ListCents, ev.Currency = int(cents), currency
}

// CheckoutRequest is a payment session to create at the provider.
type CheckoutRequest struct {
	// Product is the product sold.
	Product Product
	// Reference is the purchase reference, or empty.
	Reference string
	// Metadata is copied to the order by the provider and sent back in its
	// webhooks; Reference, when set, wins over a purchase_ref here.
	Metadata map[string]string
	// SuccessURL is where the provider sends the buyer after a payment;
	// Polar replaces {CHECKOUT_ID} in it. Empty: the default of the
	// provider. Paddle ignores it.
	SuccessURL string
	// EmbedOrigin is the origin of the page that embeds the checkout of
	// Polar; Paddle ignores it.
	EmbedOrigin string
	// Locale is the language of the payment page; Paddle ignores it.
	Locale string
}

// metadata returns the metadata of r with its reference, or nil.
func (r CheckoutRequest) metadata() map[string]string {
	if len(r.Metadata) == 0 && r.Reference == "" {
		return nil
	}
	m := make(map[string]string, len(r.Metadata)+1)
	for k, v := range r.Metadata {
		m[k] = v
	}
	if r.Reference != "" {
		m[MetadataPurchaseRef] = r.Reference
	}
	return m
}

// Provider is a payment provider.
type Provider interface {
	// Name is the stable name of the provider: paddle or polar.
	Name() string
	// Checkout creates a payment session and returns the https address of
	// its payment page.
	Checkout(ctx context.Context, req CheckoutRequest) (string, error)
	// ParseWebhook checks the signature of a webhook and normalises it. A
	// timestamp more than SignatureTolerance away from now (the Service
	// clock) or a wrong signature answers ErrInvalidSignature.
	ParseWebhook(header http.Header, body []byte, now time.Time) (Event, error)
}

// ErrInvalidSignature: the webhook is not signed by the configured secret,
// or its timestamp is too far from the Service clock.
var ErrInvalidSignature = errors.New("billing: invalid webhook signature")

// ErrMalformedEvent: the webhook is signed but cannot be read.
var ErrMalformedEvent = errors.New("billing: malformed webhook event")

// SignatureTolerance bounds the distance between the timestamp of a signed
// webhook and the Service clock (E07-REQ-51).
const SignatureTolerance = 5 * time.Minute

// Prices are the ids of the products at the provider: price ids at Paddle,
// product ids at Polar. Preorder and PreorderHosted may be empty: the
// preorders are open only when both are set (story 1.2).
type Prices struct {
	Licence  string
	Preorder string
	Hosting  string
	// PreorderHosted is the preorder of the licence with one year of the
	// hosted option.
	PreorderHosted string
}

// ID returns the id of product, or "".
func (p Prices) ID(product Product) string {
	switch product {
	case ProductLicence:
		return p.Licence
	case ProductPreorder:
		return p.Preorder
	case ProductHosting:
		return p.Hosting
	case ProductPreorderHosted:
		return p.PreorderHosted
	}
	return ""
}

// Product returns the product recorded for a paid order of the id id, with
// the formula of a preorder: the id of PreorderHosted gives ProductPreorder
// and FormulaHosted, the id of Preorder ProductPreorder and FormulaLicence.
func (p Prices) Product(id string) (Product, Formula, bool) {
	switch {
	case id == "":
		return "", "", false
	case id == p.Licence:
		return ProductLicence, "", true
	case id == p.Hosting:
		return ProductHosting, "", true
	case id == p.Preorder:
		return ProductPreorder, FormulaLicence, true
	case id == p.PreorderHosted:
		return ProductPreorder, FormulaHosted, true
	}
	return "", "", false
}

// Preorders reports whether both preorder ids are set: only then are the
// preorders open (story 1.2).
func (p Prices) Preorders() bool { return p.Preorder != "" && p.PreorderHosted != "" }

// distinct reports whether no two set ids are equal.
func (p Prices) distinct() bool {
	seen := map[string]bool{}
	for _, id := range []string{p.Licence, p.Preorder, p.Hosting, p.PreorderHosted} {
		if id == "" {
			continue
		}
		if seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// Config configures an adapter.
type Config struct {
	// APIKey authenticates the calls to the API of the provider; read from
	// a Docker secret.
	APIKey string
	// WebhookSecret signs the webhooks; read from a Docker secret.
	WebhookSecret string
	// Prices maps the products to their ids at the provider.
	Prices Prices
	// Sandbox uses the sandbox of the provider.
	Sandbox bool
	// BaseURL replaces the address of the API; tests only.
	BaseURL string
	// HTTPClient calls the API; nil uses a client with a 15 s timeout.
	HTTPClient *http.Client
}

func (c Config) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// NormalizeKey returns the licence key without spaces nor dashes, in upper
// case: a key pasted with or without them is the same key (E07-REQ-73).
func NormalizeKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		if r == '-' || unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// HashKey returns the SHA-256 digest of the normalised licence key, the
// only form the Service keeps.
func HashKey(key string) [32]byte { return sha256.Sum256([]byte(NormalizeKey(key))) }

// ReferencePrefix starts every purchase reference.
const ReferencePrefix = "spr_"

var referenceLength = len(ReferencePrefix) + base64.RawURLEncoding.EncodedLen(32)

// NewReference returns a new purchase reference, 32 random bytes that name
// no Player, and its SHA-256 digest. Only the digest is stored.
func NewReference() (ref string, digest [32]byte) {
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	ref = ReferencePrefix + base64.RawURLEncoding.EncodeToString(b[:])
	return ref, HashReference(ref)
}

// HashReference returns the SHA-256 digest of a purchase reference.
func HashReference(ref string) [32]byte { return sha256.Sum256([]byte(ref)) }

// WellFormedReference reports whether ref has the shape of a purchase
// reference.
func WellFormedReference(ref string) bool {
	if len(ref) != referenceLength || !strings.HasPrefix(ref, ReferencePrefix) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(ref[len(ReferencePrefix):])
	return err == nil
}

// WithinTolerance reports whether ts is at most SignatureTolerance away from
// now, the Service clock. It compares instants rather than the absolute
// value of now.Sub(ts): Sub saturates at the minimum Duration for a
// timestamp centuries ahead, and negating that minimum overflows back to a
// negative value that would pass the check.
func WithinTolerance(ts, now time.Time) bool {
	return !ts.Before(now.Add(-SignatureTolerance)) && !ts.After(now.Add(SignatureTolerance))
}

// checkoutURL accepts only an absolute https address with a host.
func checkoutURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", errors.New("billing: the provider gave no https payment link")
	}
	return u.String(), nil
}

// AddPaid adds product, bought by a paid order, to ev once. A preorder sets
// the formula f of the order and the price the buyer saw, read from meta
// (PreorderPriceCents); two preorders of different formulas in one order
// leave both unknown.
func (ev *Event) AddPaid(product Product, f Formula, meta map[string]any) {
	for _, x := range ev.Products {
		if x == product {
			if product == ProductPreorder && ev.Formula != f {
				ev.Formula, ev.PriceCents = "", 0
			}
			return
		}
	}
	ev.Products = append(ev.Products, product)
	if product == ProductPreorder {
		ev.Formula, ev.PriceCents = f, PreorderPriceCents(f, meta)
	}
}
