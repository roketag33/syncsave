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
	"github.com/roketag33/syncsave/internal/client/localapi"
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

// runGate prepares the saves of emulator before a game, under the gate of
// the console: nothing shows during the first second, then the gate screen;
// after 10 s the game starts with the save of this device (E06-REQ-21,
// E06-REQ-22). It always exits with 0 so that the game starts.
func runGate(emulator, dir string, d deps) int {
	logger := newLogger(d.Stderr).With("component", "console")
	exec, release := d.Executor, func() {}
	if exec == nil {
		var err error
		exec, release, err = executor(dir, d)
		if err != nil {
			logger.Warn("the saves could not be prepared before the game")
			return 0
		}
	}
	defer release()
	cfg, err := consoleConfig(d)
	if err != nil {
		logger.Warn("the console configuration cannot be read")
	}
	var clock console.Clock = console.SystemClock()
	if d.Clock != nil {
		clock = d.Clock
	}
	show := func() {
		cat, err := i18n.Load()
		if err != nil {
			return
		}
		disp, err := console.OpenDisplay()
		if err != nil {
			return
		}
		defer disp.Close()
		_ = disp.Show(console.GateFrame(cat, cfg.Lang, cfg.ButtonLayout).Image)
	}
	out := console.RunGate(d.Context, clock, func(ctx context.Context) error {
		// E06-REQ-22: the preparation ends 1 s before the gate gives up, so
		// that a run in this process settles its Bindings (unverified) and
		// saves them before the process exits.
		ctx, cancel := context.WithTimeout(ctx, console.GateLimit-time.Second)
		defer cancel()
		_, err := exec.Prepare(ctx, emulator)
		return err
	}, show)
	logger.Info("launch gate", "outcome", string(out))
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
	if err := console.Run(d.Context, app, cat, disp, in, clock); err != nil {
		fmt.Fprintf(d.Stderr, "syncsave console: %v\n", err)
		return 1
	}
	return 0
}
