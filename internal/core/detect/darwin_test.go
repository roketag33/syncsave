package detect

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/synthtest"
)

const macSupport = "Library/Application Support/"

// Each emulator of macOS is found where its own code keeps its data there.
func TestMacEmulatorsFound(t *testing.T) {
	disc := romhash.NameHash(quest)
	for _, c := range []struct{ id, root, file, title string }{
		{"eden", ".local/share/eden", nand + synthtest.TitleA + "/save.bin", synthtest.TitleA},
		{"lichii", ".local/share/lichii", nand + synthtest.TitleA + "/save.bin", synthtest.TitleA},
		{"eglantine", ".local/share/eglantine", nand + synthtest.TitleA + "/save.bin", synthtest.TitleA},
		{"dolphin-gc", macSupport + "Dolphin", "GC/EUR/Card A/01-GALP-quest.gci", "GALP01"},
		{"dolphin-wii", macSupport + "Dolphin", "Wii/title/00010000/52534250/data/save.bin", "52534250"},
		{"ppsspp", ".config/ppsspp", "PSP/SAVEDATA/ULUS12345SLOT/DATA.BIN", "ULUS12345SLOT"},
		{"duckstation", macSupport + "DuckStation", "memcards/" + quest + "_1.mcd", disc},
		{"azahar", macSupport + "Azahar", sdmc + "0017c100/data/00000001/main", "0017C100"},
		{"azahar", ".local/share/azahar-emu", sdmc + "0017c100/data/00000001/main", "0017C100"},
		{"lime3ds", macSupport + "Lime3DS", sdmc + "0017c100/data/00000001/main", "0017C100"},
		{"cemu", macSupport + "Cemu", "mlc01/usr/save/00050000/101c9400/user/80000001/save.dat", "101C9400"},
		{"rpcs3", macSupport + "rpcs3", "dev_hdd0/home/00000001/savedata/" + rpcsOne + "/DATA", rpcsOne},
		{"vita3k", macSupport + "Vita3K/Vita3K/fs", "ux0/user/00/savedata/PCSB00001/data.bin", "PCSB00001"},
		{"vita3k", macSupport + "Vita3K/Vita3K", "ux0/user/00/savedata/PCSB00001/data.bin", "PCSB00001"},
		{"shadps4", macSupport + "shadPS4", "home/1000/savedata/CUSA00001/SAVE1/data", "CUSA00001"},
		{"snes9x", macSupport + "Snes9x", "SRAMs/Quest.srm", "quest"},
		{"retroarch-pcsx-rearmed", "Documents/RetroArch", "saves/PCSX-ReARMed/" + quest + ".srm", disc},
		{"retroarch-beetle-wonderswan", macSupport + "RetroArch", "saves/Beetle Cygne/Quest.srm", "quest"},
	} {
		home := t.TempDir()
		writeAll(t, filepath.Join(home, filepath.FromSlash(c.root)), map[string][]byte{c.file: []byte("invented")})
		e := emulator(t, detectWith(t, envOf("darwin", map[string]string{"HOME": home})), c.id)
		if len(e.Saves) != 1 || e.Saves[0].TitleID != c.title {
			t.Errorf("%s in %s: %+v, want %s", c.id, c.root, e.Saves, c.title)
		}
	}
}

// RetroArch for macOS keeps its settings away from its saves: the folder they
// name is the one read, and the playlists of older versions count.
func TestMacRetroArchSettings(t *testing.T) {
	home := t.TempDir()
	rom := testROM("invented SNES game")
	elsewhere, roms := filepath.Join(home, "Games", "battery"), filepath.Join(home, "Games", "roms")
	writeAll(t, filepath.Join(home, "Documents", "RetroArch"), map[string][]byte{"saves/Snes9x/Old.srm": []byte("old")})
	writeAll(t, elsewhere, map[string][]byte{"Snes9x/Quest.srm": []byte("battery")})
	writeAll(t, roms, map[string][]byte{"Quest.sfc": rom})
	writeAll(t, filepath.Join(home, filepath.FromSlash(macSupport), "RetroArch"), map[string][]byte{
		"config/retroarch.cfg": []byte("savefile_directory = \"~/Games/battery\"\nsort_savefiles_enable = \"true\"\n"),
		"playlists/snes.lpl":   playlist(t, [3]string{filepath.Join(roms, "Quest.sfc"), snes9xName, corePath("snes9x")}),
	})
	e := emulator(t, detectWith(t, envOf("darwin", map[string]string{"HOME": home})), "retroarch-snes9x")
	if len(e.Saves) != 1 || e.Saves[0].File != "Quest.srm" || e.Saves[0].ROMHash == "" {
		t.Errorf("saves = %+v", e.Saves)
	}
}

// deniedFS refuses what macOS refuses before the player allowed it: to open a
// folder, and to look at it when stat is set.
type deniedFS struct {
	savefs.FS
	under string
	stat  bool
}

func (d deniedFS) refuse(op, p string) error {
	if p == d.under || strings.HasPrefix(p, d.under+string(filepath.Separator)) {
		return &fs.PathError{Op: op, Path: p, Err: fs.ErrPermission}
	}
	return nil
}

func (d deniedFS) Stat(p string) (fs.FileInfo, error) {
	if err := d.refuse("stat", p); d.stat && err != nil {
		return nil, err
	}
	return d.FS.Stat(p)
}

func (d deniedFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if err := d.refuse("open", p); err != nil {
		return nil, err
	}
	return d.FS.ReadDir(p)
}

// A folder macOS does not show is told as such, with no other folder in its
// place, and the other emulators are still found.
func TestMacFolderDenied(t *testing.T) {
	home := t.TempDir()
	docs := filepath.Join(home, "Documents", "RetroArch")
	writeAll(t, docs, map[string][]byte{"saves/Snes9x/Quest.srm": []byte("battery")})
	writeAll(t, filepath.Join(home, filepath.FromSlash(macSupport), "RetroArch"), map[string][]byte{"config/retroarch.cfg": []byte("")})
	writeAll(t, filepath.Join(home, filepath.FromSlash(macSupport), "Dolphin"), map[string][]byte{"GC/EUR/Card A/01-GALP-quest.gci": []byte("x")})
	for _, stat := range []bool{false, true} {
		env := envOf("darwin", map[string]string{"HOME": home})
		env.FS = deniedFS{FS: savefs.Or(nil), under: docs, stat: stat}
		denied := map[string]bool{}
		env.Failed = func(id string, err error) {
			if !errors.Is(err, fs.ErrPermission) {
				t.Errorf("%s: %v", id, err)
			}
			denied[id] = true
		}
		found := ids(detectWith(t, env))
		if !denied["retroarch-snes9x"] || slices.Contains(found, "retroarch-snes9x") || !slices.Contains(found, "dolphin-gc") || denied["dolphin-gc"] {
			t.Errorf("stat refused %v: found %v, denied %v", stat, found, denied)
		}
	}
}
