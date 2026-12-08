package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// handleCatalog serves the signed catalogue of the highest version, byte
// for byte as published (E03-REQ-05). Its ETag is its catalog_version; a
// Daemon that already holds it gets 304. The Daemon checks the signature
// itself: the Service never rewrites an envelope.
func (s *server) handleCatalog(w http.ResponseWriter, r *http.Request, _ store.Device) {
	if s.catalogs == nil {
		s.problem(w, r, http.StatusNotFound, protocol.CodeCatalogNotFound, "no catalogue is published")
		return
	}
	rec, err := s.catalogs.LatestCatalog(r.Context())
	if errors.Is(err, store.ErrNoCatalog) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeCatalogNotFound, "no catalogue is published")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	etag := `"` + strconv.Itoa(rec.Version) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(rec.Envelope)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rec.Envelope)
}

// etagMatches reports whether an If-None-Match header names etag: "*", or
// a comma-separated list of entity tags compared weakly (RFC 9110 13.1.2).
func etagMatches(header, etag string) bool {
	for _, tag := range strings.Split(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == etag {
			return true
		}
	}
	return false
}
