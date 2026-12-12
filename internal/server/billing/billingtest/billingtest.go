// Package billingtest holds the test provider of package billing and the
// signers of the webhooks of every adapter, for tests only: no production
// package imports it, and no configuration can select the test provider
// (story 7.4). Every secret here is a test secret; nothing reaches the
// network.
package billingtest

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/server/billing"
)

// Secret signs the webhooks of the tests; WrongSecret is another one.
const (
	Secret      = "test-webhook-secret-not-a-real-one"
	WrongSecret = "another-test-secret"
	APIKey      = "test-api-key-not-a-real-one"
)

// Prices are the ids of the products in the tests.
var Prices = billing.Prices{
	Licence: "pri_test_licence", Preorder: "pri_test_preorder", Hosting: "pri_test_hosting",
	PreorderHosted: "pri_test_preorder_hosted",
}

// FakeSignatureHeader carries the signature of a webhook of the test
// provider: "t=<unix seconds>,v1=<hex HMAC-SHA256 of t.body>".
const FakeSignatureHeader = "Fake-Signature"

// FakeCheckoutBase starts every payment link of the test provider.
const FakeCheckoutBase = "https://checkout.fake.test/pay/"

// Checkout is a payment link asked of the test provider.
type Checkout struct {
	Product   billing.Product
	Reference string
}

// Fake is the test provider. Its zero value is not usable: use NewFake.
type Fake struct {
	secret   string
	mu       sync.Mutex
	asked    []Checkout
	requests []billing.CheckoutRequest
	// fail makes Checkout fail when set.
	fail bool
}

// NewFake returns a test provider whose webhooks are signed by secret.
func NewFake(secret string) *Fake { return &Fake{secret: secret} }

// Name implements billing.Provider.
func (f *Fake) Name() string { return "fake" }

// FailCheckout makes the next payment links fail, as an unreachable
// provider would.
func (f *Fake) FailCheckout(fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = fail
}

// Checkouts returns the payment links asked so far.
func (f *Fake) Checkouts() []Checkout {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Checkout(nil), f.asked...)
}

// Requests returns the payment sessions asked so far, in full.
func (f *Fake) Requests() []billing.CheckoutRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]billing.CheckoutRequest(nil), f.requests...)
}

// Checkout implements billing.Provider.
func (f *Fake) Checkout(_ context.Context, req billing.CheckoutRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errFakeUnreachable
	}
	f.asked = append(f.asked, Checkout{Product: req.Product, Reference: req.Reference})
	f.requests = append(f.requests, req)
	link := FakeCheckoutBase + string(req.Product)
	if req.Reference != "" {
		link += "?ref=" + url.QueryEscape(req.Reference)
	}
	return link, nil
}

type fakeError string

func (e fakeError) Error() string { return string(e) }

const errFakeUnreachable = fakeError("billingtest: the test provider is unreachable")

// fakeBody is the payload of a webhook of the test provider.
type fakeBody struct {
	ID             string            `json:"id"`
	Kind           string            `json:"kind"`
	OrderID        string            `json:"order_id,omitempty"`
	SubscriptionID string            `json:"subscription_id,omitempty"`
	Products       []billing.Product `json:"products,omitempty"`
	Reference      string            `json:"reference,omitempty"`
	LicenceKey     string            `json:"licence_key,omitempty"`
	// Metadata is the metadata of the payment session, copied to the
	// order.
	Metadata map[string]any `json:"metadata,omitempty"`
	// ListCents and Currency are the list price of the order.
	ListCents int64  `json:"list_cents,omitempty"`
	Currency  string `json:"currency,omitempty"`
	// OccurredAt is a date of the provider that the Service never reads
	// (INV-16).
	OccurredAt string `json:"occurred_at"`
}

