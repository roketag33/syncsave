package detect

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Synthetic ROMs and saves of story 3.5: invented bytes, padded to
// romhash.MinBytes so that they are hashed.
var (
	romUSA    = testROM("invented SNES game, USA release")
	romEurope = testROM("invented SNES game, European release")
	romNES    = append(append([]byte("NES\x1a"), make([]byte, 12)...), testROM("abc")...)
)

// testROM returns an invented ROM: text, then padding up to
// romhash.MinBytes past the text.
func testROM(text string) []byte {
	return append([]byte(text), make([]byte, romhash.MinBytes)...)
}

// retroIDs are the Adapters of RetroArch in the embedded catalogue, in
// catalogue order, but the retired ones, which another core replaces.
var retroIDs = func() []string {
	c, err := adapters.Embedded()
	if err != nil {
		panic(err)
	}
	var out []string
	for _, a := range c.Adapters {
		if a.ID == adapters.RetroArchGroup || strings.HasPrefix(a.ID, adapters.RetroArchGroup+"-") {
			out = append(out, a.ID)
		}
	}
	return out
}()

func writeAll(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Display names RetroArch writes in the core_name of a playlist entry.
const (
	snes9xName = "Nintendo - SNES / SFC (Snes9x - Current)"
	bsnesName  = "Nintendo - SNES / SFC (bsnes)"
)

// corePath returns the core_path RetroArch writes for a core library on
// Linux.
func corePath(lib string) string {
	return "/home/deck/.config/retroarch/cores/" + lib + "_libretro.so"
}

// playlist returns a JSON playlist of RetroArch with the given (path,
// core_name, core_path) items.
func playlist(t *testing.T, items ...[3]string) []byte {
	t.Helper()
	type item struct {
		Path     string `json:"path"`
		Label    string `json:"label"`
		CorePath string `json:"core_path"`
		CoreName string `json:"core_name"`
	}
	pl := struct {
		Version string `json:"version"`
		Items   []item `json:"items"`
	}{Version: "1.5", Items: []item{}}
	for _, it := range items {
		pl.Items = append(pl.Items, item{Path: it[0], Label: "invented", CoreName: it[1], CorePath: it[2]})
	}
	raw, err := json.Marshal(pl)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// config returns a retroarch.cfg whose content folder is dir.
func config(dir string) []byte {
	return []byte("video_driver = \"gl\"\nrgui_browser_directory = \"" + dir + "\"\nsavefile_directory = \"default\"\n")
}

func envOf(goos string, vars map[string]string) Env {
	return Env{OS: goos, Getenv: func(k string) string { return vars[k] }}
}

// emulator returns the emulator of an Adapter in a result.
func emulator(t *testing.T, res Result, id string) Emulator {
	t.Helper()
	for _, e := range res.Emulators {
		if e.Adapter.ID == id {
			return e
		}
	}
	t.Fatalf("%s not found in %d emulators", id, len(res.Emulators))
	return Emulator{}
}

func ids(res Result) []string {
	var out []string
	for _, e := range res.Emulators {
		out = append(out, e.Adapter.ID)
	}
	return out
}

func detectWith(t *testing.T, env Env) Result {
	t.Helper()
	res, err := Detect(embedded(t), env)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return res
}

// E03-REQ-37, INV-14: RetroArch is found at its default locations, without
// a typed path: Windows, Linux, Flatpak, and EmuDeck whose saves folder is a
// link; each Adapter of RetroArch with the method auto.
func TestRetroArchFoundOnEachSystem(t *testing.T) {
	save := map[string][]byte{"saves/Snes9x/Invented Game (USA).srm": []byte("progress")}
	cases := []struct {
		name, goos string
		vars       func(dir string) map[string]string
		root       string
	}{
		{"windows", "windows", func(d string) map[string]string { return map[string]string{"SYSTEMDRIVE": d} }, "RetroArch-Win64"},
		{"windows appdata", "windows", func(d string) map[string]string { return map[string]string{"APPDATA": d} }, "RetroArch"},
		{"linux", "linux", func(d string) map[string]string { return map[string]string{"XDG_CONFIG_HOME": d, "HOME": d} }, "retroarch"},
		{"linux home", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} }, ".config/retroarch"},
		{"flatpak", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} }, ".var/app/org.libretro.RetroArch/config/retroarch"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		root := filepath.Join(dir, filepath.FromSlash(c.root))
		writeAll(t, root, save)
		res := detectWith(t, envOf(c.goos, c.vars(dir)))
		if got := ids(res); !slices.Equal(got, retroIDs) {
			t.Errorf("%s: emulators %v, want %v", c.name, got, retroIDs)
			continue
		}
		for _, e := range res.Emulators {
			if e.Method != MethodAuto || e.Root != root || !slices.Contains([]string{"retroarch", "device"}, strings.Join(e.Profiles, " ")) || len(e.Parents) != 0 {
				t.Errorf("%s: %s method %s, root %q, profiles %v, parents %v", c.name, e.Adapter.ID, e.Method, e.Root, e.Profiles, e.Parents)
			}
		}
		snes := emulator(t, res, "retroarch-snes9x")
		if len(snes.Saves) != 1 || snes.Saves[0].File != "Invented Game (USA).srm" || snes.Saves[0].Dir != filepath.Join(root, "saves", "Snes9x") {
			t.Errorf("%s: saves %+v", c.name, snes.Saves)
		}
		// No RetroArch folder: nothing found, no error.
		if res := detectWith(t, envOf(c.goos, c.vars(t.TempDir()))); len(res.Emulators) != 0 {
			t.Errorf("%s: empty device found %v", c.name, ids(res))
		}
	}

	// EmuDeck: Flatpak RetroArch whose saves folder links to Emulation/.
	home := t.TempDir()
	target := filepath.Join(home, "Emulation", "saves", "retroarch", "saves")
	writeAll(t, target, map[string][]byte{"Snes9x/Invented Game (USA).srm": []byte("progress")})
	root := filepath.Join(home, ".var", "app", "org.libretro.RetroArch", "config", "retroarch")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "saves")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
	snes := emulator(t, res, "retroarch-snes9x")
	if snes.Method != MethodAuto || len(snes.Saves) != 1 || snes.Saves[0].Dir != filepath.Join(root, "saves", "Snes9x") {
		t.Errorf("EmuDeck: %s, saves %+v", snes.Method, snes.Saves)
	}
}

