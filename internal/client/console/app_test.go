package console

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// fakeClock is a simulated monotonic clock: tests move now by hand.
type fakeClock struct{ now time.Duration }

func (c *fakeClock) Now() time.Duration { return c.now }

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.now += d
	return ctx.Err()
}

// fakeAPI answers like the Daemon and records the calls.
type fakeAPI struct {
	calls      []string
	status     daemon.StatusResult
	games      daemon.GamesResult
	startJoin  func(n int) (daemon.JoinStatus, error) // n counts from 1
	joinStatus func() (daemon.JoinStatus, error)
	startN     int
	joinReqs   []daemon.AccountRequest
	accounts   []daemon.AccountRequest
	accountErr error
	// Story 6.2: the Conflicts, and the choices and postponements made.
	conflicts    daemon.ConflictsResult
	conflictsErr error
	resolveErr   error
	resolved     []string
	laters       []string
	// Story 6.3: the history, the restorations, the exports, the links and
	// the unpairing.
	history     daemon.HistoryResult
	historyErr  error
	historyReqs []string
	restoreRes  daemon.RestoreResult
	restoreErr  error
	restored    []string
	exportRes   daemon.ExportResult
	exportErr   error
	exports     []string
	link        daemon.AccountLink
	linkErr     error
	purchase    daemon.PurchaseLink
	purchaseErr error
	unpairErr   error
	unpairs     int
}

func (f *fakeAPI) History(_ context.Context, adapter, titleID string) (daemon.HistoryResult, error) {
	f.calls = append(f.calls, "History")
	f.historyReqs = append(f.historyReqs, adapter+" "+titleID)
	return f.history, f.historyErr
}

func (f *fakeAPI) Restore(_ context.Context, adapter, titleID, ref string) (daemon.RestoreResult, error) {
	f.calls = append(f.calls, "Restore")
	f.restored = append(f.restored, adapter+" "+titleID+" "+ref)
	return f.restoreRes, f.restoreErr
}

func (f *fakeAPI) Export(_ context.Context, out string) (daemon.ExportResult, error) {
	f.calls = append(f.calls, "Export")
	f.exports = append(f.exports, out)
	return f.exportRes, f.exportErr
}

func (f *fakeAPI) AccountLink(context.Context) (daemon.AccountLink, error) {
	f.calls = append(f.calls, "AccountLink")
	return f.link, f.linkErr
}

func (f *fakeAPI) PurchaseLink(context.Context) (daemon.PurchaseLink, error) {
	f.calls = append(f.calls, "PurchaseLink")
	return f.purchase, f.purchaseErr
}

func (f *fakeAPI) Unpair(context.Context) (daemon.UnpairResult, error) {
	f.calls = append(f.calls, "Unpair")
	f.unpairs++
	if f.unpairErr != nil {
		return daemon.UnpairResult{}, f.unpairErr
	}
	f.status.Enrolled = false
	return daemon.UnpairResult{Unpaired: true}, nil
}

func (f *fakeAPI) Conflicts(context.Context) (daemon.ConflictsResult, error) {
	f.calls = append(f.calls, "Conflicts")
	return f.conflicts, f.conflictsErr
}

func (f *fakeAPI) Resolve(_ context.Context, ref string) (daemon.ResolveResult, error) {
	f.calls = append(f.calls, "Resolve")
	f.resolved = append(f.resolved, ref)
	return daemon.ResolveResult{Chosen: ref}, f.resolveErr
}

func (f *fakeAPI) Later(_ context.Context, ref string) (daemon.LaterResult, error) {
	f.calls = append(f.calls, "Later")
	f.laters = append(f.laters, ref)
	return daemon.LaterResult{}, nil
}

func waiting(code string, ms int64) daemon.JoinStatus {
	return daemon.JoinStatus{State: daemon.JoinWaiting, PairingCode: code, ExpiresInMS: ms}
}

func (f *fakeAPI) Status(context.Context) (daemon.StatusResult, error) {
	f.calls = append(f.calls, "Status")
	return f.status, nil
}

func (f *fakeAPI) Games(context.Context) (daemon.GamesResult, error) {
	f.calls = append(f.calls, "Games")
	return f.games, nil
}

