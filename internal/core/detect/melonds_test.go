package detect

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/synthtest"
)

var (
	ndsROM  = synthtest.NDSROM("invented DS game", 0)
	ndsROM2 = synthtest.NDSROM("another invented DS game", 0)
	ndsSave = synthtest.NDSSave("progress")
)

func ndsHash(rom []byte) string { return romhash.Sum(romhash.RuleNDS, rom) }

// melonDevice returns the environment of a Windows device whose melonDS
// comes from EmuDeck, with the folder of its settings.
func melonDevice(t *testing.T) (env Env, root, roms string) {
	t.Helper()
	dir := t.TempDir()
	return envOf("windows", map[string]string{"APPDATA": dir}),
		filepath.Join(dir, "EmuDeck", "Emulators", "melonDS"), filepath.Join(dir, "Roms", "nds")
}

// savesByFile indexes the saves of an emulator by the end of their path.
func savesByFile(e Emulator) map[string]Save {
	out := map[string]Save{}
	for _, s := range e.Saves {
		out[filepath.Base(s.Dir)+"/"+s.File] = s
	}
	return out
}

func zipOf(t *testing.T, entry string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// E03-REQ-58, INV-14: melonDS is found where its settings are, on Windows
// and Linux, without a typed path.
func TestMelonDSFoundOnEachSystem(t *testing.T) {
	cases := []struct{ name, goos, variable, root, settings string }{
		{"EmuDeck", "windows", "APPDATA", "EmuDeck/Emulators/melonDS", ""},
		{"Scoop, portable folder", "windows", "USERPROFILE", "scoop/apps/melonds/current", "portable"},
		{"winget", "windows", "LOCALAPPDATA", "Microsoft/WinGet/Packages/melonDS.melonDS_Microsoft.Winget.Source_8wekyb3d8bbwe", ""},
		{"system drive", "windows", "SYSTEMDRIVE", "melonDS", ""},
		{"linux", "linux", "HOME", ".config/melonDS", ""},
		{"linux XDG", "linux", "XDG_CONFIG_HOME", "melonDS", ""},
		{"flatpak", "linux", "HOME", ".var/app/net.kuribo64.melonDS/config/melonDS", ""},
	}
	for _, c := range cases {
		dir := t.TempDir()
		root, roms := filepath.Join(dir, filepath.FromSlash(c.root)), filepath.Join(dir, "Roms")
		writeAll(t, filepath.Join(root, c.settings), map[string][]byte{"melonDS.toml": synthtest.MelonDS("", roms)})
		writeAll(t, roms, map[string][]byte{"Game.nds": ndsROM, "Game.sav": ndsSave})
		res := detectWith(t, envOf(c.goos, map[string]string{c.variable: dir}))
		if !slices.Equal(ids(res), []string{"melonds"}) {
			t.Errorf("%s: emulators %v", c.name, ids(res))
			continue
		}
		e := res.Emulators[0]
		if e.Root != root || e.Method != MethodAuto || !slices.Equal(e.Profiles, []string{"device"}) || len(e.Saves) != 1 {
			t.Errorf("%s: %+v", c.name, e)
			continue
		}
		s := e.Saves[0]
		if s.Dir != roms || s.File != "Game.sav" || s.ROMHash != ndsHash(ndsROM) || s.TitleID != s.ROMHash ||
			s.Key.System != "nds" || s.Key.FormatFamily != "nds-raw-sram" || s.Key.Validate() != nil {
			t.Errorf("%s: save %+v", c.name, s)
		}
		if !slices.Equal(e.FileDirs, []string{roms}) {
			t.Errorf("%s: folders of saves %v", c.name, e.FileDirs)
		}
	}
}

// E03-REQ-59, E03-REQ-61, INV-1, INV-2: beside the ROMs, only the .sav of a
// DS ROM is a save: not the one of another system, a save state, a cheat
// file, a second instance nor a ROM. Two games of one name in two folders
// are two Games.
func TestMelonDSBesideROMs(t *testing.T) {
	env, root, roms := melonDevice(t)
	writeAll(t, root, map[string][]byte{"melonDS.toml": synthtest.MelonDS("", roms), "firmware.bin": []byte("firmware")})
	writeAll(t, roms, map[string][]byte{
		"Game.nds": ndsROM, "Game.sav": ndsSave, "Game.ml1": []byte("state"), "Game.mch": []byte("cheats"),
		"Game.sav.2": []byte("second instance"), "Game.dsv": []byte("another format"),
		"europe/Game.nds": ndsROM2, "europe/Game.sav": ndsSave,
		"Advance.gba": []byte("a GBA ROM"), "Advance.sav": []byte("GBA save"),
		"Alone.sav":       []byte("no ROM"),
		"Never saved.nds": synthtest.NDSROM("never saved", 0),
		"Zipped.zip":      zipOf(t, "Zipped.nds", synthtest.NDSROM("zipped", 0)), "Zipped.sav": ndsSave,
		"Console.zip": zipOf(t, "Console.sfc", []byte("a SNES ROM")), "Console.sav": []byte("SNES save"),
		"Packed.nds.zst": []byte("zstd"), "Packed.sav": ndsSave,
	})
	e := emulator(t, detectWith(t, env), "melonds")
	got := savesByFile(e)
	want := map[string]string{
		"nds/Game.sav": ndsHash(ndsROM), "europe/Game.sav": ndsHash(ndsROM2),
		"nds/Zipped.sav": ndsHash(synthtest.NDSROM("zipped", 0)), "nds/Packed.sav": "",
	}
	if len(got) != len(want) || len(e.Saves) != len(want) {
		t.Fatalf("saves %+v", e.Saves)
	}
	for file, hash := range want {
		if s, ok := got[file]; !ok || s.ROMHash != hash {
			t.Errorf("%s: %+v, want hash %q", file, s, hash)
		}
	}
	if s := got["nds/Packed.sav"]; s.TitleID != "packed" {
		t.Errorf("a ROM that is not read: %+v, want its name", s)
	}
}

// E03-REQ-59: the folder chosen in the settings of melonDS is the only one
// read for saves; the ROM is found by the recent ROMs, archives included. An
// ambiguous name, or an absent ROM, leaves the save to confirm.
func TestMelonDSChosenFolder(t *testing.T) {
	env, root, roms := melonDevice(t)
	saves := filepath.Join(filepath.Dir(roms), "ds saves")
	other := filepath.Join(filepath.Dir(filepath.Dir(roms)), "Other")
	writeAll(t, root, map[string][]byte{"melonDS.toml": synthtest.MelonDS(saves, roms,
		filepath.Join(other, "Pack.zip")+"|sub/Inner.nds", filepath.Join(other, "Gone.nds"), "relative.nds")})
	writeAll(t, roms, map[string][]byte{
		"Game.nds": ndsROM, "Game.sav": []byte("stale, from before the setting"),
		"Twice.nds": ndsROM, "sub/Twice.nds": ndsROM2, "Slot2.gba": []byte("a GBA ROM"),
	})
	writeAll(t, other, map[string][]byte{"Pack.zip": zipOf(t, "sub/Inner.nds", ndsROM2)})
	writeAll(t, saves, map[string][]byte{
		"Game.sav": ndsSave, "Inner.sav": ndsSave, "Twice.sav": ndsSave, "Lost.sav": ndsSave,
		"Slot2.sav": []byte("GBA save"), "Game.nds": ndsROM, "firmware.bin": []byte("firmware"), ".hidden.sav": ndsSave,
	})
	e := emulator(t, detectWith(t, env), "melonds")
	want := map[string]string{"Game.sav": ndsHash(ndsROM), "Inner.sav": ndsHash(ndsROM2), "Twice.sav": "", "Lost.sav": ""}
	if len(e.Saves) != len(want) {
		t.Fatalf("saves %+v", e.Saves)
	}
	for _, s := range e.Saves {
		if hash, ok := want[s.File]; !ok || s.Dir != saves || s.ROMHash != hash {
			t.Errorf("save %+v, want hash %q", s, hash)
		}
	}
	if !slices.Equal(e.FileDirs, []string{saves}) {
		t.Errorf("folders of saves %v", e.FileDirs)
	}
	// The ROMs gone (a memory card removed), a save keeps the hash recorded.
	if err := os.RemoveAll(roms); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(saves, "Game.nds")); err != nil {
		t.Fatal(err)
	}
	env.Pinned = func(p string) (string, string, bool) {
		return "melonds", ndsHash(ndsROM), p == filepath.Join(saves, "Game.sav")
	}
	for _, s := range emulator(t, detectWith(t, env), "melonds").Saves {
		if s.File == "Game.sav" && s.TitleID != ndsHash(ndsROM) {
			t.Errorf("recorded hash lost: %+v", s)
		}
	}
}

