package detect

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
)

// n3dsHeader is the header of an invented game: magic NCSD or NCCH.
func n3dsHeader(magic string, id uint64) []byte {
	b := make([]byte, 0x400)
	copy(b[0x100:], magic)
	at := 0x108
	if magic == "NCCH" {
		at = 0x118
	}
	binary.LittleEndian.PutUint64(b[at:], id)
	return b
}

// A game of the Nintendo 3DS has the name of its file, found by the folders the
// emulator lists; the player never reads its id.
func TestN3DSNames(t *testing.T) {
	const own = "sdmc/Nintendo 3DS/00000000000000000000000000000000/00000000000000000000000000000000/title/00040000/"
	for _, group := range []string{"[Paths]\n", "[UI]\nPaths\\"} {
		dir := t.TempDir()
		games := filepath.Join(dir, "Games")
		writeAll(t, games, map[string][]byte{
			"3ds/Invented Quest (Europe) (En,Fr).3ds": n3dsHeader("NCSD", 0x000400000017C100),
			"3ds/Second Quest.cxi":                    n3dsHeader("NCCH", 0x000400000017C200),
			"3ds/Update.cxi":                          n3dsHeader("NCCH", 0x0004000E0017C300),
			"3ds/Short.3ds":                           []byte("NCSD"),
		})
		config := group + "gamedirs\\1\\path=INSTALLED\n" + strings.TrimPrefix(group, "[UI]\n") + "gamedirs\\2\\path=" + filepath.ToSlash(games) + "\n"
		root := filepath.Join(dir, "Azahar")
		writeAll(t, root, map[string][]byte{
			"config/qt-config.ini":           []byte(config),
			own + "0017c100/data/00000001/x": []byte("1"), own + "0017c200/data/00000001/x": []byte("2"), own + "0017c300/data/00000001/x": []byte("3"),
		})
		got := map[string]string{}
		for _, s := range emulator(t, detectWith(t, envOf("windows", map[string]string{"APPDATA": dir})), "azahar").Saves {
			got[s.TitleID] = s.Name
		}
		if len(got) != 3 || got["0017C100"] != "Invented Quest" || got["0017C200"] != "Second Quest" || got["0017C300"] != "" {
			t.Errorf("%q: %v", group, got)
		}
	}
}

// A 3DS game never played on this computer receives its save: the folder of its
// title is the one its emulator would create.
func TestN3DSVacantSave(t *testing.T) {
	const titles = "sdmc/Nintendo 3DS/00000000000000000000000000000000/00000000000000000000000000000000/title/00040000"
	dir := t.TempDir()
	env := envOf("windows", map[string]string{"APPDATA": dir})
	env.Wanted = map[string]map[string]bool{"azahar": {"0017C100": true}}
	root := filepath.Join(dir, "Azahar")
	writeAll(t, root, map[string][]byte{"config/qt-config.ini": []byte("[Paths]\n")})
	if e := emulator(t, detectWith(t, env), "azahar"); len(e.Saves) != 0 {
		t.Errorf("an emulator that never ran a game: %+v", e.Saves)
	}
	writeAll(t, root, map[string][]byte{titles + "/0017c200/data/00000001/x": []byte("2")})
	e := emulator(t, detectWith(t, env), "azahar")
	if len(e.Saves) != 2 || !e.Saves[0].Vacant || e.Saves[0].Dir != filepath.Join(root, filepath.FromSlash(titles), "0017c100", "data") {
		t.Errorf("%+v", e.Saves)
	}
}
