//go:build updatetest && linux

package updatetest

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/releasesign"
)

func command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// processes returns the processes whose executable has this base name and
// whose environment holds env, by pid with the path of their executable.
func processes(base, env string) map[int]string {
	out := map[int]string{}
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, dir := range dirs {
		exe, err := os.Readlink(filepath.Join(dir, "exe"))
		if err != nil || filepath.Base(strings.TrimSuffix(exe, " (deleted)")) != base {
			continue
		}
		vars, err := os.ReadFile(filepath.Join(dir, "environ"))
		if err != nil || (env != "" && !bytes.Contains(append([]byte{0}, vars...), []byte("\x00"+env+"\x00"))) {
			continue
		}
		var pid int
		if _, err := fmt.Sscanf(filepath.Base(dir), "%d", &pid); err == nil {
			out[pid] = exe
		}
	}
	return out
}

// TestDaemonAlone, E04-REQ-134: the archive installed by its script runs
// under the systemd manager of the user; once updated, the Daemon stops by
// itself and systemd starts the new binary.
func TestDaemonAlone(t *testing.T) {
	current, next := versions(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	pkg := t.TempDir()
	command(t, "tar", "-xzf", input(t, "UPDATE_DAEMON_ARCHIVE"), "-C", pkg, "--strip-components=1")

	s := startService(t)
	d := newDevice(t, s, filepath.Join(pkg, "syncsave"), filepath.Join(home, ".local", "state", "syncsave"))
	t.Cleanup(func() {
		out, _ := exec.Command("journalctl", "--user", "-u", "syncsave.service", "--no-pager", "-n", "60").CombinedOutput()
		t.Logf("journal of the Daemon:\n%s", out)
		_ = exec.Command("systemctl", "--user", "disable", "--now", "syncsave.service").Run()
	})
	t.Log(command(t, filepath.Join(pkg, "install-daemon.sh")))
	bin := filepath.Join(home, ".local", "bin", "syncsave")
	d.waitDaemon(t, current, 30*time.Second)
	d.sync(t)
	before := d.durable(t)
	mainPID := func() string {
		return strings.TrimSpace(command(t, "systemctl", "--user", "show", "-p", "MainPID", "--value", "syncsave.service"))
	}
	oldPID := mainPID()

	d.refusesForgeries(t, releasesign.KindDaemon, current, next, bin)
	if mainPID() != oldPID {
		t.Fatal("the Daemon restarted after a refused update")
	}
	d.update(t, "apply", "installed", "")
	d.waitDaemon(t, next, 60*time.Second)
	if pid := mainPID(); pid == oldPID || pid == "0" {
		t.Fatalf("systemd did not start a new Daemon: process %s, then %s", oldPID, pid)
	}
	if digest(t, bin) != digest(t, publishedFile(t, releasesign.KindDaemon)) {
		t.Fatal("the installed Daemon is not the published file")
	}
	if got := command(t, bin, "version"); !strings.HasPrefix(got, "syncsave/"+next+" ") {
		t.Fatalf("the installed Daemon says %q", got)
	}
	d.unchanged(t, before, "after the update")
	d.worksAfter(t)
}

// appSession is a player whose home holds the AppImage N.
type appSession struct {
	home, app, stateDir, marker, cli string
	d                                *Device
	start                            func(command string)
	logout                           func()
}

const shell, daemon = "syncsave-desktop", "syncsave"

func extractAppImage(t *testing.T, image string) string {
	t.Helper()
	dir := t.TempDir()
	// A published file has no right to be run: a player gives it.
	copied := filepath.Join(dir, "app.AppImage")
	copyFile(t, copied, image, 0o755)
	cmd := exec.Command(copied, "--appimage-extract")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("extract: %v: %.500s", err, out)
	}
	return filepath.Join(dir, "squashfs-root", "usr", "bin")
}

func newAppSession(t *testing.T, s *Service) *appSession {
	t.Helper()
	home := t.TempDir()
	stateDir := filepath.Join(home, ".local", "state", "syncsave")
	app := filepath.Join(home, "Applications", "SyncSave.AppImage")
	if err := os.MkdirAll(filepath.Dir(app), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, app, input(t, "UPDATE_APPIMAGE"), 0o755)
	cli := filepath.Join(extractAppImage(t, app), "syncsave")

	d := newDevice(t, s, cli, stateDir)

	// Only the system and the display of the session: nothing that would
	// tell the application where its Daemon or its state is.
	var env []string
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(v, "=")
		switch name {
		case "PATH", "DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "LANG", "USER", "LOGNAME":
			env = append(env, v)
		}
	}
	env = append(env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
	marker := "HOME=" + home
	logPath := filepath.Join(home, "app.log")
	start := func(command string) {
		t.Helper()
		log, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		cmd := exec.Command("sh", "-c", "exec "+command)
		cmd.Env, cmd.Stdout, cmd.Stderr, cmd.Dir = env, log, log, home
		// Its own session, as a desktop starts an application.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { _ = cmd.Wait() }()
	}
	// The end of the session: every process of the player is stopped.
	logout := func() {
		for _, name := range []string{shell, daemon} {
			for pid := range processes(name, marker) {
				_ = syscall.Kill(pid, syscall.SIGTERM)
			}
		}
	}
	t.Cleanup(func() {
		logout()
		for _, name := range []string{logPath, filepath.Join(stateDir, "daemon.log")} {
			raw, _ := os.ReadFile(name)
			t.Logf("%s:\n%s", filepath.Base(name), raw)
		}
		time.Sleep(time.Second)
	})
	return &appSession{home: home, app: app, stateDir: stateDir, marker: marker, cli: cli, d: d, start: start, logout: logout}
}

