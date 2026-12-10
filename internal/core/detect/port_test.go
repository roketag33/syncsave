package detect

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// portIDs are the Adapters of the ports in the embedded catalogue, in
// catalogue order (story 3.4).
var portIDs = []string{"ship-of-harkinian", "2-ship-2-harkinian", "zelda64recomp"}

// Synthetic trees of the ports: their save folders, and the asset archives,
// settings, logs, mods, executables and ROMs that lie next to them.
var (
	sohFiles = map[string][]byte{
		"Save/file1.sav":       []byte("slot 1"),
		"Save/global.sav":      []byte("global flags"),
		"Save/stray.otr":       []byte("an archive dropped in the saves"),
		"oot.otr":              []byte("assets built from the ROM"),
		"soh.otr":              []byte("assets of the port"),
		"shipofharkinian.json": []byte("settings"),
		"imgui.ini":            []byte("window settings"),
		"logs/soh.log":         []byte("log"),
		"mods/custom.otr":      []byte("a mod"),
		"soh.exe":              []byte("executable"),
		"soh.appimage":         []byte("executable"),
	}
	s2hFiles = map[string][]byte{
		"saves/file1.sav":            []byte("slot 1"),
		"mm.o2r":                     []byte("assets built from the ROM"),
		"2ship.o2r":                  []byte("assets of the port"),
		"2ship2harkinian.json":       []byte("settings"),
		"2ship.exe":                  []byte("executable"),
		"saves/backup/x.o2r":         []byte("an archive dropped in the saves"),
		"saves/2ship2harkinian.json": []byte("settings dropped in the saves"),
	}
	recompFiles = map[string][]byte{
		"saves/mm.n64.us.1.0.bin": []byte("majora progress"),
		"saves/mm.n64.us.1.0.z64": []byte("a ROM dropped in the saves"),
		"mm.n64.us.1.0.z64":       []byte("the ROM the port copied"),
		"config.json":             []byte("settings"),
		"Zelda64Recompiled.exe":   []byte("executable"),
	}
)

// wantPortFiles are the files of the Version of each port: its save files
// alone.
var wantPortFiles = map[string][]string{
	"ship-of-harkinian":  {"file1.sav", "global.sav"},
	"2-ship-2-harkinian": {"file1.sav"},
	"zelda64recomp":      {"mm.n64.us.1.0.bin"},
}

var wantPortGames = map[string]string{"ship-of-harkinian": "SOH", "2-ship-2-harkinian": "2S2H", "zelda64recomp": "ZELDA64RECOMP"}

