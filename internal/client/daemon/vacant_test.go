package daemon_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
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

// newEden makes a second device whose Eden has a profile, with a save of
// TitleB, and shows TitleA without a save of it when known.
func newEden(t *testing.T, svc *servicetest.Service, known bool) *fixture {
	t.Helper()
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	if known {
		retroWrite(t, filepath.Join(f.appdata, "eden", "cache", "game_list", synthtest.TitleA+".jpeg"), nil)
	}
	f.enrollToken(svc, servicetest.Token2)
	return f
}

// A game Eden shows and never played gets its save in the profile of this
// device at the first synchronisation; a game it does not show, or an Eden
// without a profile, waits for its first launch and says so.
func TestEdenNewDeviceReceivesItsSaves(t *testing.T) {
	a, svc := synced(t)
	head, _ := svc.Head(keyA())
	item := "eden/" + synthtest.TitleA

	b := newEden(t, svc, true)
	before := snapshot(t, b.appdata)
	b.procs.set("eden.exe")
	if it := b.sync()[item]; it.Written || it.State != daemon.StateBehind || it.Cause != daemon.CauseEmulatorRunning {
		t.Fatalf("Eden runs: %+v", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	b.procs.set()
	if it := b.sync()[item]; !it.Written || it.State != daemon.StateUpToDate {
		t.Fatalf("second Device: %+v", it)
	}
	dir := b.dir("eden", synthtest.TitleA)
	if idIn(t, dir) != head {
		t.Error("the save is not the Head")
	}
	noLeftovers(t, dir)
	b.play("eden", synthtest.TitleA, "played on the second")
	if it := b.finish("eden")[item]; !sent(it) {
		t.Fatalf("second Device: %+v", it)
	}
	if a.sync(); readFile(t, filepath.Join(a.dir("eden", synthtest.TitleA), "save.bin")) != "played on the second" {
		t.Error("the first Device did not get the save back")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	b.sync()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("a deleted save came back: %v", err)
	}

	c := newEden(t, svc, false)
	before = snapshot(t, c.appdata)
	if it, ok := c.sync()[item]; ok {
		t.Errorf("a game Eden does not show: %+v", it)
	}
	if sb := findStatus(c.status(), keyA(), "eden"); sb != nil {
		t.Errorf("status of a game Eden does not show: %+v, want none", sb)
	}
	if sb := findStatus(c.status(), keyB(), "eden"); sb == nil || sb.State != daemon.StateUpToDate {
		t.Errorf("status of a game Eden plays: %+v", sb)
	}
	sameTree(t, before, snapshot(t, c.appdata))

	d := newFixture(t)
	retroWrite(t, filepath.Join(d.appdata, "eden", "log", "eden_log.txt"), []byte("Booting game: "+synthtest.TitleA+" | Quest | 1.0.0\n"))
	d.enrollToken(svc, servicetest.Token2)
	before = snapshot(t, d.appdata)
	if items := d.sync(); len(items) != 0 {
		t.Errorf("an Eden without a profile: %+v", items)
	}
	if sb := findStatus(d.status(), keyA(), "eden"); sb == nil || sb.State != daemon.StateBehind || sb.Cause != daemon.CauseGameNotLaunched {
		t.Errorf("status without a profile: %+v", sb)
	}
	sameTree(t, before, snapshot(t, d.appdata))
}

// INV-3, INV-4: Eden creates the folder of the game at any moment of the first
// synchronisation: what it holds is never replaced.
func TestNoOverwriteFirstFolderCreatedMeanwhile(t *testing.T) {
	item, kept := "eden/"+synthtest.TitleA, 0
	for at := 1; at <= 8; at++ {
		_, svc := synced(t)
		b := newEden(t, svc, true)
		file := filepath.Join(b.dir("eden", synthtest.TitleA), "save.bin")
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
		if got := readFile(t, file); got != "played here" {
			t.Fatalf("created at reading %d: the save holds %q", at, got)
		}
		if it := b.sync()[item]; it.State != daemon.StateConflict || it.Written || readFile(t, file) != "played here" {
			t.Errorf("created at reading %d: %+v, want a conflict", at, it)
		}
		noLeftovers(t, filepath.Dir(file))
	}
	if kept < 2 {
		t.Errorf("the save was created %d times during a synchronisation, want 2 at least", kept)
	}
}

// The first save of Dolphin takes the name its header gives; a file that
// appears for this game under another name, or a save that does not name
// itself, stops the write.
func TestDolphinNewDeviceReceivesItsSaves(t *testing.T) {
	const item = "dolphin-gc/GALE01"
	source := func(t *testing.T, gci []byte) *servicetest.Service {
		svc := servicetest.New(t)
		a := newDiscFixture(t)
		discWrite(t, a.dolphinRoot(), map[string][]byte{"GC/USA/Card A/01-GALE-renamed.gci": gci})
		a.enroll(svc)
		if it := a.sync()[item]; !sent(it) {
			t.Fatalf("first Device: %+v", it)
		}
		return svc
	}
	device := func(t *testing.T, svc *servicetest.Service) (*fixture, string) {
		b := newDiscFixture(t)
		discWrite(t, b.dolphinRoot(), map[string][]byte{"Config/Dolphin.ini": []byte("[Core]\nSlotA = 8\n")})
		if err := os.MkdirAll(filepath.Join(b.dolphinRoot(), "GC", "USA"), 0o755); err != nil {
			t.Fatal(err)
		}
		b.enrollToken(svc, servicetest.Token2)
		return b, filepath.Join(b.dolphinRoot(), "GC", "USA", "Card A")
	}
	save := synthtest.GCI("GALE01", "InventedMelee", 2, "progress")

	t.Run("written", func(t *testing.T) {
		b, card := device(t, source(t, save))
		if it := b.sync()[item]; !it.Written || it.State != daemon.StateUpToDate {
			t.Fatalf("second Device: %+v", it)
		}
		if got := discRead(t, filepath.Join(card, "01-GALE-InventedMelee.gci")); string(got) != string(save) {
			t.Error("the save is not the one of the first Device")
		}
		noFileLeftovers(t, card)
		if it := b.sync()[item]; it.Written || it.State != daemon.StateUpToDate {
			t.Errorf("next synchronisation: %+v", it)
		}
		discWrite(t, card, map[string][]byte{"01-GALE-InventedMelee.gci": synthtest.GCI("GALE01", "InventedMelee", 2, "more")})
		if it := b.sync()[item]; !sent(it) {
			t.Errorf("played: %+v", it)
		}
	})
	t.Run("a file of the game appears", func(t *testing.T) {
		b, card := device(t, source(t, save))
		mine := filepath.Join(card, "01-GALE-Mine.gci")
		b.procs.onList = func() {
			if _, err := os.Stat(mine); os.IsNotExist(err) {
				retroWrite(t, mine, []byte("played here"))
			}
		}
		b.sync()
		b.procs.onList = nil
		if it := b.sync()[item]; it.Written || it.State != daemon.StateConflict {
			t.Errorf("%+v, want a conflict", it)
		}
		if files, err := os.ReadDir(card); err != nil || len(files) != 1 || string(discRead(t, mine)) != "played here" {
			t.Errorf("card %v, %v", files, err)
		}
	})
	for name, gci := range map[string][]byte{
		"not a GCI file": []byte("something else"),
		"another game":   synthtest.GCI("GZ2E8P", "Invented", 2, "x"),
	} {
		t.Run(name, func(t *testing.T) {
			b, card := device(t, source(t, gci))
			if it := b.sync()[item]; it.Written || it.State != daemon.StateFailed || it.Cause != daemon.CauseNonPortablePath {
				t.Errorf("%+v", it)
			}
			if _, err := os.Stat(card); !os.IsNotExist(err) {
				t.Errorf("a card folder was created: %v", err)
			}
		})
	}
}

// PPSSPP and the ports take their first save as soon as the folder above is
// there.
func TestFolderNewDeviceReceivesItsSaves(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newPortFixture(t), newPortFixture(t)
	discWrite(t, a.ppssppRoot(), map[string][]byte{
		"PSP/SAVEDATA/ULUS10041DATA00/PARAM.SFO": []byte("param"),
		"PSP/SAVEDATA/ULUS10041DATA00/DATA.BIN":  []byte("psp progress"),
	})
	discWrite(t, a.sohRoot(), map[string][]byte{"Save/file1.sav": []byte("port progress")})
	a.enroll(svc)
	a.sync()
	for _, dir := range []string{filepath.Join(b.ppssppRoot(), "PSP", "SAVEDATA"), b.sohRoot()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b.enrollToken(svc, servicetest.Token2)
	items := b.sync()
	for _, k := range []string{"ppsspp/ULUS10041DATA00", sohItem} {
		if it := items[k]; !it.Written || it.State != daemon.StateUpToDate {
			t.Errorf("%s: %+v", k, it)
		}
	}
	if got := discRead(t, filepath.Join(b.ppssppRoot(), "PSP", "SAVEDATA", "ULUS10041DATA00", "DATA.BIN")); string(got) != "psp progress" {
		t.Errorf("PSP save %q", got)
	}
	if got := discRead(t, filepath.Join(b.sohRoot(), "Save", "file1.sav")); string(got) != "port progress" {
		t.Errorf("save of the port %q", got)
	}
}