// E03-REQ-58: the settings of melonDS before 1.0, and settings that name no
// folder of this device or cannot be read: nothing is guessed.
func TestMelonDSSettings(t *testing.T) {
	env, root, roms := melonDevice(t)
	saves := filepath.Join(roms, "saves")
	writeAll(t, roms, map[string][]byte{"Game.nds": ndsROM, "Game.sav": ndsSave, "saves/Game.sav": ndsSave})
	ini := "ScreenLayout=0\r\nLastROMFolder=" + filepath.ToSlash(roms) + "\r\nSaveFilePath=" + filepath.ToSlash(saves) + "\r\nRecentROM_0=" + filepath.ToSlash(roms) + "/Game.nds\r\n"
	for _, c := range []struct {
		name, file string
		content    []byte
		dir        string
	}{
		{"ini", "melonDS.ini", []byte(ini), saves},
		{"toml wins over ini", "melonDS.toml", synthtest.MelonDS("", "", filepath.Join(roms, "Game.nds")), roms},
		{"trailing slash", "melonDS.toml", synthtest.MelonDS(saves+"/", roms), saves},
		{"absent folder", "melonDS.toml", synthtest.MelonDS(filepath.Join(roms, "absent"), roms), ""},
		{"relative folder", "melonDS.toml", synthtest.MelonDS("saves", roms), ""},
		{"broken", "melonDS.toml", []byte("LastROMFolder = [oops"), ""},
		{"empty", "melonDS.toml", nil, ""},
	} {
		writeAll(t, root, map[string][]byte{c.file: c.content})
		e := emulator(t, detectWith(t, env), "melonds")
		switch {
		case c.dir == "" && len(e.Saves) != 0:
			t.Errorf("%s: saves %+v", c.name, e.Saves)
		case c.dir != "" && (len(e.Saves) != 1 || e.Saves[0].Dir != c.dir || e.Saves[0].ROMHash != ndsHash(ndsROM)):
			t.Errorf("%s: saves %+v, want one in %s", c.name, e.Saves, c.dir)
		}
	}
}

