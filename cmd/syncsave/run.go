package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/lock"
)

// syncsave run (story 4.3, AD-17): the gate before a game for any launcher
// (a shortcut, Steam in desktop mode, ES-DE). It fetches the Heads of the
// emulator of the command, under the gate of 10 s (E04-REQ-99), waits for
// the choice of the player when a Conflict is open and the desktop
// application can show it (E04-REQ-103), runs the command as it is, then
// sends the saves that changed (E04-REQ-101) and exits with the code of
// the command (E04-REQ-102).
//
// The command is never held back by SyncSave: an error (not enrolled, no
// Daemon, a gate passed) prints a warning on stderr and the command starts
// with the save of this Device (INV-9, INV-18).

const (
	// defaultRunPoll is the period of the poll of a launch that waits.
	defaultRunPoll = 500 * time.Millisecond
	// runFinishTimeout bounds the upload after the command; a Ctrl+C given
	// to the game does not cancel it.
	runFinishTimeout = 5 * time.Minute
	// runReleaseTimeout bounds the release of a launch after a Ctrl+C.
	runReleaseTimeout = 5 * time.Second
	// exitInterrupted is the exit code of a run stopped by Ctrl+C before
	// the command started.
	exitInterrupted = 130
	// exitCannotStart is the exit code when the command cannot start.
	exitCannotStart = 127
	// runWaitCap bounds the wait for a choice on this side, above the bound
	// of the Daemon (LaunchDecisionTimeout) and the presence of the
	// application.
	runWaitCap = daemon.LaunchDecisionTimeout + daemon.AppPresence
)

// warnUnverified is the warning of a gate passed or of a Daemon out of
// reach (INV-9).
const warnUnverified = "saves not verified; the game starts with the save of this device"

