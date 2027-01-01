package localapi

import (
	"context"
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// playExec gives the operations of the mark over the game; an executor without
// them answers 404 not_found.
func (s *server) playExec(w http.ResponseWriter) (daemon.PlayExecutor, bool) {
	pe, ok := s.exec.(daemon.PlayExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon knows nothing of the mark over a game")
	}
	return pe, ok
}

// play serves GET /v1/play.
func (s *server) play(w http.ResponseWriter, r *http.Request) {
	if pe, ok := s.playExec(w); ok {
		res, err := pe.PlayState(r.Context())
		s.answer(w, res, err)
	}
}

// sendPlayed serves POST /v1/play/send.
func (s *server) sendPlayed(w http.ResponseWriter, r *http.Request) {
	if pe, ok := s.playExec(w); ok {
		res, err := pe.SendPlayed(r.Context())
		s.answer(w, res, err)
	}
}

var _ daemon.PlayExecutor = (*Client)(nil)

// PlayState runs Ops.PlayState in the Daemon.
func (c *Client) PlayState(ctx context.Context) (daemon.PlayResult, error) {
	var out daemon.PlayResult
	return out, c.call(ctx, http.MethodGet, "/v1/play", nil, &out)
}

// SendPlayed runs Ops.SendPlayed in the Daemon.
func (c *Client) SendPlayed(ctx context.Context) (daemon.PlaySentResult, error) {
	var out daemon.PlaySentResult
	return out, c.call(ctx, http.MethodPost, "/v1/play/send", nil, &out)
}
