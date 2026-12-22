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
}

// processes returns the running processes of an installed executable.
func processes(exe string) ([]process, error) {
	raw, err := powershell("ConvertTo-Json -Compress -InputObject @(Get-CimInstance Win32_Process -Filter \"Name = '" +
		filepath.Base(exe) + "'\" | Select-Object ProcessId, ExecutablePath)")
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

// TestNSIS, E04-REQ-132: the application installed by the installer N runs
// with its Daemon; the update launches the installer N+1, which stops both,
// replaces them and starts the application again.
func TestNSIS(t *testing.T) {
	current, next := versions(t)
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		t.Fatal("LOCALAPPDATA is not set")
	}
	if out, err := exec.Command(input(t, "UPDATE_INSTALLER"), "/S").CombinedOutput(); err != nil {
		t.Fatalf("the installer %s failed: %v: %s", current, err, out)
	}
	dir := filepath.Join(local, "syncsave-desktop")
	app, daemon := filepath.Join(dir, "syncsave-desktop.exe"), filepath.Join(dir, "syncsave.exe")
	for _, f := range []string{app, daemon} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("not installed: %v", err)
		}
	}
	stateDir := filepath.Join(local, "SyncSave")

	s := startService(t)
	d := newDevice(t, s, daemon, stateDir)
	start := exec.Command(app)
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
		raw, _ := os.ReadFile(filepath.Join(stateDir, "daemon.log"))
		t.Logf("daemon.log:\n%s", raw)
		for _, name := range []string{"syncsave-desktop.exe", "syncsave.exe"} {
			_ = exec.Command("taskkill", "/F", "/IM", name).Run()
		}
	})
	d.waitDaemon(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	one := func(exe string) (int, error) {
		found, err := processes(exe)
		if err != nil {
			return 0, err
		}
		if len(found) != 1 {
			return 0, fmt.Errorf("%d processes of %s", len(found), filepath.Base(exe))
		}
		return found[0].ProcessID, nil
	}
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
	if pid, err := one(app); err != nil || pid != oldApp {
		t.Fatalf("the application did not stay as it was after a refused update: %d, then %d, %v", oldApp, pid, err)
	}
	d.update(t, "apply", "installed", "")

	d.waitDaemon(t, next, 3*time.Minute)
	waitFor(t, "the application started again", time.Minute, func() error {
		pid, err := one(app)
		if err == nil && pid == oldApp {
			err = errors.New("the application is still the old process")
		}
		return err
	})
	if pid, err := one(daemon); err != nil || pid == oldDaemon {
		t.Fatalf("the Daemon is not one new process: %d, then %d, %v", oldDaemon, pid, err)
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
