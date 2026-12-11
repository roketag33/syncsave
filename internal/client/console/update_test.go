package console

import (
	"context"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// Story 6.4, INV-9: while the last update is refused, the home screen shows
// console.update.refused under a state that names no failure of a
// synchronisation; a failed synchronisation keeps its own cause.
func TestHomeShowsARefusedUpdate(t *testing.T) {
	key := conflictKey("REF1")
	api := &fakeAPI{
		status: daemon.StatusResult{Enrolled: true,
			Saves: []daemon.StatusSave{{Key: key,
				Bindings: []daemon.StatusBinding{{Adapter: "retroarch-mgba", State: daemon.StateUpToDate}}}},
			UpdateFailure: &daemon.UpdateFailure{Code: "update_invalid_signature"}},
		games: daemon.GamesResult{Games: []daemon.GameResult{{System: "gba", Ref: "REF1", Name: "Game 1", Key: &key}}},
	}
	app, clk, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	m := app.Start(ctx)
	if m.Global != "console.global.ok" || m.Cause != "console.update.refused" {
		t.Fatalf("global %q cause %q", m.Global, m.Cause)
	}
	if g := withKey(Render(cat, m), "console.update.refused"); len(g) != 1 || g[0].Text != "Update refused, this version is kept" {
		t.Fatalf("refusal drawn as %+v", g)
	}

	// A failed synchronisation shows its own cause first.
	api.status.Saves[0].Bindings[0] = daemon.StatusBinding{Adapter: "retroarch-mgba", State: daemon.StateFailed, Cause: daemon.CauseStorageError}
	clk.now += time.Minute
	if m = app.Tick(ctx); m.Global != "console.global.failed" || m.Cause != "desktop.cause.storage_error" {
		t.Fatalf("with a failed sync: global %q cause %q", m.Global, m.Cause)
	}

	// A Service out of reach or a release without a file for the console
	// refuses nothing.
	api.status.Saves[0].Bindings[0] = daemon.StatusBinding{Adapter: "retroarch-mgba", State: daemon.StateUpToDate}
	for _, code := range []string{daemon.CodeUpdateUnreachable, daemon.CodeUpdateNoFile} {
		api.status.UpdateFailure = &daemon.UpdateFailure{Code: code}
		clk.now += time.Minute
		if m = app.Tick(ctx); m.Cause != "" {
			t.Fatalf("%s: cause %q", code, m.Cause)
		}
	}

	// Once an update check succeeds, the refusal goes.
	api.status.UpdateFailure = nil
	clk.now += time.Minute
	if m = app.Tick(ctx); m.Global != "console.global.ok" || m.Cause != "" {
		t.Fatalf("after a success: global %q cause %q", m.Global, m.Cause)
	}
}

// The refusal holds on one line of 24 px in every language.
func TestRefusedUpdateFitsOneLine(t *testing.T) {
	cat := loadCatalog(t)
	for _, lang := range []string{"en", "fr", "es"} {
		text := cat.T(lang, "console.update.refused")
		if text == "" || text == "console.update.refused" {
			t.Fatalf("%s: no text", lang)
		}
		if w := measure(style{px: bodyPX, col: colInk2}, text); w > contentWidth {
			t.Errorf("%s: %q is %d px wide, over %d", lang, text, w, contentWidth)
		}
	}
}
