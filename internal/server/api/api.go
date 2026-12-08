// Package api serves the synchronisation API of the Service under /v1
// (AD-23): device tokens, checked upload and download of Version archives,
// conditional commit of the Head (AD-06), the list of Saves, the changes
// feed (AD-17), the resolution of Conflicts (INV-5) and the history of a
// Save (AD-04). Every error is an RFC 9457 problem with a stable snake_case
// code (E02-REQ-19). Every request is filtered on the Player of its device
// token (E02-REQ-17). Prune and RunPruner prune the history and delete the
// archives no Version names any more.
//
// The routes are described by contracts/openapi/syncsave-v1.yaml.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// DefaultMaxVersionBytes caps a Version when Options.MaxVersionBytes is 0:
// 512 MiB, for the compressed archive and for the sum of the file sizes
// (AD-11).
const DefaultMaxVersionBytes = 512 << 20

const (
	// maxJSONBytes caps a JSON request body.
	maxJSONBytes = 64 << 10
	// uploadTimeout bounds reading and answering an archive upload.
	uploadTimeout = 10 * time.Minute
	// maxConcurrentUploads bounds the archives checked and stored at once:
	// each one holds a zstd decoder (window up to 8 MiB), a verifier
	// goroutine and a temporary file.
	maxConcurrentUploads = 3
	// uploadQueueWait bounds how long an upload waits for a free slot when
	// its request context does not end first; it then answers 503.
	uploadQueueWait = 30 * time.Second
)

// Store is the part of the database the API uses.
type Store interface {
	DeviceByToken(ctx context.Context, tokenSHA256 []byte) (store.Device, error)
	RecordBlob(ctx context.Context, playerID string, b store.BlobRecord) (bool, error)
	Blob(ctx context.Context, playerID, versionID string) (store.BlobRecord, error)
	Commit(ctx context.Context, in store.CommitInput) (store.CommitResult, error)
	Saves(ctx context.Context, playerID string) ([]protocol.SaveInfo, error)
	Resolve(ctx context.Context, in store.ResolveInput) (store.ResolveResult, error)
	Changes(ctx context.Context, playerID string, since int64) (protocol.ChangesResponse, error)
	History(ctx context.Context, playerID, saveID string) (protocol.HistoryResponse, error)
}

// Options configures the API.
type Options struct {
	Store Store
	// Blobs stores the archives. Nil disables synchronisation: every route
	// answers 503 sync_disabled.
	Blobs blob.Store
	// MaxVersionBytes caps a Version; 0 means DefaultMaxVersionBytes.
	MaxVersionBytes int64
	// Logger receives JSON logs; nil discards them.
	Logger *slog.Logger
	// Catalogs serves the signed catalogue of Adapters (E03-REQ-05). Nil:
	// GET /v1/catalog answers 404 catalog_not_found.
	Catalogs CatalogStore
}

// CatalogStore is the part of the database that serves the signed
// catalogue.
type CatalogStore interface {
	LatestCatalog(ctx context.Context) (store.CatalogRecord, error)
}

// Route is a method and an OpenAPI path.
type Route struct {
	Method string
	Path   string
}

var routes = []Route{
	{http.MethodGet, "/v1/device"},
	{http.MethodGet, "/v1/blobs/{version_id}"},
	{http.MethodPut, "/v1/blobs/{version_id}"},
	{http.MethodPost, "/v1/commits"},
	{http.MethodGet, "/v1/saves"},
	{http.MethodGet, "/v1/changes"},
	{http.MethodPost, "/v1/conflicts/{conflict_id}/resolution"},
	{http.MethodGet, "/v1/saves/{save_id}/versions"},
	{http.MethodGet, "/v1/catalog"},
}

// Routes lists the routes of the API, for the contract test.
func Routes() []Route { return slices.Clone(routes) }

type server struct {
	store Store
	blobs blob.Store
	max   int64
	log   *slog.Logger
	// uploads holds one token per archive being checked and stored.
	uploads chan struct{}
	// catalogs serves GET /v1/catalog; nil when none is configured.
	catalogs CatalogStore
}

type deviceHandler func(w http.ResponseWriter, r *http.Request, dev store.Device)

