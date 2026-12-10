package localapi

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

var _ daemon.SetupExecutor = (*Client)(nil)

// Setup runs Ops.Setup in the Daemon.
func (c *Client) Setup(ctx context.Context) (daemon.SetupState, error) {
	var out daemon.SetupState
	return out, c.call(ctx, http.MethodGet, "/v1/setup", nil, &out)
}

// SetReportsConsent runs Ops.SetReportsConsent in the Daemon.
func (c *Client) SetReportsConsent(ctx context.Context, consent bool) (daemon.SetupState, error) {
	var out daemon.SetupState
	return out, c.call(ctx, http.MethodPost, "/v1/setup/consent", ConsentRequest{Consent: &consent}, &out)
}

// ChooseStorage runs Ops.ChooseStorage in the Daemon.
func (c *Client) ChooseStorage(ctx context.Context, kind string) (daemon.SetupState, error) {
	var out daemon.SetupState
	return out, c.call(ctx, http.MethodPost, "/v1/setup/storage", ChooseStorageRequest{Kind: kind}, &out)
}

// RecordFirstLaunch runs Ops.RecordFirstLaunch in the Daemon.
func (c *Client) RecordFirstLaunch(ctx context.Context) (daemon.SetupState, error) {
	var out daemon.SetupState
	return out, c.call(ctx, http.MethodPost, "/v1/setup/launch", nil, &out)
}

// FinishSetup runs Ops.FinishSetup in the Daemon.
func (c *Client) FinishSetup(ctx context.Context) (daemon.SetupState, error) {
	var out daemon.SetupState
	return out, c.call(ctx, http.MethodPost, "/v1/setup/done", nil, &out)
}
