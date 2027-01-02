package daemon_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// askingFS is the file system of a Mac that holds who opens what is under a
// folder until the player answers, then lets it pass or refuses it. It always
// tells that the folder exists.
type askingFS struct {
	savefs.Host
	under string

	mu      sync.Mutex
	answer  chan struct{} // nil: nothing is asked
	refused bool
	held    int
}

func (a *askingFS) ask() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.answer, a.refused = make(chan struct{}), false
}

func (a *askingFS) reply(allow bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refused = !allow
	if a.answer != nil {
		close(a.answer)
		a.answer = nil
	}
}

func (a *askingFS) open(p string) error {
	if p != a.under && !strings.HasPrefix(p, a.under+string(filepath.Separator)) {
		return nil
	}
	a.mu.Lock()
	wait := a.answer
	if wait != nil {
		a.held++
	}
	a.mu.Unlock()
	if wait != nil {
		<-wait
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.refused {
		return &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
	}
	return nil
}

func (a *askingFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if err := a.open(p); err != nil {
		return nil, err
	}
	return a.Host.ReadDir(p)
}

func (a *askingFS) Open(p string) (io.ReadCloser, error) {
	if err := a.open(p); err != nil {
		return nil, err
	}
	return a.Host.Open(p)
}

func (a *askingFS) OpenSame(p string, seen fs.FileInfo) (io.ReadCloser, error) {
	if err := a.open(p); err != nil {
		return nil, err
	}
	return a.Host.OpenSame(p, seen)
}

// askingMac is mac, synchronised once with its save, then started again by an
// update: the system asks again about the folder of the save.
func askingMac(t *testing.T) (*fixture, *askingFS, *servicetest.Service) {
	t.Helper()
	svc := servicetest.New(t)
	f := mac(t)
	retroWrite(t, f.melonFile(), progress1)
	f.enroll(svc)
	f.sync()
	wantHead(t, svc, ndsKey, progress1)
	asking := &askingFS{under: filepath.Dir(f.melonFile())}
	t.Cleanup(func() { asking.reply(true) })
	f.fs = asking
	f.reopen()
	asking.ask()
	return f, asking, svc
}

// quickly fails when do lasts: nothing may wait for the player.
func quickly(t *testing.T, what string, do func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		do()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s waits for the player", what)
	}
}

func wantWaiting(t *testing.T, what string, err error) {
	t.Helper()
	var oe *daemon.OpError
	if !errors.As(err, &oe) || oe.Code != daemon.CodeFolderWaiting {
		t.Errorf("%s: %v, want %s", what, err, daemon.CodeFolderWaiting)
	}
}

// INV-3 to INV-5: while macOS waits, the Daemon answers, and nothing is sent,
// written, nor taken for deleted, whatever changed here and elsewhere. The pass
// then runs by itself.
func TestNoOverwriteWhileMacWaitsForThePlayer(t *testing.T) {
	f, asking, svc := askingMac(t)
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	retroWrite(t, b.melonFile(), progress2)
	b.sync()
	wantHead(t, svc, ndsKey, progress2)
	before := readBytes(t, filepath.Join(f.stateDir, "state.json"))

	ctx := context.Background()
	quickly(t, "the Daemon", func() {
		if res := f.scan(); res.FolderAccess != daemon.FolderAccessWaiting || len(res.Emulators) != 0 {
			t.Errorf("scan = %+v", res)
		}
		_, err := f.ops.CatchUp(ctx)
		wantWaiting(t, "the catch-up", err)
		_, err = f.ops.Sync(ctx)
		wantWaiting(t, "the synchronisation", err)
		_, err = f.ops.Prepare(ctx, "melonds")
		wantWaiting(t, "the prepare", err)
		_, err = f.ops.Finish(ctx, "melonds")
		wantWaiting(t, "the finish", err)
		_, err = f.ops.Games(ctx)
		wantWaiting(t, "the games", err)
		for range 3 {
			f.clock.advance(10 * time.Minute)
			f.tick()
		}
		st := f.status()
		if st.FolderAccess != daemon.FolderAccessWaiting {
			t.Errorf("folder access = %q", st.FolderAccess)
		}
		if sb := findStatus(st, ndsKey, "melonds"); sb == nil || sb.State != daemon.StateUpToDate || sb.Cause != "" {
			t.Errorf("state while it waits = %+v", sb)
		}
	})
	if asking.held != 1 {
		t.Errorf("%d reads held by one question", asking.held)
	}
	wantFile(t, f.melonFile(), progress1)
	wantHead(t, svc, ndsKey, progress2)
	if after := readBytes(t, filepath.Join(f.stateDir, "state.json")); string(after) != string(before) {
		t.Errorf("the state changed:\n%s\n%s", before, after)
	}

	asking.reply(true)
	waitAnswered(t, f)
	wantFile(t, f.melonFile(), progress2)
	if st := f.status(); st.FolderAccess != "" {
		t.Errorf("folder access after the answer = %q", st.FolderAccess)
	}
	if n := f.openConflicts(); n != 0 {
		t.Errorf("%d conflicts", n)
	}
}

