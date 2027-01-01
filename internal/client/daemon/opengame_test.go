package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// started is an emulator started by OpenGame, and the save it finds.
type started struct {
	program string
	args    []string
}

func (f *fixture) program(name string) string { return f.launchers[strings.ToLower(name)] }

func (f *fixture) start(program string, args []string) (<-chan struct{}, error) {
	s := started{program, args}
	if f.onStart != nil {
		if ended, err := f.onStart(s); ended != nil || err != nil {
			return ended, err
		}
	}
	f.starts = append(f.starts, s)
	return make(chan struct{}), nil
}

// The name of the game has all that a shell or an option parser would read.
const oddName = `-x --été 'q' & $HOME %PATH% (1)`

var (
	shelfROM  = synthtest.NDSWithIcon("a game of the shelf")
	shelfHash = romhash.Sum(romhash.RuleNDS, shelfROM)
	shelfKey  = protocol.SaveKey{System: "nds", TitleID: shelfHash, FormatFamily: "nds-raw-sram", Slot: "battery"}
)

type shelfDevice struct {
	*fixture
	svc            *servicetest.Service
	rom, save, exe string
}

// onShelf is a device whose melonDS holds its data beside its executable, with
// one game at the Service.
func onShelf(t *testing.T) *shelfDevice {
	t.Helper()
	f := newFixture(t)
	games, home := filepath.Join(f.appdata, "Jeux"), filepath.Join(f.appdata, "EmuDeck", "Emulators", "melonDS")
	d := &shelfDevice{fixture: f, svc: servicetest.New(t),
		rom: filepath.Join(games, oddName+".nds"), save: filepath.Join(games, oddName+".sav"), exe: filepath.Join(home, "melonDS.exe")}
	retroWrite(t, d.rom, shelfROM)
	retroWrite(t, d.save, progress1)
	retroWrite(t, d.exe, nil)
	retroWrite(t, filepath.Join(home, "melonDS.toml"), synthtest.MelonDS("", games))
	f.enroll(d.svc)
	f.sync()
	wantHead(t, d.svc, shelfKey, progress1)
	return d
}

func (d *shelfDevice) open(playthrough string) string {
	d.t.Helper()
	res, err := d.ops.OpenGame(context.Background(), daemon.OpenGameRequest{Adapter: "melonds", TitleID: shelfHash, Playthrough: playthrough})
	if err != nil {
		d.t.Fatal(err)
	}
	if res.Emulator != "melonDS" {
		d.t.Errorf("emulator %q", res.Emulator)
	}
	return res.Outcome
}

// want opens a playthrough and checks the outcome, and that the emulator started
// only when it says so.
func (d *shelfDevice) want(playthrough, outcome string) {
	d.t.Helper()
	before := len(d.starts)
	if got := d.open(playthrough); got != outcome {
		d.t.Errorf("outcome %q, want %q", got, outcome)
	}
	starts := 0
	if outcome == daemon.OpenedGame || outcome == daemon.OpenedEmulator {
		starts = 1
	}
	if got := len(d.starts) - before; got != starts {
		d.t.Errorf("%d emulators started, want %d", got, starts)
	}
	if starts == 0 && len(d.state().OpenSessions) != 0 {
		d.t.Errorf("a session stays open: %v", d.state().OpenSessions)
	}
}

// second creates a second playthrough that is not the active one.
func (d *shelfDevice) second() string {
	d.t.Helper()
	res := d.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: shelfHash, Name: "Deux"})
	for _, p := range gameOf(d.t, res, shelfHash).Playthroughs {
		if p.Name == "Deux" {
			return p.ID
		}
	}
	d.t.Fatal("no second playthrough")
	return ""
}

