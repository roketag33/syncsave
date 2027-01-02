//go:build updatetest && darwin

package updatetest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// init: started again under the name of an emulator, this program only runs.
func init() {
	if os.Getenv("SYNCSAVE_FAKE_EMULATOR") == "1" {
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
}

const (
	macApp   = "/Applications/SyncSave.app"
	macID    = "app.syncsave.desktop"
	macShell = macApp + "/Contents/MacOS/syncsave-desktop"
	macCLI   = macApp + "/Contents/MacOS/syncsave"
)

func macState() string {
	return filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "SyncSave")
}

func macAgent() string {
	return filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", macID+".plist")
}

func tool(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// running gives the command line of each process whose command begins with exe,
// by pid.
func running(exe string) (map[int]string, error) {
	out, err := exec.Command("ps", "-axww", "-o", "pid=,command=").Output()
	if err != nil {
		return nil, err
	}
	found := map[int]string{}
	for _, line := range strings.Split(string(out), "\n") {
		pid, command, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); err == nil && (command == exe || strings.HasPrefix(command, exe+" ")) {
			found[n] = command
		}
	}
	return found, nil
}

func only(exe string) (int, string, error) {
	found, err := running(exe)
	if err != nil {
		return 0, "", err
	}
	for pid, command := range found {
		if len(found) == 1 {
			return pid, command, nil
		}
	}
	return 0, "", fmt.Errorf("%d processes of %s", len(found), filepath.Base(exe))
}

