package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/console"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/lock"
)

// The local API client is all the console application needs (AD-03).
var _ console.API = (*localapi.Client)(nil)

// consoleWait is how long syncsave console waits for the local API of the
// Daemon the launch script started (E06-REQ-20).
const consoleWait = 10 * time.Second

// appDir is the application folder of a handheld package: SYNCSAVE_APP_DIR,
// else the folder of the binary.
func appDir(d deps) string {
	if app := d.Getenv(EnvAppDir); app != "" {
		return app
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// consoleConfig reads syncsave.conf of the application folder; a missing
// file is the default configuration.
func consoleConfig(d deps) (console.Config, error) {
	if dir := appDir(d); dir != "" {
		cfg, err := console.ReadConfig(filepath.Join(dir, console.ConfigFile))
		if !errors.Is(err, fs.ErrNotExist) {
			return cfg, err
		}
	}
	return console.ParseConfig(strings.NewReader(""))
}

// consoleSettings applies the settings the player chose on the console
// (ECR-46, story 6.3), kept in the state folder dir, over cfg; settings
// that cannot be read leave syncsave.conf as it is. "Get my saves" writes
// under <application folder>/exports unless export_dir says otherwise.
func consoleSettings(cfg console.Config, dir string, d deps) (console.Config, console.SettingsStore) {
	store := console.SettingsIn(dir)
	cfg = console.WithSettings(cfg, store)
	// The Daemon refuses a relative folder: a relative export_dir is read
	// from the application folder.
	app := appDir(d)
	switch {
	case cfg.ExportDir == "" && app != "":
		cfg.ExportDir = filepath.Join(app, "exports")
	case cfg.ExportDir != "" && !filepath.IsAbs(cfg.ExportDir):
		if app != "" {
			cfg.ExportDir = filepath.Join(app, cfg.ExportDir)
		} else {
			cfg.ExportDir = ""
		}
	}
	return cfg, store
}

// configServer is the address of the Service of syncsave.conf, "" without
// an application folder or without the file (E06-REQ-05).
func configServer(d deps) string {
	if d.Getenv(EnvAppDir) == "" {
		return ""
	}
	cfg, err := console.ReadConfig(filepath.Join(d.Getenv(EnvAppDir), console.ConfigFile))
	if err != nil {
		return ""
	}
	return cfg.Server
}

// runConsole runs syncsave console (the screens of a handheld) and
// syncsave console gate <emulator> (the launch gate of the hook of a
// firmware). Both are for Linux handhelds (story 6.1).
func runConsole(args []string, d deps) int {
	gate := len(args) > 0 && args[0] == "gate"
	if gate {
		args = args[1:]
	}
	label := "syncsave console"
	minArgs, maxArgs := 0, 0
	if gate {
		label, minArgs, maxArgs = "syncsave console gate", 1, 1
	}
	fs := flag.NewFlagSet(label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, minArgs, maxArgs, d); !ok {
		return code
	}
	if d.GOOS != "linux" {
		fmt.Fprintf(d.Stderr, "%s: the console screens run on Linux handhelds only\n", label)
		return 1
	}
	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "%s: %v\n", label, err)
		return 1
	}
	if gate {
		return runGate(fs.Arg(0), dir, d)
	}
	return runConsoleApp(dir, d)
}

// GateCancelled is the exit code of syncsave console gate when the player
// cancelled the launch with B on the offline screen (E06-REQ-33): the hook
// of the firmware then starts neither the emulator nor finish. It is the
// only code that stops the launch; every other one, an error included,
// lets the game start.
const GateCancelled = 3

// gateLockWait is how long the gate waits for a lock held by another
// process without a Daemon that answers (a finish run in its own process
// after the previous game, story 6.2): within the 10 s of the gate.
const gateLockWait = 5 * time.Second

// errLockHeld says that another process kept the state folder.
var errLockHeld = errors.New("another SyncSave process holds the state folder")

// consoleClock is the clock of the console commands: the injected one, or
// the monotonic clock of the process.
func consoleClock(d deps) console.Clock {
	if d.Clock != nil {
		return d.Clock
	}
	return console.SystemClock()
}