// E03-REQ-38, E03-REQ-39: a save sorted by core belongs to the Adapter of
// that core; its Game is the hash of the ROM found in the content folder.
func TestRetroArchSortedByCore(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "RetroArch-Win64")
	roms := filepath.Join(dir, "Roms")
	// The ROM sits two folders deep; a file of the same base name with
	// another extension, and one too deep for the search, are not ROMs of
	// the core.
	writeAll(t, roms, map[string][]byte{
		"Nintendo/snes/Invented Game (USA).sfc": romUSA,
		"Invented Game (USA).txt":               []byte("notes"),
		"a/b/c/d/Lost Game.sfc":                 romEurope,
	})
	writeAll(t, root, map[string][]byte{
		"saves/Snes9x/Invented Game (USA).srm": []byte("progress"),
		"saves/Snes9x/Lost Game.srm":           []byte("progress"),
		"retroarch.cfg":                        config(roms),
	})
	var hashed []string
	env := envOf("windows", map[string]string{"SYSTEMDRIVE": dir})
	env.HashROM = func(rule, p string) (string, error) {
		hashed = append(hashed, rule+" "+filepath.Base(p))
		return romhash.File(rule, p)
	}
	res := detectWith(t, env)
	snes := emulator(t, res, "retroarch-snes9x")
	if len(snes.Saves) != 2 {
		t.Fatalf("snes9x saves %+v", snes.Saves)
	}
	want := romhash.Sum(romhash.RuleSNES, romUSA)
	var s Save
	for _, sv := range snes.Saves {
		if sv.File == "Invented Game (USA).srm" {
			s = sv
		} else if sv.TitleID != "lost-game" || sv.ROMHash != "" {
			t.Errorf("a ROM below the depth of the search was found: %+v", sv)
		}
	}
	if s.TitleID != want || s.ROMHash != want || s.ProfileID != "retroarch" || s.File != "Invented Game (USA).srm" {
		t.Errorf("save %+v, want title %s", s, want)
	}
	if s.Key != (protocol.SaveKey{System: "snes", TitleID: want, FormatFamily: "retroarch-snes9x", Slot: "battery"}) {
		t.Errorf("key %+v", s.Key)
	}
	if !slices.Equal(hashed, []string{"snes Invented Game (USA).sfc"}) {
		t.Errorf("hashed %v", hashed)
	}
	for _, id := range retroIDs[1:] {
		if e := emulator(t, res, id); len(e.Saves) != 0 {
			t.Errorf("%s: saves %+v", id, e.Saves)
		}
	}
}

