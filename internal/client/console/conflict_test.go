package console

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 6.2: ECR-43, the hold of A, B for later, the offline screen of the
// gate, "To decide ({n})" and "Failed" on the home screen.

func conflictKey(title string) protocol.SaveKey {
	return protocol.SaveKey{System: "gba", TitleID: title, FormatFamily: "sram", Slot: "0"}
}

func ptr[T any](v T) *T { return &v }

// conflictOf is an open Conflict of title: a version of this console not
// sent yet, and one of a PC received by the Service.
func conflictOf(title string) daemon.ConflictEntry {
	return daemon.ConflictEntry{
		Key: conflictKey(title), ConflictID: "conflict-" + title, KnownHere: true,
		Versions: []daemon.ConflictVersions{
			{VersionID: "sha256:pc-" + title, DeviceName: "Desktop PC", SessionDurationMS: ptr(int64(9600000)), ReceivedAt: ptr(time.Unix(1700000000, 0))},
			{VersionID: "sha256:here-" + title, ThisDevice: true, Adapter: "retroarch-mgba", SessionDurationMS: ptr(int64(3900000))},
		},
	}
}

// scriptInput gives timed button events on a fakeClock: Next moves the
// clock to the next event within its wait, or by the whole wait.
type scriptInput struct {
	t      *testing.T
	clk    *fakeClock
	events []timedEvent
}

type timedEvent struct {
	at time.Duration
	e  Event
}

func (s *scriptInput) Next(_ context.Context, wait time.Duration) (Event, error) {
	if s.clk.now > time.Minute {
		s.t.Fatal("the screen still runs after a minute")
	}
	if len(s.events) > 0 && s.events[0].at <= s.clk.now+wait {
		s.clk.now = max(s.clk.now, s.events[0].at)
		e := s.events[0].e
		s.events = s.events[1:]
		return e, nil
	}
	s.clk.now += wait
	return Event{}, nil
}

func (*scriptInput) Close() error { return nil }

// nullDisplay counts the frames shown.
type nullDisplay struct{ frames int }

func (d *nullDisplay) Show(*image.RGBA) error { d.frames++; return nil }
func (*nullDisplay) Close() error             { return nil }

func newGateTestApp(t *testing.T, api *fakeAPI, keys ...protocol.SaveKey) (*App, *fakeClock) {
	t.Helper()
	clk := &fakeClock{}
	cfg := Config{Server: testServer, ButtonLayout: LayoutNintendo, Lang: "en"}
	return NewGateApp(api, loadCatalog(t), cfg, clk, keys), clk
}

// E06-REQ-45, CONF-6: A held 799 ms then let go chooses nothing; held
// 800 ms it chooses the focused version, then the game starts.
func TestHoldConfirm799And800(t *testing.T) {
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}}
	app, clk := newGateTestApp(t, api, conflictKey("REF1"))
	ctx := context.Background()
	m := app.Start(ctx)
	if m.Screen != ScreenConflict || m.Conflict == nil || len(m.Conflict.Options) != 2 {
		t.Fatalf("screen %v conflict %+v, want ECR-43 with two versions", m.Screen, m.Conflict)
	}
	// This device first, then the other in the order of the Service.
	if !m.Conflict.Options[0].ThisDevice || m.Conflict.Options[1].Device != "Desktop PC" {
		t.Fatalf("options %+v", m.Conflict.Options)
	}
	app.Press(ctx, ButtonDown) // the version of the PC
	app.Press(ctx, ButtonEast)
	clk.now += 799 * time.Millisecond
	if m = app.Tick(ctx); m.Hold <= 0 || m.Hold >= HoldConfirm {
		t.Fatalf("gauge %v at 799 ms", m.Hold)
	}
	m = app.Release(ctx, ButtonEast)
	if len(api.resolved) != 0 || m.Screen != ScreenConflict || m.Hold != 0 || app.Done() {
		t.Fatalf("799 ms: resolved %v screen %v hold %v", api.resolved, m.Screen, m.Hold)
	}
	// A single press never chooses (CONF-6).
	app.Press(ctx, ButtonEast)
	app.Release(ctx, ButtonEast)
	if len(api.resolved) != 0 {
		t.Fatalf("a single press chose %v", api.resolved)
	}
	app.Press(ctx, ButtonEast)
	clk.now += 800 * time.Millisecond
	m = app.Tick(ctx)
	if !slices.Equal(api.resolved, []string{"sha256:pc-REF1"}) || m.Screen != ScreenConflictDone {
		t.Fatalf("800 ms: resolved %v screen %v", api.resolved, m.Screen)
	}
	// The confirmation may wrap: its lines are read together.
	done := withKey(Render(loadCatalog(t), m), "conflict.done")
	var text []string
	for _, d := range done {
		text = append(text, d.Text)
	}
	if len(done) == 0 || !strings.Contains(strings.Join(text, " "), "Desktop PC") {
		t.Fatalf("confirmation %+v", done)
	}
	app.Release(ctx, ButtonEast) // the release after the choice changes nothing
	clk.now += doneFor
	app.Tick(ctx)
	if !app.Done() {
		t.Fatal("the gate is not done after the choice")
	}
}

