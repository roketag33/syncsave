package localapi

import (
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// ConsentRequest is the body of POST /v1/setup/consent.
type ConsentRequest struct {
	Consent *bool `json:"consent"`
}

// ChooseStorageRequest is the body of POST /v1/setup/storage.
type ChooseStorageRequest struct {
	Kind string `json:"kind"`
}

// setupExec gives the setup operations of the executor (story 4.5); an
// executor without them answers 404 not_found.
func (s *server) setupExec(w http.ResponseWriter) (daemon.SetupExecutor, bool) {
	se, ok := s.exec.(daemon.SetupExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon does not manage the setup of the application")
	}
	return se, ok
}

// setup serves GET /v1/setup.
func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	se, ok := s.setupExec(w)
	if !ok {
		return
	}
	res, err := se.Setup(r.Context())
	s.answer(w, res, err)
}

// setupConsent serves POST /v1/setup/consent: the agreement to the
// anonymous reports, or its withdrawal (INV-19).
func (s *server) setupConsent(w http.ResponseWriter, r *http.Request) {
	se, ok := s.setupExec(w)
	if !ok {
		return
	}
	var req ConsentRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Consent == nil {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give consent: true or false")
		return
	}
	res, err := se.SetReportsConsent(r.Context(), *req.Consent)
	s.answer(w, res, err)
}

// setupStorage serves POST /v1/setup/storage.
func (s *server) setupStorage(w http.ResponseWriter, r *http.Request) {
	se, ok := s.setupExec(w)
	if !ok {
		return
	}
	var req ChooseStorageRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := se.ChooseStorage(r.Context(), req.Kind)
	s.answer(w, res, err)
}

// setupLaunch serves POST /v1/setup/launch; it has no body.
func (s *server) setupLaunch(w http.ResponseWriter, r *http.Request) {
	se, ok := s.setupExec(w)
	if !ok {
		return
	}
	res, err := se.RecordFirstLaunch(r.Context())
	s.answer(w, res, err)
}

// setupDone serves POST /v1/setup/done; it has no body.
func (s *server) setupDone(w http.ResponseWriter, r *http.Request) {
	se, ok := s.setupExec(w)
	if !ok {
		return
	}
	res, err := se.FinishSetup(r.Context())
	s.answer(w, res, err)
}
