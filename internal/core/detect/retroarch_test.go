package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Synthetic ROMs and saves of story 3.5: a few invented bytes each.
var (
	romUSA    = []byte("invented SNES game, USA release")
	romEurope = []byte("invented SNES game, European release")
	romNES    = append(append([]byte("NES\x1a"), make([]byte, 12)...), "abc"...)
)

// retroIDs are the Adapters of RetroArch in the embedded catalogue, in
// catalogue order.
var retroIDs = []string{
	"retroarch-snes9x", "retroarch-bsnes", "retroarch-fceumm", "retroarch-nestopia",
	"retroarch-mgba", "retroarch-gambatte", "retroarch-genesis-plus-gx", "retroarch",
}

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
			if e.Method != MethodAuto || e.Root != root || !slices.Equal(e.Profiles, []string{"retroarch"}) || len(e.Parents) != 0 {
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
// in core_name; several cores, DETECT or a core no Adapter names give the
// generic Adapter, which hashes no ROM. A ROM in an archive is not hashed,
// and a content of another system is not the ROM of a save.
func TestRetroArchPlaylist(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	elsewhere := filepath.Join(dir, "games")
	content := filepath.Join(dir, "roms")
	romMD := []byte("invented Mega Drive game")
	writeAll(t, elsewhere, map[string][]byte{
		"jeu.sfc": romUSA, "duo.sfc": romEurope, "nes.nes": romNES, "sonic.md": romMD,
		"n64.z64": []byte("invented N64 game"), "Tetris.gb": []byte("invented Game Boy game"),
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
			[3]string{filepath.Join(elsewhere, "n64.z64"), "Nintendo - Nintendo 64 (Mupen64Plus-Next)", corePath("mupen64plus_next")}),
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
	snes := titles("retroarch-snes9x")
	if len(snes) != 2 || snes["jeu.srm"].TitleID != romhash.Sum(romhash.RuleSNES, romUSA) || snes["arch.srm"].TitleID != "arch" || snes["arch.srm"].ROMHash != "" {
		t.Errorf("snes9x %+v", snes)
	}
	if nes := titles("retroarch-nestopia"); len(nes) != 1 || nes["nes.srm"].TitleID != "900150983cd24fb0d6963f7d28e17f72" {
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
	if len(generic) != 3 || generic["duo.srm"].TitleID != "duo" || generic["det.srm"].TitleID != "det" || generic["n64.srm"].TitleID != "n64" {
		t.Errorf("generic %+v", generic)
	}
	for f, s := range generic {
		if s.ROMHash != "" {
			t.Errorf("generic %s: the ROM %s is hashed", f, s.ROMHash)
		}
	}
	if s := generic["duo.srm"]; s.Key.System != "retroarch" || s.Key.FormatFamily != "retroarch-unknown" {
		t.Errorf("generic key %+v", s.Key)
	}
	if bsnes := titles("retroarch-bsnes"); len(bsnes) != 0 {
		t.Errorf("bsnes %+v", bsnes)
	}
}

// RetroArch abbreviates rgui_browser_directory: "~/" is the home folder
// (HOME, else USERPROFILE), ":/" the RetroArch folder, with '/' or '\'.
func TestRetroArchContentFolderForms(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "RetroArch")
	for _, d := range []string{filepath.Join(home, "Roms", "snes"), filepath.Join(root, "Roms", "snes")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, value string
		vars        map[string]string
		want        string
	}{
		{"home with /", "~/Roms/snes", map[string]string{"HOME": home}, filepath.Join(home, "Roms", "snes")},
		{"home with \\", `~\Roms\snes`, map[string]string{"USERPROFILE": home}, filepath.Join(home, "Roms", "snes")},
		{"root with /", ":/Roms/snes", nil, filepath.Join(root, "Roms", "snes")},
		{"root with \\", `:\Roms\snes`, nil, filepath.Join(root, "Roms", "snes")},
		{"no home", "~/Roms/snes", nil, ""},
		{"relative", "Roms/snes", map[string]string{"HOME": home}, ""},
		{"missing folder", "~/Other", map[string]string{"HOME": home}, ""},
	}
	for _, c := range cases {
		writeAll(t, root, map[string][]byte{"retroarch.cfg": config(c.value)})
		if got := contentFolder(root, func(k string) string { return c.vars[k] }); got != c.want {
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
		"saves/Mupen64Plus-Next/Other.srm":        []byte("n64"),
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

// The same game seen twice by one Adapter keeps one Save: the file sorted by
// core wins over the file directly in saves.
func TestRetroArchDuplicateTitle(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "retroarch")
	rom := filepath.Join(dir, "jeu.sfc")
	writeAll(t, dir, map[string][]byte{"jeu.sfc": romUSA})
	writeAll(t, root, map[string][]byte{
		"saves/Snes9x/jeu.srm": []byte("sorted"),
		"saves/jeu.srm":        []byte("flat"),
		"playlists/snes.lpl":   playlist(t, [3]string{rom, snes9xName, corePath("snes9x")}),
	})
	res := detectWith(t, envOf("linux", map[string]string{"XDG_CONFIG_HOME": dir}))
	saves := emulator(t, res, "retroarch-snes9x").Saves
	if len(saves) != 1 || saves[0].Dir != filepath.Join(root, "saves", "Snes9x") {
		t.Errorf("saves %+v", saves)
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
