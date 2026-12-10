package service

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Purchase asks the Service for a purchase link of this Device (POST
// /v1/purchases, story 7.4), without a body. The answer holds the path of
// the purchase page with its single-use reference and its expiry by the
// Service clock; the caller joins the path to the address of the Service.
// A Service without a payment provider answers 503 purchase_unavailable.
func (c *Client) Purchase(ctx context.Context) (protocol.PurchaseResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.PurchaseResponse
	err := c.do(ctx, http.MethodPost, "/v1/purchases", nil, 0, "", &out)
	return out, err
}