// E06-REQ-45: a release at 800 ms or later chooses, even between ticks.
func TestReleaseAfterHoldChooses(t *testing.T) {
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}}
	app, clk := newGateTestApp(t, api)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	clk.now += 900 * time.Millisecond
	app.Release(ctx, ButtonEast)
	if !slices.Equal(api.resolved, []string{"sha256:here-REF1"}) {
		t.Fatalf("resolved %v", api.resolved)
	}
}

// E06-REQ-46, INV-18: B postpones the Conflict and the game starts with
// the version of the console; nothing is chosen.
func TestConflictLaterStartsTheGame(t *testing.T) {
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1"), conflictOf("REF2")}}}
	app, _ := newGateTestApp(t, api, conflictKey("REF1"))
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonSouth)
	if !app.Done() || len(api.resolved) != 0 || !slices.Equal(api.laters, []string{"conflict-REF1"}) {
		t.Fatalf("done %v resolved %v laters %v", app.Done(), api.resolved, api.laters)
	}
}

// A Conflict found on this device and not sent has no id: B postpones it
// by the version of this device.
func TestConflictLaterWithoutID(t *testing.T) {
	c := conflictOf("REF1")
	c.ConflictID = ""
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{c}}}
	app, _ := newGateTestApp(t, api)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonSouth)
	if !slices.Equal(api.laters, []string{"sha256:here-REF1"}) {
		t.Fatalf("laters %v", api.laters)
	}
}

// E06-REQ-45: a refused choice keeps the screen with its reason.
func TestResolveRefusedKeepsTheScreen(t *testing.T) {
	api := &fakeAPI{
		conflicts:  daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}},
		resolveErr: &daemon.OpError{Code: daemon.CodeUnsentVersion, Message: "not sent"},
	}
	app, clk := newGateTestApp(t, api)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	m := app.Tick(ctx)
	if m.Screen != ScreenConflict || m.Err != "desktop.conflict.error.unsent_version" || app.Done() {
		t.Fatalf("screen %v err %q done %v", m.Screen, m.Err, app.Done())
	}
	if len(withKey(Render(loadCatalog(t), m), "desktop.conflict.error.unsent_version")) == 0 {
		t.Fatal("the reason is not drawn")
	}
	api.resolveErr = &daemon.OpError{Code: daemon.CodeServiceUnreachable}
	app.Press(ctx, ButtonEast)
	clk.now += HoldConfirm
	if m = app.Tick(ctx); m.Err != "desktop.conflict.error.service_unreachable" {
		t.Fatalf("err %q", m.Err)
	}
}

// Offline, no version can be chosen: the screen says so, and B stays.
func TestConflictOfflineCannotChoose(t *testing.T) {
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Offline: true, Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}}
	app, clk := newGateTestApp(t, api)
	ctx := context.Background()
	m := app.Start(ctx)
	f := Render(loadCatalog(t), m)
	if len(withKey(f, "desktop.conflict.offline")) == 0 || len(withKey(f, "console.help.hold_take")) != 0 {
		t.Fatalf("offline conflict screen: %v", contentKeys(f))
	}
	app.Press(ctx, ButtonEast)
	clk.now += 2 * HoldConfirm
	app.Tick(ctx)
	app.Release(ctx, ButtonEast)
	if len(api.resolved) != 0 {
		t.Fatalf("chose %v offline", api.resolved)
	}
	app.Press(ctx, ButtonSouth)
	if !app.Done() || len(api.laters) != 1 {
		t.Fatalf("done %v laters %v", app.Done(), api.laters)
	}
}

