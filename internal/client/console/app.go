package console

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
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

	// Fields of story 6.2. gate is true for the Conflicts of the launch
	// gate: the application is done once they are handled (the game then
	// starts); gateKeys are their Saves. conflicts are the Conflicts left
	// to show, one at a time, the first one shown; conflictsOffline is
	// true when none can be chosen. holding is true while the confirm
	// button is held on a version, since holdStart; doneUntil ends the
	// confirmation of a choice.
	gate             bool
	gateKeys         []protocol.SaveKey
	conflicts        []daemon.ConflictEntry
	conflictsOffline bool
	names            map[protocol.SaveKey]string
	holding          bool
	holdStart        time.Duration
	doneUntil        time.Duration
	// callLimit bounds each call to the Daemon (0: none): the gate never
	// leaves the player on a screen without an answer.
	callLimit time.Duration

	// Fields of story 6.3. settings keeps the choices of ECR-46 (nil: they
	// apply for the session only); nextExport names the folder of each
	// "Get my saves". status is the last state read from the Daemon.
	// licenceShown is true once ECR-27 opened by itself in this session.
	// homeFocus is the focus of the home screen to come back to; game*
	// name the game of ECR-44; noticeBack is the screen a notice returns
	// to.
	settings     SettingsStore
	nextExport   func() (string, error)
	status       daemon.StatusResult
	licenceShown bool
	homeFocus    int
	gameKey      protocol.SaveKey
	gameAdapter  string
	gameName     string
	noticeBack   Screen
}

// SetSettings gives the application the store of the settings of ECR-46:
// the choices of the player are saved there and survive a restart
// (E06-REQ-56 to E06-REQ-58).
func (a *App) SetSettings(store SettingsStore) { a.settings = store }

// doneFor is how long the confirmation of a choice stays (CONF-8).
const doneFor = 1500 * time.Millisecond

// GateCallLimit bounds each call of the gate to the Daemon: a Service that
// hangs after the preparation lets the game start (initial load) or keeps
// ECR-43 with its error and B (a choice).
const GateCallLimit = 5 * time.Second

// bounded is ctx with the limit of each call, when there is one.
func (a *App) bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	if a.callLimit <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, a.callLimit)
}

// NewGateApp returns the application of the launch gate when a Conflict is
// open (ECR-43, E06-REQ-43): it shows the open Conflicts of keys (every
// open Conflict when keys is empty) one at a time, and is done once each
// was chosen or postponed; the game then starts.
func NewGateApp(api API, cat *i18n.Catalog, cfg Config, clock Clock, keys []protocol.SaveKey) *App {
	a := NewApp(api, cat, cfg, clock, nil)
	a.gate, a.gateKeys, a.callLimit = true, slices.Clone(keys), GateCallLimit
	return a
}

