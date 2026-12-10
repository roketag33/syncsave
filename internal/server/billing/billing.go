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
	"errors"
	"net/http"
	"net/url"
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
)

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
}

// Provider is a payment provider.
type Provider interface {
	// Name is the stable name of the provider: paddle or polar.
	Name() string
	// Checkout returns the https address of the payment page of product,
	// carrying the purchase reference ref (empty: none).
	Checkout(ctx context.Context, product Product, ref string) (string, error)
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
// product ids at Polar. Preorder may be empty: the purchase page does not
// sell it.
type Prices struct {
	Licence  string
	Preorder string
	Hosting  string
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
	}
	return ""
}

// Product returns the product whose id is id.
func (p Prices) Product(id string) (Product, bool) {
	if id == "" {
		return "", false
	}
	for _, product := range []Product{ProductLicence, ProductPreorder, ProductHosting} {
		if p.ID(product) == id {
			return product, true
		}
	}
	return "", false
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
