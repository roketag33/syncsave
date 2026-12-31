package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// LibraryStore is the part of the database that keeps the Profiles, the
// Playthroughs and the active ones of the Players (AD-25).
type LibraryStore interface {
	Library(ctx context.Context, playerID string, known *int64) (*protocol.Library, error)
	PutProfile(ctx context.Context, playerID string, p protocol.Profile) (protocol.Library, error)
	PutPlaythrough(ctx context.Context, playerID string, p protocol.Playthrough) (protocol.Library, error)
	PutActive(ctx context.Context, playerID string, a protocol.ActivePlaythrough) (protocol.Library, error)
}

// handleGetLibrary answers GET /v1/library?revision=<N> (AD-25): the library
// of the Player of the token, or 204 when N is its revision. Any other N,
// even one the Service has not reached, gets the library: after a restored
// database, a Device reads it again.
func (s *server) handleGetLibrary(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.library == nil {
		s.libraryDisabled(w, r)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "malformed query string")
		return
	}
	var known *int64
	if values, ok := query["revision"]; ok {
		n, ok := parseCursor(values)
		if !ok {
			s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "revision must be an integer of 0 or more")
			return
		}
		known = &n
	}
	lib, err := s.library.Library(r.Context(), dev.PlayerID, known)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if lib == nil {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, lib)
}

// handlePutProfile answers PUT /v1/library/profiles: creates, names or
// archives a Profile.
func (s *server) handlePutProfile(w http.ResponseWriter, r *http.Request, dev store.Device) {
	putLibrary(s, w, r, dev, "the body must be a JSON profile", LibraryStore.PutProfile)
}

// handlePutPlaythrough answers PUT /v1/library/playthroughs: creates, names
// or archives a Playthrough.
func (s *server) handlePutPlaythrough(w http.ResponseWriter, r *http.Request, dev store.Device) {
	putLibrary(s, w, r, dev, "the body must be a JSON playthrough", LibraryStore.PutPlaythrough)
}

// handlePutActive answers PUT /v1/library/active: chooses the Playthrough of
// a Game that every Device on the Profile opens.
func (s *server) handlePutActive(w http.ResponseWriter, r *http.Request, dev store.Device) {
	putLibrary(s, w, r, dev, "the body must be a JSON active playthrough", LibraryStore.PutActive)
}

// putLibrary decodes strictly and validates the body of a write to the
// library, applies it by put and answers the whole library. The client
// creates the ids: a write sent again after a lost answer changes nothing.
func putLibrary[T interface{ Validate() error }](s *server, w http.ResponseWriter, r *http.Request, dev store.Device, detail string,
	put func(LibraryStore, context.Context, string, T) (protocol.Library, error)) {
	if s.library == nil {
		s.libraryDisabled(w, r)
		return
	}
	var in T
	if !s.decodeStrictJSON(w, r, &in, detail) {
		return
	}
	if err := in.Validate(); err != nil {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, err.Error())
		return
	}
	lib, err := put(s.library, r.Context(), dev.PlayerID, in)
	if err != nil {
		s.libraryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, lib)
}

// libraryError answers a refused write: 404 for an entry the Player does
// not have, 409 for a rule of the library.
func (s *server) libraryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrUnknownProfile):
		s.problem(w, r, http.StatusNotFound, protocol.CodeUnknownProfile, "the Player has no such profile")
	case errors.Is(err, store.ErrUnknownPlaythrough):
		s.problem(w, r, http.StatusNotFound, protocol.CodeUnknownPlaythrough, "this Game has no such playthrough in this profile, or it is archived")
	case errors.Is(err, store.ErrLibraryIDTaken):
		s.problem(w, r, http.StatusConflict, protocol.CodeLibraryIDTaken, "the id names another entry of the account")
	case errors.Is(err, store.ErrTooManyProfiles):
		s.problem(w, r, http.StatusConflict, protocol.CodeTooManyProfiles, "the Player already has the largest number of profiles")
	case errors.Is(err, store.ErrTooManyPlaythroughs):
		s.problem(w, r, http.StatusConflict, protocol.CodeTooManyPlaythroughs, "this Game already has the largest number of playthroughs")
	case errors.Is(err, store.ErrMainProfile):
		s.problem(w, r, http.StatusConflict, protocol.CodeMainProfile, "the main profile cannot be archived")
	default:
		s.internalError(w, r, err)
	}
}

func (s *server) libraryDisabled(w http.ResponseWriter, r *http.Request) {
	s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "the library is not configured on this Service")
}