func runRun(args []string, d deps) int {
	sep := slices.Index(args, "--")
	if sep < 0 || sep == len(args)-1 {
		fmt.Fprintf(d.Stderr, "syncsave run: give the command after --, as in: syncsave run -- <command> [args...]\n\n%s", usage)
		return 2
	}
	fs := flag.NewFlagSet("syncsave run", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	emulator := fs.String("emulator", "", "emulator of the command, as an adapter id (eden); by default the one whose executable the command names")
	if code, ok := parse(fs, args[:sep], 0, 0, d); !ok {
		return code
	}
	r := &runner{d: d, gate: d.RunGate, poll: d.RunPoll, epoch: time.Now()}
	if r.gate <= 0 {
		r.gate = daemon.DefaultGateTimeout
	}
	if r.poll <= 0 {
		r.poll = defaultRunPoll
	}
	if dir, err := stateDir(*stateFlag, d); err != nil {
		r.warnf("%v", err)
	} else {
		r.dir = dir
	}
	return r.run(strings.TrimSpace(*emulator), args[sep+1:])
}

// runner is one syncsave run.
type runner struct {
	d          deps
	dir        string
	gate, poll time.Duration
	// ops is the operations of this process, kept from the prepare to the
	// finish (sessions and upload delays live in its memory); lock is held
	// while ops runs, never while the command runs.
	ops  *daemon.Ops
	lock *lock.Lock
	// epoch is the start of the run, for now without the clock of a test.
	epoch time.Time
}

func (r *runner) warnf(format string, args ...any) {
	fmt.Fprintf(r.d.Stderr, "syncsave run: "+format+"\n", args...)
}

// run is the whole of syncsave run: prepare, wait, command, finish.
func (r *runner) run(emulator string, command []string) int {
	adapter := emulator
	if ex, err := r.open(); err != nil {
		r.warnf("%s (%v)", warnUnverified, err)
	} else {
		var stop bool
		var code int
		adapter, code, stop = r.prepare(ex, emulator, command[0])
		if stop {
			r.close()
			return code
		}
	}
	// A Daemon may start while the game runs: the state folder is free.
	r.close()
	code, started := r.start(command)
	if !started {
		return code
	}
	r.finish(adapter)
	return code
}

// open returns the operations: injected by a test, in this process when the
// lock is free (the same Ops before and after the command), else through
// the local API of the Daemon that holds the state folder (AD-03).
func (r *runner) open() (daemon.Executor, error) {
	if r.d.Executor != nil {
		return r.d.Executor, nil
	}
	if r.dir == "" {
		return nil, errors.New("no state folder")
	}
	l, err := lock.Acquire(filepath.Join(r.dir, LockFile))
	switch {
	case err == nil:
		if r.ops == nil {
			cfg := opsConfig(r.dir, r.d, newLogger(r.d.Stderr).With("component", "cli"))
			cfg.GateTimeout = r.gate
			ops, err := daemon.New(cfg)
			if err != nil {
				_ = l.Release()
				return nil, err
			}
			r.ops = ops
		}
		r.lock = l
		return r.ops, nil
	case errors.Is(err, lock.ErrLocked):
		c, err := localapi.Dial(r.dir, nil)
		if err != nil {
			return nil, err
		}
		return c, nil
	default:
		return nil, err
	}
}

// close releases the lock of the state folder, if this process holds it.
func (r *runner) close() {
	if r.lock != nil {
		_ = r.lock.Release()
		r.lock = nil
	}
}

// prepare runs the launch under the gate and waits for the choice of the
// player when the launch waits (E04-REQ-99, E04-REQ-100, E04-REQ-103 to
// E04-REQ-105). It returns the emulator to finish, and stop with the exit
// code when the player stopped the run (Ctrl+C) before the command.
func (r *runner) prepare(ex daemon.Executor, emulator, program string) (adapter string, code int, stop bool) {
	ctx := r.d.Context
	// The operations apply the gate to their calls to the Service and then
	// answer with the saves unverified (INV-9). The same limit bounds the
	// wait for the answer: the command never waits more than the gate
	// (E04-REQ-99, AD-17), even for a busy Daemon.
	gctx, cancel := context.WithTimeout(ctx, r.gate)
	defer cancel()
	adapter = emulator
	le, ok := ex.(daemon.LaunchExecutor)
	var res daemon.LaunchResult
	var err error
	if ok {
		res, err = le.Launch(gctx, daemon.LaunchRequest{Adapter: emulator, Executable: baseName(program, r.d.GOOS)})
		var oe *daemon.OpError
		if errors.As(err, &oe) && oe.Code == localapi.CodeNotFound {
			// A Daemon older than story 4.3: a prepare, without any wait.
			ok = false
		}
	}
	if !ok {
		le = nil
		var sr daemon.SyncResult
		sr, err = ex.Prepare(gctx, emulator)
		res = daemon.LaunchResult{Adapter: emulator, Sync: sr}
	}
	if ctx.Err() != nil {
		if le != nil && err == nil && res.LaunchID != "" {
			// The answer came with the Ctrl+C: the application must not keep
			// a dialog for a game that will not start.
			r.release(le, res.LaunchID)
		}
		return adapter, exitInterrupted, true
	}
	if err != nil {
		reason := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			reason = fmt.Sprintf("no answer within %v", r.gate)
		}
		r.warnf("%s (%s)", warnUnverified, reason)
		return adapter, 0, false
	}
	adapter = res.Adapter
	printSync(r.d.Stderr, res.Sync)
	if slices.ContainsFunc(res.Sync.Items, func(it daemon.SyncItem) bool { return it.State == daemon.StateUnverified }) {
		r.warnf("%s", warnUnverified)
	}
	if !res.Waiting || res.LaunchID == "" || le == nil {
		if n := len(res.Conflicts); n > 0 {
			r.warnf("%s of this game %s two versions; the game starts with the save of this device and the conflict stays open: choose later in SyncSave or with syncsave conflicts",
				saveCount(n), haveVerb(n))
		}
		return adapter, 0, false
	}
	r.warnf("this game has two versions of a save; choose one in the SyncSave window (Later plays with the save of this device)")
	// The Daemon ends the wait by itself (LaunchDecisionTimeout, or the
	// application gone); this bound, on the monotonic clock (INV-16), keeps
	// the game from waiting for ever on a Daemon that would not.
	waitStart := r.now()
	for {
		if err := r.sleep(ctx, r.poll); err != nil {
			r.release(le, res.LaunchID)
			return adapter, exitInterrupted, true
		}
		if r.now()-waitStart > runWaitCap {
			r.warnf("no choice was made in time; the game starts with the save of this device and the conflict stays open")
			r.release(le, res.LaunchID)
			return adapter, 0, false
		}
		st, err := r.launchState(ctx, le, res.LaunchID)
		switch {
		case ctx.Err() != nil:
			r.release(le, res.LaunchID)
			return adapter, exitInterrupted, true
		case err != nil:
			// No release: a Daemon that does not answer would hold the game
			// back again; it drops the launch by itself.
			r.warnf("SyncSave stopped answering; the game starts with the save of this device (%v)", err)
			return adapter, 0, false
		case !st.Waiting:
			return adapter, 0, false
		}
	}
}