// Holding reports whether the confirm button is held on a version.
func (a *App) Holding() bool { return a.holding }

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
	a.nextExport = func() (string, error) { return NextExportDir(a.cfg.ExportDir) }
	a.m = Model{Screen: ScreenLoading, Lang: cfg.Lang, Layout: cfg.ButtonLayout, PairURL: cfg.PairURL,
		SimplePress: cfg.SimplePress}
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
	if a.gate {
		a.openConflicts(ctx, a.gateKeys)
		return a.Model()
	}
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
	// E06-REQ-63: a licence that suspends the upload shows ECR-27 once per
	// session of the application; B then goes home.
	if !a.licenceShown && a.m.LicenceCause != "" {
		a.licenceShown = true
		a.openLicence(ctx)
	}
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
			switch {
			case a.m.ToDecide > 0 && a.m.Focus == 0:
				// E06-REQ-49: the Conflicts, one at a time.
				a.openConflicts(ctx, nil)
			case a.m.Focus == a.m.syncFocus() && !a.m.Syncing:
				// The synchronisation runs at the next Tick, so that the
				// screen shows "Syncing…" first.
				a.pendingSync = true
				a.m.Syncing = true
			case a.m.Focus >= a.m.firstGame() && a.m.Focus-a.m.firstGame() < len(a.m.Games):
				// E06-REQ-54: the history of the game (ECR-44).
				a.openGame(ctx, a.m.Games[a.m.Focus-a.m.firstGame()])
			}
		case ActionOther:
			a.openSettings(ctx)
		case ActionBack:
			a.quit(ctx)
		}
	case ScreenConflict:
		switch act {
		case ActionUp:
			a.cancelHold()
			a.m.Focus = max(a.m.Focus-1, 0)
		case ActionDown:
			a.cancelHold()
			if a.m.Conflict != nil {
				a.m.Focus = min(a.m.Focus+1, len(a.m.Conflict.Options)-1)
			}
		case ActionConfirm:
			// CONF-6: a press only starts the hold; nothing is chosen until
			// it lasted 800 ms, unless the player chose the simple press
			// (E06-REQ-58). No version can be chosen offline.
			if a.m.Conflict != nil && !a.m.Conflict.Offline && !a.holding {
				a.confirm(ctx)
			}
		case ActionBack:
			a.cancelHold()
			a.later(ctx)
		}
	case ScreenGame, ScreenSettings, ScreenUnpair, ScreenAccountQR, ScreenHelp, ScreenLicence, ScreenNotice:
		a.pressMenu(ctx, act)
	case ScreenConflictDone:
		if act == ActionConfirm {
			a.showConflict()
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
	// The hold of A (CONF-6), on every screen that has one: ECR-43, ECR-44
	// and the unpairing of ECR-46.
	if a.holding {
		held := now - a.holdStart
		if held >= HoldConfirm {
			a.holding = false
			a.holdDone(ctx)
			return a.Model()
		}
		a.m.Hold = max(held, time.Millisecond)
	}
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
	case ScreenConflictDone:
		if now >= a.doneUntil {
			a.showConflict()
		}
	}
	return a.Model()
}

// Release applies the release of a button: letting the confirm button go
// before 800 ms does nothing (CONF-6, E06-REQ-45); at 800 ms or later it
// does what the hold asks (choose, restore or unpair).
func (a *App) Release(ctx context.Context, b Button) Model {
	if !a.holding || ActionOf(a.m.Layout, b) != ActionConfirm {
		return a.Model()
	}
	held := a.clock.Now() - a.holdStart
	a.holding = false
	if held >= HoldConfirm {
		a.holdDone(ctx)
		return a.Model()
	}
	a.m.Hold = 0
	return a.Model()
}

// confirm starts the hold of A, or with the simple press does at once what
// the hold asks (E06-REQ-58). Without the simple press a single press never
// chooses, restores nor unpairs anything (CONF-6).
func (a *App) confirm(ctx context.Context) {
	a.m.Err = ""
	if a.cfg.SimplePress {
		a.holdDone(ctx)
		return
	}
	a.holding, a.holdStart, a.m.Hold = true, a.clock.Now(), 0
}

// holdDone does what a completed hold asks on the screen shown.
func (a *App) holdDone(ctx context.Context) {
	a.m.Hold = 0
	switch a.m.Screen {
	case ScreenConflict:
		a.resolve(ctx)
	case ScreenGame:
		a.restore(ctx)
	case ScreenSettings:
		a.toUnpair()
	case ScreenUnpair:
		a.unpair(ctx)
	}
}

func (a *App) cancelHold() {
	a.holding = false
	a.m.Hold = 0
}

// openConflicts asks the Daemon for the open Conflicts of keys (all of them
// when keys is empty) and shows the first one. They keep the order the
// Daemon gives; none is marked (INV-5).
func (a *App) openConflicts(ctx context.Context, keys []protocol.SaveKey) {
	cctx, cancel := a.bounded(ctx)
	res, err := a.api.Conflicts(cctx)
	cancel()
	if err != nil {
		if a.gate {
			// The game starts with the save of this device; the Conflict
			// stays open (INV-18).
			a.done = true
			return
		}
		a.m.Err = errGeneric
		return
	}
	a.names = map[protocol.SaveKey]string{}
	gctx, cancel := a.bounded(ctx)
	gs, err := a.api.Games(gctx)
	cancel()
	if err == nil {
		for _, g := range gs.Games {
			if g.Key != nil && g.Name != "" {
				a.names[*g.Key] = g.Name
			}
		}
	}
	a.conflicts = a.conflicts[:0]
	for _, c := range res.Conflicts {
		if len(c.Versions) < 2 || (len(keys) > 0 && !slices.Contains(keys, c.Key)) {
			continue
		}
		a.conflicts = append(a.conflicts, c)
	}
	a.conflictsOffline = res.Offline
	a.showConflict()
}

