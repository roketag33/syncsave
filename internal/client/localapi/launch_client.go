package localapi

import (
	"context"
	"net/http"
	"net/url"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

var _ daemon.LaunchExecutor = (*Client)(nil)

// Launch runs Ops.Launch in the Daemon.
func (c *Client) Launch(ctx context.Context, req daemon.LaunchRequest) (daemon.LaunchResult, error) {
	var out daemon.LaunchResult
	return out, c.call(ctx, http.MethodPost, "/v1/launches", req, &out)
}

// LaunchState runs Ops.LaunchState in the Daemon.
func (c *Client) LaunchState(ctx context.Context, launchID string) (daemon.LaunchState, error) {
	var out daemon.LaunchState
	q := url.Values{"launch_id": {launchID}}
	return out, c.call(ctx, http.MethodGet, "/v1/launches/state?"+q.Encode(), nil, &out)
}

// Launches runs Ops.Launches in the Daemon.
func (c *Client) Launches(ctx context.Context) (daemon.LaunchesResult, error) {
	var out daemon.LaunchesResult
	return out, c.call(ctx, http.MethodGet, "/v1/launches", nil, &out)
}

// ReleaseLaunch runs Ops.ReleaseLaunch in the Daemon.
func (c *Client) ReleaseLaunch(ctx context.Context, launchID string) (daemon.LaunchState, error) {
	var out daemon.LaunchState
	return out, c.call(ctx, http.MethodPost, "/v1/launches/release", LaunchReleaseRequest{LaunchID: launchID}, &out)
}
