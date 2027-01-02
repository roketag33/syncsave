//go:build updatetest && darwin

package updatetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// macEmulator is an application with a window, and macEyes says what is on the
// screen: how many windows of a process show, how many it keeps, hidden or not,
// and which process is in front.
const (
	macEmulator = `import AppKit
let app = NSApplication.shared
app.setActivationPolicy(.regular)
let window = NSWindow(contentRect: NSRect(x: 120, y: 120, width: 900, height: 600),
  styleMask: [.titled, .closable], backing: .buffered, defer: false)
window.title = "game"
window.makeKeyAndOrderFront(nil)
app.run()
`
	macEyes = `import AppKit
let args = CommandLine.arguments
if args[1] == "front" {
  print(NSWorkspace.shared.frontmostApplication?.processIdentifier ?? 0)
} else {
  let which: CGWindowListOption = args[1] == "shown" ? .optionOnScreenOnly : .optionAll
  let all = CGWindowListCopyWindowInfo(which, kCGNullWindowID) as? [[String: Any]] ?? []
  print(all.filter {
    let size = $0[kCGWindowBounds as String] as? [String: Double] ?? [:]
    return ($0[kCGWindowOwnerPID as String] as? Int) == Int(args[2]) && ($0[kCGWindowLayer as String] as? Int) == 0
      && size["Width"] ?? 0 > 300 && size["Height"] ?? 0 > 300
  }.count)
}
`
)

type macDesk struct {
	t    *testing.T
	dir  string
	eyes string
	app  int
	// open is how many windows SyncSave keeps while its own shows.
	open int
}

func (k *macDesk) bundle(emulator string) string { return filepath.Join(k.dir, emulator+".app") }

func (k *macDesk) exe(emulator string) string {
	return filepath.Join(k.bundle(emulator), "Contents", "MacOS", emulator)
}

// pid: ps does not write the accents of a path as they are.
func (k *macDesk) pid(emulator string) (int, error) {
	out, err := exec.Command("pgrep", "-x", emulator).Output()
	if err != nil {
		return 0, fmt.Errorf("no process %s: %w", emulator, err)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func (k *macDesk) see(what ...string) (int, error) {
	out, err := exec.Command(k.eyes, what...).Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func (k *macDesk) windows() (int, error) { return k.see("shown", strconv.Itoa(k.app)) }

func (k *macDesk) rests() bool { return false }

// views: a web view lives in its window, hidden or not: it is gone when SyncSave
// keeps fewer windows than while it showed. Its process is macOS's, which may
// keep an empty one for the next: what is left of them is told only.
func (k *macDesk) views() (int, error) {
	n, err := k.see("kept", strconv.Itoa(k.app))
	if err == nil && n < k.open {
		k.t.Logf("SyncSave keeps %d windows, %d while its own showed", n, k.open)
		n = 0
		out, _ := exec.Command("ps", "-axww", "-o", "pid=,etime=,time=,rss=,command=").Output()
		for line := range strings.Lines(string(out)) {
			if strings.Contains(line, "com.apple.WebKit.WebContent.xpc/") {
				k.t.Logf("a web process of macOS (pid, age, processor, KiB): %.60s", strings.TrimSpace(line))
			}
		}
	}
	return n, err
}

func (k *macDesk) inFront(emulator string) error {
	want := k.app
	if emulator != "" {
		pid, err := k.pid(emulator)
		if err != nil {
			return err
		}
		want = pid
	}
	front, err := k.see("front")
	if err == nil && emulator == "" && front == want && k.open == 0 {
		k.open, err = k.see("kept", strconv.Itoa(k.app))
	}
	if err == nil && front != want {
		name, _ := exec.Command("ps", "-o", "comm=", "-p", strconv.Itoa(front)).Output()
		err = fmt.Errorf("in front: %d %s, want %d", front, strings.TrimSpace(string(name)), want)
	}
	return err
}

// cpu reads the time ps gives, minutes:seconds.hundredths.
func (k *macDesk) cpu() time.Duration {
	k.t.Helper()
	out := tool(k.t, "ps", "-o", "time=", "-p", strconv.Itoa(k.app))
	minutes, seconds, _ := strings.Cut(out, ":")
	m, errM := strconv.Atoi(strings.TrimSpace(minutes))
	s, errS := strconv.ParseFloat(seconds, 64)
	if errM != nil || errS != nil {
		k.t.Fatalf("ps says %q", out)
	}
	return time.Duration(m)*time.Minute + time.Duration(s*float64(time.Second))
}

func (k *macDesk) enter() {
	k.t.Helper()
	tool(k.t, "osascript", "-e", `tell application "System Events" to key code 36`)
}

func (k *macDesk) openWindow() { tool(k.t, "open", macApp) }

func (k *macDesk) run(emulator string) { tool(k.t, "open", k.bundle(emulator)) }

func (k *macDesk) close(emulator string) {
	k.t.Helper()
	pid, err := k.pid(emulator)
	if err == nil {
		err = syscall.Kill(pid, syscall.SIGTERM)
	}
	if err != nil {
		k.t.Fatal(err)
	}
}

func (k *macDesk) picture(name string) { shot(k.t, name) }

// TestMacPlay: as TestPlayNSIS, on a Mac.
func TestMacPlay(t *testing.T) {
	current, _ := versions(t)
	installMac(t, current)
	k := &macDesk{t: t, dir: filepath.Join(t.TempDir(), "Mes émulateurs")}
	build := func(source, out string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "main.swift")
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		tool(t, "swiftc", "-o", out, file)
	}
	k.eyes = filepath.Join(t.TempDir(), "eyes")
	build(macEyes, k.eyes)
	for _, name := range []string{"eden", "melonDS"} {
		build(macEmulator, k.exe(name))
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>` + name + `</string>
<key>CFBundleIdentifier</key><string>app.syncsave.test.` + name + `</string>
<key>CFBundlePackageType</key><string>APPL</string></dict></plist>`
		if err := os.WriteFile(filepath.Join(k.bundle(name), "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = exec.Command("pkill", "-9", "-x", name).Run() })
	}
	d := newDevice(t, startService(t), macCLI, macState())
	tool(t, "open", "-g", "-j", macApp, "--args", "--background")
	d.becomes(t, current, 90*time.Second)
	app, _, err := only(macShell)
	if err != nil {
		t.Fatal(err)
	}
	k.app = app
	playTest(t, d, k, nil)
}
