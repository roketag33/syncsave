package servicetest

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// PurchaseValidity is how long a purchase reference of the fake Service
// stays valid, on its clock (Now, Advance), as on the real Service.
const PurchaseValidity = 24 * time.Hour

// purchaseState is the purchase links of the fake Service (story 7.4):
// whether no payment provider is configured (POST /v1/purchases answers
// 503 purchase_unavailable), the path every answer gives instead of the
// generated one ("" for the generated one), and the references issued.
type purchaseState struct {
	unavailable bool
	path        string
	refs        []string
}

// SetPurchasesUnavailable makes POST /v1/purchases answer 503
// purchase_unavailable, as a Service without a payment provider does;
// false gives purchase links again (the default).
func (s *Service) SetPurchasesUnavailable(unavailable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purchase.unavailable = unavailable
}

// SetPurchasePath makes POST /v1/purchases answer path instead of the
// generated /buy?ref=spr_… path, to test a Service that answers a path the
// Daemon must refuse; "" gives the generated path again. A reference is
// still counted as issued.
func (s *Service) SetPurchasePath(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purchase.path = path
}

// PurchaseRefs returns the purchase references issued so far, oldest
// first: spr_ and 43 base64url characters.
func (s *Service) PurchaseRefs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.purchase.refs)
}

// createPurchase answers POST /v1/purchases with a new single-use
// reference in the path of the purchase page, valid PurchaseValidity from
// the clock of the fake Service (INV-16: never the clock of a Device).
func (s *Service) createPurchase(w http.ResponseWriter, _ *http.Request, _ device) {
	now := s.Now().UTC().Truncate(time.Second)
	s.mu.Lock()
	p := s.purchase
	if p.unavailable {
		s.mu.Unlock()
		problem(w, http.StatusServiceUnavailable, protocol.CodePurchaseUnavailable)
		return
	}
	ref := fmt.Sprintf("spr_fakePurchase%031d", len(p.refs)+1)
	s.purchase.refs = append(s.purchase.refs, ref)
	s.mu.Unlock()
	path := "/buy?ref=" + ref
	if p.path != "" {
		path = p.path
	}
	writeJSON(w, http.StatusOK, protocol.PurchaseResponse{
		Path: path, ExpiresAt: now.Add(PurchaseValidity).Format(time.RFC3339),
	})
}
