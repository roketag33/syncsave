package console

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
)

const (
	// pollEvery is the delay between two JoinStatus calls while the code is
	// shown.
	pollEvery = 2 * time.Second
	// linkedFor is how long "Console linked to your account." stays.
	linkedFor = 2 * time.Second
	// refreshEvery is the delay between two refreshes of the home screen.
	refreshEvery = 5 * time.Second
	// retryEvery is the delay between two attempts to reach the Daemon.
	retryEvery = 2 * time.Second
	// deviceType is the type this Device gives the Service.
	deviceType = "handheld"
	// errGeneric is the message of an error the player cannot act on.
	errGeneric = "console.error"
)

// retryKind is what the Wi-Fi screen retries.
type retryKind int

const (
	retryNone retryKind = iota
	retryJoin
	retryStart
)

// App is the state machine of the console application: button presses and
// clock ticks move it from screen to screen, and it asks the Daemon through
// API. It is not safe for concurrent use.
type App struct {
	api   API
	cat   *i18n.Catalog
	cfg   Config
	clock Clock
	wifi  func() bool

	m    Model
	done bool

	retry         retryKind
	deadline      time.Duration // clock time when the code shown expires
	nextPoll      time.Duration
	expiredPolled bool
	linkedUntil   time.Duration
	nextRefresh   time.Duration
	nextRetry     time.Duration
	pendingSync   bool
}

// NewApp returns an application that shows the loading screen until Start.
// wifi reports whether the Wi-Fi is up; nil means never.
func NewApp(api API, cat *i18n.Catalog, cfg Config, clock Clock, wifi func() bool) *App {
	cfg = normalizeConfig(cfg)
	if clock == nil {
		clock = SystemClock()
	}
	if wifi == nil {
		wifi = func() bool { return false }
	}
	a := &App{api: api, cat: cat, cfg: cfg, clock: clock, wifi: wifi}
	a.m = Model{Screen: ScreenLoading, Lang: cfg.Lang, Layout: cfg.ButtonLayout, PairURL: cfg.PairURL}
	return a
}

// Model returns the current model.
func (a *App) Model() Model {
	m := a.m
	m.Games = slices.Clone(a.m.Games)
	return m
}

// Done reports whether the player asked to quit.
func (a *App) Done() bool { return a.done }

// Start asks the Daemon for its state: a Device not linked yet shows the
// welcome screen with joining focused, a linked one the home screen.
func (a *App) Start(ctx context.Context) Model {
	a.m.Wifi = a.wifi()
	st, err := a.api.Status(ctx)
	if err != nil {
		a.m.Screen = ScreenLoading
		a.m.Err = errGeneric
		a.nextRetry = a.clock.Now() + retryEvery
		return a.Model()
	}
	a.m.Err = ""
	if !st.Enrolled {
		a.toWelcome()
		return a.Model()
	}
	a.toHome(ctx)
	return a.Model()
}

// Press applies a button press.
func (a *App) Press(ctx context.Context, b Button) Model {
	act := ActionOf(a.m.Layout, b)
	if act == ActionQuit {
		a.quit(ctx)
		return a.Model()
	}
	switch a.m.Screen {
	case ScreenWelcome:
		switch act {
		case ActionUp:
			a.m.Focus = max(a.m.Focus-1, 0)
		case ActionDown:
			a.m.Focus = min(a.m.Focus+1, 1)
		case ActionConfirm:
			a.m.Err = ""
			if a.m.Focus == 0 {
				a.startJoin(ctx)
			} else {
				a.createAccount(ctx)
			}
		case ActionBack:
			a.quit(ctx)
		}
	case ScreenPairing:
		switch act {
		case ActionBack:
			_, _ = a.api.CancelJoin(ctx)
			a.toWelcome()
		case ActionNewCode:
			_, _ = a.api.CancelJoin(ctx)
			a.startJoin(ctx)
		}
	case ScreenWifi:
		switch act {
		case ActionConfirm:
			a.doRetry(ctx)
		case ActionBack:
			a.toWelcome()
		}
	case ScreenLinked:
		if act == ActionConfirm {
			a.toHome(ctx)
		}
	case ScreenHome:
		switch act {
		case ActionUp:
			a.focusGame(a.m.Focus - 1)
		case ActionDown:
			a.focusGame(a.m.Focus + 1)
		case ActionConfirm:
			if a.m.Focus == 0 && !a.m.Syncing {
				// The synchronisation runs at the next Tick, so that the
				// screen shows "Syncing…" first.
				a.pendingSync = true
				a.m.Syncing = true
			}
		case ActionBack:
			a.quit(ctx)
		}
	case ScreenLoading:
		switch act {
		case ActionConfirm:
			return a.Start(ctx)
		case ActionBack:
			a.quit(ctx)
		}
	}
	return a.Model()
}

