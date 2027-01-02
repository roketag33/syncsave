// Package localapi is the local API of the Daemon (E02-REQ-20): HTTP on a
// loopback address only, every call authenticated by a bearer token that
// the Daemon writes in its state folder. The CLI uses it while a Daemon
// holds the state folder. Errors are RFC 9457 problems, like the /v1 API of
// the Service.
package localapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Files the Daemon writes in its state folder while it serves.
const (
	AddrFile  = "localapi.addr"
	TokenFile = "localapi.token"
)

// DefaultAddr is the default listen address of the local API: a free port
// of 127.0.0.1, chosen by the OS at each start. The Daemon writes the
// address it got in AddrFile, where the CLI reads it.
const DefaultAddr = "127.0.0.1:0"

// Error codes of the local API itself; operation errors keep the codes of
// package daemon.
const (
	CodeInvalidLocalToken = "invalid_local_token"
	CodeForbiddenHost     = "forbidden_host"
	CodeNotFound          = "not_found"
	CodeMethodNotAllowed  = "method_not_allowed"
	CodeRequestTooLarge   = "request_too_large"
	CodeInternalError     = "internal_error"
)

const maxBodyBytes = 64 << 10

// Route is a method and a path of the local API.
type Route struct {
	Method string
	Path   string
}

var routes = []Route{
	{http.MethodPost, "/v1/scan"},
	{http.MethodPost, "/v1/profiles"},
	{http.MethodPost, "/v1/links"},
	{http.MethodPost, "/v1/enroll"},
	{http.MethodPost, "/v1/push"},
	{http.MethodPost, "/v1/sync"},
	{http.MethodPost, "/v1/finish"},
	{http.MethodGet, "/v1/status"},
	{http.MethodPost, "/v1/confirmations"},
	{http.MethodGet, "/v1/saves"},
	{http.MethodPost, "/v1/prepare"},
	{http.MethodGet, "/v1/conflicts"},
	{http.MethodPost, "/v1/resolutions"},
	{http.MethodPost, "/v1/postponements"},
	{http.MethodGet, "/v1/history"},
	{http.MethodPost, "/v1/restorations"},
	{http.MethodPost, "/v1/account"},
	{http.MethodPost, "/v1/join"},
	{http.MethodGet, "/v1/join"},
	{http.MethodDelete, "/v1/join"},
	{http.MethodPost, "/v1/approvals"},
	{http.MethodGet, "/v1/devices"},
	{http.MethodPost, "/v1/devices/rename"},
	{http.MethodPost, "/v1/devices/remove"},
	{http.MethodPost, "/v1/devices/unpair"},
	{http.MethodGet, "/v1/catalog"},
	{http.MethodGet, "/v1/library"},
	{http.MethodPost, "/v1/library/profiles"},
	{http.MethodPost, "/v1/library/profile"},
	{http.MethodPost, "/v1/library/playthroughs"},
	{http.MethodGet, "/v1/games"},
	{http.MethodGet, "/v1/game-images"},
	{http.MethodGet, "/v1/covers"},
	{http.MethodPost, "/v1/covers"},
	{http.MethodPost, "/v1/covers/remove"},
	{http.MethodPost, "/v1/games/open"},
	{http.MethodPost, "/v1/games/confirm"},
	{http.MethodPost, "/v1/games/ignore"},
	{http.MethodPost, "/v1/games/unignore"},
	{http.MethodPost, "/v1/exports"},
	{http.MethodPost, "/v1/storage/connect"},
	{http.MethodGet, "/v1/storage"},
	{http.MethodPost, "/v1/storage/reconnect"},
	{http.MethodPost, "/v1/purchases"},
	{http.MethodPost, "/v1/account/link"},
	{http.MethodPost, "/v1/licence/key"},
	{http.MethodPost, "/v1/update/check"},
	{http.MethodPost, "/v1/update/apply"},
	{http.MethodPost, "/v1/update/settings"},
	{http.MethodPost, "/v1/launches"},
	{http.MethodGet, "/v1/launches"},
	{http.MethodGet, "/v1/launches/state"},
	{http.MethodPost, "/v1/launches/release"},
	{http.MethodGet, "/v1/play"},
	{http.MethodPost, "/v1/play/send"},
	{http.MethodPost, "/v1/shortcuts/resolve"},
	{http.MethodGet, "/v1/setup"},
	{http.MethodPost, "/v1/setup/consent"},
	{http.MethodPost, "/v1/setup/storage"},
	{http.MethodPost, "/v1/setup/launch"},
	{http.MethodPost, "/v1/setup/done"},
}