// versionFiles returns the paths of the Version of a save folder.
func versionFiles(t *testing.T, a *adapters.Adapter, dir string) []string {
	t.Helper()
	m, err := version.Build(dir, a.SavePatterns)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

// checkPort checks a port found at root: method auto, profile device, one
// Save of the Game of its Adapter in layoutDir, and the Parent that holds
// it.
func checkPort(t *testing.T, name string, e Emulator, root, saveDir string) {
	t.Helper()
	id := e.Adapter.ID
	title := wantPortGames[id]
	if e.Method != MethodAuto || e.Root != root || !slices.Equal(e.Profiles, []string{adapters.DeviceProfile}) {
		t.Errorf("%s: %s method %s, root %q, profiles %v", name, id, e.Method, e.Root, e.Profiles)
	}
	if len(e.Saves) != 1 {
		t.Fatalf("%s: %s saves %+v", name, id, e.Saves)
	}
	s := e.Saves[0]
	key := protocol.SaveKey{System: "n64", TitleID: title, FormatFamily: e.Adapter.FormatFamily, Slot: "save"}
	if s.TitleID != title || s.ProfileID != adapters.DeviceProfile || s.Dir != saveDir || s.File != "" || s.Key != key {
		t.Errorf("%s: %s save %+v, want %s in %s", name, id, s, title, saveDir)
	}
	if got := versionFiles(t, e.Adapter, s.Dir); !slices.Equal(got, wantPortFiles[id]) {
		t.Errorf("%s: %s Version files %v, want %v", name, id, got, wantPortFiles[id])
	}
	if len(e.Parents) != 1 {
		t.Fatalf("%s: %s parents %+v", name, id, e.Parents)
	}
	if p := e.Parents[0]; p.Dir != filepath.Dir(saveDir) || p.Name != filepath.Base(saveDir) || p.TitleID != title || p.ProfileID != adapters.DeviceProfile {
		t.Errorf("%s: %s parent %+v", name, id, p)
	}
}

// E03-REQ-53, E03-REQ-54, INV-14: the ports are found at their default
// locations, without a typed path: Windows (Documents or LOCALAPPDATA),
// Linux, Flatpak, and EmuDeck whose save folders are links; each one with
// the method auto, the profile device and one Save of the Game of its
// Adapter.
func TestPortsFoundOnEachSystem(t *testing.T) {
	cases := []struct {
		name, goos          string
		vars                func(dir string) map[string]string
		soh, s2h, recompRel string
	}{
		{"windows documents", "windows", func(d string) map[string]string {
			return map[string]string{"USERPROFILE": d, "LOCALAPPDATA": filepath.Join(d, "AppData", "Local")}
		}, "Documents/Ship of Harkinian", "Documents/2 Ship 2 Harkinian", "AppData/Local/Zelda64Recompiled"},
		{"windows localappdata", "windows", func(d string) map[string]string {
			return map[string]string{"USERPROFILE": d, "LOCALAPPDATA": filepath.Join(d, "AppData", "Local")}
		}, "AppData/Local/soh", "AppData/Local/2s2h", "AppData/Local/Zelda64Recompiled"},
		{"linux xdg", "linux", func(d string) map[string]string {
			return map[string]string{"XDG_DATA_HOME": filepath.Join(d, "data"), "XDG_CONFIG_HOME": filepath.Join(d, "config"), "HOME": d}
		}, "data/soh", "data/2s2h", "config/Zelda64Recompiled"},
		{"linux home", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} },
			".local/share/soh", ".local/share/2s2h", ".config/Zelda64Recompiled"},
		{"flatpak", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} },
			".var/app/com.shipofharkinian.ShipOfHarkinian/data/soh", ".var/app/io.github.harbourmasters.2s2h/data/2s2h",
			".var/app/io.github.zelda64recomp.zelda64recomp/config/Zelda64Recompiled"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		roots := map[string]string{
			"ship-of-harkinian":  filepath.Join(dir, filepath.FromSlash(c.soh)),
			"2-ship-2-harkinian": filepath.Join(dir, filepath.FromSlash(c.s2h)),
			"zelda64recomp":      filepath.Join(dir, filepath.FromSlash(c.recompRel)),
		}
		writeAll(t, roots["ship-of-harkinian"], sohFiles)
		writeAll(t, roots["2-ship-2-harkinian"], s2hFiles)
		writeAll(t, roots["zelda64recomp"], recompFiles)
		layouts := map[string]string{"ship-of-harkinian": "Save", "2-ship-2-harkinian": "saves", "zelda64recomp": "saves"}
		res := detectWith(t, envOf(c.goos, c.vars(dir)))
		if got := ids(res); !slices.Equal(got, portIDs) {
			t.Errorf("%s: emulators %v, want %v", c.name, got, portIDs)
			continue
		}
		for _, e := range res.Emulators {
			id := e.Adapter.ID
			checkPort(t, c.name, e, roots[id], filepath.Join(roots[id], layouts[id]))
		}
		// No folder of these ports: nothing found, no error.
		if res := detectWith(t, envOf(c.goos, c.vars(t.TempDir()))); len(res.Emulators) != 0 {
			t.Errorf("%s: empty device found %v", c.name, ids(res))
		}
	}

	// EmuDeck: the save folders of the Flatpak ports link to Emulation/saves.
	home := t.TempDir()
	saves := filepath.Join(home, "Emulation", "saves")
	targets := map[string]string{
		"ship-of-harkinian":  filepath.Join(saves, "soh"),
		"2-ship-2-harkinian": filepath.Join(saves, "2s2h"),
		"zelda64recomp":      filepath.Join(saves, "zelda64recomp"),
	}
	writeAll(t, targets["ship-of-harkinian"], map[string][]byte{"file1.sav": []byte("slot 1"), "global.sav": []byte("flags"), "x.otr": []byte("archive")})
	writeAll(t, targets["2-ship-2-harkinian"], map[string][]byte{"file1.sav": []byte("slot 1")})
	writeAll(t, targets["zelda64recomp"], map[string][]byte{"mm.n64.us.1.0.bin": []byte("progress")})
	roots := map[string]string{
		"ship-of-harkinian":  filepath.Join(home, ".var", "app", "com.shipofharkinian.ShipOfHarkinian", "data", "soh"),
		"2-ship-2-harkinian": filepath.Join(home, ".var", "app", "io.github.harbourmasters.2s2h", "data", "2s2h"),
		"zelda64recomp":      filepath.Join(home, ".var", "app", "io.github.zelda64recomp.zelda64recomp", "config", "Zelda64Recompiled"),
	}
	links := map[string]string{"ship-of-harkinian": "Save", "2-ship-2-harkinian": "saves", "zelda64recomp": "saves"}
	for id, root := range roots {
		writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets"), "settings.json": []byte("settings")})
		if err := os.Symlink(targets[id], filepath.Join(root, links[id])); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
	res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
	if got := ids(res); !slices.Equal(got, portIDs) {
		t.Fatalf("EmuDeck: emulators %v, want %v", got, portIDs)
	}
	for _, e := range res.Emulators {
		id := e.Adapter.ID
		// The Save is the target of the link: its Version is built from the
		// files of the target, and a write swaps the target, not the link.
		real, err := filepath.EvalSymlinks(targets[id])
		if err != nil {
			t.Fatal(err)
		}
		checkPort(t, "EmuDeck", e, roots[id], real)
	}
	for id, root := range roots {
		if info, err := os.Lstat(filepath.Join(root, links[id])); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("EmuDeck: the link of %s changed: %v", id, err)
		}
	}
}

