// Command syncsave is the SyncSave Daemon and its command line.
//
//	syncsave daemon [--listen 127.0.0.1:0] [--if-enrolled] serve the local API
//	syncsave scan                                find Eden, Lichii and their saves
//	syncsave profile <emulator> <profile>        choose the profile of an emulator
//	syncsave link <emulator> <folder>            link the root folder of an emulator
//	syncsave enroll --server URL --token-file F  enrol this device (F or - for stdin)
//	syncsave sync                                synchronise every save (push is an alias)
//	syncsave finish [<emulator>]                 synchronise after an emulator closed
//	syncsave status                              state of every save, without the Service
//	syncsave confirm <emulator> <title-id>       send a save much smaller than before
//	syncsave saves                               list the Saves on the Service
//	syncsave prepare [<emulator>]                fetch the Heads before a game
//	syncsave conflicts                           list the open Conflicts
//	syncsave resolve --take <version>            close a Conflict, keeping that Version
//	syncsave resolve --later [<version|conflict>] decide later
//	syncsave history <emulator> <title-id>       list the Versions kept for a save
//	syncsave restore <emulator> <title-id> <version> make a Version the Head again
//	syncsave account start --server URL [--name N] [--device-type T] create an account
//	syncsave account join --server URL [--name N] [--device-type T]  join one by a code
//	syncsave account web                         print a single-use link to the web account space
//	syncsave account key [--server URL] [--name N] [--device-type T] give a licence key (stdin)
//	syncsave pair <code>                         approve the code of a joining device
//	syncsave devices [rename <device> <name> | remove <device>] manage the devices
//	syncsave update check|apply|keys             signed updates of the client (story 4.1)
//	syncsave run [--emulator ID] -- <command>    fetch, run the command, send (story 4.3)
//	syncsave console [gate <emulator>]           the screens of a handheld (story 6.1, Linux)
//	syncsave setup [status|consent on|off|storage <kind>|launch|done] the setup of the application (story 4.5)
//	syncsave shutdown                            send the queue before a handheld powers off (story 6.2)
//
// prepare and finish take the alias retroarch: every Adapter of RetroArch,
// for the hook of a firmware that does not know which core runs.
//
// Every command takes --state-dir (default: SYNCSAVE_STATE_DIR, then
// <SYNCSAVE_APP_DIR>/state for a handheld package, then
// %LOCALAPPDATA%\SyncSave on Windows, $XDG_STATE_HOME/syncsave or
// ~/.local/state/syncsave elsewhere). While a Daemon holds the state folder,
// the commands go through its local API; otherwise they take the lock and
// run in this process (E02-REQ-20). sync, push, finish, prepare, status,
// confirm, resolve --take and restore exit with 1 when a save is in the
// failed state. No output marks or recommends a Version of a Conflict
// (INV-5), and none holds a path of the device or a token.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/console"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/lock"
	"github.com/roketag33/syncsave/internal/client/netstate"
	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
)

// LockFile is the instance lock in the state folder (E02-REQ-21).
const LockFile = "syncsave.lock"

const usage = `SyncSave synchronises the in-game saves of emulators between your devices.

Usage:
  syncsave daemon [--listen 127.0.0.1:0] [--if-enrolled]
                                                serve the local API (loopback only; free port by default);
                                                --if-enrolled exits at once on a device without an account
  syncsave scan                                 find Eden, Lichii and their saves
  syncsave profile <emulator> <profile>         choose the profile of an emulator
  syncsave link <emulator> <folder>             link the root folder of an emulator
  syncsave enroll --server URL --token-file F   enrol this device (F, or - for stdin)
  syncsave sync                                 synchronise every save (push is an alias)
  syncsave finish [<emulator>]                  synchronise after an emulator closed
  syncsave status                               state of every save, without the Service
  syncsave confirm <emulator> <title-id>        send a save much smaller than before
  syncsave saves                                list the Saves on the Service
  syncsave prepare [<emulator>]                 fetch the Heads before a game (10 s at most)
  syncsave conflicts                            list the open conflicts and their Versions
  syncsave resolve --take <version>             close a conflict, keeping that Version
  syncsave resolve --later [<version|conflict>] decide later; the version on this device stays
  syncsave history <emulator> <title-id>        list the Versions the Service keeps for a save
  syncsave restore <emulator> <title-id> <version>
                                                make an older Version the Head again
  syncsave account start --server URL [--name N] [--device-type T]
                                                create an account with this device as its first one
  syncsave account join --server URL [--name N] [--device-type T]
                                                join an account: shows a code to approve on a linked device
  syncsave account web                          print a single-use link to manage your account in a browser
  syncsave account key [--server URL] [--name N] [--device-type T]
                                                give the licence key of the seller's email (read on stdin):
                                                attach it to your account, or link this device by it
  syncsave pair <code>                          approve the pairing code of a joining device
  syncsave devices                              list the devices of the account
  syncsave devices rename <device> <name>       rename a device
  syncsave devices remove <device>              remove a device; its Versions stay
  syncsave games                                list the games of the saves of this device
  syncsave games confirm <title-id> [--name N] [--game-id G] [--system S]
                                                confirm the game of a save and name it, on every device
  syncsave games ignore <title-id> [--system S] leave a game to confirm aside on this device
  syncsave games unignore <title-id> [--system S]
                                                synchronise an ignored game again
  syncsave profiles                             list the profiles of the account; * is the one of this device
  syncsave profiles add <name>                  create a profile
  syncsave profiles use <id>                    open the games of a profile on this device ("main": the first one)
  syncsave profiles rename|archive <id> <name>  name a profile, or hide it
  syncsave playthroughs                         list the playthroughs of every game; * is the one that is open
  syncsave playthroughs new|copy <emulator> <title-id> <name>
                                                start another playthrough of a game, from nothing or from the open one
  syncsave playthroughs use <emulator> <title-id> <id>
                                                open a playthrough, on every device
  syncsave playthroughs rename|archive <emulator> <title-id> <id> <name>
                                                name a playthrough, or hide it
  syncsave export --out DIR                     write the last Version of every save of the account into DIR
  syncsave storage connect --url URL --user N   keep the saves in your WebDAV storage (app password on stdin)
  syncsave storage connect --nextcloud URL      connect your Nextcloud by approving SyncSave in a browser
  syncsave storage connect --google             connect your Google Drive from your account space, in a browser
  syncsave storage status                       state of the storage of the account
  syncsave storage reconnect [--url URL --user N | --nextcloud URL | --google]
                                                test the storage again, or give a new app password on stdin
  syncsave setup [status]                       state of the setup of the desktop application
  syncsave setup consent on|off                 agree to the anonymous reports, or withdraw (off by default)
  syncsave setup storage <kind>                 test and keep the storage of the account (service)
  syncsave setup launch                         record the first launch of the application
  syncsave setup done                           end the setup of the application
  syncsave licence buy                          print a link to buy the licence or the hosted option
  syncsave update check                         check the Service for a newer signed version
  syncsave update apply                         download, verify and install it
  syncsave update keys                          print the public keys embedded in this binary
  syncsave run [--emulator ID] -- <command> [args...]
                                                fetch the saves (10 s at most), run the command as it is,
                                                send the saves when it ends; exits with its code
  syncsave console                              the screens of a handheld, with its buttons (Linux)
  syncsave console gate <emulator>              fetch the saves before a game, on the screen of a handheld;
                                                exits with 3 when the player cancels the launch (B)
  syncsave shutdown                             send the saves waiting before a handheld powers off
                                                (20 s at most; always exits with 0)
  syncsave shortcut <game-id>                   the emulator a non-Steam shortcut runs (Steam Deck),
                                                read from the shortcuts of Steam without changing them
  syncsave help                                 show this help

prepare, finish and console gate take retroarch for every core of RetroArch;
prepare and finish also take the name syncsave shortcut prints, such as
dolphin-emu for every Adapter of Dolphin.

A <version> is a Version id, or its first 8 hex characters or more, as
syncsave conflicts and syncsave history print it.

A <device> is a device id, or its first 8 characters or more, as syncsave
devices prints it. --device-type is pc, steam_deck, handheld or android.

Every command accepts --state-dir DIR (default: SYNCSAVE_STATE_DIR, then
SYNCSAVE_APP_DIR/state, then %LOCALAPPDATA%\SyncSave on Windows,
~/.local/state/syncsave elsewhere).
`

