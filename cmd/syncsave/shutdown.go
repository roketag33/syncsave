package main

import (
	"context"
	"flag"
	"log/slog"
	"time"

	"github.com/roketag33/syncsave/internal/client/console"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/netstate"
)

const (
	// shutdownLimit bounds syncsave shutdown: the power-off is never held
	// longer (E06-REQ-36). [HYPOTHÈSE : 20 s]
	shutdownLimit = 20 * time.Second
	// shutdownGrace is the end of that time left to a synchronisation
	// that was told to stop, to save its state (always atomically).
	shutdownGrace = 2 * time.Second
	// shutdownOfflineFor is how long the offline message stays
	// (E06-REQ-37). [HYPOTHÈSE : 1 s]
	shutdownOfflineFor = time.Second
	// shutdownLockWait bounds the wait for a lock held by another process
	// without a Daemon.
	shutdownLockWait = 2 * time.Second
)

// runShutdown is syncsave shutdown, run by the shutdown hook of a handheld
// before the power goes off (story 6.2, ECR-45). With nothing to send it
// shows nothing; without network it shows the offline message for 1 s;
// otherwise it shows the message of the upload and synchronises, through
// the Daemon when one runs. It never takes more than 20 s on its clock: the
// synchronisation is told to stop 2 s before, and a watchdog returns at
// 20 s even if it does not (E06-REQ-36). What is not sent stays in the
// queue of state.json, which is always written atomically. It always exits
// with 0: the power-off goes on.
func runShutdown(args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave shutdown", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	logger := newLogger(d.Stderr).With("component", "shutdown")
	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		logger.Warn("the state folder cannot be opened")
		return 0
	}
	limit := d.ShutdownLimit
	if limit <= 0 {
		limit = shutdownLimit
	}
	clock := consoleClock(d)
	ctx, cancel := context.WithCancel(d.Context)
	defer cancel()
	work := make(chan struct{})
	go func() {
		defer close(work)
		shutdownWork(ctx, dir, d, clock, logger)
	}()
	// The watchdog on the injected clock: stop the work 2 s before the
	// limit, then return at the limit whatever it does.
	timer := func(dl time.Duration) <-chan struct{} {
		ch := make(chan struct{})
		go func() {
			_ = clock.Sleep(ctx, dl)
			close(ch)
		}()
		return ch
	}
	select {
	case <-work:
		return 0
	case <-timer(max(limit-shutdownGrace, 0)):
	}
	logger.Info("the upload at shutdown took too long; the saves wait for the next start")
	// The context of the watchdog itself must keep running: a second one.
	hardCtx, hardCancel := context.WithCancel(d.Context)
	defer hardCancel()
	cancel()
	hard := make(chan struct{})
	go func() {
		_ = clock.Sleep(hardCtx, min(shutdownGrace, limit))
		close(hard)
	}()
	select {
	case <-work:
	case <-hard:
		logger.Warn("the upload at shutdown did not stop in time; the power-off goes on")
	}
	return 0
}

// shutdownWork is the work of syncsave shutdown, under the watchdog.
func shutdownWork(ctx context.Context, dir string, d deps, clock console.Clock, logger *slog.Logger) {
	exec, release := d.Executor, func() {}
	if exec == nil {
		var err error
		exec, release, err = waitExecutor(ctx, dir, d, clock, shutdownLockWait)
		if err != nil {
			logger.Warn("the saves waiting cannot be sent at shutdown")
			return
		}
	}
	defer release()
	st, err := exec.Status(ctx)
	if err != nil {
		logger.Warn("the state cannot be read at shutdown")
		return
	}
	if st.QueueLength == 0 {
		return
	}
	cfg, _ := consoleConfig(d)
	// Story 6.3: the language and the layout chosen in ECR-46 (E06-REQ-56).
	cfg, _ = consoleSettings(cfg, dir, d)
	var scr *screen
	if d.GOOS == "linux" || d.Display != nil {
		scr = newScreen(d, cfg)
		defer scr.close()
	}
	show := func(m console.Model) {
		if scr != nil {
			scr.show(m)
		}
	}
	if !shutdownNetworkUp(d) {
		// E06-REQ-37: no call to the Service; the queue waits for the next
		// start with Wi-Fi (E06-REQ-39).
		show(console.Model{Screen: console.ScreenShutdown, ShutdownOffline: true, Pending: st.QueueLength})
		logger.Info("no network at shutdown; the saves wait", "queue", st.QueueLength)
		_ = clock.Sleep(ctx, shutdownOfflineFor)
		return
	}
	// E06-REQ-35: the message of the upload, then the synchronisation.
	show(console.Model{Screen: console.ScreenShutdown, Pending: st.QueueLength})
	res, err := exec.Sync(ctx)
	if err != nil {
		logger.Warn("the upload at shutdown did not end")
		return
	}
	left := 0
	for _, it := range res.Items {
		if it.State == daemon.StateUploadPending || it.State == daemon.StateLocalChanges {
			left++
		}
	}
	logger.Info("upload at shutdown done", "saves", len(res.Items), "waiting", left)
}

// shutdownNetworkUp reports whether the network is up: the injected
// reading, the Wi-Fi of a Linux handheld, or up elsewhere (unknown: the
// synchronisation then finds out by itself).
func shutdownNetworkUp(d deps) bool {
	switch {
	case d.NetworkUp != nil:
		return d.NetworkUp()
	case d.GOOS == "linux":
		return netstate.WifiUp()
	}
	return true
}
