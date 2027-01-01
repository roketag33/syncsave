// Package servicetest is an in-memory stand-in of the Service /v1 API for
// the Daemon tests that run without Postgres (the windows CI job). It
// verifies every archive with version.VerifyArchive, keeps its bytes for
// downloads, applies the conditional commit of AD-06, closes Conflicts and
// keeps a changes cursor and a history as the store does; internal/e2e runs
// the real Service.
//
// Since story 7.1 it also creates accounts, pairs Devices by code (10
// minutes on its own clock, one approval, one collection) and lists,
// renames and removes Devices with the rules of the store. It has no
// anti-abuse limits: the real API covers them. Its Saves stay common to
// every Player it knows: a test that needs Saves kept apart per Player
// runs the real Service (internal/e2e).
//
// Since story 7.3 it also gives access links to the web account space and
// takes licence keys, from a linked Device or from a Device without an
// account (AddLicenceKey), without the limit on unknown keys.
package servicetest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Token and Token2 are the device tokens the fake Service knows: two
// Devices of one Player.
const (
	Token  = "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123"
	Token2 = "ssd_SECONDsecondSECONDsecondSECONDsecondSECOND1"
)

// Ids of the fake Player and of its two Devices.
const (
	PlayerID  = "0190a1b2-c3d4-7e5f-8a9b-000000000001"
	DeviceID  = "0190a1b2-c3d4-7e5f-8a9b-000000000002"
	DeviceID2 = "0190a1b2-c3d4-7e5f-8a9b-000000000003"
)

// Names of the two Devices.
const (
	DeviceName  = "PC"
	DeviceName2 = "VM"
)

// receivedBase is the reception time of the first Version; each next one
// is received one second later (the Service clock, INV-16). It is also
// where the clock of the accounts and pairing codes starts (Now, Advance).
var receivedBase = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// Rules of the store for the pairing codes and the trial (story 7.1).
const (
	pairingTTL      = 10 * time.Minute
	pairingInterval = 2 * time.Second
	// minApprovalLeft is the validity a code must have left to be approved
	// (api.MinApprovalLeft): the interval and a margin of 10 s.
	minApprovalLeft = pairingInterval + 10*time.Second
	trialDays       = 14
)

// device is a Device of the fake Service: its id, Player, name and type,
// its token, and whether it was removed.
type device struct {
	id, player, name, typ, token string
	created                      time.Time
	lastSeen                     *time.Time
	removed                      bool
}

// pairing is a pairing code of the fake Service: its 8 signs, its wait
// token, the joining Device, its expiry on the fake clock, the Player of
// its approval and whether its token was collected.
type pairing struct {
	code, wait, name, typ string
	expires               time.Time
	player                string
	approved, delivered   bool
}

// Device describes a Device of the fake Service, for tests.
type Device struct {
	ID, PlayerID, Name, Type, Token string
	Removed                         bool
}

// nameOf returns the name of a Device. It takes devMu: call it with s.mu
// held or not, never with devMu held.
func (s *Service) nameOf(id string) string {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	for _, d := range s.devs {
		if d.id == id {
			return d.name
		}
	}
	return ""
}

type conflict struct {
	id, head, incoming string
	base               *string
	opened             time.Time
}

type ver struct {
	id       string
	parent   *string
	device   string
	duration *int64
	received time.Time
	size     int64
}

type save struct {
	id        string
	key       protocol.SaveKey
	head      *string
	conflicts []conflict
	versions  []ver
	change    int
}

type blob struct {
	info version.Info
	data []byte
}

