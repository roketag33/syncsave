package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// E03-REQ-33, E03-REQ-35: the client sends a binding with the device token
// and reads the bindings of the Player; a problem answer is a ProblemError.
func TestGameBindingCalls(t *testing.T) {
	updated := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	var kept []protocol.GameBindingRecord
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/game-bindings" || r.URL.RawQuery != "" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		switch r.Method {
		case http.MethodPut:
			if ct := r.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q", ct)
			}
			var in protocol.GameBinding
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				t.Errorf("body: %v", err)
			}
			if in.Name == "refused" {
				w.Header().Set("Content-Type", protocol.MediaTypeProblem)
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 409, Code: protocol.CodeTooManyGameBindings})
				return
			}
			rec := protocol.GameBindingRecord{GameBinding: in, UpdatedAt: updated}
			kept = append(kept, rec)
			_ = json.NewEncoder(w).Encode(rec)
		case http.MethodGet:
			if kept == nil {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			_ = json.NewEncoder(w).Encode(protocol.GameBindingsResponse{Bindings: kept})
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	empty, err := c.GameBindings(ctx)
	if err != nil || empty.Bindings == nil || len(empty.Bindings) != 0 {
		t.Fatalf("GameBindings before any write = %+v, %v; want an empty list", empty, err)
	}

	b := protocol.GameBinding{System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart"}
	rec, err := c.PutGameBinding(ctx, b)
	if err != nil || rec.GameBinding != b || !rec.UpdatedAt.Equal(updated) {
		t.Fatalf("PutGameBinding = %+v, %v", rec, err)
	}
	got, err := c.GameBindings(ctx)
	if err != nil || len(got.Bindings) != 1 || got.Bindings[0].GameBinding != b {
		t.Fatalf("GameBindings = %+v, %v", got, err)
	}

	refused := b
	refused.Name = "refused"
	if _, err := c.PutGameBinding(ctx, refused); !IsCode(err, protocol.CodeTooManyGameBindings) {
		t.Errorf("refused binding: %v, want %s", err, protocol.CodeTooManyGameBindings)
	}

	wrong, err := New(srv.URL, "ssd_"+"WRONGwrongWRONGwrongWRONGwrongWRONGwrong123", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrong.GameBindings(ctx); err == nil {
		t.Error("a wrong token must fail")
	}
}
