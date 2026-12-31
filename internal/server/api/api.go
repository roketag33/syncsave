// Package api serves the synchronisation API of the Service under /v1
// (AD-23): device tokens, checked upload and download of Version archives,
// conditional commit of the Head (AD-06), the list of Saves, the changes
// feed (AD-17), the resolution of Conflicts (INV-5) and the history of a
// Save (AD-04). Every error is an RFC 9457 problem with a stable snake_case
// code (E02-REQ-19). Every request is filtered on the Player of its device
// token (E02-REQ-17). Prune and RunPruner prune the history and delete the
// archives no Version names any more.
//
// The account and pairing routes (E07) let a first Device create an account
// and the next ones join it by a pairing code, without a token; the Device
// routes list, rename and remove the Devices of the Player. Their limits
// per client address live in memory only.
//
// The storage routes (E08) keep the storage a Player connected for all their
// Devices: its application password is kept only sealed (Options.Sealer)
// and given back only to the Devices of that Player (INV-20). A Player with
// a storage of their own uploads no archive to the Service: a commit then
// declares the archive written to that storage.
//
// The library routes (AD-25) keep the Profiles of a Player, the Playthroughs
// of each Game and the active one, shared by all their Devices.
//
// The routes are described by contracts/openapi/syncsave-v1.yaml.
package api

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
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
	CreateAccount(ctx context.Context, in store.NewAccount) (store.Account, error)
	CreatePairing(ctx context.Context, in store.NewPairing) (store.Pairing, error)
	ApprovePairing(ctx context.Context, codeSHA256 []byte, approver store.Device, minLeft time.Duration) (store.PairingInfo, error)
	CollectPairing(ctx context.Context, waitSHA256, tokenSHA256 []byte) (store.Collected, error)
	Devices(ctx context.Context, playerID string) ([]store.DeviceDetails, error)
	RenameDevice(ctx context.Context, playerID, deviceID, name string) (store.DeviceDetails, error)
	RemoveDevice(ctx context.Context, playerID, deviceID, currentDeviceID string) (store.DeviceDetails, error)
	Entitlement(ctx context.Context, playerID, deviceID string) (store.Entitlement, error)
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
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed when they are the TCP peer, for the limits per client address
	// (SYNCSAVE_TRUSTED_PROXIES). Empty: the peer is the client.
	TrustedProxies []netip.Prefix
	// Now is the clock of the limits per client address; nil means
	// time.Now. Every other date comes from the store clock.
	Now func() time.Time
	// Catalogs serves the signed catalogue of Adapters (E03-REQ-05). Nil:
	// GET /v1/catalog answers 404 catalog_not_found.
	Catalogs CatalogStore
	// GameBindings keeps the confirmed game bindings of the Players (story
	// 3.3). Nil: GET and PUT /v1/game-bindings answer 503 sync_disabled.
	GameBindings GameBindingStore
	// Library keeps the Profiles and the Playthroughs of the Players
	// (AD-25). Nil uses Store when it has these methods; otherwise the
	// routes of /v1/library answer 503 sync_disabled.
	Library LibraryStore

	// LicenceKey signs the licence tokens of GET /v1/licence (AD-15); it is
	// read from a Docker secret. Nil: GET /v1/licence answers 503
	// licence_unavailable, and the refusals of new Versions still apply.
	LicenceKey ed25519.PrivateKey

	// Storage keeps the storage of the Players (E08). Nil: no Player has a
	// storage of their own, and GET and PUT /v1/storage answer 503
	// storage_encryption_unavailable.
	Storage StorageStore
	// Sealer seals the application passwords of the storages of the
	// Players (E08-REQ-06). Nil (no key configured): GET and PUT
	// /v1/storage answer 503 storage_encryption_unavailable; the rest of
	// /v1 is unaffected.
	Sealer *credentials.Sealer
	// Google is the OAuth client of the Service at Google (story 8.2). Nil:
	// Google Drive is not among the kinds of GET /v1/storage/kinds
	// (E08-REQ-47), and a Player who already keeps their archives there gets
	// 503 storage_unavailable.
	Google *storageoauth.Google

	// Purchases records the purchase references of the Devices (story
	// 7.4). Nil (no payment provider configured): POST /v1/purchases
	// answers 503 purchase_unavailable; the rest of /v1 is unaffected
	// (E07-REQ-46).
	Purchases PurchaseStore
	// Releases serves the signed manifest of the client binaries and the
	// files it names (story 4.1, E04-REQ-30). Nil: nothing is published,
	// and /v1/releases answers 404 release_not_found.
	Releases ReleaseStore

	// AccountWeb keeps the access links to the web account space and the
	// licence keys (story 7.3). Nil uses Store when it has these methods;
	// otherwise the three routes answer 503 sync_disabled.
	AccountWeb AccountWebStore
	// KeyAttempts counts the unknown licence keys per client address; the
	// web account space shares it (E07-REQ-75). Nil: the API keeps its
	// own, on the clock Now.
	KeyAttempts *web.AttemptLimiter
}

