package muos

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func buildArchive(t *testing.T, o Options) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	if err := Build(&buf, o); err != nil {
		t.Fatalf("Build: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	return zr
}

func readEntry(t *testing.T, f *zip.File) []byte {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("open %s: %v", f.Name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %s: %v", f.Name, err)
	}
	return data
}

// E06-REQ-05, E06-REQ-06: the archive holds the application folder and the
// boot hook only, with the right modes and the service address.
func TestBuildArchiveContent(t *testing.T) {
	zr := buildArchive(t, Options{
		Binary:    []byte("\x7fELF fake binary"),
		Version:   "1.2.3",
		ServerURL: "https://syncsave.test",
	})

	want := map[string]os.FileMode{
		AppDir + "/mux_launch.sh":              0o755,
		AppDir + "/syncsave":                   0o755,
		AppDir + "/syncsave.conf":              0o644,
		AppDir + "/hooks/retroarch-wrapper.sh": 0o755,
		AppDir + "/hooks/halt-wrapper.sh":      0o755,
		AppDir + "/VERSION":                    0o644,
		InitScript:                             0o755,
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if !strings.HasPrefix(f.Name, AppDir+"/") && f.Name != InitScript {
			t.Errorf("entry %q lies outside the application folder and the boot hook", f.Name)
		}
		if strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "..") || strings.Contains(f.Name, `\`) {
			t.Errorf("entry %q is not a clean relative path", f.Name)
		}
		mode, ok := want[f.Name]
		if !ok {
			t.Errorf("unexpected entry %q", f.Name)
			continue
		}
		if got := f.Mode().Perm(); got != mode {
			t.Errorf("%s: mode %o, want %o", f.Name, got, mode)
		}
		data := readEntry(t, f)
		if f.Name != AppDir+"/syncsave" && bytes.Contains(data, []byte("\r")) {
			t.Errorf("%s holds a carriage return", f.Name)
		}
		switch f.Name {
		case AppDir + "/syncsave.conf":
			conf := string(data)
			for _, line := range []string{
				"server=https://syncsave.test\n",
				"pair_url=https://syncsave.test/pair\n",
				"retroarch_bin=/usr/bin/retroarch\n",
				"halt_script=/opt/muos/script/system/halt.sh\n",
			} {
				if !strings.Contains(conf, line) {
					t.Errorf("syncsave.conf lacks %q:\n%s", line, conf)
				}
			}
			if strings.Contains(conf, "{{") {
				t.Errorf("syncsave.conf holds template code:\n%s", conf)
			}
		case AppDir + "/VERSION":
			if string(data) != "1.2.3\n" {
				t.Errorf("VERSION = %q", data)
			}
		}
	}
	if len(names) != len(want) {
		sort.Strings(names)
		t.Errorf("entries = %v, want the %d expected", names, len(want))
	}
}

func TestBuildIsReproducible(t *testing.T) {
	o := Options{Binary: []byte("bin"), Version: "1", ServerURL: "https://syncsave.test"}
	var a, b bytes.Buffer
	if err := Build(&a, o); err != nil {
		t.Fatal(err)
	}
	if err := Build(&b, o); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("two builds of the same inputs differ")
	}
}

func TestBuildPairURL(t *testing.T) {
	zr := buildArchive(t, Options{
		Binary:    []byte("bin"),
		Version:   "1",
		ServerURL: "http://127.0.0.1:8080/",
		PairURL:   "https://account.syncsave.test/pair",
	})
	for _, f := range zr.File {
		if f.Name != AppDir+"/syncsave.conf" {
			continue
		}
		conf := string(readEntry(t, f))
		if !strings.Contains(conf, "server=http://127.0.0.1:8080\n") ||
			!strings.Contains(conf, "pair_url=https://account.syncsave.test/pair\n") {
			t.Errorf("syncsave.conf:\n%s", conf)
		}
	}
}

func TestBuildRefusesBadOptions(t *testing.T) {
	ok := Options{Binary: []byte("bin"), Version: "1", ServerURL: "https://syncsave.test"}
	cases := map[string]func(*Options){
		"empty server":        func(o *Options) { o.ServerURL = "" },
		"http remote host":    func(o *Options) { o.ServerURL = "http://syncsave.test" },
		"other scheme":        func(o *Options) { o.ServerURL = "ftp://syncsave.test" },
		"no host":             func(o *Options) { o.ServerURL = "https://" },
		"server with newline": func(o *Options) { o.ServerURL = "https://syncsave.test\nretroarch_bin=/bin/sh" },
		"http pair URL":       func(o *Options) { o.PairURL = "http://syncsave.test/pair" },
		"empty binary":        func(o *Options) { o.Binary = nil },
		"empty version":       func(o *Options) { o.Version = " " },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o := ok
			mutate(&o)
			if err := Build(io.Discard, o); err == nil {
				t.Error("Build accepted the options")
			}
		})
	}
}

// E06-REQ-20, E06-REQ-23: the wrapper prepares before the game, never blocks
// its launch, keeps RetroArch's exit code and finishes after the game.
func TestRetroArchWrapper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrapper is a POSIX shell script")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this host")
	}
	app := t.TempDir()
	logPath := filepath.Join(app, "calls.log")
	write := func(name string, data []byte) string {
		t.Helper()
		p := filepath.Join(app, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	wrapper := write("hooks/retroarch-wrapper.sh", retroarchWrapper)
	write("syncsave", []byte(`#!/bin/sh
echo "$*" >> "$SYNCSAVE_APP_DIR/calls.log"
if [ "$1" = console ] && [ "$2" = gate ]; then
	exit 1
fi
exit 0
`))
	fakeRA := write("fake-retroarch", []byte(`#!/bin/sh
echo "retroarch $*" >> "$SYNCSAVE_APP_DIR/calls.log"
exit 3
`))

	cmd := exec.Command(sh, wrapper, "-L", "core.so", "game.sfc")
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_RETROARCH_REAL="+fakeRA)
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("wrapper exit = %v, want RetroArch's code 3", err)
	}

	want := []string{"console gate retroarch", "retroarch -L core.so game.sfc", "finish retroarch"}
	var lines []string
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, _ := os.ReadFile(logPath)
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		if len(lines) >= len(want) || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %q, want %q", lines, want)
	}
}

// posixShell returns sh, or skips the test on a host without one.
func posixShell(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the scripts are POSIX shell scripts")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this host")
	}
	return sh
}

// writeFile writes data at p, its folders included.
func writeFile(t *testing.T, p string, data []byte, mode os.FileMode) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

// readLines returns the lines of the file at p, none when it is absent.
func readLines(p string) []string {
	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

// Followup review of story 6.1, INV-3, E06-REQ-06: the boot hook binds the
// real RetroArch then the wrapper, once. A second run never writes to
// run/real/retroarch (it would write through the bind into the real
// RetroArch) and never binds again, even when /proc/mounts does not show
// the bind under the path of the script (a path with a space); a hook half
// placed is undone; a configuration with CRLF line endings still names the
// RetroArch binary. mount and umount are fakes that record their calls.
func TestInitScriptBindsOnceAndNeverWritesThroughTheHook(t *testing.T) {
	sh := posixShell(t)
	root := t.TempDir()
	app := filepath.Join(root, "My Apps", "SyncSave")
	ra := filepath.Join(root, "usr bin", "retroarch")
	realPath := filepath.Join(app, "run", "real", "retroarch")
	wrapper := filepath.Join(app, "hooks", "retroarch-wrapper.sh")
	logPath := filepath.Join(root, "calls.log")
	fakeBin := filepath.Join(root, "fakebin")
	writeFile(t, wrapper, []byte(lf(string(retroarchWrapper))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	writeFile(t, filepath.Join(app, "syncsave.conf"), []byte("server=https://syncsave.test\r\nretroarch_bin="+ra+"\r\n"), 0o644)
	writeFile(t, filepath.Join(fakeBin, "mount"), []byte(`#!/bin/sh
echo "mount $*" >> "$SYNCSAVE_TEST_LOG"
if [ "$3" = "${SYNCSAVE_TEST_FAIL:-}" ]; then
	exit 1
fi
exit 0
`), 0o755)
	writeFile(t, filepath.Join(fakeBin, "umount"), []byte(`#!/bin/sh
echo "umount $*" >> "$SYNCSAVE_TEST_LOG"
`), 0o755)
	script := writeFile(t, filepath.Join(root, "init", "syncsave-init.sh"), []byte(lf(string(initScript))), 0o755)

	run := func(fail string) []string {
		t.Helper()
		_ = os.Remove(logPath)
		cmd := exec.Command(sh, script)
		cmd.Env = append(os.Environ(), "PATH="+fakeBin+":"+os.Getenv("PATH"), "SYNCSAVE_APP_DIR="+app,
			"SYNCSAVE_TEST_LOG="+logPath, "SYNCSAVE_TEST_FAIL="+fail)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("init script: %v\n%s", err, out)
		}
		return readLines(logPath)
	}
	realContent := []byte("\x7fELF the real RetroArch")
	bindReal := "mount --bind " + ra + " " + realPath
	bindWrapper := "mount --bind " + wrapper + " " + ra

	// First boot: both binds, in that order.
	writeFile(t, ra, realContent, 0o755)
	if got := run(""); strings.Join(got, "|") != bindReal+"|"+bindWrapper {
		t.Errorf("first run: calls %q", got)
	}
	if info, err := os.Stat(realPath); err != nil || info.Size() != 0 {
		t.Errorf("run/real/retroarch after the first run: %v, %v", info, err)
	}

	// Hook in place: run/real/retroarch shows the real RetroArch through the
	// bind. Nothing is bound, nothing is written into it.
	writeFile(t, realPath, realContent, 0o755)
	if got := run(""); len(got) != 0 {
		t.Errorf("second run: calls %q, want none", got)
	}
	if got, _ := os.ReadFile(realPath); !bytes.Equal(got, realContent) {
		t.Errorf("the second run wrote %q through the bind into the real RetroArch", got)
	}

	// The declared RetroArch already is the wrapper: the wrapper is never
	// bound onto run/real/retroarch.
	writeFile(t, realPath, nil, 0o755)
	writeFile(t, ra, []byte(lf(string(retroarchWrapper))), 0o755)
	if got := run(""); len(got) != 0 {
		t.Errorf("wrapper already in place: calls %q, want none", got)
	}

	// The wrapper cannot be bound: the real RetroArch is unbound again.
	writeFile(t, ra, realContent, 0o755)
	if got := run(ra); strings.Join(got, "|") != bindReal+"|"+bindWrapper+"|umount "+realPath {
		t.Errorf("failed second bind: calls %q", got)
	}
}

// Followup review of story 6.1: a wrapper whose real RetroArch is the
// wrapper itself stops at once instead of starting itself without end.
func TestRetroArchWrapperRefusesItself(t *testing.T) {
	sh := posixShell(t)
	app := t.TempDir()
	logPath := filepath.Join(app, "calls.log")
	wrapper := writeFile(t, filepath.Join(app, "hooks", "retroarch-wrapper.sh"), []byte(lf(string(retroarchWrapper))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	loop := writeFile(t, filepath.Join(app, "run", "real", "retroarch"), []byte(lf(string(retroarchWrapper))), 0o755)
	cmd := exec.Command(sh, wrapper, "game.sfc")
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_RETROARCH_REAL="+loop)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Errorf("wrapper exit = %v, want 1", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the wrapper started itself without end")
	}
	if got := readLines(logPath); len(got) != 0 {
		t.Errorf("calls %q, want none", got)
	}
}

// Followup review of story 6.1: the launcher starts the daemon in the
// background each time (a daemon that finds the lock taken exits), even
// when a pid file left by an earlier boot names a live process, then the
// console screens; from a folder whose path holds a space.
func TestMuxLaunchStartsTheDaemonAndTheScreens(t *testing.T) {
	sh := posixShell(t)
	app := filepath.Join(t.TempDir(), "My Apps", "SyncSave")
	logPath := filepath.Join(app, "calls.log")
	script := writeFile(t, filepath.Join(app, "mux_launch.sh"), []byte(lf(string(muxLaunch))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$* $SYNCSAVE_APP_DIR\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	writeFile(t, filepath.Join(app, "run", "daemon.pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	cmd := exec.Command(sh, script)
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mux_launch.sh: %v\n%s", err, out)
	}
	want := map[string]bool{"daemon " + app: true, "console " + app: true}
	var got []string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		got = readLines(logPath)
		if len(got) >= len(want) || time.Now().After(deadline) {
			break
		}
	}
	if len(got) != len(want) || !want[got[0]] || !want[got[1]] || got[0] == got[1] {
		t.Errorf("calls %q, want the daemon and the console, from %q", got, app)
	}
	if _, err := os.Stat(filepath.Join(app, "state", "daemon.log")); err != nil {
		t.Errorf("daemon log in the application folder: %v", err)
	}
}

func TestEmbeddedScripts(t *testing.T) {
	scripts := map[string][]byte{
		"mux_launch.sh":              muxLaunch,
		"init/syncsave-init.sh":      initScript,
		"hooks/retroarch-wrapper.sh": retroarchWrapper,
		"hooks/halt-wrapper.sh":      haltWrapper,
	}
	for name, data := range scripts {
		if !bytes.HasPrefix(data, []byte("#!/bin/sh\n")) && !bytes.HasPrefix(data, []byte("#!/bin/sh\r\n")) {
			t.Errorf("%s does not start with #!/bin/sh", name)
		}
	}
	for _, header := range []string{"\n# HELP:", "\n# ICON:"} {
		if !bytes.Contains(muxLaunch, []byte(header)) {
			t.Errorf("mux_launch.sh lacks the %q header", strings.TrimSpace(header))
		}
	}
}

// waitLines polls the file at p until it holds at least n lines or five
// seconds pass, and returns its lines.
func waitLines(p string, n int) []string {
	var lines []string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		lines = readLines(p)
		if len(lines) >= n || time.Now().After(deadline) {
			return lines
		}
	}
}

// E06-REQ-39: the boot hook starts the background daemon, only for an
// enrolled console (the daemon itself checks), its journal in the
// application folder; from a folder whose path holds a space.
func TestInitScriptStartsTheDaemonIfEnrolled(t *testing.T) {
	sh := posixShell(t)
	root := t.TempDir()
	app := filepath.Join(root, "My Apps", "SyncSave")
	logPath := filepath.Join(app, "calls.log")
	fakeBin := filepath.Join(root, "fakebin")
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	writeFile(t, filepath.Join(app, "syncsave.conf"), []byte("retroarch_bin="+filepath.Join(root, "absent")+"\nhalt_script=\n"), 0o644)
	writeFile(t, filepath.Join(fakeBin, "mount"), []byte("#!/bin/sh\necho \"mount $*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	script := writeFile(t, filepath.Join(root, "init", "syncsave-init.sh"), []byte(lf(string(initScript))), 0o755)

	cmd := exec.Command(sh, script)
	cmd.Env = append(os.Environ(), "PATH="+fakeBin+":"+os.Getenv("PATH"), "SYNCSAVE_APP_DIR="+app)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init script: %v\n%s", err, out)
	}
	if got := waitLines(logPath, 1); strings.Join(got, "|") != "daemon --if-enrolled" {
		t.Errorf("calls %q, want the daemon started with --if-enrolled only", got)
	}
	if _, err := os.Stat(filepath.Join(app, "state", "daemon.log")); err != nil {
		t.Errorf("daemon log in the application folder: %v", err)
	}
}

// E06-REQ-35, INV-3, E06-REQ-06: the boot hook binds the real shutdown
// script then the halt wrapper, once, with the same witnesses as the
// RetroArch hook: a second run never writes to run/real/halt and never
// binds again, the wrapper is never bound onto itself, a hook half placed
// is undone, and an empty halt_script (the last value wins, CRLF lines)
// places no hook. mount and umount are fakes that record their calls.
func TestInitScriptBindsTheHaltWrapperOnce(t *testing.T) {
	sh := posixShell(t)
	root := t.TempDir()
	app := filepath.Join(root, "My Apps", "SyncSave")
	halt := filepath.Join(root, "opt muos", "halt.sh")
	realPath := filepath.Join(app, "run", "real", "halt")
	wrapper := filepath.Join(app, "hooks", "halt-wrapper.sh")
	conf := filepath.Join(app, "syncsave.conf")
	logPath := filepath.Join(root, "calls.log")
	fakeBin := filepath.Join(root, "fakebin")
	writeFile(t, wrapper, []byte(lf(string(haltWrapper))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	// No RetroArch at the declared path: only the shutdown hook is bound.
	absentRA := filepath.Join(root, "absent", "retroarch")
	writeFile(t, conf, []byte("retroarch_bin="+absentRA+"\r\nhalt_script="+halt+"\r\n"), 0o644)
	writeFile(t, filepath.Join(fakeBin, "mount"), []byte(`#!/bin/sh
echo "mount $*" >> "$SYNCSAVE_TEST_LOG"
if [ "$3" = "${SYNCSAVE_TEST_FAIL:-}" ]; then
	exit 1
fi
exit 0
`), 0o755)
	writeFile(t, filepath.Join(fakeBin, "umount"), []byte(`#!/bin/sh
echo "umount $*" >> "$SYNCSAVE_TEST_LOG"
`), 0o755)
	script := writeFile(t, filepath.Join(root, "init", "syncsave-init.sh"), []byte(lf(string(initScript))), 0o755)

	run := func(fail string) []string {
		t.Helper()
		_ = os.Remove(logPath)
		cmd := exec.Command(sh, script)
		cmd.Env = append(os.Environ(), "PATH="+fakeBin+":"+os.Getenv("PATH"), "SYNCSAVE_APP_DIR="+app,
			"SYNCSAVE_TEST_LOG="+logPath, "SYNCSAVE_TEST_FAIL="+fail)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("init script: %v\n%s", err, out)
		}
		return readLines(logPath)
	}
	realContent := []byte("#!/bin/sh\n# the real muOS shutdown script\n")
	bindReal := "mount --bind " + halt + " " + realPath
	bindWrapper := "mount --bind " + wrapper + " " + halt

	// First boot: both binds, in that order.
	writeFile(t, halt, realContent, 0o755)
	if got := run(""); strings.Join(got, "|") != bindReal+"|"+bindWrapper {
		t.Errorf("first run: calls %q", got)
	}
	if info, err := os.Stat(realPath); err != nil || info.Size() != 0 {
		t.Errorf("run/real/halt after the first run: %v, %v", info, err)
	}

	// Hook in place: run/real/halt shows the real script through the bind.
	// Nothing is bound, nothing is written into it.
	writeFile(t, realPath, realContent, 0o755)
	if got := run(""); len(got) != 0 {
		t.Errorf("second run: calls %q, want none", got)
	}
	if got, _ := os.ReadFile(realPath); !bytes.Equal(got, realContent) {
		t.Errorf("the second run wrote %q through the bind into the real shutdown script", got)
	}

	// The declared shutdown script already is the wrapper: the wrapper is
	// never bound onto run/real/halt.
	writeFile(t, realPath, nil, 0o755)
	writeFile(t, halt, []byte(lf(string(haltWrapper))), 0o755)
	if got := run(""); len(got) != 0 {
		t.Errorf("wrapper already in place: calls %q, want none", got)
	}

	// The wrapper cannot be bound: the real script is unbound again.
	writeFile(t, halt, realContent, 0o755)
	if got := run(halt); strings.Join(got, "|") != bindReal+"|"+bindWrapper+"|umount "+realPath {
		t.Errorf("failed second bind: calls %q", got)
	}

	// An empty halt_script, given last, places no hook.
	if err := os.Remove(realPath); err != nil {
		t.Fatal(err)
	}
	writeFile(t, conf, []byte("retroarch_bin="+absentRA+"\r\nhalt_script="+halt+"\r\nhalt_script=\r\n"), 0o644)
	if got := run(""); len(got) != 0 {
		t.Errorf("empty halt_script: calls %q, want none", got)
	}
	if _, err := os.Stat(realPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty halt_script: run/real/halt exists (%v)", err)
	}
}

// E06-REQ-36, E06-REQ-37: the halt wrapper runs syncsave shutdown, then
// hands over to the real shutdown script with its arguments, whose exit
// code it keeps.
func TestHaltWrapperRunsShutdownThenTheRealScript(t *testing.T) {
	sh := posixShell(t)
	app := filepath.Join(t.TempDir(), "My Apps", "SyncSave")
	logPath := filepath.Join(app, "calls.log")
	wrapper := writeFile(t, filepath.Join(app, "hooks", "halt-wrapper.sh"), []byte(lf(string(haltWrapper))), 0o755)
	// syncsave fails: the shutdown goes on all the same.
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\nexit 1\n"), 0o755)
	realHalt := writeFile(t, filepath.Join(app, "run", "real", "halt"), []byte("#!/bin/sh\necho \"halt $*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\nexit 7\n"), 0o755)

	cmd := exec.Command(sh, wrapper, "poweroff", "now")
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_HALT_REAL="+realHalt)
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("wrapper exit = %v, want the real script's code 7", err)
	}
	want := []string{"shutdown", "halt poweroff now"}
	if got := readLines(logPath); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls %q, want %q", got, want)
	}
}

// Same guard as the RetroArch wrapper: a halt wrapper whose real script is
// the wrapper itself stops at once.
func TestHaltWrapperRefusesItself(t *testing.T) {
	sh := posixShell(t)
	app := t.TempDir()
	logPath := filepath.Join(app, "calls.log")
	wrapper := writeFile(t, filepath.Join(app, "hooks", "halt-wrapper.sh"), []byte(lf(string(haltWrapper))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	loop := writeFile(t, filepath.Join(app, "run", "real", "halt"), []byte(lf(string(haltWrapper))), 0o755)
	cmd := exec.Command(sh, wrapper)
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_HALT_REAL="+loop)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Errorf("wrapper exit = %v, want 1", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the halt wrapper started itself without end")
	}
	if got := readLines(logPath); len(got) != 0 {
		t.Errorf("calls %q, want none", got)
	}
}

// The power-off is never blocked: without a real shutdown script, the
// wrapper still sends the saves, then exits 0.
func TestHaltWrapperExitsZeroWithoutTheRealScript(t *testing.T) {
	sh := posixShell(t)
	app := t.TempDir()
	logPath := filepath.Join(app, "calls.log")
	wrapper := writeFile(t, filepath.Join(app, "hooks", "halt-wrapper.sh"), []byte(lf(string(haltWrapper))), 0o755)
	writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	for name, real := range map[string]string{
		"missing": filepath.Join(app, "run", "real", "halt"),
		"empty":   writeFile(t, filepath.Join(app, "run", "real", "empty"), nil, 0o644),
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(logPath)
			cmd := exec.Command(sh, wrapper, "poweroff")
			cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_HALT_REAL="+real)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("wrapper: %v, want exit 0\n%s", err, out)
			}
			if got := readLines(logPath); strings.Join(got, "|") != "shutdown" {
				t.Errorf("calls %q, want the shutdown step only", got)
			}
		})
	}
}

// Followup review of story 6.2: the power-off is never blocked by a
// missing syncsave binary (a package half copied): the real shutdown
// script, under a path with a space, still runs with its arguments.
func TestHaltWrapperWithoutSyncSave(t *testing.T) {
	sh := posixShell(t)
	app := filepath.Join(t.TempDir(), "My Apps", "SyncSave")
	logPath := filepath.Join(app, "calls.log")
	wrapper := writeFile(t, filepath.Join(app, "hooks", "halt-wrapper.sh"), []byte(lf(string(haltWrapper))), 0o755)
	realHalt := writeFile(t, filepath.Join(app, "run", "real", "halt"), []byte("#!/bin/sh\necho \"halt $*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
	cmd := exec.Command(sh, wrapper, "poweroff")
	cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_HALT_REAL="+realHalt)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("wrapper: %v, want exit 0\n%s", err, out)
	}
	if got := readLines(logPath); strings.Join(got, "|") != "halt poweroff" {
		t.Errorf("calls %q, want the real shutdown script", got)
	}
}

// E06-REQ-36: the halt wrapper bounds syncsave shutdown with the timeout
// syntax that works ("timeout 25", or "timeout -t 25" of old busybox
// builds), and runs it alone when neither works.
func TestHaltWrapperFindsTheTimeoutSyntax(t *testing.T) {
	sh := posixShell(t)
	scripts := map[string]string{
		"plain":  "if [ \"$1\" = -t ]; then exit 1; fi\nshift\n",
		"dash-t": "if [ \"$1\" != -t ]; then exit 1; fi\nshift 2\n",
		"broken": "exit 1\n",
	}
	want := map[string]string{"plain": "timeout|shutdown", "dash-t": "timeout|shutdown", "broken": "shutdown"}
	for name, body := range scripts {
		t.Run(name, func(t *testing.T) {
			app := t.TempDir()
			logPath := filepath.Join(app, "calls.log")
			bin := filepath.Join(app, "bin")
			writeFile(t, filepath.Join(bin, "timeout"), []byte("#!/bin/sh\n"+body+
				"[ \"$1\" = true ] || echo timeout >> \"$SYNCSAVE_APP_DIR/calls.log\"\nexec \"$@\"\n"), 0o755)
			wrapper := writeFile(t, filepath.Join(app, "hooks", "halt-wrapper.sh"), []byte(lf(string(haltWrapper))), 0o755)
			writeFile(t, filepath.Join(app, "syncsave"), []byte("#!/bin/sh\necho \"$*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\n"), 0o755)
			cmd := exec.Command(sh, wrapper)
			cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_HALT_REAL="+filepath.Join(app, "none"),
				"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, out)
			}
			if got := strings.Join(readLines(logPath), "|"); got != want[name] {
				t.Errorf("calls %q, want %q", got, want[name])
			}
		})
	}
}

// E06-REQ-33: the gate exits 3 only when the player cancelled the launch
// with B: no RetroArch, no finish, exit 0. Any other code, an error
// included, launches the game and finishes after it, as before.
func TestRetroArchWrapperCancelledByTheGate(t *testing.T) {
	sh := posixShell(t)
	for _, tc := range []struct {
		gate string
		want []string
	}{
		{"3", []string{"console gate retroarch"}},
		{"1", []string{"console gate retroarch", "retroarch game.sfc", "finish retroarch"}},
	} {
		t.Run("gate exit "+tc.gate, func(t *testing.T) {
			app := t.TempDir()
			logPath := filepath.Join(app, "calls.log")
			wrapper := writeFile(t, filepath.Join(app, "hooks", "retroarch-wrapper.sh"), []byte(lf(string(retroarchWrapper))), 0o755)
			writeFile(t, filepath.Join(app, "syncsave"), []byte(`#!/bin/sh
echo "$*" >> "$SYNCSAVE_APP_DIR/calls.log"
if [ "$1" = console ] && [ "$2" = gate ]; then
	exit "$SYNCSAVE_TEST_GATE"
fi
exit 0
`), 0o755)
			fakeRA := writeFile(t, filepath.Join(app, "fake-retroarch"), []byte("#!/bin/sh\necho \"retroarch $*\" >> \"$SYNCSAVE_APP_DIR/calls.log\"\nexit 0\n"), 0o755)
			cmd := exec.Command(sh, wrapper, "game.sfc")
			cmd.Env = append(os.Environ(), "SYNCSAVE_APP_DIR="+app, "SYNCSAVE_RETROARCH_REAL="+fakeRA, "SYNCSAVE_TEST_GATE="+tc.gate)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("wrapper: %v, want exit 0\n%s", err, out)
			}
			got := waitLines(logPath, len(tc.want))
			if len(tc.want) == 1 {
				// finish runs in the background: give it the time to show up.
				time.Sleep(500 * time.Millisecond)
				got = readLines(logPath)
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("calls %q, want %q", got, tc.want)
			}
		})
	}
}