// deps is what run needs from the process. Tests inject it.
type deps struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// GOOS selects the default locations of the catalogue and of the state
	// folder.
	GOOS    string
	Context context.Context
	// HTTPClient calls the Service; nil means the client of package
	// service, which bounds the connection, the TLS handshake and the wait
	// for an answer.
	HTTPClient *http.Client
	// Clock and Processes go to the operations; nil means the monotonic
	// clock and the process list of this process.
	Clock     daemon.Clock
	Processes func() (map[string]bool, error)
	// TickEvery is the period of the Daemon loop; 0 means 5 s.
	TickEvery time.Duration
	// Executor, when set, runs the operations of the commands instead of
	// the operations of the state folder (in this process or through the
	// local API of a running Daemon). Tests inject a fake.
	Executor daemon.Executor
	// RunGate bounds the prepare of syncsave run (story 4.3); 0 means
	// daemon.DefaultGateTimeout (10 s). RunPoll is the period of its poll of
	// a launch that waits for the player; 0 means 500 ms. Tests shorten
	// them.
	RunGate time.Duration
	RunPoll time.Duration
	// Fields of story 6.2. NetworkUp reports whether the Wi-Fi is up (the
	// Daemon and syncsave shutdown); nil means the Wi-Fi of a Linux device
	// from sysfs, never up elsewhere. Display and Input show the screens of
	// the launch gate and of the shutdown hook and read the buttons; nil
	// means the framebuffer and evdev of a Linux handheld. Tests inject
	// fakes. ShutdownLimit bounds syncsave shutdown; 0 means 20 s.
	NetworkUp     func() bool
	Display       func() (console.Display, error)
	Input         func(keys map[string]uint16) (console.Input, error)
	ShutdownLimit time.Duration
	// Reexec replaces this process by the binary at path with argv (story
	// 6.4: the Daemon of a muOS package runs the update it installed);
	// nil means execve on a Unix system.
	Reexec func(path string, argv []string) error
	// Executable returns the path of the binary of this process; nil means
	// os.Executable (story 6.4: a Daemon run from syncsave.old checks no
	// update by itself).
	Executable func() (string, error)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(os.Args[1:], deps{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Getenv: os.Getenv, GOOS: runtime.GOOS, Context: ctx,
	})
	stop()
	os.Exit(code)
}

