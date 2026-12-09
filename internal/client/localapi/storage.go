package localapi

import (
	"net/http"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// storageExec gives the storage operations of the executor; an executor
// without them answers 404 not_found.
func (s *server) storageExec(w http.ResponseWriter) (daemon.StorageExecutor, bool) {
	se, ok := s.exec.(daemon.StorageExecutor)
	if !ok {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "this daemon does not manage a storage of the player")
	}
	return se, ok
}

// connectStorage serves POST /v1/storage/connect. The password travels in
// the body only, never in the path or the query (E08-REQ-12).
func (s *server) connectStorage(w http.ResponseWriter, r *http.Request) {
	se, ok := s.storageExec(w)
	if !ok {
		return
	}
	var req daemon.StorageRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := se.ConnectStorage(r.Context(), req)
	s.answer(w, res, err)
}

// storageStatus serves GET /v1/storage; the answer never holds the
// password.
func (s *server) storageStatus(w http.ResponseWriter, r *http.Request) {
	se, ok := s.storageExec(w)
	if !ok {
		return
	}
	res, err := se.StorageStatus(r.Context())
	s.answer(w, res, err)
}

// reconnectStorage serves POST /v1/storage/reconnect; an empty body tests
// again the credential the Service keeps.
func (s *server) reconnectStorage(w http.ResponseWriter, r *http.Request) {
	se, ok := s.storageExec(w)
	if !ok {
		return
	}
	var req daemon.StorageRequest
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := se.ReconnectStorage(r.Context(), req)
	s.answer(w, res, err)
}
