package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"runtime"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/protocol"
)

// NewAnonymous returns a client without a device token, for the public
// routes of the account (create an account, ask for a pairing code, collect
// its device token): it sends no Authorization header. hc nil means
// NewHTTPClient(); as with New, no redirect is followed. The wait token and
// the device token travel in the JSON bodies only, never in a path nor a
// query.
func NewAnonymous(serverURL string, hc *http.Client) (*Client, error) {
	base, err := ValidateServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	return &Client{base: base, http: withoutRedirects(hc), header: buildinfo.Client(runtime.GOOS, runtime.GOARCH)}, nil
}

// postJSON sends in as a JSON body and reads the answer into out, within
// the metadata time limit.
func (c *Client) postJSON(ctx context.Context, method, path string, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	return c.do(ctx, method, path, bytes.NewReader(raw), int64(len(raw)), "application/json", out)
}

// CreateAccount creates the account of a new Player with this Device as its
// first one (POST /v1/accounts, public). The answer holds the device token,
// shown once.
func (c *Client) CreateAccount(ctx context.Context, req protocol.AccountRequest) (protocol.AccountResponse, error) {
	var out protocol.AccountResponse
	err := c.postJSON(ctx, http.MethodPost, "/v1/accounts", req, &out)
	return out, err
}

// CreatePairing asks for a pairing code for this Device (POST /v1/pairings,
// public).
func (c *Client) CreatePairing(ctx context.Context, req protocol.PairingRequest) (protocol.PairingResponse, error) {
	var out protocol.PairingResponse
	err := c.postJSON(ctx, http.MethodPost, "/v1/pairings", req, &out)
	return out, err
}

// CollectPairing asks once whether the code of waitToken was approved
// (POST /v1/pairings/token, public): pending, or approved with the device
// token, given only once.
func (c *Client) CollectPairing(ctx context.Context, waitToken string) (protocol.PairingTokenResponse, error) {
	var out protocol.PairingTokenResponse
	if waitToken == "" {
		return out, errors.New("empty wait token")
	}
	err := c.postJSON(ctx, http.MethodPost, "/v1/pairings/token", protocol.PairingTokenRequest{WaitToken: waitToken}, &out)
	return out, err
}

// ApprovePairing approves, from this linked Device, the pairing code that a
// joining Device shows (POST /v1/pairings/approval).
func (c *Client) ApprovePairing(ctx context.Context, code string) (protocol.ApprovalResponse, error) {
	var out protocol.ApprovalResponse
	err := c.postJSON(ctx, http.MethodPost, "/v1/pairings/approval", protocol.ApprovalRequest{PairingCode: code}, &out)
	return out, err
}

// Devices lists the Devices of the Player (GET /v1/devices).
func (c *Client) Devices(ctx context.Context) (protocol.DevicesResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.DevicesResponse
	err := c.do(ctx, http.MethodGet, "/v1/devices", nil, -1, "", &out)
	return out, err
}

// RenameDevice gives a new name to a Device of the Player (PATCH
// /v1/devices/{device_id}).
func (c *Client) RenameDevice(ctx context.Context, deviceID, name string) (protocol.DeviceRecord, error) {
	var out protocol.DeviceRecord
	if deviceID == "" {
		return out, errors.New("empty device id")
	}
	err := c.postJSON(ctx, http.MethodPatch, "/v1/devices/"+url.PathEscape(deviceID), protocol.RenameDeviceRequest{Name: name}, &out)
	return out, err
}

// RemoveDevice removes a Device of the Player (DELETE
// /v1/devices/{device_id}): its token stops working; its Saves and Versions
// stay.
func (c *Client) RemoveDevice(ctx context.Context, deviceID string) (protocol.DeviceRecord, error) {
	var out protocol.DeviceRecord
	if deviceID == "" {
		return out, errors.New("empty device id")
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	err := c.do(ctx, http.MethodDelete, "/v1/devices/"+url.PathEscape(deviceID), nil, -1, "", &out)
	return out, err
}

// RemoveCurrentDevice removes the Device of the token (DELETE
// /v1/devices/current, story 6.3): its token stops working; its Saves and
// Versions stay.
func (c *Client) RemoveCurrentDevice(ctx context.Context) (protocol.DeviceRecord, error) {
	var out protocol.DeviceRecord
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	err := c.do(ctx, http.MethodDelete, "/v1/devices/current", nil, -1, "", &out)
	return out, err
}
