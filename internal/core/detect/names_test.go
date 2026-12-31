package detect

import (
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// qt writes a string as Qt does: its length in bytes, then UTF-16.
func qt(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := binary.BigEndian.AppendUint32(nil, uint32(2*len(units)))
	for _, u := range units {
		out = binary.BigEndian.AppendUint16(out, u)
	}
	return out
}

// listed is an entry of the list of games of Lichii: the TitleID (0 when the
// list does not know it), a mark, then the path, the name and the kind.
func listed(t *testing.T, title, file, name, kind string) []byte {
	t.Helper()
	id := uint64(0)
	if title != "" {
		var err error
		if id, err = strconv.ParseUint(title, 16, 64); err != nil {
			t.Fatal(err)
		}
	}
	out := binary.BigEndian.AppendUint64(nil, id)
	out = binary.BigEndian.AppendUint32(out, 1)
	out = append(out, qt(file)...)
	out = append(out, qt(name)...)
	return append(out, qt(kind)...)
}

func write(t *testing.T, file string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func gci(comment string) []byte {
	data := make([]byte, gciHeader+gciTitleLen*2)
	copy(data, "GALE01")
	copy(data[gciHeader:], comment)
	return data
}

func detectNames(t *testing.T, env Env) map[string]string {
	t.Helper()
	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	res, err := Detect(c, env)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range res.Emulators {
		for _, s := range e.Saves {
			out[e.Adapter.ID+"/"+s.TitleID] = s.Name
		}
	}
	return out
}

// The list of games of one emulator names the game for the others too; a game
// that no file names keeps no name.
func TestSwitchNamesFromTheListOfGames(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	list := append([]byte("LXGL\x00\x00\x00\x06"), qt("SDMC")...)
	list = append(list, listed(t, synthtest.TitleA, "D:/Games/quest.nsp", "Invented Quest: Été", "NSP")...)
	list = append(list, 0xff, 0xd8, 0xff, 0x00)
	write(t, filepath.Join(appdata, "lichii", filepath.FromSlash(switchGameList)), list)

	got := detectNames(t, envOf("windows", map[string]string{"APPDATA": appdata}))
	want := map[string]string{
		"eden/" + synthtest.TitleA: "Invented Quest: Été", "lichii/" + synthtest.TitleA: "Invented Quest: Été",
		"eden/" + synthtest.TitleB: "", "lichii/" + synthtest.TitleB: "",
	}
	if !maps.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

// Without its TitleID in the list, a game takes the one in the name of its
// file; a run of strings that is not a game names nothing.
func TestGameListNames(t *testing.T) {
	var data []byte
	data = append(data, make([]byte, 16)...)
	data = append(data, listed(t, "", "D:/Games/Kart ["+strings.ToLower(synthtest.TitleB)+"][v0].nup", "Synthetic Kart", "NUP")...)
	data = append(data, listed(t, "", "D:/Games/no id.nsp", "Nameless", "NSP")...)
	data = append(data, listed(t, synthtest.TitleA, "D:/Games/folder", "a folder", "not a kind")...)
	if got, want := gameListNames(data), map[string]string{synthtest.TitleB: "Synthetic Kart"}; !maps.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
	// Cut anywhere, a list never fails.
	for i := range data {
		gameListNames(data[:i])
	}
}

// Without a list of games, the log names the games it saw start.
func TestSwitchNamesFromTheLog(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	log := "[ 1.5] Frontend <Info> main.cpp:1:BootGame: Booting game: " + synthtest.TitleA + " | Invented | Quest (64-bit) | 2.0.0\r\n" +
		"[ 9.0] Frontend <Info> main.cpp:1:BootGame: Booting game: 0000000000000000 | homebrew | 1.0\r\n"
	write(t, filepath.Join(appdata, "eden", "log", "eden_log.txt"), []byte(log))
	got := detectNames(t, envOf("windows", map[string]string{"APPDATA": appdata}))
	if got["eden/"+synthtest.TitleA] != "Invented | Quest" || got["eden/"+synthtest.TitleB] != "" {
		t.Errorf("names = %v", got)
	}
}

// Dolphin writes the name of the game in the save itself.
func TestGCINames(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want string
	}{
		"name":       {gci("Synthetic Brawl                 Game Data 2025/04/26"), "Synthetic Brawl"},
		"ends early": {gci("Synthetic Brawl\x00garbage"), "Synthetic Brawl"},
		"not ascii":  {gci("\x83X\x83}\x83u\x83\x89"), ""},
		"empty":      {gci(""), ""},
		"too short":  {[]byte("gci of an invented game"), ""},
		"far offset": {append(append(make([]byte, gciComment), 0xff, 0xff, 0xff, 0xff), make([]byte, 64)...), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "Dolphin Emulator", "GC", "USA", "Card A", "01-GALE-synthetic.gci"), tc.data)
			if got := detectNames(t, envOf("windows", map[string]string{"APPDATA": dir}))["dolphin-gc/GALE01"]; got != tc.want {
				t.Errorf("name = %q, want %q", got, tc.want)
			}
		})
	}
}

// The save of a ROM has the name of its file, without the tags of a dump.
func TestFileGameName(t *testing.T) {
	for file, want := range map[string]string{
		"Invented Quest (Europe) (Rev 1).sav": "Invented Quest",
		"Invented Quest [!].srm":              "Invented Quest",
		"Invented Quest (France)_apfix.sav":   "Invented Quest",
		"Quest v1.2.sav":                      "Quest v1.2",
		"(Demo).sav":                          "(Demo)",
	} {
		if got := fileGameName(file); got != want {
			t.Errorf("fileGameName(%q) = %q, want %q", file, got, want)
		}
	}
}

// A file that did not change is not read again; a file that did is.
func TestNameCache(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	env := envOf("windows", map[string]string{"APPDATA": appdata})
	env.Names = &NameCache{}
	file := filepath.Join(appdata, "lichii", filepath.FromSlash(switchGameList))
	write(t, file, listed(t, synthtest.TitleA, "D:/a.nsp", "First", "NSP"))
	if got := detectNames(t, env)["lichii/"+synthtest.TitleA]; got != "First" {
		t.Fatalf("name = %q", got)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	write(t, file, listed(t, synthtest.TitleA, "D:/a.nsp", "Other", "NSP"))
	if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := detectNames(t, env)["lichii/"+synthtest.TitleA]; got != "First" {
		t.Errorf("an unchanged file was read again: %q", got)
	}
	write(t, file, listed(t, synthtest.TitleA, "D:/a.nsp", "Longer name", "NSP"))
	if got := detectNames(t, env)["lichii/"+synthtest.TitleA]; got != "Longer name" {
		t.Errorf("a changed file was not read again: %q", got)
	}
}
