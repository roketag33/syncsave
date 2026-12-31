package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"

	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/lock"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// device is a Windows device simulated in temporary folders: APPDATA holds
// the emulators, LOCALAPPDATA the state folder (synthetic data only).
type device struct {
	t            *testing.T
	appdata      string
	localappdata string
}

func newDevice(t *testing.T) *device {
	t.Helper()
	return &device{t: t, appdata: t.TempDir(), localappdata: t.TempDir()}
}

func (dv *device) stateDir() string { return filepath.Join(dv.localappdata, "SyncSave") }

func (dv *device) getenv(key string) string {
	switch key {
	case "APPDATA":
		return dv.appdata
	case "LOCALAPPDATA":
		return dv.localappdata
	}
	return ""
}

// instantClock is a monotonic clock whose Sleep returns at once: no test
// waits for a stability window.
type instantClock struct {
	mu  sync.Mutex
	now time.Duration
}

func (c *instantClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *instantClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now += d
	c.mu.Unlock()
	return ctx.Err()
}

var _ daemon.Clock = (*instantClock)(nil)

// noEmulator is a process list where no emulator runs.
func noEmulator() (map[string]bool, error) { return map[string]bool{}, nil }

type result struct {
	code           int
	stdout, stderr string
}

func (dv *device) run(stdin string, args ...string) result {
	dv.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, deps{
		Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr,
		Getenv: dv.getenv, GOOS: "windows", Context: context.Background(),
		Clock: &instantClock{}, Processes: noEmulator,
	})
	return result{code, stdout.String(), stderr.String()}
}

func (dv *device) state() *state.State {
	dv.t.Helper()
	st, err := state.Load(dv.stateDir())
	if err != nil {
		dv.t.Fatal(err)
	}
	return st
}

func TestUsage(t *testing.T) {
	dv := newDevice(t)
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"help"}, 0},
		{nil, 2},
		{[]string{"nope"}, 2},
		{[]string{"profile", "eden"}, 2},
		{[]string{"link"}, 2},
		{[]string{"scan", "extra"}, 2},
		{[]string{"sync", "extra"}, 2},
		{[]string{"status", "extra"}, 2},
		{[]string{"finish", "eden", "lichii"}, 2},
		{[]string{"confirm", "eden"}, 2},
		{[]string{"enroll", "--server", "http://127.0.0.1:1"}, 2},
		{[]string{"daemon", "--listen", "0.0.0.0:47820"}, 2},
		{[]string{"daemon", "--listen", ":47820"}, 2},
		{[]string{"prepare", "eden", "lichii"}, 2},
		{[]string{"conflicts", "extra"}, 2},
		{[]string{"resolve"}, 2},
		{[]string{"resolve", "--take", "1a2b3c4d", "--later"}, 2},
		{[]string{"history", "eden"}, 2},
		{[]string{"restore", "eden", synthtest.TitleA}, 2},
	}
	for _, c := range cases {
		if r := dv.run("", c.args...); r.code != c.code {
			t.Errorf("%v: exit code %d, want %d (stderr %q)", c.args, r.code, c.code, r.stderr)
		}
	}
	if r := dv.run("", "help"); !strings.Contains(r.stdout, "syncsave scan") || !strings.Contains(r.stdout, "syncsave finish [<emulator>]") || !strings.Contains(r.stdout, "syncsave status") {
		t.Errorf("help: %q", r.stdout)
	}
	help := dv.run("", "help").stdout
	for _, want := range []string{"syncsave prepare [<emulator>]", "syncsave conflicts", "syncsave resolve --take <version>",
		"syncsave resolve --later [<version|conflict>]", "syncsave history <emulator> <title-id>", "syncsave restore <emulator> <title-id> <version>"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
	noRecommendation(t, help)
	if _, err := os.Stat(dv.stateDir()); !os.IsNotExist(err) {
		t.Errorf("a refused command created the state folder: %v", err)
	}
}

// E02-REQ-01, E02-REQ-02, INV-14: on a Windows layout, scan finds Eden and
// Lichii under APPDATA with no typed path; the state goes to LOCALAPPDATA.
func TestScanFindsEdenAndLichii(t *testing.T) {
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	r := dv.run("", "scan")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{"Eden: found (auto)", "Lichii: found (auto)", "2 saves linked:", synthtest.TitleA + " (switch, switch-save-fs, account): eden, lichii"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(dv.stateDir(), state.FileName)); err != nil {
		t.Errorf("no state file in LOCALAPPDATA: %v", err)
	}
}

// E02-REQ-03: with several profiles, scan asks once for Eden and Lichii
// together and keeps the answer; the second scan asks nothing.
func TestScanAsksForTheProfileOnce(t *testing.T) {
	dv := newDevice(t)
	for _, emu := range []string{"eden", "lichii"} {
		synthtest.SwitchSave(t, dv.appdata, emu, synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
		synthtest.SwitchSave(t, dv.appdata, emu, synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "b"})
	}
	profiles := []string{synthtest.ProfileA, synthtest.ProfileB}
	slices.Sort(profiles)

	r := dv.run("2\n", "scan")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if n := strings.Count(r.stdout, "Several profiles found"); n != 1 || !strings.Contains(r.stdout, "Several profiles found for Eden, Lichii") {
		t.Errorf("asked %d times:\n%s", n, r.stdout)
	}
	st := dv.state()
	if st.Profiles["eden"] != profiles[1] || st.Profiles["lichii"] != profiles[1] {
		t.Errorf("stored profiles %v, want %s", st.Profiles, profiles[1])
	}
	if !strings.Contains(r.stdout, "1 save linked:") {
		t.Errorf("output:\n%s", r.stdout)
	}

	r = dv.run("", "scan")
	if r.code != 0 || strings.Contains(r.stdout, "Several profiles") {
		t.Errorf("second scan asked again (code %d):\n%s", r.code, r.stdout)
	}
}

