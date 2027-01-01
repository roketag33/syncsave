// Package macapp replaces the application of macOS, with the Daemon it holds,
// by a newer version (kind desktop, target darwin-universal). The verified
// disk image gives the new application, which is copied beside the one in
// place, checked, and takes its place in one rename. The version in place
// comes back when the new one does not start.
//
// The Daemon prepares the new application (Stage), then starts a copy of itself
// outside the application (Install.Run, command install-app), since the
// application and the Daemon stop meanwhile. Neither the saves nor the state
// of the Daemon are touched (INV-3).
package macapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Name is the name of the application, in the disk image and once
	// installed.
	Name = "SyncSave.app"
	// shell and daemon are its two programs, in Contents/MacOS.
	shell  = "syncsave-desktop"
	daemon = "syncsave"
	inside = "Contents/MacOS"
	// The new application waits, and the one before it is kept, beside the one
	// in place: a rename never crosses a disk. Finder does not show them.
	nextName     = ".SyncSave-next.app"
	previousName = ".SyncSave-previous.app"
	// WorkDir, in the state folder, holds the copy of the Daemon that installs
	// and what it says.
	WorkDir    = "app-update"
	failedName = "failed.json"
)

// Bundle returns the application that holds the executable exe, "" when none
// does.
func Bundle(exe string) string {
	app, found := strings.CutSuffix(path.Dir(filepath.ToSlash(exe)), "/"+inside)
	if !found || !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

// Placed reports whether the application is in the Applications folder of the
// Mac or of the player. Elsewhere it may be in the disk image, among the
// downloads, or in the temporary copy from which macOS runs them (App
// Translocation): it neither starts with the session nor updates there.
func Placed(app, home string) bool {
	return strings.HasPrefix(app, "/Applications/") || home != "" && strings.HasPrefix(app, home+"/Applications/")
}

// run runs a tool of macOS and tells what it said when it fails, without the
// paths it may hold.
func run(ctx context.Context, tool string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, tool, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("%s ended with the code %d", filepath.Base(tool), ee.ExitCode())
		}
		return "", fmt.Errorf("%s cannot be run", filepath.Base(tool))
	}
	return string(out), nil
}

// Stage copies the application of the disk image beside app and checks it: its
// signature holds, and its Daemon runs on this Mac and is version. It returns
// the new application; what an earlier update left there goes.
func Stage(ctx context.Context, image, app, version string) (next string, err error) {
	dir := filepath.Dir(app)
	next = filepath.Join(dir, nextName)
	for _, left := range []string{next, filepath.Join(dir, previousName)} {
		if err := os.RemoveAll(left); err != nil {
			return "", errors.New("what an earlier update left cannot be removed")
		}
	}
	mount, err := os.MkdirTemp("", "syncsave-update-")
	if err != nil {
		return "", errors.New("no temporary folder for the disk image")
	}
	defer os.Remove(mount)
	if _, err := run(ctx, "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-readonly", "-mountpoint", mount, image); err != nil {
		return "", err
	}
	defer func() {
		// Even when ctx ended.
		if _, err := run(context.Background(), "/usr/bin/hdiutil", "detach", mount); err != nil {
			_, _ = run(context.Background(), "/usr/bin/hdiutil", "detach", "-force", mount)
		}
	}()
	defer func() {
		if err != nil {
			_ = os.RemoveAll(next)
		}
	}()
	if _, err := run(ctx, "/usr/bin/ditto", filepath.Join(mount, Name), next); err != nil {
		return "", err
	}
	if _, err := run(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", next); err != nil {
		return "", err
	}
	says, err := run(ctx, filepath.Join(next, filepath.FromSlash(inside), daemon), "version")
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(says, "syncsave/"+version+" ") {
		return "", errors.New("the application of the disk image is of another version")
	}
	return next, nil
}

// Install is the replacement of the application, run outside of it.
type Install struct {
	// App is the application in place, Next the new one.
	App, Next string
	// Version is the version of the new one.
	Version  string
	StateDir string
	// Background: no window showed, none comes back.
	Background bool
	Logger     *slog.Logger

	// Under lists the processes of an application, as pid and executable name.
	Under func(app string) (map[int]string, error)
	// Signal sends the end to a process: softly, or not (hard).
	Signal func(pid int, hard bool) error
	// Open starts the application.
	Open func(app string, background bool) error
	// Serves reports whether a Daemon answers. It asks nothing that waits for a
	// synchronisation: the first one may itself wait for the player to answer
	// macOS, which asks again after an update whether it may read a folder.
	Serves func(ctx context.Context) bool
	// Swap exchanges two folders at once.
	Swap func(a, b string) error
	// StartWithin bounds the start of the new version (90 s); Every is the
	// pause between two looks (500 ms).
	StartWithin, Every time.Duration
}

// stopWithin is the time the application and its Daemon have to end: a
// synchronisation that is told to stop saves its state.
const stopWithin = 20 * time.Second

