package detect

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/synthtest"
)

const (
	sdmc    = "sdmc/Nintendo 3DS/00000000000000000000000000000000/00000000000000000000000000000000/title/00040000/"
	nand    = "nand/user/save/0000000000000000/0123456789ABCDEF0123456789ABCDEF/"
	quest   = "Invented Quest (Europe)"
	rpcsOne = "BLES12345-SLOT1"
)

// Each emulator of the end of 2026 is found where its own code keeps its data,
// and its saves have a key; what lies beside a save is not one (INV-1, INV-2).
func TestMoreEmulatorsFound(t *testing.T) {
	disc := romhash.NameHash(quest)
	cases := []struct {
		id, goos, variable, root string
		files                    []string
		titles                   []string
	}{
		{"azahar", "windows", "APPDATA", "Azahar", []string{sdmc + "0017c100/data/00000001/main", sdmc + "0017c100/data/00000001.metadata", sdmc + "0017c100/content/00000000.app"}, []string{"0017C100"}},
		{"azahar", "windows", "APPDATA", "EmuDeck/Emulators/azahar/user", []string{sdmc + "0017c100/data/00000001/main"}, []string{"0017C100"}},
		{"azahar", "linux", "HOME", ".var/app/org.azahar_emu.Azahar/data/azahar-emu", []string{sdmc + "0017c100/data/00000001/main"}, []string{"0017C100"}},
		{"lime3ds", "linux", "HOME", ".local/share/lime3ds-emu", []string{sdmc + "0017c100/data/00000001/main"}, []string{"0017C100"}},
		{"citra", "windows", "APPDATA", "Citra", []string{sdmc + "0017c100/data/00000001/main"}, []string{"0017C100"}},
		{"cemu", "windows", "APPDATA", "Cemu", []string{"mlc01/usr/save/00050000/101c9400/user/80000001/save.dat", "mlc01/usr/title/00050000/101c9400/code/app.rpx", "keys.txt"}, []string{"101C9400"}},
		{"cemu", "linux", "XDG_DATA_HOME", "Cemu", []string{"mlc01/usr/save/00050000/101C9400/user/80000001/save.dat"}, []string{"101C9400"}},
		{"rpcs3", "linux", "XDG_CONFIG_HOME", "rpcs3", []string{
			"dev_hdd0/home/00000001/savedata/" + rpcsOne + "/DATA", "dev_hdd0/home/00000001/savedata/.working_" + rpcsOne + "/DATA",
			"dev_hdd0/home/00000001/savedata/.backup_" + rpcsOne + "/DATA", "dev_flash/sys/external/lib.sprx",
		}, []string{rpcsOne}},
		{"rpcs3", "windows", "USERPROFILE", "scoop/apps/rpcs3/current", []string{"dev_hdd0/home/00000001/savedata/" + rpcsOne + "/DATA"}, []string{rpcsOne}},
		{"vita3k", "windows", "APPDATA", "Vita3K/Vita3K", []string{"ux0/user/00/savedata/PCSB00001/data.bin", "ux0/app/PCSB00001/eboot.bin"}, []string{"PCSB00001"}},
		{"shadps4", "linux", "HOME", ".local/share/shadPS4", []string{"home/1000/savedata/CUSA00001/SAVE1/data", "home/1000/savedata/CUSA00001/sce_bu_SAVE1/data", "savedata/1/CUSA00002/SAVE1/data"}, []string{"CUSA00001"}},
		{"eglantine", "windows", "APPDATA", "eglantine", []string{nand + synthtest.TitleA + "/save.bin"}, []string{synthtest.TitleA}},
		{"citron", "linux", "XDG_DATA_HOME", "citron", []string{nand + synthtest.TitleA + "/save.bin"}, []string{synthtest.TitleA}},
		{"yuzu", "windows", "APPDATA", "yuzu", []string{nand + synthtest.TitleA + "/save.bin"}, []string{synthtest.TitleA}},
		{"duckstation", "windows", "USERPROFILE", "Documents/DuckStation", []string{"memcards/" + quest + "_1.mcd", "bios/scph5502.bin", "savestates/x.sav"}, []string{disc}},
		{"duckstation", "linux", "HOME", ".local/share/duckstation", []string{"memcards/" + quest + "_1.mcd"}, []string{disc}},
		{"snes9x", "windows", "SYSTEMDRIVE", "snes9x", []string{"Saves/Quest.srm", "Saves/Quest.000"}, []string{"quest"}},
		{"retroarch-ppsspp", "windows", "APPDATA", "RetroArch", []string{"saves/PPSSPP/PSP/SAVEDATA/ULUS12345SLOT/DATA.BIN"}, []string{"ULUS12345SLOT"}},
		{"retroarch-azahar", "windows", "APPDATA", "RetroArch", []string{"saves/Azahar/Azahar/" + sdmc + "0017c100/data/00000001/main"}, []string{"0017C100"}},
		{"retroarch-dolphin-gc", "windows", "APPDATA", "RetroArch", []string{"saves/dolphin-emu/User/GC/EUR/Card A/01-GALP-quest.gci"}, []string{"GALP01"}},
		{"retroarch-dolphin-wii", "windows", "APPDATA", "RetroArch", []string{"saves/dolphin-emu/User/Wii/title/00010000/52534250/data/save.bin"}, []string{"52534250"}},
		{"retroarch-pcsx-rearmed", "linux", "XDG_CONFIG_HOME", "retroarch", []string{"saves/PCSX-ReARMed/" + quest + ".srm"}, []string{disc}},
		{"retroarch-beetle-wonderswan", "linux", "XDG_CONFIG_HOME", "retroarch", []string{"saves/Beetle Cygne/Quest.srm"}, []string{"quest"}},
	}
	for _, c := range cases {
		dir := t.TempDir()
		files := map[string][]byte{}
		for _, f := range c.files {
			files[f] = []byte("invented " + f)
		}
		writeAll(t, filepath.Join(dir, filepath.FromSlash(c.root)), files)
		e := emulator(t, detectWith(t, envOf(c.goos, map[string]string{c.variable: dir})), c.id)
		var titles []string
		for _, s := range e.Saves {
			titles = append(titles, s.TitleID)
			if s.Key.Validate() != nil || s.Key.System != e.Adapter.System {
				t.Errorf("%s on %s: key %+v", c.id, c.goos, s.Key)
			}
		}
		if !slices.Equal(titles, c.titles) {
			t.Errorf("%s in %s: %v, want %v", c.id, c.root, titles, c.titles)
		}
	}
}

