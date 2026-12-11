package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/console"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/lock"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// queuedDevice is a PC whose progress of Eden waits in the queue of a real
// state folder: the Service was down when Eden closed.
func queuedDevice(t *testing.T) (*device, *servicetest.Service) {
	t.Helper()
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	dv.enroll(svc)
	dv.run("", "scan")
	if r := dv.run("", "sync"); r.code != 0 {
		t.Fatalf("first sync (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	svc.Down()
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress before the power-off"})
	if r := dv.run("", "finish", "eden"); r.code != 0 {
		t.Fatalf("finish offline (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if q := dv.state().Queue; len(q) == 0 {
		t.Fatal("nothing waits in the queue")
	}
	return dv, svc
}

// driveClock moves clk by steps of 100 ms, up to limit, until the command
// ends; it returns the result.
func driveClock(t *testing.T, clk *manualClock, ch <-chan result, limit time.Duration) result {
	t.Helper()
	deadline := time.After(guardWait)
	for {
		select {
		case r := <-ch:
			return r
		case <-deadline:
			t.Fatal("the command did not end")
		case <-time.After(2 * time.Millisecond):
			if clk.Now() < limit {
				clk.advance(100 * time.Millisecond)
			}
		}
	}
}

// E06-REQ-35 on a real state folder: the Service answers, the queue is
// sent and empty after.
func TestShutdownSendsTheRealQueue(t *testing.T) {
	dv, svc := queuedDevice(t)
	svc.Up()
	clk := &manualClock{}
	ch := make(chan result, 1)
	go func() {
		ch <- dv.runDeps(deps{Clock: clk, NetworkUp: func() bool { return true },
			Display: func() (console.Display, error) { return &fakeDisplay{}, nil }}, "shutdown")
	}()
	r := driveClock(t, clk, ch, 17*time.Second)
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if q := dv.state().Queue; len(q) != 0 {
		t.Errorf("queue %+v after the shutdown", q)
	}
}

// E06-REQ-36 on a real state folder: a Service that hangs: syncsave
// shutdown exits 0 within 20 s on its clock and every queued Version stays
// in a state.json that still loads.
func TestShutdownWithAHangingServiceKeepsTheQueue(t *testing.T) {
	dv, svc := queuedDevice(t)
	before := len(dv.state().Queue)
	svc.Up()
	svc.Hang()
	clk := &manualClock{}
	ch := make(chan result, 1)
	go func() {
		ch <- dv.runDeps(deps{Clock: clk, NetworkUp: func() bool { return true },
			Display: func() (console.Display, error) { return &fakeDisplay{}, nil }}, "shutdown")
	}()
	// The clock stops where the synchronisation is told to stop (18 s): the
	// command must end without more time, so it never needs more than its
	// 20 s, and none of its work is left running once the test returns
	// (followup review: driven up to a minute, the clock could pass 20 s
	// between the return and the check).
	r := driveClock(t, clk, ch, shutdownLimit-shutdownGrace)
	if r.code != 0 || clk.Now() > shutdownLimit {
		t.Fatalf("exit code %d at %v: %s", r.code, clk.Now(), r.stderr)
	}
	if q := dv.state().Queue; len(q) != before {
		t.Errorf("queue %+v, want the %d Versions kept", q, before)
	}
}

// releaseClock is an instant clock that releases a lock once 2 s passed,
// then stops: a Sleep after that waits for its context.
type releaseClock struct {
	mu       sync.Mutex
	now      time.Duration
	release  func()
	released bool
}

func (c *releaseClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *releaseClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	if c.released {
		c.mu.Unlock()
		<-ctx.Done()
		return ctx.Err()
	}
	c.now += d
	if c.now >= 2*time.Second {
		c.release()
		c.released = true
	}
	c.mu.Unlock()
	return ctx.Err()
}

// INV-3, rest of the review of story 6.1: the lock held by another process
// without a local API is released after 2 s: the gate takes it and the
// preparation runs.
func TestGateTakesTheLockOnceReleased(t *testing.T) {
	h := newHandheld(t, "")
	dir := filepath.Join(h.app, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := lock.Acquire(filepath.Join(dir, LockFile))
	if err != nil {
		t.Fatal(err)
	}
	clk := &releaseClock{release: func() { _ = l.Release() }}
	r := waitResult(t, h.runAsync(deps{Clock: clk}, "console", "gate", "retroarch"))
	if r.code != 0 || strings.Contains(r.stderr, "could not be prepared") || strings.Contains(r.stderr, `"outcome":"unverified"`) ||
		!strings.Contains(r.stderr, `"outcome":`) {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if now := clk.Now(); now < 2*time.Second || now >= gateLockWait {
		t.Errorf("the lock was taken at %v, want about 2 s", now)
	}
}

// Story 6.2: syncsave shutdown, the offline screen and ECR-43 of the gate,
// and the start of the Daemon by the init script of the firmware.

// guardWait bounds every wait of these tests in real time.
const guardWait = 10 * time.Second

// manualClock is a monotonic clock that moves only when the test advances
// it: Sleep waits until its time comes or its context ends.
type manualClock struct {
	mu       sync.Mutex
	now      time.Duration
	sleepers []*sleeper
}

type sleeper struct {
	wake time.Duration
	ch   chan struct{}
}

func (c *manualClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	c.mu.Lock()
	s := &sleeper{wake: c.now + d, ch: make(chan struct{})}
	c.sleepers = append(c.sleepers, s)
	c.mu.Unlock()
	select {
	case <-s.ch:
		return ctx.Err()
	case <-ctx.Done():
		c.mu.Lock()
		c.sleepers = slices.DeleteFunc(c.sleepers, func(x *sleeper) bool { return x == s })
		c.mu.Unlock()
		return ctx.Err()
	}
}

// advance moves the time and wakes the sleepers whose time came.
func (c *manualClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
	c.sleepers = slices.DeleteFunc(c.sleepers, func(s *sleeper) bool {
		if s.wake <= c.now {
			close(s.ch)
			return true
		}
		return false
	})
}

// waitSleepers waits, in real time, until n sleepers wait.
func (c *manualClock) waitSleepers(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(guardWait)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		got := len(c.sleepers)
		c.mu.Unlock()
		if got >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("fewer than %d sleepers", n)
}

// fakeDisplay counts the frames shown.
type fakeDisplay struct {
	mu     sync.Mutex
	frames int
	last   *image.RGBA
}

func (d *fakeDisplay) Show(img *image.RGBA) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.frames++
	d.last = img
	return nil
}

func (d *fakeDisplay) lastFrame() *image.RGBA {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.last
}

func (*fakeDisplay) Close() error { return nil }

func (d *fakeDisplay) shown() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.frames
}

// fakeButtons gives the press of a button at a time of a manualClock;
// before it, every Next moves the clock by its whole wait.
type fakeButtons struct {
	clk  *manualClock
	at   time.Duration
	b    console.Button
	none bool
}

func (f *fakeButtons) Next(_ context.Context, wait time.Duration) (console.Event, error) {
	now := f.clk.Now()
	if !f.none && f.at <= now+wait {
		f.clk.advance(max(f.at-now, 0))
		f.none = true
		return console.Event{Button: f.b, Down: true}, nil
	}
	f.clk.advance(wait)
	return console.Event{}, nil
}

func (*fakeButtons) Close() error { return nil }

// handheldExec is the Daemon of a handheld for the gate and the shutdown.
type handheldExec struct {
	fakeExec
	prepareErr error
	queue      int
	sync       func(ctx context.Context) (daemon.SyncResult, error)
}

func (h *handheldExec) Prepare(ctx context.Context, adapter string) (daemon.SyncResult, error) {
	res, _ := h.fakeExec.Prepare(ctx, adapter)
	return res, h.prepareErr
}

func (h *handheldExec) Status(context.Context) (daemon.StatusResult, error) {
	h.record("status")
	return daemon.StatusResult{Enrolled: true, QueueLength: h.queue}, nil
}

func (h *handheldExec) Games(context.Context) (daemon.GamesResult, error) {
	h.record("games")
	return daemon.GamesResult{}, nil
}

func (h *handheldExec) Sync(ctx context.Context) (daemon.SyncResult, error) {
	h.record("sync")
	if h.sync != nil {
		return h.sync(ctx)
	}
	return daemon.SyncResult{}, nil
}

// runAsync runs the command line in a goroutine.
func (h *handheld) runAsync(d deps, args ...string) <-chan result {
	out := make(chan result, 1)
	go func() { out <- h.run("linux", d, args...) }()
	return out
}

func waitResult(t *testing.T, ch <-chan result) result {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(guardWait):
		t.Fatal("the command did not end")
		return result{}
	}
}

// E06-REQ-35: two saves wait and the Wi-Fi is up: the screen says so and
// the queue is sent.
func TestShutdownSendsTheQueue(t *testing.T) {
	h := newHandheld(t, "")
	f := &handheldExec{queue: 2}
	disp := &fakeDisplay{}
	clk := &manualClock{}
	d := deps{Executor: f, Clock: clk, NetworkUp: func() bool { return true },
		Display: func() (console.Display, error) { return disp, nil }}
	r := waitResult(t, h.runAsync(d, "shutdown"))
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"status", "sync"}) {
		t.Errorf("calls %q", got)
	}
	if disp.shown() != 1 {
		t.Errorf("%d frames, want the message of the upload", disp.shown())
	}
}