func run(args []string, d deps) int {
	if d.Stdin == nil {
		d.Stdin = strings.NewReader("")
	}
	if d.Getenv == nil {
		d.Getenv = func(string) string { return "" }
	}
	if d.Context == nil {
		d.Context = context.Background()
	}
	if len(args) == 0 {
		fmt.Fprint(d.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(d.Stdout, usage)
		return 0
	case "version", "--version":
		fmt.Fprintln(d.Stdout, buildinfo.Client(d.GOOS, runtime.GOARCH))
		return 0
	case "daemon":
		return runDaemon(args[1:], d)
	case "scan", "profile", "link", "enroll", "push", "sync", "finish", "status", "confirm", "saves",
		"prepare", "conflicts", "resolve", "history", "restore":
		return runCommand(args[0], args[1:], d)
	case "account", "pair", "devices":
		return runAccount(args[0], args[1:], d)
	case "games":
		return runGames(args[1:], d)
	case "profiles", "playthroughs":
		return runLibrary(args[0], args[1:], d)
	case "export":
		return runExport(args[1:], d)
	case "storage":
		return runStorage(args[1:], d)
	case "setup":
		return runSetup(args[1:], d)
	case "licence":
		return runLicence(args[1:], d)
	case "update":
		return runUpdate(args[1:], d)
	case "run":
		return runRun(args[1:], d)
	case "shortcut":
		return runShortcut(args[1:], d)
	case "console":
		return runConsole(args[1:], d)
	case "shutdown":
		return runShutdown(args[1:], d)
	case "install-app":
		return runInstallApp(args[1:], d)
	default:
		fmt.Fprintf(d.Stderr, "syncsave: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// runDaemon holds the state folder and serves the local API until the
// context ends.
func runDaemon(args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave daemon", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	listen := fs.String("listen", localapi.DefaultAddr, "loopback address of the local API")
	ifEnrolled := fs.Bool("if-enrolled", false, "start only if this device is linked to an account; exit 0 otherwise")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	if _, err := localapi.CheckAddr(*listen); err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 2
	}
	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	// Story 6.2, E06-REQ-39: the boot script of a handheld starts the
	// Daemon only once the device has an account. Before the pairing there
	// is nothing to send, and the first launch of the application must
	// start the measure of OKR-5 (MarkFirstLaunch). Nothing is taken: no
	// lock, no loop.
	if *ifEnrolled {
		st, err := state.Load(dir)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
			return 1
		}
		if !st.Enrolled() {
			return 0
		}
	}
	l, err := lock.Acquire(filepath.Join(dir, LockFile))
	if errors.Is(err, lock.ErrLocked) {
		fmt.Fprintf(d.Stderr, "syncsave daemon: another SyncSave daemon already uses the state folder %s\n", dir)
		return 1
	}
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	defer l.Release()

	// Logs name no path of the device and no token.
	logger := newLogger(d.Stderr).With("component", "daemon")
	// Story 6.4: an update of a muOS package cut by a power loss is
	// finished or undone before anything else runs.
	appDir := d.Getenv(EnvAppDir)
	autoUpdate := true
	if appDir != "" {
		if recoverPackage(appDir, logger) {
			// The renames of a committed update were finished: this process
			// is the old binary beside the new files; the installed binary
			// runs instead. It finds no journal, so it never comes back here.
			_ = l.Release()
			logger.Info("daemon running the installed update")
			if err := runInstalled(appDir, args, d.Reexec); err != nil {
				logger.Error("the installed update could not be run")
				return 1
			}
			return 0
		}
		if runsPreviousBinary(d.Executable) {
			autoUpdate = false
			logger.Warn("daemon running the binary of the previous version: no automatic update")
		}
	}
	var reexec atomic.Bool
	// Story 4.1: once an update is installed, the Daemon stops cleanly; the
	// local API answers the request in flight first (graceful shutdown),
	// then systemd (Restart=always) or the application starts it again.
	daemonCtx, stopDaemon := context.WithCancel(d.Context)
	defer stopDaemon()
	cfg := opsConfig(dir, d, logger)
	// Story 6.2, E06-REQ-38: the Wi-Fi coming back makes the catch-up due
	// at once; it is read from the kernel, never by probing the storage
	// (AD-17).
	cfg.NetworkUp = d.NetworkUp
	if cfg.NetworkUp == nil && d.GOOS == "linux" {
		cfg.NetworkUp = netstate.WifiUp
	}
	if cfg.NetworkUp == nil && d.GOOS == "darwin" {
		cfg.NetworkUp = netstate.Online
	}
	cfg.Restart = func() {
		logger.Info("daemon stopping to run the installed update")
		// Story 6.4: no supervisor starts the Daemon of a muOS package
		// again; it runs the installed binary itself once stopped.
		if appDir != "" {
			reexec.Store(true)
		}
		stopDaemon()
	}
	ops, err := daemon.New(cfg)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	// OKR-3: the sessions a prepare of an earlier process left open have no
	// start in this process: they are recorded interrupted, never counted
	// (AD-16). A failure is logged without its error text, which may hold a
	// personal path.
	if n, err := ops.AbandonOrphanSessions(d.Context); err != nil {
		logger.Warn("open game sessions of an earlier process could not be closed")
	} else if n > 0 {
		logger.Info("open game sessions of an earlier process recorded as interrupted", "sessions", n)
	}
	// OKR-5: the first launch on a device without an account starts the
	// measure of its first synchronisation (story 6.1).
	if err := ops.MarkFirstLaunch(d.Context); err != nil {
		logger.Warn("the first launch could not be recorded")
	}
	ln, err := localapi.Listen(*listen)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	logger.Info("daemon started", "listen", ln.Addr().String(), "version", buildinfo.Version)
	if d.Processes == nil {
		if err := procs.Yield(); err != nil {
			logger.Warn("the priority of the daemon could not be lowered")
		}
	}
	// The local API serves at once, beside the startup detection: a long
	// scan must not look like a stopped Daemon to the desktop application,
	// which waits 10 s for localapi.addr. Every operation takes the lock of
	// Ops, so a call during the scan waits for it.
	// The loop ends with daemonCtx, which an installed update cancels
	// (story 4.1).
	loopCtx, stopLoop := context.WithCancel(daemonCtx)
	var loop sync.WaitGroup
	loop.Add(1)
	go func() {
		defer loop.Done()
		// E02-REQ-01, E02-REQ-22: detect the emulators when the Daemon
		// starts, which also records how each one was found. A failure is
		// logged without its error text, which may hold a personal path.
		if res, err := ops.Scan(loopCtx); err != nil {
			logger.Warn("startup detection failed")
		} else if res.FolderAccess == "" {
			logger.Info("startup detection done", "emulators", len(res.Emulators), "saves", len(res.Saves),
				"profile_choices", len(res.ProfileChoices))
		}
		// Then the loop: a catch-up sync (E02-REQ-38), then ticks (E02-REQ-36).
		runLoop(loopCtx, ops, d.TickEvery, autoUpdate, logger)
	}()
	loop.Add(1)
	go func() {
		defer loop.Done()
		runCovers(loopCtx, ops, d.TickEvery)
	}()
	err = localapi.Serve(daemonCtx, ln, ops, dir, logger)
	stopLoop()
	loop.Wait()
	if reexec.Load() {
		// The lock is released first: the new process takes it again.
		_ = l.Release()
		logger.Info("daemon running the installed update")
		if rerr := runInstalled(appDir, args, d.Reexec); rerr != nil {
			logger.Error("the installed update could not be run")
			return 1
		}
	}
	if err != nil {
		logger.Error("daemon stopped", "error", err.Error())
		return 1
	}
	logger.Info("daemon stopped")
	return 0
}

// runLoop is the loop of the Daemon: one catch-up sync, then a tick every
// period (5 s by default) until ctx ends. Logs hold codes and counts only,
// never a path nor a token. autoUpdate false skips the automatic update of
// a muOS console (story 6.4: a Daemon run from syncsave.old).
func runLoop(ctx context.Context, ops *daemon.Ops, every time.Duration, autoUpdate bool, logger *slog.Logger) {
	tickUpdate := func() {
		if autoUpdate {
			updateTick(ctx, ops, logger)
		}
	}
	if every <= 0 {
		every = 5 * time.Second
	}
	// The catch-up is the Daemon's own: it marks no session manual (OKR-3).
	res, err := ops.CatchUp(ctx)
	var opErr *daemon.OpError
	switch {
	case errors.As(err, &opErr):
		logger.Info("catch-up sync skipped", "code", opErr.Code)
	case err != nil:
		logger.Warn("catch-up sync failed")
	default:
		counts := map[string]int{}
		for _, it := range res.Items {
			counts[it.State]++
		}
		logger.Info("catch-up sync done", "saves", len(res.Items), "failed", counts[daemon.StateFailed],
			"upload_pending", counts[daemon.StateUploadPending], "conflict", counts[daemon.StateConflict])
	}
	// E03-REQ-07: the signed catalogue at start, then when it is due.
	catalogTick(ctx, ops, logger)
	gamesTick(ctx, ops, logger)
	// Story 6.4: the automatic update of a muOS console, at start then
	// when it is due.
	tickUpdate()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := ops.Tick(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("loop turn failed")
			}
			catalogTick(ctx, ops, logger)
			gamesTick(ctx, ops, logger)
			tickUpdate()
		}
	}
}

