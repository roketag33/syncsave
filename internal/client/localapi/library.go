package localapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// LibraryProfileRequest is the body of POST /v1/library/profiles: a Profile to
// create, without an id, else to name or archive.
type LibraryProfileRequest struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Archived bool   `json:"archived,omitempty"`
}

// UseProfileRequest is the body of POST /v1/library/profile: the Profile this
// device takes.
type UseProfileRequest struct {
	ID string `json:"id"`
}

// libraryStatuses are the HTTP statuses of the codes of the library.
// unknown_profile also names a profile of an emulator, a 400 of /v1/profiles.
var libraryStatuses = map[string]int{
	protocol.CodeTooManyProfiles:    http.StatusConflict,
	protocol.CodeMainProfile:        http.StatusConflict,
	daemon.CodeNotPlayed:            http.StatusConflict,
	daemon.CodeEmulatorOpen:         http.StatusConflict,
	daemon.CodeNotSent:              http.StatusConflict,
	daemon.CodeSharedCard:           http.StatusConflict,
	protocol.CodeUnknownProfile:     http.StatusNotFound,
	protocol.CodeUnknownPlaythrough: http.StatusNotFound,
	daemon.CodeUnknownAdapter:       http.StatusNotFound,
	daemon.CodeUnknownImage:         http.StatusNotFound,
}

func (s *server) answerLibrary(w http.ResponseWriter, v any, err error) {
	var opErr *daemon.OpError
	if errors.As(err, &opErr) {
		if status, ok := libraryStatuses[opErr.Code]; ok {
			writeProblem(w, status, opErr.Code, opErr.Message)
			return
		}
	}
	s.answer(w, v, err)
}

func (s *server) library(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Library(r.Context())
	s.answerLibrary(w, res, err)
}

func (s *server) putProfile(w http.ResponseWriter, r *http.Request) {
	var req LibraryProfileRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.PutProfile(r.Context(), protocol.Profile{ID: req.ID, Name: req.Name, Archived: req.Archived})
	s.answerLibrary(w, res, err)
}

func (s *server) useProfile(w http.ResponseWriter, r *http.Request) {
	var req UseProfileRequest
	if !decode(w, r, &req) {
		return
	}
	if req.ID == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the id of the profile")
		return
	}
	res, err := s.exec.UseProfile(r.Context(), req.ID)
	s.answerLibrary(w, res, err)
}

func (s *server) putPlaythrough(w http.ResponseWriter, r *http.Request) {
	var req daemon.PlaythroughRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Adapter) == "" || strings.TrimSpace(req.TitleID) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the adapter and the title_id of the game")
		return
	}
	res, err := s.exec.PutPlaythrough(r.Context(), req)
	s.answerLibrary(w, res, err)
}

// Library runs Ops.Library in the Daemon.
func (c *Client) Library(ctx context.Context) (daemon.LibraryResult, error) {
	var out daemon.LibraryResult
	return out, c.call(ctx, http.MethodGet, "/v1/library", nil, &out)
}

// PutProfile runs Ops.PutProfile in the Daemon.
func (c *Client) PutProfile(ctx context.Context, p protocol.Profile) (daemon.LibraryResult, error) {
	var out daemon.LibraryResult
	return out, c.call(ctx, http.MethodPost, "/v1/library/profiles", LibraryProfileRequest{ID: p.ID, Name: p.Name, Archived: p.Archived}, &out)
}

// UseProfile runs Ops.UseProfile in the Daemon.
func (c *Client) UseProfile(ctx context.Context, id string) (daemon.LibraryResult, error) {
	var out daemon.LibraryResult
	return out, c.call(ctx, http.MethodPost, "/v1/library/profile", UseProfileRequest{ID: id}, &out)
}

// PutPlaythrough runs Ops.PutPlaythrough in the Daemon.
func (c *Client) PutPlaythrough(ctx context.Context, req daemon.PlaythroughRequest) (daemon.LibraryResult, error) {
	var out daemon.LibraryResult
	return out, c.call(ctx, http.MethodPost, "/v1/library/playthroughs", req, &out)
}

// ResolveKeepBoth runs Ops.ResolveKeepBoth in the Daemon.
func (c *Client) ResolveKeepBoth(ctx context.Context, ref string) (daemon.ResolveResult, error) {
	var out daemon.ResolveResult
	return out, c.call(ctx, http.MethodPost, "/v1/resolutions", ResolveRequest{Version: ref, KeepBoth: true}, &out)
}
