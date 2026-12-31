package detect

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/romhash"
)

// vacantRetro lists the places detection gives to saves that do not exist, as
// adapter: path under root, and checks that detection created nothing.
func vacantRetro(t *testing.T, root string, wanted ...string) []string {
	t.Helper()
	env := envOf("windows", map[string]string{"APPDATA": filepath.Dir(root)})
	env.Wanted = map[string]map[string]bool{}
	for _, a := range embedded(t).Adapters {
		env.Wanted[a.ID] = map[string]bool{}
		for _, id := range wanted {
			env.Wanted[a.ID][id] = true
		}
	}
	var out []string
	for _, e := range detectWith(t, env).Emulators {
		for _, s := range e.Saves {
			if !s.Vacant {
				continue
			}
			p := filepath.Join(s.Dir, s.File)
			if _, err := os.Lstat(p); !os.IsNotExist(err) {
				t.Errorf("%s exists: %v", p, err)
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, e.Adapter.ID+": "+filepath.ToSlash(rel))
		}
	}
	return out
}

// A game RetroArch knows and has no save of comes with the file RetroArch will
// read: in the folder of its core or not, under the name of its ROM. Nothing
// comes when the core, the folder or the name is not certain.
func TestRetroArchVacantSaves(t *testing.T) {
	rom, other := testROM("a game never played here"), testROM("another game")
	hash := romhash.Sum(romhash.RuleSNES, rom)
	const (
		sorted = "sort_savefiles_enable = \"true\"\n"
		flat   = "sort_savefiles_enable = \"false\"\n"
		name   = "Never Played (Europe)"
		inCore = "retroarch-snes9x: saves/Snes9x/" + name + ".srm"
		direct = "retroarch-snes9x: saves/" + name + ".srm"
		infoS  = "supported_extensions = \"smc|sfc|swc\"\n"
	)
	const snes9x = "/cores/snes9x_libretro.dll"
	type device struct {
		cfg   string
		core  string            // core_path of the entry of the game, "" for no entry
		files map[string][]byte // under the root; "roms/" is the content folder
		// change edits the files that every device has.
		change func(files map[string][]byte)
	}
	cases := []struct {
		name string
		d    device
		want []string
	}{
		{"a folder per core", device{cfg: sorted, core: snes9x}, []string{inCore}},
		{"one folder", device{cfg: flat, core: snes9x}, []string{direct}},
		{"another core of the same saves", device{cfg: sorted, core: "/cores/bsnes_libretro.dll"},
			[]string{"retroarch-bsnes: saves/bsnes/" + name + ".srm"}},
		{"a core no Adapter names", device{cfg: sorted, core: "/cores/invented_libretro.dll"}, nil},
		{"no core named, none installed", device{cfg: sorted, core: "DETECT"}, nil},
		{"the only core that opens it", device{cfg: sorted, core: "DETECT", files: map[string][]byte{
			"cores/snes9x_libretro.dll": nil, "info/snes9x_libretro.info": []byte(infoS),
			"cores/mgba_libretro.dll": nil, "info/mgba_libretro.info": []byte("supported_extensions = \"gb|gba\"\n"),
		}}, []string{inCore}},
		{"in the content folder only", device{cfg: sorted, files: map[string][]byte{
			"cores/snes9x_libretro.dll": nil, "info/snes9x_libretro.info": []byte(infoS),
		}}, []string{inCore}},
		{"two cores open it", device{cfg: sorted, core: "DETECT", files: map[string][]byte{
			"cores/snes9x_libretro.dll": nil, "info/snes9x_libretro.info": []byte(infoS),
			"cores/invented_libretro.dll": nil, "info/invented_libretro.info": []byte(infoS),
		}}, nil},
		{"a core that says nothing of itself", device{cfg: sorted, core: "DETECT", files: map[string][]byte{
			"cores/snes9x_libretro.dll": nil, "info/snes9x_libretro.info": []byte(infoS), "cores/odd_libretro.dll": nil,
		}}, nil},
		{"two cores played it", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"playlists/builtin/content_history.lpl": nil,
		}, change: func(files map[string][]byte) {
			files["playlists/builtin/content_history.lpl"] = []byte(strings.ReplaceAll(string(files["playlists/SNES.lpl"]), "snes9x", "bsnes"))
		}}, nil},
		{"settings that do not tell", device{core: snes9x}, nil},
		{"the saves tell: a folder per core", device{core: snes9x, files: map[string][]byte{"saves/mGBA/x.srm": other}}, []string{inCore}},
		{"the saves tell: one folder", device{core: snes9x, files: map[string][]byte{"saves/x.srm": other}}, []string{direct}},
		{"the saves tell both", device{core: snes9x, files: map[string][]byte{"saves/x.srm": other, "saves/mGBA/y.srm": other}}, nil},
		{"a folder per content", device{cfg: sorted + "sort_savefiles_by_content_enable = \"true\"\n", core: snes9x}, nil},
		{"beside the ROMs", device{cfg: sorted + "savefiles_in_content_dir = \"true\"\n", core: snes9x}, nil},
		{"a folder of saves not found", device{cfg: sorted + "savefile_directory = \"/nowhere/at/all\"\n", core: snes9x}, nil},
		{"settings of the core", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"config/Snes9x/Snes9x.cfg": []byte("savefile_directory = \"/elsewhere\"\n"),
		}}, nil},
		{"other settings of the core", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"config/Snes9x/Snes9x.cfg": []byte("video_smooth = \"true\"\n"),
		}}, []string{inCore}},
		{"a save of this name elsewhere", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"saves/" + strings.ToUpper(name) + ".srm": other,
		}}, nil},
		{"two copies under two names", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"roms/Copy.sfc": rom, "cores/snes9x_libretro.dll": nil, "info/snes9x_libretro.info": []byte(infoS),
		}}, nil},
		{"two copies under one name", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"roms/again/" + name + ".sfc": rom,
		}}, []string{inCore}},
		{"another game under this name", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"roms/again/" + name + ".sfc": other,
		}}, nil},
		{"a game of another system under this name, one folder", device{cfg: flat, core: snes9x, files: map[string][]byte{
			"roms/gba/" + name + ".gba": other,
		}}, nil},
		{"a game of another system under this name, a folder per core", device{cfg: sorted, core: snes9x, files: map[string][]byte{
			"roms/gba/" + name + ".gba": other,
		}}, []string{inCore}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "RetroArch")
			game := filepath.Join(root, "roms", name+".sfc")
			files := map[string][]byte{
				"roms/" + name + ".sfc": rom,
				"roms/Unrelated.sfc":    other,
				"retroarch.cfg":         []byte("rgui_browser_directory = \"" + filepath.Join(root, "roms") + "\"\n" + c.d.cfg),
			}
			if c.d.core != "" {
				files["playlists/SNES.lpl"] = playlist(t, [3]string{game, "", c.d.core})
			}
			maps.Copy(files, c.d.files)
			if c.d.change != nil {
				c.d.change(files)
			}
			writeAll(t, root, files)
			if err := os.MkdirAll(filepath.Join(root, "saves"), 0o755); err != nil {
				t.Fatal(err)
			}
			if got := vacantRetro(t, root, hash); !slices.Equal(got, c.want) {
				t.Errorf("vacant = %q, want %q", got, c.want)
			}
			if got := vacantRetro(t, root); len(got) != 0 {
				t.Errorf("vacant = %q for an account without the game", got)
			}
			if c.want != nil {
				// A search cut short tells nothing, rather than something wrong.
				defer func(d time.Duration) { vacantBudget = d }(vacantBudget)
				vacantBudget = -1
				if got := vacantRetro(t, root, hash); len(got) != 0 {
					t.Errorf("vacant = %q for a search cut short", got)
				}
			}
		})
	}
}

// The save of a ROM in an archive takes the name of the one or the other: only
// an archive named as its ROM is certain.
func TestRetroArchVacantSaveOfAnArchive(t *testing.T) {
	rom := testROM("a game in an archive")
	for archive, want := range map[string][]string{
		"Game (Europe).zip": {"retroarch-snes9x: saves/Snes9x/Game (Europe).srm"},
		"pack.zip":          nil,
	} {
		root := filepath.Join(t.TempDir(), "RetroArch")
		writeAll(t, root, map[string][]byte{
			"roms/" + archive:    zipOf(t, "Game (Europe).sfc", rom),
			"retroarch.cfg":      []byte("sort_savefiles_enable = \"true\"\n"),
			"playlists/SNES.lpl": playlist(t, [3]string{filepath.Join(root, "roms", archive) + "#Game (Europe).sfc", "", "/cores/snes9x_libretro.dll"}),
			"saves/x/none.txt":   nil,
		})
		if got := vacantRetro(t, root, romhash.Sum(romhash.RuleSNES, rom)); !slices.Equal(got, want) {
			t.Errorf("%s: vacant = %q, want %q", archive, got, want)
		}
	}
}
