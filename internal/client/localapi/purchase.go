package localapi

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// purchaseLink serves POST /v1/purchases (story 7.4), without a body: a
// new single-use purchase link of this Device, to open in a browser.
func (s *server) purchaseLink(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.PurchaseLink(r.Context())
	s.answer(w, res, err)
}

// PurchaseLink runs Ops.PurchaseLink in the Daemon.
func (c *Client) PurchaseLink(ctx context.Context) (daemon.PurchaseLink, error) {
	var out daemon.PurchaseLink
	return out, c.call(ctx, http.MethodPost, "/v1/purchases", nil, &out)
}
