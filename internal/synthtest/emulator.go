package synthtest

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The fake emulator is the test binary itself, copied under the name of an
// emulator: it notes its arguments beside its copy, then waits until it is told
// to close.

const (
	emulatorOpened = "opened.json"
	emulatorClose  = "close"
	emulatorClosed = "closed"
)

// ActAsEmulator makes this process the fake emulator when it was started under
// the name given, and then never returns. TestMain calls it first.
func ActAsEmulator(name string) {
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(strings.TrimSuffix(filepath.Base(exe), ".exe"), name) {
		return
	}
	dir := filepath.Dir(exe)
	raw, _ := json.Marshal(os.Args[1:])
	tmp := filepath.Join(dir, emulatorOpened+".tmp")
	if os.WriteFile(tmp, raw, 0o644) != nil || os.Rename(tmp, filepath.Join(dir, emulatorOpened)) != nil {
		os.Exit(3)
	}
	for range 1200 {
		if os.Remove(filepath.Join(dir, emulatorClose)) == nil {
			_ = os.WriteFile(filepath.Join(dir, emulatorClosed), nil, 0o644)
			os.Exit(0)
		}
		time.Sleep(50 * time.Millisecond)
	}
	os.Exit(4)
}

// Emulator is a fake emulator installed in a folder.
type Emulator struct {
	// Exe is its executable, Program what a player opens: the application on
	// macOS, else the executable.
	Exe, Program string
}

// InstallEmulator copies this test binary under the name of an emulator, in dir,
// inside an application on macOS.
func InstallEmulator(t testing.TB, goos, dir, name string) Emulator {
	t.Helper()
	e := Emulator{Exe: filepath.Join(dir, name)}
	switch goos {
	case "windows":
		e.Exe += ".exe"
	case "darwin":
		app := filepath.Join(dir, name+".app")
		e.Exe = filepath.Join(app, "Contents", "MacOS", name)
		writeFiles(t, filepath.Join(app, "Contents"), map[string]string{"Info.plist": `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>` + name + `</string>
<key>CFBundleIdentifier</key><string>app.syncsave.test.` + name + `</string>
<key>CFBundlePackageType</key><string>APPL</string><key>LSBackgroundOnly</key><true/></dict></plist>`})
		e.Program = app
	}
	if e.Program == "" {
		e.Program = e.Exe
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(e.Exe), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(e.Exe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return e
}

// Opened waits until the emulator has started and returns its arguments.
func (e Emulator) Opened(t testing.TB) []string {
	t.Helper()
	p := filepath.Join(filepath.Dir(e.Exe), emulatorOpened)
	for range 600 {
		if raw, err := os.ReadFile(p); err == nil {
			_ = os.Remove(p)
			var args []string
			if err := json.Unmarshal(raw, &args); err != nil {
				t.Fatal(err)
			}
			return args
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the emulator did not start")
	return nil
}

// Started reports whether the emulator started since Opened last told.
func (e Emulator) Started() bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(e.Exe), emulatorOpened))
	return err == nil
}

// Close tells the emulator to close and waits until it did: it was alive.
func (e Emulator) Close(t testing.TB) {
	t.Helper()
	dir := filepath.Dir(e.Exe)
	if err := os.WriteFile(filepath.Join(dir, emulatorClose), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for range 600 {
		if os.Remove(filepath.Join(dir, emulatorClosed)) == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the emulator was not alive")
}