// E03-REQ-38, E03-REQ-45: a save directly in saves takes the core of its
// playlist entry, read in core_path (core_name holds a display name), else
// in core_name; cores of compatible families give the first of them,
// DETECT alone or a core no Adapter names give the generic Adapter, which
// hashes no ROM. A ROM in an archive that cannot be read is not hashed, and
// a content of another system is not the ROM of a save.
func TestRetroArchPlaylist(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	elsewhere := filepath.Join(dir, "games")
	content := filepath.Join(dir, "roms")
	romMD := testROM("invented Mega Drive game")
	writeAll(t, elsewhere, map[string][]byte{
		"jeu.sfc": romUSA, "duo.sfc": romEurope, "nes.nes": romNES, "sonic.md": romMD,
		"n64.z64": testROM("invented N64 game"), "Tetris.gb": testROM("invented Game Boy game"),
		// The archive exists: its entry is found, and not hashed.
		"arch.zip": []byte("PK invented archive"),
	})
	// A loose copy in the content folder, which an archive entry must not
	// let through.
	writeAll(t, content, map[string][]byte{"arch.sfc": romEurope})
	winSnes := `C:\RetroArch-Win64\cores\snes9x_libretro.dll`
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":           config(content),
		"saves/jeu.srm":           []byte("a"),
		"saves/duo.srm":           []byte("b"),
		"saves/det.srm":           []byte("c"),
		"saves/nes.srm":           []byte("d"),
		"saves/arch.srm":          []byte("e"),
		"saves/n64.srm":           []byte("f"),
		"saves/sonic.srm":         []byte("g"),
		"saves/FCEUmm/Tetris.srm": []byte("h"),
		"playlists/Nintendo - Super Nintendo Entertainment System.lpl": playlist(t,
			[3]string{filepath.Join(elsewhere, "jeu.sfc"), snes9xName, corePath("snes9x")},
			[3]string{filepath.Join(elsewhere, "duo.sfc"), snes9xName, winSnes},
			[3]string{filepath.Join(elsewhere, "duo.sfc"), bsnesName, corePath("bsnes")},
			[3]string{filepath.Join(elsewhere, "det.sfc"), "DETECT", "DETECT"},
			[3]string{filepath.Join(elsewhere, "arch.zip") + "#arch.sfc", snes9xName, winSnes},
		),
		// Only core_name, equal to the library name.
		"playlists/Nintendo - NES.lpl": playlist(t, [3]string{filepath.Join(elsewhere, "nes.nes"), "Nestopia", "DETECT"}),
		"playlists/Nintendo - N64.lpl": playlist(t,
			[3]string{filepath.Join(elsewhere, "n64.z64"), "Nintendo - Nintendo 64 (Invented)", corePath("invented_n64")}),
		"playlists/Sega - Mega Drive.lpl": playlist(t,
			[3]string{filepath.Join(elsewhere, "sonic.md"), "Sega - MS/GG/MD/CD (Genesis Plus GX)", corePath("genesis_plus_gx")}),
		"playlists/Nintendo - Game Boy.lpl": playlist(t,
			[3]string{filepath.Join(elsewhere, "Tetris.gb"), "Nintendo - Game Boy / Color (Gambatte)", corePath("gambatte")}),
		"playlists/broken.lpl": []byte("not json"),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	titles := func(id string) map[string]Save {
		out := map[string]Save{}
		for _, s := range emulator(t, res, id).Saves {
			out[s.File] = s
		}
		return out
	}
	// duo.sfc names Snes9x and bsnes, whose families are compatible: the
	// first of them in catalogue order holds it (follow-up review, M1).
	snes := titles("retroarch-snes9x")
	if len(snes) != 3 || snes["jeu.srm"].TitleID != romhash.Sum(romhash.RuleSNES, romUSA) || snes["arch.srm"].TitleID != "arch" || snes["arch.srm"].ROMHash != "" ||
		snes["duo.srm"].TitleID != romhash.Sum(romhash.RuleSNES, romEurope) {
		t.Errorf("snes9x %+v", snes)
	}
	if s := snes["jeu.srm"]; s.Ref != "jeu" {
		t.Errorf("the reference of a save with a ROM: %q", s.Ref)
	}
	if nes := titles("retroarch-nestopia"); len(nes) != 1 || nes["nes.srm"].TitleID != romhash.Sum(romhash.RuleNES, romNES) {
		t.Errorf("nestopia %+v", nes)
	}
	if md := titles("retroarch-genesis-plus-gx"); len(md) != 1 || md["sonic.srm"].TitleID != romhash.Sum(romhash.RulePlain, romMD) {
		t.Errorf("genesis plus gx %+v", md)
	}
	// Tetris.gb has the base name of the FCEUmm save: it is not its ROM.
	if fc := titles("retroarch-fceumm"); len(fc) != 1 || fc["Tetris.srm"].TitleID != "tetris" || fc["Tetris.srm"].ROMHash != "" {
		t.Errorf("fceumm %+v", fc)
	}
	if gb := titles("retroarch-gambatte"); len(gb) != 0 {
		t.Errorf("gambatte %+v", gb)
	}
	generic := titles("retroarch")
	if len(generic) != 2 || generic["det.srm"].TitleID != "det" || generic["n64.srm"].TitleID != "n64" {
		t.Errorf("generic %+v", generic)
	}
	for f, s := range generic {
		if s.ROMHash != "" {
			t.Errorf("generic %s: the ROM %s is hashed", f, s.ROMHash)
		}
	}
	if s := generic["det.srm"]; s.Key.System != "retroarch" || s.Key.FormatFamily != "retroarch-unknown" {
		t.Errorf("generic key %+v", s.Key)
	}
	if bsnes := titles("retroarch-bsnes"); len(bsnes) != 0 {
		t.Errorf("bsnes %+v", bsnes)
	}
}