// showConflict shows the first Conflict left, or ends the Conflicts: the
// gate is done (the game starts), the application goes home.
func (a *App) showConflict() {
	a.cancelHold()
	a.m.Err = ""
	if len(a.conflicts) == 0 {
		a.m.Conflict = nil
		if a.gate {
			a.done = true
			return
		}
		a.m.Screen = ScreenHome
		a.m.Focus = 0
		a.m.Scroll = 0
		a.nextRefresh = 0 // refreshed at the next Tick
		return
	}
	c := a.conflicts[0]
	game := a.names[c.Key]
	if game == "" {
		game = c.Key.TitleID
	}
	v := &ConflictView{Game: game, Offline: a.conflictsOffline}
	// This device first, then the others in the order of the Service:
	// neither the date nor the size orders them (CONF-2, CONF-3).
	for _, here := range []bool{true, false} {
		for _, cv := range c.Versions {
			if cv.ThisDevice != here {
				continue
			}
			o := VersionOption{
				VersionID: cv.VersionID, ThisDevice: cv.ThisDevice, Device: cv.DeviceName,
				SessionMS: cv.SessionDurationMS, Sent: cv.ReceivedAt != nil, ClockDoubtful: cv.ClockDoubtful,
			}
			if cv.DeviceSavedAt != nil {
				o.SavedAt = cv.DeviceSavedAt.UTC().Format("2006-01-02 15:04")
			}
			v.Options = append(v.Options, o)
		}
	}
	a.m.Screen = ScreenConflict
	a.m.Conflict = v
	a.m.Focus = 0
}

// resolve takes the focused version (E06-REQ-45): the Daemon keeps the
// local Version in the vault before it writes the chosen one (INV-7). A
// refusal keeps the screen with its reason.
func (a *App) resolve(ctx context.Context) {
	a.m.Hold = 0
	if a.m.Conflict == nil || a.m.Focus >= len(a.m.Conflict.Options) {
		return
	}
	o := a.m.Conflict.Options[a.m.Focus]
	rctx, cancel := a.bounded(ctx)
	_, err := a.api.Resolve(rctx, o.VersionID)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			a.m.Err = conflictError(err)
		}
		return
	}
	a.conflicts = a.conflicts[1:]
	a.m.Screen = ScreenConflictDone
	a.m.DoneDevice, a.m.DoneHere = o.Device, o.ThisDevice
	a.doneUntil = a.clock.Now() + doneFor
}

// later postpones the Conflict shown (E06-REQ-46, INV-18): the version of
// this device stays, the Conflict stays open. It never fails for the
// player: a refused Later leaves the Conflict open all the same.
func (a *App) later(ctx context.Context) {
	if len(a.conflicts) == 0 {
		a.showConflict()
		return
	}
	c := a.conflicts[0]
	ref := c.ConflictID
	if ref == "" {
		for _, v := range c.Versions {
			if v.ThisDevice {
				ref = v.VersionID
				break
			}
		}
	}
	if ref == "" {
		ref = c.Versions[0].VersionID
	}
	lctx, cancel := a.bounded(ctx)
	_, _ = a.api.Later(lctx, ref)
	cancel()
	a.conflicts = a.conflicts[1:]
	a.showConflict()
}