func (f *fakeAPI) Sync(context.Context) (daemon.SyncResult, error) {
	f.calls = append(f.calls, "Sync")
	return daemon.SyncResult{}, nil
}

func (f *fakeAPI) StartJoin(_ context.Context, req daemon.AccountRequest) (daemon.JoinStatus, error) {
	f.calls = append(f.calls, "StartJoin")
	f.joinReqs = append(f.joinReqs, req)
	f.startN++
	if f.startJoin != nil {
		return f.startJoin(f.startN)
	}
	return waiting("K7QD-4MXP", 600000), nil
}

func (f *fakeAPI) JoinStatus(context.Context) (daemon.JoinStatus, error) {
	f.calls = append(f.calls, "JoinStatus")
	if f.joinStatus != nil {
		return f.joinStatus()
	}
	return waiting("K7QD-4MXP", 600000), nil
}

func (f *fakeAPI) CancelJoin(context.Context) (daemon.JoinStatus, error) {
	f.calls = append(f.calls, "CancelJoin")
	return daemon.JoinStatus{State: daemon.JoinNone}, nil
}

func (f *fakeAPI) CreateAccount(_ context.Context, req daemon.AccountRequest) (daemon.AccountResult, error) {
	f.calls = append(f.calls, "CreateAccount")
	f.accounts = append(f.accounts, req)
	return daemon.AccountResult{}, f.accountErr
}

var _ API = (*fakeAPI)(nil)

func loadCatalog(t *testing.T) *i18n.Catalog {
	t.Helper()
	cat, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n.Load: %v", err)
	}
	return cat
}

const testServer = "https://saves.example.net"

func newTestApp(t *testing.T, api *fakeAPI, layout string) (*App, *fakeClock, *i18n.Catalog) {
	t.Helper()
	cat := loadCatalog(t)
	clk := &fakeClock{}
	cfg := Config{Server: testServer, ButtonLayout: layout, Lang: "en"}
	return NewApp(api, cat, cfg, clk, func() bool { return true }), clk, cat
}

func confirmButton(layout string) Button {
	if layout == LayoutXbox {
		return ButtonSouth
	}
	return ButtonEast
}

// newCodeButton is the top button, X on the nintendo layout and Y on the
// xbox layout: BTN_NORTH on both.
func newCodeButton(string) Button { return ButtonNorth }

func withKey(f Frame, key string) []DrawnText {
	var out []DrawnText
	for _, d := range f.Texts {
		if d.Key == key {
			out = append(out, d)
		}
	}
	return out
}

// contentKeys are the keys of the texts of a frame, help bar left out,
// consecutive repeats (wrapped lines) merged.
func contentKeys(f Frame) []string {
	var keys []string
	for _, d := range f.Texts {
		if strings.HasPrefix(d.Key, "console.help.") {
			continue
		}
		if len(keys) > 0 && keys[len(keys)-1] == d.Key {
			continue
		}
		keys = append(keys, d.Key)
	}
	return keys
}

// E06-REQ-12, E06-REQ-18: a console not linked yet offers exactly two
// options, joining first and focused.
func TestStartNotEnrolledShowsTwoOptions(t *testing.T) {
	for _, layout := range []string{LayoutNintendo, LayoutXbox} {
		t.Run(layout, func(t *testing.T) {
			app, _, cat := newTestApp(t, &fakeAPI{}, layout)
			m := app.Start(context.Background())
			if m.Screen != ScreenWelcome || m.Focus != 0 {
				t.Fatalf("screen %v focus %d, want welcome focus 0", m.Screen, m.Focus)
			}
			f := Render(cat, m)
			want := []string{"console.welcome.title", "account.join", "account.start"}
			if got := contentKeys(f); !slices.Equal(got, want) {
				t.Fatalf("texts %v, want %v", got, want)
			}
			for _, d := range withKey(f, "account.join") {
				if !d.Focused {
					t.Error("account.join is not focused")
				}
			}
			for _, d := range withKey(f, "account.start") {
				if d.Focused {
					t.Error("account.start is focused")
				}
			}
		})
	}
}

