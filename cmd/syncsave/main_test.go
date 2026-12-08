package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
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
	}
	for _, c := range cases {
		if r := dv.run("", c.args...); r.code != c.code {
			t.Errorf("%v: exit code %d, want %d (stderr %q)", c.args, r.code, c.code, r.stderr)
		}
	}
	if r := dv.run("", "help"); !strings.Contains(r.stdout, "syncsave scan") || !strings.Contains(r.stdout, "syncsave finish [<emulator>]") || !strings.Contains(r.stdout, "syncsave status") {
		t.Errorf("help: %q", r.stdout)
	}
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
	if r := dv.run("", "link", "yuzu", portable); r.code != 1 || !strings.Contains(r.stderr, "unknown emulator") {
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
		if r := dv.run("", cmd); r.code != 1 || !strings.Contains(r.stderr, "not enrolled") {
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
	if r := dv.run("", "push"); r.code != 0 || !strings.Contains(r.stdout, "2 sent, 0 written; 4 up to date") {
		t.Errorf("push through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "finish", "eden"); r.code != 0 || !strings.Contains(r.stdout, "4 up to date") {
		t.Errorf("finish through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "status"); r.code != 0 || strings.Count(r.stdout, "on this PC: up_to_date") != 4 {
		t.Errorf("status through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
	}
	if r := dv.run("", "link", "yuzu", t.TempDir()); r.code != 1 || !strings.Contains(r.stderr, "unknown emulator") {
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

// A save of an emulator no longer in the catalogue comes without a key
// from the local API; the CLI names it without printing an empty key.
func TestPrintWithoutAKey(t *testing.T) {
	var out bytes.Buffer
	failed := printSync(&out, daemon.SyncResult{Items: []daemon.SyncItem{{
		Adapter: "yuzu", ProfileID: "p", State: daemon.StateFailed, Cause: daemon.CauseUnknownAdapter,
		Action: daemon.ActionNone, Error: "this emulator is no longer in the catalogue",
	}}})
	if !failed || !strings.Contains(out.String(), "no longer in the catalogue") || strings.Contains(out.String(), "(, , )") {
		t.Errorf("sync output %q", out.String())
	}
	out.Reset()
	printStatus(&out, daemon.StatusResult{Saves: []daemon.StatusSave{{Bindings: []daemon.StatusBinding{{
		Adapter: "yuzu", ProfileID: "p", State: daemon.StateFailed, Cause: daemon.CauseUnknownAdapter,
	}}}}})
	if strings.Contains(out.String(), "(, , )") || !strings.Contains(out.String(), "no longer in the catalogue") {
		t.Errorf("status output %q", out.String())
	}
}
