package localapi

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

var _ daemon.StorageExecutor = (*Client)(nil)

// ConnectStorage runs Ops.ConnectStorage in the Daemon.
func (c *Client) ConnectStorage(ctx context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	var out daemon.StorageStatus
	return out, c.call(ctx, http.MethodPost, "/v1/storage/connect", req, &out)
}

// StorageStatus runs Ops.StorageStatus in the Daemon.
func (c *Client) StorageStatus(ctx context.Context) (daemon.StorageStatus, error) {
	var out daemon.StorageStatus
	return out, c.call(ctx, http.MethodGet, "/v1/storage", nil, &out)
}

// ReconnectStorage runs Ops.ReconnectStorage in the Daemon.
func (c *Client) ReconnectStorage(ctx context.Context, req daemon.StorageRequest) (daemon.StorageStatus, error) {
	var out daemon.StorageStatus
	return out, c.call(ctx, http.MethodPost, "/v1/storage/reconnect", req, &out)
}