// ParseWebhook implements billing.Provider.
func (f *Fake) ParseWebhook(header http.Header, body []byte, now time.Time) (billing.Event, error) {
	var ts, sig string
	for _, part := range strings.Split(header.Get(FakeSignatureHeader), ",") {
		k, v, _ := strings.Cut(part, "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return billing.Event{}, billing.ErrInvalidSignature
	}
	got, err := hex.DecodeString(sig)
	if err != nil || !billing.WithinTolerance(time.Unix(sec, 0), now) || !hmac.Equal(got, fakeMAC(f.secret, ts, body)) {
		return billing.Event{}, billing.ErrInvalidSignature
	}
	var b fakeBody
	if err := json.Unmarshal(body, &b); err != nil || b.ID == "" {
		return billing.Event{}, billing.ErrMalformedEvent
	}
	ev := billing.Event{ID: b.ID, Kind: billing.KindIgnored}
	switch b.Kind {
	case "paid":
		ev.Kind, ev.OrderID, ev.SubscriptionID = billing.KindPaid, b.OrderID, b.SubscriptionID
		ev.Reference, ev.LicenceKey = b.Reference, b.LicenceKey
		// The test provider sells the products by name; the preorder with
		// hosting is recorded as a preorder of its formula, as the adapters
		// do from its id.
		for _, p := range b.Products {
			switch {
			case p == billing.ProductPreorderHosted:
				ev.AddPaid(billing.ProductPreorder, billing.FormulaHosted, b.Metadata)
			case p == billing.ProductPreorder:
				ev.AddPaid(billing.ProductPreorder, billing.FormulaLicence, b.Metadata)
			case p.Valid():
				ev.AddPaid(p, "", nil)
			}
		}
		ev.SetList(b.ListCents, b.Currency)
	case "refund":
		ev.Kind, ev.OrderID = billing.KindRefund, b.OrderID
	}
	return ev, nil
}

func fakeMAC(secret, ts string, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return mac.Sum(nil)
}

// What is the meaning of a webhook of a scenario.
type What int

// Meanings of a webhook.
const (
	// Paid: an order paid.
	Paid What = iota
	// Refund: a full refund of an order.
	Refund
	// PartialRefund: a partial refund, which the Service ignores.
	PartialRefund
	// Other: an event the Service does not read.
	Other
)

// Webhook describes a webhook independently of the provider.
type Webhook struct {
	What           What
	EventID        string
	OrderID        string
	SubscriptionID string
	// Product is the single product of a paid order: Polar sells one
	// product per order.
	Product    billing.Product
	Reference  string
	LicenceKey string
	// Formula and PriceEUR are the metadata preorder_formula and
	// preorder_price_eur the Service put on the payment session; empty and
	// zero are not sent. Formula may disagree with Product.
	Formula  billing.Formula
	PriceEUR int
	// ListCents and Currency are the list price of the order at the
	// provider, before discount and tax; zero is not sent. Currency is
	// written in the case of the provider (upper case at Paddle).
	ListCents int
	Currency  string
}

// metadata returns the metadata of the order of w, as the Service wrote it
// (strings) and the provider copied it.
func (w Webhook) metadata() map[string]any {
	meta := map[string]any{}
	if w.Reference != "" {
		meta[billing.MetadataPurchaseRef] = w.Reference
	}
	if w.LicenceKey != "" {
		meta["licence_key"] = w.LicenceKey
	}
	if w.Formula != "" {
		meta[billing.MetadataPreorderFormula] = string(w.Formula)
	}
	if w.PriceEUR != 0 {
		meta[billing.MetadataPreorderPriceEUR] = strconv.Itoa(w.PriceEUR)
	}
	return meta
}

// Signer writes the webhooks of one provider.
type Signer interface {
	// Name is the name of the provider.
	Name() string
	// Provider returns the adapter, configured with Prices, APIKey and
	// Secret.
	Provider() (billing.Provider, error)
	// Sign writes w as the provider would, signed by secret with the
	// timestamp at.
	Sign(w Webhook, secret string, at time.Time) (http.Header, []byte)
}

// Signers returns the signers of the test provider, of Paddle and of Polar.
func Signers() []Signer { return []Signer{FakeSigner{}, PaddleSigner{}, PolarSigner{}} }

// providerDate is a date of the provider in every payload, far from any
// test clock, that the Service must never read (INV-16).
const providerDate = "2001-02-03T04:05:06Z"

// FakeSigner signs the webhooks of the test provider.
type FakeSigner struct{}

// Name implements Signer.
func (FakeSigner) Name() string { return "fake" }

// Provider implements Signer.
func (FakeSigner) Provider() (billing.Provider, error) { return NewFake(Secret), nil }

// Sign implements Signer.
func (FakeSigner) Sign(w Webhook, secret string, at time.Time) (http.Header, []byte) {
	b := fakeBody{ID: w.EventID, OrderID: w.OrderID, OccurredAt: providerDate}
	switch w.What {
	case Paid:
		b.Kind, b.SubscriptionID, b.Reference, b.LicenceKey = "paid", w.SubscriptionID, w.Reference, w.LicenceKey
		b.Products = []billing.Product{w.Product}
		if meta := w.metadata(); len(meta) > 0 {
			b.Metadata = meta
		}
		b.ListCents, b.Currency = int64(w.ListCents), w.Currency
	case Refund:
		b.Kind = "refund"
	case PartialRefund:
		b.Kind = "partial_refund"
	default:
		b.Kind = "customer.updated"
	}
	body := mustJSON(b)
	ts := strconv.FormatInt(at.Unix(), 10)
	h := http.Header{}
	h.Set(FakeSignatureHeader, "t="+ts+",v1="+hex.EncodeToString(fakeMAC(secret, ts, body)))
	return h, body
}

// PaddleSigner signs the webhooks of Paddle Billing, as its public
// documentation describes them.
type PaddleSigner struct{}

// Name implements Signer.
func (PaddleSigner) Name() string { return "paddle" }

// Provider implements Signer.
func (PaddleSigner) Provider() (billing.Provider, error) {
	return billing.NewPaddle(billing.Config{APIKey: APIKey, WebhookSecret: Secret, Prices: Prices, BaseURL: "https://paddle.invalid"})
}

// Sign implements Signer.
func (PaddleSigner) Sign(w Webhook, secret string, at time.Time) (http.Header, []byte) {
	msg := map[string]any{"event_id": w.EventID, "occurred_at": providerDate, "notification_id": "ntf_" + w.EventID}
	switch w.What {
	case Paid:
		custom := w.metadata()
		var sub any
		if w.SubscriptionID != "" {
			sub = w.SubscriptionID
		}
		msg["event_type"] = "transaction.completed"
		msg["data"] = map[string]any{
			"id": w.OrderID, "status": "completed", "subscription_id": sub, "custom_data": custom,
			"billed_at": providerDate, "created_at": providerDate,
			"items": []map[string]any{{"price": map[string]any{"id": Prices.ID(w.Product)}, "quantity": 1}},
		}
		if w.ListCents != 0 {
			data := msg["data"].(map[string]any)
			data["details"] = map[string]any{"totals": map[string]any{"subtotal": strconv.Itoa(w.ListCents)}}
			data["currency_code"] = strings.ToUpper(w.Currency)
		}
	case Refund, PartialRefund:
		typ := "full"
		if w.What == PartialRefund {
			typ = "partial"
		}
		msg["event_type"] = "adjustment.updated"
		msg["data"] = map[string]any{
			"id": "adj_" + w.EventID, "action": "refund", "status": "approved", "type": typ,
			"transaction_id": w.OrderID, "created_at": providerDate,
		}
	default:
		msg["event_type"] = "customer.updated"
		msg["data"] = map[string]any{"id": "ctm_1"}
	}
	body := mustJSON(msg)
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + ":"))
	mac.Write(body)
	h := http.Header{}
	h.Set(billing.PaddleSignatureHeader, "ts="+ts+";h1="+hex.EncodeToString(mac.Sum(nil)))
	return h, body
}

