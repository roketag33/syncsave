package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/releases"
	"github.com/roketag33/syncsave/internal/server/store"
)

// releaseDownloadTimeout bounds the answer of one binary, beyond the write
// timeout of the server.
const releaseDownloadTimeout = 30 * time.Minute

// ReleaseStore serves the published client binaries (AD-24, story 4.1):
// the signed manifest and the files it names. internal/server/releases
// implements it on a folder mounted read-only.
type ReleaseStore interface {
	// Manifest returns the exact bytes of the published envelope;
	// releases.ErrNotFound when nothing is published.
	Manifest(ctx context.Context) ([]byte, error)
	// Open opens a file that the published manifest names, with its size;
	// releases.ErrNotFound when the manifest names no such file or the
	// file is missing.
	Open(ctx context.Context, name string) (io.ReadSeekCloser, int64, error)
}

// handleReleaseManifest serves the signed manifest of the client binaries,
// byte for byte as published (E04-REQ-30). Public: a Daemon checks for an
// update before anything else, and the Service never rewrites the envelope
// nor checks its signature, which the Daemon checks itself.
func (s *server) handleReleaseManifest(w http.ResponseWriter, r *http.Request, _ store.Device) {
	if s.releases == nil {
		s.problem(w, r, http.StatusNotFound, protocol.CodeReleaseNotFound, "no release is published")
		return
	}
	env, err := s.releases.Manifest(r.Context())
	if errors.Is(err, releases.ErrNotFound) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeReleaseNotFound, "no release is published")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(env)))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(env)
}

// handleReleaseFile serves a binary that the published manifest names
// (E04-REQ-30), as it is: the Daemon checks its size and its SHA-256
// against the signed manifest before it installs anything. A Range request
// gets the part it asks for (206). No date is sent nor compared: there is
// no Last-Modified, and If-Modified-Since is ignored (INV-16).
func (s *server) handleReleaseFile(w http.ResponseWriter, r *http.Request, _ store.Device) {
	if s.releases == nil {
		s.problem(w, r, http.StatusNotFound, protocol.CodeReleaseNotFound, "no release is published")
		return
	}
	f, _, err := s.releases.Open(r.Context(), r.PathValue("name"))
	if errors.Is(err, releases.ErrNotFound) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeReleaseNotFound, "the published release names no such file")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	defer f.Close()
	// A binary may take longer than the server timeouts: an installer over
	// the upload link of the home connection of roketlab. The Daemon gives
	// it the same 30 minutes.
	// The read deadline moves too: when it passes, the server cancels the
	// context of the request, which ends the reads of the file.
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(releaseDownloadTimeout)
	_ = rc.SetReadDeadline(deadline)  // not supported by every writer (tests)
	_ = rc.SetWriteDeadline(deadline) // idem
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	// ServeContent sets Content-Length (of the whole file or of the range)
	// and Accept-Ranges; the empty name and the zero time keep it from
	// guessing a type or sending a date.
	http.ServeContent(w, r, "", time.Time{}, f)
}
