package mobile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func inZip(t *testing.T, entry string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entry)
	if err == nil {
		_, err = w.Write(content)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// openings are the games of an emulator that open directly, as
// "<role>:<file>:<core>", "" for the others. What the screen announces is what
// Opening gives.
func openings(t *testing.T, a *App, s *Synced, app string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, v := range views(t, s) {
		if v.ID != app {
			continue
		}
		for _, g := range v.Games {
			o := a.Opening(app, g.Adapter, g.Title)
			if g.Opens != (o.File != "") {
				t.Errorf("%s: announced %v, %+v", g.Name, g.Opens, o)
			}
			if out[g.Name] = ""; g.Opens {
				out[g.Name] = o.Role + ":" + o.File + ":" + o.Core
			}
		}
	}
	return out
}

func views(t *testing.T, s *Synced) []linkedView {
	t.Helper()
	if s.Problem != "" {
		t.Fatalf("problem %s", s.Problem)
	}
	var out []linkedView
	if err := json.Unmarshal([]byte(s.Linked), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The file given to the emulator is the one its save goes with: beside it, in
// an archive, in a folder of games apart, with accents and apostrophes.
func TestWhichGameOpens(t *testing.T) {
	rom := synthtest.NDSROM("it's an odd name", 0)
	p := newPair(t, "melonds", androidpc.Tree{
		"nds/more/L'été d'Ève.nds": rom, "nds/more/L'été d'Ève.sav": synthtest.NDSSave("at the beach"),
	})
	got := openings(t, p.a, p.a.Sync(true), "melonds")
	for name, want := range map[string]string{
		"Comet Quest": "saves:/nds/Comet Quest.nds:", "Île perdue": "saves:/nds/Île perdue.zip:", "L'été d'Ève": "saves:/nds/more/L'été d'Ève.nds:",
	} {
		if got[name] != want {
			t.Errorf("%s opens %q, want %q", name, got[name], want)
		}
	}
	if o := p.a.Opening("melonds", "melonds", "unknown"); o.File != "" {
		t.Errorf("an unknown game opens: %+v", o)
	}

	apart, saves, games := androidpc.Cases()["melonds-apart"], t.TempDir(), t.TempDir()
	if err := errors.Join(apart.Saves.Write(saves), apart.Games.Write(games)); err != nil {
		t.Fatal(err)
	}
	choose(t, p.a, "melonds", RoleSaves, fakeDocuments{saves})
	choose(t, p.a, "melonds", RoleGames, fakeDocuments{games})
	got = openings(t, p.a, p.a.Sync(true), "melonds")
	if got["Comet Quest"] != "games:/nds/Comet Quest.nds:" {
		t.Errorf("a folder of games apart: %q", got)
	}
	// Its game is not known: nothing is guessed.
	if got["Lost Level"] != "" {
		t.Errorf("a save without its game opens %q", got["Lost Level"])
	}
}

// Two files may be the game of one save: nothing tells which one the player
// opens, and the other may have its save elsewhere.
func TestTwoCopiesOpenNothing(t *testing.T) {
	comet := androidpc.Cases()["melonds"].Saves["nds/Comet Quest.nds"]
	p := newPair(t, "melonds", androidpc.Tree{"nds/Comet Quest.zip": inZip(t, "Comet Quest.nds", comet)})
	if got := openings(t, p.a, p.a.Sync(true), "melonds"); got["Comet Quest"] != "" || got["Île perdue"] == "" {
		t.Errorf("openings %q", got)
	}
}

// RetroArch: the core is the one of the folder of the save; an archive opens
// nothing, for it may give another name to the save.
func TestWhichCoreOpens(t *testing.T) {
	p := newPair(t, "retroarch", nil)
	got := openings(t, p.a, p.a.Sync(true), "retroarch")
	want := map[string]string{
		"Star Runner": "games:/snes/Star Runner.sfc:snes9x", "Comet Quest": "games:/nds/Comet Quest.nds:melondsds", "Pocket Park": "",
	}
	for name, w := range want {
		if g, ok := got[name]; !ok || g != w {
			t.Errorf("%s opens %q (%v), want %q", name, g, ok, w)
		}
	}
}

// Without a proven recipe, the emulator opens on its list.
func TestNoRecipeNoOpening(t *testing.T) {
	p := newPair(t, "eden", nil)
	for name, o := range openings(t, p.a, p.a.Sync(true), "eden") {
		if o != "" {
			t.Errorf("%s opens %q", name, o)
		}
	}
}

// The same refusals as before come first: "Play" on a save that is not in place
// says so, whatever the emulator can open.
func TestARefusalComesBeforeTheGame(t *testing.T) {
	p, g, _, second := twoSaves(t)
	p.a.Watch(&closedAs{state: EmulatorOpen})
	if s := p.with(g, 0); s.Refused != RefusedOpen || p.onConsole() != second {
		t.Errorf("an open emulator: %+v", s)
	}
}

// The cores named are Adapters of the catalogue, and their files are plain
// names: they end in a path of RetroArch.
func TestCoresAreOfTheCatalogue(t *testing.T) {
	a, err := NewApp(&AppConfig{StateDir: t.TempDir(), ServiceURL: "http://127.0.0.1:1", DeviceName: "x", BootID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := a.emulator("retroarch")
	for folder, file := range retroCores {
		found := false
		for _, id := range e.Adapters {
			if ad, ok := a.ops.Adapter(id); ok && ad.HasCore(folder) {
				found = true
			}
		}
		if !found || strings.ContainsAny(file, "/. ") {
			t.Errorf("core %q, file %q", folder, file)
		}
	}
}

func TestCutFolder(t *testing.T) {
	for _, c := range []struct {
		name, at, want string
		ok             bool
	}{
		{"/melonds/saves/a.nds", "/melonds/saves", "/a.nds", true},
		{"/melonds/savesbis/a.nds", "/melonds/saves", "", false},
		{"/melonds/saves", "/melonds/saves", "", false},
		{"/melonds/saves/", "/melonds/saves", "", false},
	} {
		if got, ok := cutFolder(c.name, c.at); got != c.want || ok != c.ok {
			t.Errorf("%s in %s: %q, %v", c.name, c.at, got, ok)
		}
	}
}