// Story 10.4: a folder linked by hand that holds no settings is the folder
// of the saves or of the ROMs itself, as an authorised folder of Android.
func TestMelonDSFolderLinkedByHand(t *testing.T) {
	env, _, roms := melonDevice(t)
	writeAll(t, roms, map[string][]byte{
		"Game.nds": ndsROM, "Game.sav": ndsSave, "Lost.sav": ndsSave,
		"Advance.gba": []byte("a GBA ROM"), "Advance.sav": []byte("GBA save"),
		"sub/Two.nds": ndsROM2, "sub/Two.sav": ndsSave, "sub/Alone.sav": ndsSave,
	})
	env.ManualRoots = map[string]string{"melonds": roms}
	e := emulator(t, detectWith(t, env), "melonds")
	got := savesByFile(e)
	if e.Method != MethodManual || len(e.Saves) != 3 || got["nds/Game.sav"].ROMHash != ndsHash(ndsROM) ||
		got["sub/Two.sav"].ROMHash != ndsHash(ndsROM2) || got["nds/Lost.sav"].TitleID != "lost" {
		t.Errorf("saves %+v", e.Saves)
	}
}

// One folder reached by two paths gives each save once.
func TestMelonDSOneFolderTwoPaths(t *testing.T) {
	env, root, roms := melonDevice(t)
	writeAll(t, roms, map[string][]byte{"Game.nds": ndsROM, "Game.sav": ndsSave})
	link := filepath.Join(filepath.Dir(roms), "link")
	if err := os.Symlink(roms, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	writeAll(t, root, map[string][]byte{"melonDS.toml": synthtest.MelonDS("", roms, filepath.Join(link, "Game.nds"))})
	if e := emulator(t, detectWith(t, env), "melonds"); len(e.Saves) != 1 {
		t.Errorf("saves %+v", e.Saves)
	}
}

// E03-REQ-62, E03-REQ-64: the DS cores of RetroArch: melonDS DS saves in
// .srm, melonDS in .sav, both sorted by core or not; a .dsv of DeSmuME is
// left alone, and a file RetroArch compressed is marked.
func TestRetroArchNintendoDS(t *testing.T) {
	dir := t.TempDir()
	root, roms := filepath.Join(dir, "RetroArch"), filepath.Join(dir, "Roms")
	writeAll(t, roms, map[string][]byte{"Game.nds": ndsROM, "Other.nds": ndsROM2})
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":             config(roms),
		"saves/melonDS DS/Game.srm": ndsSave,
		"saves/melonDS DS/Game.sav": []byte("not of this core"),
		"saves/melonDS/Game.sav":    ndsSave,
		"saves/melonDS/Slot2.srm":   []byte("GBA save of the second slot"),
		"saves/DeSmuME/Game.dsv":    []byte("another format"),
		"saves/Other.srm":           append([]byte("#RZIPv\x01#"), "deflate"...),
		"saves/Other.sav":           ndsSave,
		"playlists/ds.lpl": playlist(t,
			[3]string{filepath.Join(roms, "Other.nds"), "Nintendo - DS (melonDS)", corePath("melonds")},
			[3]string{filepath.Join(roms, "Other.nds"), "Nintendo - DS (melonDS DS)", corePath("melondsds")}),
	})
	res := detectWith(t, envOf("windows", map[string]string{"APPDATA": dir}))
	for id, want := range map[string]map[string]string{
		"retroarch-melondsds": {"melonDS DS/Game.srm": ndsHash(ndsROM), "saves/Other.srm": ndsHash(ndsROM2)},
		"retroarch-melonds":   {"melonDS/Game.sav": ndsHash(ndsROM), "saves/Other.sav": ndsHash(ndsROM2)},
		"retroarch":           {},
	} {
		got := savesByFile(emulator(t, res, id))
		if len(got) != len(want) {
			t.Errorf("%s: saves %+v", id, got)
		}
		for file, hash := range want {
			s := got[file]
			if s.ROMHash != hash || s.Compressed != (file == "saves/Other.srm") {
				t.Errorf("%s: %s = %+v, want hash %s", id, file, s, hash)
			}
		}
	}
}

