// Command syncsave is the SyncSave Daemon and its command line.
//
//	syncsave daemon [--listen 127.0.0.1:0]       serve the local API
//	syncsave scan                                find Eden, Lichii and their saves
//	syncsave profile <emulator> <profile>        choose the profile of an emulator
//	syncsave link <emulator> <folder>            link the root folder of an emulator
//	syncsave enroll --server URL --token-file F  enrol this device (F or - for stdin)
//	syncsave push                                send the saves that changed
//	syncsave saves                               list the Saves on the Service
//
// Every command takes --state-dir (default: SYNCSAVE_STATE_DIR, then
// %LOCALAPPDATA%\SyncSave on Windows, $XDG_STATE_HOME/syncsave or
// ~/.local/state/syncsave elsewhere). While a Daemon holds the state folder,
// the commands go through its local API; otherwise they take the lock and
// run in this process (E02-REQ-20).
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
	"syscall"
	"time"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/lock"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// LockFile is the instance lock in the state folder (E02-REQ-21).
const LockFile = "syncsave.lock"

const usage = `SyncSave synchronises the in-game saves of emulators between your devices.

Usage:
  syncsave daemon [--listen 127.0.0.1:0]        serve the local API (loopback only; free port by default)
  syncsave scan                                 find Eden, Lichii and their saves
  syncsave profile <emulator> <profile>         choose the profile of an emulator
  syncsave link <emulator> <folder>             link the root folder of an emulator
  syncsave enroll --server URL --token-file F   enrol this device (F, or - for stdin)
  syncsave push                                 send the saves that changed
  syncsave saves                                list the Saves on the Service
  syncsave help                                 show this help

Every command accepts --state-dir DIR (default: SYNCSAVE_STATE_DIR, then
%LOCALAPPDATA%\SyncSave on Windows, ~/.local/state/syncsave elsewhere).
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
	// HTTPClient calls the Service; nil means http.DefaultClient.
	HTTPClient *http.Client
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
	case "scan", "profile", "link", "enroll", "push", "saves":
		return runCommand(args[0], args[1:], d)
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

	ops, err := daemon.New(daemon.Config{StateDir: dir, GOOS: d.GOOS, Getenv: d.Getenv, HTTPClient: d.HTTPClient})
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	ln, err := localapi.Listen(*listen)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave daemon: %v\n", err)
		return 1
	}
	// Logs name no path of the device and no token.
	logger := newLogger(d.Stderr).With("component", "daemon")
	logger.Info("daemon started", "listen", ln.Addr().String(), "version", buildinfo.Version)
	// E02-REQ-01, E02-REQ-22: detect the emulators when the Daemon starts,
	// which also records how each one was found. A failure is logged without
	// its error text, which may hold a personal path.
	if res, err := ops.Scan(d.Context); err != nil {
		logger.Warn("startup detection failed")
	} else {
		logger.Info("startup detection done", "emulators", len(res.Emulators), "saves", len(res.Saves),
			"profile_choices", len(res.ProfileChoices))
	}
	if err := localapi.Serve(d.Context, ln, ops, dir, logger); err != nil {
		logger.Error("daemon stopped", "error", err.Error())
		return 1
	}
	logger.Info("daemon stopped")
	return 0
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

func stateDir(flagValue string, d deps) (string, error) {
	dir, err := state.Dir(flagValue, d.GOOS, d.Getenv)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create the state folder: %w", err)
	}
	return dir, nil
}

// executor returns the operations: in this process when the lock is free,
// else through the local API of the Daemon that holds it.
func executor(dir string, d deps) (daemon.Executor, func(), error) {
	l, err := lock.Acquire(filepath.Join(dir, LockFile))
	switch {
	case err == nil:
		ops, err := daemon.New(daemon.Config{StateDir: dir, GOOS: d.GOOS, Getenv: d.Getenv, HTTPClient: d.HTTPClient})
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
	var server, tokenFile string
	if name == "enroll" {
		fs.StringVar(&server, "server", "", "address of the Service, https://… (http only towards a loopback address)")
		fs.StringVar(&tokenFile, "token-file", "", "file holding the device token, or - to read it from standard input")
	}
	nargs := 0
	if name == "profile" || name == "link" {
		nargs = 2
	}
	if code, ok := parse(fs, args, nargs, nargs, d); !ok {
		return code
	}
	pos := fs.Args()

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
	exec, release, err := executor(dir, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", name, err)
		return 1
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
	case "push":
		res, err := exec.Push(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		if printPush(d.Stdout, res) {
			return 1
		}
	case "saves":
		res, err := exec.Saves(ctx)
		if err != nil {
			return fail(d, name, err)
		}
		printSaves(d.Stdout, res)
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

// printPush prints the outcome of each Binding and reports whether one
// failed.
func printPush(w io.Writer, res daemon.PushResult) bool {
	if len(res.Items) == 0 {
		fmt.Fprintln(w, "Nothing to push: run syncsave scan first.")
		return false
	}
	counts := map[string]int{}
	excluded := 0
	for _, it := range res.Items {
		counts[it.Status]++
		excluded += it.ExcludedFiles
		line := fmt.Sprintf("  %s, %s: ", describeKey(it.Key), it.Adapter)
		switch it.Status {
		case daemon.StatusPushed:
			line += "pushed, Head " + shortID(it.Head)
		case daemon.StatusUpToDate:
			line += "up to date"
		case daemon.StatusEmpty:
			line += "nothing to send (no file passes the scope)"
		case daemon.StatusAbsent:
			line += "save folder not found"
		case daemon.StatusConflict:
			line += fmt.Sprintf("conflict: the Head moved to %s; both Versions are kept (conflict %s)", shortID(it.Head), it.ConflictID)
		default:
			line += "failed: " + it.Error
		}
		if it.ExcludedFiles > 0 {
			line += fmt.Sprintf("; %s left out", fileCount(it.ExcludedFiles))
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "%d pushed, %d up to date, %d conflicts, %d failed.\n",
		counts[daemon.StatusPushed], counts[daemon.StatusUpToDate], counts[daemon.StatusConflict], counts[daemon.StatusFailed])
	if excluded > 0 {
		// Counts only: the paths of the device are never printed.
		fmt.Fprintf(w, "%s left out by the deny list (keys, ROMs, BIOS, firmware, save states): they never leave this device.\n", fileCount(excluded))
	}
	return counts[daemon.StatusFailed] > 0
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