// Service is a running fake Service.
type Service struct {
	URL string

	mu       sync.Mutex
	blobs    map[string]blob
	puts     int
	commits  int
	saves    map[protocol.SaveKey]*save
	seq      int
	received int
	change   int
	closed   map[string]bool
	calls    map[string]int
	down     bool
	// hang makes every request wait without an answer until the client
	// gives up; stop ends the waits when the test ends.
	hang bool
	stop chan struct{}
	// failNext is the answer of the next commit, failNextList the answer of
	// the next GET /v1/saves or GET /v1/changes, when set.
	failNext     *failure
	failNextList *failure
	corruptNext  bool
	// cutNext makes the next download stop in the middle of the archive.
	cutNext bool
	// loseNext makes the next commit be applied without its answer.
	loseNext bool

	// devMu guards the Devices, the pairing codes and the clock of the
	// accounts. When both locks are held, devMu is taken after mu.
	devMu    sync.Mutex
	devs     []*device
	pairings []*pairing
	clock    time.Time
	idSeq    int
	// keys are the licence keys the fake Service knows, by their normal
	// form, and accountLinks the tokens of the access links to the web
	// account space issued so far (story 7.3), guarded by devMu: see
	// accountweb.go.
	keys         map[string]*licenceKey
	accountLinks []string
	// catalog is the envelope served by GET /v1/catalog, with its version
	// for the ETag; nil answers 404 catalog_not_found. failNextCatalog is
	// the answer of the next GET /v1/catalog, when set.
	catalog         []byte
	catalogVersion  int
	failNextCatalog *failure
	// holdNextCatalog, when set, makes the next GET /v1/catalog close
	// heldArrived once received, then wait until it is closed.
	holdNextCatalog chan struct{}
	heldArrived     chan struct{}
	// gameBindings are the confirmed game bindings per Player id, guarded
	// by mu (story 3.3).
	gameBindings map[string][]protocol.GameBindingRecord
	// lic is the licence of the fake Player and its upload refusals (story
	// 7.2), guarded by mu: see licence.go.
	lic licenceState
	// purchase is the purchase links of the fake Service (story 7.4),
	// guarded by mu: see purchase.go.
	purchase purchaseState

	// failNextGameBinding is the answer of the next PUT /v1/game-bindings,
	// refuseGameBindings the answer of every request on /v1/game-bindings
	// while set; holdNextGames, when set, makes the next request on
	// /v1/game-bindings close gamesArrived once received, then wait until
	// it is closed (games.go).
	failNextGameBinding *failure
	refuseGameBindings  *failure
	holdNextGames       chan struct{}
	gamesArrived        chan struct{}
	// release is the envelope served by GET /v1/releases/manifest, nil for
	// 404 release_not_found; releaseFiles the files served by name
	// (story 4.1); releaseTokens counts the release requests that carried
	// an Authorization header (the routes are public). Guarded by mu.
	release       []byte
	releaseFiles  map[string][]byte
	releaseTokens int
	// tele is the relay of the anonymous reports (story 4.5), guarded by
	// mu: see telemetry.go.
	tele telemetryState
	// library is the Profiles and the Playthroughs of the Players (AD-25),
	// guarded by mu: see library.go.
	library libraryState
}

type failure struct {
	status int
	code   string
}