// E02-REQ-03: without an answer, the saves stay unbound and the message
// names syncsave profile.
func TestScanWithoutAProfileChoice(t *testing.T) {
	dv := newDevice(t)
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "b"})
	r := dv.run("", "scan")
	if r.code != 0 {
		t.Fatalf("exit code %d: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "syncsave profile eden") || !strings.Contains(r.stdout, "No save linked.") {
		t.Errorf("output:\n%s", r.stdout)
	}
	if len(dv.state().Bindings) != 0 {
		t.Error("saves bound without a profile")
	}
	r = dv.run("", "profile", "eden", synthtest.ProfileA)
	if r.code != 0 || !strings.Contains(r.stdout, "1 save linked:") {
		t.Errorf("profile command (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
}

// E02-REQ-22, OKR-6: Eden found by default, Lichii by syncsave link.
func TestLinkRecordsTheDetectionMethod(t *testing.T) {
	dv := newDevice(t)
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	portable := t.TempDir()
	synthtest.SwitchSave(t, portable, "lichii", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})

	r := dv.run("", "link", "lichii", filepath.Join(portable, "lichii"))
	if r.code != 0 || !strings.Contains(r.stdout, "Lichii: found (manual)") {
		t.Fatalf("link (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if det := dv.state().Detections; det["eden"] != "auto" || det["lichii"] != "manual" {
		t.Errorf("detections %v", det)
	}
	if r := dv.run("", "link", "no-such-emulator", portable); r.code != 1 || !strings.Contains(r.stderr, "unknown emulator") {
		t.Errorf("unknown emulator (code %d): %s", r.code, r.stderr)
	}
}

// E02-REQ-21: a second daemon on the same state folder is refused with a
// message that names the folder.
func TestSecondDaemonIsRefused(t *testing.T) {
	dv := newDevice(t)
	if err := os.MkdirAll(dv.stateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	held, err := lock.Acquire(filepath.Join(dv.stateDir(), LockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	r := dv.run("", "daemon", "--listen", "127.0.0.1:0")
	if r.code != 1 || !strings.Contains(r.stderr, dv.stateDir()) {
		t.Errorf("second daemon: code %d, stderr %q", r.code, r.stderr)
	}
}

func TestEnrollPushSaves(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(servicetest.Token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, cmd := range []string{"push", "sync", "finish"} {
		if r := dv.run("", cmd); r.code != 1 || !strings.Contains(r.stderr, "not linked to an account") {
			t.Errorf("%s before enrolment (code %d): %s", cmd, r.code, r.stderr)
		}
	}
	r := dv.run("", "enroll", "--server", svc.URL, "--token-file", tokenFile)
	if r.code != 0 || !strings.Contains(r.stdout, servicetest.PlayerID) {
		t.Fatalf("enroll (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout+r.stderr, servicetest.Token) {
		t.Error("enroll printed the device token")
	}
	if r := dv.run(servicetest.Token, "enroll", "--server", svc.URL, "--token-file", "-"); r.code != 0 {
		t.Errorf("enroll from stdin (code %d): %s", r.code, r.stderr)
	}
	dv.run("", "scan")
	r = dv.run("", "push")
	if r.code != 0 || !strings.Contains(r.stdout, "2 sent, 0 written; 4 up to date, 0 local changes, 0 behind, 0 conflicts, 0 waiting to be sent, 0 failed.") {
		t.Errorf("push (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = dv.run("", "sync")
	if r.code != 0 || !strings.Contains(r.stdout, "0 sent, 0 written; 4 up to date,") {
		t.Errorf("second sync (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = dv.run("", "saves")
	if r.code != 0 || strings.Count(r.stdout, "Head sha256:") != 2 {
		t.Errorf("saves (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// INV-1, INV-2: push tells how many files the deny list kept on the device,
// never their paths.
func TestPushReportsExcludedFiles(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{
		"save.bin": "progress", "prod.keys": "secret", "jeu.nsp": "rom",
	})
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(servicetest.Token), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := dv.run("", "enroll", "--server", svc.URL, "--token-file", tokenFile); r.code != 0 {
		t.Fatalf("enroll (code %d): %s", r.code, r.stderr)
	}
	dv.run("", "scan")
	r := dv.run("", "push")
	if r.code != 0 || !strings.Contains(r.stdout, "; 2 files left out") || !strings.Contains(r.stdout, "2 files left out by the deny list") {
		t.Errorf("push (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if out := r.stdout + r.stderr; strings.Contains(out, "prod.keys") || strings.Contains(out, "jeu.nsp") {
		t.Errorf("push printed the path of a denied file:\n%s", out)
	}
}

// E02-REQ-20: while a daemon holds the state folder, the commands go
// through its local API and give the same answers; the daemon removes its
// files when it stops.
func TestCommandsGoThroughTheRunningDaemon(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	direct := dv.run("", "scan")
	if direct.code != 0 {
		t.Fatal(direct.stderr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var daemonErr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		// No --listen: the default address takes a free loopback port.
		done <- run([]string{"daemon"}, deps{
			Stdout: &bytes.Buffer{}, Stderr: &daemonErr, Getenv: dv.getenv, GOOS: "windows", Context: ctx,
			Clock: &instantClock{}, Processes: noEmulator, TickEvery: 10 * time.Millisecond,
		})
	}()
	addrFile := filepath.Join(dv.stateDir(), localapi.AddrFile)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(addrFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("the daemon did not start: %s", daemonErr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	raw, err := os.ReadFile(addrFile)
	if err != nil {
		t.Fatal(err)
	}
	if host, port, err := net.SplitHostPort(strings.TrimSpace(string(raw))); err != nil || host != "127.0.0.1" || port == "0" {
		t.Errorf("address of the local API %q: want 127.0.0.1 and the port the OS chose", raw)
	}

	viaDaemon := dv.run("", "scan")
	if viaDaemon.code != 0 || viaDaemon.stdout != direct.stdout {
		t.Errorf("scan through the daemon (code %d):\n%s\nwant:\n%s\n%s", viaDaemon.code, viaDaemon.stdout, direct.stdout, viaDaemon.stderr)
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(servicetest.Token), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := dv.run("", "enroll", "--server", svc.URL, "--token-file", tokenFile); r.code != 0 {
		t.Errorf("enroll through the daemon (code %d): %s", r.code, r.stderr)
	}
	// E03-REQ-07: once enrolled, the loop of the running daemon asks the
	// Service for the signed catalogue.
	deadline = time.Now().Add(15 * time.Second)
	for svc.Calls(http.MethodGet, "/v1/catalog") < 1 {
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("the loop of the daemon did not ask for the catalogue: %s", daemonErr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if r := dv.run("", "push"); r.code != 0 || !strings.Contains(r.stdout, "2 sent, 0 written; 4 up to date") {
		t.Errorf("push through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "finish", "eden"); r.code != 0 || !strings.Contains(r.stdout, "4 up to date") {
		t.Errorf("finish through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "status"); r.code != 0 || strings.Count(r.stdout, "on this PC: up_to_date") != 4 {
		t.Errorf("status through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "link", "no-such-emulator", t.TempDir()); r.code != 1 || !strings.Contains(r.stderr, "unknown emulator") {
		t.Errorf("operation error through the daemon (code %d): %s", r.code, r.stderr)
	}

	cancel()
	if code := <-done; code != 0 {
		t.Errorf("daemon exit code %d: %s", code, daemonErr.String())
	}
	// The Daemon logs use the keys of the Service logs: ts in UTC, not time.
	for _, line := range strings.Split(strings.TrimSpace(daemonErr.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Errorf("log line %q: %v", line, err)
			continue
		}
		ts, _ := entry["ts"].(string)
		if _, err := time.Parse(time.RFC3339Nano, ts); err != nil || !strings.HasSuffix(ts, "Z") || entry["time"] != nil {
			t.Errorf("log line %q: want a ts key in UTC and no time key", line)
		}
	}
	for _, name := range []string{localapi.AddrFile, localapi.TokenFile} {
		if _, err := os.Stat(filepath.Join(dv.stateDir(), name)); !os.IsNotExist(err) {
			t.Errorf("%s left after the daemon stopped", name)
		}
	}
	if strings.Contains(daemonErr.String(), dv.appdata) || strings.Contains(daemonErr.String(), servicetest.Token) {
		t.Errorf("the daemon logs hold a path or the token:\n%s", daemonErr.String())
	}
}

func (dv *device) enroll(svc *servicetest.Service) {
	dv.t.Helper()
	tokenFile := filepath.Join(dv.t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte(servicetest.Token), 0o600); err != nil {
		dv.t.Fatal(err)
	}
	if r := dv.run("", "enroll", "--server", svc.URL, "--token-file", tokenFile); r.code != 0 {
		dv.t.Fatalf("enroll (code %d): %s", r.code, r.stderr)
	}
}

// E02-REQ-29, E02-REQ-40, E02-REQ-38: offline, finish writes Eden's
// progress into Lichii and keeps it in the queue; status shows the seven
// states without the Service; once the Service is back, sync sends it.
// Nothing printed holds a path or the token.
func TestOfflineFinishThenStatus(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	dv.enroll(svc)
	dv.run("", "scan")
	if r := dv.run("", "sync"); r.code != 0 {
		t.Fatalf("first sync (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	svc.Down()
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "offline progress"})
	var out strings.Builder
	r := dv.run("", "finish", "eden")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "0 sent, 1 written; 2 up to date, 0 local changes, 0 behind, 0 conflicts, 2 waiting to be sent, 0 failed.") ||
		!strings.Contains(r.stdout, "Lichii on this PC: received sha256:") {
		t.Errorf("finish offline (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	lichii := filepath.Join(dv.appdata, "lichii", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileA, synthtest.TitleA, "save.bin")
	if b, err := os.ReadFile(lichii); err != nil || string(b) != "offline progress" {
		t.Errorf("Lichii save.bin = %q, %v", b, err)
	}
	r = dv.run("", "status")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || strings.Count(r.stdout, "on this PC: upload_pending") != 2 || strings.Count(r.stdout, "on this PC: up_to_date") != 2 ||
		!strings.Contains(r.stdout, "1 Version waits to be sent.") {
		t.Errorf("status offline (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	svc.Up()
	r = dv.run("", "sync")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "1 sent, 0 written; 4 up to date, 0 local changes, 0 behind, 0 conflicts, 0 waiting to be sent, 0 failed.") {
		t.Errorf("sync once back (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = dv.run("", "status")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || strings.Count(r.stdout, "on this PC: up_to_date") != 4 || !strings.Contains(r.stdout, "Nothing waits to be sent.") ||
		!strings.Contains(r.stdout, "Last upload delays after an emulator closed: unknown (the daemon restarted).") {
		t.Errorf("status once back (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if s := out.String(); strings.Contains(s, dv.appdata) || strings.Contains(s, dv.localappdata) || strings.Contains(s, servicetest.Token) {
		t.Errorf("the output holds a path or the token:\n%s", s)
	}
}

// E02-REQ-40, E02-REQ-41: a failed Binding exits with 1 and prints its
// cause; status keeps it until the next sync.
func TestFailedSyncExitsWithOne(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	dv.enroll(svc)
	dv.run("", "scan")
	dv.run("", "sync")
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "new"})
	svc.FailNextCommit(500, "")
	if r := dv.run("", "sync"); r.code != 1 || !strings.Contains(r.stdout, "failed (storage_error)") {
		t.Errorf("sync with a 500 (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "status"); r.code != 1 || !strings.Contains(r.stdout, "on this PC: failed (storage_error)") {
		t.Errorf("status after the failure (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "sync"); r.code != 0 || !strings.Contains(r.stdout, "0 failed.") {
		t.Errorf("sync once the Service answers (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// E02-REQ-35: a save much smaller than before waits for syncsave confirm.
func TestConfirmCommand(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	big := strings.Repeat("progress ", 500)
	for _, emu := range []string{"eden", "lichii"} {
		synthtest.SwitchSave(t, dv.appdata, emu, synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": big})
	}
	dv.enroll(svc)
	dv.run("", "scan")
	dv.run("", "sync")
	synthtest.SwitchSave(t, dv.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "tiny"})
	r := dv.run("", "finish", "eden")
	if r.code != 1 || !strings.Contains(r.stdout, "failed (shrink_unconfirmed)") || !strings.Contains(r.stdout, "syncsave confirm eden "+synthtest.TitleA) {
		t.Errorf("shrunk save (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = dv.run("", "confirm", "eden", strings.ToLower(synthtest.TitleA))
	if r.code != 0 || !strings.Contains(r.stdout, "Confirmed Version sha256:") || !strings.Contains(r.stdout, "1 sent, 1 written; 2 up to date") {
		t.Errorf("confirm (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "confirm", "eden", synthtest.TitleB); r.code != 1 || !strings.Contains(r.stderr, "no linked save") {
		t.Errorf("confirm of an unknown save (code %d): %s", r.code, r.stderr)
	}
}

// AD-03, follow-up (2) of 2.1: a state folder given by --state-dir is
// restricted to its owner.
func TestStateDirIsProtected(t *testing.T) {
	dv := newDevice(t)
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := dv.run("", "status", "--state-dir", dir); r.code != 0 {
		t.Fatalf("status (code %d): %s", r.code, r.stderr)
	}
	if runtime.GOOS == "windows" {
		return // the access list is checked by TestProtectSetsOwnerOnlyACL
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("state folder mode %v, want 0700", perm)
	}
}

// fakeExec answers the operations of story 2.3 and status with canned
// results and records the arguments the CLI passed, so that these tests
// check the CLI alone. The other operations are not called: the embedded
// Executor is nil.
type fakeExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string

	prepare    daemon.SyncResult
	conflicts  daemon.ConflictsResult
	resolve    daemon.ResolveResult
	resolveErr error
	later      daemon.LaterResult
	history    daemon.HistoryResult
	restore    daemon.RestoreResult
	status     daemon.StatusResult
}

func (f *fakeExec) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeExec) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeExec) Prepare(_ context.Context, adapter string) (daemon.SyncResult, error) {
	f.record("prepare " + adapter)
	return f.prepare, nil
}

func (f *fakeExec) Conflicts(context.Context) (daemon.ConflictsResult, error) {
	f.record("conflicts")
	return f.conflicts, nil
}

func (f *fakeExec) Resolve(_ context.Context, ref string) (daemon.ResolveResult, error) {
	f.record("resolve " + ref)
	return f.resolve, f.resolveErr
}

func (f *fakeExec) Later(_ context.Context, ref string) (daemon.LaterResult, error) {
	f.record("later " + ref)
	return f.later, nil
}

func (f *fakeExec) History(_ context.Context, adapter, titleID string) (daemon.HistoryResult, error) {
	f.record("history " + adapter + " " + titleID)
	return f.history, nil
}

func (f *fakeExec) Restore(_ context.Context, adapter, titleID, ref string) (daemon.RestoreResult, error) {
	f.record("restore " + adapter + " " + titleID + " " + ref)
	return f.restore, nil
}

func (f *fakeExec) Status(context.Context) (daemon.StatusResult, error) {
	f.record("status")
	return f.status, nil
}

// runWith runs the command line with exec as the operations.
func (dv *device) runWith(exec daemon.Executor, args ...string) result {
	dv.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, deps{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		Getenv: dv.getenv, GOOS: "windows", Context: context.Background(),
		Clock: &instantClock{}, Processes: noEmulator, Executor: exec,
	})
	return result{code, stdout.String(), stderr.String()}
}

func ptr[T any](v T) *T { return &v }

var (
	keyA        = protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}
	describedA  = synthtest.TitleA + " (switch, switch-save-fs, account)"
	versionPC   = "sha256:1a2b3c4d" + strings.Repeat("0", 56)
	versionHere = "sha256:5e6f7a8b" + strings.Repeat("1", 56)
	conflictID  = "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5"
	receivedPC  = time.Date(2026, 12, 1, 12, 0, 1, 0, time.UTC)
)

// noRecommendation fails the test when an output ranks a Version (INV-5).
func noRecommendation(t *testing.T, out string) {
	t.Helper()
	if strings.Contains(strings.ToLower(out), "recommend") {
		t.Errorf("the output recommends a Version:\n%s", out)
	}
}

// E02-REQ-49, INV-5: syncsave conflicts prints each Version on one line of
// the same shape (short id, origin, session, reception by the Service,
// size), in the order the Daemon gives, with no Version marked or
// recommended, then the commands to choose.
func TestConflictsShowsEveryVersionAlike(t *testing.T) {
	dv := newDevice(t)
	f := &fakeExec{conflicts: daemon.ConflictsResult{Conflicts: []daemon.ConflictEntry{{
		Key: keyA, ConflictID: conflictID, KnownHere: true,
		Versions: []daemon.ConflictVersions{
			{VersionID: versionPC, DeviceName: "PC", SessionDurationMS: ptr(int64(7200000)), ReceivedAt: &receivedPC, SizeBytes: ptr(int64(1024))},
			{VersionID: versionHere, ThisDevice: true, Adapter: "eden", DeviceName: "Steam Deck", SizeBytes: ptr(int64(2048))},
		},
	}}}}
	r := dv.runWith(f, "conflicts")
	if r.code != 0 {
		t.Fatalf("conflicts (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	lines := strings.Split(r.stdout, "\n")
	iPC := slices.Index(lines, "  1a2b3c4d  from PC  session 2h00m  received 2026-12-01T12:00:01Z  1024 bytes")
	iHere := slices.Index(lines, "  5e6f7a8b  Eden on this PC  session unknown  not sent yet  2048 bytes")
	if iPC < 0 || iHere < 0 || iPC > iHere {
		t.Errorf("Version lines missing or out of the order of the Daemon (%d, %d):\n%s", iPC, iHere, r.stdout)
	}
	for _, want := range []string{
		describedA + ": conflict " + conflictID + ", 2 Versions kept:\n",
		"    syncsave resolve --take 1a2b3c4d\n",
		"    syncsave resolve --take 5e6f7a8b\n",
		"syncsave resolve --later " + conflictID + "\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "offline") || strings.Contains(r.stdout, "cannot be reached") || strings.Contains(r.stdout, "postponed") {
		t.Errorf("an online conflict not postponed reads as offline or postponed:\n%s", r.stdout)
	}
	noRecommendation(t, r.stdout+r.stderr)
	if calls := f.recorded(); !slices.Equal(calls, []string{"conflicts"}) {
		t.Errorf("operations called: %q", calls)
	}

	// A Conflict of a game absent from this device: it can be decided here,
	// but not postponed by its id, which this device does not know.
	f.conflicts.Conflicts[0].KnownHere = false
	r = dv.runWith(f, "conflicts")
	if r.code != 0 || !strings.Contains(r.stdout, "    syncsave resolve --take 1a2b3c4d\n") || strings.Contains(r.stdout, "--later") {
		t.Errorf("conflict unknown to this device (code %d): want --take hints and no --later hint:\n%s", r.code, r.stdout)
	}
}

// INV-5, INV-16: the order is the one the Daemon gives, even when the first
// Version was received after the second; offline, the list says it comes
// from this device; a postponed Conflict and one not sent yet say so.
func TestConflictsKeepsTheOrderOfTheDaemon(t *testing.T) {
	dv := newDevice(t)
	receivedLater := receivedPC.Add(time.Hour)
	f := &fakeExec{conflicts: daemon.ConflictsResult{Offline: true, Conflicts: []daemon.ConflictEntry{
		{Key: keyA, ConflictID: conflictID, Postponed: true, KnownHere: true, Versions: []daemon.ConflictVersions{
			{VersionID: versionHere, SessionDurationMS: ptr(int64(5400000 + 59999)), ReceivedAt: &receivedLater},
			{VersionID: versionPC, DeviceName: "PC", ReceivedAt: &receivedPC, SizeBytes: ptr(int64(1024))},
		}},
		{Key: protocol.SaveKey{System: "switch", TitleID: synthtest.TitleB, FormatFamily: "switch-save-fs", Slot: "account"}, Versions: []daemon.ConflictVersions{
			{VersionID: versionPC, ThisDevice: true, Adapter: "lichii", SessionDurationMS: ptr(int64(59999)), SizeBytes: ptr(int64(3))},
		}},
	}}}
	r := dv.runWith(f, "conflicts")
	if r.code != 0 {
		t.Fatalf("conflicts (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	lines := strings.Split(r.stdout, "\n")
	iFirst := slices.Index(lines, "  5e6f7a8b  from another device  session 1h30m  received 2026-12-01T13:00:01Z  size unknown")
	iSecond := slices.Index(lines, "  1a2b3c4d  from PC  session unknown  received 2026-12-01T12:00:01Z  1024 bytes")
	if iFirst < 0 || iSecond < 0 || iFirst > iSecond {
		t.Errorf("Version lines missing or reordered (%d, %d):\n%s", iFirst, iSecond, r.stdout)
	}
	for _, want := range []string{
		"The Service cannot be reached: this list holds the conflicts this device knows.\n",
		describedA + ": conflict " + conflictID + ", 2 Versions kept, postponed:\n",
		synthtest.TitleB + " (switch, switch-save-fs, account): conflict found on this device, not sent yet, 1 Version kept:\n",
		"  1a2b3c4d  Lichii on this PC  session 0h00m  not sent yet  3 bytes\n",
		"  It will be sent at the next synchronisation; then keep one of its Versions.\n",
		"  Or decide later: syncsave resolve --later\n",
		// Offline, choosing needs the Service: no --take, postponing stays.
		"  Keeping one of its Versions needs the Service; run syncsave conflicts again when it is reachable.\n",
		"  Or decide later: syncsave resolve --later " + conflictID + "\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	if n := strings.Count(r.stdout, "syncsave resolve --take "); n != 0 {
		t.Errorf("%d --take hints offline, want none (resolve needs the Service):\n%s", n, r.stdout)
	}
	noRecommendation(t, r.stdout+r.stderr)

	// Online, the Conflict not sent yet has no Version to choose at the
	// Service: only the two Versions of the other Conflict get a --take
	// hint, and the list does not say it needs the Service.
	f.conflicts.Offline = false
	r = dv.runWith(f, "conflicts")
	if r.code != 0 {
		t.Fatalf("conflicts online (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if n := strings.Count(r.stdout, "syncsave resolve --take "); n != 2 {
		t.Errorf("%d --take hints, want 2 (none for the conflict not sent yet):\n%s", n, r.stdout)
	}
	if strings.Contains(r.stdout, "needs the Service") || strings.Contains(r.stdout, "cannot be reached") {
		t.Errorf("an online list reads as offline:\n%s", r.stdout)
	}
	noRecommendation(t, r.stdout+r.stderr)

	f.conflicts = daemon.ConflictsResult{}
	if r := dv.runWith(f, "conflicts"); r.code != 0 || r.stdout != "No open conflict.\n" {
		t.Errorf("no conflict (code %d): %q", r.code, r.stdout)
	}
}

// E02-REQ-50 to E02-REQ-54: resolve, resolve --later, history and restore
// print their outcome and the synchronisation that followed; an operation
// error exits with 1.
func TestResolveLaterHistoryRestoreOutput(t *testing.T) {
	dv := newDevice(t)
	written := daemon.SyncResult{Items: []daemon.SyncItem{
		{Key: keyA, Adapter: "eden", ProfileID: "p", State: daemon.StateUpToDate, Action: daemon.ActionFetch, Head: versionPC, Written: true},
	}}
	receivedLater := receivedPC.Add(time.Hour)
	f := &fakeExec{
		resolve: daemon.ResolveResult{Key: keyA, ConflictID: conflictID, Chosen: versionPC, Head: versionPC, Sync: written},
		later:   daemon.LaterResult{Conflicts: []daemon.LaterConflict{{Key: keyA, ConflictID: conflictID}}},
		history: daemon.HistoryResult{Key: keyA, SaveID: "0b1c2d3e-4f5a-4b6c-9d7e-8f9a0b1c2d3e", Versions: []daemon.HistoryEntry{
			{ConflictVersions: daemon.ConflictVersions{VersionID: versionPC, DeviceName: "PC", SessionDurationMS: ptr(int64(7200000)),
				ReceivedAt: &receivedLater, SizeBytes: ptr(int64(1024))}, Head: true, InOpenConflict: true},
			{ConflictVersions: daemon.ConflictVersions{VersionID: versionHere, ThisDevice: true, Adapter: "eden", DeviceName: "Steam Deck",
				ReceivedAt: &receivedPC, SizeBytes: ptr(int64(2048))}},
		}},
		restore: daemon.RestoreResult{Key: keyA, VersionID: versionHere, Head: versionHere, Sync: written},
	}
	var out strings.Builder

	r := dv.runWith(f, "resolve", "--take", "1a2b3c4d")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "Conflict closed: kept 1a2b3c4d for "+describedA) ||
		!strings.Contains(r.stdout, "Eden on this PC: received sha256:1a2b3c4d") {
		t.Errorf("resolve --take (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	r = dv.runWith(f, "resolve", "--later")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "Postponed: conflict "+conflictID+" on "+describedA+".") ||
		!strings.Contains(r.stdout, "The version on this device stays in place and the conflict stays open") {
		t.Errorf("resolve --later (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	r = dv.runWith(f, "history", "eden", synthtest.TitleA)
	out.WriteString(r.stdout + r.stderr)
	lines := strings.Split(r.stdout, "\n")
	iHead := slices.Index(lines, "  1a2b3c4d  from PC  session 2h00m  received 2026-12-01T13:00:01Z  1024 bytes head in conflict")
	iOld := slices.Index(lines, "  5e6f7a8b  Eden on this PC  session unknown  received 2026-12-01T12:00:01Z  2048 bytes")
	if r.code != 0 || iHead < 0 || iOld < 0 || iHead > iOld ||
		!strings.Contains(r.stdout, "syncsave restore eden "+synthtest.TitleA+" <8 hex>") {
		t.Errorf("history (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	r = dv.runWith(f, "restore", "eden", synthtest.TitleA, "5e6f7a8b")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "Version 5e6f7a8b is the Head again for "+describedA+".") ||
		!strings.Contains(r.stdout, "1 written;") {
		t.Errorf("restore (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	// The Head moved meanwhile: the Service kept the Version in a Conflict.
	f.restore = daemon.RestoreResult{Key: keyA, VersionID: versionHere, Head: versionPC}
	r = dv.runWith(f, "restore", "eden", synthtest.TitleA, "5e6f7a8b")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 0 || !strings.Contains(r.stdout, "Version 5e6f7a8b of "+describedA+" is kept in a conflict by the Service") ||
		strings.Contains(r.stdout, "is the Head again") || strings.Contains(r.stdout, "Nothing to synchronise") {
		t.Errorf("restore kept in a conflict (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	// A failed Binding in the synchronisation that followed exits with 1.
	f.restore = daemon.RestoreResult{Key: keyA, VersionID: versionHere, Head: versionHere, Sync: daemon.SyncResult{Items: []daemon.SyncItem{
		{Key: keyA, Adapter: "eden", ProfileID: "p", State: daemon.StateFailed, Cause: daemon.CauseWriteError, Action: daemon.ActionFetch},
	}}}
	if r := dv.runWith(f, "restore", "eden", synthtest.TitleA, "5e6f7a8b"); r.code != 1 || !strings.Contains(r.stdout, "failed (write_error)") {
		t.Errorf("restore with a failed write (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	// A save the player deleted from this device is no failure.
	f.restore.Sync.Items[0].State, f.restore.Sync.Items[0].Cause = daemon.StateBehind, daemon.CauseSaveRemoved
	if r := dv.runWith(f, "restore", "eden", synthtest.TitleA, "5e6f7a8b"); r.code != 0 ||
		!strings.Contains(r.stdout, "deleted from this device; it stays in the account") || !strings.Contains(r.stdout, " 0 behind") {
		t.Errorf("restore of a deleted save (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	f.resolveErr = &daemon.OpError{Code: daemon.CodeConflictClosed, Message: "this conflict is already closed"}
	r = dv.runWith(f, "resolve", "--take", "1a2b3c4d")
	out.WriteString(r.stdout + r.stderr)
	if r.code != 1 || !strings.Contains(r.stderr, "syncsave resolve: this conflict is already closed") {
		t.Errorf("resolve of a closed conflict (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	noRecommendation(t, out.String())
}

// The arguments of the commands of story 2.3: resolve takes exactly one of
// --take <version> and --later [<ref>]; a wrong count is a usage error
// (exit 2) and runs no operation.
func TestConflictCommandsArguments(t *testing.T) {
	dv := newDevice(t)
	f := &fakeExec{}
	for _, args := range [][]string{
		{"resolve"},
		{"resolve", "--take"},
		{"resolve", "--take", ""},
		{"resolve", "--take", "1a2b3c4d", "--later"},
		{"resolve", "--later", "--take", "1a2b3c4d"},
		{"resolve", "--take", "1a2b3c4d", "5e6f7a8b"},
		{"resolve", "--later", "1a2b3c4d", "5e6f7a8b"},
		{"resolve", "1a2b3c4d"},
		{"resolve", "--keep", "1a2b3c4d"},
		{"conflicts", "extra"},
		{"prepare", "eden", "lichii"},
		{"history", "eden"},
		{"history", "eden", synthtest.TitleA, "extra"},
		{"restore", "eden", synthtest.TitleA},
		{"restore", "eden", synthtest.TitleA, "1a2b3c4d", "extra"},
	} {
		if r := dv.runWith(f, args...); r.code != 2 || r.stderr == "" {
			t.Errorf("%q: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if calls := f.recorded(); len(calls) != 0 {
		t.Errorf("operations ran on usage errors: %q", calls)
	}

	cases := []struct {
		args []string
		call string
	}{
		{[]string{"resolve", "--take", "1a2b3c4d"}, "resolve 1a2b3c4d"},
		{[]string{"resolve", "--take=sha256:1a2b3c4d"}, "resolve sha256:1a2b3c4d"},
		{[]string{"resolve", "--later"}, "later "},
		{[]string{"resolve", "--later", conflictID}, "later " + conflictID},
		{[]string{"resolve", "--later", "5e6f7a8b"}, "later 5e6f7a8b"},
		{[]string{"conflicts"}, "conflicts"},
		{[]string{"prepare"}, "prepare "},
		{[]string{"prepare", "lichii"}, "prepare lichii"},
		{[]string{"history", "eden", synthtest.TitleA}, "history eden " + synthtest.TitleA},
		{[]string{"restore", "eden", synthtest.TitleA, "1a2b3c4d"}, "restore eden " + synthtest.TitleA + " 1a2b3c4d"},
	}
	for _, c := range cases {
		before := len(f.recorded())
		if r := dv.runWith(f, c.args...); r.code != 0 {
			t.Errorf("%q: exit code %d (stderr %q)", c.args, r.code, r.stderr)
		}
		if calls := f.recorded(); len(calls) != before+1 || calls[before] != c.call {
			t.Errorf("%q: operations called %q, want %q", c.args, calls[before:], c.call)
		}
	}
}

// E02-REQ-43, E02-REQ-44: prepare prints every Binding like sync; a save not
// verified or in conflict exits with 0, a failed one with 1.
func TestPrepareExitCode(t *testing.T) {
	dv := newDevice(t)
	f := &fakeExec{prepare: daemon.SyncResult{Items: []daemon.SyncItem{
		{Key: keyA, Adapter: "eden", ProfileID: "p", State: daemon.StateUnverified, Cause: "offline", Action: daemon.ActionNone},
		{Key: keyA, Adapter: "lichii", ProfileID: "p", State: daemon.StateConflict, Action: daemon.ActionConflict, ConflictID: conflictID},
		{Key: keyA, Adapter: "eden", ProfileID: "q", State: daemon.StateBehind, Cause: "fetch_invalid", Action: daemon.ActionFetch, Head: versionPC},
	}}}
	r := dv.runWith(f, "prepare", "eden")
	if r.code != 0 ||
		!strings.Contains(r.stdout, describedA+", Eden on this PC: not verified: the Service could not be reached\n") ||
		!strings.Contains(r.stdout, "1 not verified: the Service could not be reached in time") ||
		!strings.Contains(r.stdout, "the archive received was not valid, nothing was written") ||
		!strings.Contains(r.stdout, "1 conflicts,") {
		t.Errorf("prepare offline (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	f.prepare.Items = append(f.prepare.Items, daemon.SyncItem{
		Key: keyA, Adapter: "lichii", ProfileID: "q", State: daemon.StateFailed, Cause: daemon.CauseStorageError,
		Action: daemon.ActionUpload, Error: "the Service answered 500",
	})
	r = dv.runWith(f, "prepare")
	if r.code != 1 || !strings.Contains(r.stdout, "failed (storage_error): the Service answered 500") || !strings.Contains(r.stdout, "1 failed.") {
		t.Errorf("prepare with a failure (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	if calls := f.recorded(); !slices.Equal(calls, []string{"prepare eden", "prepare "}) {
		t.Errorf("operations called: %q", calls)
	}
}

// OKR-3: status counts the recorded sessions and those that needed nothing
// from the player.
func TestStatusCountsSessions(t *testing.T) {
	dv := newDevice(t)
	f := &fakeExec{status: daemon.StatusResult{Sessions: []state.Session{
		{Adapter: "eden", Fetch: state.FetchOK, Upload: state.UploadSent, DurationMS: ptr(int64(7200000)), Unattended: true},
		{Adapter: "eden", Fetch: state.FetchNone, Upload: state.UploadSent},
		{Adapter: "lichii", Fetch: state.FetchOK, Upload: state.UploadNothing, Unattended: true},
	}}}
	if r := dv.runWith(f, "status"); r.code != 0 || !strings.Contains(r.stdout, "\n3 sessions, 2 without intervention.\n") {
		t.Errorf("status (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, c := range []struct {
		sessions []state.Session
		want     string
	}{
		{nil, "0 sessions, 0 without intervention.\n"},
		{[]state.Session{{Adapter: "eden", Fetch: state.FetchUnverified, Upload: state.UploadPending}}, "1 session, 0 without intervention.\n"},
	} {
		var out bytes.Buffer
		printStatus(&out, daemon.StatusResult{Sessions: c.sessions})
		if !strings.HasSuffix(out.String(), c.want) {
			t.Errorf("status of %d sessions:\n%s", len(c.sessions), out.String())
		}
	}
}

// E03-REQ-16, E03-REQ-17: syncsave status prints the catalogue in use, its
// origin and the emulators it made the Daemon find.
func TestStatusShowsTheCatalogue(t *testing.T) {
	dv := newDevice(t)
	f := &fakeExec{status: daemon.StatusResult{Catalog: daemon.CatalogResult{
		Version: 2, Origin: daemon.OriginReceived, EmbeddedVersion: 1,
		NewEmulators: []daemon.NewEmulator{{Adapter: "sample-fork", DisplayName: "Sample Fork", CatalogVersion: 2}},
	}}}
	r := dv.runWith(f, "status")
	if r.code != 0 || !strings.Contains(r.stdout, "\nCatalogue version 2 (received).\nNew: Sample Fork is now supported.\n") {
		t.Errorf("status (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	var out bytes.Buffer
	printStatus(&out, daemon.StatusResult{Catalog: daemon.CatalogResult{Version: 1, Origin: daemon.OriginEmbedded, EmbeddedVersion: 1, NewEmulators: []daemon.NewEmulator{}}})
	if s := out.String(); !strings.HasSuffix(s, "\nCatalogue version 1 (embedded).\n") || strings.Contains(s, "New:") {
		t.Errorf("status with the embedded catalogue:\n%s", s)
	}
}

// A save of an emulator no longer in the catalogue comes without a key
// from the local API; the CLI names it without printing an empty key.
func TestPrintWithoutAKey(t *testing.T) {
	var out bytes.Buffer
	failed := printSync(&out, daemon.SyncResult{Items: []daemon.SyncItem{{
		Adapter: "no-such-emulator", ProfileID: "p", State: daemon.StateFailed, Cause: daemon.CauseUnknownAdapter,
		Action: daemon.ActionNone, Error: "this emulator is no longer in the catalogue",
	}}})
	if !failed || !strings.Contains(out.String(), "no longer in the catalogue") || strings.Contains(out.String(), "(, , )") {
		t.Errorf("sync output %q", out.String())
	}
	out.Reset()
	printStatus(&out, daemon.StatusResult{Saves: []daemon.StatusSave{{Bindings: []daemon.StatusBinding{{
		Adapter: "no-such-emulator", ProfileID: "p", State: daemon.StateFailed, Cause: daemon.CauseUnknownAdapter,
	}}}}})
	if strings.Contains(out.String(), "(, , )") || !strings.Contains(out.String(), "no longer in the catalogue") {
		t.Errorf("status output %q", out.String())
	}
}
