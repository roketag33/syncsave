package service

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Licence asks the Service for a new licence token of this Device (GET
// /v1/licence, AD-15). The token travels in the body of the answer only;
// the caller verifies it before it trusts anything of it, and never logs
// it. A Service without a signing key answers 503 licence_unavailable.
func (c *Client) Licence(ctx context.Context) (protocol.LicenceResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.LicenceResponse
	err := c.do(ctx, http.MethodGet, "/v1/licence", nil, -1, "", &out)
	return out, err
}