// Story 6.3, E06-REQ-56: the shutdown message speaks the language chosen
// in the settings of the console.
func TestShutdownSpeaksTheChosenLanguage(t *testing.T) {
	h := newHandheld(t, "")
	dir := filepath.Join(h.app, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	settings := []byte(`{"lang":"es","button_layout":"nintendo"}`)
	if err := os.WriteFile(filepath.Join(dir, console.SettingsFile), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	f := &handheldExec{queue: 2}
	disp := &fakeDisplay{}
	d := deps{Executor: f, Clock: &manualClock{}, NetworkUp: func() bool { return true },
		Display: func() (console.Display, error) { return disp, nil }}
	if r := waitResult(t, h.runAsync(d, "shutdown")); r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	got := disp.lastFrame()
	if got == nil {
		t.Fatal("no frame shown")
	}
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	frame := func(lang string) *image.RGBA {
		return console.Render(cat, console.Model{Screen: console.ScreenShutdown, Pending: 2, Lang: lang, Layout: console.LayoutNintendo}).Image
	}
	if !bytes.Equal(got.Pix, frame("es").Pix) || bytes.Equal(got.Pix, frame("en").Pix) {
		t.Error("the shutdown message is not the Spanish one")
	}
}

// E06-REQ-35: nothing waits: no screen, no synchronisation.
func TestShutdownWithAnEmptyQueue(t *testing.T) {
	h := newHandheld(t, "")
	f := &handheldExec{}
	disp := &fakeDisplay{}
	d := deps{Executor: f, Clock: &manualClock{}, NetworkUp: func() bool { return true },
		Display: func() (console.Display, error) { return disp, nil }}
	if r := waitResult(t, h.runAsync(d, "shutdown")); r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"status"}) || disp.shown() != 0 {
		t.Errorf("calls %q, frames %d", got, disp.shown())
	}
}