// A game the account has a save of, and this device none, comes with the place
// its save will take: where melonDS will look for it, under the name it gives.
// Nothing is created.
func TestMelonDSVacantSaves(t *testing.T) {
	hash, other := ndsHash(ndsROM), ndsHash(ndsROM2)
	want := func(titles ...string) map[string]map[string]bool {
		out := map[string]map[string]bool{"melonds": {}}
		for _, id := range titles {
			out["melonds"][id] = true
		}
		return out
	}
	vacant := func(e Emulator) []string {
		var out []string
		for _, s := range e.Saves {
			if s.Vacant {
				out = append(out, filepath.Base(s.Dir)+"/"+s.File+" "+s.TitleID)
			}
		}
		return out
	}
	files := func(t *testing.T, roms string) {
		write(t, filepath.Join(roms, "Never Played (Europe).nds"), ndsROM)
		write(t, filepath.Join(roms, "Played.nds"), ndsROM2)
		write(t, filepath.Join(roms, "Played.sav"), ndsSave)
	}
	settings := func(t *testing.T, saves string) (Env, string) {
		env, root, roms := melonDevice(t)
		files(t, roms)
		if saves != "" {
			saves = filepath.Join(filepath.Dir(roms), saves)
			write(t, filepath.Join(saves, "Played.sav"), ndsSave)
		}
		write(t, filepath.Join(root, "melonDS.toml"), synthtest.MelonDS(saves, roms))
		return env, roms
	}

	t.Run("beside the ROM", func(t *testing.T) {
		env, roms := settings(t, "")
		env.Wanted = want(hash, other)
		e := melonFound(t, env)
		if got := vacant(e); !slices.Equal(got, []string{"nds/Never Played (Europe).sav " + hash}) {
			t.Errorf("vacant = %q", got)
		}
		if _, err := os.Stat(filepath.Join(roms, "Never Played (Europe).sav")); !os.IsNotExist(err) {
			t.Errorf("a file was created: %v", err)
		}
	})
	t.Run("in the folder of the saves", func(t *testing.T) {
		env, _ := settings(t, "saves")
		env.Wanted = want(hash)
		if got := vacant(melonFound(t, env)); !slices.Equal(got, []string{"saves/Never Played (Europe).sav " + hash}) {
			t.Errorf("vacant = %q", got)
		}
	})
	t.Run("not in the account", func(t *testing.T) {
		env, _ := settings(t, "")
		env.Wanted = want(other)
		if got := vacant(melonFound(t, env)); len(got) != 0 {
			t.Errorf("vacant = %q", got)
		}
	})
	t.Run("folder of ROMs linked by hand", func(t *testing.T) {
		roms := filepath.Join(t.TempDir(), "jeux")
		write(t, filepath.Join(roms, "Never Played (Europe).nds"), ndsROM)
		env := envOf("windows", nil)
		env.ManualRoots, env.Wanted = map[string]string{"melonds": roms}, want(hash)
		if got := vacant(melonFound(t, env)); !slices.Equal(got, []string{"jeux/Never Played (Europe).sav " + hash}) {
			t.Errorf("vacant = %q", got)
		}
	})
	t.Run("saves apart, in a folder nothing names", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "ds")
		write(t, filepath.Join(root, "jeux", "Never Played (Europe).nds"), ndsROM)
		write(t, filepath.Join(root, "jeux", "Played.nds"), ndsROM2)
		write(t, filepath.Join(root, "saves", "Played.sav"), ndsSave)
		env := envOf("windows", nil)
		env.ManualRoots, env.Wanted = map[string]string{"melonds": root}, want(hash)
		if got := vacant(melonFound(t, env)); len(got) != 0 {
			t.Errorf("vacant = %q, want none: nothing tells where melonDS will look", got)
		}
	})
	t.Run("in an archive", func(t *testing.T) {
		roms := filepath.Join(t.TempDir(), "jeux")
		write(t, filepath.Join(roms, "Archive.zip"), zipOf(t, "Never Played.nds", ndsROM))
		env := envOf("windows", nil)
		env.ManualRoots, env.Wanted = map[string]string{"melonds": roms}, want(hash)
		if got := vacant(melonFound(t, env)); len(got) != 0 {
			t.Errorf("vacant = %q, want none: the name of its save is not known", got)
		}
	})
}

func melonFound(t *testing.T, env Env) Emulator {
	t.Helper()
	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	res, err := Detect(c, env)
	if err != nil {
		t.Fatal(err)
	}
	return emulator(t, res, "melonds")
}