// New returns the handler of /v1. Mount it on "/v1/".
func New(opts Options) (http.Handler, error) {
	if opts.Blobs != nil && opts.Store == nil {
		return nil, errors.New("api: a store is required")
	}
	if opts.MaxVersionBytes < 0 {
		return nil, errors.New("api: negative MaxVersionBytes")
	}
	s := &server{store: opts.Store, blobs: opts.Blobs, max: opts.MaxVersionBytes, log: opts.Logger,
		uploads: make(chan struct{}, maxConcurrentUploads)}
	s.catalogs = opts.Catalogs
	if s.max == 0 {
		s.max = DefaultMaxVersionBytes
	}
	if s.log == nil {
		s.log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	s.log = s.log.With("component", "api")

	handlers := map[Route]deviceHandler{
		{http.MethodGet, "/v1/device"}:                              s.handleDevice,
		{http.MethodGet, "/v1/blobs/{version_id}"}:                  s.handleGetBlob,
		{http.MethodPut, "/v1/blobs/{version_id}"}:                  s.handlePutBlob,
		{http.MethodPost, "/v1/commits"}:                            s.handleCommit,
		{http.MethodGet, "/v1/saves"}:                               s.handleSaves,
		{http.MethodGet, "/v1/changes"}:                             s.handleChanges,
		{http.MethodPost, "/v1/conflicts/{conflict_id}/resolution"}: s.handleResolve,
		{http.MethodGet, "/v1/saves/{save_id}/versions"}:            s.handleHistory,
		{http.MethodGet, "/v1/catalog"}:                             s.handleCatalog,
	}
	if len(handlers) != len(routes) {
		return nil, errors.New("api: the handlers do not match the routes")
	}
	byPath := map[string]map[string]deviceHandler{}
	for _, rt := range routes {
		h, ok := handlers[rt]
		if !ok {
			return nil, fmt.Errorf("api: no handler for %s %s", rt.Method, rt.Path)
		}
		if byPath[rt.Path] == nil {
			byPath[rt.Path] = map[string]deviceHandler{}
		}
		byPath[rt.Path][rt.Method] = h
	}
	mux := http.NewServeMux()
	for path, methods := range byPath {
		mux.Handle(path, s.dispatch(methods))
	}
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeNotFound, "no such route")
	})

	var h http.Handler = mux
	h = s.recoverPanics(h)
	h = s.accessLog(h)
	h = web.WithRequestID(h)
	return h, nil
}

// dispatch routes a path by method: an unknown method is a 405 problem;
// then synchronisation must be enabled and the device token valid.
func (s *server) dispatch(methods map[string]deviceHandler) http.Handler {
	allowed := make([]string, 0, len(methods))
	for m := range methods {
		allowed = append(allowed, m)
	}
	sort.Strings(allowed)
	allow := strings.Join(allowed, ", ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, ok := methods[r.Method]
		if !ok {
			w.Header().Set("Allow", allow)
			s.problem(w, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed, "allowed: "+allow)
			return
		}
		if s.blobs == nil {
			s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "synchronisation is not configured on this Service")
			return
		}
		dev, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		h(w, r, dev)
	})
}

// authenticate resolves the bearer device token (E02-REQ-16). The token is
// never logged.
func (s *server) authenticate(w http.ResponseWriter, r *http.Request) (store.Device, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !found || !strings.EqualFold(scheme, "Bearer") || !wellFormedToken(token) {
		s.unauthorized(w, r)
		return store.Device{}, false
	}
	digest := HashDeviceToken(token)
	dev, err := s.store.DeviceByToken(r.Context(), digest[:])
	if errors.Is(err, store.ErrUnknownToken) {
		s.unauthorized(w, r)
		return store.Device{}, false
	}
	if err != nil {
		s.internalError(w, r, err)
		return store.Device{}, false
	}
	return dev, true
}

func (s *server) unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="syncsave"`)
	s.problem(w, r, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken, "missing or unknown device token")
}

// problem writes an RFC 9457 problem.
func (s *server) problem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	s.writeProblem(w, r, protocol.Problem{Status: status, Code: code, Detail: detail})
}

func (s *server) writeProblem(w http.ResponseWriter, _ *http.Request, p protocol.Problem) {
	p.Type = "about:blank"
	p.Title = http.StatusText(p.Status)
	h := w.Header()
	h.Set("Content-Type", protocol.MediaTypeProblem)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.LogAttrs(r.Context(), slog.LevelError, "internal error",
		slog.String("request_id", web.RequestID(r.Context())),
		slog.String("error", err.Error()),
	)
	s.problem(w, r, http.StatusInternalServerError, protocol.CodeInternalError, "")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// accessLog writes one JSON line per request: never the token nor the body.
func (s *server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		client := r.Header.Get(protocol.HeaderClient)
		if len(client) > 100 {
			client = client[:100]
		}
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("request_id", web.RequestID(r.Context())),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.bytes),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("client", client),
		)
	})
}

// recoverPanics turns a panic into a 500 problem.
func (s *server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			s.internalError(w, r, fmt.Errorf("panic: %v", rec))
		}()
		next.ServeHTTP(w, r)
	})
}