// Tick moves the clock-driven parts: the countdown, the polling of the
// pairing every 2 s and at once when the code expires (the Daemon renews
// it, E06-REQ-15), the linked screen, the home refresh and the pending
// synchronisation.
func (a *App) Tick(ctx context.Context) Model {
	now := a.clock.Now()
	a.m.Wifi = a.wifi()
	switch a.m.Screen {
	case ScreenPairing:
		remaining := max(a.deadline-now, 0)
		a.m.ExpiresIn = roundUpSecond(remaining)
		switch {
		case remaining == 0 && !a.expiredPolled:
			a.expiredPolled = true
			a.poll(ctx)
		case now >= a.nextPoll:
			a.poll(ctx)
		}
	case ScreenLinked:
		if now >= a.linkedUntil {
			a.toHome(ctx)
		}
	case ScreenHome:
		if a.pendingSync {
			a.pendingSync = false
			_, err := a.api.Sync(ctx)
			a.refresh(ctx)
			a.m.Syncing = false
			if err != nil && ctx.Err() == nil {
				a.m.Err = errGeneric
			}
		} else if now >= a.nextRefresh {
			a.refresh(ctx)
		}
	case ScreenLoading:
		if now >= a.nextRetry {
			return a.Start(ctx)
		}
	}
	return a.Model()
}

func roundUpSecond(d time.Duration) time.Duration {
	return (d + time.Second - 1) / time.Second * time.Second
}

func (a *App) quit(ctx context.Context) {
	if a.m.Screen == ScreenPairing {
		_, _ = a.api.CancelJoin(ctx)
	}
	a.done = true
}

func (a *App) toWelcome() {
	a.m.Screen = ScreenWelcome
	a.m.Focus = 0
	a.m.Code = ""
	a.m.ExpiresIn = 0
}

func (a *App) request() daemon.AccountRequest {
	return daemon.AccountRequest{ServerURL: a.cfg.Server, DeviceType: deviceType}
}

func (a *App) startJoin(ctx context.Context) {
	js, err := a.api.StartJoin(ctx, a.request())
	if err != nil {
		a.fail(ctx, err, retryJoin)
		return
	}
	a.m.Err = ""
	a.applyJoin(ctx, js, false)
}

func (a *App) createAccount(ctx context.Context) {
	if _, err := a.api.CreateAccount(ctx, a.request()); err != nil {
		a.fail(ctx, err, retryStart)
		return
	}
	a.m.Err = ""
	a.toLinked()
}

func (a *App) poll(ctx context.Context) {
	js, err := a.api.JoinStatus(ctx)
	a.nextPoll = a.clock.Now() + pollEvery
	if err != nil {
		a.fail(ctx, err, retryJoin)
		return
	}
	a.applyJoin(ctx, js, true)
}

// applyJoin shows the pairing state the Daemon gave. A pairing the Daemon
// no longer knows while polling starts again once.
func (a *App) applyJoin(ctx context.Context, js daemon.JoinStatus, polled bool) {
	now := a.clock.Now()
	switch js.State {
	case daemon.JoinLinked:
		a.toLinked()
	case daemon.JoinWaiting:
		expires := time.Duration(max(js.ExpiresInMS, 0)) * time.Millisecond
		a.m.Screen = ScreenPairing
		a.m.Code = js.PairingCode
		a.m.ExpiresIn = roundUpSecond(expires)
		a.deadline = now + expires
		a.expiredPolled = expires == 0
		a.nextPoll = now + pollEvery
	default:
		if polled {
			a.startJoin(ctx)
			return
		}
		a.toWelcome()
		a.m.Err = errGeneric
	}
}

func (a *App) toLinked() {
	a.m.Screen = ScreenLinked
	a.m.Code = ""
	a.linkedUntil = a.clock.Now() + linkedFor
}

// unreachable reports whether err means that the Service cannot be
// reached: the code of the Daemon, or an error of the transport.
func unreachable(err error) bool {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		return oe.Code == daemon.CodeServiceUnreachable
	}
	return true
}

