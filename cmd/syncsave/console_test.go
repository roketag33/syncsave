package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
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

	// Story 4.8, E04-REQ-129: a published Daemon knows its Service.
	old := buildinfo.ServiceURL
	buildinfo.ServiceURL = "https://sync.example.test"
	defer func() { buildinfo.ServiceURL = old }()
	built := &accountExec{}
	bare.run("linux", deps{Executor: built}, "account", "start")
	if calls := built.recorded(); len(calls) != 1 || !strings.HasPrefix(calls[0], "account https://sync.example.test ") {
		t.Errorf("account start without --server: %q", calls)
	}
}

// stillClock is a clock whose time never moves: Sleep waits for its
// context.
type stillClock struct{}

func (stillClock) Now() time.Duration { return 0 }

func (stillClock) Sleep(ctx context.Context, _ time.Duration) error {
	<-ctx.Done()
	return ctx.Err()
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
	// A clock that never moves: the gate waits for the preparation, which
	// an instant clock could outrun before its goroutine even starts.
	if r := h.run("linux", deps{Executor: f, Clock: stillClock{}}, "console", "gate", "retroarch"); r.code != 0 {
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

// writeLocalAPIFiles writes the address and token files a Daemon leaves in
// the state folder.
func writeLocalAPIFiles(t *testing.T, dir, addr, token string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{localapi.AddrFile: addr + "\n", localapi.TokenFile: token + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Followup review of story 6.1: the local API files a Daemon stopped by a
// power cut leaves behind (a port nobody listens on, a token the Daemon
// refuses) are not a running Daemon: syncsave console reads them again
// until a Daemon answers, and gives up after 10 s.
func TestConsoleIgnoresTheFilesOfAStoppedDaemon(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	_ = ln.Close()

	token := "a1b2c3"
	var answers atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Path != "/v1/status" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"invalid_local_token"}`))
			return
		}
		answers.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"enrolled":false,"saves":[]}`))
	}))
	t.Cleanup(srv.Close)
	live := strings.TrimPrefix(srv.URL, "http://")

	for _, c := range []struct {
		name, addr, token string
		ok                bool
	}{
		{"port nobody listens on", closed, token, false},
		{"token the Daemon refuses", live, "stale", false},
		{"Daemon that answers", live, token, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeLocalAPIFiles(t, dir, c.addr, c.token)
			clock := &instantClock{}
			api, ok := dialDaemon(context.Background(), dir, clock)
			if ok != c.ok || (api != nil) != c.ok {
				t.Fatalf("dial: ok %v, client %v, want ok %v", ok, api != nil, c.ok)
			}
			if !c.ok && clock.Now() < consoleWait {
				t.Errorf("gave up after %v, want 10 s", clock.Now())
			}
		})
	}
	if answers.Load() != 1 {
		t.Errorf("the Daemon answered %d status requests, want 1", answers.Load())
	}

	// The command itself says that no Daemon runs.
	h := newHandheld(t, "")
	writeLocalAPIFiles(t, filepath.Join(h.app, "state"), closed, token)
	if r := h.run("linux", deps{}, "console"); r.code != 1 || !strings.Contains(r.stderr, "not running") {
		t.Errorf("stale files: exit code %d, %q", r.code, r.stderr)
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
