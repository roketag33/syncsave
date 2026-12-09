package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/store"
)

// withGameBindings returns a copy of e whose server keeps game bindings in
// the store of e.
func withGameBindings(t *testing.T, e *env) *env {
	t.Helper()
	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, GameBindings: e.st})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	g := *e
	g.srv = srv
	return &g
}

// E03-REQ-33, E03-REQ-34: a Device keeps a binding of its Player and every
// Device of that Player reads it; another Player sees none.
func TestAPIGameBindings(t *testing.T) {
	e := newEnv(t, 0)

	// Without a store of game bindings: 503 sync_disabled.
	problem(t, e.do(http.MethodGet, "/v1/game-bindings", e.token, nil), http.StatusServiceUnavailable, protocol.CodeSyncDisabled)
	problem(t, e.send(http.MethodPut, "/v1/game-bindings", e.token, protocol.GameBinding{
		System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000",
	}), http.StatusServiceUnavailable, protocol.CodeSyncDisabled)

	g := withGameBindings(t, e)

	// Without a token: 401.
	problem(t, g.do(http.MethodGet, "/v1/game-bindings", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, g.send(http.MethodPut, "/v1/game-bindings", "", protocol.GameBinding{}), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	// Another method: 405.
	problem(t, g.do(http.MethodPost, "/v1/game-bindings", g.token, nil), http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)

	empty := decode[protocol.GameBindingsResponse](t, g.do(http.MethodGet, "/v1/game-bindings", g.token, nil), http.StatusOK)
	if empty.Bindings == nil || len(empty.Bindings) != 0 {
		t.Fatalf("bindings before any write = %#v, want an empty list", empty.Bindings)
	}

	// Invalid bodies: 400, nothing kept.
	for name, body := range map[string]string{
		"unknown field":   `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":"","device":"x"}`,
		"control in name": `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":"Kart\u0007"}`,
		"spaces in name":  `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":" Kart"}`,
		"long name":       `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":"` + strings.Repeat("k", protocol.MaxGameNameRunes+1) + `"}`,
		"bad system":      `{"system":"Switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":""}`,
		"empty ref":       `{"system":"switch","ref":"","game_id":"0400000000CD2000","name":""}`,
		"bad game id":     `{"system":"switch","ref":"0400000000CD2000","game_id":"a/b","name":""}`,
		"not JSON":        `not json`,
		"trailing data":   `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":""} {}`,
	} {
		r := g.do(http.MethodPut, "/v1/game-bindings", g.token, strings.NewReader(body))
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, r.status)
			continue
		}
		problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest)
	}

	// Confirm, then name: the second write replaces the first.
	first := decode[protocol.GameBindingRecord](t, g.send(http.MethodPut, "/v1/game-bindings", g.token, protocol.GameBinding{
		System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000",
	}), http.StatusOK)
	if first.Name != "" || first.GameID != "0400000000CD2000" || first.UpdatedAt.IsZero() {
		t.Errorf("first binding = %+v", first)
	}
	named := decode[protocol.GameBindingRecord](t, g.send(http.MethodPut, "/v1/game-bindings", g.token, protocol.GameBinding{
		System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart",
	}), http.StatusOK)
	if named.Name != "Synthetic Kart" {
		t.Errorf("named binding = %+v", named)
	}

	// A second Device of the same Player reads it.
	deckToken, _, _ := g.enroll(g.player)
	got := decode[protocol.GameBindingsResponse](t, g.do(http.MethodGet, "/v1/game-bindings", deckToken, nil), http.StatusOK)
	if len(got.Bindings) != 1 || got.Bindings[0].GameBinding != named.GameBinding || !got.Bindings[0].UpdatedAt.Equal(named.UpdatedAt) {
		t.Errorf("bindings of the second Device = %+v, want [%+v]", got.Bindings, named)
	}

	// Another Player sees none of them.
	otherToken, _, _ := g.enroll("")
	other := decode[protocol.GameBindingsResponse](t, g.do(http.MethodGet, "/v1/game-bindings", otherToken, nil), http.StatusOK)
	if len(other.Bindings) != 0 {
		t.Errorf("bindings of another Player = %+v, want none", other.Bindings)
	}
}

// fullGameBindings is a store of game bindings whose Player keeps the
// largest number of them already.
type fullGameBindings struct{ api.GameBindingStore }

func (fullGameBindings) PutGameBinding(context.Context, store.GameBindingInput) (store.GameBindingRecord, error) {
	return store.GameBindingRecord{}, store.ErrTooManyGameBindings
}

// A Player at the limit of game bindings gets 409 too_many_game_bindings.
func TestAPIGameBindingsLimit(t *testing.T) {
	e := newEnv(t, 0)
	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, GameBindings: fullGameBindings{e.st}})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	g := *e
	g.srv = srv
	problem(t, g.send(http.MethodPut, "/v1/game-bindings", g.token, protocol.GameBinding{
		System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000",
	}), http.StatusConflict, protocol.CodeTooManyGameBindings)
}

// A name that holds an invisible character (zero width space, right-to-left
// override, byte order mark, line separator inside) is refused with 400 and
// nothing is kept; a body without a name keeps a binding without a name.
func TestAPIGameBindingsInvisibleName(t *testing.T) {
	g := withGameBindings(t, newEnv(t, 0))
	for label, name := range map[string]string{
		"zero width space": "Synthetic" + string(rune(0x200B)) + "Kart",
		"right-to-left":    "Synthetic " + string(rune(0x202E)) + "traK",
		"byte order mark":  string(rune(0xFEFF)) + "Synthetic Kart",
		"line separator":   "Synthetic" + string(rune(0x2028)) + "Kart",
	} {
		r := g.send(http.MethodPut, "/v1/game-bindings", g.token, protocol.GameBinding{
			System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: name,
		})
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", label, r.status)
			continue
		}
		problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest)
	}
	empty := decode[protocol.GameBindingsResponse](t, g.do(http.MethodGet, "/v1/game-bindings", g.token, nil), http.StatusOK)
	if len(empty.Bindings) != 0 {
		t.Fatalf("a refused name was kept: %+v", empty.Bindings)
	}

	body := `{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000"}`
	rec := decode[protocol.GameBindingRecord](t, g.do(http.MethodPut, "/v1/game-bindings", g.token, strings.NewReader(body)), http.StatusOK)
	if rec.Name != "" || rec.GameID != "0400000000CD2000" {
		t.Errorf("binding without a name = %+v", rec)
	}
}