// What the player left in an emulator no longer made is no progress to decide
// on once its successor has saves; it counts while it is the only one, or when
// the player asks for it.
func TestRetiredEmulators(t *testing.T) {
	dir := t.TempDir()
	save := map[string][]byte{nand + synthtest.TitleA + "/save.bin": []byte("old")}
	env := envOf("windows", map[string]string{"APPDATA": dir})
	writeAll(t, filepath.Join(dir, "yuzu"), save)
	writeAll(t, filepath.Join(dir, "eden"), map[string][]byte{"log/eden_log.txt": []byte("no save yet")})
	if got := ids(detectWith(t, env)); !slices.Equal(got, []string{"eden", "yuzu"}) {
		t.Errorf("its successor has no save yet: %v", got)
	}
	writeAll(t, filepath.Join(dir, "eden"), save)
	writeAll(t, filepath.Join(dir, "yuzu"), map[string][]byte{nand + synthtest.TitleB + "/save.bin": []byte("only here")})
	old := func(env Env) (titles []string, left int) {
		e := emulator(t, detectWith(t, env), "yuzu")
		for _, s := range e.Saves {
			titles = append(titles, s.TitleID)
		}
		return titles, e.LeftOut
	}
	if titles, left := old(env); !slices.Equal(titles, []string{synthtest.TitleB}) || left != 1 {
		t.Errorf("its successor has one of the games: %v, %d left out", titles, left)
	}
	// Anything that shows it in use keeps every save.
	both := []string{synthtest.TitleA, synthtest.TitleB}
	for name, change := range map[string]func(*Env){
		"linked by hand": func(e *Env) { e.ManualRoots = map[string]string{"yuzu": filepath.Join(dir, "yuzu")} },
		"seen running":   func(e *Env) { e.Programs = map[string]string{"yuzu": filepath.Join(dir, "elsewhere")} },
		"followed":       func(e *Env) { e.Kept = func(a, title string) bool { return a == "yuzu" && title == synthtest.TitleA } },
	} {
		used := env
		change(&used)
		if titles, left := old(used); !slices.Equal(titles, both) || left != 0 {
			t.Errorf("%s: %v, %d left out", name, titles, left)
		}
	}
}