func TestWelcomeFocusMoves(t *testing.T) {
	app, _, _ := newTestApp(t, &fakeAPI{}, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	if m := app.Press(ctx, ButtonDown); m.Focus != 1 {
		t.Fatalf("focus %d after down, want 1", m.Focus)
	}
	if m := app.Press(ctx, ButtonDown); m.Focus != 1 {
		t.Fatalf("focus %d after a second down, want 1", m.Focus)
	}
	if m := app.Press(ctx, ButtonUp); m.Focus != 0 {
		t.Fatalf("focus %d after up, want 0", m.Focus)
	}
}

// E06-REQ-13, E06-REQ-14: joining shows the code, the countdown on the
// injected clock and a QR code of the pairing page.
func TestJoinShowsCodeAndCountdown(t *testing.T) {
	for _, layout := range []string{LayoutNintendo, LayoutXbox} {
		t.Run(layout, func(t *testing.T) {
			api := &fakeAPI{}
			app, clk, cat := newTestApp(t, api, layout)
			ctx := context.Background()
			app.Start(ctx)
			m := app.Press(ctx, confirmButton(layout))
			if m.Screen != ScreenPairing || m.Code != "K7QD-4MXP" {
				t.Fatalf("screen %v code %q, want the pairing code", m.Screen, m.Code)
			}
			if len(api.joinReqs) != 1 || api.joinReqs[0].ServerURL != testServer || api.joinReqs[0].DeviceType != "handheld" {
				t.Fatalf("StartJoin requests %+v", api.joinReqs)
			}
			f := Render(cat, m)
			if got := withKey(f, "console.pairing.expires"); len(got) != 1 || got[0].Text != "Expires in 10:00" {
				t.Fatalf("countdown at t0: %+v", got)
			}
			if code := withKey(f, ""); len(code) != 1 || code[0].Text != "K7QD-4MXP" || code[0].PX < 40 {
				t.Fatalf("code drawn: %+v", code)
			}
			clk.now += time.Second
			m = app.Tick(ctx)
			if got := withKey(Render(cat, m), "console.pairing.expires"); len(got) != 1 || got[0].Text != "Expires in 9:59" {
				t.Fatalf("countdown after 1 s: %+v", got)
			}
		})
	}
}

// The top button asks for a new code: the Daemon cancels the old one and
// gives another.
func TestNewCodeButton(t *testing.T) {
	for _, layout := range []string{LayoutNintendo, LayoutXbox} {
		t.Run(layout, func(t *testing.T) {
			api := &fakeAPI{startJoin: func(n int) (daemon.JoinStatus, error) {
				if n == 1 {
					return waiting("K7QD-4MXP", 600000), nil
				}
				return waiting("PQ2R-8ZTW", 600000), nil
			}}
			app, _, cat := newTestApp(t, api, layout)
			ctx := context.Background()
			app.Start(ctx)
			app.Press(ctx, confirmButton(layout))
			api.calls = nil
			m := app.Press(ctx, newCodeButton(layout))
			if !slices.Equal(api.calls, []string{"CancelJoin", "StartJoin"}) {
				t.Fatalf("calls %v, want CancelJoin then StartJoin", api.calls)
			}
			if m.Screen != ScreenPairing || m.Code != "PQ2R-8ZTW" {
				t.Fatalf("screen %v code %q, want the new code", m.Screen, m.Code)
			}
			wantLabel := map[string]string{LayoutNintendo: "X", LayoutXbox: "Y"}[layout]
			help := withKey(Render(cat, m), "console.help.new_code")
			if len(help) != 1 || help[0].Text != wantLabel+": new code" {
				t.Fatalf("help bar: %+v, want %q", help, wantLabel+": new code")
			}
		})
	}
}

func TestBackOnPairingCancelsAndReturns(t *testing.T) {
	api := &fakeAPI{}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	api.calls = nil
	m := app.Press(ctx, ButtonSouth)
	if m.Screen != ScreenWelcome || m.Focus != 0 || !slices.Equal(api.calls, []string{"CancelJoin"}) {
		t.Fatalf("screen %v focus %d calls %v", m.Screen, m.Focus, api.calls)
	}
}

// E06-REQ-15: when the countdown reaches 0, the application asks the
// Daemon at once, which renews the code.
func TestCountdownZeroAsksAtOnce(t *testing.T) {
	const expiry = 601 * time.Second // not a multiple of the 2 s polling
	var clk *fakeClock
	var asked []time.Duration
	api := &fakeAPI{
		startJoin: func(int) (daemon.JoinStatus, error) { return waiting("K7QD-4MXP", expiry.Milliseconds()), nil },
	}
	api.joinStatus = func() (daemon.JoinStatus, error) {
		asked = append(asked, clk.now)
		if clk.now >= expiry {
			return waiting("NEW1-CODE", 600000), nil
		}
		return waiting("K7QD-4MXP", (expiry - clk.now).Milliseconds()), nil
	}
	app, c, cat := newTestApp(t, api, LayoutNintendo)
	clk = c
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	var m Model
	for clk.now < expiry {
		clk.now += 250 * time.Millisecond
		m = app.Tick(ctx)
		if clk.now < expiry && m.Code != "K7QD-4MXP" {
			t.Fatalf("code changed at %v", clk.now)
		}
	}
	if len(asked) == 0 || asked[len(asked)-1] != expiry {
		t.Fatalf("JoinStatus not asked when the countdown reached 0: last asks %v", asked[max(0, len(asked)-3):])
	}
	if len(asked) >= 2 && asked[len(asked)-2] != expiry-time.Second {
		t.Fatalf("the ask before the expiry was at %v, want the 2 s polling at %v", asked[len(asked)-2], expiry-time.Second)
	}
	if m.Screen != ScreenPairing || m.Code != "NEW1-CODE" {
		t.Fatalf("screen %v code %q, want the renewed code", m.Screen, m.Code)
	}
	if got := withKey(Render(cat, m), "console.pairing.expires"); len(got) != 1 || got[0].Text != "Expires in 10:00" {
		t.Fatalf("countdown of the renewed code: %+v", got)
	}
}

// The pairing is polled every 2 s.
func TestPairingPolledEveryTwoSeconds(t *testing.T) {
	api := &fakeAPI{}
	app, clk, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	count := func() int {
		n := 0
		for _, c := range api.calls {
			if c == "JoinStatus" {
				n++
			}
		}
		return n
	}
	for clk.now < 10*time.Second {
		clk.now += 250 * time.Millisecond
		app.Tick(ctx)
	}
	if n := count(); n != 5 {
		t.Fatalf("JoinStatus called %d times in 10 s, want 5", n)
	}
}

// E06-REQ-16: Wi-Fi off shows the message; A retries.
func TestServiceUnreachableShowsWifiMessage(t *testing.T) {
	api := &fakeAPI{startJoin: func(n int) (daemon.JoinStatus, error) {
		if n == 1 {
			return daemon.JoinStatus{}, &daemon.OpError{Code: daemon.CodeServiceUnreachable, Message: "unreachable"}
		}
		return waiting("K7QD-4MXP", 600000), nil
	}}
	app, _, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	m := app.Press(ctx, ButtonEast)
	if m.Screen != ScreenWifi {
		t.Fatalf("screen %v, want the Wi-Fi screen", m.Screen)
	}
	msg := withKey(Render(cat, m), "console.wifi.off_message")
	if len(msg) == 0 || !strings.HasPrefix(msg[0].Text, "Turn on Wi-Fi") {
		t.Fatalf("Wi-Fi message: %+v", msg)
	}
	m = app.Press(ctx, ButtonEast)
	if m.Screen != ScreenPairing || m.Code != "K7QD-4MXP" || api.startN != 2 {
		t.Fatalf("after retry: screen %v code %q StartJoin calls %d", m.Screen, m.Code, api.startN)
	}
}

// An error of the local API (Daemon down, unreadable answer) is not the
// Service out of reach: the generic error shows, never the Wi-Fi message.
func TestLocalAPIErrorIsNotWifi(t *testing.T) {
	api := &fakeAPI{startJoin: func(int) (daemon.JoinStatus, error) {
		return daemon.JoinStatus{}, fmt.Errorf("dial: connection refused")
	}}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	if m := app.Press(ctx, ButtonEast); m.Screen != ScreenWelcome || m.Err != "console.error" {
		t.Fatalf("screen %v err %q, want the welcome screen with the generic error", m.Screen, m.Err)
	}
}

func TestOtherErrorStaysOnWelcome(t *testing.T) {
	api := &fakeAPI{startJoin: func(int) (daemon.JoinStatus, error) {
		return daemon.JoinStatus{}, &daemon.OpError{Code: "already_enrolled", Message: "linked"}
	}}
	app, _, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	m := app.Press(ctx, ButtonEast)
	if m.Screen != ScreenWelcome || m.Err != "console.error" {
		t.Fatalf("screen %v err %q", m.Screen, m.Err)
	}
	if len(withKey(Render(cat, m), "console.error")) == 0 {
		t.Fatal("the error is not drawn")
	}
}

// E06-REQ-17: once linked, "Console linked to your account." for 2 s, then
// the home screen.
func TestLinkedThenHome(t *testing.T) {
	linked := false
	api := &fakeAPI{status: daemon.StatusResult{Enrolled: false}}
	api.joinStatus = func() (daemon.JoinStatus, error) {
		if linked {
			return daemon.JoinStatus{State: daemon.JoinLinked}, nil
		}
		return waiting("K7QD-4MXP", 600000), nil
	}
	app, clk, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	linked = true
	clk.now = 2 * time.Second
	m := app.Tick(ctx)
	if m.Screen != ScreenLinked {
		t.Fatalf("screen %v, want linked", m.Screen)
	}
	got := withKey(Render(cat, m), "console.linked")
	if len(got) == 0 || got[0].Text != "Console linked to your account." {
		t.Fatalf("linked text: %+v", got)
	}
	clk.now = 3*time.Second + 750*time.Millisecond
	if m = app.Tick(ctx); m.Screen != ScreenLinked {
		t.Fatalf("screen %v before 2 s, want linked", m.Screen)
	}
	clk.now = 4 * time.Second
	if m = app.Tick(ctx); m.Screen != ScreenHome {
		t.Fatalf("screen %v after 2 s, want home", m.Screen)
	}
}

func TestStartOnThisDevice(t *testing.T) {
	api := &fakeAPI{}
	app, clk, _ := newTestApp(t, api, LayoutXbox)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonDown)
	m := app.Press(ctx, ButtonSouth)
	if m.Screen != ScreenLinked || len(api.accounts) != 1 || api.accounts[0].DeviceType != "handheld" || api.accounts[0].ServerURL != testServer {
		t.Fatalf("screen %v accounts %+v", m.Screen, api.accounts)
	}
	clk.now = 2 * time.Second
	if m = app.Tick(ctx); m.Screen != ScreenHome {
		t.Fatalf("screen %v, want home", m.Screen)
	}
}

