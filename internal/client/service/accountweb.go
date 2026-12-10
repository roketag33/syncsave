package service

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// AccountLink asks the Service for a single-use access link to the web
// account space of the Player of this Device (POST /v1/account-links,
// story 7.3), without a body. The answer holds the path of the link and its
// expiry by the Service clock; the caller joins the path to the address of
// the Service.
func (c *Client) AccountLink(ctx context.Context) (protocol.AccountLinkResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.AccountLinkResponse
	err := c.do(ctx, http.MethodPost, "/v1/account-links", nil, 0, "", &out)
	return out, err
}

// EnterLicenceKey gives a licence key for the account of this Device (POST
// /v1/licence/key, story 7.3). The key travels in the JSON body only, never
// in a path nor a query.
func (c *Client) EnterLicenceKey(ctx context.Context, key string) (protocol.LicenceKeyResponse, error) {
	var out protocol.LicenceKeyResponse
	err := c.postJSON(ctx, http.MethodPost, "/v1/licence/key", protocol.LicenceKeyRequest{LicenceKey: key}, &out)
	return out, err
}

// RecoverByKey links a Device without an account by a licence key (POST
// /v1/accounts/recovery, public, story 7.3): it joins the account the key
// is attached to, or creates one for it. Call it on an anonymous client.
// The answer holds the device token, given once.
func (c *Client) RecoverByKey(ctx context.Context, req protocol.KeyRecoveryRequest) (protocol.KeyRecoveryResponse, error) {
	var out protocol.KeyRecoveryResponse
	err := c.postJSON(ctx, http.MethodPost, "/v1/accounts/recovery", req, &out)
	return out, err
}
