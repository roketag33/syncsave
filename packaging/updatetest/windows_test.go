//go:build updatetest && windows

package updatetest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/roketag33/syncsave/internal/core/releasesign"
)

func powershell(script string) (string, error) {
	cmd := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script)
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		err = fmt.Errorf("%w: %s", err, ee.Stderr)
	}
	return strings.TrimSpace(string(out)), err
}

type process struct {
	ProcessID      int    `json:"ProcessId"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

// processes returns the running processes of an installed executable.
func processes(exe string) ([]process, error) {
	raw, err := powershell("ConvertTo-Json -Compress -InputObject @(Get-CimInstance Win32_Process -Filter \"Name = '" +
		filepath.Base(exe) + "'\" | Select-Object ProcessId, ExecutablePath, CommandLine)")
	if err != nil {
		return nil, err
	}
	var all, out []process
	if err := json.Unmarshal([]byte(raw), &all); err != nil {
		return nil, fmt.Errorf("%w: %s", err, raw)
	}
	for _, p := range all {
		if strings.EqualFold(p.ExecutablePath, exe) {
			out = append(out, p)
		}
	}
	return out, nil
}

func fileVersion(t *testing.T, exe string) string {
	t.Helper()
	v, err := powershell("(Get-Item -LiteralPath '" + exe + "').VersionInfo.ProductVersion")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// installed is the application of the installer N on this machine.
type installed struct{ app, daemon, stateDir string }

func install(t *testing.T, version string) installed {
	t.Helper()
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		t.Fatal("LOCALAPPDATA is not set")
	}
	if out, err := exec.Command(input(t, "UPDATE_INSTALLER"), "/S").CombinedOutput(); err != nil {
		t.Fatalf("the installer %s failed: %v: %s", version, err, out)
	}
	dir := filepath.Join(local, "syncsave-desktop")
	in := installed{app: filepath.Join(dir, "syncsave-desktop.exe"), daemon: filepath.Join(dir, "syncsave.exe"),
		stateDir: filepath.Join(local, "SyncSave")}
	for _, f := range []string{in.app, in.daemon} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("not installed: %v", err)
		}
	}
	return in
}

// start runs the application; the test stops it, and its Daemon, at its end.
func (in installed) start(t *testing.T, args ...string) {
	t.Helper()
	start := exec.Command(in.app, args...)
	// The current folder of the test is not the one of a player's session,
	// and a folder in use would be one more thing the installer cannot move.
	start.Dir = os.Getenv("USERPROFILE")
	if err := start.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = start.Wait() }()
	t.Cleanup(func() {
		out, _ := powershell("Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'syncsave|setup|explorer' } | " +
			"Format-Table -AutoSize ProcessId, ParentProcessId, SessionId, Name, CommandLine | Out-String -Width 220")
		t.Logf("processes at the end:\n%s", out)
		raw, _ := os.ReadFile(filepath.Join(in.stateDir, "daemon.log"))
		t.Logf("daemon.log:\n%s", raw)
		for _, name := range []string{"syncsave-desktop.exe", "syncsave.exe"} {
			_ = exec.Command("taskkill", "/F", "/IM", name).Run()
		}
	})
}

// one returns the only process of an installed executable.
func one(exe string) (process, error) {
	found, err := processes(exe)
	if err != nil {
		return process{}, err
	}
	if len(found) != 1 {
		return process{}, fmt.Errorf("%d processes of %s", len(found), filepath.Base(exe))
	}
	return found[0], nil
}

// TestAutomaticNSIS: the application started with the session, which nobody
// looks at, finds the version N+1, installs it without a gesture and comes
// back without a window.
func TestAutomaticNSIS(t *testing.T) {
	current, next := versions(t)
	in := install(t, current)
	if v := fileVersion(t, in.app); v != current {
		t.Fatalf("the installed application says %s, want %s", v, current)
	}
	// A throwaway machine: what TestNSIS left goes.
	if err := os.RemoveAll(in.stateDir); err != nil {
		t.Fatal(err)
	}
	s := startService(t)
	s.publish(t, nil)
	d := newDevice(t, s, in.daemon, in.stateDir)
	in.start(t, "--background")
	d.becomes(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	old, err := one(in.app)
	if err != nil {
		t.Fatal(err)
	}
	d.becomes(t, next, 6*time.Minute)
	waitFor(t, "the application started again", time.Minute, func() error {
		now, err := one(in.app)
		switch {
		case err != nil:
			return err
		case now.ProcessID == old.ProcessID:
			return errors.New("the application is still the old process")
		case !strings.Contains(now.CommandLine, "--background"):
			return fmt.Errorf("the application shows its window: %s", now.CommandLine)
		}
		return nil
	})
	if v := fileVersion(t, in.app); v != next {
		t.Fatalf("the installed application says %s, want %s", v, next)
	}
	d.unchanged(t, before, "after the automatic update")
	d.worksAfter(t)
}

// TestNSIS, E04-REQ-132: the application installed by the installer N runs
// with its Daemon; the update launches the installer N+1, which stops both,
// replaces them and starts the application again.
func TestNSIS(t *testing.T) {
	current, next := versions(t)
	in := install(t, current)
	app, daemon, stateDir := in.app, in.daemon, in.stateDir

	s := startService(t)
	d := newDevice(t, s, daemon, stateDir)
	in.start(t)
	d.waitDaemon(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	oldApp, err := one(app)
	if err != nil {
		t.Fatal(err)
	}
	oldDaemon, err := one(daemon)
	if err != nil {
		t.Fatal(err)
	}
	if v := fileVersion(t, app); v != current {
		t.Fatalf("the installed application says %s, want %s", v, current)
	}

	d.refusesForgeries(t, releasesign.KindDesktop, current, next, app, daemon)
	if pid, err := one(app); err != nil || pid.ProcessID != oldApp.ProcessID {
		t.Fatalf("the application did not stay as it was after a refused update: %d, then %d, %v", oldApp.ProcessID, pid.ProcessID, err)
	}
	d.update(t, "apply", "installed", "")

	d.waitDaemon(t, next, 3*time.Minute)
	waitFor(t, "the application started again", time.Minute, func() error {
		pid, err := one(app)
		if err == nil && pid.ProcessID == oldApp.ProcessID {
			err = errors.New("the application is still the old process")
		}
		if err == nil && strings.Contains(pid.CommandLine, "--background") {
			err = errors.New("the application came back without its window")
		}
		return err
	})
	if pid, err := one(daemon); err != nil || pid.ProcessID == oldDaemon.ProcessID {
		t.Fatalf("the Daemon is not one new process: %d, then %d, %v", oldDaemon.ProcessID, pid.ProcessID, err)
	}
	if v := fileVersion(t, app); v != next {
		t.Fatalf("the installed application says %s, want %s", v, next)
	}
	out, err := exec.Command(daemon, "version").Output()
	if err != nil || !strings.HasPrefix(string(out), "syncsave/"+next+" ") {
		t.Fatalf("the installed Daemon says %q, %v", out, err)
	}
	d.unchanged(t, before, "after the update")
	d.worksAfter(t)
}

// holder is a program that is not SyncSave and reads an installed file as a
// scanner does: nobody else may write, rename or remove it meanwhile.
type holder struct {
	cmd     *exec.Cmd
	release string
}

func hold(t *testing.T, file string) *holder {
	t.Helper()
	dir := t.TempDir()
	h := &holder{release: filepath.Join(dir, "release")}
	held := filepath.Join(dir, "held")
	h.cmd = exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+
		"$f = [IO.File]::Open('"+file+"', 'Open', 'Read', 'Read'); New-Item '"+held+"' | Out-Null; "+
		"while (-not (Test-Path '"+h.release+"')) { Start-Sleep -Milliseconds 100 }; $f.Dispose(); Start-Sleep -Seconds 900")
	h.cmd.Dir = dir
	if err := h.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = h.cmd.Wait(); close(ended) }()
	t.Cleanup(func() { _ = h.cmd.Process.Kill(); <-ended })
	waitFor(t, "a program that reads "+filepath.Base(file), time.Minute, func() error {
		_, err := os.Stat(held)
		return err
	})
	return h
}

func (h *holder) letGo(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(h.release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// lives fails when the installer closed the program.
func (h *holder) lives(t *testing.T) {
	t.Helper()
	p, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(h.cmd.Process.Pid))
	if err == nil {
		defer windows.CloseHandle(p)
		var ev uint32
		if ev, err = windows.WaitForSingleObject(p, 0); err == nil && ev == uint32(windows.WAIT_TIMEOUT) {
			return
		}
	}
	t.Fatalf("the installer closed a program that is not SyncSave (%v)", err)
}

// holdAfter holds file as soon as the process pid ends: a scanner that comes
// while the installer works.
func holdAfter(t *testing.T, pid int, file string) (held <-chan error, letGo func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	done, release := make(chan error, 1), make(chan struct{})
	go func() {
		defer windows.CloseHandle(p)
		_, _ = windows.WaitForSingleObject(p, windows.INFINITE)
		f, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
		done <- err
		if err == nil {
			<-release
			_ = windows.CloseHandle(f)
		}
	}()
	var once bool
	letGo = func() {
		if !once {
			once = true
			close(release)
		}
	}
	t.Cleanup(letGo)
	return done, letGo
}

// asDaemon runs the installer N+1 as every Daemon since 0.3.0 does for an
// update nobody asked, and returns its exit code.
func asDaemon(t *testing.T) (code int, took time.Duration) {
	t.Helper()
	cmd := exec.Command(publishedFile(t, releasesign.KindDesktop), "/S", "/R", "/ARGS", "--background")
	cmd.Dir = os.Getenv("USERPROFILE")
	start := time.Now()
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), time.Since(start)
}

// atRest is the application N without a window, with its Daemon, on an enrolled device.
type atRest struct {
	installed
	s      *Service
	d      *Device
	whole  [2]string
	before durable
}

func rest(t *testing.T, current string) *atRest {
	t.Helper()
	r := &atRest{installed: install(t, current)}
	if err := os.RemoveAll(r.stateDir); err != nil {
		t.Fatal(err)
	}
	r.whole = r.digests(t)
	r.s = startService(t)
	r.d = newDevice(t, r.s, r.daemon, r.stateDir)
	r.start(t, "--background")
	r.d.becomes(t, current, 90*time.Second)
	r.d.sync(t)
	r.before = r.d.durable(t)
	return r
}

func (in installed) digests(t *testing.T) [2]string {
	t.Helper()
	return [2]string{digest(t, in.app), digest(t, in.daemon)}
}

// running returns the processes of the application and of its Daemon.
func (in installed) running(t *testing.T) [2]int {
	t.Helper()
	var out [2]int
	for i, exe := range []string{in.app, in.daemon} {
		p, err := one(exe)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = p.ProcessID
	}
	return out
}

// TestHeldNSIS: another program reads the application while the version N+1
// installs. The installer waits for it and closes nothing but SyncSave.
func TestHeldNSIS(t *testing.T) {
	current, next := versions(t)
	r := rest(t, current)

	// For good: nothing is closed, not even SyncSave.
	first := r.running(t)
	h := hold(t, r.app)
	code, took := asDaemon(t)
	t.Logf("held for good: the installer ended with the code %d after %s", code, took)
	h.lives(t)
	if code == 0 {
		t.Fatal("the installer says it replaced a file it could not touch")
	}
	if took < 10*time.Second {
		t.Errorf("it gave up after %s", took)
	}
	if now := r.running(t); now != first {
		t.Fatalf("SyncSave was closed for nothing: %v, then %v", first, now)
	}
	if r.digests(t) != r.whole {
		t.Fatal("the version in place changed")
	}

	// For a moment: the player asks, the installer waits, then installs.
	r.s.publish(t, nil)
	r.d.update(t, "apply", "installed", "")
	time.Sleep(8 * time.Second)
	h.lives(t)
	h.letGo(t)
	r.d.waitDaemon(t, next, 3*time.Minute)
	h.lives(t)
	if v := fileVersion(t, r.app); v != next {
		t.Fatalf("the installed application says %s, want %s", v, next)
	}
	waitFor(t, "the application started again", time.Minute, func() error {
		_, err := one(r.app)
		return err
	})
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(r.app), "*.old")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	r.d.unchanged(t, r.before, "after the update")
	r.d.worksAfter(t)
}

// TestInterruptedNSIS: a program takes a file of SyncSave once the installer
// of an update nobody asked closed the application, and keeps it. The version
// N is whole, comes back without a window, and tells the failure; it does not
// try again at once.
func TestInterruptedNSIS(t *testing.T) {
	current, next := versions(t)
	r := rest(t, current)
	first := r.running(t)
	held, letGo := holdAfter(t, first[0], r.daemon)
	r.s.publish(t, nil)
	r.d.update(t, "check", "available", "")
	select {
	case err := <-held:
		if err != nil {
			t.Fatalf("the Daemon file could not be held in time: %v", err)
		}
	case <-time.After(6 * time.Minute):
		t.Fatal("the update did not start by itself")
	}
	waitFor(t, "the version in place to come back", 3*time.Minute, func() error {
		app, err := one(r.app)
		switch {
		case err != nil:
			return err
		case app.ProcessID == first[0]:
			return errors.New("the application did not stop")
		case !strings.Contains(app.CommandLine, "--background"):
			return fmt.Errorf("the application shows its window: %s", app.CommandLine)
		}
		return nil
	})
	if r.digests(t) != r.whole {
		t.Fatal("the version in place is not whole")
	}
	r.d.becomes(t, current, 90*time.Second)
	// The Daemon that comes back looks for the version again at its start.
	waitFor(t, "the failure told", time.Minute, func() error {
		st, err := r.d.call("GET", "/v1/status")
		if err != nil {
			return err
		}
		f, _ := st["update_failure"].(map[string]any)
		u, _ := st["update"].(map[string]any)
		if f["code"] != "update_install_failed" || f["version"] != next || u["available_version"] != next {
			return fmt.Errorf("update_failure %v, update %v", f, u)
		}
		return nil
	})
	r.d.unchanged(t, r.before, "after the update that gave up")

	// The same installer, launched again too soon by a Daemon that does not
	// know it failed (0.4.0), leaves at once and closes nothing.
	second := r.running(t)
	code, took := asDaemon(t)
	t.Logf("too soon: the installer ended with the code %d after %s", code, took)
	if now := r.running(t); code == 0 || took > 15*time.Second || now != second {
		t.Fatalf("code %d after %s, processes %v then %v", code, took, second, now)
	}

	// The player who asks for it gets it, once the file is free.
	letGo()
	r.d.update(t, "apply", "installed", "")
	r.d.waitDaemon(t, next, 3*time.Minute)
	r.d.unchanged(t, r.before, "after the update")
	r.d.worksAfter(t)
}
