package localapi_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// shortcutExec answers ResolveShortcut with a canned result and records the
// game ids. The other operations are not called.
type shortcutExec struct {
	daemon.Executor

	mu  sync.Mutex
	ids []string
	res daemon.ShortcutResult
	err error
}

func (f *shortcutExec) ResolveShortcut(_ context.Context, gameID string) (daemon.ShortcutResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ids = append(f.ids, gameID)
	return f.res, f.err
}

func (f *shortcutExec) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ids)
}

// Story 5.1 (E05-REQ-10): POST /v1/shortcuts/resolve gives the link of the
// Daemon unchanged through Handler and Client; a body without game_id or
// with an unknown field is refused before the Daemon; GET is refused; an
// executor that does not link shortcuts answers 404 not_found.
func TestLocalAPIResolveShortcut(t *testing.T) {
	f := &shortcutExec{res: daemon.ShortcutResult{
		GameID: "11400291203571089408", Linked: true, Name: "dolphin-emu",
		Adapters: []string{"dolphin-gc", "dolphin-gc-card", "dolphin-wii"},
	}}
	c, srv := dialFake(t, f)
	got, err := c.ResolveShortcut(context.Background(), "11400291203571089408")
	if err != nil || got.Name != "dolphin-emu" || !got.Linked || len(got.Adapters) != 3 {
		t.Errorf("resolve through the local API = %+v, %v", got, err)
	}
	resp := sendLocal(t, srv, http.MethodPost, "/v1/shortcuts/resolve", `{"game_id":"11400291203571089408"}`)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := `{"game_id":"11400291203571089408","linked":true,"adapter":"","adapters":["dolphin-gc","dolphin-gc-card","dolphin-wii"],"name":"dolphin-emu"}` + "\n"
	if resp.StatusCode != http.StatusOK || string(raw) != want {
		t.Errorf("POST /v1/shortcuts/resolve = %d %q; want %q", resp.StatusCode, raw, want)
	}
	for _, body := range []string{"", `{}`, `{"game_id":""}`, `{"game_id":"1","extra":1}`} {
		if p := problemOf(t, sendLocal(t, srv, http.MethodPost, "/v1/shortcuts/resolve", body)); p.Status != http.StatusBadRequest {
			t.Errorf("body %q: %+v, want 400", body, p)
		}
	}
	resp = sendLocal(t, srv, http.MethodGet, "/v1/shortcuts/resolve", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: status %d, want 405", resp.StatusCode)
	}
	f.err = &daemon.OpError{Code: daemon.CodeInvalidRequest, Message: "the game id must be a decimal number of 64 bits"}
	if p := problemOf(t, sendLocal(t, srv, http.MethodPost, "/v1/shortcuts/resolve", `{"game_id":"x"}`)); p.Status != http.StatusBadRequest || p.Code != daemon.CodeInvalidRequest {
		t.Errorf("invalid_request: %+v", p)
	}
	if ids := f.calls(); !slices.Equal(ids, []string{"11400291203571089408", "11400291203571089408", "x"}) {
		t.Errorf("game ids reaching the Daemon %q", ids)
	}

	_, srv2 := dialFake(t, &accountWebExec{})
	if p := problemOf(t, sendLocal(t, srv2, http.MethodPost, "/v1/shortcuts/resolve", `{"game_id":"1"}`)); p.Status != http.StatusNotFound || p.Code != "not_found" {
		t.Errorf("executor without shortcuts: %+v", p)
	}
}