// E06-REQ-37, E06-REQ-39: without Wi-Fi, the message stays 1 s and the
// Service is not called; the queue waits for the next start.
func TestShutdownWithoutWifi(t *testing.T) {
	h := newHandheld(t, "")
	f := &handheldExec{queue: 2}
	disp := &fakeDisplay{}
	clk := &manualClock{}
	d := deps{Executor: f, Clock: clk, NetworkUp: func() bool { return false },
		Display: func() (console.Display, error) { return disp, nil }}
	ch := h.runAsync(d, "shutdown")
	clk.waitSleepers(t, 2) // the watchdog and the 1 s of the message
	clk.advance(time.Second)
	r := waitResult(t, ch)
	if r.code != 0 || clk.Now() != time.Second {
		t.Fatalf("exit code %d at %v: %s", r.code, clk.Now(), r.stderr)
	}
	if got := f.recorded(); slices.Contains(got, "sync") || disp.shown() != 1 {
		t.Errorf("calls %q, frames %d", got, disp.shown())
	}
}

// E06-REQ-36: a Service that hangs: the synchronisation is told to stop
// 2 s before the 20 s; one that ignores it does not hold the power-off
// past 20 s.
func TestShutdownBoundedTo20Seconds(t *testing.T) {
	for _, ignores := range []bool{false, true} {
		h := newHandheld(t, "")
		started := make(chan struct{})
		release := make(chan struct{})
		f := &handheldExec{queue: 2, sync: func(ctx context.Context) (daemon.SyncResult, error) {
			close(started)
			if ignores {
				<-release
			} else {
				<-ctx.Done()
			}
			return daemon.SyncResult{}, errors.New("stopped")
		}}
		clk := &manualClock{}
		d := deps{Executor: f, Clock: clk, NetworkUp: func() bool { return true },
			Display: func() (console.Display, error) { return &fakeDisplay{}, nil }}
		ch := h.runAsync(d, "shutdown")
		<-started
		clk.waitSleepers(t, 1)
		clk.advance(18 * time.Second)
		if ignores {
			clk.waitSleepers(t, 1)
			clk.advance(2 * time.Second)
		}
		r := waitResult(t, ch)
		close(release)
		want := 18 * time.Second
		if ignores {
			want = 20 * time.Second
		}
		if r.code != 0 || clk.Now() != want {
			t.Errorf("ignores %v: exit code %d at %v, want 0 at %v", ignores, r.code, clk.Now(), want)
		}
	}
}

