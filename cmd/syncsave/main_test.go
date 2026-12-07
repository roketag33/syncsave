package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
		{[]string{"enroll", "--server", "http://127.0.0.1:1"}, 2},
		{[]string{"daemon", "--listen", "0.0.0.0:47820"}, 2},
		{[]string{"daemon", "--listen", ":47820"}, 2},
	}
	for _, c := range cases {
		if r := dv.run("", c.args...); r.code != c.code {
			t.Errorf("%v: exit code %d, want %d (stderr %q)", c.args, r.code, c.code, r.stderr)
		}
	}
	if r := dv.run("", "help"); !strings.Contains(r.stdout, "syncsave scan") {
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

	if r := dv.run("", "push"); r.code != 1 || !strings.Contains(r.stderr, "not enrolled") {
		t.Errorf("push before enrolment (code %d): %s", r.code, r.stderr)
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
	if r.code != 0 || !strings.Contains(r.stdout, "4 pushed, 0 up to date, 0 conflicts, 0 failed.") {
		t.Errorf("push (code %d):\n%s%s", r.code, r.stdout, r.stderr)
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
	if r := dv.run("", "push"); r.code != 0 || !strings.Contains(r.stdout, "4 pushed") {
		t.Errorf("push through the daemon (code %d): %s %s", r.code, r.stdout, r.stderr)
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
