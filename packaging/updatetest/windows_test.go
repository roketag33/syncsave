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
