package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// GameBindingStore is the part of the database that keeps the confirmed
// game bindings of the Players (story 3.3).
type GameBindingStore interface {
	PutGameBinding(ctx context.Context, in store.GameBindingInput) (store.GameBindingRecord, error)
	GameBindings(ctx context.Context, playerID string) ([]store.GameBindingRecord, error)
}

// handleGetGameBindings answers GET /v1/game-bindings: every binding of the
// Player of the token (E03-REQ-34, E03-REQ-35).
func (s *server) handleGetGameBindings(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.games == nil {
		s.gameBindingsDisabled(w, r)
		return
	}
	recs, err := s.games.GameBindings(r.Context(), dev.PlayerID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := protocol.GameBindingsResponse{Bindings: make([]protocol.GameBindingRecord, 0, len(recs))}
	for _, rec := range recs {
		out.Bindings = append(out.Bindings, gameBindingRecord(rec))
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePutGameBinding answers PUT /v1/game-bindings: the binding of a Save
// reference that a Device of the Player confirmed, replacing the one of the
// same (system, ref) (E03-REQ-33). The body is decoded strictly.
func (s *server) handlePutGameBinding(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.games == nil {
		s.gameBindingsDisabled(w, r)
		return
	}
	var in protocol.GameBinding
	if !s.decodeStrictJSON(w, r, &in, "the body must be a JSON game binding") {
		return
	}
	if err := in.Validate(); err != nil {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, err.Error())
		return
	}
	rec, err := s.games.PutGameBinding(r.Context(), store.GameBindingInput{
		PlayerID: dev.PlayerID, DeviceID: dev.ID,
		System: in.System, Ref: in.Ref, GameID: in.GameID, Name: in.Name,
	})
	if errors.Is(err, store.ErrTooManyGameBindings) {
		s.problem(w, r, http.StatusConflict, protocol.CodeTooManyGameBindings,
			"the Player already has the largest number of game bindings")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, gameBindingRecord(rec))
}

func (s *server) gameBindingsDisabled(w http.ResponseWriter, r *http.Request) {
	s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "game bindings are not configured on this Service")
}

func gameBindingRecord(rec store.GameBindingRecord) protocol.GameBindingRecord {
	return protocol.GameBindingRecord{
		GameBinding: protocol.GameBinding{System: rec.System, Ref: rec.Ref, GameID: rec.GameID, Name: rec.Name},
		UpdatedAt:   rec.UpdatedAt.UTC(),
	}
}

// decodeStrictJSON is decodeJSON with unknown fields refused.
func (s *server) decodeStrictJSON(w http.ResponseWriter, r *http.Request, v any, detail string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, "the request body is too large")
			return false
		}
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, detail)
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "unexpected data after the JSON object")
		return false
	}
	return true
}
