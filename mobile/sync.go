package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// States of an emulator (Emulators.State).
const (
	// EmulatorOpen: a game may be open, nothing is written.
	EmulatorOpen = int(daemon.EmulatorOpen)
	// EmulatorLeft: its game was left, its process may still run.
	EmulatorLeft = int(daemon.EmulatorLeft)
	// EmulatorStopped: its process does not run.
	EmulatorStopped = int(daemon.EmulatorStopped)
)

// Emulators tells the Core whether an emulator is closed (E10-REQ-37). Kotlin
// implements it.
type Emulators interface {
	// State returns the state of the emulator app of the catalogue; an error
	// counts as open. The Core asks again just before it puts a save in place.
	State(app string) (int, error)
}

// watch gives the Core the state of the emulator of an Adapter.
type watch struct {
	mu   sync.Mutex
	from Emulators
	// apps are the emulators by Adapter: the catalogue cannot be asked while
	// an operation runs.
	apps map[string]string
}

func (w *watch) state(adapter string) (daemon.EmulatorState, error) {
	w.mu.Lock()
	from, app := w.from, w.apps[adapter]
	w.mu.Unlock()
	if from == nil || app == "" {
		return daemon.EmulatorOpen, errors.New("mobile: nothing tells whether this emulator is closed")
	}
	s, err := from.State(app)
	if err != nil {
		return daemon.EmulatorOpen, err
	}
	switch s {
	case EmulatorLeft:
		return daemon.EmulatorLeft, nil
	case EmulatorStopped:
		return daemon.EmulatorStopped, nil
	}
	return daemon.EmulatorOpen, nil
}

// Watch gives the Core what tells whether an emulator is closed. Without it,
// nothing is ever written.
func (a *App) Watch(e Emulators) {
	a.watch.mu.Lock()
	defer a.watch.mu.Unlock()
	a.watch.from = e
}

// Synced is the result of a synchronisation.
type Synced struct {
	// Linked is the JSON array of Scanned, with the state of each game.
	Linked string
	// Offline: the Service did not answer; the saves of this console wait.
	Offline bool
	Problem string
	// Refused tells why the playthrough that PlayWith was asked for is not in
	// place, "" when it is.
	Refused string
}

// Sync sends what changed on this console and writes what the other Devices
// sent (E10-REQ-43). asked tells that the player asked for it.
func (a *App) Sync(asked bool) *Synced {
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		if asked {
			return a.ops.Sync(ctx)
		}
		return a.ops.CatchUp(ctx)
	}, true)
}

// Background is Sync without the interface (story 10.5). aside are the
// emulators at rest, separated by commas: their folders are not read, for
// that would wake them, and their games stay as they are.
func (a *App) Background(aside string) *Synced {
	var ids []string
	for _, app := range strings.Split(aside, ",") {
		if app != "" {
			a.folders.mount(app, RoleSaves, nil)
			a.folders.mount(app, RoleGames, nil)
			ids = append(ids, a.adaptersOf(app)...)
		}
	}
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		return a.ops.CatchUpWithout(ctx, ids)
	}, true)
}

// Play fetches the last Version of the games of an emulator before it opens
// (E10-REQ-35). It waits for the Service for gateLimit at most; a write once
// begun ends (E10-REQ-36). Interrupt gives it up: nothing more is written.
func (a *App) Play(app string) *Synced {
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		return a.ops.Play(ctx, app, a.adaptersOf(app))
	}, false)
}

// AfterPlay sends what the player saved in an emulator (E10-REQ-42).
func (a *App) AfterPlay(app string) *Synced {
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		return a.ops.AfterPlay(ctx, app, a.adaptersOf(app))
	}, true)
}

func (a *App) adaptersOf(app string) []string {
	e, _ := a.emulator(app)
	return e.Adapters
}

func (a *App) synced(run func(context.Context) (daemon.SyncResult, error), games bool) *Synced {
	out, _ := a.syncedViews(run, games)
	return out
}

// syncedViews is synced, with what Linked says.
func (a *App) syncedViews(run func(context.Context) (daemon.SyncResult, error), games bool) (*Synced, []linkedView) {
	apps := map[string]string{}
	for _, app := range a.ops.AndroidApps() {
		for _, id := range app.Adapters {
			apps[id] = app.ID
		}
	}
	a.watch.mu.Lock()
	a.watch.apps = apps
	a.watch.mu.Unlock()

	ctx, done := a.work()
	defer done()
	res, err := run(ctx)
	switch {
	case ctx.Err() != nil:
		return &Synced{Problem: ProblemStopped}, nil
	case err != nil:
		return &Synced{Problem: problem(err)}, nil
	}
	out := &Synced{Offline: a.ops.Offline()}
	if games && !out.Offline {
		// The games the player confirmed, for the other Devices; a failure
		// waits for the next time.
		_ = a.ops.GamesTick(ctx)
	}
	views, failure := a.views(ctx, res)
	if failure != "" {
		out.Problem = failure
		return out, nil
	}
	raw, err := json.Marshal(views)
	if err != nil {
		out.Problem = ProblemGeneric
		return out, nil
	}
	out.Linked = string(raw)
	return out, views
}

// Texts of the states of a game (E10-REQ-45), as message keys.
const (
	labelPrefix = "android.state."
	whyPrefix   = "android.why."
)

// stateTexts names a state for the player, and explains it.
func stateTexts(app, state, cause string, pending bool) (label, why string) {
	switch state {
	case daemon.StateUpToDate:
		if cause == daemon.CauseEmpty {
			return labelPrefix + "empty", whyPrefix + "empty"
		}
		return labelPrefix + "ok", whyPrefix + "ok"
	case daemon.StateLocalChanges, daemon.StateUploadPending:
		label, why = labelPrefix+"to_send", whyPrefix+"to_send"
		if state == daemon.StateUploadPending {
			label = labelPrefix + "waiting"
		}
		if protocol.IsLicenceRefusal(cause) {
			why = whyPrefix + "licence"
		}
		return label, why
	case daemon.StateBehind:
		if cause == daemon.CauseGameNotLaunched {
			return labelPrefix + "first_launch", whyPrefix + "first_launch"
		}
		if pending {
			return labelPrefix + "to_receive", whyPrefix + "to_close"
		}
		return labelPrefix + "to_receive", whyPrefix + "to_receive"
	case daemon.StateConflict:
		return labelPrefix + "conflict", whyPrefix + "conflict"
	case daemon.StateUnverified:
		return labelPrefix + "unverified", whyPrefix + "unverified"
	}
	label = labelPrefix + "failed"
	switch cause {
	case daemon.CauseWriteError:
		if app == "retroarch" {
			// Its older versions cannot rename a file (epic, spike 10.1).
			return label, whyPrefix + "write_retroarch"
		}
		return label, whyPrefix + "write"
	case daemon.CauseShrinkUnconfirmed:
		return label, whyPrefix + "shrink"
	case daemon.CauseReadError, daemon.CauseSaveAbsent, daemon.CauseInvalidPath, daemon.CauseNonPortablePath,
		daemon.CauseFamilyIncompatible, daemon.CauseUnknownAdapter:
		return label, whyPrefix + "read"
	}
	return label, whyPrefix + "service"
}
