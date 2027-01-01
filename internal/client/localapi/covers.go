package localapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/client/daemon"
)

// coversExec gives the operations of the covers; an executor without them
// answers 404 not_found.
func (s *server) coversExec(w http.ResponseWriter) (daemon.CoversExecutor, bool) {
	ce, ok := s.exec.(daemon.CoversExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon downloads no cover")
	}
	return ce, ok
}

// covers serves GET /v1/covers.
func (s *server) covers(w http.ResponseWriter, r *http.Request) {
	if ce, ok := s.coversExec(w); ok {
		res, err := ce.Covers(r.Context())
		s.answer(w, res, err)
	}
}

// setCovers serves POST /v1/covers.
func (s *server) setCovers(w http.ResponseWriter, r *http.Request) {
	ce, ok := s.coversExec(w)
	if !ok {
		return
	}
	var req daemon.CoversRequest
	if !decode(w, r, &req) {
		return
	}
	if req == (daemon.CoversRequest{}) || req.Language != "" && !covers.ValidLanguage(req.Language) {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give allowed, shown, or a language of two letters")
		return
	}
	res, err := ce.SetCovers(r.Context(), req)
	s.answer(w, res, err)
}

// removeCover serves POST /v1/covers/remove.
func (s *server) removeCover(w http.ResponseWriter, r *http.Request) {
	ce, ok := s.coversExec(w)
	if !ok {
		return
	}
	var req daemon.CoverRef
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Adapter) == "" || strings.TrimSpace(req.TitleID) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the adapter and the title_id of the game")
		return
	}
	res, err := ce.RemoveCover(r.Context(), req)
	s.answerLibrary(w, res, err)
}

var _ daemon.CoversExecutor = (*Client)(nil)

// Covers runs Ops.Covers in the Daemon.
func (c *Client) Covers(ctx context.Context) (daemon.CoversResult, error) {
	var out daemon.CoversResult
	return out, c.call(ctx, http.MethodGet, "/v1/covers", nil, &out)
}

// SetCovers runs Ops.SetCovers in the Daemon.
func (c *Client) SetCovers(ctx context.Context, req daemon.CoversRequest) (daemon.CoversResult, error) {
	var out daemon.CoversResult
	return out, c.call(ctx, http.MethodPost, "/v1/covers", req, &out)
}

// RemoveCover runs Ops.RemoveCover in the Daemon.
func (c *Client) RemoveCover(ctx context.Context, req daemon.CoverRef) (daemon.LibraryResult, error) {
	var out daemon.LibraryResult
	return out, c.call(ctx, http.MethodPost, "/v1/covers/remove", req, &out)
}