func TestPlayOpensTheVeryGame(t *testing.T) {
	d := onShelf(t)
	g := gameOf(t, d.library(), shelfHash)
	if !g.OpensGame || g.SystemName != "Nintendo DS" || g.ImageID == "" || g.ImageKind != daemon.ImageIcon {
		t.Fatalf("%+v", g)
	}
	img, err := d.ops.GameImage(context.Background(), g.ImageID)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(img.PNG)); err != nil || c.Width != 32 {
		t.Errorf("%+v, %v", c, err)
	}
	if _, err := d.ops.GameImage(context.Background(), strings.Repeat("0", 64)); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("unknown picture: %v", err)
	}
	d.want("", daemon.OpenedGame)
	if s := d.starts[0]; s.program != d.exe || !slices.Equal(s.args, []string{d.rom}) {
		t.Errorf("started %q", s)
	}
	if d.state().OpenSessions["melonds"] == "" {
		t.Error("no session (OKR-3)")
	}
	// A Daemon that starts again, without the network, has the picture, and
	// opens the game.
	d.svc.Down()
	d.reopen()
	if again := gameOf(t, d.library(), shelfHash); again.ImageID != g.ImageID {
		t.Errorf("%+v", again)
	}
	d.want("", daemon.OpenedGame)
	if len(d.starts) != 2 || !slices.Equal(d.starts[1].args, []string{d.rom}) {
		t.Errorf("%q", d.starts)
	}
}

// The emulator starts once the playthrough asked is in the folder, never before.
func TestPlayPutsThePlaythroughInPlaceFirst(t *testing.T) {
	d := onShelf(t)
	id := d.second()
	var found []byte
	d.onStart = func(started) (<-chan struct{}, error) {
		found, _ = os.ReadFile(d.save)
		return nil, nil
	}
	// What was just played leaves before the other one takes its place (INV-3).
	retroWrite(t, d.save, progress2)
	d.want(id, daemon.OpenedGame)
	if found != nil || d.svc.ActivePlaythrough(servicetest.PlayerID, protocol.MainID, shelfKey) != id {
		t.Errorf("%d bytes in place at the start", len(found))
	}
	wantHead(t, d.svc, shelfKey, progress2)
	d.vaulted("melonds", shelfHash, fileVersion(t, progress2))
	d.clock.advance(time.Minute)
	d.want(protocol.MainID, daemon.OpenedGame)
	if !bytes.Equal(found, progress2) {
		t.Errorf("%d bytes in place at the start", len(found))
	}
}

// INV-3: nothing opens, and nothing changes, when the playthrough asked cannot
// be put in place.
func TestPlayOpensNothingOnAnotherPlaythrough(t *testing.T) {
	for name, tt := range map[string]struct {
		before  func(*shelfDevice)
		outcome string
	}{
		"offline": {func(d *shelfDevice) { d.svc.Down() }, daemon.OpenOffline},
		"not sent": {func(d *shelfDevice) {
			retroWrite(d.t, d.save, progress2)
			d.svc.FailNextCommit(503, "too_many_uploads")
		}, daemon.OpenNotSent},
		"conflict": {func(d *shelfDevice) {
			other := d.elsewhere([]byte("elsewhere"))
			d.svc.SetHead(shelfKey, other)
			retroWrite(d.t, d.save, progress2)
		}, daemon.OpenConflict},
		"emulator open":        {func(d *shelfDevice) { d.procs.set("melonds.exe") }, daemon.OpenEmulatorOpen},
		"no list of processes": {func(d *shelfDevice) { d.procs.fail(errors.New("denied")) }, daemon.OpenFailed},
		"no program":           {func(d *shelfDevice) { _ = os.Remove(d.exe) }, daemon.OpenNoProgram},
		"update":               {func(d *shelfDevice) { daemon.SetUpdateLeaving(d.ops) }, daemon.OpenFailed},
	} {
		t.Run(name, func(t *testing.T) {
			d := onShelf(t)
			id := d.second()
			tt.before(d)
			want, _ := os.ReadFile(d.save)
			d.want(id, tt.outcome)
			wantFile(t, d.save, want)
			if got := d.svc.ActivePlaythrough(servicetest.PlayerID, protocol.MainID, shelfKey); got == id {
				t.Error("the choice changed on every device, and nothing opened")
			}
		})
	}
}

