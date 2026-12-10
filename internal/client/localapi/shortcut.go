package localapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// ShortcutRequest is the body of POST /v1/shortcuts/resolve: the 64-bit
// game id of a non-Steam shortcut, in decimal (story 5.1).
type ShortcutRequest struct {
	GameID string `json:"game_id"`
}

// resolveShortcut serves POST /v1/shortcuts/resolve: the emulator a
// shortcut of Steam runs (E05-REQ-10). It needs no enrolment.
func (s *server) resolveShortcut(w http.ResponseWriter, r *http.Request) {
	se, ok := s.exec.(daemon.ShortcutExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon does not link the shortcuts of Steam")
		return
	}
	var req ShortcutRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.GameID) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the game_id of the shortcut")
		return
	}
	res, err := se.ResolveShortcut(r.Context(), req.GameID)
	s.answer(w, res, err)
}

var _ daemon.ShortcutExecutor = (*Client)(nil)

// ResolveShortcut runs Ops.ResolveShortcut in the Daemon.
func (c *Client) ResolveShortcut(ctx context.Context, gameID string) (daemon.ShortcutResult, error) {
	var out daemon.ShortcutResult
	return out, c.call(ctx, http.MethodPost, "/v1/shortcuts/resolve", ShortcutRequest{GameID: gameID}, &out)
}
