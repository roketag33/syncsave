package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
)

// PurchaseStore records the purchase references of the Devices (story 7.4).
type PurchaseStore interface {
	CreatePurchaseRef(ctx context.Context, playerID string, digest [32]byte) (time.Time, error)
}

// BuyPath is the path of the purchase page on the Service; the web package
// redirects it to the page in the language of the visitor.
const BuyPath = "/buy"

// handlePurchase answers POST /v1/purchases (E07-REQ-47): a new single-use
// purchase reference of the Player of the Device, 32 random bytes that name
// no Player, of which only the digest is kept, and the path of the purchase
// page that carries it. The reference never reaches a log. Without a
// payment provider: 503 purchase_unavailable.
func (s *server) handlePurchase(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.purchases == nil {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodePurchaseUnavailable, "the service has no payment provider configured")
		return
	}
	ref, digest := billing.NewReference()
	expires, err := s.purchases.CreatePurchaseRef(r.Context(), dev.PlayerID, digest)
	if errors.Is(err, store.ErrPlayerNotFound) {
		s.unauthorized(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.PurchaseResponse{
		Path:      BuyPath + "?ref=" + url.QueryEscape(ref),
		ExpiresAt: expires.UTC().Format(time.RFC3339),
	})
}