// A gate whose Conflicts cannot be listed lets the game start.
func TestGateConflictsUnavailable(t *testing.T) {
	api := &fakeAPI{conflictsErr: errors.New("local API down")}
	app, _ := newGateTestApp(t, api)
	app.Start(context.Background())
	if !app.Done() {
		t.Fatal("the gate waits without its Conflicts")
	}
}

// E06-REQ-44, E06-REQ-47, E06-REQ-48, CONF-2: both versions are drawn with
// the same sizes and colours, the focus shows by a bar and a background
// only, no text ranks them; conflict.reassure is drawn; the warning of a
// doubtful clock is drawn next to the date of that version only.
func TestConflictScreenTreatsBothAlike(t *testing.T) {
	cat := loadCatalog(t)
	for _, lang := range []string{"en", "fr", "es"} {
		for _, focus := range []int{0, 1} {
			m := sampleModel(ScreenConflict, lang, LayoutNintendo)
			m.Focus = focus
			f := Render(cat, m)
			labels := append(withKey(f, "conflict.this_device"), withKey(f, "conflict.from_device")...)
			sessions := append(withKey(f, "conflict.session"), withKey(f, "desktop.card.session_unknown")...)
			if len(labels) != 2 || len(sessions) != 2 {
				t.Fatalf("%s: labels %+v sessions %+v", lang, labels, sessions)
			}
			for _, pair := range [][]DrawnText{labels, sessions} {
				if pair[0].PX != pair[1].PX || pair[0].Color != pair[1].Color {
					t.Errorf("%s focus %d: %q (%d px, %v) and %q (%d px, %v) differ", lang, focus,
						pair[0].Text, pair[0].PX, pair[0].Color, pair[1].Text, pair[1].PX, pair[1].Color)
				}
			}
			if !labels[focus].Focused || labels[1-focus].Focused {
				t.Errorf("%s: focus %d not on its version", lang, focus)
			}
			if len(withKey(f, "conflict.reassure")) == 0 || len(withKey(f, "console.conflict.safe")) == 0 {
				t.Errorf("%s: reassurance missing: %v", lang, contentKeys(f))
			}
			warn := withKey(f, "conflict.clock_warning")
			saved := withKey(f, "console.conflict.saved")
			if len(warn) != 1 || len(saved) != 1 || warn[0].Rect.Min.Y <= saved[0].Rect.Min.Y {
				t.Errorf("%s: clock warning %+v next to the date %+v", lang, warn, saved)
			}
			allowed := []string{"conflict.title", "console.conflict.safe", "conflict.this_device", "conflict.from_device",
				"conflict.session", "desktop.card.session_unknown", "console.conflict.saved", "conflict.clock_warning",
				"conflict.reassure", "console.help.hold_take", "console.help.later"}
			for _, d := range f.Texts {
				if !slices.Contains(allowed, d.Key) {
					t.Errorf("%s: unexpected text %q (%q) on ECR-43", lang, d.Text, d.Key)
				}
			}
		}
	}
}

// The gauge of hold-to-confirm fills with the hold (DESIGN.md).
func TestConflictGauge(t *testing.T) {
	cat := loadCatalog(t)
	m := sampleModel(ScreenConflict, "en", LayoutNintendo)
	m.Hold = 0
	empty := Render(cat, m)
	m.Hold = HoldConfirm / 2
	half := Render(cat, m)
	accent := func(f Frame) int {
		n := 0
		b := f.Image.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if f.Image.RGBAAt(x, y) == colAccent {
					n++
				}
			}
		}
		return n
	}
	if accent(half) <= accent(empty) {
		t.Fatal("the gauge does not fill")
	}
}

