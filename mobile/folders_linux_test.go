package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// watched is a folder of the player: it notes what is opened, and fails when
// the access is withdrawn.
type watched struct {
	fakeDocuments
	opened *[]string
	gone   *bool
	onOpen func()
}

func newWatched(t *testing.T, tree androidpc.Tree) watched {
	t.Helper()
	root := t.TempDir()
	if err := tree.Write(root); err != nil {
		t.Fatal(err)
	}
	return watched{fakeDocuments{root}, new([]string), new(bool), nil}
}

func (w watched) List(p string, into *Listing) error {
	if *w.gone {
		return errors.New("failed: SecurityException")
	}
	return w.fakeDocuments.List(p, into)
}

func (w watched) OpenRead(p string) (int32, error) {
	if *w.gone {
		return -1, errors.New("failed: SecurityException")
	}
	*w.opened = append(*w.opened, p)
	if w.onOpen != nil {
		w.onOpen()
	}
	return w.fakeDocuments.OpenRead(p)
}

func (watched) Create(string) (int32, error) { panic("a file is created") }
func (watched) CreateFolder(string) error    { panic("a folder is created") }
func (watched) Rename(string, string) error  { panic("a rename") }
func (watched) Delete(string) error          { panic("a deletion") }

func scan(t *testing.T, a *App) []linkedView {
	t.Helper()
	s := a.Scan()
	var out []linkedView
	if s.Problem != "" || json.Unmarshal([]byte(s.Linked), &out) != nil {
		t.Fatalf("scan: %+v", s)
	}
	return out
}

func choose(t *testing.T, a *App, app, role string, d Documents) {
	t.Helper()
	if p := a.Choose(app, role, d); p != "" {
		t.Fatalf("%s, %s: %s", app, role, p)
	}
}

// lines describes the recognised games as androidpc.PCSaves does.
func lines(t *testing.T, v linkedView, d Documents) []string {
	t.Helper()
	var out []string
	for _, g := range v.Games {
		if g.Status != gameKnown {
			continue
		}
		at := strings.TrimPrefix(g.Paths[0], mountOf(v.ID, RoleSaves)+"/")
		save := &Save{Dir: "/" + at, Patterns: "**"}
		if v.ID != "eden" {
			save = &Save{Dir: "/" + filepath.Dir(at), File: filepath.Base(at)}
		}
		id, err := NewSaves(d).VersionID(save)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, at+"|"+g.Key+"|"+id)
	}
	slices.Sort(out)
	return out
}