// TestAutomaticAppImage: as TestAutomaticNSIS, from an AppImage.
func TestAutomaticAppImage(t *testing.T) {
	current, next := versions(t)
	s := startService(t)
	s.publish(t, nil)
	p := newAppSession(t, s)
	p.start(p.app + " --background")
	p.d.becomes(t, current, 60*time.Second)
	p.d.sync(t)
	before := p.d.durable(t)
	p.d.becomes(t, next, 6*time.Minute)
	waitFor(t, "one application without a window", 30*time.Second, func() error {
		all, hidden := len(processes(shell, p.marker)), len(processes(shell, "SYNCSAVE_RESTARTED_HIDDEN=1"))
		if all != 1 || hidden != 1 {
			return fmt.Errorf("%d applications, %d without a window", all, hidden)
		}
		return nil
	})
	if digest(t, p.app) != digest(t, publishedFile(t, releasesign.KindDesktop)) {
		t.Fatal("the AppImage of the player is not the published file")
	}
	p.d.unchanged(t, before, "after the automatic update")
	p.d.worksAfter(t)
}

// TestAppImage, E04-REQ-133: the application runs from an AppImage of the
// player and launches its Daemon; the update replaces the AppImage, the
// application starts itself again with the new Daemon, and so does the next
// session, started by the autostart entry of the application.
func TestAppImage(t *testing.T) {
	current, next := versions(t)
	s := startService(t)
	p := newAppSession(t, s)
	home, app, cli, marker, d, start, logout := p.home, p.app, p.cli, p.marker, p.d, p.start, p.logout
	extract := func(image string) string { return extractAppImage(t, image) }

	start(app)
	d.waitDaemon(t, current, 60*time.Second)
	d.sync(t)
	before := d.durable(t)
	running := func(when string) (int, string) {
		t.Helper()
		shells, daemons := processes(shell, marker), processes(daemon, marker)
		if len(shells) != 1 || len(daemons) != 1 {
			t.Fatalf("%s: applications %v, Daemons %v, want one of each", when, shells, daemons)
		}
		for pid, exe := range daemons {
			return pid, exe
		}
		return 0, ""
	}
	oldPID, _ := running("version " + current)
	// The application that runs is the one built as N+1.
	runsNext := func(when string) {
		t.Helper()
		newPID, exe := running(when)
		if newPID == oldPID {
			t.Fatalf("%s: the Daemon is still the old process", when)
		}
		published := filepath.Join(extract(publishedFile(t, releasesign.KindDesktop)), shell)
		for pid := range processes(shell, marker) {
			if digest(t, fmt.Sprintf("/proc/%d/exe", pid)) != digest(t, published) {
				t.Fatalf("%s: the running application is not the one of the published AppImage", when)
			}
		}
		if digest(t, published) == digest(t, filepath.Join(filepath.Dir(cli), shell)) {
			t.Fatal("both versions hold the same application: the test proves nothing")
		}
		t.Logf("%s: Daemon %s runs from %s", when, next, exe)
	}

	d.refusesForgeries(t, releasesign.KindDesktop, current, next, app)
	d.update(t, "apply", "installed", "")
	published := publishedFile(t, releasesign.KindDesktop)
	if digest(t, app) != digest(t, published) {
		t.Fatal("the AppImage of the player is not the published file")
	}
	if fi, err := os.Stat(app); err != nil {
		t.Fatal(err)
	} else if fi.Mode().Perm()&0o111 != 0o111 {
		t.Fatalf("the new AppImage cannot be run: %v", fi.Mode())
	}
	for _, left := range []string{app + ".new", app + ".old"} {
		if _, err := os.Lstat(left); err == nil {
			t.Errorf("%s is left behind", filepath.Base(left))
		}
	}
	d.waitDaemon(t, next, 60*time.Second)
	// The old mount goes with its last process.
	waitFor(t, "the end of the old version", 30*time.Second, func() error {
		if n, m := len(processes(shell, marker)), len(processes(daemon, marker)); n != 1 || m != 1 {
			return fmt.Errorf("%d applications, %d Daemons", n, m)
		}
		return nil
	})
	runsNext("after the update")
	if len(processes(shell, "SYNCSAVE_RESTARTED_HIDDEN=0")) != 1 {
		t.Error("the application did not come back with its window")
	}
	d.unchanged(t, before, "after the update")

	// The next session, through the entry the application wrote.
	logout()
	waitFor(t, "the end of the session", 30*time.Second, func() error {
		if n := len(processes(shell, marker)) + len(processes(daemon, marker)); n > 0 {
			return fmt.Errorf("%d processes left", n)
		}
		return nil
	})
	entries, _ := filepath.Glob(filepath.Join(home, ".config", "autostart", "*.desktop"))
	if len(entries) != 1 {
		t.Fatalf("want one autostart entry, found %d", len(entries))
	}
	raw, err := os.ReadFile(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	line := ""
	for _, l := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(l, "Exec="); ok {
			line = rest
		}
	}
	if !strings.Contains(line, app) {
		t.Fatalf("the autostart entry starts %q", line)
	}
	start(line)
	d.waitDaemon(t, next, 60*time.Second)
	runsNext("in the next session")
	d.unchanged(t, before, "in the next session")
	d.worksAfter(t)
}