// E06-REQ-49, E06-REQ-50: Conflicts born while sending show as "To
// decide (3)" first, without any screen opening by itself; A opens them
// one at a time, then the home screen comes back.
func TestHomeToDecide(t *testing.T) {
	var saves []daemon.StatusSave
	var entries []daemon.ConflictEntry
	for _, ref := range []string{"REF1", "REF2", "REF3"} {
		saves = append(saves, daemon.StatusSave{Key: conflictKey(ref), Conflict: &daemon.StatusConflict{ConflictID: "conflict-" + ref},
			Bindings: []daemon.StatusBinding{{Adapter: "retroarch-mgba", State: daemon.StateConflict}}})
		entries = append(entries, conflictOf(ref))
	}
	api := &fakeAPI{
		status:    daemon.StatusResult{Enrolled: true, Saves: saves},
		games:     nineGames(),
		conflicts: daemon.ConflictsResult{Conflicts: entries},
	}
	app, clk, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	m := app.Start(ctx)
	clk.now += time.Minute
	m = app.Tick(ctx)
	if m.Screen != ScreenHome || m.ToDecide != 3 || m.Focus != 0 {
		t.Fatalf("screen %v to decide %d focus %d", m.Screen, m.ToDecide, m.Focus)
	}
	f := Render(cat, m)
	td := withKey(f, "console.home.to_decide")
	if len(td) != 1 || td[0].Text != "To decide (3)" || !td[0].Focused {
		t.Fatalf("entry %+v", td)
	}
	if keys := contentKeys(f); slices.Index(keys, "console.home.to_decide") > slices.Index(keys, "console.home.sync_now") {
		t.Errorf("To decide is not first: %v", keys)
	}
	if got := gameNames(f); len(got) != 6 {
		t.Errorf("game lines %v, want 6 below the entry", got)
	}
	m = app.Press(ctx, ButtonEast)
	for i, ref := range []string{"REF1", "REF2", "REF3"} {
		if m.Screen != ScreenConflict || m.Conflict.Options[0].VersionID != "sha256:here-"+ref {
			t.Fatalf("conflict %d: screen %v %+v", i, m.Screen, m.Conflict)
		}
		m = app.Press(ctx, ButtonSouth)
	}
	if m.Screen != ScreenHome || app.Done() || len(api.laters) != 3 {
		t.Fatalf("after the Conflicts: screen %v done %v laters %v", m.Screen, app.Done(), api.laters)
	}
	// Sync now is under the entry.
	m = app.Press(ctx, ButtonDown)
	m = app.Press(ctx, ButtonEast)
	if !m.Syncing {
		t.Fatal("Sync now is not under To decide")
	}
}

// E06-REQ-51, INV-9: a failed Binding shows "Failed" and its cause until a
// synchronisation succeeds.
func TestHomeFailedShowsTheCause(t *testing.T) {
	key := conflictKey("REF1")
	api := &fakeAPI{
		status: daemon.StatusResult{Enrolled: true, Offline: true, Saves: []daemon.StatusSave{{Key: key,
			Bindings: []daemon.StatusBinding{{Adapter: "retroarch-mgba", State: daemon.StateFailed, Cause: daemon.CauseStorageError}}}}},
		games: daemon.GamesResult{Games: []daemon.GameResult{{System: "gba", Ref: "REF1", Name: "Game 1", Key: &key}}},
	}
	app, clk, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	m := app.Start(ctx)
	if m.Global != "console.global.failed" || m.Cause != "desktop.cause.storage_error" {
		t.Fatalf("global %q cause %q", m.Global, m.Cause)
	}
	f := Render(cat, m)
	if g := withKey(f, "console.global.failed"); len(g) != 1 || g[0].Text != "Failed" {
		t.Fatalf("global %+v", g)
	}
	if len(withKey(f, "desktop.cause.storage_error")) != 1 {
		t.Fatalf("cause not drawn: %v", contentKeys(f))
	}
	api.status.Saves[0].Bindings[0] = daemon.StatusBinding{Adapter: "retroarch-mgba", State: daemon.StateUpToDate}
	api.status.Offline = false
	clk.now += time.Minute
	if m = app.Tick(ctx); m.Global != "console.global.ok" || m.Cause != "" {
		t.Fatalf("after a success: global %q cause %q", m.Global, m.Cause)
	}
	// A save the player deleted from here is no failure, and does not hide the
	// state of the emulator that still has it.
	api.status.Saves[0].Bindings = []daemon.StatusBinding{
		{Adapter: "retroarch-mgba", State: daemon.StateBehind, Cause: daemon.CauseSaveRemoved}, {Adapter: "mgba", State: daemon.StateUpToDate}}
	clk.now += time.Minute
	if m = app.Tick(ctx); m.Global != "console.global.ok" || m.Cause != "" || len(m.Games) != 1 || m.Games[0].StateKey != "state.ok" {
		t.Fatalf("a deleted save: global %q cause %q games %+v", m.Global, m.Cause, m.Games)
	}
	// An unknown cause has the generic text.
	api.status.Saves[0].Bindings[0] = daemon.StatusBinding{Adapter: "a", State: daemon.StateFailed, Cause: "something_new"}
	clk.now += time.Minute
	if m = app.Tick(ctx); m.Cause != "desktop.cause.generic" {
		t.Fatalf("cause %q", m.Cause)
	}
}