// elsewhere is the Version of a save that another device sent, and that its own
// playthrough holds.
func (d *shelfDevice) elsewhere(content []byte) string {
	d.t.Helper()
	o := newFixture(d.t)
	games := filepath.Join(o.appdata, "Jeux")
	retroWrite(d.t, filepath.Join(games, "Other.nds"), ndsROM)
	retroWrite(d.t, filepath.Join(games, "Other.sav"), content)
	retroWrite(d.t, filepath.Join(o.appdata, "EmuDeck", "Emulators", "melonDS", "melonDS.toml"), synthtest.MelonDS("", games))
	o.enrollToken(d.svc, servicetest.Token2)
	o.sync()
	return fileVersion(d.t, content)
}

// The player changes nothing: without the Service, the game opens as before.
// What another device made, and that did not arrive, stops it.
func TestPlayTheSamePlaythrough(t *testing.T) {
	t.Run("offline", func(t *testing.T) {
		d := onShelf(t)
		retroWrite(t, d.save, progress2)
		d.svc.Down()
		d.want(protocol.MainID, daemon.OpenedGame)
		wantFile(t, d.save, progress2)
	})
	t.Run("further elsewhere", func(t *testing.T) {
		d := onShelf(t)
		d.svc.SetHead(shelfKey, d.elsewhere(progress2))
		d.want("", daemon.OpenedGame)
		wantFile(t, d.save, progress2)
	})
	t.Run("further elsewhere and lost on the way", func(t *testing.T) {
		d := onShelf(t)
		d.svc.SetHead(shelfKey, d.elsewhere(progress2))
		d.svc.CorruptNextBlob()
		d.want("", daemon.OpenFailed)
		wantFile(t, d.save, progress1)
	})
	t.Run("conflict, then decided for later", func(t *testing.T) {
		d := onShelf(t)
		d.svc.SetHead(shelfKey, d.elsewhere([]byte("elsewhere")))
		retroWrite(t, d.save, progress2)
		d.want("", daemon.OpenConflict)
		if _, err := d.ops.Later(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		d.want("", daemon.OpenedGame)
		wantFile(t, d.save, progress2)
	})
	t.Run("the emulator does not start", func(t *testing.T) {
		d := onShelf(t)
		d.onStart = func(started) (<-chan struct{}, error) { return nil, errors.New("refused") }
		d.want("", daemon.OpenFailed)
	})
	t.Run("nobody waits any more", func(t *testing.T) {
		d := onShelf(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := d.ops.OpenGame(ctx, daemon.OpenGameRequest{Adapter: "melonds", TitleID: shelfHash}); err == nil || len(d.starts) != 0 {
			t.Errorf("%v, %q", err, d.starts)
		}
	})
}

func TestPlayRefusals(t *testing.T) {
	d := onShelf(t)
	for want, req := range map[string]daemon.OpenGameRequest{
		daemon.CodeUnknownAdapter:       {Adapter: "nothing", TitleID: shelfHash},
		daemon.CodeUnknownGame:          {Adapter: "melonds", TitleID: ndsHash},
		protocol.CodeUnknownPlaythrough: {Adapter: "melonds", TitleID: shelfHash, Playthrough: "aaaaaaaa"},
	} {
		if _, err := d.ops.OpenGame(context.Background(), req); codeOf(err) != want {
			t.Errorf("%+v: %v, want %s", req, err, want)
		}
	}
	if len(d.starts) != 0 {
		t.Errorf("%q", d.starts)
	}
	if _, err := newFixture(t).ops.OpenGame(context.Background(), daemon.OpenGameRequest{Adapter: "melonds", TitleID: shelfHash}); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("without an account: %v", err)
	}
}

// Two presses open one game, whatever the list of the processes says yet; and
// nothing is written under the emulator meanwhile.
func TestTwoPressesOpenOneGame(t *testing.T) {
	d := onShelf(t)
	id := d.second()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if res, err := d.ops.OpenGame(context.Background(), daemon.OpenGameRequest{Adapter: "melonds", TitleID: shelfHash}); err != nil || res.Outcome != daemon.OpenedGame {
				t.Errorf("%+v, %v", res, err)
			}
		})
	}
	wg.Wait()
	if len(d.starts) != 1 {
		t.Fatalf("%d emulators started", len(d.starts))
	}
	if got := d.open(id); got != daemon.OpenEmulatorOpen || len(d.starts) != 1 {
		t.Errorf("another playthrough at once: %s", got)
	}
	d.svc.SetHead(shelfKey, d.elsewhere(progress2))
	if it := d.sync()["melonds/"+shelfHash]; it.Written {
		t.Error("written under an emulator that starts")
	}
	wantFile(t, d.save, progress1)

	// The emulator ended at once: the player may try again.
	d.clock.advance(time.Minute)
	ended := make(chan struct{})
	d.onStart = func(started) (<-chan struct{}, error) { return ended, nil }
	d.open("")
	close(ended)
	d.onStart = nil
	d.want("", daemon.OpenedGame)
}