// openDisplay opens the screen of the handheld: the injected one, or the
// framebuffer.
func openDisplay(d deps) (console.Display, error) {
	if d.Display != nil {
		return d.Display()
	}
	return console.OpenDisplay()
}

// openInput opens the buttons of the handheld: the injected ones, or
// evdev.
func openInput(d deps, keys map[string]uint16) (console.Input, error) {
	if d.Input != nil {
		return d.Input(keys)
	}
	return console.OpenInput(keys)
}

// waitExecutor returns the operations as executor does, but waits up to
// wait on clock while the lock is held by a process that serves no local
// API (story 6.2, rest of the review of story 6.1: a finish of the
// previous game, run in its own process, held the lock and the game
// relaunched at once started without a prepare). A Daemon that answers,
// even late, is used at once.
func waitExecutor(ctx context.Context, dir string, d deps, clock console.Clock, wait time.Duration) (daemon.Executor, func(), error) {
	start := clock.Now()
	for {
		l, err := lock.Acquire(filepath.Join(dir, LockFile))
		switch {
		case err == nil:
			ops, err := daemon.New(opsConfig(dir, d, newLogger(d.Stderr).With("component", "cli")))
			if err != nil {
				_ = l.Release()
				return nil, nil, err
			}
			return ops, func() { _ = l.Release() }, nil
		case !errors.Is(err, lock.ErrLocked):
			return nil, nil, err
		}
		if c, err := localapi.Dial(dir, nil); err == nil {
			pctx, cancel := context.WithTimeout(ctx, consoleProbe)
			_, err = c.Status(pctx)
			cancel()
			if err == nil || (errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil) {
				return c, func() {}, nil
			}
		}
		if clock.Now()-start >= wait {
			return nil, nil, errLockHeld
		}
		if err := clock.Sleep(ctx, 200*time.Millisecond); err != nil {
			return nil, nil, err
		}
	}
}

// screen draws models on the display of the handheld, opened at the first
// one; a display that cannot open draws nothing.
type screen struct {
	d    deps
	cat  *i18n.Catalog
	cfg  console.Config
	disp console.Display
	err  error
}

func newScreen(d deps, cfg console.Config) *screen {
	cat, err := i18n.Load()
	return &screen{d: d, cat: cat, cfg: cfg, err: err}
}

// display opens the display once.
func (s *screen) display() (console.Display, error) {
	if s.disp == nil && s.err == nil {
		s.disp, s.err = openDisplay(s.d)
	}
	return s.disp, s.err
}

func (s *screen) show(m console.Model) {
	disp, err := s.display()
	if err != nil {
		return
	}
	m.Lang, m.Layout = s.cfg.Lang, s.cfg.ButtonLayout
	_ = disp.Show(console.Render(s.cat, m).Image)
}

func (s *screen) close() {
	if s.disp != nil {
		_ = s.disp.Close()
	}
}

