package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

// Story 6.4, E06-REQ-70: once a package is installed, the Daemon of the
// console runs the installed binary with its own arguments.
func TestRunInstalledExecsThePackageBinary(t *testing.T) {
	app := filepath.Join(t.TempDir(), "SyncSave")
	var gotPath string
	var gotArgv []string
	err := runInstalled(app, []string{"--if-enrolled"}, func(path string, argv []string) error {
		gotPath, gotArgv = path, argv
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(app, "syncsave")
	if gotPath != bin || !slices.Equal(gotArgv, []string{bin, "daemon", "--if-enrolled"}) {
		t.Errorf("exec %q %q", gotPath, gotArgv)
	}
	// The installed binary cannot run: syncsave.old runs with the same
	// arguments.
	want := errors.New("exec failed")
	var calls [][]string
	err = runInstalled(app, []string{"--if-enrolled"}, func(path string, argv []string) error {
		calls = append(calls, append([]string{path}, argv...))
		if path == bin {
			return want
		}
		return nil
	})
	old := filepath.Join(app, muos.OldBinary)
	if err != nil || len(calls) != 2 || !slices.Equal(calls[1], []string{old, old, "daemon", "--if-enrolled"}) {
		t.Errorf("fallback: err %v, calls %q", err, calls)
	}
	// Neither runs: the error of the installed binary.
	calls = nil
	err = runInstalled(app, nil, func(path string, argv []string) error {
		calls = append(calls, argv)
		if path == bin {
			return want
		}
		return errors.New("old failed too")
	})
	if !errors.Is(err, want) || len(calls) != 2 {
		t.Errorf("runInstalled = %v after %d tries", err, len(calls))
	}
}

// Story 6.4, coupure: at start, the Daemon finishes an update whose journal
// is written (every file new) and logs no path.
func TestRecoverPackageFinishesAnUpdate(t *testing.T) {
	app := filepath.Join(t.TempDir(), "SyncSave")
	for name, data := range map[string]string{
		"VERSION": "0.2.0\n", "VERSION.new": "0.3.0\n", "syncsave": "old", "syncsave.new": "new",
		muos.Journal: "VERSION\nsyncsave\n",
	} {
		if err := os.MkdirAll(app, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(app, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var log bytes.Buffer
	if !recoverPackage(app, newLogger(&log)) {
		t.Error("recoverPackage did not report the finished update: the old binary would keep running")
	}
	// Nothing left to finish: the installed binary, run again, goes on.
	if recoverPackage(app, newLogger(&log)) {
		t.Error("recoverPackage reported an update with no journal: the Daemon would run itself again")
	}
	for name, want := range map[string]string{"VERSION": "0.3.0\n", "syncsave": "new"} {
		if got, _ := os.ReadFile(filepath.Join(app, name)); string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(app, muos.Journal)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("journal kept: %v", err)
	}
	if strings.Contains(log.String(), app) {
		t.Errorf("the log names the application folder: %s", log.String())
	}
}

// Story 6.4: a Daemon run from syncsave.old (the installed binary could
// not run) is recognised, so that it checks no update by itself and never
// loops on a signed binary that does not run.
func TestRunsPreviousBinary(t *testing.T) {
	exe := func(p string, err error) func() (string, error) {
		return func() (string, error) { return p, err }
	}
	app := filepath.Join(t.TempDir(), "SyncSave")
	if !runsPreviousBinary(exe(filepath.Join(app, muos.OldBinary), nil)) {
		t.Error("syncsave.old not recognised")
	}
	for _, p := range []string{filepath.Join(app, "syncsave"), filepath.Join(app, "syncsave.older")} {
		if runsPreviousBinary(exe(p, nil)) {
			t.Errorf("%s taken for syncsave.old", filepath.Base(p))
		}
	}
	if runsPreviousBinary(exe("", errors.New("unknown"))) {
		t.Error("an unknown executable taken for syncsave.old")
	}
}

// Story 6.4, E06-REQ-71: a postponed update names its code and the
// versions.
func TestUpdatePostponedOutput(t *testing.T) {
	var out bytes.Buffer
	printUpdate(&out, daemon.UpdateResult{State: daemon.UpdatePostponed, Code: daemon.CodeUpdateGameRunning,
		CurrentVersion: "0.2.0", AvailableVersion: "0.3.0", Kind: "muos", Target: "linux-arm64"})
	if got := out.String(); !strings.Contains(got, "0.3.0") || !strings.Contains(got, daemon.CodeUpdateGameRunning) || !strings.Contains(got, "0.2.0") {
		t.Errorf("output %q", got)
	}
}
