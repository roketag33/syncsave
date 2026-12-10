package console

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// ECR-41: six games stay visible with "To decide", "Failed" and its cause,
// in every language and layout, above the help bar.
func TestHomeKeepsSixGames(t *testing.T) {
	cat := loadCatalog(t)
	for _, lang := range []string{"en", "fr", "es"} {
		for _, layout := range []string{LayoutNintendo, LayoutXbox} {
			m := sampleModel(ScreenHome, lang, layout)
			m.Focus = 0
			f := Render(cat, m)
			var games []DrawnText
			helpTop := Height
			for _, d := range f.Texts {
				switch {
				case d.Key == "":
					games = append(games, d)
				case strings.HasPrefix(d.Key, "console.help."):
					helpTop = min(helpTop, d.Rect.Min.Y)
				}
			}
			if len(games) != VisibleGames {
				t.Fatalf("%s/%s: %d game lines, want %d", lang, layout, len(games), VisibleGames)
			}
			if last := games[len(games)-1]; last.Rect.Max.Y > helpTop-12 {
				t.Errorf("%s/%s: the last game ends at %d, the help bar starts at %d", lang, layout, last.Rect.Max.Y, helpTop)
			}
			if len(withKey(f, "desktop.cause.storage_error")) != 1 || len(withKey(f, "console.home.to_decide")) != 1 {
				t.Errorf("%s/%s: %v", lang, layout, contentKeys(f))
			}
		}
	}
}

// E06-REQ-51: a failure without a cause shows the generic one.
func TestHomeFailedWithoutCause(t *testing.T) {
	key := conflictKey("REF1")
	api := &fakeAPI{
		status: daemon.StatusResult{Enrolled: true, Saves: []daemon.StatusSave{{Key: key,
			Bindings: []daemon.StatusBinding{{Adapter: "retroarch-mgba", State: daemon.StateFailed}}}}},
		games: daemon.GamesResult{Games: []daemon.GameResult{{System: "gba", Ref: "REF1", Name: "Game 1", Key: &key}}},
	}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	if m := app.Start(context.Background()); m.Global != "console.global.failed" || m.Cause != "desktop.cause.generic" {
		t.Fatalf("global %q cause %q", m.Global, m.Cause)
	}
}

// E06-REQ-49: when "To decide" comes or goes, the focus stays on the same
// entry.
func TestHomeFocusFollowsToDecide(t *testing.T) {
	api := &fakeAPI{status: daemon.StatusResult{Enrolled: true}, games: nineGames()}
	app, clk, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonDown)
	m := app.Press(ctx, ButtonDown) // Game 2
	if m.Focus != 2 {
		t.Fatalf("focus %d", m.Focus)
	}
	api.status.Saves = []daemon.StatusSave{{Key: conflictKey("REF9"), Conflict: &daemon.StatusConflict{ConflictID: "c"}}}
	clk.now += time.Minute
	if m = app.Tick(ctx); m.ToDecide != 1 || m.Focus != 3 {
		t.Fatalf("to decide %d focus %d, want the focus still on Game 2 (3)", m.ToDecide, m.Focus)
	}
	api.status.Saves = nil
	clk.now += time.Minute
	if m = app.Tick(ctx); m.ToDecide != 0 || m.Focus != 2 {
		t.Fatalf("to decide %d focus %d, want 2", m.ToDecide, m.Focus)
	}
}

// A Daemon that does not answer the gate: the initial load gives up after
// its limit and the game starts; a choice that does not answer keeps
// ECR-43 with its error, and B still postpones.
func TestGateCallsAreBounded(t *testing.T) {
	block := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	api := &blockingAPI{conflicts: block}
	app, _ := newGateTestApp(t, &api.fakeAPI)
	app.api = api
	app.callLimit = 10 * time.Millisecond
	app.Start(context.Background())
	if !app.Done() {
		t.Fatal("the gate waits for Conflicts that never come")
	}

	api = &blockingAPI{resolve: block}
	api.fakeAPI.conflicts = daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}
	app, clk := newGateTestApp(t, &api.fakeAPI)
	app.api = api
	app.callLimit = 10 * time.Millisecond
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	m := app.Tick(ctx)
	if m.Screen != ScreenConflict || m.Err == "" || app.Done() {
		t.Fatalf("screen %v err %q done %v", m.Screen, m.Err, app.Done())
	}
	app.Press(ctx, ButtonSouth)
	if !app.Done() || len(api.laters) != 1 {
		t.Fatalf("done %v laters %v", app.Done(), api.laters)
	}
	if NewGateApp(api, nil, Config{}, clk, nil).callLimit != GateCallLimit {
		t.Error("the gate has no limit on its calls")
	}
}

// blockingAPI is fakeAPI whose Conflicts or Resolve may wait for the end
// of their context.
type blockingAPI struct {
	fakeAPI
	conflicts func(context.Context) error
	resolve   func(context.Context) error
}

func (b *blockingAPI) Conflicts(ctx context.Context) (daemon.ConflictsResult, error) {
	if b.conflicts != nil {
		return daemon.ConflictsResult{}, b.conflicts(ctx)
	}
	return b.fakeAPI.Conflicts(ctx)
}

func (b *blockingAPI) Resolve(ctx context.Context, ref string) (daemon.ResolveResult, error) {
	if b.resolve != nil {
		return daemon.ResolveResult{}, b.resolve(ctx)
	}
	return b.fakeAPI.Resolve(ctx, ref)
}