// configRoot reads root/retroarch.cfg as detection does, on a device of
// system goos.
func configRoot(root, goos string, vars map[string]string) *retroRoot {
	cfg, _ := readConfig(savefs.Host{}, root)
	return &retroRoot{fsys: savefs.Host{}, root: root, goos: goos, getenv: func(k string) string { return vars[k] }, cfg: cfg}
}

// RetroArch abbreviates rgui_browser_directory: "~/" is the home folder
// (HOME, else USERPROFILE), ":/" the folder of the executable, with '/' or
// '\'. ":/" is only known for the portable RetroArch of Windows, whose root
// holds retroarch.exe (follow-up review of story 3.5, L4).
func TestRetroArchContentFolderForms(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "RetroArch")
	for _, d := range []string{filepath.Join(home, "Roms", "snes"), filepath.Join(root, "Roms", "snes")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, value, goos string
		exe               bool
		vars              map[string]string
		want              string
	}{
		{"home with /", "~/Roms/snes", "linux", false, map[string]string{"HOME": home}, filepath.Join(home, "Roms", "snes")},
		{"home with \\", `~\Roms\snes`, "windows", false, map[string]string{"USERPROFILE": home}, filepath.Join(home, "Roms", "snes")},
		{"portable root with /", ":/Roms/snes", "windows", true, nil, filepath.Join(root, "Roms", "snes")},
		{"portable root with \\", `:\Roms\snes`, "windows", true, nil, filepath.Join(root, "Roms", "snes")},
		{"root without the executable", ":/Roms/snes", "windows", false, nil, ""},
		{"root on linux", ":/Roms/snes", "linux", true, nil, ""},
		{"no home", "~/Roms/snes", "linux", false, nil, ""},
		{"relative", "Roms/snes", "linux", false, map[string]string{"HOME": home}, ""},
		{"missing folder", "~/Other", "linux", false, map[string]string{"HOME": home}, ""},
		{"default", "default", "linux", false, map[string]string{"HOME": home}, ""},
	}
	exe := filepath.Join(root, "retroarch.exe")
	for _, c := range cases {
		writeAll(t, root, map[string][]byte{"retroarch.cfg": config(c.value)})
		os.Remove(exe)
		if c.exe {
			writeAll(t, root, map[string][]byte{"retroarch.exe": []byte("invented executable")})
		}
		if got := configRoot(root, c.goos, c.vars).configDir(cfgContent); got != c.want {
			t.Errorf("%s: content folder %q, want %q", c.name, got, c.want)
		}
	}
}

