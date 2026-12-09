package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// errInvalidStorageAnswer replaces a decoding error of an answer that holds
// the storage password: a JSON error may quote a piece of it.
var errInvalidStorageAnswer = errors.New("GET /v1/storage: invalid answer")

// PutStorage hands the storage credential of the Player, tested by this
// Device, to the Service, which seals it for the other Devices of the
// Player (PUT /v1/storage). The codes of the Service come back as they are
// in a *ProblemError.
func (c *Client) PutStorage(ctx context.Context, req protocol.StorageConnectRequest) (protocol.StorageInfo, error) {
	var out protocol.StorageInfo
	err := c.postJSON(ctx, http.MethodPut, "/v1/storage", req, &out)
	return out, err
}

// GetStorage returns the storage credential of the Player (GET
// /v1/storage); a Player without storage gets a *ProblemError with the code
// storage_not_connected.
func (c *Client) GetStorage(ctx context.Context) (protocol.StorageCredential, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.StorageCredential
	err := c.do(ctx, http.MethodGet, "/v1/storage", nil, -1, "", &out)
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typ) {
		return protocol.StorageCredential{}, errInvalidStorageAnswer
	}
	return out, err
}
