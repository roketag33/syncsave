// Package servicetest is an in-memory stand-in of the Service /v1 API for
// the Daemon tests that run without Postgres (the windows CI job). It
// verifies every archive with version.VerifyArchive and applies the
// conditional commit of AD-06; internal/e2e runs the real Service.
package servicetest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Token is the only device token the fake Service knows.
const Token = "ssd_FAKEfakeFAKEfakeFAKEfakeFAKEfakeFAKEfake123"

// Ids of the fake Device and Player.
const (
	PlayerID = "0190a1b2-c3d4-7e5f-8a9b-000000000001"
	DeviceID = "0190a1b2-c3d4-7e5f-8a9b-000000000002"
)

type conflict struct {
	id, head, incoming string
	base               *string
}

type save struct {
	id        string
	key       protocol.SaveKey
	head      *string
	conflicts []conflict
}

// Service is a running fake Service.
type Service struct {
	URL string

	mu      sync.Mutex
	blobs   map[string]version.Info
	puts    int
	commits int
	saves   map[protocol.SaveKey]*save
	seq     int
	down    bool
	// hang makes every request wait without an answer until the client
	// gives up; stop ends the waits when the test ends.
	hang bool
	stop chan struct{}
	// failNext is the answer of the next commit, failNextList the answer of
	// the next GET /v1/saves, when set.
	failNext     *failure
	failNextList *failure
}

type failure struct {
	status int
	code   string
}

// New starts a fake Service, stopped at the end of the test.
func New(t testing.TB) *Service {
	s := &Service{blobs: map[string]version.Info{}, saves: map[protocol.SaveKey]*save{}, stop: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/device", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, protocol.DeviceInfo{DeviceID: DeviceID, PlayerID: PlayerID, Name: "PC"})
	}))
	mux.HandleFunc("PUT /v1/blobs/{version_id}", s.auth(s.putBlob))
	mux.HandleFunc("POST /v1/commits", s.auth(s.commit))
	mux.HandleFunc("GET /v1/saves", s.auth(s.list))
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

// FailNextList makes the next GET /v1/saves answer status with a problem
// of code; an empty code answers a body that is not JSON.
func (s *Service) FailNextList(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNextList = &failure{status: status, code: code}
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

// reachable closes the connection of every request while the Service is
// down.
func (s *Service) reachable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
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

// SetHead moves the Head of a Save as another Device would.
func (s *Service) SetHead(key protocol.SaveKey, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveOf(key).head = &id
}

func (s *Service) saveOf(key protocol.SaveKey) *save {
	sv, ok := s.saves[key]
	if !ok {
		s.seq++
		sv = &save{id: "save-" + strconv.Itoa(s.seq), key: key}
		s.saves[key] = sv
	}
	return sv
}

func (s *Service) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+Token {
			problem(w, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
			return
		}
		next(w, r)
	}
}

func (s *Service) putBlob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("version_id")
	info, err := version.VerifyArchive(r.Body, id, 1<<30)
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
	s.blobs[id] = info
	s.puts++
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, protocol.BlobInfo{VersionID: id, CompressedBytes: r.ContentLength, SizeBytes: info.SizeBytes, FileCount: info.FileCount})
}

func (s *Service) commit(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := s.blobs[req.VersionID]; !ok {
		problem(w, http.StatusUnprocessableEntity, protocol.CodeBlobMissing)
		return
	}
	sv := s.saveOf(req.Key)
	same := func(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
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
	default:
		var c *conflict
		for i := range sv.conflicts {
			if sv.conflicts[i].head == *sv.head && sv.conflicts[i].incoming == req.VersionID {
				c = &sv.conflicts[i]
			}
		}
		if c == nil {
			s.seq++
			sv.conflicts = append(sv.conflicts, conflict{id: fmt.Sprintf("0190a1b2-c3d4-7e5f-8a9b-%012d", s.seq), head: *sv.head, incoming: req.VersionID, base: req.BaseVersionID})
			c = &sv.conflicts[len(sv.conflicts)-1]
		}
		headChanged(w, sv, c.id)
		return
	}
	writeJSON(w, http.StatusOK, protocol.CommitResponse{SaveID: sv.id, Head: *sv.head})
}

// headChanged answers 409 head_changed with the Head and a Conflict.
func headChanged(w http.ResponseWriter, sv *save, conflictID string) {
	head := *sv.head
	w.Header().Set("Content-Type", protocol.MediaTypeProblem)
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(protocol.Problem{
		Type: "about:blank", Title: http.StatusText(http.StatusConflict), Status: http.StatusConflict,
		Code: protocol.CodeHeadChanged, Head: &head, SaveID: sv.id, ConflictID: conflictID,
	})
}

func (s *Service) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.failNextList; f != nil {
		s.failNextList = nil
		fail(w, f)
		return
	}
	out := protocol.SavesResponse{Saves: []protocol.SaveInfo{}}
	for _, sv := range s.saves {
		info := protocol.SaveInfo{SaveID: sv.id, Key: sv.key, Head: sv.head, OpenConflicts: []protocol.ConflictInfo{}}
		for _, c := range sv.conflicts {
			info.OpenConflicts = append(info.OpenConflicts, protocol.ConflictInfo{
				ConflictID: c.id, BaseVersionID: c.base,
				Versions: []protocol.VersionInfo{{VersionID: c.head, DeviceID: DeviceID}, {VersionID: c.incoming, DeviceID: DeviceID}},
			})
		}
		out.Saves = append(out.Saves, info)
	}
	sort.Slice(out.Saves, func(i, j int) bool { return strings.Compare(out.Saves[i].Key.TitleID, out.Saves[j].Key.TitleID) < 0 })
	writeJSON(w, http.StatusOK, out)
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