// waitAnswered turns the loop until the read held by the system came back.
func waitAnswered(t *testing.T, f *fixture) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; {
		f.tick()
		if f.status().FolderAccess == "" {
			f.tick() // the pass that was put off
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the Daemon still waits after the answer")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A refusal, then an access given back in the settings: the save is never taken
// for a deleted one, nothing is written over it nor sent for it, and it goes on
// from where it was.
func TestNoOverwriteWhenThePlayerRefuses(t *testing.T) {
	f, asking, svc := askingMac(t)
	retroWrite(t, f.melonFile(), progress2)
	f.scan()
	asking.reply(false)
	waitAnswered(t, f)
	f.wantMelon(f.sync()[melonItem], daemon.StateFailed, daemon.CauseFolderDenied)
	wantHead(t, svc, ndsKey, progress1)
	wantFile(t, f.melonFile(), progress2)
	if b := f.binding("melonds", ndsHash); b.BaseVersionID == nil || *b.BaseVersionID != fileVersion(t, progress1) {
		t.Errorf("base = %v", b.BaseVersionID)
	}

	asking.reply(true)
	if it := f.sync()[melonItem]; !sent(it) {
		t.Errorf("after the access came back: %+v", it)
	}
	wantHead(t, svc, ndsKey, progress2)
}

// On a device without an account, the first scan runs by itself too.
func TestMacFirstScanWaits(t *testing.T) {
	f := mac(t)
	retroWrite(t, f.melonFile(), progress1)
	asking := &askingFS{under: filepath.Dir(f.melonFile())}
	t.Cleanup(func() { asking.reply(true) })
	f.fs = asking
	f.reopen()
	asking.ask()
	if res := f.scan(); res.FolderAccess != daemon.FolderAccessWaiting {
		t.Errorf("scan = %+v", res)
	}
	if n := len(f.state().Bindings); n != 0 {
		t.Errorf("%d bindings from a folder that waits", n)
	}
	asking.reply(true)
	waitAnswered(t, f)
	if n := len(f.state().Bindings); n != 1 {
		t.Errorf("%d bindings after the answer", n)
	}
}

// The settings of an emulator that macOS refuses to open do not make its saves,
// kept elsewhere, pass for deleted ones.
func TestMacSettingsDenied(t *testing.T) {
	f := mac(t)
	svc := servicetest.New(t)
	retroWrite(t, f.melonFile(), progress1)
	f.enroll(svc)
	f.sync()
	asking := &askingFS{under: filepath.Join(f.appdata, "Library", "Preferences", "melonDS"), refused: true}
	f.fs = asking
	f.reopen()
	f.wantMelon(f.sync()[melonItem], daemon.StateFailed, daemon.CauseFolderDenied)
	if st := f.status(); !slices.Equal(st.DeniedEmulators, []string{"melonDS"}) {
		t.Errorf("denied emulators = %v", st.DeniedEmulators)
	}
}

// The same for RetroArch, whose settings name the folder of its saves.
func TestMacRetroArchSettingsDenied(t *testing.T) {
	f := mac(t)
	svc := servicetest.New(t)
	root := filepath.Join(f.appdata, "Documents", "RetroArch")
	saves := filepath.Join(f.appdata, "Batteries")
	rom := filepath.Join(f.appdata, "Roms", "Invented Game.sfc")
	srm := filepath.Join(saves, "Snes9x", "Invented Game.srm")
	retroWrite(t, rom, retroTestROM("invented mac game"))
	retroWrite(t, srm, []byte("battery"))
	retroWrite(t, filepath.Join(root, "config", "retroarch.cfg"),
		[]byte("savefile_directory = \""+filepath.ToSlash(saves)+"\"\nrgui_browser_directory = \""+filepath.ToSlash(filepath.Dir(rom))+"\"\n"))
	if err := os.MkdirAll(filepath.Join(root, "saves"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.enroll(svc)
	found := ""
	for id, it := range f.sync() {
		if strings.HasPrefix(id, "retroarch-snes9x/") && sent(it) {
			found = id
		}
	}
	if found == "" {
		t.Fatalf("the save of RetroArch was not sent: %+v", f.sync())
	}
	f.fs = &askingFS{under: filepath.Join(root, "config"), refused: true}
	f.reopen()
	if it := f.sync()[found]; it.State != daemon.StateFailed || it.Cause != daemon.CauseFolderDenied {
		t.Errorf("settings refused: %+v", it)
	}
	wantFile(t, srm, []byte("battery"))
}

// A disk that is slow every time puts one pass off, not all of them.
func TestMacSlowDisk(t *testing.T) {
	f := mac(t)
	retroWrite(t, f.melonFile(), progress1)
	retroWrite(t, filepath.Join(f.appdata, "Library", "Preferences", "melonDS", "melonDS.toml"), synthtest.MelonDS("", filepath.Dir(f.melonFile())))
	f.fs = slowFS{dir: filepath.Dir(f.melonFile())}
	f.reopen()
	f.scan()
	waitAnswered(t, f)
	if n := len(f.state().Bindings); n != 1 {
		t.Errorf("%d bindings", n)
	}
}

type slowFS struct {
	savefs.Host
	dir string
}

func (s slowFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if p == s.dir {
		time.Sleep(600 * time.Millisecond)
	}
	return s.Host.ReadDir(p)
}
