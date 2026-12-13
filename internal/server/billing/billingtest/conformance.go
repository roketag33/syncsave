package billingtest

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/server/billing"
)

// ConformanceNow is the Service clock of the conformance suite, far from
// the date the payloads carry.
var ConformanceNow = time.Date(2031, 5, 6, 7, 8, 9, 0, time.UTC)

// conformanceRef is a well-formed purchase reference of the suite.
const conformanceRef = "spr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// Scenario is the common scenario of the suite: each webhook and the event
// every adapter must give for it.
func Scenario() []struct {
	Name string
	In   Webhook
	Want billing.Event
} {
	return []struct {
		Name string
		In   Webhook
		Want billing.Event
	}{
		{"licence with a reference",
			Webhook{What: Paid, EventID: "evt_1", OrderID: "ord_1", Product: billing.ProductLicence, Reference: conformanceRef, LicenceKey: "SYNC-AAAA-BBBB"},
			billing.Event{ID: "evt_1", Kind: billing.KindPaid, OrderID: "ord_1", Products: []billing.Product{billing.ProductLicence}, Reference: conformanceRef, LicenceKey: "SYNC-AAAA-BBBB"}},
		{"licence without a reference",
			Webhook{What: Paid, EventID: "evt_2", OrderID: "ord_2", Product: billing.ProductLicence, LicenceKey: "SYNC-CCCC-DDDD"},
			billing.Event{ID: "evt_2", Kind: billing.KindPaid, OrderID: "ord_2", Products: []billing.Product{billing.ProductLicence}, LicenceKey: "SYNC-CCCC-DDDD"}},
		{"preorder",
			Webhook{What: Paid, EventID: "evt_3", OrderID: "ord_3", Product: billing.ProductPreorder, LicenceKey: "SYNC-EEEE-FFFF"},
			billing.Event{ID: "evt_3", Kind: billing.KindPaid, OrderID: "ord_3", Products: []billing.Product{billing.ProductPreorder}, LicenceKey: "SYNC-EEEE-FFFF", Formula: billing.FormulaLicence}},
		{"preorder of the licence at the price seen",
			Webhook{What: Paid, EventID: "evt_3l", OrderID: "ord_3l", Product: billing.ProductPreorder, LicenceKey: "SYNC-EEEE-1111", Formula: billing.FormulaLicence, PriceEUR: 9},
			billing.Event{ID: "evt_3l", Kind: billing.KindPaid, OrderID: "ord_3l", Products: []billing.Product{billing.ProductPreorder}, LicenceKey: "SYNC-EEEE-1111", Formula: billing.FormulaLicence, PriceCents: 900}},
		{"preorder with hosting at the price seen",
			Webhook{What: Paid, EventID: "evt_3h", OrderID: "ord_3h", Product: billing.ProductPreorderHosted, LicenceKey: "SYNC-EEEE-2222", Formula: billing.FormulaHosted, PriceEUR: 21},
			billing.Event{ID: "evt_3h", Kind: billing.KindPaid, OrderID: "ord_3h", Products: []billing.Product{billing.ProductPreorder}, LicenceKey: "SYNC-EEEE-2222", Formula: billing.FormulaHosted, PriceCents: 2100}},
		{"preorder at the list price seen",
			Webhook{What: Paid, EventID: "evt_3p", OrderID: "ord_3p", Product: billing.ProductPreorderHosted, Formula: billing.FormulaHosted, PriceEUR: 21, ListCents: 2100, Currency: "EUR"},
			billing.Event{ID: "evt_3p", Kind: billing.KindPaid, OrderID: "ord_3p", Products: []billing.Product{billing.ProductPreorder}, Formula: billing.FormulaHosted, PriceCents: 2100, ListCents: 2100, Currency: "eur"}},
		{"preorder at a list price other than the one seen",
			Webhook{What: Paid, EventID: "evt_3m", OrderID: "ord_3m", Product: billing.ProductPreorder, Formula: billing.FormulaLicence, PriceEUR: 9, ListCents: 1900, Currency: "eur"},
			billing.Event{ID: "evt_3m", Kind: billing.KindPaid, OrderID: "ord_3m", Products: []billing.Product{billing.ProductPreorder}, Formula: billing.FormulaLicence, PriceCents: 900, ListCents: 1900, Currency: "eur"}},
		{"preorder whose metadata names another formula",
			Webhook{What: Paid, EventID: "evt_3d", OrderID: "ord_3d", Product: billing.ProductPreorderHosted, Formula: billing.FormulaLicence, PriceEUR: 9},
			billing.Event{ID: "evt_3d", Kind: billing.KindPaid, OrderID: "ord_3d", Products: []billing.Product{billing.ProductPreorder}, Formula: billing.FormulaHosted}},
		{"preorder with a price out of bounds",
			Webhook{What: Paid, EventID: "evt_3b", OrderID: "ord_3b", Product: billing.ProductPreorder, Formula: billing.FormulaLicence, PriceEUR: billing.MaxPreorderPriceEUR + 1},
			billing.Event{ID: "evt_3b", Kind: billing.KindPaid, OrderID: "ord_3b", Products: []billing.Product{billing.ProductPreorder}, Formula: billing.FormulaLicence}},
		{"hosted option",
			Webhook{What: Paid, EventID: "evt_4", OrderID: "ord_4", SubscriptionID: "sub_1", Product: billing.ProductHosting, Reference: conformanceRef},
			billing.Event{ID: "evt_4", Kind: billing.KindPaid, OrderID: "ord_4", SubscriptionID: "sub_1", Products: []billing.Product{billing.ProductHosting}, Reference: conformanceRef}},
		{"renewal of the hosted option",
			Webhook{What: Paid, EventID: "evt_5", OrderID: "ord_5", SubscriptionID: "sub_1", Product: billing.ProductHosting},
			billing.Event{ID: "evt_5", Kind: billing.KindPaid, OrderID: "ord_5", SubscriptionID: "sub_1", Products: []billing.Product{billing.ProductHosting}}},
		{"full refund",
			Webhook{What: Refund, EventID: "evt_6", OrderID: "ord_1"},
			billing.Event{ID: "evt_6", Kind: billing.KindRefund, OrderID: "ord_1"}},
		{"partial refund",
			Webhook{What: PartialRefund, EventID: "evt_7", OrderID: "ord_1"},
			billing.Event{ID: "evt_7", Kind: billing.KindIgnored}},
		{"other event",
			Webhook{What: Other, EventID: "evt_8"},
			billing.Event{ID: "evt_8", Kind: billing.KindIgnored}},
	}
}

