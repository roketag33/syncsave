package servicetest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/roketag33/syncsave/internal/protocol"
)

// GameBindings returns the confirmed game bindings of a Player, ordered by
// system then ref, as GET /v1/game-bindings serves them.
func (s *Service) GameBindings(player string) []protocol.GameBindingRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.gameBindings[player])
}

// FailNextGameBinding makes the next PUT /v1/game-bindings answer status
// with a problem of code; nothing is kept.
func (s *Service) FailNextGameBinding(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNextGameBinding = &failure{status: status, code: code}
}

// RefuseGameBindings makes every request on /v1/game-bindings answer
// status with a problem of code, as a Service older than the game bindings
// answers 404 not_found; status 0 undoes it.
func (s *Service) RefuseGameBindings(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuseGameBindings = nil
	if status != 0 {
		s.refuseGameBindings = &failure{status: status, code: code}
	}
}

// HoldNextGameBindings makes the next request on /v1/game-bindings (GET or
// PUT) a slow answer: arrived is closed once the request is received, then
// the answer waits until release is called (or the client gives up, or the
// test ends). No test waits for real.
func (s *Service) HoldNextGameBindings() (arrived <-chan struct{}, release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hold, got := make(chan struct{}), make(chan struct{})
	s.holdNextGames, s.gamesArrived = hold, got
	var once sync.Once
	return got, func() { once.Do(func() { close(hold) }) }
}

// gamesGate applies HoldNextGameBindings and RefuseGameBindings to a
// request on /v1/game-bindings; it reports whether the request goes on.
func (s *Service) gamesGate(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	hold, got := s.holdNextGames, s.gamesArrived
	s.holdNextGames, s.gamesArrived = nil, nil
	s.mu.Unlock()
	if hold != nil {
		close(got)
		select {
		case <-hold:
		case <-r.Context().Done():
			return false
		case <-s.stop:
			return false
		}
	}
	s.mu.Lock()
	refuse := s.refuseGameBindings
	s.mu.Unlock()
	if refuse != nil {
		problem(w, refuse.status, refuse.code)
		return false
	}
	return true
}

func (s *Service) listGameBindings(w http.ResponseWriter, r *http.Request, d device) {
	if !s.gamesGate(w, r) {
		return
	}
	s.mu.Lock()
	out := protocol.GameBindingsResponse{Bindings: slices.Clone(s.gameBindings[d.player])}
	s.mu.Unlock()
	if out.Bindings == nil {
		out.Bindings = []protocol.GameBindingRecord{}
	}
	writeJSON(w, http.StatusOK, out)
}

// putGameBinding keeps a binding of the Player of the token, replacing the
// one of the same (system, ref), with the rules of the Service: strict
// JSON, Validate. The fake Service has no cap.
func (s *Service) putGameBinding(w http.ResponseWriter, r *http.Request, d device) {
	if !s.gamesGate(w, r) {
		return
	}
	s.mu.Lock()
	fail := s.failNextGameBinding
	s.failNextGameBinding = nil
	s.mu.Unlock()
	if fail != nil {
		problem(w, fail.status, fail.code)
		return
	}
	var in protocol.GameBinding
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Validate() != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.mu.Lock()
	s.devMu.Lock()
	now := s.clock
	s.devMu.Unlock()
	rec := protocol.GameBindingRecord{GameBinding: in, UpdatedAt: now.UTC()}
	if s.gameBindings == nil {
		s.gameBindings = map[string][]protocol.GameBindingRecord{}
	}
	list := slices.DeleteFunc(s.gameBindings[d.player], func(b protocol.GameBindingRecord) bool {
		return b.System == in.System && b.Ref == in.Ref
	})
	list = append(list, rec)
	slices.SortFunc(list, func(a, b protocol.GameBindingRecord) int {
		if c := strings.Compare(a.System, b.System); c != 0 {
			return c
		}
		return strings.Compare(a.Ref, b.Ref)
	})
	s.gameBindings[d.player] = list
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, rec)
}