// E03-REQ-41, E03-REQ-42, E03-REQ-45: without a ROM, a save is named by a
// reference read from its name; two regions are two Games; a folder of a
// core no Adapter names goes to the generic Adapter.
func TestRetroArchWithoutROMAndRegions(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	roms := filepath.Join(dir, "roms")
	writeAll(t, roms, map[string][]byte{"Invented Game (USA).sfc": romUSA, "Invented Game (Europe).smc": romEurope})
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":                           config(roms),
		"saves/Snes9x/Invented Game (USA).srm":    []byte("usa"),
		"saves/Snes9x/Invented Game (Europe).srm": []byte("europe"),
		"saves/Snes9x/Lost Game (Japan).srm":      []byte("no rom"),
		"saves/Invented N64/Other.srm":            []byte("n64"),
		"saves/Flat Game.srm":                     []byte("no playlist"),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	got := map[string]string{}
	for _, s := range emulator(t, res, "retroarch-snes9x").Saves {
		got[s.File] = s.TitleID
	}
	want := map[string]string{
		"Invented Game (USA).srm":    romhash.Sum(romhash.RuleSNES, romUSA),
		"Invented Game (Europe).srm": romhash.Sum(romhash.RuleSNES, romEurope),
		"Lost Game (Japan).srm":      "lost-game-japan",
	}
	if len(got) != len(want) {
		t.Errorf("snes9x saves %v, want %v", got, want)
	}
	for f, title := range want {
		if got[f] != title {
			t.Errorf("%s: title %q, want %q", f, got[f], title)
		}
	}
	generic := map[string]string{}
	for _, s := range emulator(t, res, "retroarch").Saves {
		generic[s.File] = s.TitleID
		if s.ROMHash != "" {
			t.Errorf("generic %s has a ROM hash", s.File)
		}
	}
	if len(generic) != 2 || generic["Other.srm"] != "other" || generic["Flat Game.srm"] != "flat-game" {
		t.Errorf("generic %v", generic)
	}
}