func stopApp() {
	_ = exec.Command("launchctl", "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+macID).Run()
	for _, name := range []string{"syncsave-install", "syncsave-desktop", "syncsave"} {
		_ = exec.Command("pkill", "-9", "-x", name).Run()
	}
}

// shot keeps a picture of the screen for whoever reads the run.
func shot(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("UPDATE_SCREENSHOTS")
	if dir == "" {
		return
	}
	time.Sleep(3 * time.Second)
	if out, err := exec.Command("screencapture", "-x", filepath.Join(dir, name+".png")).CombinedOutput(); err != nil {
		t.Logf("no picture %s: %v: %s", name, err, out)
	}
}

// pages keeps a picture of the download page the Service shows for this
// release, in each language, and on a telephone.
func pages(t *testing.T, s *Service) {
	t.Helper()
	dir := os.Getenv("UPDATE_SCREENSHOTS")
	if dir == "" {
		return
	}
	for _, p := range []struct{ name, lang, size string }{
		{"page-fr", "fr", "1280,2600"}, {"page-en", "en", "1280,2600"}, {"page-es", "es", "1280,2600"}, {"page-fr-telephone", "fr", "500,3600"},
	} {
		cmd := exec.Command("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "--headless", "--hide-scrollbars", "--no-first-run",
			"--user-data-dir="+t.TempDir(), "--window-size="+p.size, "--screenshot="+filepath.Join(dir, p.name+".png"), s.URL+"/"+p.lang+"/download")
		if err := cmd.Start(); err != nil {
			t.Logf("no picture %s: %v", p.name, err)
			return
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(40 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
}

func attach(t *testing.T, image string) string {
	t.Helper()
	mount := filepath.Join("/Volumes", "SyncSave")
	tool(t, "hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mount, image)
	t.Cleanup(func() { _ = exec.Command("hdiutil", "detach", "-force", mount).Run() })
	return mount
}

// installMac puts the application of the disk image in Applications, as a
// player who drags its icon does, on a Mac where it never ran.
func installMac(t *testing.T, version string) {
	t.Helper()
	installMacFrom(t, input(t, "UPDATE_INSTALLER"), version)
}

func installMacFrom(t *testing.T, image, version string) {
	t.Helper()
	clean := func() {
		stopApp()
		for _, p := range []string{macApp, macState(), macAgent()} {
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	clean()
	t.Cleanup(func() {
		for _, log := range []string{"daemon.log", filepath.Join("app-update", "install.log")} {
			raw, _ := os.ReadFile(filepath.Join(macState(), log))
			t.Logf("%s:\n%s", log, raw)
		}
		out, _ := exec.Command("ps", "-axww", "-o", "pid,ppid,command").Output()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "yncsave") || strings.Contains(line, "yncSave") {
				t.Log(line)
			}
		}
		clean()
	})
	mount := attach(t, image)
	if to, err := os.Readlink(filepath.Join(mount, "Applications")); err != nil || to != "/Applications" {
		t.Fatalf("the image does not lead to Applications: %q, %v", to, err)
	}
	tool(t, "ditto", filepath.Join(mount, "SyncSave.app"), macApp)
	tool(t, "hdiutil", "detach", mount)
	if v := macVersion(t); v != version {
		t.Fatalf("the installed application says %s, want %s", v, version)
	}
}

func macVersion(t *testing.T) string {
	t.Helper()
	return tool(t, "plutil", "-extract", "CFBundleShortVersionString", "raw", macApp+"/Contents/Info.plist")
}

// dock reports whether the application is in the Dock.
func dock() (bool, error) {
	out, err := exec.Command("lsappinfo", "info", "-only", "ApplicationType", macID).Output()
	switch {
	case err != nil:
		return false, err
	case bytes.Contains(out, []byte("Foreground")):
		return true, nil
	case bytes.Contains(out, []byte("UIElement")):
		return false, nil
	}
	return false, fmt.Errorf("lsappinfo says %q", out)
}

func waitDock(t *testing.T, want bool) {
	t.Helper()
	waitFor(t, fmt.Sprintf("the Dock (%v)", want), 30*time.Second, func() error {
		if got, err := dock(); err != nil || got != want {
			return fmt.Errorf("in the Dock: %v, %v", got, err)
		}
		return nil
	})
}

// waitFront waits until the window of the application is before the others.
func waitFront(t *testing.T) {
	t.Helper()
	waitFor(t, "the application in front", 30*time.Second, func() error {
		front, err := exec.Command("lsappinfo", "front").Output()
		if err != nil {
			return err
		}
		out, err := exec.Command("lsappinfo", "info", "-only", "bundleID", strings.TrimSpace(string(front))).Output()
		if err == nil && !bytes.Contains(out, []byte(macID)) {
			err = fmt.Errorf("in front: %s", out)
		}
		return err
	})
}

// enrol links a state folder to an account of s, a new one for player "", and
// returns the player.
func enrol(t *testing.T, s *Service, stateDir, player string) string {
	t.Helper()
	args := []string{"enroll", "--device-name", "mac test"}
	if player != "" {
		args = append(args, "--player", player)
	}
	out := s.admin(t, args...)
	value := func(key string) string {
		m := regexp.MustCompile(`(?m)^` + key + `: (\S+)$`).FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("admin enroll printed no %s", key)
		}
		return m[1]
	}
	cli(t, value("device_token")+"\n", "enroll", "--state-dir", stateDir, "--server", s.URL, "--token-file", "-")
	return value("player_id")
}

func cli(t *testing.T, stdin string, args ...string) {
	t.Helper()
	cmd := exec.Command(macCLI, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("syncsave %s: %v: %s", args[0], err, out)
	}
}

// TestMacInstall: what a player does. The application opened from the disk
// image neither starts with the session nor updates; dragged to Applications it
// does, without a window nor a place in the Dock; it finds the save of an
// emulator by itself, sends it, and receives another one once the emulator is
// closed, never before (INV-3).
func TestMacInstall(t *testing.T) {
	current, _ := versions(t)
	installMac(t, current)
	s := startService(t)
	s.publish(t, nil)

	pages(t, s)

	// From the disk image.
	mount := attach(t, input(t, "UPDATE_INSTALLER"))
	tool(t, "open", mount)
	shot(t, "1-image-disque")
	d := &Device{service: s, stateDir: macState()}
	player := enrol(t, s, macState(), "")
	tool(t, "open", filepath.Join(mount, "SyncSave.app"))
	d.becomes(t, current, 90*time.Second)
	d.update(t, "check", "disabled", "update_app_misplaced")
	d.update(t, "apply", "disabled", "update_app_misplaced")
	shot(t, "2-ouverte-depuis-l-image")
	if _, err := os.Stat(macAgent()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the application of the disk image starts with the session: %v", err)
	}
	stopApp()
	tool(t, "hdiutil", "detach", "-force", mount)

	// A game saved before the application came.
	card := filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "DuckStation", "memcards", "Invented Quest (Europe)_1.mcd")
	if err := os.MkdirAll(filepath.Dir(card), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(filepath.Dir(card))) })
	write := func(p, content string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(content string) error {
		raw, err := os.ReadFile(card)
		if err == nil && string(raw) != content {
			err = fmt.Errorf("the save holds %q, want %q", raw, content)
		}
		return err
	}
	write(card, "progress 1")

	// From Applications.
	tool(t, "open", macApp)
	d.becomes(t, current, 90*time.Second)
	waitDock(t, true)
	waitFront(t)
	shot(t, "3-fenetre")
	waitFor(t, "the agent of the session", 30*time.Second, func() error {
		_, err := os.Stat(macAgent())
		return err
	})
	tool(t, "plutil", "-lint", macAgent())
	if _, err := d.call(http.MethodPost, "/v1/scan"); err != nil {
		t.Fatal(err)
	}
	d.sync(t)
	stopApp()

	// The session starts.
	tool(t, "launchctl", "bootstrap", "gui/"+strconv.Itoa(os.Getuid()), macAgent())
	d.becomes(t, current, 90*time.Second)
	if _, command, err := only(macShell); err != nil || !strings.Contains(command, "--background") {
		t.Fatalf("started with the session as %q, %v", command, err)
	}
	waitDock(t, false)
	shot(t, "4-au-repos")

	// Another device goes on with the game while the emulator is open here.
	other := filepath.Join(t.TempDir(), "state")
	folder := filepath.Join(t.TempDir(), "DuckStation")
	copied := filepath.Join(folder, "memcards", filepath.Base(card))
	if err := os.MkdirAll(filepath.Dir(copied), 0o755); err != nil {
		t.Fatal(err)
	}
	write(copied, "progress 1")
	enrol(t, s, other, player)
	cli(t, "", "link", "--state-dir", other, "duckstation", folder)
	cli(t, "", "sync", "--state-dir", other)
	emulator := fakeEmulator(t, "DuckStation")
	write(copied, "progress 2")
	cli(t, "", "sync", "--state-dir", other)
	for range 3 {
		if _, err := d.call(http.MethodPost, "/v1/sync"); err != nil {
			t.Fatal(err)
		}
		if err := holds("progress 1"); err != nil {
			t.Fatalf("under the open emulator: %v", err)
		}
		time.Sleep(4 * time.Second)
	}
	emulator()
	waitFor(t, "the save of the other device", time.Minute, func() error { return holds("progress 2") })

	// Opened again while it runs: its window comes back, and no second one.
	tool(t, "open", macApp)
	waitDock(t, true)
	waitFront(t)
	if _, _, err := only(macShell); err != nil {
		t.Fatal(err)
	}
	shot(t, "5-rouverte")
}

// fakeEmulator runs an application of this name; the function returned closes
// it.
func fakeEmulator(t *testing.T, name string) func() {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), name+".app", "Contents", "MacOS", name)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, exe, self, 0o755)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "SYNCSAVE_FAKE_EMULATOR=1")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	closed := false
	end := func() {
		if !closed {
			closed = true
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}
	t.Cleanup(end)
	waitFor(t, name, 10*time.Second, func() error { _, _, err := only(exe); return err })
	return end
}