// RunConformance checks that the provider of s gives the events of the
// common scenario, refuses a wrong secret and a timestamp beyond the
// tolerance, and accepts one within it (E07-REQ-44, E07-REQ-45,
// E07-REQ-51).
func RunConformance(t *testing.T, s Signer) {
	t.Helper()
	p, err := s.Provider()
	if err != nil {
		t.Fatalf("%s: provider: %v", s.Name(), err)
	}
	if p.Name() != s.Name() {
		t.Errorf("Name = %q, want %q", p.Name(), s.Name())
	}
	for _, c := range Scenario() {
		t.Run(c.Name, func(t *testing.T) {
			h, body := s.Sign(c.In, Secret, ConformanceNow)
			got, err := p.ParseWebhook(h, body, ConformanceNow)
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if !reflect.DeepEqual(got, c.Want) {
				t.Errorf("event = %+v, want %+v", got, c.Want)
			}

			h, body = s.Sign(c.In, WrongSecret, ConformanceNow)
			if _, err := p.ParseWebhook(h, body, ConformanceNow); !errors.Is(err, billing.ErrInvalidSignature) {
				t.Errorf("wrong secret: err = %v, want ErrInvalidSignature", err)
			}

			h, body = s.Sign(c.In, Secret, ConformanceNow.Add(-billing.SignatureTolerance-time.Second))
			if _, err := p.ParseWebhook(h, body, ConformanceNow); !errors.Is(err, billing.ErrInvalidSignature) {
				t.Errorf("stale timestamp: err = %v, want ErrInvalidSignature", err)
			}
			h, body = s.Sign(c.In, Secret, ConformanceNow.Add(billing.SignatureTolerance+time.Second))
			if _, err := p.ParseWebhook(h, body, ConformanceNow); !errors.Is(err, billing.ErrInvalidSignature) {
				t.Errorf("future timestamp: err = %v, want ErrInvalidSignature", err)
			}
			// Centuries ahead: now.Sub saturates there, and a check by the
			// absolute value of the difference would let it pass.
			for _, far := range []time.Time{time.Unix(1<<62, 0), time.Unix(-(1 << 62), 0)} {
				h, body = s.Sign(c.In, Secret, far)
				if _, err := p.ParseWebhook(h, body, ConformanceNow); !errors.Is(err, billing.ErrInvalidSignature) {
					t.Errorf("timestamp %d: err = %v, want ErrInvalidSignature", far.Unix(), err)
				}
			}
			h, body = s.Sign(c.In, Secret, ConformanceNow.Add(-billing.SignatureTolerance+time.Second))
			if _, err := p.ParseWebhook(h, body, ConformanceNow); err != nil {
				t.Errorf("timestamp within the tolerance: %v", err)
			}

			h, body = s.Sign(c.In, Secret, ConformanceNow)
			tampered := append(append([]byte(nil), body[:len(body)-1]...), ' ', body[len(body)-1])
			if _, err := p.ParseWebhook(h, tampered, ConformanceNow); !errors.Is(err, billing.ErrInvalidSignature) {
				t.Errorf("tampered body: err = %v, want ErrInvalidSignature", err)
			}
		})
	}
}
