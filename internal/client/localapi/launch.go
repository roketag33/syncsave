package localapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// LaunchReleaseRequest is the body of POST /v1/launches/release: the launch
// whose wait ends (story 4.3).
type LaunchReleaseRequest struct {
	LaunchID string `json:"launch_id"`
}

// launchExec gives the launch operations of the executor (story 4.3); an
// executor without them answers 404 not_found.
func (s *server) launchExec(w http.ResponseWriter) (daemon.LaunchExecutor, bool) {
	le, ok := s.exec.(daemon.LaunchExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon does not wait for a choice before a game")
	}
	return le, ok
}

// startLaunch serves POST /v1/launches: the prepare of syncsave run, under
// the gate, and whether it waits for a choice of the player. The body may
// be empty: every emulator.
func (s *server) startLaunch(w http.ResponseWriter, r *http.Request) {
	le, ok := s.launchExec(w)
	if !ok {
		return
	}
	var req daemon.LaunchRequest
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := le.Launch(r.Context(), req)
	s.answer(w, res, err)
}

// launches serves GET /v1/launches: the launches that wait for a choice.
// The application reads it at each poll, which tells the Daemon it is open.
func (s *server) launches(w http.ResponseWriter, r *http.Request) {
	le, ok := s.launchExec(w)
	if !ok {
		return
	}
	res, err := le.Launches(r.Context())
	s.answer(w, res, err)
}

// launchState serves GET /v1/launches/state?launch_id=…
func (s *server) launchState(w http.ResponseWriter, r *http.Request) {
	le, ok := s.launchExec(w)
	if !ok {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "the query string cannot be read")
		return
	}
	id := strings.TrimSpace(q.Get("launch_id"))
	if id == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the launch_id query parameter")
		return
	}
	res, err := le.LaunchState(r.Context(), id)
	s.answer(w, res, err)
}

// releaseLaunch serves POST /v1/launches/release: the game of the launch
// starts with the save of this Device; the Conflict stays open (INV-18).
func (s *server) releaseLaunch(w http.ResponseWriter, r *http.Request) {
	le, ok := s.launchExec(w)
	if !ok {
		return
	}
	var req LaunchReleaseRequest
	if !decode(w, r, &req) {
		return
	}
	id := strings.TrimSpace(req.LaunchID)
	if id == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the launch_id to release")
		return
	}
	res, err := le.ReleaseLaunch(r.Context(), id)
	s.answer(w, res, err)
}
