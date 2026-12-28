package daemon

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// This file holds what changes when the save folders are not on the file
// system of the device (Config.FS not Native): on Android, where they are
// reached through the folders the player authorised (story 10.2, AD-07). The
// Daemon of a PC and of a Linux console never takes these paths.

// EmulatorState is what is known of an emulator before a write.
type EmulatorState int

const (
	// EmulatorOpen: a game may be open. Nothing is written.
	EmulatorOpen EmulatorState = iota
	// EmulatorLeft: its game was left, its process may still run and write
	// for a moment: a write waits one stability window first.
	EmulatorLeft
	// EmulatorStopped: its process does not run.
	EmulatorStopped
)

// maxWindows bounds the stability windows waited for a save that keeps
// changing: no loop comes back to it on Android.
const maxWindows = 3

var errEmulatorUnknown = errors.New("daemon: nothing tells whether the emulator is closed")

// driven reports whether the save folders are reached through a driver.
func (o *Ops) driven() bool { return !savefs.Or(o.cfg.FS).Native() }

// saveFS reads and writes the saves themselves: with no memory of a listing,
// when the driver of the detection keeps one.
func (o *Ops) saveFS() savefs.FS {
	if o.cfg.SaveFS != nil {
		return o.cfg.SaveFS
	}
	return savefs.Or(o.cfg.FS)
}

// emulatorState is the state of the emulator of a, open when unknown.
func (o *Ops) emulatorState(a *adapters.Adapter) (EmulatorState, error) {
	if o.cfg.Emulator == nil {
		return EmulatorOpen, errEmulatorUnknown
	}
	s, err := o.cfg.Emulator(a.ID)
	if err != nil {
		return EmulatorOpen, err
	}
	return s, nil
}

// gate is the context of the calls to the Service of a prepare: it ends once
// they have waited for limit in all. pause stops the count while the device
// itself works or waits: a write once begun ends, however long it takes
// (E10-REQ-36). A nil gate does nothing.
type gate struct {
	timer *time.Timer
	left  time.Duration
	since time.Time
	held  bool
}

func newGate(ctx context.Context, limit time.Duration) (context.Context, *gate, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	g := &gate{timer: time.AfterFunc(limit, cancel), left: limit, since: time.Now()}
	return ctx, g, func() {
		g.timer.Stop()
		cancel()
	}
}

// pause stops the count until the returned function runs.
func (g *gate) pause() func() {
	if g == nil || g.held || !g.timer.Stop() {
		return func() {}
	}
	g.held = true
	g.left -= time.Since(g.since)
	return func() {
		g.held, g.since = false, time.Now()
		g.timer.Reset(max(g.left, 0))
	}
}

// stabilizeDriven is stabilize through a driver. Every save an emulator may
// still write waits for a window, also before a game: only a stopped process
// makes one reading enough. After a game (finish), the saves that look
// unchanged wait as well: the last progress may reach its file only now.
func (o *Ops) stabilizeDriven(ctx context.Context, st *state.State, ws []*work, md mode) error {
	var watched, sources []*work
	for _, w := range ws {
		if w.failed || !w.source {
			continue
		}
		sources = append(sources, w)
		if !isCandidate(st, w) {
			if md.finish() {
				watched = append(watched, w)
			}
			continue
		}
		if md == modePrepare {
			if !o.fresh {
				// Nothing can leave now, and the player waits: the next
				// synchronisation sends it.
				w.unstable, w.cause = true, CauseUnstable
				continue
			}
			if s, _ := o.emulatorState(w.a); s == EmulatorStopped {
				continue
			}
		}
		watched = append(watched, w)
	}
	if len(watched) > 0 {
		resume := o.gate.pause()
		err := o.settleDriven(ctx, watched)
		resume()
		if err != nil {
			return err
		}
	}
	for _, w := range sources {
		if !w.unstable && isCandidate(st, w) {
			o.checkShrink(w)
		}
	}
	return nil
}

// settleDriven waits until the saves of ws hold still for one stability window: an emulator writes its file a moment after
// the game saved, by emptying it first, so one reading alone proves nothing.
func (o *Ops) settleDriven(ctx context.Context, ws []*work) error {
	for range maxWindows {
		wait, changed := 0, false
		for _, w := range ws {
			if !w.failed {
				wait = max(wait, w.a.StabilitySeconds)
			}
		}
		if err := o.cfg.Clock.Sleep(ctx, time.Duration(wait)*time.Second); err != nil {
			return err
		}
		o.waited = max(o.waited, wait)
		for _, w := range ws {
			if w.failed {
				continue
			}
			before := w.local
			w.unstable, w.cause = false, ""
			if o.measure(w) && !sameID(before, w.local) {
				w.unstable, w.cause, changed = true, CauseUnstable, true
			}
		}
		if !changed {
			return nil
		}
	}
	return nil
}

// quietBeforeWrite waits one window when the process of the emulator of w may
// still run, unless this run waited already: the write then measures the save
// again and refuses one that changed.
func (o *Ops) quietBeforeWrite(ctx context.Context, w *work) error {
	if s, err := o.emulatorState(w.a); err != nil || s != EmulatorLeft || o.waited >= w.a.StabilitySeconds {
		return nil
	}
	defer o.gate.pause()()
	if err := o.cfg.Clock.Sleep(ctx, time.Duration(w.a.StabilitySeconds)*time.Second); err != nil {
		return err
	}
	o.waited = w.a.StabilitySeconds
	return nil
}

// restoreKnown puts back, before detection, the save files that an
// interrupted write moved aside: detection would not see them, and the state
// would forget their Game. It works from the files the state knows.
func (o *Ops) restoreKnown(st *state.State) {
	fsys := o.saveFS()
	dirs := map[string][]string{}
	for _, f := range st.RetroArchFiles {
		dir, name := filepath.Dir(f.Path), filepath.Base(f.Path)
		names, seen := dirs[dir]
		if !seen {
			// A folder that cannot be read says nothing.
			names, _ = fsx.FileLeftoversOn(savefs.Or(o.cfg.FS), dir)
			dirs[dir] = names
		}
		for _, n := range names {
			if n != name {
				continue
			}
			if _, err := fsys.Lstat(f.Path); !errors.Is(err, fs.ErrNotExist) {
				continue // in place: the detection tells what to do of the old one
			}
			rec, err := fsx.RecoverFileOn(fsys, dir, name, "", "")
			o.logRecovered(f.Adapter, "", rec)
			if err != nil {
				o.cfg.Logger.Warn("an interrupted write could not be undone", "adapter", f.Adapter)
			}
		}
	}
}