// New starts a fake Service, stopped at the end of the test.
func New(t testing.TB) *Service {
	s := &Service{
		blobs: map[string]blob{}, saves: map[protocol.SaveKey]*save{}, closed: map[string]bool{},
		calls: map[string]int{}, stop: make(chan struct{}), clock: receivedBase,
		devs: []*device{
			{id: DeviceID, player: PlayerID, name: DeviceName, typ: protocol.DeviceTypePC, token: Token, created: receivedBase},
			{id: DeviceID2, player: PlayerID, name: DeviceName2, typ: protocol.DeviceTypePC, token: Token2, created: receivedBase},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/device", s.auth(func(w http.ResponseWriter, _ *http.Request, d device) {
		writeJSON(w, http.StatusOK, protocol.DeviceInfo{DeviceID: d.id, PlayerID: d.player, Name: d.name})
	}))
	mux.HandleFunc("PUT /v1/blobs/{version_id}", s.auth(s.putBlob))
	mux.HandleFunc("GET /v1/blobs/{version_id}", s.auth(s.getBlob))
	mux.HandleFunc("POST /v1/commits", s.auth(s.commit))
	mux.HandleFunc("GET /v1/saves", s.auth(s.list))
	mux.HandleFunc("GET /v1/changes", s.auth(s.changes))
	mux.HandleFunc("POST /v1/conflicts/{conflict_id}/resolution", s.auth(s.resolve))
	mux.HandleFunc("GET /v1/saves/{save_id}/versions", s.auth(s.history))
	mux.HandleFunc("POST /v1/accounts", s.createAccount)
	mux.HandleFunc("POST /v1/pairings", s.createPairing)
	mux.HandleFunc("POST /v1/pairings/token", s.collectPairing)
	mux.HandleFunc("POST /v1/pairings/approval", s.auth(s.approvePairing))
	mux.HandleFunc("GET /v1/devices", s.auth(s.listDevices))
	mux.HandleFunc("PATCH /v1/devices/{device_id}", s.auth(s.renameDevice))
	mux.HandleFunc("DELETE /v1/devices/{device_id}", s.auth(s.removeDevice))
	mux.HandleFunc("DELETE /v1/devices/current", s.auth(s.removeCurrentDevice))
	mux.HandleFunc("GET /v1/catalog", s.auth(s.getCatalog))
	mux.HandleFunc("GET /v1/game-bindings", s.auth(s.listGameBindings))
	mux.HandleFunc("PUT /v1/game-bindings", s.auth(s.putGameBinding))
	mux.HandleFunc("GET /v1/library", s.auth(s.getLibrary))
	mux.HandleFunc("PUT /v1/library/profiles", s.auth(s.putProfile))
	mux.HandleFunc("PUT /v1/library/playthroughs", s.auth(s.putPlaythrough))
	mux.HandleFunc("PUT /v1/library/active", s.auth(s.putActive))
	mux.HandleFunc("GET /v1/licence", s.auth(s.getLicence))
	mux.HandleFunc("POST /v1/purchases", s.auth(s.createPurchase))
	mux.HandleFunc("POST /v1/account-links", s.auth(s.createAccountLink))
	mux.HandleFunc("POST /v1/licence/key", s.auth(s.enterLicenceKey))
	mux.HandleFunc("POST /v1/accounts/recovery", s.recoverByKey)
	mux.HandleFunc("GET /v1/releases/manifest", s.getReleaseManifest)
	mux.HandleFunc("GET /v1/releases/files/{name}", s.getReleaseFile)
	mux.HandleFunc("POST /v1/telemetry", s.telemetry)
	srv := httptest.NewServer(s.reachable(mux))
	t.Cleanup(srv.Close)
	// Cleanups run last in, first out: the waits of Hang end before Close
	// waits for the handlers.
	t.Cleanup(func() { close(s.stop) })
	s.URL = srv.URL
	return s
}

// Puts returns the number of archives received.
func (s *Service) Puts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.puts
}

// Commits returns the number of commits answered (200, 409 or an error).
func (s *Service) Commits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commits
}

// Calls returns the number of requests received for a method and a path
// (without query), reachable or not.
func (s *Service) Calls(method, path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[method+" "+path]
}

// Down makes the Service unreachable: every connection is closed without
// an answer, as when the network or roketlab is down. Up undoes it.
func (s *Service) Down() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = true
}

// Hang makes the Service take every connection and never answer, as a
// Service stuck behind a proxy or a link that loses its packets: a request
// waits until the client gives up. Up undoes it.
func (s *Service) Hang() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hang = true
}

// Up makes the Service reachable again (after Down or Hang).
func (s *Service) Up() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down, s.hang = false, false
}

// FailNextCommit makes the next commit answer status with a problem of
// code; an empty code answers a body that is not JSON, as a proxy would.
func (s *Service) FailNextCommit(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext = &failure{status: status, code: code}
}

// FailNextList makes the next GET /v1/saves or GET /v1/changes answer
// status with a problem of code; an empty code answers a body that is not
// JSON.
func (s *Service) FailNextList(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNextList = &failure{status: status, code: code}
}

// SetCatalog makes GET /v1/catalog serve env, byte for byte, with the ETag
// of version, as the Service does after admin publish-catalog; the fake
// Service checks nothing, so a test can serve a tampered envelope. A nil
// env answers 404 catalog_not_found.
func (s *Service) SetCatalog(env []byte, version int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalog = bytes.Clone(env)
	s.catalogVersion = version
}

// FailNextCatalog makes the next GET /v1/catalog answer status with a
// problem of code.
func (s *Service) FailNextCatalog(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNextCatalog = &failure{status: status, code: code}
}

// HoldNextCatalog makes the next GET /v1/catalog a slow answer: arrived is
// closed once the request is received, then the answer waits until release
// is called (or the client gives up, or the test ends), and serves what
// SetCatalog set by then. No test waits for real.
func (s *Service) HoldNextCatalog() (arrived <-chan struct{}, release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hold, got := make(chan struct{}), make(chan struct{})
	s.holdNextCatalog, s.heldArrived = hold, got
	var once sync.Once
	return got, func() { once.Do(func() { close(hold) }) }
}