// CatalogStore is the part of the database that serves the signed
// catalogue: the highest version alone answers a 304, the envelope a 200.
type CatalogStore interface {
	LatestCatalogVersion(ctx context.Context) (int, error)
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
	{http.MethodPost, "/v1/accounts"},
	{http.MethodPost, "/v1/pairings"},
	{http.MethodPost, "/v1/pairings/token"},
	{http.MethodPost, "/v1/pairings/approval"},
	{http.MethodGet, "/v1/devices"},
	{http.MethodPatch, "/v1/devices/{device_id}"},
	{http.MethodDelete, "/v1/devices/{device_id}"},
	{http.MethodDelete, "/v1/devices/current"},
	{http.MethodGet, "/v1/catalog"},
	{http.MethodGet, "/v1/game-bindings"},
	{http.MethodPut, "/v1/game-bindings"},
	{http.MethodGet, "/v1/library"},
	{http.MethodPut, "/v1/library/profiles"},
	{http.MethodPut, "/v1/library/playthroughs"},
	{http.MethodPut, "/v1/library/active"},
	{http.MethodGet, "/v1/licence"},
	{http.MethodGet, "/v1/storage"},
	{http.MethodPut, "/v1/storage"},
	{http.MethodPost, "/v1/storage/refusal"},
	{http.MethodGet, "/v1/storage/kinds"},
	{http.MethodPost, "/v1/purchases"},
	{http.MethodGet, "/v1/releases/manifest"},
	{http.MethodGet, "/v1/releases/files/{name}"},
	{http.MethodPost, "/v1/account-links"},
	{http.MethodPost, "/v1/licence/key"},
	{http.MethodPost, "/v1/accounts/recovery"},
}