// The same game seen twice by one Adapter (follow-up review, M2): when
// retroarch.cfg tells where RetroArch writes its saves
// (sort_savefiles_enable), the file of the other place is stale and left
// out; otherwise, and for two files of the same place, both are kept: the
// Daemon holds them and shows them.
func TestRetroArchDuplicateTitle(t *testing.T) {
	for _, c := range []struct {
		name, cfg string
		want      []string
	}{
		{"unknown", "", []string{"flat", "sorted"}},
		{"sorted", "sort_savefiles_enable = \"true\"\n", []string{"sorted"}},
		{"flat", "sort_savefiles_enable = \"false\"\n", []string{"flat"}},
	} {
		dir := t.TempDir()
		root := filepath.Join(dir, "retroarch")
		rom := filepath.Join(dir, "jeu.sfc")
		writeAll(t, dir, map[string][]byte{"jeu.sfc": romUSA})
		writeAll(t, root, map[string][]byte{
			"saves/Snes9x/jeu.srm": []byte("sorted"),
			"saves/jeu.srm":        []byte("flat"),
			"playlists/snes.lpl":   playlist(t, [3]string{rom, snes9xName, corePath("snes9x")}),
			"retroarch.cfg":        []byte(c.cfg),
		})
		res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
		var got []string
		want := romhash.Sum(romhash.RuleSNES, romUSA)
		for _, s := range emulator(t, res, "retroarch-snes9x").Saves {
			if s.TitleID != want {
				t.Errorf("%s: title %q", c.name, s.TitleID)
			}
			place := "flat"
			if s.Dir == filepath.Join(root, "saves", "Snes9x") {
				place = "sorted"
			}
			got = append(got, place)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: saves %v, want %v", c.name, got, c.want)
		}
	}
	// Two files of one game in the same place, under two names: both kept.
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	roms := filepath.Join(dir, "roms")
	writeAll(t, roms, map[string][]byte{"Jeu (USA).sfc": romUSA, "jeu.sfc": romUSA})
	writeAll(t, root, map[string][]byte{
		"saves/Snes9x/Jeu (USA).srm": []byte("one"),
		"saves/Snes9x/jeu.srm":       []byte("two"),
		"retroarch.cfg":              append(config(roms), "sort_savefiles_enable = \"true\"\n"...),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	if saves := emulator(t, res, "retroarch-snes9x").Saves; len(saves) != 2 || saves[0].TitleID != saves[1].TitleID || saves[0].File == saves[1].File {
		t.Errorf("two names of one game: %+v", saves)
	}
}

// Follow-up review of story 3.5 (M1): the playlists of builtin/ (history,
// favourites) and of playlist_directory give the core of a save; cores of
// families that are not compatible give the generic Adapter; a save whose
// core is no longer known keeps the Adapter the Daemon recorded (Pinned),
// unless that Adapter is the generic one or is gone.
func TestRetroArchCoreFromHistoryAndPinned(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	games := filepath.Join(dir, "games")
	lists := filepath.Join(dir, "lists")
	writeAll(t, games, map[string][]byte{"hist.sfc": romUSA, "mixed.sfc": romEurope, "far.nes": romNES})
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":   []byte("playlist_directory = \"" + lists + "\"\n"),
		"saves/hist.srm":  []byte("a"),
		"saves/mixed.srm": []byte("b"),
		"saves/far.srm":   []byte("c"),
		"saves/gone.srm":  []byte("d"),
		"saves/bad.srm":   []byte("e"),
		"playlists/builtin/content_history.lpl": playlist(t,
			[3]string{filepath.Join(games, "hist.sfc"), snes9xName, corePath("snes9x")},
			[3]string{filepath.Join(games, "hist.sfc"), "DETECT", "DETECT"},
			[3]string{filepath.Join(games, "mixed.sfc"), snes9xName, corePath("snes9x")},
			[3]string{filepath.Join(games, "mixed.sfc"), "Nestopia", corePath("nestopia")},
		),
	})
	writeAll(t, lists, map[string][]byte{
		"builtin/content_favorites.lpl": playlist(t, [3]string{filepath.Join(games, "far.nes"), "FCEUmm", corePath("fceumm")}),
	})
	env := envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir})
	pins := map[string]string{
		filepath.Join(root, "saves", "gone.srm"): "retroarch-gambatte",
		filepath.Join(root, "saves", "bad.srm"):  "retroarch",
		// A recorded Adapter never wins over a core that is known now.
		filepath.Join(root, "saves", "hist.srm"): "retroarch-mgba",
	}
	env.Pinned = func(p string) (string, string, bool) {
		a, ok := pins[p]
		return a, "", ok
	}
	res := detectWith(t, env)
	files := func(id string) []string {
		var out []string
		for _, s := range emulator(t, res, id).Saves {
			out = append(out, s.File)
		}
		slices.Sort(out)
		return out
	}
	for id, want := range map[string][]string{
		"retroarch-snes9x":   {"hist.srm"},
		"retroarch-fceumm":   {"far.srm"},
		"retroarch-gambatte": {"gone.srm"},
		"retroarch-mgba":     nil,
		"retroarch":          {"bad.srm", "mixed.srm"},
	} {
		if got := files(id); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
	}
}