// E03-REQ-55, INV-1, INV-2: the asset archives, settings, logs, mods,
// executables and ROMs of a port are never in a Version, wherever they lie,
// and detection writes nothing.
func TestPortAssetsNeverSaves(t *testing.T) {
	user := t.TempDir()
	local := filepath.Join(user, "AppData", "Local")
	soh := filepath.Join(user, "Documents", "Ship of Harkinian")
	writeAll(t, soh, sohFiles)
	recomp := filepath.Join(local, "Zelda64Recompiled")
	writeAll(t, recomp, recompFiles)
	before := map[string]bool{}
	for _, dir := range []string{soh, recomp} {
		err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
			before[p] = true
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	res := detectWith(t, envOf("windows", map[string]string{"USERPROFILE": user, "LOCALAPPDATA": local}))
	if got := ids(res); !slices.Equal(got, []string{"ship-of-harkinian", "zelda64recomp"}) {
		t.Fatalf("emulators %v", got)
	}
	for _, e := range res.Emulators {
		for _, s := range e.Saves {
			for _, f := range versionFiles(t, e.Adapter, s.Dir) {
				switch filepath.Ext(f) {
				case ".otr", ".o2r", ".z64", ".exe", ".appimage", ".json", ".ini", ".log":
					t.Errorf("%s: %s is in a Version", e.Adapter.ID, f)
				}
			}
			if s.Dir == e.Root {
				t.Errorf("%s: the root is a save folder", e.Adapter.ID)
			}
		}
	}
	for _, dir := range []string{soh, recomp} {
		err := filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
			if !before[p] {
				t.Errorf("detection created %s", p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// E03-REQ-53, AD-08: a port whose root holds no save folder (never played)
// is found without a Save; its Parent is known, no folder is created; a
// root linked by hand whose name is on the deny list gives no Save.
func TestPortWithoutSaveFolder(t *testing.T) {
	user := t.TempDir()
	soh := filepath.Join(user, "Documents", "Ship of Harkinian")
	writeAll(t, soh, map[string][]byte{"oot.otr": []byte("assets"), "shipofharkinian.json": []byte("settings")})
	res := detectWith(t, envOf("windows", map[string]string{"USERPROFILE": user}))
	if got := ids(res); !slices.Equal(got, []string{"ship-of-harkinian"}) {
		t.Fatalf("emulators %v", got)
	}
	e := res.Emulators[0]
	if e.Method != MethodAuto || len(e.Saves) != 0 || !slices.Equal(e.Profiles, []string{adapters.DeviceProfile}) {
		t.Errorf("port without saves: %+v", e)
	}
	if len(e.Parents) != 1 || e.Parents[0].Dir != soh || e.Parents[0].Name != "Save" || e.Parents[0].TitleID != "SOH" || e.Parents[0].ProfileID != adapters.DeviceProfile {
		t.Errorf("parents %+v", e.Parents)
	}
	if _, err := os.Stat(filepath.Join(soh, "Save")); !os.IsNotExist(err) {
		t.Errorf("detection created the save folder: %v", err)
	}

	// A root linked by hand whose name is on the deny list gives no save.
	bios := filepath.Join(t.TempDir(), "bios")
	writeAll(t, bios, sohFiles)
	env := envOf("windows", nil)
	env.ManualRoots = map[string]string{"ship-of-harkinian": bios}
	res = detectWith(t, env)
	if got := ids(res); !slices.Equal(got, []string{"ship-of-harkinian"}) {
		t.Fatalf("manual root: emulators %v", got)
	}
	if e := res.Emulators[0]; e.Method != MethodManual || len(e.Saves) != 0 {
		t.Errorf("manual root on the deny list: %+v", e)
	}
}

// INV-2: a save folder linked to a target whose path crosses a folder of the
// deny list (bios) gives no Save; the Parent stays known.
func TestPortLinkIntoDeniedFolder(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "Emulation", "bios", "soh")
	writeAll(t, target, map[string][]byte{"file1.sav": []byte("slot 1")})
	root := filepath.Join(home, ".local", "share", "soh")
	writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
	if err := os.Symlink(target, filepath.Join(root, "Save")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
	e := emulator(t, res, "ship-of-harkinian")
	if len(e.Saves) != 0 {
		t.Errorf("a save linked into a bios folder was found: %+v", e.Saves)
	}
	if len(e.Parents) != 1 || e.Parents[0].TitleID != "SOH" {
		t.Errorf("parents %+v", e.Parents)
	}
}