// Routes returns the routes of the local API.
func Routes() []Route { return slices.Clone(routes) }

// ProfileRequest is the body of POST /v1/profiles.
type ProfileRequest struct {
	Adapter string `json:"adapter"`
	Profile string `json:"profile"`
}

// LinkRequest is the body of POST /v1/links. Path is absolute.
type LinkRequest struct {
	Adapter string `json:"adapter"`
	Path    string `json:"path"`
}

// FinishRequest is the body of POST /v1/finish, which may be empty: no
// adapter means every emulator.
type FinishRequest struct {
	Adapter string `json:"adapter"`
}

// ConfirmRequest is the body of POST /v1/confirmations: the player confirms
// that the current Version of a save much smaller than before is to be
// sent.
type ConfirmRequest struct {
	Adapter string `json:"adapter"`
	TitleID string `json:"title_id"`
}

// EnrollRequest is the body of POST /v1/enroll.
type EnrollRequest struct {
	ServerURL string `json:"server_url"`
	Token     string `json:"token"`
}

// PrepareRequest is the body of POST /v1/prepare, which may be empty: no
// adapter means every emulator.
type PrepareRequest struct {
	Adapter string `json:"adapter"`
}

// ResolveRequest is the body of POST /v1/resolutions: the Version to keep,
// its full id or a hex prefix of 8 characters or more, with or without
// "sha256:".
type ResolveRequest struct {
	Version string `json:"version"`
	// KeepBoth gives each other Version a Playthrough of its own (AD-25).
	KeepBoth bool `json:"keep_both,omitempty"`
}

// LaterRequest is the body of POST /v1/postponements, which may be empty: no
// ref (a Version or a Conflict id) means every open Conflict.
type LaterRequest struct {
	Ref string `json:"ref"`
}

// RestoreRequest is the body of POST /v1/restorations: the Save, by its
// emulator and title id, and the Version to make the Head again.
type RestoreRequest struct {
	Adapter string `json:"adapter"`
	TitleID string `json:"title_id"`
	Version string `json:"version"`
}

// ApprovalRequest is the body of POST /v1/approvals: the pairing code that
// a joining Device shows.
type ApprovalRequest struct {
	PairingCode string `json:"pairing_code"`
}

// RenameRequest is the body of POST /v1/devices/rename: the Device, by its
// full id or a prefix of 8 characters or more, and its new name.
type RenameRequest struct {
	Device string `json:"device"`
	Name   string `json:"name"`
}

// RemoveRequest is the body of POST /v1/devices/remove: the Device, by its
// full id or a prefix of 8 characters or more.
type RemoveRequest struct {
	Device string `json:"device"`
}

// ExportRequest is the body of POST /v1/exports: the folder, absolute and
// absent or empty, that receives the Head of every Save (story 7.2).
type ExportRequest struct {
	Out string `json:"out"`
}

// CheckAddr refuses a listen address that is not a loopback IP address with
// a port. "localhost" is read as 127.0.0.1.
func CheckAddr(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("listen address %q: %w", addr, err)
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("listen address %q is not a loopback address (127.0.0.1 or [::1])", addr)
	}
	return net.JoinHostPort(ip.String(), port), nil
}