// nothingLeft: an update leaves only the application in Applications.
func nothingLeft(t *testing.T) {
	t.Helper()
	waitFor(t, "the end of the install", 30*time.Second, func() error {
		left, err := filepath.Glob("/Applications/.SyncSave*")
		if err != nil || len(left) > 0 {
			return fmt.Errorf("left: %v, %v", left, err)
		}
		return nil
	})
}

// TestMacUpdate: a player asks for the version N+1; the application closes,
// comes back with its window, and its state and saves are as they were. Both are
// signed with one key: macOS sees the same application in both.
func TestMacUpdate(t *testing.T) {
	current, next := versions(t)
	installMacFrom(t, input(t, "UPDATE_SIGNED_INSTALLER"), current)
	signedAs := requirement(t)
	if strings.Contains(signedAs, "cdhash") || !strings.Contains(signedAs, macID) {
		t.Fatalf("the requirement only names this version: %s", signedAs)
	}
	s := startService(t)
	d := newDevice(t, s, macCLI, macState())
	tool(t, "open", macApp)
	d.waitDaemon(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	old, _, err := only(macShell)
	if err != nil {
		t.Fatal(err)
	}
	d.refusesForgeries(t, releasesign.KindDesktop, current, next, macShell, macCLI)

	// Never under a game.
	closeGame := fakeEmulator(t, "DuckStation")
	d.update(t, "apply", "postponed", "update_game_running")
	closeGame()
	d.update(t, "apply", "installed", "")
	d.becomes(t, next, 3*time.Minute)
	waitFor(t, "the application started again", time.Minute, func() error {
		pid, command, err := only(macShell)
		if err == nil && (pid == old || strings.Contains(command, "--background")) {
			err = fmt.Errorf("the application is %d %q", pid, command)
		}
		return err
	})
	waitDock(t, true)
	if v := macVersion(t); v != next {
		t.Fatalf("the installed application says %s, want %s", v, next)
	}
	tool(t, "codesign", "--verify", "--deep", "--strict", macApp)
	if now := requirement(t); now != signedAs {
		t.Fatalf("macOS sees another application after the update:\n%s\n%s", signedAs, now)
	}
	nothingLeft(t)
	shot(t, "6-apres-mise-a-jour")
	d.unchanged(t, before, "after the update")
	d.worksAfter(t)
}

// TestMacAutomatic: nobody looks at the window; the version N+1 installs by
// itself and the application comes back without a window.
func TestMacAutomatic(t *testing.T) {
	current, next := versions(t)
	installMac(t, current)
	s := startService(t)
	s.publish(t, nil)
	d := newDevice(t, s, macCLI, macState())
	tool(t, "open", "-g", "-j", macApp, "--args", "--background")
	d.becomes(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	d.becomes(t, next, 6*time.Minute)
	waitFor(t, "the application at rest", time.Minute, func() error {
		_, command, err := only(macShell)
		if err == nil && !strings.Contains(command, "--background") {
			err = fmt.Errorf("the application shows its window: %q", command)
		}
		return err
	})
	waitDock(t, false)
	nothingLeft(t)
	d.unchanged(t, before, "after the automatic update")
	d.worksAfter(t)
}

// TestMacRollback: a version whose application does not start leaves the one
// before, which runs again, tells it, and still updates to a good one.
func TestMacRollback(t *testing.T) {
	current, next := versions(t)
	installMac(t, current)
	s := startService(t)
	good := os.Getenv("UPDATE_RELEASE_DIR")
	t.Setenv("UPDATE_RELEASE_DIR", input(t, "UPDATE_BROKEN_DIR"))
	s.publish(t, nil)
	d := newDevice(t, s, macCLI, macState())
	tool(t, "open", macApp)
	d.waitDaemon(t, current, 90*time.Second)
	d.sync(t)
	before := d.durable(t)
	old, _, err := only(macShell)
	if err != nil {
		t.Fatal(err)
	}
	app := digest(t, macShell)
	d.update(t, "apply", "installed", "")
	waitFor(t, "the version before", 4*time.Minute, func() error {
		pid, _, err := only(macShell)
		if err == nil && pid == old {
			err = errors.New("the application did not stop yet")
		}
		if err != nil {
			return err
		}
		_, err = os.Stat(filepath.Join(macState(), "app-update", "failed.json"))
		return err
	})
	d.becomes(t, current, 90*time.Second)
	if digest(t, macShell) != app || macVersion(t) != current {
		t.Fatal("the application is not the one before")
	}
	nothingLeft(t)
	waitFor(t, "the failure told", time.Minute, func() error {
		st, err := d.call(http.MethodGet, "/v1/status")
		if err != nil {
			return err
		}
		if f, _ := st["update_failure"].(map[string]any); f == nil || f["code"] != "update_install_failed" {
			return fmt.Errorf("update_failure = %v", st["update_failure"])
		}
		return nil
	})
	d.unchanged(t, before, "after the version before came back")

	t.Setenv("UPDATE_RELEASE_DIR", good)
	s.publish(t, nil)
	d.update(t, "apply", "installed", "")
	d.becomes(t, next, 3*time.Minute)
	nothingLeft(t)
	d.worksAfter(t)
}

// requirement is what macOS keeps of the application with an access.
func requirement(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("codesign", "-d", "-r-", macApp).Output()
	_, req, found := strings.Cut(string(out), "designated => ")
	if err != nil || !found {
		t.Fatalf("no requirement: %v %q", err, out)
	}
	return strings.TrimSpace(req)
}

// allowDocuments answers for the player, as macOS notes it: the application
// installed now may read Documents. Only the machines of the CI let a program
// write there.
func allowDocuments(t *testing.T) {
	t.Helper()
	blob := filepath.Join(t.TempDir(), "requirement")
	cmd := exec.Command("csreq", "-r-", "-b", blob)
	cmd.Stdin = strings.NewReader(requirement(t))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("csreq: %v: %s", err, out)
	}
	raw, err := os.ReadFile(blob)
	if err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(os.Getenv("HOME"), "Library", "Application Support", "com.apple.TCC", "TCC.db")
	tool(t, "sudo", "sqlite3", db, fmt.Sprintf("INSERT OR REPLACE INTO access (service, client, client_type, auth_value, auth_reason, auth_version, csreq, flags) "+
		"VALUES ('kTCCServiceSystemPolicyDocumentsFolder', '%s', 0, 2, 2, 1, X'%x', 0);", macID, raw))
	_ = exec.Command("killall", "tccd").Run()
}

// TestMacFolders: RetroArch keeps its saves in Documents, which macOS shows only
// once the player allowed it. While it waits for them, the Daemon answers; an
// access given to a version signed with the key of SyncSave stays after an
// update, one given to an ad hoc version does not.
func TestMacFolders(t *testing.T) {
	current, next := versions(t)
	root := filepath.Join(os.Getenv("HOME"), "Documents", "RetroArch")
	reset := func() {
		_ = exec.Command("tccutil", "reset", "SystemPolicyDocumentsFolder", macID).Run()
		_ = exec.Command("killall", "UserNotificationCenter").Run()
	}
	for _, c := range []struct {
		name, installer string
		asksAgain       bool
	}{{"signed", "UPDATE_SIGNED_INSTALLER", false}, {"adhoc", "UPDATE_INSTALLER", true}} {
		t.Run(c.name, func(t *testing.T) {
			installMacFrom(t, input(t, c.installer), current)
			reset()
			t.Cleanup(reset)
			s := startService(t)
			d := newDevice(t, s, macCLI, macState())
			if err := os.MkdirAll(filepath.Join(root, "saves", "Snes9x"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(root) })
			// sees waits until the scan waits for the player, or finds RetroArch.
			sees := func(when string, waits bool) {
				t.Helper()
				waitFor(t, when, time.Minute, func() error {
					asked := time.Now()
					st, err := d.call(http.MethodGet, "/v1/status")
					if err != nil {
						return err
					}
					if took := time.Since(asked); took > 10*time.Second {
						t.Fatalf("%s: the Daemon took %s to answer", when, took)
					}
					res, err := d.call(http.MethodPost, "/v1/scan")
					if err != nil {
						return err
					}
					found := strings.Contains(fmt.Sprint(res["emulators"]), "retroarch-snes9x")
					if waiting := res["folder_access"] == "waiting"; waiting != waits || found == waits {
						return fmt.Errorf("waiting %v (status %v), RetroArch found %v, denied %v", waiting, st["folder_access"], found, res["denied_emulators"])
					}
					return nil
				})
			}
			start := func() {
				t.Helper()
				tool(t, "open", "-g", "-j", macApp, "--args", "--background")
				d.becomes(t, current, 90*time.Second)
			}
			start()
			sees("macOS asks", true)
			shot(t, "7-question-"+c.name)
			stopApp()
			reset()
			allowDocuments(t)
			start()
			sees("the access is given", false)
			s.publish(t, nil)
			d.update(t, "apply", "installed", "")
			d.becomes(t, next, 3*time.Minute)
			sees("after the update", c.asksAgain)
			shot(t, "8-acces-apres-mise-a-jour-"+c.name)
		})
	}
}