// fail shows the Wi-Fi screen when the Service cannot be reached
// (E06-REQ-16), an error otherwise.
func (a *App) fail(ctx context.Context, err error, kind retryKind) {
	if ctx.Err() != nil {
		return
	}
	if unreachable(err) {
		a.m.Screen = ScreenWifi
		a.m.Err = ""
		a.retry = kind
		return
	}
	if a.m.Screen == ScreenWifi {
		a.toWelcome()
	}
	a.m.Err = errGeneric
}

func (a *App) doRetry(ctx context.Context) {
	a.m.Err = ""
	switch a.retry {
	case retryStart:
		a.createAccount(ctx)
	default:
		a.startJoin(ctx)
	}
}

func (a *App) toHome(ctx context.Context) {
	a.m.Screen = ScreenHome
	a.m.Focus = 0
	a.m.Scroll = 0
	a.m.Code = ""
	a.refresh(ctx)
}

// refresh reads the state and the games of the Daemon.
func (a *App) refresh(ctx context.Context) {
	a.nextRefresh = a.clock.Now() + refreshEvery
	st, err := a.api.Status(ctx)
	if err != nil {
		a.m.Err = errGeneric
		return
	}
	gs, err := a.api.Games(ctx)
	if err != nil {
		a.m.Err = errGeneric
		return
	}
	a.m.Err = ""
	a.m.Global = globalKey(st)
	a.m.Games = gameLines(st, gs)
	a.focusGame(a.m.Focus)
}

// focusGame moves the focus of the home screen and scrolls so that the
// focused game is visible.
func (a *App) focusGame(f int) {
	f = max(0, min(f, len(a.m.Games)))
	a.m.Focus = f
	if f == 0 {
		a.m.Scroll = 0
		return
	}
	i := f - 1
	if i < a.m.Scroll {
		a.m.Scroll = i
	}
	if i >= a.m.Scroll+VisibleGames {
		a.m.Scroll = i - VisibleGames + 1
	}
	a.m.Scroll = max(0, min(a.m.Scroll, max(len(a.m.Games)-VisibleGames, 0)))
}

// statePriority orders the states from the most to the least pressing.
var statePriority = []string{
	daemon.StateConflict, daemon.StateFailed, daemon.StateBehind, daemon.StateLocalChanges,
	daemon.StateUploadPending, daemon.StateUnverified, daemon.StateUpToDate,
}

// stateKeys are the i18n keys of the daemon states.
var stateKeys = map[string]string{
	daemon.StateUpToDate:      "state.ok",
	daemon.StateLocalChanges:  "state.to_upload",
	daemon.StateBehind:        "state.to_download",
	daemon.StateConflict:      "state.conflict",
	daemon.StateUnverified:    "state.unverified",
	daemon.StateUploadPending: "state.pending_offline",
	daemon.StateFailed:        "state.failed",
}

// saveState is the most pressing state of a Save.
func saveState(s daemon.StatusSave) string {
	if s.Conflict != nil {
		return daemon.StateConflict
	}
	best := len(statePriority)
	for _, b := range s.Bindings {
		if i := slices.Index(statePriority, b.State); i >= 0 && i < best {
			best = i
		}
	}
	if best == len(statePriority) {
		return daemon.StateUpToDate
	}
	return statePriority[best]
}

// globalKey is the global state: offline, a Save that needs the player, or
// everything up to date.
func globalKey(st daemon.StatusResult) string {
	if st.Offline {
		return "console.global.offline"
	}
	for _, s := range st.Saves {
		if state := saveState(s); state == daemon.StateConflict || state == daemon.StateFailed {
			return "console.global.attention"
		}
	}
	return "console.global.ok"
}

// gameLines lists the games that are not ignored, with the state of their
// Save when the Daemon knows it.
func gameLines(st daemon.StatusResult, gs daemon.GamesResult) []GameLine {
	lines := make([]GameLine, 0, len(gs.Games))
	for _, g := range gs.Games {
		if g.Status == "ignored" {
			continue
		}
		name := g.Name
		if name == "" {
			name = g.Ref
		}
		state := daemon.StateUpToDate
		if g.Key != nil {
			for _, s := range st.Saves {
				if s.Key == *g.Key {
					state = saveState(s)
					break
				}
			}
		}
		lines = append(lines, GameLine{Name: name, StateKey: stateKeys[state]})
	}
	return lines
}