// Listen opens the listener of the local API on a loopback address only.
func Listen(addr string) (net.Listener, error) {
	checked, err := CheckAddr(addr)
	if err != nil {
		return nil, err
	}
	return net.Listen("tcp", checked)
}

// NewToken returns a random local API token: 32 bytes in hex.
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Handler serves the local API for exec.
func Handler(exec daemon.Executor, token string, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &server{exec: exec, token: token, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/scan", s.method(http.MethodPost, s.scan))
	mux.HandleFunc("/v1/profiles", s.method(http.MethodPost, s.profiles))
	mux.HandleFunc("/v1/links", s.method(http.MethodPost, s.links))
	mux.HandleFunc("/v1/enroll", s.method(http.MethodPost, s.enroll))
	mux.HandleFunc("/v1/push", s.method(http.MethodPost, s.push))
	mux.HandleFunc("/v1/sync", s.method(http.MethodPost, s.sync))
	mux.HandleFunc("/v1/finish", s.method(http.MethodPost, s.finish))
	mux.HandleFunc("/v1/status", s.method(http.MethodGet, s.status))
	mux.HandleFunc("/v1/confirmations", s.method(http.MethodPost, s.confirm))
	mux.HandleFunc("/v1/saves", s.method(http.MethodGet, s.saves))
	mux.HandleFunc("/v1/prepare", s.method(http.MethodPost, s.prepare))
	mux.HandleFunc("/v1/conflicts", s.method(http.MethodGet, s.conflicts))
	mux.HandleFunc("/v1/resolutions", s.method(http.MethodPost, s.resolve))
	mux.HandleFunc("/v1/postponements", s.method(http.MethodPost, s.later))
	mux.HandleFunc("/v1/history", s.method(http.MethodGet, s.history))
	mux.HandleFunc("/v1/restorations", s.method(http.MethodPost, s.restore))
	mux.HandleFunc("/v1/account", s.method(http.MethodPost, s.account))
	mux.HandleFunc("/v1/join", s.methods(map[string]http.HandlerFunc{
		http.MethodPost: s.startJoin, http.MethodGet: s.joinStatus, http.MethodDelete: s.cancelJoin,
	}))
	mux.HandleFunc("/v1/approvals", s.method(http.MethodPost, s.approve))
	mux.HandleFunc("/v1/devices", s.method(http.MethodGet, s.devices))
	mux.HandleFunc("/v1/devices/rename", s.method(http.MethodPost, s.renameDevice))
	mux.HandleFunc("/v1/devices/remove", s.method(http.MethodPost, s.removeDevice))
	mux.HandleFunc("/v1/devices/unpair", s.method(http.MethodPost, s.unpair))
	mux.HandleFunc("/v1/catalog", s.method(http.MethodGet, s.catalog))
	mux.HandleFunc("/v1/library", s.method(http.MethodGet, s.library))
	mux.HandleFunc("/v1/library/profiles", s.method(http.MethodPost, s.putProfile))
	mux.HandleFunc("/v1/library/profile", s.method(http.MethodPost, s.useProfile))
	mux.HandleFunc("/v1/library/playthroughs", s.method(http.MethodPost, s.putPlaythrough))
	mux.HandleFunc("/v1/games", s.method(http.MethodGet, s.games))
	mux.HandleFunc("/v1/game-images", s.method(http.MethodGet, s.gameImage))
	mux.HandleFunc("/v1/covers", s.methods(map[string]http.HandlerFunc{http.MethodGet: s.covers, http.MethodPost: s.setCovers}))
	mux.HandleFunc("/v1/covers/remove", s.method(http.MethodPost, s.removeCover))
	mux.HandleFunc("/v1/games/open", s.method(http.MethodPost, s.openGame))
	mux.HandleFunc("/v1/games/confirm", s.method(http.MethodPost, s.confirmGame))
	mux.HandleFunc("/v1/games/ignore", s.method(http.MethodPost, s.ignoreGame))
	mux.HandleFunc("/v1/games/unignore", s.method(http.MethodPost, s.unignoreGame))
	mux.HandleFunc("/v1/exports", s.method(http.MethodPost, s.export))
	mux.HandleFunc("/v1/storage/connect", s.method(http.MethodPost, s.connectStorage))
	mux.HandleFunc("/v1/storage", s.method(http.MethodGet, s.storageStatus))
	mux.HandleFunc("/v1/storage/reconnect", s.method(http.MethodPost, s.reconnectStorage))
	mux.HandleFunc("/v1/purchases", s.method(http.MethodPost, s.purchaseLink))
	mux.HandleFunc("/v1/account/link", s.method(http.MethodPost, s.accountLink))
	mux.HandleFunc("/v1/licence/key", s.method(http.MethodPost, s.enterLicenceKey))
	mux.HandleFunc("/v1/update/check", s.method(http.MethodPost, s.updateCheck))
	mux.HandleFunc("/v1/update/apply", s.method(http.MethodPost, s.updateApply))
	mux.HandleFunc("/v1/update/settings", s.method(http.MethodPost, s.updateSettings))
	mux.HandleFunc("/v1/launches", s.methods(map[string]http.HandlerFunc{
		http.MethodPost: s.startLaunch, http.MethodGet: s.launches,
	}))
	mux.HandleFunc("/v1/launches/state", s.method(http.MethodGet, s.launchState))
	mux.HandleFunc("/v1/launches/release", s.method(http.MethodPost, s.releaseLaunch))
	mux.HandleFunc("/v1/play", s.method(http.MethodGet, s.play))
	mux.HandleFunc("/v1/play/send", s.method(http.MethodPost, s.sendPlayed))
	mux.HandleFunc("/v1/shortcuts/resolve", s.method(http.MethodPost, s.resolveShortcut))
	mux.HandleFunc("/v1/setup", s.method(http.MethodGet, s.setup))
	mux.HandleFunc("/v1/setup/consent", s.method(http.MethodPost, s.setupConsent))
	mux.HandleFunc("/v1/setup/storage", s.method(http.MethodPost, s.setupStorage))
	mux.HandleFunc("/v1/setup/launch", s.method(http.MethodPost, s.setupLaunch))
	mux.HandleFunc("/v1/setup/done", s.method(http.MethodPost, s.setupDone))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusNotFound, CodeNotFound, "")
	})
	return s.log(s.guard(mux))
}

