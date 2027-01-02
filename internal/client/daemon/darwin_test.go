package daemon_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// mac is a fixture of a Mac whose melonDS, in the folder of macOS, plays a
// game of the documents of the player.
func mac(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.goos, f.getenv = "darwin", func(k string) string {
		return map[string]string{"HOME": f.appdata}[k]
	}
	f.reopen()
	dir := filepath.Dir(f.melonFile())
	retroWrite(t, filepath.Join(dir, "Mon jeu.nds"), ndsROM)
	retroWrite(t, filepath.Join(f.appdata, "Library", "Preferences", "melonDS", "melonDS.toml"), synthtest.MelonDS("", dir))
	return f
}

// INV-3: nothing is written while the emulator of macOS runs, nor while the
// processes cannot be listed; the save arrives once it is closed.
func TestNoOverwriteOnMacWhileTheEmulatorRuns(t *testing.T) {
	svc := servicetest.New(t)
	f := mac(t)
	retroWrite(t, f.melonFile(), progress1)
	f.enroll(svc)
	f.sync()
	wantHead(t, svc, ndsKey, progress1)
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	retroWrite(t, b.melonFile(), progress2)
	b.sync()
	wantHead(t, svc, ndsKey, progress2)

	f.procs.running = map[string]bool{"melonds": true}
	f.sync()
	wantFile(t, f.melonFile(), progress1)
	f.procs.err = errors.New("no list")
	f.sync()
	wantFile(t, f.melonFile(), progress1)
	f.procs.err, f.procs.running = nil, map[string]bool{}
	f.sync()
	wantFile(t, f.melonFile(), progress2)
}

// A folder macOS does not show is a problem told as such: its save is not
// taken for a deleted one, and comes back with the access.
func TestMacFolderDeniedIsNotADeletion(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("the permissions of a folder do not stop this user")
	}
	svc := servicetest.New(t)
	f := mac(t)
	retroWrite(t, f.melonFile(), progress1)
	f.enroll(svc)
	f.sync()
	dir := filepath.Dir(f.melonFile())
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	f.wantMelon(f.sync()[melonItem], daemon.StateFailed, daemon.CauseFolderDenied)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.wantMelon(f.sync()[melonItem], daemon.StateUpToDate, "")

	// The folder of the emulator itself: its name is told.
	root := filepath.Join(f.appdata, "Library", "Preferences")
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	if st := f.status(); !slices.Equal(st.DeniedEmulators, []string{"melonDS"}) {
		t.Errorf("denied emulators = %v", st.DeniedEmulators)
	}
	f.wantMelon(f.sync()[melonItem], daemon.StateFailed, daemon.CauseFolderDenied)
}

// An emulator the catalogue does not know on macOS cannot be seen running:
// its folder is not linked.
func TestMacRefusesAnEmulatorItCannotSee(t *testing.T) {
	f := mac(t)
	if _, err := f.ops.Link(context.Background(), "yuzu", f.appdata); err == nil {
		t.Error("yuzu is linked")
	}
	if _, err := f.ops.Link(context.Background(), "melonds", filepath.Dir(f.melonFile())); err != nil {
		t.Error(err)
	}
}