// Follow-up review of story 3.5 (M3, M4, L4): two ROMs of different content
// with the name of a save leave it to its reference, unless the Daemon
// recorded the hash of its ROM; a recorded hash also keeps a save whose ROM
// is gone; a relative playlist path is never read from the working folder.
func TestRetroArchAmbiguousAndPinnedROM(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	roms := filepath.Join(dir, "roms")
	writeAll(t, roms, map[string][]byte{
		"usa/Twin.sfc":    romUSA,
		"europe/Twin.smc": romEurope,
		"a/Same.sfc":      romUSA,
		"b/Same.sfc":      romUSA,
	})
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":            config(roms),
		"saves/Snes9x/Twin.srm":    []byte("a"),
		"saves/Snes9x/Same.srm":    []byte("b"),
		"saves/Snes9x/Gone.srm":    []byte("c"),
		"saves/Snes9x/Pinned.srm":  []byte("d"),
		"saves/Snes9x/Rel.srm":     []byte("e"),
		"playlists/relative.lpl":   playlist(t, [3]string{"roms/Rel.sfc", snes9xName, corePath("snes9x")}),
		"playlists/pinned-rom.lpl": playlist(t),
	})
	pinnedHash := romhash.Sum(romhash.RuleSNES, romEurope)
	env := envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir})
	env.Pinned = func(p string) (string, string, bool) {
		switch filepath.Base(p) {
		case "Gone.srm":
			return "retroarch-snes9x", pinnedHash, true
		case "Pinned.srm":
			// Recorded under another Adapter: its hash is not this one's.
			return "retroarch-bsnes", pinnedHash, true
		}
		return "", "", false
	}
	res := detectWith(t, env)
	got := map[string]Save{}
	for _, s := range emulator(t, res, "retroarch-snes9x").Saves {
		got[s.File] = s
	}
	want := map[string]string{
		"Twin.srm":   "twin",
		"Same.srm":   romhash.Sum(romhash.RuleSNES, romUSA),
		"Gone.srm":   pinnedHash,
		"Pinned.srm": "pinned",
		"Rel.srm":    "rel",
	}
	for f, title := range want {
		if got[f].TitleID != title {
			t.Errorf("%s: title %q, want %q", f, got[f].TitleID, title)
		}
	}
	if s := got["Gone.srm"]; s.ROMHash != pinnedHash || s.Ref != "gone" {
		t.Errorf("a recorded hash: %+v", s)
	}
}

// Follow-up review of story 3.5 (H1): the only ROM of a .zip archive is
// hashed, in the content folder or named by a playlist (archive.zip#entry);
// an archive of two ROMs, or a .7z, leaves the save to its reference.
func TestRetroArchZipROM(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	roms := filepath.Join(dir, "roms")
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	writeZip(t, filepath.Join(roms, "Zipped.zip"), map[string][]byte{"Zipped.sfc": romUSA, "readme.txt": []byte("notes")})
	writeZip(t, filepath.Join(roms, "Two.zip"), map[string][]byte{"a.sfc": romUSA, "b.sfc": romEurope})
	writeZip(t, filepath.Join(dir, "pack.zip"), map[string][]byte{"Named.smc": romEurope})
	writeAll(t, roms, map[string][]byte{"Seven.7z": []byte("7z invented archive")})
	writeAll(t, root, map[string][]byte{
		"retroarch.cfg":           config(roms),
		"saves/Snes9x/Zipped.srm": []byte("a"),
		"saves/Snes9x/Two.srm":    []byte("b"),
		"saves/Snes9x/Named.srm":  []byte("c"),
		"saves/Snes9x/Seven.srm":  []byte("d"),
		"playlists/snes.lpl": playlist(t,
			[3]string{filepath.Join(dir, "pack.zip") + "#Named.smc", snes9xName, corePath("snes9x")},
			[3]string{filepath.Join(roms, "Seven.7z") + "#Seven.sfc", snes9xName, corePath("snes9x")},
		),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	got := map[string]string{}
	for _, s := range emulator(t, res, "retroarch-snes9x").Saves {
		got[s.File] = s.TitleID
	}
	want := map[string]string{
		"Zipped.srm": romhash.Sum(romhash.RuleSNES, romUSA),
		"Two.srm":    "two",
		"Named.srm":  romhash.Sum(romhash.RuleSNES, romEurope),
		"Seven.srm":  "seven",
	}
	for f, title := range want {
		if got[f] != title {
			t.Errorf("%s: title %q, want %q", f, got[f], title)
		}
	}
}

// Follow-up review of story 3.5 (H7, L6): savefile_directory of
// retroarch.cfg is the saves folder when it names one; a folder per core
// that cannot be read is skipped without failing the detection; a playlist
// over 8 MiB is skipped.
func TestRetroArchSavefileDirectory(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	elsewhere := filepath.Join(dir, "Emulation", "saves")
	writeAll(t, elsewhere, map[string][]byte{"Snes9x/jeu.srm": []byte("moved"), "Locked/x.srm": []byte("x")})
	writeAll(t, root, map[string][]byte{
		"saves/Snes9x/old.srm": []byte("not used"),
		"retroarch.cfg":        []byte("savefile_directory = \"~/Emulation/saves\"\n"),
		"playlists/huge.lpl":   make([]byte, maxPlaylistBytes+1),
	})
	locked := filepath.Join(elsewhere, "Locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir, "HOME": dir}))
	snes := emulator(t, res, "retroarch-snes9x")
	if len(snes.Saves) != 1 || snes.Saves[0].File != "jeu.srm" || snes.Saves[0].Dir != filepath.Join(elsewhere, "Snes9x") {
		t.Errorf("saves %+v", snes.Saves)
	}
	if snes.SavesDir != elsewhere {
		t.Errorf("saves folder %q, want %q", snes.SavesDir, elsewhere)
	}
	// "default" keeps the saves folder of the root.
	writeAll(t, root, map[string][]byte{"retroarch.cfg": []byte("savefile_directory = \"default\"\n")})
	res = detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir, "HOME": dir}))
	if s := emulator(t, res, "retroarch-snes9x").Saves; len(s) != 1 || s[0].File != "old.srm" {
		t.Errorf("default: saves %+v", s)
	}
}

