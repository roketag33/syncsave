package web

import (
	"errors"
	"strconv"
)

// Pricing holds the amounts of the Pricing section, in whole euros
// (E01-REQ-37 to E01-REQ-39). Every visitor sees the same amounts, whatever
// the title variant and the community (E01-REQ-40).
type Pricing struct {
	// LicencePreorder and LicenceLaunch price the licence alone.
	LicencePreorder int
	LicenceLaunch   int
	// HostedPreorder and HostedLaunch price the licence with one year of the
	// hosted option; HostedYearly is the yearly renewal of the hosted option.
	HostedPreorder int
	HostedLaunch   int
	HostedYearly   int
}

// DefaultPricing holds the amounts decided on 2026-12-07 (OQ-1, UXQ-3): the
// licence at 9 € in preorder then 12 € at launch, the hosted option at 12 €
// a year added to it, with no bundle discount.
var DefaultPricing = Pricing{
	LicencePreorder: 9,
	LicenceLaunch:   12,
	HostedPreorder:  21,
	HostedLaunch:    24,
	HostedYearly:    12,
}

func (p Pricing) validate() error {
	for _, amount := range []int{p.LicencePreorder, p.LicenceLaunch, p.HostedPreorder, p.HostedLaunch, p.HostedYearly} {
		if amount <= 0 {
			return errors.New("web: every price must be a positive number of euros")
		}
	}
	return nil
}

// priceCard is one plan of the Pricing section. Both plans render through
// the same component, with the same visual weight (E01-REQ-42).
type priceCard struct {
	Plan     string // licence or hosted
	TitleKey string
	Preorder int
	Launch   int
	Yearly   int // 0: no renewal line
	BodyKeys []string
}

// PriceCards returns the two plans of the Pricing section, in order.
func (v *view) PriceCards() []priceCard {
	p := v.Pricing
	return []priceCard{
		{
			Plan:     "licence",
			TitleKey: "pricing.licence_title",
			Preorder: p.LicencePreorder,
			Launch:   p.LicenceLaunch,
			BodyKeys: []string{"pricing.licence_body"},
		},
		{
			Plan:     "hosted",
			TitleKey: "pricing.hosted_title",
			Preorder: p.HostedPreorder,
			Launch:   p.HostedLaunch,
			Yearly:   p.HostedYearly,
			BodyKeys: []string{"pricing.hosted_body", "pricing.hosted_refund"},
		},
	}
}

// Price formats an amount in euros in the page language.
func (v *view) Price(amount int) string {
	return v.T("pricing.amount", "amount", strconv.Itoa(amount))
}