// PolarSigner signs the webhooks of Polar (Standard Webhooks), as its
// public documentation describes them.
type PolarSigner struct{}

// Name implements Signer.
func (PolarSigner) Name() string { return "polar" }

// Provider implements Signer.
func (PolarSigner) Provider() (billing.Provider, error) {
	return billing.NewPolar(billing.Config{APIKey: APIKey, WebhookSecret: Secret, Prices: Prices, BaseURL: "https://polar.invalid"})
}

// Sign implements Signer.
func (PolarSigner) Sign(w Webhook, secret string, at time.Time) (http.Header, []byte) {
	msg := map[string]any{"timestamp": providerDate}
	switch w.What {
	case Paid:
		meta := w.metadata()
		var sub any
		if w.SubscriptionID != "" {
			sub = w.SubscriptionID
		}
		msg["type"] = "order.paid"
		msg["data"] = map[string]any{
			"id": w.OrderID, "status": "paid", "subscription_id": sub, "product_id": Prices.ID(w.Product),
			"metadata": meta, "created_at": providerDate,
		}
		if w.ListCents != 0 {
			data := msg["data"].(map[string]any)
			data["subtotal_amount"] = w.ListCents
			data["currency"] = strings.ToLower(w.Currency)
		}
	case Refund, PartialRefund:
		status := "refunded"
		if w.What == PartialRefund {
			status = "partially_refunded"
		}
		msg["type"] = "order.refunded"
		msg["data"] = map[string]any{"id": w.OrderID, "status": status, "created_at": providerDate}
	default:
		msg["type"] = "customer.updated"
		msg["data"] = map[string]any{"id": "cus_1"}
	}
	body := mustJSON(msg)
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(w.EventID + "." + ts + "."))
	mac.Write(body)
	h := http.Header{}
	h.Set(billing.WebhookIDHeader, w.EventID)
	h.Set(billing.WebhookTimestampHeader, ts)
	h.Set(billing.WebhookSignatureHeader, "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return h, body
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// SignerByName returns the signer of the provider name, or nil.
func SignerByName(name string) Signer {
	for _, s := range Signers() {
		if s.Name() == name {
			return s
		}
	}
	return nil
}
