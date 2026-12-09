package service

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// GameBindings lists the confirmed game bindings of the Player (GET
// /v1/game-bindings, story 3.3). A missing list reads as empty.
func (c *Client) GameBindings(ctx context.Context) (protocol.GameBindingsResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.GameBindingsResponse
	err := c.do(ctx, http.MethodGet, "/v1/game-bindings", nil, -1, "", &out)
	if err == nil && out.Bindings == nil {
		out.Bindings = []protocol.GameBindingRecord{}
	}
	return out, err
}

// PutGameBinding keeps a binding the player confirmed on this Device (PUT
// /v1/game-bindings): it replaces the binding of the same reference.
func (c *Client) PutGameBinding(ctx context.Context, b protocol.GameBinding) (protocol.GameBindingRecord, error) {
	var out protocol.GameBindingRecord
	err := c.postJSON(ctx, http.MethodPut, "/v1/game-bindings", b, &out)
	return out, err
}
