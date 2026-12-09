package localapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// GameRefRequest is the body of POST /v1/games/ignore and
// /v1/games/unignore: a Save reference, in a system when several systems
// have it.
type GameRefRequest struct {
	System string `json:"system,omitempty"`
	Ref    string `json:"ref"`
}

// gameStatuses are the HTTP statuses of the codes of story 3.3.
var gameStatuses = map[string]int{
	daemon.CodeGameNotFound:      http.StatusNotFound,
	daemon.CodeAmbiguousGame:     http.StatusConflict,
	daemon.CodeGameIdentityFixed: http.StatusConflict,
	daemon.CodeGameNotToConfirm:  http.StatusConflict,
}

// answerGame is answer with the statuses of the codes of story 3.3.
func (s *server) answerGame(w http.ResponseWriter, v any, err error) {
	var opErr *daemon.OpError
	if errors.As(err, &opErr) {
		if status, ok := gameStatuses[opErr.Code]; ok {
			writeProblem(w, status, opErr.Code, opErr.Message)
			return
		}
	}
	s.answer(w, v, err)
}

func (s *server) games(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Games(r.Context())
	s.answerGame(w, res, err)
}

func (s *server) confirmGame(w http.ResponseWriter, r *http.Request) {
	var req daemon.GameRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Ref) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the ref of the game to confirm")
		return
	}
	res, err := s.exec.ConfirmGame(r.Context(), req)
	s.answerGame(w, res, err)
}

func (s *server) ignoreGame(w http.ResponseWriter, r *http.Request) {
	ref, ok := decodeGameRef(w, r)
	if !ok {
		return
	}
	res, err := s.exec.IgnoreGame(r.Context(), ref)
	s.answerGame(w, res, err)
}

func (s *server) unignoreGame(w http.ResponseWriter, r *http.Request) {
	ref, ok := decodeGameRef(w, r)
	if !ok {
		return
	}
	res, err := s.exec.UnignoreGame(r.Context(), ref)
	s.answerGame(w, res, err)
}

func decodeGameRef(w http.ResponseWriter, r *http.Request) (daemon.GameRef, bool) {
	var req GameRefRequest
	if !decode(w, r, &req) {
		return daemon.GameRef{}, false
	}
	if strings.TrimSpace(req.Ref) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the ref of the game")
		return daemon.GameRef{}, false
	}
	return daemon.GameRef{System: req.System, Ref: req.Ref}, true
}

// Games lists the Games of the Saves of the device.
func (c *Client) Games(ctx context.Context) (daemon.GamesResult, error) {
	var out daemon.GamesResult
	return out, c.call(ctx, http.MethodGet, "/v1/games", nil, &out)
}

// ConfirmGame confirms, and may name, the Game of a Save.
func (c *Client) ConfirmGame(ctx context.Context, req daemon.GameRequest) (daemon.GameResult, error) {
	var out daemon.GameResult
	return out, c.call(ctx, http.MethodPost, "/v1/games/confirm", req, &out)
}

// IgnoreGame ignores a Game to confirm on this device.
func (c *Client) IgnoreGame(ctx context.Context, ref daemon.GameRef) (daemon.GameResult, error) {
	var out daemon.GameResult
	return out, c.call(ctx, http.MethodPost, "/v1/games/ignore", GameRefRequest(ref), &out)
}

// UnignoreGame undoes IgnoreGame.
func (c *Client) UnignoreGame(ctx context.Context, ref daemon.GameRef) (daemon.GamesResult, error) {
	var out daemon.GamesResult
	return out, c.call(ctx, http.MethodPost, "/v1/games/unignore", GameRefRequest(ref), &out)
}