// E10-REQ-26, E10-REQ-28, E10-REQ-30, E10-REQ-34, INV-1, INV-2: in the same
// folders, the console names the same Saves as a Linux PC; it opens only
// saves and ROMs, and writes nothing.
func TestSameSavesAsThePC(t *testing.T) {
	for name, c := range androidpc.Cases() {
		t.Run(name, func(t *testing.T) {
			profile := ""
			if name == "eden-two-profiles" {
				profile = synthtest.ProfileA
			}
			want, err := androidpc.PCSaves(t, name, profile)
			if err != nil || len(want) < 2 {
				t.Fatalf("on the PC: %v, %v", want, err)
			}
			app, _, _ := strings.Cut(name, "-")
			a, _ := newApp(t, "")
			saves := newWatched(t, c.Saves)
			choose(t, a, app, RoleSaves, saves)
			if len(*saves.opened) > 0 {
				t.Errorf("opened to link: %q", *saves.opened)
			}
			games := newWatched(t, c.Games)
			if c.Games != nil {
				before := scan(t, a)[0]
				if !before.NeedsGames || before.GamesFolder || slices.ContainsFunc(before.Games, func(g gameView) bool { return g.Status != gameConfirm }) {
					t.Errorf("without the games: %+v", before)
				}
				choose(t, a, app, RoleGames, games)
			}
			v := scan(t, a)[0]
			if profile != "" {
				if len(v.Profiles) != 2 || len(v.Games) != 0 {
					t.Fatalf("two profiles: %+v", v)
				}
				if p := a.ChooseProfile("eden", profile); p != "" {
					t.Fatal(p)
				}
				v = scan(t, a)[0]
			}
			var confirm []string
			for _, g := range v.Games {
				if g.Status == gameConfirm {
					confirm = append(confirm, g.Name)
				} else if g.Status != gameKnown {
					t.Errorf("game %+v", g)
				}
			}
			if !slices.Equal(confirm, c.Confirm) || v.NeedsGames != (len(c.Confirm) > 0) {
				t.Errorf("to confirm: %q, want %q", confirm, c.Confirm)
			}
			opened := slices.Concat(*saves.opened, *games.opened)
			for _, p := range opened {
				if strings.Contains(p, "bios") || strings.Contains(p, "firmware") || strings.Contains(p, "keys") || strings.Contains(p, "state") ||
					strings.HasSuffix(p, ".ml1") || strings.Contains(p, "Never") || strings.Contains(p, "Advance") {
					t.Errorf("opened %s", p)
				}
			}
			if got := lines(t, v, saves); !slices.Equal(got, want) {
				t.Errorf("saves\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}

			// Another start: the ROMs are not read again.
			b, err := NewApp(&AppConfig{StateDir: filepath.Dir(a.roms.file), DeviceName: "x", BootID: "8"})
			if err != nil {
				t.Fatal(err)
			}
			*saves.opened, *games.opened = nil, nil
			b.Mount(app, RoleSaves, saves)
			if c.Games != nil {
				b.Mount(app, RoleGames, games)
			}
			if again := scan(t, b)[0]; len(again.Games) != len(v.Games) || len(again.Profiles) != 0 {
				t.Errorf("after a restart: %+v", again)
			}
			for _, p := range slices.Concat(*saves.opened, *games.opened) {
				if ext := filepath.Ext(p); ext == ".nds" || ext == ".sfc" {
					t.Errorf("ROM read again: %s", p)
				}
			}
		})
	}
}

// A ROM replaced under the same name is read again.
func TestChangedROMIsReadAgain(t *testing.T) {
	a, _ := newApp(t, "")
	d := newWatched(t, androidpc.Tree{"Game.nds": synthtest.NDSROM("one", 0), "Game.sav": synthtest.NDSSave("x")})
	choose(t, a, "melonds", RoleSaves, d)
	first := scan(t, a)[0].Games[0].Key
	if err := (androidpc.Tree{"Game.nds": synthtest.NDSROM("two", 512)}).Write(d.root); err != nil {
		t.Fatal(err)
	}
	if second := scan(t, a)[0].Games[0].Key; second == first || second == "" {
		t.Errorf("keys %s then %s", first, second)
	}
}

// Another folder with a save of the same name and no game: the Game of the
// former one is not given to it.
func TestAnotherFolderForgetsTheGames(t *testing.T) {
	a, _ := newApp(t, "")
	save := synthtest.NDSSave("x")
	first := newWatched(t, androidpc.Tree{"Game.nds": synthtest.NDSROM("one", 0), "Game.sav": save})
	choose(t, a, "melonds", RoleSaves, first)
	if g := scan(t, a)[0].Games[0]; g.Status != gameKnown {
		t.Fatalf("game %+v", g)
	}
	// The same folder without its game, authorised again: it keeps its Game.
	if err := os.Remove(filepath.Join(first.root, "Game.nds")); err != nil {
		t.Fatal(err)
	}
	choose(t, a, "melonds", RoleSaves, first)
	if g := scan(t, a)[0].Games[0]; g.Status != gameKnown {
		t.Errorf("the same folder again: %+v", g)
	}
	choose(t, a, "melonds", RoleSaves, newWatched(t, androidpc.Tree{"Game.sav": save}))
	if g := scan(t, a)[0].Games[0]; g.Status != gameConfirm {
		t.Errorf("another folder: %+v", g)
	}
}

// E10-REQ-24, E10-REQ-25: the folder above is accepted, three levels at
// most; a wrong one is refused and the one linked before stays.
func TestChooseAFolder(t *testing.T) {
	under := func(dir string, tree androidpc.Tree) androidpc.Tree {
		out := androidpc.Tree{}
		for p, data := range tree {
			out[dir+"/"+p] = data
		}
		return out
	}
	cases := androidpc.Cases()
	photos := androidpc.Tree{"DCIM/photo.jpg": []byte("jpg"), "notes.txt": []byte("x")}
	for _, app := range []string{"melonds", "retroarch", "eden"} {
		tree := cases[app].Saves
		if app == "melonds" {
			tree = cases["melonds-apart"].Saves
		}
		a, _ := newApp(t, "")
		wrong := wrongPrefix + app
		for _, bad := range []androidpc.Tree{{}, photos, under("a/b/c/d", tree)} {
			if p := a.Choose(app, RoleSaves, newWatched(t, bad)); p != wrong {
				t.Errorf("%s, wrong folder: %q", app, p)
			}
		}
		if s := a.Scan(); s.Linked != "[]" {
			t.Errorf("%s: linked to a wrong folder: %s", app, s.Linked)
		}
		up := under("a/b", tree)
		maps.Copy(up, photos)
		choose(t, a, app, RoleSaves, newWatched(t, up))
		games := len(scan(t, a)[0].Games)
		if games < 2 {
			t.Errorf("%s in a folder above: %d games", app, games)
		}
		if p := a.Choose(app, RoleSaves, newWatched(t, photos)); p != wrong {
			t.Errorf("%s, wrong folder afterwards: %q", app, p)
		}
		if v := scan(t, a)[0]; len(v.Games) != games || v.Unread {
			t.Errorf("%s: the folder linked before is lost: %+v", app, v)
		}
		if p := a.Choose(app, RoleGames, newWatched(t, photos)); app != "eden" && p != ProblemWrongGames {
			t.Errorf("%s, wrong folder of games: %q", app, p)
		}
	}
	// Two folders of saves and no game to tell them apart.
	a, _ := newApp(t, "")
	save := synthtest.NDSSave("x")
	if p := a.Choose("melonds", RoleSaves, newWatched(t, androidpc.Tree{"one/A.sav": save, "two/B.sav": save})); p == "" {
		t.Error("ambiguous folders accepted")
	}
	choose(t, a, "melonds", RoleSaves, newWatched(t, androidpc.Tree{"gba/A.sav": save, "NDS/B.sav": save}))
	if g := scan(t, a)[0].Games; len(g) != 1 || g[0].Name != "B" {
		t.Errorf("folder named after the system: %+v", g)
	}
}

// E10-REQ-31, E10-REQ-32, INV-9: an access withdrawn shows, and nothing is
// deduced from it; the other emulators go on.
func TestAccessWithdrawn(t *testing.T) {
	a, dir := newApp(t, "")
	cases := androidpc.Cases()
	ds, retro := newWatched(t, cases["melonds"].Saves), newWatched(t, cases["retroarch"].Saves)
	games := newWatched(t, cases["retroarch"].Games)
	choose(t, a, "melonds", RoleSaves, ds)
	choose(t, a, "retroarch", RoleSaves, retro)
	choose(t, a, "retroarch", RoleGames, games)
	keys := func(vs []linkedView) (out []string) {
		for _, v := range vs {
			for _, g := range v.Games {
				out = append(out, v.ID+" "+g.Key)
			}
		}
		return out
	}
	all := keys(scan(t, a))
	before, err := state.Load(dir)
	if err != nil || len(before.Bindings) != 6 {
		t.Fatalf("bindings %+v, %v", before, err)
	}
	check := func(what string, unread []bool) {
		t.Helper()
		for i, v := range scan(t, a) {
			if v.Unread != unread[i] {
				t.Errorf("%s: %s unread %v", what, v.ID, v.Unread)
			}
		}
		after, err := state.Load(dir)
		if err != nil || !slices.EqualFunc(after.Bindings, before.Bindings, func(x, y state.Binding) bool { return x.TitleID == y.TitleID && x.Adapter == y.Adapter }) ||
			len(after.Queue) != 0 || len(after.RetroArchFiles) != len(before.RetroArchFiles) {
			t.Errorf("%s: the state changed: %+v, %v", what, after, err)
		}
	}
	*ds.gone = true
	check("melonDS withdrawn", []bool{true, false})
	a.Mount("melonds", RoleSaves, nil)
	check("melonDS not given at the start", []bool{true, false})
	a.Mount("melonds", RoleSaves, ds)
	*ds.gone, *games.gone = false, true
	// Without its games, a save keeps the one it was recognised as.
	check("games of RetroArch withdrawn", []bool{false, false})
	if got := keys(scan(t, a)); !slices.Equal(got, all) {
		t.Errorf("keys %q, want %q", got, all)
	}
}

// A scan given up changes nothing and stops reading.
func TestInterruptedScan(t *testing.T) {
	a, dir := newApp(t, "")
	d := newWatched(t, androidpc.Cases()["melonds"].Saves)
	choose(t, a, "melonds", RoleSaves, d)
	d.onOpen = a.Interrupt
	a.Mount("melonds", RoleSaves, d)
	if s := a.Scan(); s.Problem != ProblemStopped {
		t.Errorf("interrupted: %+v", s)
	}
	if len(*d.opened) != 1 {
		t.Errorf("opened after the interruption: %q", *d.opened)
	}
	if st, err := state.Load(dir); err != nil || len(st.Bindings) != 0 {
		t.Errorf("state %+v, %v", st, err)
	}
	d.onOpen = nil
	a.Mount("melonds", RoleSaves, d)
	if v := scan(t, a)[0]; len(v.Games) != 3 || a.ReadGames() != 3 {
		t.Errorf("read again: %+v, %d", v, a.ReadGames())
	}
}

// Two authorised folders, one inside the other, never link one file twice.
func TestOverlappingFolders(t *testing.T) {
	root := t.TempDir()
	c := androidpc.Cases()["retroarch"]
	tree := androidpc.Tree{"saves/Comet Quest.sav": synthtest.NDSSave("x"), "saves/melonDS/Comet Quest.sav": synthtest.NDSSave("y")}
	maps.Copy(tree, c.Saves)
	if err := tree.Write(root); err != nil {
		t.Fatal(err)
	}
	a, _ := newApp(t, "")
	choose(t, a, "retroarch", RoleSaves, fakeDocuments{root})
	choose(t, a, "melonds", RoleSaves, fakeDocuments{filepath.Join(root, "saves")})
	choose(t, a, "melonds", RoleGames, newWatched(t, c.Games))
	views := scan(t, a)
	a.folders.begin(context.Background())
	seen := map[string]bool{}
	for _, v := range views {
		for _, g := range v.Games {
			for _, p := range g.Paths {
				id, err := a.folders.identify(p)
				if err != nil || seen[id] {
					t.Errorf("%s linked twice, %v", p, err)
				}
				seen[id] = true
			}
		}
	}
	if len(seen) < 5 {
		t.Errorf("saves found: %v", seen)
	}
}

// E10-REQ-28: a game confirmed, ignored, taken back.
func TestConfirmAndIgnore(t *testing.T) {
	a, _ := newApp(t, "")
	choose(t, a, "melonds", RoleSaves, newWatched(t, androidpc.Tree{"Lost Level.sav": synthtest.NDSSave("x")}))
	g := scan(t, a)[0].Games[0]
	status := func() string { return scan(t, a)[0].Games[0].Status }
	if g.Status != gameConfirm || g.Name != "Lost Level" || g.Key != "" {
		t.Fatalf("game %+v", g)
	}
	if p := a.Ignore(g.System, g.Ref); p != "" || status() != gameIgnored {
		t.Errorf("ignored: %q, %s", p, status())
	}
	if p := a.Unignore(g.System, g.Ref); p != "" || status() != gameConfirm {
		t.Errorf("taken back: %q, %s", p, status())
	}
	if p := a.Confirm(g.System, g.Ref); p != "" || status() != gameKnown {
		t.Errorf("confirmed: %q, %s", p, status())
	}
}

// The driver refuses every write.
func TestFoldersAreReadOnly(t *testing.T) {
	f := newFolders()
	f.mount("melonds", RoleSaves, newWatched(t, androidpc.Tree{"a.sav": []byte("a")}))
	p := mountOf("melonds", RoleSaves) + "/a.sav"
	_, err := f.Create(p, 0o644)
	for i, err := range []error{err, f.Mkdir(p, 0), f.MkdirAll(p, 0), f.Rename(p, p+"2"), f.Remove(p), f.RemoveAll(p), f.Symlink("x", p)} {
		if !errors.Is(err, errReadOnly) {
			t.Errorf("write %d: %v", i, err)
		}
	}
	if _, err := f.Lstat("/eden/saves/x"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("a folder never authorised: %v", err)
	}
}
