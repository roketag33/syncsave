package daemon_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// startAndLeave makes this process a SyncSave that starts a program, then ends.
const startAndLeave = "SYNCSAVE_TEST_START"

func TestMain(m *testing.M) {
	synthtest.ActAsEmulator("melonDS")
	if program := os.Getenv(startAndLeave); program != "" {
		if _, err := procs.Start(program, os.Args[1:]); err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// E04, the shelf, from end to end on this very system: the player opens the
// emulator once, SyncSave learns where it is, then opens one game with it. The
// emulator notes what it was given.
func TestPlayStartsTheRealProcess(t *testing.T) {
	home, games := t.TempDir(), t.TempDir()
	programs := filepath.Join(home, "Mes émulateurs", "melon DS")
	emulator := synthtest.InstallEmulator(t, runtime.GOOS, programs, "melonDS")
	var config string
	switch runtime.GOOS {
	case "windows":
		config = programs // it keeps its settings beside its executable
	case "darwin":
		config = filepath.Join(home, "Library", "Preferences", "melonDS")
	default:
		config = filepath.Join(home, ".config", "melonDS")
	}
	name := `-x --été 'q' & $HOME (1)`
	if runtime.GOOS != "windows" {
		name += ` "two" \ *`
	}
	rom, save := filepath.Join(games, name+".nds"), filepath.Join(games, name+".sav")
	retroWrite(t, rom, shelfROM)
	retroWrite(t, save, progress1)
	retroWrite(t, filepath.Join(config, "melonDS.toml"), synthtest.MelonDS("", games))

	svc := servicetest.New(t)
	ops, err := daemon.New(daemon.Config{
		StateDir: filepath.Join(t.TempDir(), "SyncSave"), GOOS: runtime.GOOS,
		Getenv: func(k string) string {
			if k == "HOME" || k == "USERPROFILE" {
				return home
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := ops.Enroll(ctx, svc.URL, servicetest.Token); err != nil {
		t.Fatal(err)
	}
	// The player opens the emulator.
	if _, err := procs.Start(emulator.Program, nil); err != nil {
		t.Fatal(err)
	}
	if args := emulator.Opened(t); len(args) != 0 {
		t.Errorf("opened with %q", args)
	}
	tick := func() {
		t.Helper()
		if err := ops.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	emulator.Close(t)
	gone := func() {
		t.Helper()
		for range 200 {
			if set, err := procs.Running(); err == nil && !procs.Has(set, filepath.Base(emulator.Exe)) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		if os.Getenv("CI") != "" {
			t.Fatal("the emulator still runs")
		}
		t.Skip("another melonDS runs on this computer")
	}
	gone()
	tick()
	if _, err := ops.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	lib, err := ops.Library(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, lib, shelfHash); !g.OpensGame {
		t.Fatalf("not announced: %+v", g)
	}
	open := func() string {
		t.Helper()
		res, err := ops.OpenGame(ctx, daemon.OpenGameRequest{Adapter: "melonds", TitleID: shelfHash})
		if err != nil {
			t.Fatal(err)
		}
		return res.Outcome
	}
	if got := open(); got != daemon.OpenedGame {
		t.Fatalf("outcome %q", got)
	}
	args := emulator.Opened(t)
	if len(args) != 1 || !samePath(args[0], rom) {
		t.Errorf("opened with %q, want %q", args, rom)
	}
	if got := open(); got != daemon.OpenedGame || emulator.Started() {
		t.Errorf("a second press: %q, started again: %v", got, emulator.Started())
	}
	emulator.Close(t)
}

func samePath(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// The game goes on when SyncSave stops, whatever its arguments are.
func TestTheEmulatorOutlivesSyncSave(t *testing.T) {
	emulator := synthtest.InstallEmulator(t, runtime.GOOS, filepath.Join(t.TempDir(), "a b"), "melonDS")
	want := []string{"-g", "", `a "b" c\`, "-psn", "é à", "%PATH%", "$HOME", "`x`", "a;b|c>d", "--"}
	if runtime.GOOS == "darwin" {
		// open gives no empty argument to an application.
		want = slices.DeleteFunc(want, func(s string) bool { return s == "" })
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, want...)
	cmd.Env = append(os.Environ(), startAndLeave+"="+emulator.Program)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := emulator.Opened(t); !slices.Equal(got, want) {
		t.Errorf("arguments %q, want %q", got, want)
	}
	emulator.Close(t)
}

// A program is only what procs.Program can give.
func TestStartRefusesAnythingElse(t *testing.T) {
	for _, p := range []string{"", "melonDS", "./melonDS", "flatpak:", "flatpak:--command=sh", "flatpak:a b", strings.Repeat("x", 10)} {
		if _, err := procs.Start(p, nil); err == nil {
			t.Errorf("%q started", p)
		}
	}
	if runtime.GOOS == "windows" {
		bat := filepath.Join(t.TempDir(), "melonDS.bat")
		retroWrite(t, bat, []byte("exit"))
		if _, err := procs.Start(bat, nil); err == nil {
			t.Error("a script started")
		}
	}
}