// Another copy of the emulator, with data of its own: it is not told to open a
// game whose save it may not have.
func TestAnotherCopyOpensNoGame(t *testing.T) {
	d := onShelf(t)
	other := filepath.Join(d.appdata, "Other", "melonDS.exe")
	retroWrite(t, other, nil)
	retroWrite(t, filepath.Join(filepath.Dir(other), "melonDS.toml"), synthtest.MelonDS("", filepath.Join(d.appdata, "Jeux")))
	if _, err := d.ops.Link(context.Background(), "melonds", filepath.Dir(d.exe)); err != nil {
		t.Fatal(err)
	}
	d.launchers = map[string]string{"melonds.exe": other}
	d.procs.set("melonds.exe")
	d.tick()
	d.procs.set()
	d.tick()
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.OpensGame {
		t.Error("announced")
	}
	d.want("", daemon.OpenedEmulator)
	if s := d.starts[0]; s.program != other || len(s.args) != 0 {
		t.Errorf("%q", s)
	}
}

// Two files of the same game: nothing tells which one the player opens. Nor is
// a file given that left since it was found.
func TestPlayWithoutACertainFileOpensTheEmulator(t *testing.T) {
	d := onShelf(t)
	saves, games := filepath.Join(d.appdata, "Saves"), filepath.Dir(d.rom)
	retroWrite(t, filepath.Join(saves, oddName+".sav"), progress1)
	retroWrite(t, filepath.Join(filepath.Dir(d.exe), "melonDS.toml"), synthtest.MelonDS(saves, games))
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); !g.OpensGame {
		t.Fatalf("%+v", g)
	}
	if err := os.Remove(d.rom); err != nil {
		t.Fatal(err)
	}
	d.want("", daemon.OpenedEmulator)

	d.clock.advance(time.Minute)
	retroWrite(t, d.rom, shelfROM)
	retroWrite(t, filepath.Join(games, "more", oddName+".nds"), shelfROM)
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.OpensGame {
		t.Error("announced with two copies")
	}
	d.want("", daemon.OpenedEmulator)
}

// Nothing of a game is read while one runs.
func TestNoPictureIsReadDuringAGame(t *testing.T) {
	d := onShelf(t)
	before := gameOf(t, d.library(), shelfHash).ImageID
	_ = os.RemoveAll(filepath.Join(d.stateDir, "images"))
	d.reopen()
	d.procs.set("melonds.exe")
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.ImageID != "" {
		t.Error("read during a game")
	}
	d.procs.set()
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.ImageID != before {
		t.Errorf("%q, want %q", g.ImageID, before)
	}
}

