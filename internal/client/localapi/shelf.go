package localapi

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// imageID is the form of the id of a picture: no other text goes further.
var imageID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// shelfExec gives the operations of the shelf; an executor without them
// answers 404 not_found.
func (s *server) shelfExec(w http.ResponseWriter) (daemon.ShelfExecutor, bool) {
	se, ok := s.exec.(daemon.ShelfExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon opens no game")
	}
	return se, ok
}

// gameImage serves GET /v1/game-images?image_id=…
func (s *server) gameImage(w http.ResponseWriter, r *http.Request) {
	se, ok := s.shelfExec(w)
	if !ok {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !imageID.MatchString(q.Get("image_id")) {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the image_id of a game of the library")
		return
	}
	res, err := se.GameImage(r.Context(), q.Get("image_id"))
	s.answerLibrary(w, res, err)
}

// openGame serves POST /v1/games/open.
func (s *server) openGame(w http.ResponseWriter, r *http.Request) {
	se, ok := s.shelfExec(w)
	if !ok {
		return
	}
	var req daemon.OpenGameRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Adapter) == "" || strings.TrimSpace(req.TitleID) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the adapter and the title_id of the game")
		return
	}
	res, err := se.OpenGame(r.Context(), req)
	s.answerLibrary(w, res, err)
}

var _ daemon.ShelfExecutor = (*Client)(nil)

// GameImage runs Ops.GameImage in the Daemon.
func (c *Client) GameImage(ctx context.Context, id string) (daemon.GameImage, error) {
	var out daemon.GameImage
	return out, c.call(ctx, http.MethodGet, "/v1/game-images?"+url.Values{"image_id": {id}}.Encode(), nil, &out)
}

// OpenGame runs Ops.OpenGame in the Daemon.
func (c *Client) OpenGame(ctx context.Context, req daemon.OpenGameRequest) (daemon.OpenGameResult, error) {
	var out daemon.OpenGameResult
	return out, c.call(ctx, http.MethodPost, "/v1/games/open", req, &out)
}