// mGBA keeps its saves beside the ROMs, or in a folder of its settings, which
// also tell where the ROMs are: nothing is asked to the player.
func TestMGBASettings(t *testing.T) {
	rom := testROM("invented GBA game")
	hash := romhash.Sum(romhash.RulePlain, rom)
	for _, apart := range []bool{false, true} {
		dir := t.TempDir()
		roms, saves := filepath.Join(dir, "Roms", "gba"), filepath.Join(dir, "Roms", "gba")
		config := "[ports.qt]\nlastDirectory=" + filepath.ToSlash(roms) + "\n"
		if apart {
			saves = filepath.Join(dir, "gba saves")
			config += "savegamePath=" + strings.ReplaceAll(saves, `\`, `\\`) + "\n"
		}
		writeAll(t, filepath.Join(dir, "mGBA"), map[string][]byte{"config.ini": []byte(config), "qt.ini": []byte("[mru]\n0=" + filepath.ToSlash(roms) + "/Quest.gba\n")})
		writeAll(t, roms, map[string][]byte{"Quest.gba": rom, "Never.gba": testROM("never played")})
		writeAll(t, saves, map[string][]byte{"Quest.sav": []byte("battery")})
		env := envOf("windows", map[string]string{"APPDATA": dir})
		env.Wanted = map[string]map[string]bool{"mgba": {romhash.Sum(romhash.RulePlain, testROM("never played")): true}}
		e := emulator(t, detectWith(t, env), "mgba")
		got := map[string]Save{}
		for _, s := range e.Saves {
			got[s.File] = s
		}
		if s := got["Quest.sav"]; s.TitleID != hash || s.Dir != saves || s.Vacant || s.Name != "Quest" {
			t.Errorf("apart %v: %+v", apart, s)
		}
		if s := got["Never.sav"]; !s.Vacant || s.Dir != saves || len(got) != 2 {
			t.Errorf("apart %v: the save to receive: %+v", apart, e.Saves)
		}
	}
}

// A PlayStation game has one key whichever emulator plays it, when its card
// has the name of the disc.
func TestOneCardPerDisc(t *testing.T) {
	dir := t.TempDir()
	writeAll(t, filepath.Join(dir, "Documents", "DuckStation", "memcards"), map[string][]byte{quest + "_1.mcd": []byte("card")})
	writeAll(t, filepath.Join(dir, "RetroArch", "saves", "SwanStation"), map[string][]byte{quest + ".srm": []byte("card")})
	res := detectWith(t, envOf("windows", map[string]string{"USERPROFILE": dir, "APPDATA": dir}))
	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	a, b := emulator(t, res, "duckstation").Saves, emulator(t, res, "retroarch-swanstation").Saves
	if len(a) != 1 || len(b) != 1 || a[0].TitleID != b[0].TitleID || a[0].Key.Slot != b[0].Key.Slot || a[0].Key.System != b[0].Key.System ||
		c.SaveFamily(a[0].Key.FormatFamily) != c.SaveFamily(b[0].Key.FormatFamily) {
		t.Errorf("%+v, %+v", a, b)
	}
}
