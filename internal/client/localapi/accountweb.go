package localapi

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// accountLink serves POST /v1/account/link (story 7.3), without a body: a
// new single-use access link to the web account space, to open in a
// browser.
func (s *server) accountLink(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.AccountLink(r.Context())
	s.answer(w, res, err)
}

// enterLicenceKey serves POST /v1/licence/key (story 7.3). The key travels
// in the JSON body only; no answer nor log holds it.
func (s *server) enterLicenceKey(w http.ResponseWriter, r *http.Request) {
	var req daemon.LicenceKeyRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.EnterLicenceKey(r.Context(), req)
	s.answer(w, res, err)
}

// AccountLink runs Ops.AccountLink in the Daemon.
func (c *Client) AccountLink(ctx context.Context) (daemon.AccountLink, error) {
	var out daemon.AccountLink
	return out, c.call(ctx, http.MethodPost, "/v1/account/link", nil, &out)
}

// EnterLicenceKey runs Ops.EnterLicenceKey in the Daemon.
func (c *Client) EnterLicenceKey(ctx context.Context, req daemon.LicenceKeyRequest) (daemon.LicenceKeyResult, error) {
	var out daemon.LicenceKeyResult
	return out, c.call(ctx, http.MethodPost, "/v1/licence/key", req, &out)
}