// E06-REQ-32: without the Service the offline screen stays 3 s, then the
// game starts (exit code 0); B cancels the launch (exit code 3,
// E06-REQ-33).
func TestGateOfflineScreen(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		h := newHandheld(t, "")
		f := &handheldExec{prepareErr: &daemon.OpError{Code: daemon.CodeServiceUnreachable, Message: "unreachable"}}
		clk := &manualClock{}
		disp := &fakeDisplay{}
		in := &fakeButtons{clk: clk, at: time.Hour, b: console.ButtonSouth}
		if cancel {
			in.at = 1500 * time.Millisecond
		}
		d := deps{Executor: f, Clock: clk,
			Display: func() (console.Display, error) { return disp, nil },
			Input:   func(map[string]uint16) (console.Input, error) { return in, nil }}
		r := waitResult(t, h.runAsync(d, "console", "gate", "retroarch"))
		want, at := 0, console.OfflineFor
		if cancel {
			want, at = GateCancelled, 1500*time.Millisecond
		}
		if r.code != want || clk.Now() != at {
			t.Errorf("cancel %v: exit code %d at %v, want %d at %v: %s", cancel, r.code, clk.Now(), want, at, r.stderr)
		}
		if disp.shown() == 0 {
			t.Errorf("cancel %v: the offline screen was not shown", cancel)
		}
	}
}

