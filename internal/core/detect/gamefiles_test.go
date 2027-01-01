package detect

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func put(t *testing.T, data []byte, elems ...string) string {
	t.Helper()
	p := filepath.Join(elems...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// filesOf gives the game files an emulator has for titles.
func filesOf(t *testing.T, c *GameFiles, id, root string, titles ...string) map[string]GameFile {
	t.Helper()
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	a, ok := cat.Lookup(id)
	if !ok {
		t.Fatalf("no adapter %s", id)
	}
	emu := Emulator{Adapter: a, Root: root}
	for _, title := range titles {
		emu.Saves = append(emu.Saves, Save{TitleID: title})
	}
	out, err := c.Find(emu, Env{OS: "windows", Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wantFiles(t *testing.T, got map[string]GameFile, want map[string]string) {
	t.Helper()
	for title, file := range want {
		if got[title].File != file {
			t.Errorf("%s opens %q, want %q", title, got[title].File, file)
		}
	}
	for title, g := range got {
		if _, ok := want[title]; !ok {
			t.Errorf("%s opens %q, want nothing", title, g.File)
		}
	}
}

func TestDolphinGameFiles(t *testing.T) {
	root, games := t.TempDir(), t.TempDir()
	put(t, []byte("[General]\nISOPaths = 2\nISOPath0 = "+filepath.ToSlash(games)+"\nISOPath1 = /nowhere\n"), root, "Config", "Dolphin.ini")
	iso := put(t, synthtest.Disc("GAAE01", 0, false, ""), games, "-e it's \u00e9t\u00e9.iso")
	rvz := put(t, synthtest.Disc("GBBE01", 0, false, "RVZ"), games, "sub", "b.rvz")
	first := put(t, synthtest.Disc("GCCE01", 0, false, "CISO"), games, "c1.ciso")
	put(t, synthtest.Disc("GCCE01", 1, false, ""), games, "c2.iso")
	put(t, synthtest.Disc("GDDE01", 0, false, ""), games, "d.iso")
	put(t, synthtest.Disc("GDDE01", 0, false, ""), games, "d copy.iso")
	wii := put(t, synthtest.Disc("RAAE01", 0, true, "WBFS"), games, "w.wbfs")
	put(t, []byte("not a disc"), games, "n.iso")
	var c GameFiles
	wantFiles(t, filesOf(t, &c, "dolphin-gc", root, "GAAE01", "GBBE01", "GCCE01", "GDDE01", "GEEE01", "RAAE01"),
		map[string]string{"GAAE01": iso, "GBBE01": rvz, "GCCE01": first})
	wantFiles(t, filesOf(t, &c, "dolphin-wii", root, "52414145", "47414145"), map[string]string{"52414145": wii})
	// A card of several games is no game.
	wantFiles(t, filesOf(t, &c, "dolphin-gc-card", root, "MemoryCardA.USA.raw"), nil)
}

func TestPSPGameFiles(t *testing.T) {
	root, games, other := t.TempDir(), t.TempDir(), t.TempDir()
	recent := put(t, synthtest.PSPDisc("ULES-00151"), other, "r.iso")
	put(t, []byte("[General]\nCurrentDirectory = "+filepath.ToSlash(games)+"\n[Recent]\nFileName0 = "+filepath.ToSlash(recent)+"\n"), root, "PSP", "SYSTEM", "ppsspp.ini")
	iso := put(t, synthtest.PSPDisc("ULUS-10336"), games, "a.iso")
	var c GameFiles
	wantFiles(t, filesOf(t, &c, "ppsspp", root, "ULUS10336DATA00", "ULUS10336X", "ULES00151", "ULUS99999"),
		map[string]string{"ULUS10336DATA00": iso, "ULUS10336X": iso, "ULES00151": recent})
}

func Test3DSGameFiles(t *testing.T) {
	root, games := t.TempDir(), t.TempDir()
	put(t, []byte("[UI]\nPaths\\gamedirs\\1\\path=INSTALLED\nPaths\\gamedirs\\2\\path="+filepath.ToSlash(games)+"\n"), root, "config", "qt-config.ini")
	rom := put(t, synthtest.N3DSROM(0x0004000000055D00, true), games, "a.cci")
	put(t, synthtest.N3DSROM(0x0004000E00066600, true), games, "update.cxi")
	var c GameFiles
	wantFiles(t, filesOf(t, &c, "azahar", root, "00055d00", "00066600"), map[string]string{"00055d00": rom})
}

func TestCemuAndRPCS3GameFiles(t *testing.T) {
	root, games := t.TempDir(), t.TempDir()
	wua, disc := put(t, nil, games, "a & b.wua"), filepath.Dir(put(t, nil, games, "BLUS30443", "PS3_DISC.SFB"))
	title := func(id, path, more string) string {
		return `<title titleId="` + id + `" version="0"><name>x</name><path>` + strings.ReplaceAll(path, "&", "&amp;") + `</path>` + more + `</title>`
	}
	put(t, []byte(`<?xml version="1.0" encoding="UTF-8"?><title_list>`+title("00050000101c9400", wua, "")+title("0005000e101c9500", wua, "")+
		title("00050000101c9600", wua, "<sub_path>in</sub_path>")+title("00050000101c9700", "relative.wua", "")+`</title_list>`), root, "title_list_cache.xml")
	put(t, []byte("BLUS30443: "+filepath.ToSlash(disc)+"/\nBLUS30444: /dev_hdd0/gone/\nnonsense\n"), root, "config", "games.yml")
	var c GameFiles
	wantFiles(t, filesOf(t, &c, "cemu", root, "101C9400", "101C9500", "101C9600", "101C9700"), map[string]string{"101C9400": wua})
	wantFiles(t, filesOf(t, &c, "rpcs3", root, "BLUS30443-SAVE", "BLUS30444"), map[string]string{"BLUS30443-SAVE": disc})
}

// lichiiRow is a row of the list of Lichii (qt_common/game_list/scan_cache.h).
func lichiiRow(file, name string, icon []byte, id uint64) []byte {
	var out []byte
	str := func(s string) {
		u := utf16.Encode([]rune(s))
		out = binary.BigEndian.AppendUint32(out, uint32(2*len(u)))
		for _, c := range u {
			out = binary.BigEndian.AppendUint16(out, c)
		}
	}
	str(file)
	str(name)
	str("NSP")
	str("Update (1.0.2)")
	str("")
	out = append(out, 0xFF, 0xFF, 0xFF, 0xFF)
	out = append(binary.BigEndian.AppendUint32(out, uint32(len(icon))), icon...)
	out = binary.BigEndian.AppendUint32(out, 0)
	out = binary.BigEndian.AppendUint64(out, id)
	return append(out, make([]byte, 11)...)
}

func TestSwitchGameFiles(t *testing.T) {
	root, games := t.TempDir(), t.TempDir()
	list := put(t, nil, games, "no id in its name.nsp")
	icon := synthtest.JPEG(64, 64)
	data := append([]byte{0, 0, 0, 1, 9, 9}, lichiiRow(filepath.ToSlash(list), "A game", icon, 0x0100000000010000)...)
	data = append(data, lichiiRow(filepath.ToSlash(games)+"/gone.nsp", "Gone", nil, 0x0100000000090000)...)
	put(t, data, root, "cache", "game_list", "scan.v1")
	put(t, []byte("[UI]\nPaths\\gamedirs\\1\\path="+filepath.ToSlash(games)+"\n"), root, "config", "qt-config.ini")
	named := put(t, nil, games, "B [0100000000020000][v0].xci")
	put(t, nil, games, "B update [0100000000020800][v65536].nsp")
	put(t, nil, games, "C [0100000000030000].nsp")
	put(t, nil, games, "more", "C [0100000000030000] copy.nsp")
	var c GameFiles
	titles := []string{"0100000000010000", "0100000000020000", "0100000000030000", "0100000000090000"}
	wantFiles(t, filesOf(t, &c, "lichii", root, titles...), map[string]string{titles[0]: list, titles[1]: named})
	// Its official source is not known.
	wantFiles(t, filesOf(t, &c, "citron", root, titles...), nil)

	cat, _ := adapters.Embedded()
	a, _ := cat.Lookup("lichii")
	places := c.Pictures(Emulator{Adapter: a, Root: root}, Save{TitleID: titles[0]}, GameFile{}, Env{})
	if len(places) != 2 {
		t.Fatalf("%d places", len(places))
	}
	if png, err := places[0].Load(nil); err != nil || !strings.HasPrefix(string(png), "\x89PNG") {
		t.Errorf("the picture in the list: %v", err)
	}
	for n := range data { // a list cut anywhere
		listRows(data[:n])
	}
}

// A pass cut short says nothing: another copy may be among the rest. The next
// one goes on from there.
func TestGameFilesGoOn(t *testing.T) {
	root, games := t.TempDir(), t.TempDir()
	put(t, []byte("[General]\nISOPath0 = "+filepath.ToSlash(games)+"\n"), root, "Config", "Dolphin.ini")
	env := Env{FS: savefs.Host{}, OS: "windows", Getenv: func(string) string { return "" }}
	for i := range 3 {
		put(t, synthtest.Disc(fmt.Sprintf("GAA%dE1", i), 0, false, ""), games, fmt.Sprintf("%d.iso", i))
	}
	c := GameFiles{until: time.Now().Add(time.Hour)}
	c.read = gameFilesMax - 2
	if _, err := c.discs(root, false, env); err != ErrGameFilesUnfinished {
		t.Fatalf("%v", err)
	}
	c.read = gameFilesMax - 2
	if out, err := c.discs(root, false, env); err != nil || len(out) != 3 {
		t.Errorf("%v, %v", out, err)
	}
}

func FuzzGameFileHeaders(f *testing.F) {
	f.Add(synthtest.Disc("GAAE01", 0, false, "WBFS"))
	f.Add(synthtest.PSPDisc("ULUS-10336"))
	f.Add(lichiiRow("C:/a.nsp", "A", []byte("x"), 0x0100000000010000))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := strings.NewReader(string(data))
		discID(r)
		pspDiscID(r)
		for _, g := range listRows(data) {
			if g.icon+g.len > int64(len(data)) {
				t.Fatal("outside of the list")
			}
		}
	})
}

// RetroArch opens a game with the core that made its save, when it is the only
// one installed and the settings put the save where it is.
func TestRetroArchGameFiles(t *testing.T) {
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	rom := make([]byte, 4096)
	copy(rom, "an invented game")
	for name, tt := range map[string]struct {
		cores  []string
		config string
		save   string
		opens  bool
	}{
		"one core, sorted":       {[]string{"mgba_libretro.dll", "snes9x_libretro.dll"}, `sort_savefiles_enable = "true"`, "mGBA/Game.srm", true},
		"no core":                {[]string{"snes9x_libretro.dll"}, `sort_savefiles_enable = "true"`, "mGBA/Game.srm", false},
		"saves elsewhere now":    {[]string{"mgba_libretro.dll"}, `sort_savefiles_enable = "false"`, "mGBA/Game.srm", false},
		"saves beside the games": {[]string{"mgba_libretro.dll"}, "sort_savefiles_enable = \"true\"\nsavefiles_in_content_dir = \"true\"", "mGBA/Game.srm", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			games := filepath.Join(root, "games")
			file := put(t, rom, games, "Game.gba")
			put(t, []byte("progress"), root, "saves", filepath.FromSlash(tt.save))
			put(t, []byte(tt.config+"\nrgui_browser_directory = \""+filepath.ToSlash(games)+"\"\n"), root, "retroarch.cfg")
			for _, c := range tt.cores {
				put(t, nil, root, "cores", c)
			}
			env := Env{OS: "windows", Getenv: func(string) string { return "" }, ManualRoots: map[string]string{"retroarch-mgba": root}}
			found, err := Detect(cat, env)
			if err != nil || len(found.Emulators) != 1 || len(found.Emulators[0].Saves) != 1 {
				t.Fatalf("%+v, %v", found, err)
			}
			var c GameFiles
			got, err := c.Find(found.Emulators[0], env)
			if err != nil {
				t.Fatal(err)
			}
			want := GameFile{}
			if tt.opens {
				want = GameFile{File: file, Core: filepath.Join(root, "cores", "mgba_libretro.dll")}
			}
			if g := got[found.Emulators[0].Saves[0].TitleID]; g != want {
				t.Errorf("%+v, want %+v", g, want)
			}
		})
	}
}