// runCovers looks for the covers of the games, one at a time, beside the loop: a
// slow site never delays a save. Nothing leaves without the agreement of the
// player (Ops.CoversTick).
func runCovers(ctx context.Context, ops *daemon.Ops, every time.Duration) {
	if every <= 0 {
		every = 5 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			ops.CoversTick(ctx)
		}
	}
}

// catalogTick runs the catalogue check when it is due; its log names no
// path.
func catalogTick(ctx context.Context, ops *daemon.Ops, logger *slog.Logger) {
	if err := ops.CatalogTick(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("catalogue check failed")
	}
}

// opsConfig is the configuration of the operations in this process.
func opsConfig(dir string, d deps, logger *slog.Logger) daemon.Config {
	return daemon.Config{
		StateDir: dir, GOOS: d.GOOS, Getenv: d.Getenv, HTTPClient: d.HTTPClient,
		Clock: d.Clock, Processes: d.Processes, Logger: logger,
		DefaultServerURL: defaultServerURL(d.Getenv),
		// Story 6.4: the Daemon of a muOS package updates with the package.
		AppDir: d.Getenv(EnvAppDir),
	}
}

// EnvServerURL overrides the address of the Service set at build
// (buildinfo.ServiceURL): the account the desktop application creates or
// joins goes there (story 4.5; tests and development).
const EnvServerURL = "SYNCSAVE_SERVER_URL"

// defaultServerURL is the address of the Service by default: SYNCSAVE_SERVER_URL,
// else the one set at build, else none.
func defaultServerURL(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv(EnvServerURL)); v != "" {
		return v
	}
	return buildinfo.ServiceURL
}

// newLogger returns the JSON logger of the Daemon, with the keys of the
// Service logs: one object per line with ts (RFC 3339, UTC), level and msg.
// Same rule as NewLogger in internal/server/web, which the Daemon does not
// import.
func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String("ts", a.Value.Time().UTC().Format(time.RFC3339Nano))
			}
			return a
		},
	}))
}

// parse reads the flags and checks the number of positional arguments.
func parse(fs *flag.FlagSet, args []string, minArgs, maxArgs int, d deps) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if n := fs.NArg(); n < minArgs || n > maxArgs {
		fmt.Fprintf(d.Stderr, "%s: wrong number of arguments\n\n%s", fs.Name(), usage)
		return 2, false
	}
	return 0, true
}

// EnvAppDir is the application folder of a handheld package (story 6.1,
// muOS): without --state-dir nor SYNCSAVE_STATE_DIR, the state lives in
// its state subfolder, and syncsave.conf gives the address of the Service.
const EnvAppDir = "SYNCSAVE_APP_DIR"

func stateDir(flagValue string, d deps) (string, error) {
	if app := d.Getenv(EnvAppDir); flagValue == "" && d.Getenv(state.EnvStateDir) == "" && app != "" {
		dir := filepath.Join(app, "state")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create the state folder: %w", err)
		}
		// E06-REQ-04: the card of a handheld is often exFAT, where rights
		// cannot be set: the folder is restricted when it can be; a
		// failure is logged without the path.
		if err := state.Protect(dir, d.Getenv("USERPROFILE")); err != nil {
			newLogger(d.Stderr).Warn("the state folder cannot be restricted to its owner on this file system")
		}
		return dir, nil
	}
	dir, err := state.Dir(flagValue, d.GOOS, d.Getenv)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create the state folder: %w", err)
	}
	// A folder chosen by the player may be outside the user profile, where
	// it inherits wider rights: it is made readable by its owner only
	// (AD-03). The default folder is in the profile already.
	if flagValue != "" || d.Getenv(state.EnvStateDir) != "" {
		if err := state.Protect(dir, d.Getenv("USERPROFILE")); err != nil {
			return "", fmt.Errorf("restrict the state folder to its owner: %w", err)
		}
	}
	return dir, nil
}

// executor returns the operations: in this process when the lock is free,
// else through the local API of the Daemon that holds it.
func executor(dir string, d deps) (daemon.Executor, func(), error) {
	l, err := lock.Acquire(filepath.Join(dir, LockFile))
	switch {
	case err == nil:
		ops, err := daemon.New(opsConfig(dir, d, newLogger(d.Stderr).With("component", "cli")))
		if err != nil {
			_ = l.Release()
			return nil, nil, err
		}
		return ops, func() { _ = l.Release() }, nil
	case errors.Is(err, lock.ErrLocked):
		c, err := localapi.Dial(dir, nil)
		if err != nil {
			return nil, nil, err
		}
		return c, func() {}, nil
	default:
		return nil, nil, err
	}
}