func TestStartOnThisDeviceUnreachable(t *testing.T) {
	api := &fakeAPI{accountErr: &daemon.OpError{Code: daemon.CodeServiceUnreachable}}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonDown)
	if m := app.Press(ctx, ButtonEast); m.Screen != ScreenWifi {
		t.Fatalf("screen %v, want the Wi-Fi screen", m.Screen)
	}
	api.accountErr = nil
	if m := app.Press(ctx, ButtonEast); m.Screen != ScreenLinked || len(api.accounts) != 2 {
		t.Fatalf("retry: screen %v accounts %d", m.Screen, len(api.accounts))
	}
}

func nineGames() daemon.GamesResult {
	var gs daemon.GamesResult
	for i := 1; i <= 9; i++ {
		gs.Games = append(gs.Games, daemon.GameResult{System: "gba", Ref: fmt.Sprintf("REF%d", i), Name: fmt.Sprintf("Game %d", i), Status: "identified"})
	}
	return gs
}

func gameNames(f Frame) []string {
	var names []string
	for _, d := range f.Texts {
		if d.Key == "" && strings.HasPrefix(d.Text, "Game ") {
			names = append(names, d.Text)
		}
	}
	return names
}

// E06-REQ-19: the home screen shows the global state, the Wi-Fi, "Sync
// now" and six game lines.
func TestHomeShowsSixGames(t *testing.T) {
	api := &fakeAPI{status: daemon.StatusResult{Enrolled: true}, games: nineGames()}
	app, _, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	m := app.Start(ctx)
	if m.Screen != ScreenHome {
		t.Fatalf("screen %v, want home", m.Screen)
	}
	f := Render(cat, m)
	if got := gameNames(f); !slices.Equal(got, []string{"Game 1", "Game 2", "Game 3", "Game 4", "Game 5", "Game 6"}) {
		t.Fatalf("game lines %v, want six", got)
	}
	if len(withKey(f, "state.ok")) != 6 {
		t.Errorf("state lines %d, want 6", len(withKey(f, "state.ok")))
	}
	for _, key := range []string{"console.global.ok", "console.wifi.on", "console.home.sync_now"} {
		if len(withKey(f, key)) != 1 {
			t.Errorf("%s drawn %d times, want once", key, len(withKey(f, key)))
		}
	}
	if s := withKey(f, "console.home.sync_now"); len(s) == 1 && !s[0].Focused {
		t.Error("Sync now is not focused")
	}
	for range 7 {
		m = app.Press(ctx, ButtonDown)
	}
	if m.Focus != 7 || m.Scroll != 1 {
		t.Fatalf("focus %d scroll %d, want 7 and 1", m.Focus, m.Scroll)
	}
	if got := gameNames(Render(cat, m)); !slices.Equal(got, []string{"Game 2", "Game 3", "Game 4", "Game 5", "Game 6", "Game 7"}) {
		t.Fatalf("game lines after scrolling %v", got)
	}
}

