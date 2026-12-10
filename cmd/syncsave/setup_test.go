package main

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/daemon"
)

// setupCLIExec answers the setup operations with a canned state and records
// the calls. The other operations are not called.
type setupCLIExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	res   daemon.SetupState
	err   error
}

func (f *setupCLIExec) record(call string) (daemon.SetupState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.res, f.err
}

func (f *setupCLIExec) Setup(context.Context) (daemon.SetupState, error) { return f.record("setup") }

func (f *setupCLIExec) SetReportsConsent(_ context.Context, on bool) (daemon.SetupState, error) {
	if on {
		return f.record("consent on")
	}
	return f.record("consent off")
}

func (f *setupCLIExec) ChooseStorage(_ context.Context, kind string) (daemon.SetupState, error) {
	return f.record("storage " + kind)
}

func (f *setupCLIExec) RecordFirstLaunch(context.Context) (daemon.SetupState, error) {
	return f.record("launch")
}

func (f *setupCLIExec) FinishSetup(context.Context) (daemon.SetupState, error) {
	return f.record("done")
}

// Story 4.5, AD-03: each setup command runs its operation and prints the
// setup without a token nor a path; a wrong command is a usage error that
// runs nothing.
func TestSetupCommands(t *testing.T) {
	ms := int64(240000)
	f := &setupCLIExec{res: daemon.SetupState{
		Enrolled: true, SetupPending: true, ReportsConsent: true, StorageKinds: []string{daemon.StorageService},
		StorageChosen: true, FirstSyncDone: true, FirstSyncDurationMS: &ms,
	}}
	dv := newDevice(t)
	for _, args := range [][]string{
		{"setup"}, {"setup", "status"}, {"setup", "consent", "on"}, {"setup", "consent", "off"},
		{"setup", "storage", "service"}, {"setup", "launch"}, {"setup", "done"},
	} {
		r := dv.runDeps(deps{Executor: f}, args...)
		if r.code != 0 {
			t.Fatalf("%q: exit %d: %s", args, r.code, r.stderr)
		}
		for _, want := range []string{"the setup of the application is not finished", "Anonymous reports: on.", "Storage: chosen; offered: service.", "240.0 s"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("%q: output lacks %q:\n%s", args, want, r.stdout)
			}
		}
	}
	want := []string{"setup", "setup", "consent on", "consent off", "storage service", "launch", "done"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}

	for _, args := range [][]string{
		{"setup", "consent"}, {"setup", "consent", "yes"}, {"setup", "storage"}, {"setup", "launch", "now"}, {"setup", "reset"},
	} {
		r := dv.runDeps(deps{Executor: f}, args...)
		if r.code != 2 {
			t.Errorf("%q: exit %d, want 2: %s", args, r.code, r.stderr)
		}
	}
	if len(f.calls) != len(want) {
		t.Errorf("usage errors ran operations: %q", f.calls[len(want):])
	}

	// A Daemon without the setup is told, not crashed.
	if r := dv.runDeps(deps{Executor: plainExec{}}, "setup"); r.code != 1 || !strings.Contains(r.stderr, "does not manage the setup") {
		t.Errorf("older daemon: exit %d, stderr %q", r.code, r.stderr)
	}
	// An operation refused gives its code.
	refused := &setupCLIExec{err: &daemon.OpError{Code: daemon.CodeStorageNotOffered, Message: "not offered"}}
	if r := dv.runDeps(deps{Executor: refused}, "setup", "storage", "webdav"); r.code == 0 {
		t.Errorf("refused storage: exit 0: %s", r.stdout)
	}
}

// The address of the Service by default: SYNCSAVE_SERVER_URL, else the
// one built in (buildinfo.ServiceURL), else none.
func TestDefaultServerURL(t *testing.T) {
	old := buildinfo.ServiceURL
	t.Cleanup(func() { buildinfo.ServiceURL = old })
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == EnvServerURL {
				return v
			}
			return ""
		}
	}
	buildinfo.ServiceURL = ""
	if got := defaultServerURL(env("")); got != "" {
		t.Errorf("nothing given: %q", got)
	}
	buildinfo.ServiceURL = "https://sync.example.test"
	if got := defaultServerURL(env("  ")); got != "https://sync.example.test" {
		t.Errorf("built in: %q", got)
	}
	if got := defaultServerURL(env(" https://other.example.test ")); got != "https://other.example.test" {
		t.Errorf("from the environment: %q", got)
	}
}