func runCommand(name string, args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave "+name, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	var server, tokenFile, take string
	var later bool
	switch name {
	case "enroll":
		fs.StringVar(&server, "server", "", "address of the Service, https://… (http only towards a loopback address)")
		fs.StringVar(&tokenFile, "token-file", "", "file holding the device token, or - to read it from standard input")
	case "resolve":
		fs.StringVar(&take, "take", "", "Version to keep: its id, or its first 8 hex characters or more")
		fs.BoolVar(&later, "later", false, "decide later: the version on this device stays in place, the conflict stays open")
	}
	minArgs, maxArgs := 0, 0
	switch name {
	case "profile", "link", "confirm", "history":
		minArgs, maxArgs = 2, 2
	case "restore":
		minArgs, maxArgs = 3, 3
	case "finish", "prepare", "resolve":
		maxArgs = 1
	}
	if code, ok := parse(fs, args, minArgs, maxArgs, d); !ok {
		return code
	}
	pos := fs.Args()
	if name == "resolve" {
		switch {
		case (take != "") == later:
			fmt.Fprintf(d.Stderr, "syncsave resolve: give either --take <version> or --later\n\n%s", usage)
			return 2
		case take != "" && len(pos) > 0:
			fmt.Fprintf(d.Stderr, "syncsave resolve: --take takes one Version and no other argument\n\n%s", usage)
			return 2
		}
	}

	// Read what comes from the command line before taking the lock.
	var linkPath, token string
	switch name {
	case "enroll":
		if server == "" || tokenFile == "" {
			fmt.Fprintf(d.Stderr, "syncsave enroll: --server and --token-file are required\n")
			return 2
		}
		t, err := readToken(tokenFile, d.Stdin)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave enroll: %v\n", err)
			return 1
		}
		token = t
	case "link":
		p, err := filepath.Abs(pos[1])
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave link: %v\n", err)
			return 1
		}
		linkPath = p
	}

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", name, err)
		return 1
	}
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", name, err)
			return 1
		}
	}
	defer release()

	ctx := d.Context
	switch name {
	case "scan":
		res, err := exec.Scan(ctx)
		if err == nil && len(res.ProfileChoices) > 0 {
			res, err = chooseProfiles(ctx, exec, res, d)
		}
		if err != nil {
			return fail(d, name, err)
		}
		printScan(d.Stdout, res)
	case "profile":
		res, err := exec.SetProfile(ctx, pos[0], pos[1])
		if err != nil {
			return fail(d, name, err)
		}
		printScan(d.Stdout, res)
	case "link":
		res, err := exec.Link(ctx, pos[0], linkPath)
		if err != nil {
			return fail(d, name, err)
		}
		printScan(d.Stdout, res)
	case "enroll":
		res, err := exec.Enroll(ctx, server, token)
		if err != nil {
			return fail(d, name, err)
		}
		fmt.Fprintf(d.Stdout, "Enrolled device %q (%s) of player %s with %s.\n", res.DeviceName, res.DeviceID, res.PlayerID, res.ServerURL)
	case "push", "sync":
		res, err := exec.Sync(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		if printSync(d.Stdout, res) {
			return 1
		}
	case "finish":
		adapter := ""
		if len(pos) == 1 {
			adapter = pos[0]
		}
		res, err := exec.Finish(ctx, adapter)
		if err != nil {
			return fail(d, name, err)
		}
		if printSync(d.Stdout, res) {
			return 1
		}
	case "status":
		res, err := exec.Status(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		if printStatus(d.Stdout, res) {
			return 1
		}
	case "confirm":
		conf, err := exec.ConfirmShrink(ctx, pos[0], pos[1])
		if err != nil {
			return fail(d, name, err)
		}
		fmt.Fprintf(d.Stdout, "Confirmed Version %s of %s for %s; synchronising.\n", shortID(conf.VersionID), conf.TitleID, origin(conf.Adapter))
		res, err := exec.Sync(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		if printSync(d.Stdout, res) {
			return 1
		}
	case "saves":
		res, err := exec.Saves(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		// Without the Games of this device, the lines are the plain ones.
		games, err := exec.Games(ctx)
		if err != nil {
			games = daemon.GamesResult{}
		}
		printSavesNamed(d.Stdout, res, gameNames(games))
	case "prepare":
		adapter := ""
		if len(pos) == 1 {
			adapter = pos[0]
		}
		res, err := exec.Prepare(ctx, adapter)
		if err != nil {
			return fail(d, name, err)
		}
		// A conflict or a save not verified is no failure (exit 0).
		if printSync(d.Stdout, res) {
			return 1
		}
	case "conflicts":
		res, err := exec.Conflicts(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		printConflicts(d.Stdout, res)
	case "resolve":
		if later {
			ref := ""
			if len(pos) == 1 {
				ref = pos[0]
			}
			res, err := exec.Later(ctx, ref)
			if err != nil {
				return fail(d, name, err)
			}
			printLater(d.Stdout, res)
			return 0
		}
		res, err := exec.Resolve(ctx, take)
		if err != nil {
			return fail(d, name, err)
		}
		fmt.Fprintf(d.Stdout, "Conflict closed: kept %s for %s; the other Versions stay in the history.\n", hex8(res.Chosen), describeKey(res.Key))
		if printFollowUp(d.Stdout, res.Sync) {
			return 1
		}
	case "history":
		res, err := exec.History(ctx, pos[0], pos[1])
		if err != nil {
			return fail(d, name, err)
		}
		title := res.Key.TitleID
		if title == "" {
			title = pos[1]
		}
		printHistory(d.Stdout, res, pos[0], title)
	case "restore":
		res, err := exec.Restore(ctx, pos[0], pos[1], pos[2])
		if err != nil {
			return fail(d, name, err)
		}
		fmt.Fprintln(d.Stdout, describeRestore(res))
		if printFollowUp(d.Stdout, res.Sync) {
			return 1
		}
	}
	return 0
}

func fail(d deps, name string, err error) int {
	fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", name, err)
	return 1
}

// readToken reads the device token from a file, or from standard input
// for "-". The token never goes on the command line: it would stay in the
// shell history.
func readToken(file string, stdin io.Reader) (string, error) {
	var raw []byte
	var err error
	if file == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, 4096))
	} else {
		raw, err = os.ReadFile(file)
	}
	if err != nil {
		return "", fmt.Errorf("read the device token: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", errors.New("the device token is empty")
	}
	return token, nil
}

// chooseProfiles asks once for each set of profiles (Eden and Lichii share
// their profile ids) and stores the answer. Without an answer the saves of
// those emulators stay unbound.
func chooseProfiles(ctx context.Context, exec daemon.Executor, res daemon.ScanResult, d deps) (daemon.ScanResult, error) {
	type group struct {
		profiles []string
		choices  []daemon.ProfileChoice
	}
	var groups []*group
	byProfiles := map[string]*group{}
	for _, c := range res.ProfileChoices {
		k := strings.Join(c.Profiles, ",")
		g, ok := byProfiles[k]
		if !ok {
			g = &group{profiles: c.Profiles}
			byProfiles[k] = g
			groups = append(groups, g)
		}
		g.choices = append(g.choices, c)
	}
	in := bufio.NewReader(d.Stdin)
	for _, g := range groups {
		names := make([]string, len(g.choices))
		for i, c := range g.choices {
			names[i] = c.DisplayName
		}
		fmt.Fprintf(d.Stdout, "Several profiles found for %s:\n", strings.Join(names, ", "))
		for i, p := range g.profiles {
			fmt.Fprintf(d.Stdout, "  %d) %s\n", i+1, p)
		}
		fmt.Fprint(d.Stdout, "Profile number (empty to skip): ")
		line, _ := in.ReadString('\n')
		n, err := strconv.Atoi(strings.TrimSpace(line))
		fmt.Fprintln(d.Stdout)
		if err != nil || n < 1 || n > len(g.profiles) {
			for _, c := range g.choices {
				fmt.Fprintf(d.Stdout, "The saves of %s are not linked. Choose a profile with: syncsave profile %s <profile>\n", c.DisplayName, c.Adapter)
			}
			continue
		}
		for _, c := range g.choices {
			next, err := exec.SetProfile(ctx, c.Adapter, g.profiles[n-1])
			if err != nil {
				return res, err
			}
			res = next
		}
	}
	return res, nil
}

func describeKey(k protocol.SaveKey) string {
	if k == (protocol.SaveKey{}) {
		// The local API leaves the key out when the Adapter is no longer in
		// the catalogue.
		return "save of an emulator no longer in the catalogue"
	}
	return fmt.Sprintf("%s (%s, %s, %s)", k.TitleID, k.System, k.FormatFamily, k.Slot)
}

// shortID shortens a Version id for display.
func shortID(id string) string {
	if len(id) > len("sha256:")+12 {
		return id[:len("sha256:")+12]
	}
	return id
}

func printScan(w io.Writer, res daemon.ScanResult) {
	if res.Firmware != "" {
		fmt.Fprintf(w, "Firmware: %s\n", res.Firmware)
	}
	if res.FolderAccess == daemon.FolderAccessWaiting {
		fmt.Fprintln(w, "Your Mac waits for your answer: allow SyncSave to read your saves, then scan again.")
		return
	}
	if len(res.Emulators) == 0 {
		fmt.Fprintln(w, "No emulator found. If one is installed elsewhere: syncsave link <emulator> <folder>")
	}
	for _, e := range res.Emulators {
		profile := "no profile folder"
		switch {
		case e.Profile != "":
			profile = "profile " + e.Profile
		case len(e.Profiles) > 1:
			profile = fmt.Sprintf("%d profiles, none chosen", len(e.Profiles))
		}
		fmt.Fprintf(w, "%s: found (%s) at %s; %s\n", e.DisplayName, e.Method, e.Root, profile)
	}
	switch len(res.Saves) {
	case 0:
		fmt.Fprintln(w, "No save linked.")
	case 1:
		fmt.Fprintln(w, "1 save linked:")
	default:
		fmt.Fprintf(w, "%d saves linked:\n", len(res.Saves))
	}
	for _, s := range res.Saves {
		adapters := make([]string, len(s.Bindings))
		for i, b := range s.Bindings {
			adapters[i] = b.Adapter
		}
		fmt.Fprintf(w, "  %s: %s\n", describeKey(s.Key), strings.Join(adapters, ", "))
	}
}

// displayNames maps the adapter ids of the catalogue to their names.
var displayNames = func() map[string]string {
	names := map[string]string{}
	if c, err := adapters.Embedded(); err == nil {
		for _, a := range c.Adapters {
			names[a.ID] = a.DisplayName
		}
	}
	return names
}()

// displayName is the name of an emulator, its id when unknown.
func displayName(adapter string) string {
	if n := displayNames[adapter]; n != "" {
		return n
	}
	return adapter
}

// origin names where a Version or a Binding is: an emulator of this
// device, or another device.
func origin(adapter string) string {
	if adapter == "" {
		return "another device"
	}
	return displayName(adapter) + " on this PC"
}

// printSync prints the outcome of each Binding and reports whether one
// failed. No path of the device and no token is printed.
func printSync(w io.Writer, res daemon.SyncResult) bool {
	if len(res.Items) == 0 {
		fmt.Fprintln(w, "Nothing to synchronise: run syncsave scan first.")
		return false
	}
	counts := map[string]int{}
	sent, written, excluded, removed := 0, 0, 0, 0
	for _, it := range res.Items {
		if it.Cause == daemon.CauseSaveRemoved {
			removed++
		} else {
			counts[it.State]++
		}
		excluded += it.ExcludedFiles
		if it.Action == daemon.ActionUpload && it.State == daemon.StateUpToDate {
			sent++
		}
		if it.Written {
			written++
		}
		line := fmt.Sprintf("  %s, %s: %s", describeKey(it.Key), origin(it.Adapter), describeItem(it))
		if it.ExcludedFiles > 0 {
			line += fmt.Sprintf("; %s left out", fileCount(it.ExcludedFiles))
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "%d sent, %d written; %d up to date, %d local changes, %d behind, %d conflicts, %d waiting to be sent, %d failed.\n",
		sent, written, counts[daemon.StateUpToDate], counts[daemon.StateLocalChanges], counts[daemon.StateBehind],
		counts[daemon.StateConflict], counts[daemon.StateUploadPending], counts[daemon.StateFailed])
	if n := counts[daemon.StateUnverified]; n > 0 {
		fmt.Fprintf(w, "%d not verified: the Service could not be reached in time; they are verified at the next synchronisation.\n", n)
	}
	if removed > 0 {
		fmt.Fprintf(w, "%d deleted from this device: nothing to do, the account keeps them.\n", removed)
	}
	if excluded > 0 {
		// Counts only: the paths of the device are never printed.
		fmt.Fprintf(w, "%s left out by the deny list (keys, ROMs, BIOS, firmware, save states): they never leave this device.\n", fileCount(excluded))
	}
	return counts[daemon.StateFailed] > 0
}

// printFollowUp prints the synchronisation that followed a resolve or a
// restore, when there was one, and reports whether a Binding failed.
func printFollowUp(w io.Writer, res daemon.SyncResult) bool {
	if len(res.Items) == 0 {
		return false
	}
	return printSync(w, res)
}

// describeItem tells the player the state of a Binding after a sync.
func describeItem(it daemon.SyncItem) string {
	switch it.State {
	case daemon.StateUpToDate:
		switch {
		case it.Written:
			return "received " + shortID(it.Head) + ", up to date"
		case it.Action == daemon.ActionUpload:
			return "sent, Head " + shortID(it.Head)
		case it.Cause == daemon.CauseEmpty:
			return "up to date, nothing to send (no file passes the scope)"
		default:
			return "up to date"
		}
	case daemon.StateLocalChanges:
		if it.Cause == daemon.CauseUnstable {
			return "local changes, not sent: the save was still changing; it is sent once stable"
		}
		return "local changes, not sent yet"
	case daemon.StateBehind:
		if it.Cause == daemon.CauseSaveRemoved {
			return "deleted from this device; it stays in the account"
		}
		s := "behind"
		if it.Head != "" {
			s += " the Head " + shortID(it.Head)
		}
		switch it.Cause {
		case daemon.CauseEmulatorRunning:
			s += "; written when " + displayName(it.Adapter) + " is closed"
		case daemon.CauseFetchUnavailable:
			s += "; this Version comes from another device and cannot be downloaded yet"
		case daemon.CauseHeadUnknown:
			s += "; the Head of the Service is not known yet"
		case daemon.CauseFetchInvalid:
			s += "; the archive received was not valid, nothing was written"
		case daemon.CauseFetchFailed:
			s += "; the download failed, it is tried again"
		case daemon.CodeStorageKindUnsupported:
			s += "; the account keeps its saves in a kind of storage this version does not know: update SyncSave"
		}
		return s
	case daemon.StateUnverified:
		s := "not verified: the Service could not be reached"
		if it.Cause != "" && it.Cause != daemon.CauseOffline {
			s += " (" + it.Cause + ")"
		}
		return s
	case daemon.StateConflict:
		s := "conflict: both Versions are kept, nothing is written"
		if it.ConflictID != "" {
			s += " (conflict " + it.ConflictID + ")"
		}
		return s
	case daemon.StateUploadPending:
		s := "waiting to be sent: the Service cannot be reached"
		if it.Written {
			s = "received " + shortID(it.VersionID) + "; " + s
		}
		return s
	case daemon.StateFailed:
		s := "failed (" + it.Cause + ")"
		if it.Error != "" {
			s += ": " + it.Error
		}
		return s
	default:
		return it.State
	}
}

// printStatus prints one of the seven states of every Binding, with its
// cause, the open Conflicts and the queue; it reports whether a Binding
// failed.
func printStatus(w io.Writer, res daemon.StatusResult) bool {
	if res.FolderAccess == daemon.FolderAccessWaiting {
		fmt.Fprintln(w, "Your Mac waits for your answer: allow SyncSave to read your saves. These are the states of the last synchronisation.")
	}
	if len(res.Saves) == 0 {
		fmt.Fprintln(w, "No save linked: run syncsave scan first.")
	}
	failed := false
	for _, s := range res.Saves {
		fmt.Fprintf(w, "%s:\n", describeKey(s.Key))
		for _, b := range s.Bindings {
			line := fmt.Sprintf("  %s: %s", origin(b.Adapter), b.State)
			if b.Cause != "" {
				line += " (" + b.Cause + ")"
			}
			if b.PendingWrite != nil {
				line += fmt.Sprintf("; %s is written when %s is closed", shortID(*b.PendingWrite), displayName(b.Adapter))
			}
			if b.State == daemon.StateFailed {
				failed = true
			}
			fmt.Fprintln(w, line)
		}
		if c := s.Conflict; c != nil {
			head := "  conflict"
			if c.ConflictID != "" {
				head += " " + c.ConflictID
			}
			fmt.Fprintf(w, "%s, %d Versions kept:\n", head, len(c.Versions))
			for _, v := range c.Versions {
				fmt.Fprintf(w, "    %s from %s\n", shortID(v.VersionID), origin(v.Adapter))
			}
		}
	}
	switch res.QueueLength {
	case 0:
		fmt.Fprintln(w, "Nothing waits to be sent.")
	case 1:
		fmt.Fprintln(w, "1 Version waits to be sent.")
	default:
		fmt.Fprintf(w, "%d Versions wait to be sent.\n", res.QueueLength)
	}
	if n := len(res.UploadDelays); n > 0 {
		var parts []string
		for _, dl := range res.UploadDelays[max(0, n-5):] {
			if dl.Interrupted {
				parts = append(parts, "unknown (the daemon restarted)")
			} else {
				parts = append(parts, fmt.Sprintf("%.1f s", float64(dl.DelayMS)/1000))
			}
		}
		fmt.Fprintf(w, "Last upload delays after an emulator closed: %s.\n", strings.Join(parts, ", "))
	}
	// OKR-3: the sessions from prepare to finish, and those that needed
	// nothing from the player. A session a restart cut is counted apart,
	// out of both numbers (story 4.3, AD-16).
	counted, unattended, interrupted := 0, 0, 0
	for _, s := range res.Sessions {
		switch {
		case s.Interrupted:
			interrupted++
		case s.Unattended:
			counted++
			unattended++
		default:
			counted++
		}
	}
	fmt.Fprintf(w, "%s, %d without intervention.\n", sessionCount(counted), unattended)
	if interrupted > 0 {
		fmt.Fprintf(w, "%s interrupted by a restart of the daemon, left out of the count.\n", sessionCount(interrupted))
	}
	// E03-REQ-16, E03-REQ-17: the catalogue of Adapters in use.
	if res.Catalog.Version > 0 {
		fmt.Fprintf(w, "Catalogue version %d (%s).\n", res.Catalog.Version, res.Catalog.Origin)
		for _, e := range res.Catalog.NewEmulators {
			fmt.Fprintf(w, "New: %s is now supported.\n", e.DisplayName)
		}
	}
	// Story 7.2: the licence, when it suspends the upload or is checked.
	printLicence(w, res.Licence)
	// Story 4.1, INV-9: the last refused update, until one succeeds.
	if f := res.UpdateFailure; f != nil {
		fmt.Fprintf(w, "Last update refused (%s): the version in place is kept.\n", f.Code)
	}
	return failed
}

func versionCount(n int) string {
	if n == 1 {
		return "1 Version"
	}
	return fmt.Sprintf("%d Versions", n)
}

func sessionCount(n int) string {
	if n == 1 {
		return "1 session"
	}
	return fmt.Sprintf("%d sessions", n)
}

// hex8 is the short form of a Version id that the player types: its first
// 8 hex characters, without "sha256:".
func hex8(id string) string {
	h := strings.TrimPrefix(id, "sha256:")
	if len(h) > 8 {
		return h[:8]
	}
	return h
}

// versionOrigin names where a Version of a Conflict or of the history comes
// from: an emulator of this device that holds it, else the device that
// sent it.
func versionOrigin(v daemon.ConflictVersions) string {
	switch {
	case v.ThisDevice && v.Adapter != "":
		return origin(v.Adapter)
	case v.DeviceName != "":
		return "from " + v.DeviceName
	case v.ThisDevice:
		return "from this device"
	default:
		return "from another device"
	}
}

// sessionLength is the duration of the game session that made a Version,
// in whole minutes.
func sessionLength(ms *int64) string {
	if ms == nil {
		return "session unknown"
	}
	minutes := max(*ms, 0) / 60000
	return fmt.Sprintf("session %dh%02dm", minutes/60, minutes%60)
}

// versionLine describes a Version in one line, the same for the conflicts
// and the history: short id, origin, session, reception by the Service (at
// the clock of the Service), size. Nothing in it ranks the Version.
func versionLine(v daemon.ConflictVersions) string {
	received := "not sent yet"
	if v.ReceivedAt != nil {
		received = "received " + v.ReceivedAt.UTC().Format(time.RFC3339)
	}
	size := "size unknown"
	if v.SizeBytes != nil {
		size = fmt.Sprintf("%d bytes", *v.SizeBytes)
	}
	return strings.Join([]string{hex8(v.VersionID), versionOrigin(v), sessionLength(v.SessionDurationMS), received, size}, "  ")
}

// printConflicts prints every open Conflict with its Versions in the order
// the Daemon gives them (the order of reception at the Service, INV-5), and
// the commands to choose: none for a Conflict the Service does not know
// yet, none either when the list comes from this device because the
// Service cannot be reached (choosing needs it; postponing does not), and
// no postponing by id for a Conflict this device does not know. No Version
// is marked, preselected or recommended.
func printConflicts(w io.Writer, res daemon.ConflictsResult) {
	if res.Offline {
		fmt.Fprintln(w, "The Service cannot be reached: this list holds the conflicts this device knows.")
	}
	if len(res.Conflicts) == 0 {
		fmt.Fprintln(w, "No open conflict.")
		return
	}
	for i, c := range res.Conflicts {
		if i > 0 {
			fmt.Fprintln(w)
		}
		head := describeKey(c.Key) + ": conflict"
		if c.ConflictID != "" {
			head += " " + c.ConflictID
		} else {
			head += " found on this device, not sent yet"
		}
		head += ", " + versionCount(len(c.Versions)) + " kept"
		if c.Postponed {
			head += ", postponed"
		}
		fmt.Fprintln(w, head+":")
		for _, v := range c.Versions {
			fmt.Fprintln(w, "  "+versionLine(v))
		}
		if c.ConflictID == "" {
			// The Service does not know it yet: no Version can be chosen.
			fmt.Fprintln(w, "  It will be sent at the next synchronisation; then keep one of its Versions.")
			fmt.Fprintln(w, "  Or decide later: syncsave resolve --later")
			continue
		}
		if res.Offline {
			// Choosing needs the Service (resolve --take would refuse with
			// service_unreachable); postponing does not.
			fmt.Fprintln(w, "  Keeping one of its Versions needs the Service; run syncsave conflicts again when it is reachable.")
		} else {
			fmt.Fprintln(w, "  Keep one of them (the others stay in the history):")
			for _, v := range c.Versions {
				fmt.Fprintf(w, "    syncsave resolve --take %s\n", hex8(v.VersionID))
			}
		}
		if c.KnownHere {
			fmt.Fprintf(w, "  Or decide later: syncsave resolve --later %s\n", c.ConflictID)
		}
	}
}

// printLater prints the postponed Conflicts (INV-18).
func printLater(w io.Writer, res daemon.LaterResult) {
	if len(res.Conflicts) == 0 {
		fmt.Fprintln(w, "No open conflict to postpone.")
		return
	}
	for _, c := range res.Conflicts {
		id := c.ConflictID
		if id == "" {
			id = "found on this device"
		}
		fmt.Fprintf(w, "Postponed: conflict %s on %s.\n", id, describeKey(c.Key))
	}
	fmt.Fprintln(w, "The version on this device stays in place and the conflict stays open; choose later with syncsave conflicts.")
}

// printHistory prints the Versions the Service keeps for a Save, in the
// order the Daemon gives them (newest reception first), and the command to
// restore one.
func printHistory(w io.Writer, res daemon.HistoryResult, adapter, title string) {
	if len(res.Versions) == 0 {
		fmt.Fprintf(w, "The Service keeps no Version of %s.\n", describeKey(res.Key))
		return
	}
	fmt.Fprintf(w, "Versions of %s kept by the Service, newest first:\n", describeKey(res.Key))
	for _, v := range res.Versions {
		line := "  " + versionLine(v.ConflictVersions)
		if v.Head {
			line += " head"
		}
		if v.InOpenConflict {
			line += " in conflict"
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "To make one the Head again: syncsave restore %s %s <8 hex>\n", adapter, title)
}

// describeRestore tells the player the outcome of a restore: the Version is
// the Head again, or the Service kept it in a Conflict because the Head
// changed meanwhile, or it is the Head and a change of this device not sent
// yet is kept in a Conflict with it (INV-3).
func describeRestore(res daemon.RestoreResult) string {
	short, key := hex8(res.VersionID), describeKey(res.Key)
	if res.Head != res.VersionID {
		return fmt.Sprintf("Version %s of %s is kept in a conflict by the Service: the Head changed meanwhile. See syncsave conflicts.", short, key)
	}
	for _, it := range res.Sync.Items {
		if it.Key == res.Key && it.State == daemon.StateConflict {
			return fmt.Sprintf("Version %s is the Head again for %s; a change of this device not sent yet is kept in a conflict with it. See syncsave conflicts.", short, key)
		}
	}
	return fmt.Sprintf("Version %s is the Head again for %s.", short, key)
}

func fileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

func printSaves(w io.Writer, res protocol.SavesResponse) {
	if len(res.Saves) == 0 {
		fmt.Fprintln(w, "No Save on the Service yet.")
		return
	}
	for _, s := range res.Saves {
		head := "none"
		if s.Head != nil {
			head = *s.Head
		}
		fmt.Fprintf(w, "%s: Head %s\n", describeKey(s.Key), head)
		for _, c := range s.OpenConflicts {
			fmt.Fprintf(w, "  open conflict %s, %d Versions:\n", c.ConflictID, len(c.Versions))
			for _, v := range c.Versions {
				fmt.Fprintf(w, "    %s from device %s, received %s\n", v.VersionID, v.DeviceID, v.ReceivedAt.UTC().Format("2006-01-02 15:04:05Z"))
			}
		}
	}
}