// E06-REQ-32, E06-REQ-43: the outcome of the gate: a Conflict first, then
// the Service out of reach; out of time is unverified.
func TestGateOutcomes(t *testing.T) {
	k := conflictKey("REF1")
	tests := []struct {
		name string
		res  daemon.SyncResult
		err  error
		want GateOutcome
	}{
		{"up to date", daemon.SyncResult{Items: []daemon.SyncItem{{State: daemon.StateUpToDate}}}, nil, GateDone},
		{"unreachable", daemon.SyncResult{}, &daemon.OpError{Code: daemon.CodeServiceUnreachable}, GateOffline},
		{"unverified offline", daemon.SyncResult{Items: []daemon.SyncItem{{State: daemon.StateUnverified, Cause: daemon.CauseOffline}}}, nil, GateOffline},
		{"conflict", daemon.SyncResult{Items: []daemon.SyncItem{{Key: k, State: daemon.StateConflict}, {State: daemon.StateUnverified, Cause: daemon.CauseOffline}}}, nil, GateConflict},
		{"out of time", daemon.SyncResult{}, context.DeadlineExceeded, GateUnverified},
		{"other error", daemon.SyncResult{}, errors.New("boom"), GateFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newGateClock()
			res := make(chan GateResult, 1)
			go func() {
				res <- RunGateSync(context.Background(), clk, GateLimit, func(context.Context) (daemon.SyncResult, error) {
					return tt.res, tt.err
				}, nil)
			}()
			timeout := time.After(guard)
			for {
				select {
				case got := <-res:
					if got.Outcome != tt.want {
						t.Fatalf("outcome %q, want %q", got.Outcome, tt.want)
					}
					if tt.want == GateConflict && !slices.Equal(got.Conflicts, []protocol.SaveKey{k}) {
						t.Fatalf("conflicts %v", got.Conflicts)
					}
					return
				case <-clk.reqs:
					// Left asleep: the end of prepare ends the gate.
				case <-timeout:
					t.Fatal("RunGateSync did not end")
				}
			}
		})
	}
}

// A gate that already spent its 10 s waiting for the lock does not
// prepare.
func TestGateWithoutTimeLeft(t *testing.T) {
	called := false
	got := RunGateSync(context.Background(), &fakeClock{}, 0, func(context.Context) (daemon.SyncResult, error) {
		called = true
		return daemon.SyncResult{}, nil
	}, nil)
	if got.Outcome != GateUnverified || called {
		t.Fatalf("outcome %q prepared %v", got.Outcome, called)
	}
}

// E06-REQ-32, E06-REQ-33: the offline screen stays 3 s on the clock and the
// game starts; B at 1.5 s cancels the launch; A changes nothing.
func TestRunOffline(t *testing.T) {
	clk := &fakeClock{}
	shown := 0
	in := &scriptInput{t: t, clk: clk, events: []timedEvent{{500 * time.Millisecond, Event{Button: ButtonEast, Down: true}}}}
	if RunOffline(context.Background(), clk, in, LayoutNintendo, func() { shown++ }) {
		t.Fatal("cancelled without B")
	}
	if clk.now != OfflineFor || shown != 1 {
		t.Fatalf("ended at %v, shown %d times; want 3 s, once", clk.now, shown)
	}

	clk = &fakeClock{}
	in = &scriptInput{t: t, clk: clk, events: []timedEvent{
		{1500 * time.Millisecond, Event{Button: ButtonSouth}}, // a release is no press
		{1500 * time.Millisecond, Event{Button: ButtonSouth, Down: true}},
	}}
	if !RunOffline(context.Background(), clk, in, LayoutNintendo, nil) || clk.now != 1500*time.Millisecond {
		t.Fatalf("B at 1.5 s: not cancelled, now %v", clk.now)
	}

	// Without buttons, the screen waits 3 s.
	clk = &fakeClock{}
	if RunOffline(context.Background(), clk, nil, LayoutXbox, nil) || clk.now != OfflineFor {
		t.Fatalf("without buttons: now %v", clk.now)
	}
}