// runGate prepares the saves of emulator before a game, under the gate of
// the console: nothing shows during the first second, then the gate screen;
// after 10 s the game starts with the save of this device (E06-REQ-21,
// E06-REQ-22). Story 6.2: without the Service, the offline screen stays
// 3 s and B cancels the launch (E06-REQ-32, E06-REQ-33, exit code 3); with
// an open Conflict, ECR-43 comes before the game (E06-REQ-43). Every other
// end exits with 0 so that the game starts.
func runGate(emulator, dir string, d deps) int {
	logger := newLogger(d.Stderr).With("component", "console")
	cfg, err := consoleConfig(d)
	if err != nil {
		logger.Warn("the console configuration cannot be read")
	}
	// Story 6.3: the language, the layout and the simple press chosen in
	// the settings apply to the gate too (E06-REQ-58 on ECR-43).
	cfg, _ = consoleSettings(cfg, dir, d)
	clock := consoleClock(d)
	start := clock.Now()
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = waitExecutor(d.Context, dir, d, clock, gateLockWait)
		if err != nil {
			logger.Warn("the saves could not be prepared before the game")
			return 0
		}
	}
	defer release()
	scr := newScreen(d, cfg)
	defer scr.close()
	// The 10 s of the gate count the wait for the lock.
	limit := console.GateLimit - (clock.Now() - start)
	res := console.RunGateSync(d.Context, clock, limit, func(ctx context.Context) (daemon.SyncResult, error) {
		// E06-REQ-22: the preparation ends 1 s before the gate gives up, so
		// that a run in this process settles its Bindings (unverified) and
		// saves them before the process exits.
		ctx, cancel := context.WithTimeout(ctx, max(limit-time.Second, 0))
		defer cancel()
		r, err := exec.Prepare(ctx, emulator)
		if err == nil && ctx.Err() != nil {
			// Out of time: a Service that does not answer is no reason for
			// the offline screen, which would hold the game past 10 s.
			err = ctx.Err()
		}
		return r, err
	}, func() { scr.show(console.Model{Screen: console.ScreenGate}) })
	logger.Info("launch gate", "outcome", string(res.Outcome))
	switch res.Outcome {
	case console.GateOffline:
		in, err := openInput(d, cfg.Keys)
		if err != nil {
			in = nil
		} else {
			defer in.Close()
		}
		if console.RunOffline(d.Context, clock, in, cfg.ButtonLayout, func() {
			scr.show(console.Model{Screen: console.ScreenOffline})
		}) {
			logger.Info("launch cancelled by the player")
			return GateCancelled
		}
	case console.GateConflict:
		// ECR-43: no time limit, the player is in front of the console and
		// B is always offered. [HYPOTHÈSE]
		disp, err := scr.display()
		if err != nil {
			logger.Warn("the conflict screen cannot be shown; the game starts with the save of this device")
			return 0
		}
		in, err := openInput(d, cfg.Keys)
		if err != nil {
			logger.Warn("the buttons cannot be read; the game starts with the save of this device")
			return 0
		}
		defer in.Close()
		app := console.NewGateApp(exec, scr.cat, cfg, clock, res.Conflicts)
		if err := console.Run(d.Context, app, scr.cat, disp, in, clock); err != nil {
			logger.Warn("the conflict screen stopped; the game starts with the save of this device")
		}
	}
	return 0
}

// consoleProbe bounds the request that tells whether the Daemon of the
// local API files answers.
const consoleProbe = time.Second

// dialDaemon waits up to consoleWait for the local API of the Daemon: its
// address and token files, then an answer of the Daemon they name. A
// console is switched off by cutting its power: the files of the Daemon of
// the previous session stay in the state folder and name a port nobody
// listens on, or a token the new Daemon refuses (followup review of story
// 6.1). They are read again until the Daemon the launch script started
// answers. A Daemon busy with a synchronisation answers late: a probe that
// reached it and timed out counts as an answer.
func dialDaemon(ctx context.Context, dir string, clock console.Clock) (*localapi.Client, bool) {
	for start := clock.Now(); ; {
		if api, err := localapi.Dial(dir, nil); err == nil {
			pctx, cancel := context.WithTimeout(ctx, consoleProbe)
			_, err = api.Status(pctx)
			cancel()
			if err == nil || (errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil) {
				return api, true
			}
		}
		if clock.Now()-start >= consoleWait {
			return nil, false
		}
		if err := clock.Sleep(ctx, 200*time.Millisecond); err != nil {
			return nil, false
		}
	}
}

// runConsoleApp shows the screens of the console until the player quits:
// it waits up to 10 s for the local API of the Daemon, then talks to it
// only (AD-03).
func runConsoleApp(dir string, d deps) int {
	cfg, err := consoleConfig(d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	cfg, settings := consoleSettings(cfg, dir, d)
	var clock console.Clock = console.SystemClock()
	if d.Clock != nil {
		clock = d.Clock
	}
	api, ok := dialDaemon(d.Context, dir, clock)
	if !ok {
		fmt.Fprintln(d.Stderr, "syncsave console: the SyncSave daemon is not running")
		return 1
	}
	cat, err := i18n.Load()
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	disp, err := console.OpenDisplay()
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	defer disp.Close()
	in, err := console.OpenInput(cfg.Keys)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	defer in.Close()
	app := console.NewApp(api, cat, cfg, clock, console.WifiUp)
	app.SetSettings(settings)
	if err := console.Run(d.Context, app, cat, disp, in, clock); err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	return 0
}
