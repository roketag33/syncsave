package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// handheld is a Linux handheld simulated in temporary folders: the
// application folder of its package holds syncsave.conf (story 6.1).
type handheld struct {
	t   *testing.T
	app string
}

func newHandheld(t *testing.T, conf string) *handheld {
	t.Helper()
	h := &handheld{t: t, app: t.TempDir()}
	if conf != "" {
		if err := os.WriteFile(filepath.Join(h.app, "syncsave.conf"), []byte(conf), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *handheld) run(goos string, d deps, args ...string) result {
	h.t.Helper()
	var stdout, stderr bytes.Buffer
	d.Stdout, d.Stderr, d.GOOS, d.Processes = &stdout, &stderr, goos, noEmulator
	d.Getenv = func(k string) string {
		if k == EnvAppDir {
			return h.app
		}
		return ""
	}
	if d.Context == nil {
		d.Context = context.Background()
	}
	if d.Clock == nil {
		d.Clock = &instantClock{}
	}
	code := run(args, d)
	return result{code, stdout.String(), stderr.String()}
}

// E06-REQ-04, E06-REQ-05: in a handheld package, the state lives in the
// application folder and account join takes the address of the Service
// from syncsave.conf.
func TestHandheldStateAndServerFromTheConfiguration(t *testing.T) {
	h := newHandheld(t, "# SyncSave\nserver=https://sync.example.test\n")
	linked := daemon.JoinStatus{State: daemon.JoinLinked, ServerURL: "https://sync.example.test", DeviceName: "Console"}
	f := &accountExec{start: linked, statuses: []daemon.JoinStatus{linked}, errs: []error{nil}}
	r := h.run("linux", deps{Executor: f}, "account", "join", "--device-type", "handheld")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); len(got) == 0 || got[0] != "join https://sync.example.test  handheld" {
		t.Errorf("calls %q", got)
	}
	if info, err := os.Stat(filepath.Join(h.app, "state")); err != nil || !info.IsDir() {
		t.Errorf("state folder in the application folder: %v", err)
	}
	if strings.Contains(r.stdout+r.stderr, h.app) {
		t.Errorf("a path of the device is printed:\n%s%s", r.stdout, r.stderr)
	}

	// Without the file, --server is still required.
	bare := newHandheld(t, "")
	if r := bare.run("linux", deps{Executor: &accountExec{}}, "account", "join"); r.code != 2 || !strings.Contains(r.stderr, "--server is required") {
		t.Errorf("without syncsave.conf: exit code %d, %q", r.code, r.stderr)
	}
}

// blockingExec is a Daemon whose Prepare waits until its context ends.
type blockingExec struct {
	daemon.Executor
	called chan string
}

func (b *blockingExec) Prepare(ctx context.Context, adapter string) (daemon.SyncResult, error) {
	b.called <- adapter
	<-ctx.Done()
	return daemon.SyncResult{}, ctx.Err()
}

// E06-REQ-21, E06-REQ-22: the launch gate prepares the alias given and
// always exits with 0, so that the game starts: when the preparation ends,
// and when it does not end within 10 s.
func TestConsoleGateAlwaysLetsTheGameStart(t *testing.T) {
	h := newHandheld(t, "server=https://sync.example.test\n")
	f := &fakeExec{}
	if r := h.run("linux", deps{Executor: f}, "console", "gate", "retroarch"); r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if got := f.recorded(); !slices.Equal(got, []string{"prepare retroarch"}) {
		t.Errorf("calls %q", got)
	}

	b := &blockingExec{called: make(chan string, 1)}
	clock := &instantClock{}
	r := h.run("linux", deps{Executor: b, Clock: clock}, "console", "gate", "retroarch")
	if r.code != 0 || <-b.called != "retroarch" {
		t.Fatalf("slow Service: exit code %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, `"outcome":"unverified"`) {
		t.Errorf("slow Service: %s", r.stderr)
	}
	if now := clock.Now(); now < 10*time.Second || now > 11*time.Second {
		t.Errorf("the gate waited %v, want 10 s", now)
	}
}

// syncsave console needs Linux and a running Daemon: elsewhere it says so;
// without the local API after 10 s, it gives up.
func TestConsoleRefusals(t *testing.T) {
	h := newHandheld(t, "")
	for _, args := range [][]string{{"console"}, {"console", "gate", "retroarch"}} {
		if r := h.run("windows", deps{}, args...); r.code != 1 || !strings.Contains(r.stderr, "Linux") {
			t.Errorf("%v on Windows: exit code %d, %q", args, r.code, r.stderr)
		}
	}
	if r := h.run("linux", deps{}, "console", "gate"); r.code != 2 {
		t.Errorf("gate without an emulator: exit code %d", r.code)
	}
	clock := &instantClock{}
	r := h.run("linux", deps{Clock: clock}, "console")
	if r.code != 1 || !strings.Contains(r.stderr, "not running") {
		t.Errorf("without a Daemon: exit code %d, %q", r.code, r.stderr)
	}
	if now := clock.Now(); now < 10*time.Second {
		t.Errorf("waited %v for the Daemon, want 10 s", now)
	}
}

// E06-REQ-07: syncsave scan names the firmware it recognised.
func TestPrintScanNamesTheFirmware(t *testing.T) {
	var out bytes.Buffer
	printScan(&out, daemon.ScanResult{Firmware: "muos"})
	if !strings.HasPrefix(out.String(), "Firmware: muos\n") {
		t.Errorf("scan output:\n%s", out.String())
	}
	out.Reset()
	printScan(&out, daemon.ScanResult{})
	if strings.Contains(out.String(), "Firmware") {
		t.Errorf("scan output without firmware:\n%s", out.String())
	}
}