func (s *Service) getCatalog(w http.ResponseWriter, r *http.Request, _ device) {
	s.mu.Lock()
	hold, got := s.holdNextCatalog, s.heldArrived
	s.holdNextCatalog, s.heldArrived = nil, nil
	s.mu.Unlock()
	if hold != nil {
		close(got)
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		case <-s.stop:
			return
		}
	}
	s.mu.Lock()
	env, version, fail := s.catalog, s.catalogVersion, s.failNextCatalog
	s.failNextCatalog = nil
	s.mu.Unlock()
	if fail != nil {
		problem(w, fail.status, fail.code)
		return
	}
	if env == nil {
		problem(w, http.StatusNotFound, protocol.CodeCatalogNotFound)
		return
	}
	etag := `"` + strconv.Itoa(version) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(env)
}

// SetRelease makes GET /v1/releases/manifest serve env, byte for byte, and
// GET /v1/releases/files/{name} the files by name, as the Service serves
// the folder written by release-tool sign (story 4.1). The fake Service
// checks nothing, so a test can serve a tampered envelope or file. A nil
// env answers 404 release_not_found.
func (s *Service) SetRelease(env []byte, files map[string][]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.release = bytes.Clone(env)
	s.releaseFiles = map[string][]byte{}
	for name, data := range files {
		s.releaseFiles[name] = bytes.Clone(data)
	}
}

// ReleaseTokens returns the number of release requests that carried an
// Authorization header.
func (s *Service) ReleaseTokens() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.releaseTokens
}

func (s *Service) getReleaseManifest(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if r.Header.Get("Authorization") != "" {
		s.releaseTokens++
	}
	env := s.release
	s.mu.Unlock()
	if env == nil {
		problem(w, http.StatusNotFound, protocol.CodeReleaseNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(env)
}

func (s *Service) getReleaseFile(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if r.Header.Get("Authorization") != "" {
		s.releaseTokens++
	}
	data, ok := s.releaseFiles[r.PathValue("name")]
	s.mu.Unlock()
	if !ok {
		problem(w, http.StatusNotFound, protocol.CodeReleaseNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// CorruptNextBlob makes the next download answer the archive with its
// second half garbled, as a damaged copy would.
func (s *Service) CorruptNextBlob() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.corruptNext = true
}

// CutNextBlob makes the next download stop after half of the archive: the
// connection closes without the rest.
func (s *Service) CutNextBlob() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cutNext = true
}

// Conflict is an open Conflict of the fake Service.
type Conflict struct {
	ID, Head, Incoming string
}

// Conflicts returns the open Conflicts of a Save.
func (s *Service) Conflicts(key protocol.SaveKey) []Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Conflict
	if sv, ok := s.saves[key]; ok {
		for _, c := range sv.conflicts {
			out = append(out, Conflict{ID: c.id, Head: c.head, Incoming: c.incoming})
		}
	}
	return out
}

// SetIncoming replaces the incoming Version of an open Conflict, as a
// commit of another Binding attached to it would (INV-18); the Service
// holds no row of id unless it was committed.
func (s *Service) SetIncoming(conflictID, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sv := range s.saves {
		for i := range sv.conflicts {
			if sv.conflicts[i].id == conflictID {
				sv.conflicts[i].incoming = id
				s.bump(sv)
			}
		}
	}
}

// AddConflict opens one more Conflict on a Save, between head and incoming,
// as another Device would, and returns its id; the Service holds no row of
// either Version unless it was committed.
func (s *Service) AddConflict(key protocol.SaveKey, head, incoming string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv := s.saveOf(key)
	s.seq++
	id := fmt.Sprintf("0190a1b2-c3d4-7e5f-8a9b-%012d", s.seq)
	sv.conflicts = append(sv.conflicts, conflict{id: id, head: head, incoming: incoming, opened: s.now()})
	s.bump(sv)
	return id
}

// Resolved reports whether a Conflict was closed by a resolution.
func (s *Service) Resolved(conflictID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed[conflictID]
}

// Version returns a Version the Service keeps, in any Save.
func (s *Service) Version(id string) (protocol.VersionInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sv := range s.saves {
		for _, v := range sv.versions {
			if v.id == id {
				return v.info(s.nameOf), true
			}
		}
	}
	return protocol.VersionInfo{}, false
}

// Versions returns the ids of the Versions kept for a Save, oldest
// reception first.
func (s *Service) Versions(key protocol.SaveKey) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	if sv, ok := s.saves[key]; ok {
		for _, v := range sv.versions {
			out = append(out, v.id)
		}
	}
	return out
}

// DropVersion removes a Version and its archive, as the pruning does.
func (s *Service) DropVersion(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.blobs, id)
	for _, sv := range s.saves {
		for i, v := range sv.versions {
			if v.id == id {
				sv.versions = append(sv.versions[:i], sv.versions[i+1:]...)
				break
			}
		}
	}
}

