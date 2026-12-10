package daemon

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Codes of the purchase link (story 7.4). The code of the Service passes as
// it is.
const (
	// CodePurchaseUnavailable: the Service has no payment provider
	// configured; nothing can be bought from it.
	CodePurchaseUnavailable = protocol.CodePurchaseUnavailable
)

// PurchaseLink is the purchase link of this Device: the page of the
// Service where the player buys the licence or the hosted option, with a
// single-use reference. ExpiresAt is RFC 3339 in UTC, by the Service clock
// (INV-16): the Daemon passes it on and never decides on it.
type PurchaseLink struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at"`
}

// PurchaseLink asks the Service for a purchase link of this Device (POST
// /v1/purchases) and joins its path to the address of the Service the
// Device is linked to, which may hold a path prefix. A path that would
// leave the Service is refused (service_error). It needs the Device to be
// linked; it changes nothing on this device.
func (o *Ops) PurchaseLink(ctx context.Context) (PurchaseLink, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return PurchaseLink{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return PurchaseLink{}, err
	}
	resp, err := c.Purchase(ctx)
	if err != nil {
		return PurchaseLink{}, purchaseError(err)
	}
	link, err := purchaseURL(st.ServerURL, resp.Path)
	if err != nil {
		return PurchaseLink{}, opErr(CodeServiceError, "the Service gave a purchase link that cannot be used: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, resp.ExpiresAt); err != nil {
		return PurchaseLink{}, opErr(CodeServiceError, "the Service gave a purchase link without a valid expiry")
	}
	return PurchaseLink{URL: link, ExpiresAt: resp.ExpiresAt}, nil
}

// purchaseURL joins path, absolute on the Service, to serverURL, which may
// end with "/" and hold a path prefix. The link must stay on the scheme and
// the host of serverURL: path starts with a single "/" and holds no "\".
func purchaseURL(serverURL, path string) (string, error) {
	switch {
	case !strings.HasPrefix(path, "/"):
		return "", errors.New("its path does not start with /")
	case strings.HasPrefix(path, "//"):
		return "", errors.New("its path names another host")
	case strings.Contains(path, `\`):
		return "", errors.New(`its path holds a \`)
	}
	base, err := url.Parse(serverURL)
	if err != nil {
		return "", errors.New("the address of the Service cannot be read")
	}
	link := strings.TrimRight(serverURL, "/") + path
	u, err := url.Parse(link)
	if err != nil {
		return "", errors.New("its path is not a valid URL path")
	}
	if u.Scheme != base.Scheme || u.Host != base.Host {
		return "", errors.New("it leaves the Service")
	}
	return link, nil
}

// purchaseError tells the player why the Service gave no purchase link.
func purchaseError(err error) error {
	if service.IsCode(err, protocol.CodePurchaseUnavailable) {
		return opErr(CodePurchaseUnavailable, "this Service sells nothing: its administrator has not configured a payment provider")
	}
	return serviceError(err, "give a purchase link")
}