// E06-REQ-45 through Run: the evdev events of a hold of A choose the
// version once 800 ms passed, then the gate ends.
func TestRunHoldThroughTheButtons(t *testing.T) {
	api := &fakeAPI{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{conflictOf("REF1")}}}
	app, clk := newGateTestApp(t, api)
	in := &scriptInput{t: t, clk: clk, events: []timedEvent{
		{time.Second, Event{Button: ButtonEast, Down: true}},
		{time.Second + 500*time.Millisecond, Event{Button: ButtonEast}}, // 500 ms: nothing
		{2 * time.Second, Event{Button: ButtonEast, Down: true}},
		{4 * time.Second, Event{Button: ButtonEast}},
	}}
	d := &nullDisplay{}
	if err := Run(context.Background(), app, loadCatalog(t), d, in, clk); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(api.resolved, []string{"sha256:here-REF1"}) || !app.Done() {
		t.Fatalf("resolved %v done %v", api.resolved, app.Done())
	}
	// Chosen while held, within a fine tick of 800 ms.
	if d.frames < 3 {
		t.Errorf("%d frames, want the gauge drawn", d.frames)
	}
}

// Followup review of story 6.2: ECR-43 keeps every text above the gauge
// of hold-to-confirm and the help bar, in every language, with the
// longest notice of a refused choice, offline, and with the date and the
// clock warning of a version.
func TestConflictScreenFitsAboveTheGauge(t *testing.T) {
	cat := loadCatalog(t)
	twoLines := []VersionOption{
		{VersionID: "sha256:here", ThisDevice: true, SessionMS: ptr(int64(3900000))},
		{VersionID: "sha256:pc", Device: "Desktop PC", Sent: true, SessionMS: ptr(int64(9600000))},
	}
	type tc struct {
		name    string
		err     string
		offline bool
		options []VersionOption
	}
	cases := []tc{{name: "date and warning"}, {name: "offline", offline: true, options: twoLines}}
	for _, code := range []string{daemon.CodeUnsentVersion, daemon.CodeConflictClosed, daemon.CodeServiceUnreachable, "generic"} {
		cases = append(cases, tc{name: code, err: "desktop.conflict.error." + code, options: twoLines})
	}
	for _, lang := range []string{"en", "fr", "es"} {
		for _, c := range cases {
			m := sampleModel(ScreenConflict, lang, LayoutNintendo)
			m.Err = c.err
			if c.options != nil {
				m.Conflict.Options = c.options
			}
			m.Conflict.Offline = c.offline
			f := Render(cat, m)
			helpTop := Height
			for _, d := range f.Texts {
				if strings.HasPrefix(d.Key, "console.help.") {
					helpTop = min(helpTop, d.Rect.Min.Y)
				}
			}
			// The help bar draws its rule 12 px above its texts and leaves
			// the room above 8 px over the rule; the gauge is 14 px above
			// that room.
			gauge := helpTop - 12 - 8 - 14
			for _, d := range f.Texts {
				if !strings.HasPrefix(d.Key, "console.help.") && d.Rect.Max.Y > gauge {
					t.Errorf("%s/%s: %q (%s) ends at %d, under the top of the gauge at %d", lang, c.name, d.Text, d.Key, d.Rect.Max.Y, gauge)
				}
			}
			if len(withKey(f, "conflict.reassure")) == 0 {
				t.Errorf("%s/%s: conflict.reassure missing", lang, c.name)
			}
			if c.err != "" && len(withKey(f, c.err)) == 0 {
				t.Errorf("%s/%s: the notice is not drawn", lang, c.name)
			}
		}
	}
}
