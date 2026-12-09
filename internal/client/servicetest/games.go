package servicetest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/protocol"
)

// GameBindings returns the confirmed game bindings of a Player, ordered by
// system then ref, as GET /v1/game-bindings serves them.
func (s *Service) GameBindings(player string) []protocol.GameBindingRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.gameBindings[player])
}

func (s *Service) listGameBindings(w http.ResponseWriter, _ *http.Request, d device) {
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