// conflictError is the i18n key of a refused choice.
func conflictError(err error) string {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		switch oe.Code {
		case daemon.CodeUnsentVersion, daemon.CodeConflictClosed, daemon.CodeServiceUnreachable:
			return "desktop.conflict.error." + oe.Code
		}
	}
	return "desktop.conflict.error.generic"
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
// reached: the service_unreachable code of the Daemon only.
func unreachable(err error) bool {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		return oe.Code == daemon.CodeServiceUnreachable
	}
	return false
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
	a.focusGame(0)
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
	a.applyStatus(st)
	global, cause := globalKey(st)
	a.m.Global, a.m.Cause = global, a.causeKey(cause)
	if global == "console.global.failed" && cause == "" {
		// E06-REQ-51: a failure always shows a cause.
		a.m.Cause = "desktop.cause.generic"
	}
	if f := st.UpdateFailure; global != "console.global.failed" && f != nil &&
		f.Code != daemon.CodeUpdateUnreachable && f.Code != daemon.CodeUpdateNoFile {
		// Story 6.4, INV-9: a refused update shows while it lasts, under
		// a state that names no failure of a synchronisation. A Service out
		// of reach or a release without a file for the console refuses
		// nothing.
		a.m.Cause = "console.update.refused"
	}
	// E06-REQ-49, E06-REQ-50: Conflicts born while sending only show as
	// this count; no screen opens by itself.
	first := a.m.firstGame()
	a.m.ToDecide = 0
	for _, s := range st.Saves {
		if s.Conflict != nil {
			a.m.ToDecide++
		}
	}
	a.m.Games = gameLines(st, gs)
	// The focus stays on the same entry when "To decide" comes or goes.
	a.focusGame(max(a.m.Focus+a.m.firstGame()-first, 0))
}

// causeKey is the i18n key of the cause of a failure ("" for none): the
// text the desktop application shows for it, or a generic one.
func (a *App) causeKey(cause string) string {
	switch {
	case cause == "":
		return ""
	case a.cat != nil && a.cat.Has("desktop.cause."+cause):
		return "desktop.cause." + cause
	}
	return "desktop.cause.generic"
}

// focusGame moves the focus of the home screen and scrolls so that the
// focused game is visible.
func (a *App) focusGame(f int) {
	first := a.m.firstGame()
	visible := a.m.visibleGames()
	f = max(0, min(f, first-1+len(a.m.Games)))
	a.m.Focus = f
	if f < first {
		a.m.Scroll = 0
		return
	}
	i := f - first
	if i < a.m.Scroll {
		a.m.Scroll = i
	}
	if i >= a.m.Scroll+visible {
		a.m.Scroll = i - visible + 1
	}
	a.m.Scroll = max(0, min(a.m.Scroll, max(len(a.m.Games)-visible, 0)))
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

// saveState is the most pressing state of a Save; an emulator the player
// deleted it from does not count.
func saveState(s daemon.StatusSave) string {
	if s.Conflict != nil {
		return daemon.StateConflict
	}
	best := len(statePriority)
	for _, b := range s.Bindings {
		if b.Cause == daemon.CauseSaveRemoved {
			continue
		}
		if i := slices.Index(statePriority, b.State); i >= 0 && i < best {
			best = i
		}
	}
	if best == len(statePriority) {
		return daemon.StateUpToDate
	}
	return statePriority[best]
}

// globalKey is the global state and, for a failure, its cause: a failed
// Binding first (E06-REQ-51, INV-9: it stays until a synchronisation
// succeeds), then offline, a Conflict that needs the player, or everything
// up to date.
func globalKey(st daemon.StatusResult) (key, cause string) {
	for _, s := range st.Saves {
		for _, b := range s.Bindings {
			if b.State == daemon.StateFailed {
				return "console.global.failed", b.Cause
			}
		}
	}
	// Story 6.3 (E06-REQ-63): a licence that suspends the upload, after a
	// failure and before offline. A token still valid offline gives no
	// cause, hence no text (E06-REQ-65).
	if st.Licence.Cause != "" {
		return "console.global.paused", ""
	}
	if st.Offline {
		return "console.global.offline", ""
	}
	for _, s := range st.Saves {
		if saveState(s) == daemon.StateConflict {
			return "console.global.attention", ""
		}
	}
	return "console.global.ok", ""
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
		line := GameLine{Name: name}
		if len(g.Adapters) > 0 {
			line.Adapter = g.Adapters[0]
		}
		if g.Key != nil {
			key := *g.Key
			line.Key = &key
			for _, s := range st.Saves {
				if s.Key == *g.Key {
					state = saveState(s)
					if len(s.Bindings) > 0 {
						line.Adapter = s.Bindings[0].Adapter
					}
					break
				}
			}
		}
		line.StateKey = stateKeys[state]
		lines = append(lines, line)
	}
	return lines
}