// The folder of the pictures may hold anything: only what its hash names is given.
func TestHostilePictures(t *testing.T) {
	d := onShelf(t)
	id := gameOf(t, d.library(), shelfHash).ImageID
	dir := filepath.Join(d.stateDir, "images")
	retroWrite(t, filepath.Join(dir, id+".png"), []byte("something else"))
	if _, err := d.ops.GameImage(context.Background(), id); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("%v", err)
	}
	retroWrite(t, filepath.Join(dir, "index.json"), []byte(`[{"system":"nds","title":"`+shelfHash+`","id":"../../state","kind":"icon","size":1}]`))
	d.reopen()
	if g := gameOf(t, d.library(), shelfHash); g.ImageID != "" {
		t.Errorf("%q", g.ImageID)
	}
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.ImageID != id {
		t.Errorf("%q", g.ImageID)
	}
}

// The command line of each emulator, as its source reads it.
func TestRecipes(t *testing.T) {
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	file, _ := filepath.Abs(oddName + ".bin")
	core, _ := filepath.Abs("mgba_libretro.dll")
	want := map[string][]string{
		"melonds": {file}, "mgba": {file}, "ppsspp": {file}, "ryujinx": {file}, "azahar": {file}, "rpcs3": {file}, "vba-m": {file},
		"duckstation": {"--", file}, "dolphin-gc": {"-e", file}, "dolphin-wii": {"-e", file},
		"eden": {"-g", file}, "lichii": {"-g", file}, "eglantine": {"-g", file}, "cemu": {"-g", file}, "retroarch-mgba": {"-L", core, file},
	}
	for _, id := range daemon.Recipes() {
		if want[id] == nil {
			t.Errorf("%s: a recipe without a test", id)
		}
	}
	for _, a := range cat.Adapters {
		given := ""
		if a.ID == "retroarch-mgba" {
			given = core
		}
		if got := daemon.OpenArgs(&a, file, given); !slices.Equal(got, want[a.ID]) {
			t.Errorf("%s: %q, want %q", a.ID, got, want[a.ID])
		}
		if got := daemon.OpenArgs(&a, oddName, given); got != nil {
			t.Errorf("%s: a path that is not absolute: %q", a.ID, got)
		}
	}
}

// The cover the player has comes before the icon of the game; one they replace
// is read again, and the icon comes back without it.
func TestTheCoverOfThePlayerComesFirst(t *testing.T) {
	d := onShelf(t)
	icon := gameOf(t, d.library(), shelfHash).ImageID
	cover := filepath.Join(filepath.Dir(d.rom), "covers", oddName+".png")
	seen := map[string]bool{icon: true}
	for _, side := range []int{600, 300} {
		retroWrite(t, cover, synthtest.PNG(side, side))
		d.sync()
		g := gameOf(t, d.library(), shelfHash)
		if g.ImageKind != daemon.ImageCover || seen[g.ImageID] {
			t.Fatalf("%d: %+v", side, g)
		}
		seen[g.ImageID] = true
		img, err := d.ops.GameImage(context.Background(), g.ImageID)
		if err != nil {
			t.Fatal(err)
		}
		if c, err := png.DecodeConfig(bytes.NewReader(img.PNG)); err != nil || c.Width != min(side, 512) {
			t.Errorf("%+v, %v", c, err)
		}
	}
	if err := os.Remove(cover); err != nil {
		t.Fatal(err)
	}
	d.sync()
	if g := gameOf(t, d.library(), shelfHash); g.ImageKind != daemon.ImageIcon || g.ImageID != icon {
		t.Errorf("%+v", g)
	}
	// Only the picture in use is kept.
	if files, _ := filepath.Glob(filepath.Join(d.stateDir, "images", "*.png")); len(files) != 1 {
		t.Errorf("%q", files)
	}
}