// writeZip writes a .zip archive of the given entries, sorted by name.
func writeZip(t *testing.T, p string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(entries))
	for n := range entries {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(entries[n]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// INV-1, INV-2, E03-REQ-40: ROMs, BIOS, save states, playlists and the
// configuration are never save candidates, nor the siblings of a write, nor
// a folder of the deny list.
func TestRetroArchForbiddenNeighbours(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	writeAll(t, root, map[string][]byte{
		"saves/Snes9x/jeu.srm":                      []byte("save"),
		"saves/Snes9x/jeu.sfc":                      romUSA,
		"saves/Snes9x/jeu.state":                    []byte("state"),
		"saves/Snes9x/jeu.state.auto":               []byte("state"),
		"saves/Snes9x/jeu.srm.bak":                  []byte("backup"),
		"saves/keys/jeu.srm":                        []byte("denied folder"),
		"saves/.syncsave-new-jeu.srm-0a1b/save.srm": []byte("sibling"),
		"saves/.syncsave-old-jeu.srm-0a1b":          []byte("sibling"),
		"system/bios.bin":                           []byte("bios"),
		"states/Snes9x/jeu.state":                   []byte("state"),
		"playlists/snes.lpl":                        playlist(t),
		"retroarch.cfg":                             []byte("x = y\n"),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	for _, e := range res.Emulators {
		for _, s := range e.Saves {
			if e.Adapter.ID != "retroarch-snes9x" || s.File != "jeu.srm" {
				t.Errorf("%s: unexpected save %s in %s", e.Adapter.ID, s.File, s.Dir)
			}
		}
	}
	if saves := emulator(t, res, "retroarch-snes9x").Saves; len(saves) != 1 || saves[0].TitleID != "jeu" {
		t.Errorf("saves %+v", saves)
	}
}

func TestRefOf(t *testing.T) {
	for base, want := range map[string]string{
		"Invented Game (USA)":          "invented-game-usa",
		"jeu":                          "jeu",
		"Jeu":                          "jeu",
		"Pokémon - Version Rouge":      "pok-mon---version-rouge",
		"a_b.c-d":                      "a_b.c-d",
		"  (Europe)  ":                 "europe",
		strings.Repeat("ab", 40):       strings.Repeat("ab", 32),
		strings.Repeat("a", 63) + " b": strings.Repeat("a", 63),
	} {
		if got := refOf(base); got != want {
			t.Errorf("refOf(%q) = %q, want %q", base, got, want)
		}
	}
	for _, base := range []string{"", "(((", "..", "日本語"} {
		got := refOf(base)
		if !strings.HasPrefix(got, "rom-") || len(got) != 4+16 {
			t.Errorf("refOf(%q) = %q, want rom-<16 hex>", base, got)
		}
	}
	if refOf("日本") == refOf("日本語") {
		t.Error("two names without a letter of the reference give the same reference")
	}
}