// E06-REQ-43, E06-REQ-46: a Conflict found by the gate shows ECR-43
// before the game; B postpones it and the game starts.
func TestGateShowsTheConflict(t *testing.T) {
	h := newHandheld(t, "")
	k := protocol.SaveKey{System: "snes", TitleID: "T", FormatFamily: "sram", Slot: "0"}
	f := &handheldExec{}
	f.prepare = daemon.SyncResult{Items: []daemon.SyncItem{{Key: k, Adapter: "retroarch-snes9x", State: daemon.StateConflict}}}
	f.conflicts = daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{{
		Key: k, ConflictID: conflictID, KnownHere: true,
		Versions: []daemon.ConflictVersions{
			{VersionID: versionPC, DeviceName: "PC"},
			{VersionID: versionHere, ThisDevice: true, Adapter: "retroarch-snes9x"},
		},
	}}}
	clk := &manualClock{}
	disp := &fakeDisplay{}
	in := &fakeButtons{clk: clk, at: time.Second, b: console.ButtonSouth}
	d := deps{Executor: f, Clock: clk,
		Display: func() (console.Display, error) { return disp, nil },
		Input:   func(map[string]uint16) (console.Input, error) { return in, nil }}
	r := waitResult(t, h.runAsync(d, "console", "gate", "retroarch"))
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	got := f.recorded()
	if !slices.Contains(got, "later "+conflictID) || slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "resolve") }) {
		t.Errorf("calls %q", got)
	}
	if disp.shown() < 2 {
		t.Errorf("%d frames, want ECR-43", disp.shown())
	}
}

// Story 6.3, E06-REQ-57, E06-REQ-58: the layout and the simple press
// chosen in the settings of the console apply to the gate: on the xbox
// layout the bottom button is A, and one press chooses.
func TestGateAppliesTheConsoleSettings(t *testing.T) {
	h := newHandheld(t, "")
	dir := filepath.Join(h.app, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	settings := []byte(`{"button_layout":"xbox","simple_press":true}`)
	if err := os.WriteFile(filepath.Join(dir, console.SettingsFile), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	k := protocol.SaveKey{System: "snes", TitleID: "T", FormatFamily: "sram", Slot: "0"}
	f := &handheldExec{}
	f.prepare = daemon.SyncResult{Items: []daemon.SyncItem{{Key: k, Adapter: "retroarch-snes9x", State: daemon.StateConflict}}}
	f.conflicts = daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{{
		Key: k, ConflictID: conflictID, KnownHere: true,
		Versions: []daemon.ConflictVersions{
			{VersionID: versionPC, DeviceName: "PC"},
			{VersionID: versionHere, ThisDevice: true, Adapter: "retroarch-snes9x"},
		},
	}}}
	clk := &manualClock{}
	in := &fakeButtons{clk: clk, at: time.Second, b: console.ButtonSouth}
	d := deps{Executor: f, Clock: clk,
		Display: func() (console.Display, error) { return &fakeDisplay{}, nil },
		Input:   func(map[string]uint16) (console.Input, error) { return in, nil }}
	r := waitResult(t, h.runAsync(d, "console", "gate", "retroarch"))
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); !slices.Contains(got, "resolve "+versionHere) || slices.Contains(got, "later "+conflictID) {
		t.Errorf("calls %q, want the version of this console chosen by one press", got)
	}
}

// Rest of the review of story 6.1: the lock held by another process
// without a local API (a finish of the previous game): the gate waits 5 s
// at most, then lets the game start.
func TestGateWaitsForAHeldLock(t *testing.T) {
	h := newHandheld(t, "")
	dir := filepath.Join(h.app, "state")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := lock.Acquire(filepath.Join(dir, LockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	clk := &instantClock{}
	r := h.run("linux", deps{Clock: clk}, "console", "gate", "retroarch")
	if r.code != 0 || !strings.Contains(r.stderr, "could not be prepared") {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if now := clk.Now(); now < gateLockWait || now > gateLockWait+time.Second {
		t.Errorf("waited %v, want 5 s", now)
	}
}

// E06-REQ-39: the init script starts the Daemon with --if-enrolled; on a
// console without an account it exits at once, without its lock.
func TestDaemonIfEnrolledWithoutAnAccount(t *testing.T) {
	h := newHandheld(t, "")
	r := waitResult(t, h.runAsync(deps{}, "daemon", "--if-enrolled"))
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(h.app, "state", LockFile)); err == nil {
		t.Error("the lock was taken")
	}
}