type server struct {
	exec   daemon.Executor
	token  string
	logger *slog.Logger
}

// guard checks the Host header (a page served by another site cannot reach
// the API through DNS rebinding) and the bearer token, in constant time.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if ip := net.ParseIP(host); !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			writeProblem(w, http.StatusForbidden, CodeForbiddenHost, "the local API answers loopback hosts only")
			return
		}
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="syncsave-local"`)
			writeProblem(w, http.StatusUnauthorized, CodeInvalidLocalToken, "read the token from "+TokenFile+" in the state folder")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// log writes one line per request: method, route, status, duration. Never
// a token, a body or a path of the device.
func (s *server) log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		route := r.URL.Path
		if !slices.ContainsFunc(routes, func(rt Route) bool { return rt.Path == route }) {
			route = "other"
		}
		s.logger.Info("local request", "method", r.Method, "route", route, "status", rec.status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

func (s *server) method(method string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			writeProblem(w, http.StatusMethodNotAllowed, CodeMethodNotAllowed, "")
			return
		}
		h(w, r)
	}
}

// methods serves several methods on one path; any other gets 405 with the
// methods it accepts in Allow.
func (s *server) methods(hs map[string]http.HandlerFunc) http.HandlerFunc {
	allowed := make([]string, 0, len(hs))
	for m := range hs {
		allowed = append(allowed, m)
	}
	slices.Sort(allowed)
	allow := strings.Join(allowed, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		h, ok := hs[r.Method]
		if !ok {
			w.Header().Set("Allow", allow)
			writeProblem(w, http.StatusMethodNotAllowed, CodeMethodNotAllowed, "")
			return
		}
		h(w, r)
	}
}

func (s *server) account(w http.ResponseWriter, r *http.Request) {
	var req daemon.AccountRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.CreateAccount(r.Context(), req)
	s.answer(w, res, err)
}

func (s *server) startJoin(w http.ResponseWriter, r *http.Request) {
	var req daemon.AccountRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.StartJoin(r.Context(), req)
	s.answer(w, res, err)
}

func (s *server) joinStatus(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.JoinStatus(r.Context())
	s.answer(w, res, err)
}

func (s *server) cancelJoin(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.CancelJoin(r.Context())
	s.answer(w, res, err)
}

func (s *server) approve(w http.ResponseWriter, r *http.Request) {
	var req ApprovalRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.Pair(r.Context(), req.PairingCode)
	s.answer(w, res, err)
}

func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Devices(r.Context())
	s.answer(w, res, err)
}

func (s *server) renameDevice(w http.ResponseWriter, r *http.Request) {
	var req RenameRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.RenameDevice(r.Context(), req.Device, req.Name)
	s.answer(w, res, err)
}

func (s *server) removeDevice(w http.ResponseWriter, r *http.Request) {
	var req RemoveRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.RemoveDevice(r.Context(), req.Device)
	s.answer(w, res, err)
}

// unpair serves POST /v1/devices/unpair (story 6.3): this Device removes
// itself at the Service and forgets its token. The body is empty or {}.
func (s *server) unpair(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := s.exec.Unpair(r.Context())
	s.answer(w, res, err)
}

func (s *server) scan(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Scan(r.Context())
	s.answer(w, res, err)
}

func (s *server) profiles(w http.ResponseWriter, r *http.Request) {
	var req ProfileRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.SetProfile(r.Context(), req.Adapter, req.Profile)
	s.answer(w, res, err)
}

func (s *server) links(w http.ResponseWriter, r *http.Request) {
	var req LinkRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.Link(r.Context(), req.Adapter, req.Path)
	s.answer(w, res, err)
}

func (s *server) enroll(w http.ResponseWriter, r *http.Request) {
	var req EnrollRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.Enroll(r.Context(), req.ServerURL, req.Token)
	s.answer(w, res, err)
}

func (s *server) push(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Push(r.Context())
	s.answer(w, res, err)
}

func (s *server) sync(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Sync(r.Context())
	s.answer(w, res, err)
}

func (s *server) finish(w http.ResponseWriter, r *http.Request) {
	var req FinishRequest
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := s.exec.Finish(r.Context(), req.Adapter)
	s.answer(w, res, err)
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Status(r.Context())
	s.answer(w, res, err)
}

func (s *server) catalog(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Catalog(r.Context())
	s.answer(w, res, err)
}

func (s *server) confirm(w http.ResponseWriter, r *http.Request) {
	var req ConfirmRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.ConfirmShrink(r.Context(), req.Adapter, req.TitleID)
	s.answer(w, res, err)
}

func (s *server) saves(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Saves(r.Context())
	s.answer(w, res, err)
}

func (s *server) prepare(w http.ResponseWriter, r *http.Request) {
	var req PrepareRequest
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := s.exec.Prepare(r.Context(), req.Adapter)
	s.answer(w, res, err)
}

func (s *server) conflicts(w http.ResponseWriter, r *http.Request) {
	res, err := s.exec.Conflicts(r.Context())
	s.answer(w, res, err)
}

func (s *server) resolve(w http.ResponseWriter, r *http.Request) {
	var req ResolveRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Version) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the Version to keep")
		return
	}
	decide := s.exec.Resolve
	if req.KeepBoth {
		decide = s.exec.ResolveKeepBoth
	}
	res, err := decide(r.Context(), req.Version)
	s.answer(w, res, err)
}

func (s *server) later(w http.ResponseWriter, r *http.Request) {
	var req LaterRequest
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := s.exec.Later(r.Context(), req.Ref)
	s.answer(w, res, err)
}

func (s *server) history(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "the query string cannot be read")
		return
	}
	adapter, title := q.Get("adapter"), q.Get("title_id")
	if strings.TrimSpace(adapter) == "" || strings.TrimSpace(title) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the adapter and title_id query parameters")
		return
	}
	res, err := s.exec.History(r.Context(), adapter, title)
	s.answer(w, res, err)
}

func (s *server) restore(w http.ResponseWriter, r *http.Request) {
	var req RestoreRequest
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Adapter) == "" || strings.TrimSpace(req.TitleID) == "" || strings.TrimSpace(req.Version) == "" {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give the adapter, the title_id and the Version to restore")
		return
	}
	res, err := s.exec.Restore(r.Context(), req.Adapter, req.TitleID, req.Version)
	s.answer(w, res, err)
}

func (s *server) export(w http.ResponseWriter, r *http.Request) {
	var req ExportRequest
	if !decode(w, r, &req) {
		return
	}
	res, err := s.exec.Export(r.Context(), req.Out)
	s.answer(w, res, err)
}

// updateCheck and updateApply take an empty body, or a JSON object (story
// 4.1): empty for the first, daemon.UpdateOptions for the second. A refused update is an answer (state refused, with its
// code), not an error.
func (s *server) updateCheck(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !decodeOptional(w, r, &req) {
		return
	}
	res, err := s.exec.UpdateCheck(r.Context())
	s.answer(w, res, err)
}

func (s *server) updateApply(w http.ResponseWriter, r *http.Request) {
	var req daemon.UpdateOptions
	if !decodeOptional(w, r, &req) {
		return
	}
	// The download may outlast the wait of the application (10 minutes),
	// over the slow upload link of a home server: a caller that hangs up
	// must not cancel it, or its player would never get any update.
	// UpdateApply bounds its own requests, the download included.
	ctx := context.WithoutCancel(r.Context())
	if req == (daemon.UpdateOptions{}) {
		res, err := s.exec.UpdateApply(ctx)
		s.answer(w, res, err)
		return
	}
	res, err := s.exec.UpdateApplyWith(ctx, req)
	s.answer(w, res, err)
}

// UpdateSettings is the body of POST /v1/update/settings.
type UpdateSettings struct {
	Automatic *bool `json:"automatic"`
}

func (s *server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req UpdateSettings
	if !decode(w, r, &req) {
		return
	}
	if req.Automatic == nil {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "give automatic")
		return
	}
	res, err := s.exec.SetAutoUpdate(r.Context(), *req.Automatic)
	s.answer(w, res, err)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProblem(w, http.StatusRequestEntityTooLarge, CodeRequestTooLarge, "")
			return false
		}
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "the body is not the expected JSON object")
		return false
	}
	if dec.More() {
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "the body holds more than one JSON value")
		return false
	}
	return true
}

// decodeOptional is decode for a body that may be empty.
func decodeOptional(w http.ResponseWriter, r *http.Request, v any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeProblem(w, http.StatusRequestEntityTooLarge, CodeRequestTooLarge, "")
			return false
		}
		writeProblem(w, http.StatusBadRequest, daemon.CodeInvalidRequest, "the body cannot be read")
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return decode(w, r, v)
}

// statusOf maps an operation error code to an HTTP status.
func statusOf(code string) int {
	switch code {
	case daemon.CodeNotEnrolled, daemon.CodeConflictClosed, daemon.CodeConflictOpen, daemon.CodeAmbiguousVersion,
		daemon.CodeUnsentVersion, daemon.CodeFolderWaiting:
		return http.StatusConflict
	case daemon.CodeAlreadyLinked, daemon.CodeAmbiguousDevice, daemon.CodePairingCodeUsed, daemon.CodeCurrentDevice:
		return http.StatusConflict
	case daemon.CodeEmulatorNotFound, daemon.CodeUnknownSave, daemon.CodeUnknownVersion:
		return http.StatusNotFound
	case daemon.CodeUnknownDevice, daemon.CodePairingCodeInvalid, daemon.CodeDeviceNotFound:
		return http.StatusNotFound
	case daemon.CodeVersionGone, daemon.CodePairingCodeExpired:
		return http.StatusGone
	case daemon.CodeTooManyCodeAttempts, daemon.CodeTooManyAccounts, daemon.CodeTooManyPairings:
		return http.StatusTooManyRequests
	case daemon.CodeEmptyVersion:
		return http.StatusUnprocessableEntity
	case daemon.CodeServiceError:
		return http.StatusBadGateway
	case daemon.CodeServiceUnreachable:
		return http.StatusServiceUnavailable
	// Code of story 7.2.
	case daemon.CodeExportTargetNotEmpty:
		return http.StatusConflict
	case daemon.CodeStorageNotConnected:
		return http.StatusNotFound
	case daemon.CodeStorageAuthFailed, daemon.CodeStorageTestFailed, daemon.CodeStorageRefused:
		return http.StatusUnprocessableEntity
	case daemon.CodeStorageChangeUnsupported:
		return http.StatusConflict
	case daemon.CodeStorageUnavailable, daemon.CodeStorageEncryptionUnavailable, daemon.CodeStorageKindUnsupported:
		return http.StatusServiceUnavailable
	case daemon.CodeStorageLoginExpired:
		return http.StatusGone
	// Code of story 8.3.
	case daemon.CodeStorageBlobMissing:
		return http.StatusGone
	// Code of story 7.4.
	case daemon.CodePurchaseUnavailable:
		return http.StatusServiceUnavailable
	// Codes of story 7.3.
	case daemon.CodeLicenceKeyInvalid:
		return http.StatusNotFound
	case daemon.CodeLicenceKeyOtherAccount:
		return http.StatusConflict
	// Codes of AD-25 a choice of Versions may answer too; those of the library
	// are in library.go.
	case protocol.CodeTooManyPlaythroughs:
		return http.StatusConflict
	case daemon.CodeUnknownGame:
		return http.StatusNotFound
	case daemon.CodeTooManyKeyAttempts:
		return http.StatusTooManyRequests
	default:
		return http.StatusBadRequest
	}
}

func (s *server) answer(w http.ResponseWriter, v any, err error) {
	var opErr *daemon.OpError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, v)
	case errors.As(err, &opErr):
		writeProblem(w, statusOf(opErr.Code), opErr.Code, opErr.Message)
	default:
		s.logger.Error("local operation failed", "error_kind", fmt.Sprintf("%T", err))
		writeProblem(w, http.StatusInternalServerError, CodeInternalError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", protocol.MediaTypeProblem)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(protocol.Problem{
		Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code, Detail: detail,
	})
}

// Serve serves the local API on ln until ctx ends. It writes the token,
// then the address, in stateDir, and removes both when it stops.
func Serve(ctx context.Context, ln net.Listener, exec daemon.Executor, stateDir string, logger *slog.Logger) error {
	token := NewToken()
	tokenPath := filepath.Join(stateDir, TokenFile)
	addrPath := filepath.Join(stateDir, AddrFile)
	defer func() {
		_ = os.Remove(addrPath)
		_ = os.Remove(tokenPath)
	}()
	if err := state.WriteFileAtomic(tokenPath, []byte(token+"\n")); err != nil {
		_ = ln.Close()
		return fmt.Errorf("write %s: %w", TokenFile, err)
	}
	if err := state.WriteFileAtomic(addrPath, []byte(ln.Addr().String()+"\n")); err != nil {
		_ = ln.Close()
		return fmt.Errorf("write %s: %w", AddrFile, err)
	}
	srv := &http.Server{
		Handler:           Handler(exec, token, logger),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// drain empties and closes a response body so the connection is reused.
func drain(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 1<<20))
	_ = body.Close()
}