// DropBlob removes the archive of a Version and keeps its row: it
// simulates an archive file lost from the volume of the Service while its
// Version row remains.
func (s *Service) DropBlob(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.blobs, id)
}

// reachable counts every request and closes its connection while the
// Service is down.
func (s *Service) reachable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.calls[r.Method+" "+r.URL.Path]++
		down, hang := s.down, s.hang
		s.mu.Unlock()
		if hang {
			select {
			case <-r.Context().Done(): // the client gave up
			case <-s.stop:
			}
			return
		}
		if down {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			panic(http.ErrAbortHandler)
		}
		// The Date of every answer is the clock of the fake Service, as the
		// real Service gives its own (story 6.1, E06-REQ-26).
		w.Header().Set("Date", s.Now().UTC().Format(http.TimeFormat))
		next.ServeHTTP(w, r)
	})
}

// Head returns the Head of a Save.
func (s *Service) Head(key protocol.SaveKey) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv, ok := s.saves[key]
	if !ok || sv.head == nil {
		return "", false
	}
	return *sv.head, true
}

// SetHead moves the Head of a Save as another Device would; the Service
// holds no archive of id unless one was uploaded.
func (s *Service) SetHead(key protocol.SaveKey, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv := s.saveOf(key)
	sv.head = &id
	s.bump(sv)
}

func (s *Service) saveOf(key protocol.SaveKey) *save {
	sv, ok := s.saves[key]
	if !ok {
		s.seq++
		sv = &save{id: fmt.Sprintf("0190a1b2-c3d4-7e5f-8a9b-1%011d", s.seq), key: key}
		s.saves[key] = sv
	}
	return sv
}

// bump moves the changes cursor for a mutation of sv.
func (s *Service) bump(sv *save) {
	s.change++
	sv.change = s.change
}

// auth resolves the device token of an active Device and stamps its last
// activity with the fake Service clock; a removed Device is refused as an
// unknown token.
func (s *Service) auth(next func(http.ResponseWriter, *http.Request, device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		token, bearer := strings.CutPrefix(h, "Bearer ")
		var d device
		ok := false
		s.devMu.Lock()
		for _, dv := range s.devs {
			if bearer && token != "" && dv.token == token && !dv.removed {
				now := s.clock
				dv.lastSeen = &now
				d, ok = *dv, true
			}
		}
		s.devMu.Unlock()
		if !ok {
			problem(w, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
			return
		}
		next(w, r, d)
	}
}

func (s *Service) putBlob(w http.ResponseWriter, r *http.Request, _ device) {
	if s.uploadDenied(w) {
		return
	}
	id := r.PathValue("version_id")
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<30))
	if err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	info, err := version.VerifyArchive(bytes.NewReader(data), id, 1<<30)
	switch {
	case errors.Is(err, version.ErrForbidden):
		problem(w, http.StatusUnprocessableEntity, protocol.CodeForbiddenFile)
		return
	case errors.Is(err, version.ErrEmpty):
		problem(w, http.StatusUnprocessableEntity, protocol.CodeEmptyVersion)
		return
	case errors.Is(err, version.ErrNotPortable):
		problem(w, http.StatusUnprocessableEntity, protocol.CodeNonPortablePath)
		return
	case err != nil:
		problem(w, http.StatusUnprocessableEntity, protocol.CodeVersionMismatch)
		return
	}
	s.mu.Lock()
	s.blobs[id] = blob{info: info, data: data}
	s.puts++
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, protocol.BlobInfo{VersionID: id, CompressedBytes: int64(len(data)), SizeBytes: info.SizeBytes, FileCount: info.FileCount})
}

