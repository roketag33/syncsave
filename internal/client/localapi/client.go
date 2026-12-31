package localapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// ErrNotReady means another process holds the state folder but no local API
// address or token is there: a Daemon that is starting, or another command.
var ErrNotReady = errors.New("another SyncSave process holds the state folder and its local API is not ready; retry in a moment")

// Client runs the operations through the local API of a running Daemon.
type Client struct {
	base  string
	token string
	http  *http.Client
}

var _ daemon.Executor = (*Client)(nil)

// Dial reads the address and the token of the local API in stateDir.
func Dial(stateDir string, hc *http.Client) (*Client, error) {
	rawAddr, err := os.ReadFile(filepath.Join(stateDir, AddrFile))
	if err != nil {
		return nil, ErrNotReady
	}
	rawToken, err := os.ReadFile(filepath.Join(stateDir, TokenFile))
	if err != nil {
		return nil, ErrNotReady
	}
	addr, err := CheckAddr(strings.TrimSpace(string(rawAddr)))
	if err != nil {
		return nil, err
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{base: "http://" + addr, token: strings.TrimSpace(string(rawToken)), http: hc}, nil
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the SyncSave daemon: %w", err)
	}
	defer drain(resp.Body)
	if resp.StatusCode != http.StatusOK {
		var p protocol.Problem
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p) != nil || p.Code == "" {
			return fmt.Errorf("the SyncSave daemon answered %d", resp.StatusCode)
		}
		if p.Code == CodeInternalError || p.Code == CodeInvalidLocalToken {
			return fmt.Errorf("the SyncSave daemon answered %s: %s", p.Code, p.Detail)
		}
		return &daemon.OpError{Code: p.Code, Message: p.Detail}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Scan runs Ops.Scan in the Daemon.
func (c *Client) Scan(ctx context.Context) (daemon.ScanResult, error) {
	var out daemon.ScanResult
	return out, c.call(ctx, http.MethodPost, "/v1/scan", nil, &out)
}

// SetProfile runs Ops.SetProfile in the Daemon.
func (c *Client) SetProfile(ctx context.Context, adapter, profile string) (daemon.ScanResult, error) {
	var out daemon.ScanResult
	return out, c.call(ctx, http.MethodPost, "/v1/profiles", ProfileRequest{Adapter: adapter, Profile: profile}, &out)
}

// Link runs Ops.Link in the Daemon.
func (c *Client) Link(ctx context.Context, adapter, path string) (daemon.ScanResult, error) {
	var out daemon.ScanResult
	return out, c.call(ctx, http.MethodPost, "/v1/links", LinkRequest{Adapter: adapter, Path: path}, &out)
}

// Enroll runs Ops.Enroll in the Daemon.
func (c *Client) Enroll(ctx context.Context, serverURL, token string) (daemon.EnrollResult, error) {
	var out daemon.EnrollResult
	return out, c.call(ctx, http.MethodPost, "/v1/enroll", EnrollRequest{ServerURL: serverURL, Token: token}, &out)
}

// Push runs Ops.Push in the Daemon.
func (c *Client) Push(ctx context.Context) (daemon.PushResult, error) {
	var out daemon.PushResult
	return out, c.call(ctx, http.MethodPost, "/v1/push", nil, &out)
}

// Saves runs Ops.Saves in the Daemon.
func (c *Client) Saves(ctx context.Context) (protocol.SavesResponse, error) {
	var out protocol.SavesResponse
	return out, c.call(ctx, http.MethodGet, "/v1/saves", nil, &out)
}

// Sync runs Ops.Sync in the Daemon.
func (c *Client) Sync(ctx context.Context) (daemon.SyncResult, error) {
	var out daemon.SyncResult
	return out, c.call(ctx, http.MethodPost, "/v1/sync", nil, &out)
}

// Finish runs Ops.Finish in the Daemon.
func (c *Client) Finish(ctx context.Context, adapter string) (daemon.SyncResult, error) {
	var out daemon.SyncResult
	return out, c.call(ctx, http.MethodPost, "/v1/finish", FinishRequest{Adapter: adapter}, &out)
}

// Status runs Ops.Status in the Daemon.
func (c *Client) Status(ctx context.Context) (daemon.StatusResult, error) {
	var out daemon.StatusResult
	return out, c.call(ctx, http.MethodGet, "/v1/status", nil, &out)
}

// ConfirmShrink runs Ops.ConfirmShrink in the Daemon.
func (c *Client) ConfirmShrink(ctx context.Context, adapter, titleID string) (daemon.ConfirmResult, error) {
	var out daemon.ConfirmResult
	return out, c.call(ctx, http.MethodPost, "/v1/confirmations", ConfirmRequest{Adapter: adapter, TitleID: titleID}, &out)
}

// Prepare runs Ops.Prepare in the Daemon.
func (c *Client) Prepare(ctx context.Context, adapter string) (daemon.SyncResult, error) {
	var out daemon.SyncResult
	return out, c.call(ctx, http.MethodPost, "/v1/prepare", PrepareRequest{Adapter: adapter}, &out)
}

// Conflicts runs Ops.Conflicts in the Daemon.
func (c *Client) Conflicts(ctx context.Context) (daemon.ConflictsResult, error) {
	var out daemon.ConflictsResult
	return out, c.call(ctx, http.MethodGet, "/v1/conflicts", nil, &out)
}

// Resolve runs Ops.Resolve in the Daemon.
func (c *Client) Resolve(ctx context.Context, ref string) (daemon.ResolveResult, error) {
	var out daemon.ResolveResult
	return out, c.call(ctx, http.MethodPost, "/v1/resolutions", ResolveRequest{Version: ref}, &out)
}

// Later runs Ops.Later in the Daemon.
func (c *Client) Later(ctx context.Context, ref string) (daemon.LaterResult, error) {
	var out daemon.LaterResult
	return out, c.call(ctx, http.MethodPost, "/v1/postponements", LaterRequest{Ref: ref}, &out)
}

// History runs Ops.History in the Daemon.
func (c *Client) History(ctx context.Context, adapter, titleID string) (daemon.HistoryResult, error) {
	var out daemon.HistoryResult
	q := url.Values{"adapter": {adapter}, "title_id": {titleID}}
	return out, c.call(ctx, http.MethodGet, "/v1/history?"+q.Encode(), nil, &out)
}

// Restore runs Ops.Restore in the Daemon.
func (c *Client) Restore(ctx context.Context, adapter, titleID, ref string) (daemon.RestoreResult, error) {
	var out daemon.RestoreResult
	return out, c.call(ctx, http.MethodPost, "/v1/restorations", RestoreRequest{Adapter: adapter, TitleID: titleID, Version: ref}, &out)
}

// CreateAccount runs Ops.CreateAccount in the Daemon.
func (c *Client) CreateAccount(ctx context.Context, req daemon.AccountRequest) (daemon.AccountResult, error) {
	var out daemon.AccountResult
	return out, c.call(ctx, http.MethodPost, "/v1/account", req, &out)
}

// StartJoin runs Ops.StartJoin in the Daemon.
func (c *Client) StartJoin(ctx context.Context, req daemon.AccountRequest) (daemon.JoinStatus, error) {
	var out daemon.JoinStatus
	return out, c.call(ctx, http.MethodPost, "/v1/join", req, &out)
}

// JoinStatus runs Ops.JoinStatus in the Daemon.
func (c *Client) JoinStatus(ctx context.Context) (daemon.JoinStatus, error) {
	var out daemon.JoinStatus
	return out, c.call(ctx, http.MethodGet, "/v1/join", nil, &out)
}

// CancelJoin runs Ops.CancelJoin in the Daemon.
func (c *Client) CancelJoin(ctx context.Context) (daemon.JoinStatus, error) {
	var out daemon.JoinStatus
	return out, c.call(ctx, http.MethodDelete, "/v1/join", nil, &out)
}

// Pair runs Ops.Pair in the Daemon.
func (c *Client) Pair(ctx context.Context, code string) (daemon.PairResult, error) {
	var out daemon.PairResult
	return out, c.call(ctx, http.MethodPost, "/v1/approvals", ApprovalRequest{PairingCode: code}, &out)
}

// Devices runs Ops.Devices in the Daemon.
func (c *Client) Devices(ctx context.Context) (daemon.DevicesResult, error) {
	var out daemon.DevicesResult
	return out, c.call(ctx, http.MethodGet, "/v1/devices", nil, &out)
}

// RenameDevice runs Ops.RenameDevice in the Daemon.
func (c *Client) RenameDevice(ctx context.Context, ref, name string) (daemon.DeviceResult, error) {
	var out daemon.DeviceResult
	return out, c.call(ctx, http.MethodPost, "/v1/devices/rename", RenameRequest{Device: ref, Name: name}, &out)
}

// RemoveDevice runs Ops.RemoveDevice in the Daemon.
func (c *Client) RemoveDevice(ctx context.Context, ref string) (daemon.DeviceResult, error) {
	var out daemon.DeviceResult
	return out, c.call(ctx, http.MethodPost, "/v1/devices/remove", RemoveRequest{Device: ref}, &out)
}

// Unpair runs Ops.Unpair in the Daemon.
func (c *Client) Unpair(ctx context.Context) (daemon.UnpairResult, error) {
	var out daemon.UnpairResult
	return out, c.call(ctx, http.MethodPost, "/v1/devices/unpair", nil, &out)
}

// Catalog runs Ops.Catalog in the Daemon.
func (c *Client) Catalog(ctx context.Context) (daemon.CatalogResult, error) {
	var out daemon.CatalogResult
	return out, c.call(ctx, http.MethodGet, "/v1/catalog", nil, &out)
}

// Export runs Ops.Export in the Daemon.
func (c *Client) Export(ctx context.Context, out string) (daemon.ExportResult, error) {
	var res daemon.ExportResult
	return res, c.call(ctx, http.MethodPost, "/v1/exports", ExportRequest{Out: out}, &res)
}

// UpdateCheck runs Ops.UpdateCheck in the Daemon.
func (c *Client) UpdateCheck(ctx context.Context) (daemon.UpdateResult, error) {
	var out daemon.UpdateResult
	return out, c.call(ctx, http.MethodPost, "/v1/update/check", nil, &out)
}

// UpdateApply runs Ops.UpdateApply in the Daemon. Once a version is
// installed, the Daemon stops after this answer and starts again.
func (c *Client) UpdateApply(ctx context.Context) (daemon.UpdateResult, error) {
	var out daemon.UpdateResult
	return out, c.call(ctx, http.MethodPost, "/v1/update/apply", nil, &out)
}

// UpdateApplyWith runs Ops.UpdateApplyWith in the Daemon.
func (c *Client) UpdateApplyWith(ctx context.Context, opts daemon.UpdateOptions) (daemon.UpdateResult, error) {
	var out daemon.UpdateResult
	return out, c.call(ctx, http.MethodPost, "/v1/update/apply", opts, &out)
}

// SetAutoUpdate runs Ops.SetAutoUpdate in the Daemon.
func (c *Client) SetAutoUpdate(ctx context.Context, on bool) (daemon.UpdateState, error) {
	var out daemon.UpdateState
	return out, c.call(ctx, http.MethodPost, "/v1/update/settings", UpdateSettings{Automatic: &on}, &out)
}