// publicRoutes need no device token: a Device without an account creates
// one, or joins one by a pairing code. They still answer 405 and 503
// sync_disabled like the others.
var publicRoutes = map[Route]bool{
	{http.MethodPost, "/v1/accounts"}:       true,
	{http.MethodPost, "/v1/pairings"}:       true,
	{http.MethodPost, "/v1/pairings/token"}: true,
	// A Device without an account gives a licence key (story 7.3).
	{http.MethodPost, "/v1/accounts/recovery"}: true,
	// The signed client binaries (story 4.1): the Daemon checks the
	// signature, the size and the SHA-256 itself.
	{http.MethodGet, "/v1/releases/manifest"}:     true,
	{http.MethodGet, "/v1/releases/files/{name}"}: true,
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
	// trusted are the proxies whose X-Forwarded-For is believed.
	trusted []netip.Prefix
	// forward warns once per process of an X-Forwarded-For from a peer
	// that is not in trusted.
	forward *web.ForwardWarning
	// now is the clock of the limiters.
	now func() time.Time
	// codes counts wrong pairing codes, accounts successful account
	// creations and pairings issued codes, per client address.
	codes, accounts, pairings *limiter
	// catalogs serves GET /v1/catalog; nil when none is configured.
	catalogs CatalogStore
	// games serves /v1/game-bindings; nil when none is configured.
	games GameBindingStore
	// library serves /v1/library; nil disables its routes.
	library LibraryStore
	// licenceKey signs GET /v1/licence; nil when none is configured.
	licenceKey ed25519.PrivateKey
	// storage keeps the storages of the Players and sealer seals their
	// passwords; either nil disables GET and PUT /v1/storage.
	storage StorageStore
	google  *storageoauth.Google
	sealer  *credentials.Sealer
	// purchases records the purchase references; nil without a payment
	// provider.
	purchases PurchaseStore
	// releases serves /v1/releases; nil when nothing is published.
	releases ReleaseStore
	// accountWeb keeps the access links and the licence keys; nil disables
	// their routes. keys counts the unknown licence keys per address.
	accountWeb AccountWebStore
	keys       *web.AttemptLimiter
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
	for _, p := range opts.TrustedProxies {
		if !p.IsValid() {
			return nil, errors.New("api: invalid trusted proxy prefix")
		}
	}
	if opts.LicenceKey != nil && len(opts.LicenceKey) != ed25519.PrivateKeySize {
		return nil, errors.New("api: invalid licence key")
	}
	s := &server{store: opts.Store, blobs: opts.Blobs, max: opts.MaxVersionBytes, log: opts.Logger,
		uploads: make(chan struct{}, maxConcurrentUploads),
		trusted: slices.Clone(opts.TrustedProxies), now: opts.Now,
		forward:  web.UntrustedForwardWarning(),
		codes:    newLimiter(maxWrongCodesPerHour),
		accounts: newLimiter(maxAccountsPerHour),
		pairings: newLimiter(maxPairingsPerHour),
		catalogs: opts.Catalogs,
		games:    opts.GameBindings,
		// The key is copied: the caller may wipe its own slice.
		licenceKey: slices.Clone(opts.LicenceKey),
		storage:    opts.Storage,
		google:     opts.Google,
		sealer:     opts.Sealer,
		purchases:  opts.Purchases,
		releases:   opts.Releases,
	}
	if s.max == 0 {
		s.max = DefaultMaxVersionBytes
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.accountWeb = opts.AccountWeb
	if s.accountWeb == nil {
		if aw, ok := opts.Store.(AccountWebStore); ok {
			s.accountWeb = aw
		}
	}
	s.library = opts.Library
	if s.library == nil {
		if lib, ok := opts.Store.(LibraryStore); ok {
			s.library = lib
		}
	}
	s.keys = opts.KeyAttempts
	if s.keys == nil {
		s.keys = web.NewAttemptLimiter(web.MaxWrongAttemptsPerHour, s.now)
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
		{http.MethodPost, "/v1/accounts"}:                           s.handleCreateAccount,
		{http.MethodPost, "/v1/pairings"}:                           s.handleCreatePairing,
		{http.MethodPost, "/v1/pairings/token"}:                     s.handleCollectPairing,
		{http.MethodPost, "/v1/pairings/approval"}:                  s.handleApprovePairing,
		{http.MethodGet, "/v1/devices"}:                             s.handleDevices,
		{http.MethodPatch, "/v1/devices/{device_id}"}:               s.handleRenameDevice,
		{http.MethodDelete, "/v1/devices/{device_id}"}:              s.handleRemoveDevice,
		{http.MethodDelete, "/v1/devices/current"}:                  s.handleRemoveCurrentDevice,
		{http.MethodGet, "/v1/catalog"}:                             s.handleCatalog,
		{http.MethodGet, "/v1/game-bindings"}:                       s.handleGetGameBindings,
		{http.MethodPut, "/v1/game-bindings"}:                       s.handlePutGameBinding,
		{http.MethodGet, "/v1/library"}:                             s.handleGetLibrary,
		{http.MethodPut, "/v1/library/profiles"}:                    s.handlePutProfile,
		{http.MethodPut, "/v1/library/playthroughs"}:                s.handlePutPlaythrough,
		{http.MethodPut, "/v1/library/active"}:                      s.handlePutActive,
		{http.MethodGet, "/v1/licence"}:                             s.handleLicence,
		{http.MethodGet, "/v1/storage"}:                             s.handleGetStorage,
		{http.MethodPut, "/v1/storage"}:                             s.handlePutStorage,
		{http.MethodPost, "/v1/storage/refusal"}:                    s.handleStorageRefusal,
		{http.MethodGet, "/v1/storage/kinds"}:                       s.handleStorageKinds,
		{http.MethodPost, "/v1/purchases"}:                          s.handlePurchase,
		{http.MethodGet, "/v1/releases/manifest"}:                   s.handleReleaseManifest,
		{http.MethodGet, "/v1/releases/files/{name}"}:               s.handleReleaseFile,
		{http.MethodPost, "/v1/account-links"}:                      s.handleAccountLink,
		{http.MethodPost, "/v1/licence/key"}:                        s.handleLicenceKey,
		{http.MethodPost, "/v1/accounts/recovery"}:                  s.handleRecovery,
	}
	if len(handlers) != len(routes) {
		return nil, errors.New("api: the handlers do not match the routes")
	}
	byPath := map[string]map[string]deviceHandler{}
	public := map[string]map[string]bool{}
	for _, rt := range routes {
		h, ok := handlers[rt]
		if !ok {
			return nil, fmt.Errorf("api: no handler for %s %s", rt.Method, rt.Path)
		}
		if byPath[rt.Path] == nil {
			byPath[rt.Path] = map[string]deviceHandler{}
			public[rt.Path] = map[string]bool{}
		}
		byPath[rt.Path][rt.Method] = h
		public[rt.Path][rt.Method] = publicRoutes[rt]
	}
	mux := http.NewServeMux()
	for path, methods := range byPath {
		mux.Handle(path, s.dispatch(methods, public[path]))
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
// then synchronisation must be enabled and, unless the method is public on
// this path, the device token valid. A public handler gets the zero Device.
func (s *server) dispatch(methods map[string]deviceHandler, public map[string]bool) http.Handler {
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
		if public[r.Method] {
			h(w, r, store.Device{})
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