// launchState reads the state of a launch, bounded by the gate: a Daemon
// that stops answering never holds the game back (story 4.3).
func (r *runner) launchState(ctx context.Context, le daemon.LaunchExecutor, id string) (daemon.LaunchState, error) {
	sctx, cancel := context.WithTimeout(ctx, r.gate)
	defer cancel()
	st, err := le.LaunchState(sctx, id)
	if err != nil && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("no answer within %v", r.gate)
	}
	return st, err
}

// now is the monotonic time of this run (INV-16): the clock of the tests
// when they give one, else the time since the run started.
func (r *runner) now() time.Duration {
	if r.d.Clock != nil {
		return r.d.Clock.Now()
	}
	return time.Since(r.epoch)
}

// release ends the wait of a launch after a Ctrl+C, or once this side
// stopped waiting, so that the application does not keep its dialog for a
// game that will not start, or that started already.
func (r *runner) release(le daemon.LaunchExecutor, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.d.Context), runReleaseTimeout)
	defer cancel()
	_, _ = le.ReleaseLaunch(ctx, id)
}

// sleep waits d on the monotonic clock (INV-16): the clock of the tests
// when they give one, else a timer of the process.
func (r *runner) sleep(ctx context.Context, d time.Duration) error {
	if r.d.Clock != nil {
		return r.d.Clock.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// start runs the command with its arguments as they are, without a shell
// (exec.Command), on the standard streams of syncsave, and waits for it.
// It is not tied to the context: a Ctrl+C reaches the game, which decides.
// started is false when the command could not start (no finish then).
func (r *runner) start(command []string) (code int, started bool) {
	cmd := exec.Command(command[0], command[1:]...)
	// A command named from the current folder (a shortcut whose "Start in"
	// is the folder of the emulator) starts as it would without syncsave
	// run: the launcher chose it, not a PATH lookup.
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Err = nil
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = r.d.Stdin, r.d.Stdout, r.d.Stderr
	if err := cmd.Start(); err != nil {
		r.warnf("cannot start the command: %v", err)
		return exitCannotStart, false
	}
	err := cmd.Wait()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, true
	case errors.As(err, &ee):
		if c := ee.ExitCode(); c >= 0 {
			return c, true
		}
		return 1, true // killed by a signal
	default:
		r.warnf("the command ended with an error: %v", err)
		return 1, true
	}
}

// finish sends the saves of the emulator after the command (E04-REQ-101),
// under its own time limit: a Ctrl+C given to the game does not stop it.
// An error is a warning; the exit code stays the one of the command.
func (r *runner) finish(adapter string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.d.Context), runFinishTimeout)
	defer cancel()
	ex, err := r.open()
	if err != nil {
		r.warnf("the saves of this game were not sent (%v); they are sent at the next synchronisation", err)
		return
	}
	defer r.close()
	res, err := ex.Finish(ctx, adapter)
	if err != nil {
		r.warnf("the saves of this game were not sent (%v); they are sent at the next synchronisation", err)
		return
	}
	printSync(r.d.Stderr, res)
}

// baseName is the last element of the path of the command: after the last
// "/", or "/" and "\" for Windows. It follows the system of the device
// (GOOS), not the one of the build.
func baseName(p, goos string) string {
	seps := "/"
	if goos == "windows" {
		seps = `/\`
	}
	if i := strings.LastIndexAny(p, seps); i >= 0 {
		return p[i+1:]
	}
	return p
}

func saveCount(n int) string {
	if n == 1 {
		return "1 save"
	}
	return fmt.Sprintf("%d saves", n)
}

func haveVerb(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}