// Run stops the application, puts the new one in its place and starts it. When
// the new one does not start with its Daemon in time, the one before comes
// back, and the state folder keeps the version that failed. The error is nil
// only when the new version runs.
func (i Install) Run(ctx context.Context) error {
	if i.StartWithin <= 0 {
		i.StartWithin = 90 * time.Second
	}
	if i.Every <= 0 {
		i.Every = 500 * time.Millisecond
	}
	if err := i.stop(ctx); err != nil {
		// Nothing moved: the application in place goes on.
		_ = os.RemoveAll(i.Next)
		i.open()
		return i.failed(err)
	}
	if err := i.exchange(i.Next); err != nil {
		_ = os.RemoveAll(i.Next)
		i.open()
		return i.failed(err)
	}
	// From here on, Next holds the version before.
	previous := filepath.Join(filepath.Dir(i.App), previousName)
	if err := os.Rename(i.Next, previous); err != nil {
		previous = i.Next
	}
	i.open()
	if err := i.started(ctx); err != nil {
		i.Logger.Warn("the new version does not start: the one before comes back", "version", i.Version)
		if serr := i.stop(ctx); serr != nil {
			i.Logger.Warn("the new version cannot be stopped")
		}
		if xerr := i.exchange(previous); xerr != nil {
			return i.failed(errors.Join(err, xerr))
		}
		_ = os.RemoveAll(previous)
		i.open()
		return i.failed(err)
	}
	_ = os.RemoveAll(previous)
	_ = os.Remove(filepath.Join(i.StateDir, WorkDir, failedName))
	i.Logger.Info("the new version runs", "version", i.Version)
	return nil
}

func (i Install) open() {
	for try := 0; try < 3; try++ {
		// macOS may still believe the application it just stopped is there.
		if err := i.Open(i.App, i.Background); err == nil {
			return
		}
		time.Sleep(2 * i.Every)
	}
	i.Logger.Warn("the application cannot be started")
}

// stop ends the processes of the application: the shell first, which would
// start its Daemon again.
func (i Install) stop(ctx context.Context) error {
	for _, hard := range []bool{false, true} {
		deadline := time.Now().Add(stopWithin)
		told := map[int]bool{}
		for {
			running, err := i.Under(i.App)
			if err != nil {
				return err
			}
			if len(running) == 0 {
				return nil
			}
			shells := false
			for _, name := range running {
				shells = shells || name == shell
			}
			for pid, name := range running {
				if !told[pid] && (name == shell || !shells) {
					told[pid] = i.Signal(pid, hard) == nil
				}
			}
			if time.Now().After(deadline) {
				break
			}
			if err := pause(ctx, i.Every); err != nil {
				return err
			}
		}
	}
	return errors.New("the application does not stop")
}

// exchange puts the application other in place, and the one in place in other.
func (i Install) exchange(other string) error {
	err := i.Swap(other, i.App)
	if err == nil {
		return nil
	}
	// A disk that cannot exchange two folders: two renames, the first undone
	// when the second fails.
	aside := filepath.Join(filepath.Dir(i.App), ".SyncSave-aside.app")
	_ = os.RemoveAll(aside)
	if err := os.Rename(i.App, aside); err != nil {
		return errors.New("the application in place cannot be moved")
	}
	if err := os.Rename(other, i.App); err != nil {
		if berr := os.Rename(aside, i.App); berr != nil {
			return errors.New("the new application cannot take its place, and the one before cannot go back")
		}
		return errors.New("the new application cannot take its place")
	}
	return os.Rename(aside, other)
}

// started waits for the new application: its shell and its Daemon run, the
// Daemon answers, and so a few looks later.
func (i Install) started(ctx context.Context) error {
	deadline := time.Now().Add(i.StartWithin)
	for seen := 0; seen < 4; {
		if time.Now().After(deadline) {
			return errors.New("the new version did not start in time")
		}
		if err := pause(ctx, i.Every); err != nil {
			return err
		}
		running, err := i.Under(i.App)
		up := map[string]bool{}
		for _, name := range running {
			up[name] = true
		}
		if err == nil && up[shell] && up[daemon] && i.Serves(ctx) {
			seen++
		} else {
			seen = 0
		}
	}
	return nil
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type failure struct {
	Version string `json:"version"`
}

// failed notes the version that could not be installed: it is not tried again
// by itself.
func (i Install) failed(err error) error {
	raw, _ := json.Marshal(failure{Version: i.Version})
	if werr := os.WriteFile(filepath.Join(i.StateDir, WorkDir, failedName), raw, 0o600); werr != nil {
		i.Logger.Warn("the failure of the update cannot be noted")
	}
	return err
}

// Failed returns the version whose last install failed on this Mac, "" for
// none.
func Failed(stateDir string) string {
	raw, err := os.ReadFile(filepath.Join(stateDir, WorkDir, failedName))
	if err != nil {
		return ""
	}
	var f failure
	if json.Unmarshal(raw, &f) != nil {
		return ""
	}
	return f.Version
}

// Run is Install.Run on this Mac.
func Run(ctx context.Context, i Install) error {
	i.system()
	if i.Under == nil {
		return errors.New("no application to install on this system")
	}
	return i.Run(ctx)
}