func (s *Service) getBlob(w http.ResponseWriter, r *http.Request, _ device) {
	id := r.PathValue("version_id")
	if !protocol.ValidVersionID(id) {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidVersionID)
		return
	}
	s.mu.Lock()
	b, ok := s.blobs[id]
	corrupt := ok && s.corruptNext
	if corrupt {
		s.corruptNext = false
	}
	cut := ok && s.cutNext
	if cut {
		s.cutNext = false
	}
	s.mu.Unlock()
	if cut {
		// The connection breaks after half of the archive, as when the
		// Wi-Fi of a console drops (story 6.1, INV-3).
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(b.data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b.data[:len(b.data)/2])
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		panic(http.ErrAbortHandler)
	}
	if !ok {
		problem(w, http.StatusNotFound, protocol.CodeNotFound)
		return
	}
	data := b.data
	if corrupt {
		data = bytes.Clone(data)
		for i := len(data) / 2; i < len(data); i++ {
			data[i] ^= 0xff
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func same(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// LoseNextCommitResponse makes the next commit be applied, then its
// connection close without the answer, as a link lost on the way back.
func (s *Service) LoseNextCommitResponse() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loseNext = true
}

func (s *Service) commit(w http.ResponseWriter, r *http.Request, d device) {
	s.mu.Lock()
	lose := s.loseNext
	s.loseNext = false
	s.mu.Unlock()
	if !lose {
		s.applyCommit(w, r, d)
		return
	}
	s.applyCommit(httptest.NewRecorder(), r, d)
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			_ = conn.Close()
			return
		}
	}
	panic(http.ErrAbortHandler)
}