func TestHomeSyncNow(t *testing.T) {
	api := &fakeAPI{status: daemon.StatusResult{Enrolled: true}, games: nineGames()}
	app, _, cat := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	m := app.Press(ctx, ButtonEast)
	if !m.Syncing || len(withKey(Render(cat, m), "state.syncing")) != 1 {
		t.Fatalf("syncing %v", m.Syncing)
	}
	api.calls = nil
	m = app.Tick(ctx)
	if m.Syncing || !slices.Contains(api.calls, "Sync") || !slices.Contains(api.calls, "Status") {
		t.Fatalf("syncing %v calls %v", m.Syncing, api.calls)
	}
}

func TestHomeStates(t *testing.T) {
	key := protocol.SaveKey{System: "gba", TitleID: "REF1", FormatFamily: "sram", Slot: "0"}
	api := &fakeAPI{
		status: daemon.StatusResult{Enrolled: true, Saves: []daemon.StatusSave{{
			Key:      key,
			Bindings: []daemon.StatusBinding{{Adapter: "a", State: daemon.StateUpToDate}, {Adapter: "b", State: daemon.StateConflict}},
		}}},
		games: daemon.GamesResult{Games: []daemon.GameResult{
			{System: "gba", Ref: "REF1", Name: "Game 1", Key: &key},
			{System: "gba", Ref: "REF2"},
			{System: "gba", Ref: "REF3", Name: "Ignored", Status: "ignored"},
		}},
	}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	m := app.Start(context.Background())
	want := []GameLine{{Name: "Game 1", StateKey: "state.conflict"}, {Name: "REF2", StateKey: "state.ok"}}
	if len(m.Games) != len(want) {
		t.Fatalf("games %+v, want %+v", m.Games, want)
	}
	for i, g := range m.Games {
		if g.Name != want[i].Name || g.StateKey != want[i].StateKey {
			t.Fatalf("games %+v, want %+v", m.Games, want)
		}
	}
	// Story 6.3: a game line keeps the key and the emulator of its Save,
	// for its history (ECR-44).
	if g := m.Games[0]; g.Key == nil || *g.Key != key || g.Adapter != "a" {
		t.Errorf("game line %+v, want the key and the first emulator of its Save", g)
	}
	if m.Global != "console.global.attention" {
		t.Fatalf("global %q, want attention", m.Global)
	}
	api.status.Offline = true
	if m = app.Tick(context.Background()); m.Global != "console.global.attention" {
		// The refresh waits 5 s.
		t.Fatalf("global %q before the refresh", m.Global)
	}
}

func TestQuit(t *testing.T) {
	api := &fakeAPI{}
	app, _, _ := newTestApp(t, api, LayoutNintendo)
	ctx := context.Background()
	app.Start(ctx)
	app.Press(ctx, ButtonEast)
	app.Press(ctx, ButtonMenu)
	if !app.Done() || api.calls[len(api.calls)-1] != "CancelJoin" {
		t.Fatalf("done %v calls %v", app.Done(), api.calls)
	}
}
