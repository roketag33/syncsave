package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// ReportStorageRefusal tells the Service that the storage refused the
// credential whose digest is digest (protocol.StorageCredentialDigest), so
// that the web account space shows the storage in error (POST
// /v1/storage/refusal, story 8.4). The digest does not reveal the
// credential. The codes of the Service come back in a *ProblemError.
func (c *Client) ReportStorageRefusal(ctx context.Context, digest string) error {
	raw, err := json.Marshal(protocol.StorageRefusalRequest{CredentialDigest: digest})
	if err != nil {
		return err
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	resp, err := c.send(ctx, http.MethodPost, "/v1/storage/refusal", bytes.NewReader(raw), int64(len(raw)),
		"application/json", "application/json, "+protocol.MediaTypeProblem)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("POST /v1/storage/refusal: read answer: %w", err)
	}
	if resp.StatusCode >= 300 {
		return problemOf(resp, body)
	}
	return nil
}

// StorageKinds returns the kinds of storage the Player can connect on this
// Service (GET /v1/storage/kinds, story 8.2). An older Service answers 404.
func (c *Client) StorageKinds(ctx context.Context) ([]string, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.StorageKindsResponse
	err := c.do(ctx, http.MethodGet, "/v1/storage/kinds", nil, -1, "", &out)
	return out.Kinds, err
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