func (s *Service) applyCommit(w http.ResponseWriter, r *http.Request, d device) {
	var req protocol.CommitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key.Validate() != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commits++
	if f := s.failNext; f != nil {
		s.failNext = nil
		fail(w, f)
		return
	}
	b, ok := s.blobs[req.VersionID]
	if !ok {
		problem(w, http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
		return
	}
	// After blob_missing, as in store.Commit (story 7.2).
	if s.deniesNew(w, req) {
		return
	}
	sv := s.saveOf(req.Key)
	s.addVersion(sv, req, d, b.info.SizeBytes)
	if sv.head != nil && *sv.head != req.VersionID && req.ConflictID != nil {
		// Same rule as store.attachToConflict (INV-18).
		for i := range sv.conflicts {
			c := &sv.conflicts[i]
			if c.id != *req.ConflictID {
				continue
			}
			id := c.id
			if req.BaseVersionID != nil && *req.BaseVersionID == c.incoming && req.VersionID != c.incoming {
				other := ""
				for _, o := range sv.conflicts {
					if o.head == c.head && o.incoming == req.VersionID {
						other = o.id
					}
				}
				if other != "" {
					id = other
				} else {
					c.incoming = req.VersionID
					s.bump(sv)
				}
			}
			headChanged(w, sv, id)
			return
		}
	}
	switch {
	case sv.head != nil && *sv.head == req.VersionID:
	case sv.head == nil || same(sv.head, req.BaseVersionID): // same rule as store.Commit
		id := req.VersionID
		sv.head = &id
		s.bump(sv)
	default:
		var c *conflict
		for i := range sv.conflicts {
			if sv.conflicts[i].head == *sv.head && sv.conflicts[i].incoming == req.VersionID {
				c = &sv.conflicts[i]
			}
		}
		if c == nil {
			s.seq++
			sv.conflicts = append(sv.conflicts, conflict{
				id: fmt.Sprintf("0190a1b2-c3d4-7e5f-8a9b-%012d", s.seq), head: *sv.head, incoming: req.VersionID,
				base: copyStr(req.BaseVersionID), opened: s.now(),
			})
			c = &sv.conflicts[len(sv.conflicts)-1]
			s.bump(sv)
		}
		headChanged(w, sv, c.id)
		return
	}
	writeJSON(w, http.StatusOK, protocol.CommitResponse{SaveID: sv.id, Head: *sv.head, HeadInfo: sv.headInfo(s.nameOf)})
}

// now is the next reception time of the Service clock.
func (s *Service) now() time.Time {
	s.received++
	return receivedBase.Add(time.Duration(s.received) * time.Second)
}

// addVersion records a Version the first time a commit names it; a
// Version committed again (a restoration) keeps its first reception.
func (s *Service) addVersion(sv *save, req protocol.CommitRequest, d device, size int64) {
	for _, v := range sv.versions {
		if v.id == req.VersionID {
			return
		}
	}
	sv.versions = append(sv.versions, ver{
		id: req.VersionID, parent: copyStr(req.BaseVersionID), device: d.id,
		duration: copyInt(req.SessionDurationMS), received: s.now(), size: size,
	})
}

// headChanged answers 409 head_changed with the Head and a Conflict, and
// the two sides of that Conflict.
func headChanged(w http.ResponseWriter, sv *save, conflictID string) {
	head := ""
	if sv.head != nil {
		head = *sv.head
	}
	var sides []string
	for _, c := range sv.conflicts {
		if c.id == conflictID {
			sides = []string{c.head, c.incoming}
		}
	}
	w.Header().Set("Content-Type", protocol.MediaTypeProblem)
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(protocol.Problem{
		Type: "about:blank", Title: http.StatusText(http.StatusConflict), Status: http.StatusConflict,
		Code: protocol.CodeHeadChanged, Head: &head, SaveID: sv.id, ConflictID: conflictID, ConflictVersions: sides,
	})
}

// info describes v; nameOf gives the current name of its Device, so that a
// renamed Device is the origin under its new name (E07-REQ-16).
func (v ver) info(nameOf func(string) string) protocol.VersionInfo {
	return protocol.VersionInfo{
		VersionID: v.id, ParentVersionID: copyStr(v.parent), DeviceID: v.device, DeviceName: nameOf(v.device),
		SessionDurationMS: copyInt(v.duration), ReceivedAt: v.received, SizeBytes: v.size,
	}
}

// versionInfo describes a Version of sv; one set by SetHead has no row.
func (sv *save) versionInfo(id string, nameOf func(string) string) protocol.VersionInfo {
	for _, v := range sv.versions {
		if v.id == id {
			return v.info(nameOf)
		}
	}
	return protocol.VersionInfo{VersionID: id}
}

// headInfo is the origin of the Head of sv; nil for one set by SetHead.
func (sv *save) headInfo(nameOf func(string) string) *protocol.HeadInfo {
	if sv.head == nil {
		return nil
	}
	v := sv.versionInfo(*sv.head, nameOf)
	if v.DeviceID == "" {
		return nil
	}
	return &protocol.HeadInfo{DeviceID: v.DeviceID, DeviceName: v.DeviceName, ReceivedAt: v.ReceivedAt}
}

// info is the Save as GET /v1/saves and GET /v1/changes give it: the
// Versions of a Conflict ordered by reception at the Service.
func (sv *save) info(nameOf func(string) string) protocol.SaveInfo {
	out := protocol.SaveInfo{SaveID: sv.id, Key: sv.key, Head: copyStr(sv.head), HeadInfo: sv.headInfo(nameOf), OpenConflicts: []protocol.ConflictInfo{}}
	for _, c := range sv.conflicts {
		vs := []protocol.VersionInfo{sv.versionInfo(c.head, nameOf), sv.versionInfo(c.incoming, nameOf)}
		sort.SliceStable(vs, func(i, j int) bool {
			if !vs[i].ReceivedAt.Equal(vs[j].ReceivedAt) {
				return vs[i].ReceivedAt.Before(vs[j].ReceivedAt)
			}
			return vs[i].VersionID < vs[j].VersionID
		})
		out.OpenConflicts = append(out.OpenConflicts, protocol.ConflictInfo{
			ConflictID: c.id, BaseVersionID: copyStr(c.base), OpenedAt: c.opened, Versions: vs,
		})
	}
	return out
}

func (s *Service) sortedSaves(keep func(*save) bool) []protocol.SaveInfo {
	out := []protocol.SaveInfo{}
	for _, sv := range s.saves {
		if keep(sv) {
			out = append(out, sv.info(s.nameOf))
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.Compare(out[i].Key.TitleID, out[j].Key.TitleID) < 0 })
	return out
}

func (s *Service) list(w http.ResponseWriter, _ *http.Request, _ device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.failNextList; f != nil {
		s.failNextList = nil
		fail(w, f)
		return
	}
	writeJSON(w, http.StatusOK, protocol.SavesResponse{Saves: s.sortedSaves(func(*save) bool { return true })})
}

// changes answers GET /v1/changes with the same rules as store.Changes.
func (s *Service) changes(w http.ResponseWriter, r *http.Request, _ device) {
	since := 0
	if vals, ok := r.URL.Query()["since"]; ok {
		n, err := strconv.Atoi(vals[0])
		if len(vals) != 1 || err != nil || n < 0 || !isDigits(vals[0]) {
			problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
			return
		}
		since = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.failNextList; f != nil {
		s.failNextList = nil
		fail(w, f)
		return
	}
	full := since == 0 || since > s.change
	saves := s.sortedSaves(func(sv *save) bool { return full || sv.change > since })
	writeJSON(w, http.StatusOK, protocol.ChangesResponse{Cursor: strconv.Itoa(s.change), Full: full, Saves: saves})
}

func isDigits(v string) bool {
	if v == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}

// resolve answers POST /v1/conflicts/{id}/resolution with the same rules
// as store.Resolve.
func (s *Service) resolve(w http.ResponseWriter, r *http.Request, _ device) {
	id := r.PathValue("conflict_id")
	var req protocol.ResolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	if !protocol.ValidVersionID(req.VersionID) || (req.BaseVersionID != nil && !protocol.ValidVersionID(*req.BaseVersionID)) {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidVersionID)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed[id] {
		problem(w, http.StatusConflict, protocol.CodeConflictClosed)
		return
	}
	for _, sv := range s.saves {
		for i, c := range sv.conflicts {
			if c.id != id {
				continue
			}
			if req.VersionID != c.head && req.VersionID != c.incoming {
				problem(w, http.StatusUnprocessableEntity, protocol.CodeInvalidChoice)
				return
			}
			if !same(sv.head, req.BaseVersionID) {
				headChanged(w, sv, id)
				return
			}
			chosen := req.VersionID
			sv.head = &chosen
			sv.conflicts = append(sv.conflicts[:i], sv.conflicts[i+1:]...)
			s.closed[id] = true
			s.bump(sv)
			writeJSON(w, http.StatusOK, protocol.ResolveResponse{SaveID: sv.id, ConflictID: id, Head: chosen})
			return
		}
	}
	problem(w, http.StatusNotFound, protocol.CodeConflictNotFound)
}

// history answers GET /v1/saves/{id}/versions: newest reception first, then
// by version id.
func (s *Service) history(w http.ResponseWriter, r *http.Request, _ device) {
	id := r.PathValue("save_id")
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sv := range s.saves {
		if sv.id != id {
			continue
		}
		open := map[string]bool{}
		for _, c := range sv.conflicts {
			open[c.head], open[c.incoming] = true, true
		}
		out := protocol.HistoryResponse{SaveID: sv.id, Key: sv.key, Head: copyStr(sv.head), Versions: []protocol.HistoryVersion{}}
		for _, v := range sv.versions {
			out.Versions = append(out.Versions, protocol.HistoryVersion{
				VersionInfo: v.info(s.nameOf), Head: sv.head != nil && *sv.head == v.id, InOpenConflict: open[v.id],
			})
		}
		sort.SliceStable(out.Versions, func(i, j int) bool {
			a, b := out.Versions[i], out.Versions[j]
			if !a.ReceivedAt.Equal(b.ReceivedAt) {
				return a.ReceivedAt.After(b.ReceivedAt)
			}
			return a.VersionID > b.VersionID
		})
		writeJSON(w, http.StatusOK, out)
		return
	}
	problem(w, http.StatusNotFound, protocol.CodeNotFound)
}

// fail answers an injected failure: a problem of its code, or a body that
// is not JSON, as a proxy would, when the code is empty.
func fail(w http.ResponseWriter, f *failure) {
	if f.code == "" {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte("<html>proxy error</html>"))
		return
	}
	problem(w, f.status, f.code)
}

func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", protocol.MediaTypeProblem)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(protocol.Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func copyStr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copyInt(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
