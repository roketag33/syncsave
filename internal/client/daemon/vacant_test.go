package daemon_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
)

var retroItem = "retroarch-snes9x/" + retroHash(retroROM)

// retroNew makes a device whose RetroArch lists the ROM and never ran it: no
// folder of the core, no save. keys are lines of retroarch.cfg; core is the
// core_path the playlist gives by default.
func retroNew(t *testing.T, keys string) *fixture {
	t.Helper()
	f := newFixture(t)
	rom := filepath.Join(f.appdata, "Roms", "jeu.sfc")
	f.retroROMs(map[string][]byte{"jeu.sfc": retroROM})
	cfg := filepath.Join(f.retroRoot(), "retroarch.cfg")
	retroWrite(t, cfg, append(readBytes(t, cfg), keys...))
	list, err := json.Marshal(map[string]any{
		"default_core_path": `C:\RetroArch\cores\snes9x_libretro.dll`,
		"items":             []map[string]string{{"path": rom, "core_path": "DETECT", "core_name": "DETECT"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	retroWrite(t, filepath.Join(f.retroRoot(), "playlists", "SNES.lpl"), list)
	if err := os.MkdirAll(filepath.Join(f.retroRoot(), "saves"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

const retroSorted, retroFlat = "sort_savefiles_enable = \"true\"\n", "sort_savefiles_enable = \"false\"\n"

// retroSource is a device of the Player that sent a save of the ROM.
func retroSource(t *testing.T, svc *servicetest.Service, content string) *fixture {
	t.Helper()
	a := newFixture(t)
	a.retroROMs(map[string][]byte{"Invented Game (USA).sfc": retroROM})
	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte(content))
	a.enroll(svc)
	if it := a.sync()[retroItem]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	return a
}

// A game RetroArch never ran on the second Device takes the save of the
// account at its first synchronisation, where RetroArch will look for it, and
// goes back once played.
func TestRetroArchNewDeviceReceivesItsSaves(t *testing.T) {
	for name, c := range map[string]struct{ keys, file string }{
		"a folder per core": {retroSorted, "saves/Snes9x/jeu.srm"},
		"one folder":        {retroFlat, "saves/jeu.srm"},
	} {
		t.Run(name, func(t *testing.T) {
			svc := servicetest.New(t)
			a := retroSource(t, svc, "played on the first")
			b := retroNew(t, c.keys)
			file := filepath.Join(b.retroRoot(), filepath.FromSlash(c.file))
			before := snapshot(t, b.appdata)
			b.enrollToken(svc, servicetest.Token2)
			b.procs.set("retroarch.exe")
			if it := b.sync()[retroItem]; it.Written || it.State != daemon.StateBehind || it.Cause != daemon.CauseEmulatorRunning {
				t.Fatalf("RetroArch runs: %+v", it)
			}
			sameTree(t, before, snapshot(t, b.appdata))
			b.procs.set()
			if it := b.sync()[retroItem]; !it.Written || it.State != daemon.StateUpToDate {
				t.Fatalf("second Device: %+v", it)
			}
			if got := string(readBytes(t, file)); got != "played on the first" {
				t.Fatalf("save %q", got)
			}
			noFileLeftovers(t, filepath.Dir(file))
			// Found again as a save of the same core, which only the default
			// core of the playlist names.
			if it := b.sync()[retroItem]; it.State != daemon.StateUpToDate || it.Written {
				t.Fatalf("next synchronisation: %+v", it)
			}
			retroWrite(t, file, []byte("then on the second"))
			if it := b.sync()[retroItem]; !sent(it) {
				t.Fatalf("second Device: %+v", it)
			}
			if a.sync(); string(a.retroRead("Snes9x", "Invented Game (USA).srm")) != "then on the second" {
				t.Error("the first Device did not get the save back")
			}
			// INV-3: deleted here, it does not come back.
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if it := b.sync()[retroItem]; it.Written {
					t.Errorf("a deleted save came back: %+v", it)
				}
			}
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Errorf("the deleted save: %v", err)
			}
		})
	}
}

// INV-3, INV-4: RetroArch creates the save at any moment of the first
// synchronisation, seen or not: the game played here is never lost, and the
// two saves end in a Conflict.
func TestNoOverwriteFirstSaveCreatedMeanwhile(t *testing.T) {
	kept := 0
	for at := 1; at <= 8; at++ {
		svc := servicetest.New(t)
		retroSource(t, svc, "of the account")
		b := retroNew(t, retroSorted)
		file := filepath.Join(b.retroDir("Snes9x"), "jeu.srm")
		b.enrollToken(svc, servicetest.Token2)
		calls, mine := 0, false
		b.procs.onList = func() {
			if calls++; calls != at {
				return
			}
			if _, err := os.Stat(file); os.IsNotExist(err) {
				retroWrite(t, file, []byte("played here"))
				mine = true
			}
		}
		b.sync()
		b.procs.onList = nil
		if !mine {
			continue
		}
		kept++
		if got := string(readBytes(t, file)); got != "played here" {
			t.Fatalf("created at reading %d: the save holds %q", at, got)
		}
		if it := b.sync()[retroItem]; it.State != daemon.StateConflict || it.Written || string(readBytes(t, file)) != "played here" {
			t.Errorf("created at reading %d: %+v, want a conflict", at, it)
		}
		noFileLeftovers(t, filepath.Dir(file))
	}
	if kept < 2 {
		t.Errorf("the save was created %d times during a synchronisation, want 2 at least", kept)
	}
}
