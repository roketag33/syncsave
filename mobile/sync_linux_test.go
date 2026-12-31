package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// jumpClock is a monotonic clock whose waits last nothing; onSleep plays what
// happens meanwhile.
type jumpClock struct {
	mu      sync.Mutex
	now     time.Duration
	slept   int
	onSleep func()
}

func (c *jumpClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += time.Millisecond
	return c.now
}

func (c *jumpClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.now += d
	c.slept++
	do := c.onSleep
	c.mu.Unlock()
	if do != nil {
		do()
	}
	return ctx.Err()
}

// closedAs is the state of every emulator; after counts the answers before
// the player opens it.
type closedAs struct {
	state int
	after int
	asked int
}

func (c *closedAs) State(string) (int, error) {
	c.asked++
	if c.after > 0 && c.asked > c.after {
		return EmulatorOpen, nil
	}
	return c.state, nil
}

// testSaves are the saves played, the same path on the PC and on the console.
var testSaves = map[string]string{
	"melonds": androidpc.SavePath("melonds"), "retroarch": androidpc.SavePath("retroarch"), "eden": androidpc.SavePath("eden"),
}

// pair is a console and a PC of one account, with the folders of one case.
type pair struct {
	t     *testing.T
	svc   *servicetest.Service
	app   string
	a     *App
	dir   string // the state of the console
	clock *jumpClock
	root  string // the folder authorised on the console
	games string // the one of its games, "" when there is none apart
	pc    *daemon.Ops
	saves string // the folder of the saves on the PC
	save  string
}

func newPC(t *testing.T, svc *servicetest.Service, name string) (*daemon.Ops, string) {
	t.Helper()
	saves, getenv, err := androidpc.Install(name, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pc, err := daemon.New(daemon.Config{StateDir: t.TempDir(), GOOS: "linux", Getenv: getenv, Clock: &jumpClock{},
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pc.CreateAccount(context.Background(), daemon.AccountRequest{ServerURL: svc.URL, DeviceName: "PC"}); err != nil {
		t.Fatal(err)
	}
	return pc, saves
}

// newPair links a console that holds the folders of the case app, changed by
// edit, to the account of a PC that holds and sent the same case.
func newPair(t *testing.T, app string, edit androidpc.Tree) *pair {
	t.Helper()
	p := &pair{t: t, svc: servicetest.New(t), app: app, clock: &jumpClock{}, root: t.TempDir(), dir: filepath.Join(t.TempDir(), "state"), save: testSaves[app]}
	p.pc, p.saves = newPC(t, p.svc, app)
	p.pcSync()
	c := androidpc.Cases()[app]
	if err := errors.Join(c.Saves.Write(p.root), edit.Write(p.root)); err != nil {
		t.Fatal(err)
	}
	p.start(p.dir)
	if err := p.a.FirstLaunch(); err != nil {
		t.Fatal(err)
	}
	j := p.a.Join()
	if _, err := p.pc.Pair(context.Background(), j.Code); err != nil {
		t.Fatal(err)
	}
	if !p.a.PollJoin().Linked {
		t.Fatal("the console is not linked")
	}
	choose(t, p.a, app, RoleSaves, fakeDocuments{p.root})
	if c.Games != nil {
		games := t.TempDir()
		if err := c.Games.Write(games); err != nil {
			t.Fatal(err)
		}
		choose(t, p.a, app, RoleGames, fakeDocuments{games})
		p.games = games
	}
	p.a.Scan()
	p.a.Watch(&closedAs{state: EmulatorStopped})
	return p
}

// start opens the application on the state of dir.
func (p *pair) start(dir string) {
	p.t.Helper()
	a, err := NewApp(&AppConfig{StateDir: dir, ServiceURL: p.svc.URL, DeviceName: "Handheld 5", BootID: "7", clock: p.clock})
	if err != nil {
		p.t.Fatal(err)
	}
	p.a, p.dir = a, dir
}

func (p *pair) pcSync() {
	p.t.Helper()
	if _, err := p.pc.Sync(context.Background()); err != nil {
		p.t.Fatal(err)
	}
}

// pcPlays saves a progress on the PC and sends it; it returns its content.
func (p *pair) pcPlays(progress string) string {
	p.t.Helper()
	data := string(synthtest.NDSSave(progress))
	write(p.t, filepath.Join(p.saves, filepath.FromSlash(p.save)), data)
	p.pcSync()
	return data
}

func (p *pair) onPC() string { return read(p.t, filepath.Join(p.saves, filepath.FromSlash(p.save))) }

func (p *pair) file() string      { return filepath.Join(p.root, filepath.FromSlash(p.save)) }
func (p *pair) onConsole() string { return read(p.t, p.file()) }

func (p *pair) plays(progress string) string {
	p.t.Helper()
	data := string(synthtest.NDSSave(progress))
	write(p.t, p.file(), data)
	return data
}

func write(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// others is every file of the authorised folder but the save.
func (p *pair) others() map[string]string {
	p.t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(p.root, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == p.file() {
			return err
		}
		out[strings.TrimPrefix(name, p.root)] = read(p.t, name)
		return nil
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return out
}

func (p *pair) unchanged(before map[string]string) {
	p.t.Helper()
	after := p.others()
	if !maps.Equal(before, after) {
		p.t.Errorf("the folder changed: %q, before %q", slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before)))
	}
}

// game returns the game of the save after a synchronisation.
func (p *pair) game(s *Synced) gameView {
	p.t.Helper()
	var views []linkedView
	if s.Problem != "" || json.Unmarshal([]byte(s.Linked), &views) != nil {
		p.t.Fatalf("synchronisation: %+v", s)
	}
	for _, v := range views {
		for _, g := range v.Games {
			if v.ID == p.app && strings.HasPrefix(mountOf(p.app, RoleSaves)+"/"+p.save, g.Paths[0]) {
				return g
			}
		}
	}
	p.t.Fatalf("the game is not listed: %+v", views)
	return gameView{}
}

func (p *pair) vaulted() int {
	n := 0
	_ = filepath.WalkDir(filepath.Join(p.dir, "vault"), func(_ string, d fs.DirEntry, err error) error {
		// A process killed there leaves an unfinished file, never read.
		if err == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), ".tmp") {
			n++
		}
		return nil
	})
	return n
}

// keepHead decides the open Conflict on the PC, for the version of the
// account.
func (p *pair) keepHead() {
	p.t.Helper()
	st, err := state.Load(p.dir)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, sv := range st.Saves {
		if sv.ServiceConflictID == "" {
			continue
		}
		if _, err := p.pc.Resolve(context.Background(), *sv.ServiceHead); err != nil {
			p.t.Fatal(err)
		}
		return
	}
	p.t.Fatal("no conflict is open")
}

// E10-REQ-35, 39, 42, 46: a save of the PC goes on on the console, then comes
// back; nothing else changes in the folder, and the old version is kept.
func TestASaveGoesBothWays(t *testing.T) {
	for app := range testSaves {
		t.Run(app, func(t *testing.T) {
			p := newPair(t, app, nil)
			before := p.others()
			// The same content on both sides joins without a question.
			if g := p.game(p.a.Sync(false)); g.State != daemon.StateUpToDate || g.Label != "android.state.ok" {
				t.Fatalf("first synchronisation: %+v", g)
			}
			if st, err := state.Load(p.dir); err != nil || st.FirstSyncDurationMS == nil {
				t.Errorf("the first synchronisation is not measured: %v", err)
			}
			want := p.pcPlays("level 8, on the PC")
			g := p.game(p.a.Play(app))
			if g.State != daemon.StateUpToDate || !g.Arrived || p.onConsole() != want {
				t.Fatalf("before the game: %+v, %.20q", g, p.onConsole())
			}
			if p.vaulted() != 1 {
				t.Errorf("%d versions in the vault, want the one replaced", p.vaulted())
			}
			want = p.plays("level 9, on the console")
			if g := p.game(p.a.AfterPlay(app)); g.State != daemon.StateUpToDate || g.Arrived {
				t.Fatalf("after the game: %+v", g)
			}
			p.pcSync()
			if p.onPC() != want {
				t.Errorf("on the PC: %.24q", p.onPC())
			}
			p.unchanged(before)
		})
	}
}

// E03-REQ-64: the empty file of a game never saved takes the save of the
// account, and is never sent.
func TestAnEmptyFileTakesTheSaveOfTheAccount(t *testing.T) {
	p := newPair(t, "melonds", androidpc.Tree{testSaves["melonds"]: {}})
	before := p.others()
	if g := p.game(p.a.Play("melonds")); !g.Arrived || p.onConsole() != p.onPC() {
		t.Errorf("game %+v", g)
	}
	if p.vaulted() != 0 {
		t.Error("an empty save is in the vault")
	}
	p.unchanged(before)
}

// E10-REQ-37, 38: nothing is written while the emulator may be open, nor when
// nothing tells; once it is closed, it is, without another question. What the
// console holds leaves all the same.
func TestAnOpenEmulatorStopsTheWrite(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	old := p.onConsole()
	want := p.pcPlays("level 8, on the PC")
	before := p.others()
	for _, e := range []Emulators{nil, &closedAs{state: EmulatorOpen}, unsure{}} {
		p.a.Watch(e)
		for what, s := range map[string]*Synced{"play": p.a.Play("melonds"), "sync": p.a.Sync(true)} {
			if g := p.game(s); !g.Pending || g.Arrived || g.State != daemon.StateBehind || g.Why != "android.why.to_close" || p.onConsole() != old {
				t.Errorf("%s with %+v: %+v", what, e, g)
			}
		}
	}
	p.unchanged(before)
	p.a.Watch(&closedAs{state: EmulatorStopped})
	if g := p.game(p.a.Play("melonds")); g.Pending || !g.Arrived || p.onConsole() != want {
		t.Errorf("once closed: %+v", g)
	}

	p.a.Watch(&closedAs{state: EmulatorOpen})
	want = p.plays("level 9, on the console")
	p.a.AfterPlay("melonds")
	p.pcSync()
	if p.onPC() != want {
		t.Error("an open emulator stops the upload")
	}
}

type unsure struct{}

func (unsure) State(string) (int, error) { return EmulatorStopped, errors.New("unknown") }

// The emulator opened at any moment before the exchange: the old save stays,
// whole, with nothing beside it.
func TestTheEmulatorOpensDuringTheWrite(t *testing.T) {
	for after := 1; ; after++ {
		p := newPair(t, "melonds", nil)
		p.a.Sync(false)
		old, want := p.onConsole(), p.pcPlays("level 8, on the PC")
		before := p.others()
		e := &closedAs{state: EmulatorStopped, after: after}
		p.a.Watch(e)
		g := p.game(p.a.Play("melonds"))
		p.unchanged(before)
		if e.asked <= after {
			if after < 4 || p.onConsole() != want || !g.Arrived {
				t.Errorf("the state was asked %d times; %+v", e.asked, g)
			}
			return
		}
		if p.onConsole() != old || !g.Pending {
			t.Errorf("opened after %d answers: %+v", after, g)
		}
	}
}

// A game just left: its last progress reaches the file a moment later. It is
// never replaced, and it is sent.
func TestALateWriteOfTheEmulatorIsKept(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	base := p.onConsole()
	p.pcPlays("level 8, on the PC")
	p.a.Watch(&closedAs{state: EmulatorLeft})
	late := ""
	p.clock.onSleep = func() {
		if late == "" {
			late = p.plays("level 5, saved at the last moment")
		}
	}
	p.a.Play("melonds")
	if p.onConsole() != late || late == base {
		t.Fatalf("the last progress is lost: %.32q", p.onConsole())
	}
	p.clock.onSleep = nil
	if g := p.game(p.a.Sync(false)); g.State != daemon.StateConflict || p.onConsole() != late {
		t.Errorf("then: %+v", g)
	}

	// The same after a game, without a version received.
	q := newPair(t, "melonds", nil)
	q.a.Sync(false)
	late = ""
	q.clock.onSleep = func() {
		if late == "" {
			late = q.plays("level 5, saved at the last moment")
		}
	}
	if g := q.game(q.a.AfterPlay("melonds")); g.State != daemon.StateUpToDate {
		t.Errorf("after the game: %+v", g)
	}
	q.pcSync()
	if late == "" || q.onPC() != late {
		t.Errorf("on the PC: %.32q", q.onPC())
	}
}

// E10-REQ-40, 44, INV-3, INV-17: two progresses, with a common base or
// without one, open a Conflict and change nothing on the console.
func TestTwoProgressesOpenAConflict(t *testing.T) {
	t.Run("without a base", func(t *testing.T) {
		p := newPair(t, "melonds", androidpc.Tree{testSaves["melonds"]: synthtest.NDSSave("another game begun here")})
		mine, theirs, before := p.onConsole(), p.onPC(), p.others()
		for range 2 {
			if g := p.game(p.a.Play("melonds")); g.State != daemon.StateConflict || g.Arrived || p.onConsole() != mine {
				t.Errorf("game %+v", g)
			}
		}
		p.unchanged(before)
		p.pcSync()
		if p.onPC() != theirs {
			t.Error("the save of the PC changed")
		}
		// The choice made on the PC reaches the console.
		c, err := p.pc.Conflicts(context.Background())
		if err != nil || len(c.Conflicts) != 1 || len(c.Conflicts[0].Versions) != 2 {
			t.Fatalf("on the PC: %+v, %v", c, err)
		}
		p.keepHead()
		if g := p.game(p.a.Play("melonds")); g.State != daemon.StateUpToDate || p.onConsole() != theirs || p.vaulted() != 1 {
			t.Errorf("once decided: %+v, %d in the vault", g, p.vaulted())
		}
	})
	t.Run("after a common base", func(t *testing.T) {
		p := newPair(t, "melonds", nil)
		p.a.Sync(false)
		p.pcPlays("level 8, on the PC")
		mine := p.plays("level 4, never sent")
		if g := p.game(p.a.Play("melonds")); g.State != daemon.StateConflict || p.onConsole() != mine {
			t.Errorf("game %+v", g)
		}
	})
}

// A progress of the console that could not leave is never replaced, and
// leaves later.
func TestAnUnsentProgressIsKept(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	mine := p.plays("level 4, made offline")
	p.svc.Down()
	s := p.a.AfterPlay("melonds")
	if g := p.game(s); !s.Offline || g.State != daemon.StateUploadPending || g.Label != "android.state.waiting" {
		t.Errorf("offline: %+v", g)
	}
	p.svc.Up()
	if g := p.game(p.a.Sync(false)); g.State != daemon.StateUpToDate {
		t.Errorf("back online: %+v", g)
	}
	p.pcSync()
	if p.onPC() != mine {
		t.Error("the progress did not reach the PC")
	}
}

// E10-REQ-36: a Service that never answers lets the game open in 10 s, with
// the state said.
func TestAMuteServiceDoesNotHoldTheGame(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	old := p.onConsole()
	p.pcPlays("level 8, on the PC")
	p.svc.Hang()
	defer p.svc.Up()
	start := time.Now()
	s := p.a.Play("melonds")
	if d := time.Since(start); d > 9500*time.Millisecond {
		t.Errorf("the game waited %v", d)
	}
	if g := p.game(s); !s.Offline || g.State != daemon.StateUnverified || g.Label != "android.state.unverified" || p.onConsole() != old {
		t.Errorf("game %+v", g)
	}
}

// Story 10.5: the run without the interface sends what was played, writes only
// for a stopped emulator, and neither reads nor changes the games of one left
// aside.
func TestInTheBackground(t *testing.T) {
	for app := range testSaves {
		t.Run(app, func(t *testing.T) {
			p := newPair(t, app, nil)
			p.a.Sync(false)
			bindings := func() string {
				st, err := state.Load(p.dir)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := json.Marshal(st.Bindings)
				if err != nil {
					t.Fatal(err)
				}
				return string(raw)
			}
			before, old := bindings(), p.onPC()
			mine := p.plays("level 5, on the console")
			if s := p.a.Background(app); s.Problem != "" || s.Offline {
				t.Fatalf("aside: %+v", s)
			}
			if bindings() != before {
				t.Errorf("the bindings changed: %s, before %s", bindings(), before)
			}
			p.pcSync()
			if p.onPC() != old {
				t.Error("a folder left aside was read")
			}
			// Kotlin gives the folders again before each run.
			p.a.Mount(app, RoleSaves, fakeDocuments{p.root})
			if p.games != "" {
				p.a.Mount(app, RoleGames, fakeDocuments{p.games})
			}
			p.a.Watch(&closedAs{state: EmulatorOpen})
			if g := p.game(p.a.Background("")); g.State != daemon.StateUpToDate {
				t.Errorf("sent: %+v", g)
			}
			p.pcSync()
			if p.onPC() != mine {
				t.Error("the progress did not reach the PC")
			}
			theirs := p.pcPlays("level 6, on the PC")
			if g := p.game(p.a.Background("")); !g.Pending || p.onConsole() != mine {
				t.Errorf("written while the emulator runs: %+v", g)
			}
			p.a.Watch(&closedAs{state: EmulatorStopped})
			if g := p.game(p.a.Background("")); !g.Arrived || p.onConsole() != theirs {
				t.Errorf("received: %+v", g)
			}
		})
	}
}

// dying is a provider whose client dies at one operation: nothing after it
// happens, and died takes the state of the application as it was then.
type dying struct {
	fakeDocuments
	left *int
	died func()
}

var errDead = errors.New("failed: the process is dead")

func (d dying) step() error {
	*d.left--
	if *d.left == 0 {
		d.died()
	}
	if *d.left <= 0 {
		return errDead
	}
	return nil
}

func (d dying) List(p string, into *Listing) error {
	return errors.Join(d.step(), d.fakeDocuments.List(p, into))
}
func (d dying) OpenRead(p string) (int32, error) {
	if err := d.step(); err != nil {
		return -1, err
	}
	return d.fakeDocuments.OpenRead(p)
}
func (d dying) Create(p string) (int32, error) {
	if err := d.step(); err != nil {
		return -1, err
	}
	return d.fakeDocuments.Create(p)
}
func (d dying) CreateFolder(p string) error {
	if err := d.step(); err != nil {
		return err
	}
	return d.fakeDocuments.CreateFolder(p)
}
func (d dying) Rename(a, b string) error {
	if err := d.step(); err != nil {
		return err
	}
	return d.fakeDocuments.Rename(a, b)
}
func (d dying) Delete(p string) error {
	if err := d.step(); err != nil {
		return err
	}
	return d.fakeDocuments.Delete(p)
}

// E10-REQ-41, INV-3, INV-7: the application dies at each operation of the
// synchronisation that writes. At its next start, with the emulator closed or
// not, the save is whole, nothing is left beside it, and it ends up with the
// version of the account.
func TestTheApplicationDiesAnywhere(t *testing.T) {
	for app := range testSaves {
		t.Run(app, func(t *testing.T) {
			restored := 0
			for event := 1; ; event++ {
				p := newPair(t, app, nil)
				p.a.Sync(false)
				old, want := p.onConsole(), p.pcPlays("level 8, on the PC")
				before := p.others()
				left, cut := event, filepath.Join(t.TempDir(), "state")
				p.a.Mount(app, RoleSaves, dying{fakeDocuments{p.root}, &left, func() {
					if err := os.CopyFS(cut, os.DirFS(p.dir)); err != nil {
						t.Error(err)
					}
				}})
				p.a.Play(app)
				if left > 0 {
					if event < 10 || p.onConsole() != want {
						t.Errorf("the whole synchronisation: %d operations, %.20q", event, p.onConsole())
					}
					if restored == 0 {
						t.Error("no event left the save aside")
					}
					return
				}
				if _, err := os.Stat(p.file()); err != nil {
					restored++
				}
				p.start(cut)
				p.a.Mount(app, RoleSaves, fakeDocuments{p.root})
				if app == "retroarch" {
					// Its games are not given again: the state knows them.
					p.a.Mount(app, RoleGames, nil)
				}
				p.a.Watch(&closedAs{state: EmulatorOpen})
				p.a.Sync(false)
				if got := p.onConsole(); got != old && got != want {
					t.Fatalf("event %d: the save is not whole: %.20q", event, got)
				}
				p.a.Watch(&closedAs{state: EmulatorStopped})
				g := p.game(p.a.Sync(false))
				if g.State != daemon.StateUpToDate || p.onConsole() != want {
					t.Fatalf("event %d: %+v, %.20q", event, g, p.onConsole())
				}
				if p.vaulted() != 1 {
					t.Errorf("event %d: %d versions in the vault", event, p.vaulted())
				}
				p.unchanged(before)
			}
		})
	}
}

// Leaving a write in progress does not cut it.
func TestAWriteBegunEnds(t *testing.T) {
	for event := 1; ; event++ {
		p := newPair(t, "melonds", nil)
		p.a.Sync(false)
		old, want := p.onConsole(), p.pcPlays("level 8, on the PC")
		before := p.others()
		left := event
		p.a.Mount("melonds", RoleSaves, leaving{fakeDocuments{p.root}, &left, p.a})
		s := p.a.Play("melonds")
		p.unchanged(before)
		if got := p.onConsole(); got != old && got != want {
			t.Fatalf("left at event %d: %.20q", event, got)
		}
		if left > 0 {
			if s.Problem != "" || p.onConsole() != want {
				t.Errorf("never left: %+v", s)
			}
			return
		}
	}
}

// Another content takes the place of the version just written: it does not
// pass for what follows that version.
func TestAContentPutOverTheWriteOpensAConflict(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	p.pcPlays("level 8, on the PC")
	other := string(synthtest.NDSSave("level 5, from the memory of the emulator"))
	p.a.Mount("melonds", RoleSaves, overwriting{fakeDocuments{p.root}, func(to string) {
		if to == "/"+p.save {
			write(t, p.file(), other)
		}
	}})
	if g := p.game(p.a.Play("melonds")); g.State == daemon.StateUpToDate || g.Arrived || p.onConsole() != other {
		t.Errorf("after the write: %+v", g)
	}
	p.a.Mount("melonds", RoleSaves, fakeDocuments{p.root})
	if g := p.game(p.a.Sync(false)); g.State != daemon.StateConflict || p.onConsole() != other {
		t.Errorf("then: %+v", g)
	}
}

// overwriting runs after each rename.
type overwriting struct {
	fakeDocuments
	after func(to string)
}

func (o overwriting) Rename(from, to string) error {
	err := o.fakeDocuments.Rename(from, to)
	if err == nil {
		o.after(to)
	}
	return err
}

// leaving gives the operation up at one call of the provider.
type leaving struct {
	fakeDocuments
	left *int
	a    *App
}

func (l leaving) step() {
	if *l.left--; *l.left == 0 {
		l.a.Interrupt()
	}
}
func (l leaving) List(p string, into *Listing) error { l.step(); return l.fakeDocuments.List(p, into) }
func (l leaving) OpenRead(p string) (int32, error)   { l.step(); return l.fakeDocuments.OpenRead(p) }
func (l leaving) Create(p string) (int32, error)     { l.step(); return l.fakeDocuments.Create(p) }
func (l leaving) Rename(a, b string) error           { l.step(); return l.fakeDocuments.Rename(a, b) }
func (l leaving) Delete(p string) error              { l.step(); return l.fakeDocuments.Delete(p) }

// Another folder for the emulator: its saves do not pass for what follows
// those of the former one, whose unsent progress still leaves.
func TestAnotherFolderStartsAgain(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	p.svc.Down()
	unsent := p.plays("level 6, never sent")
	p.a.AfterPlay("melonds")

	other := t.TempDir()
	tree := androidpc.Cases()["melonds"].Saves
	if err := errors.Join(tree.Write(other), (androidpc.Tree{p.save: synthtest.NDSSave("level 1, elsewhere")}).Write(other)); err != nil {
		t.Fatal(err)
	}
	p.root = other
	choose(t, p.a, "melonds", RoleSaves, fakeDocuments{other})
	p.svc.Up()
	mine := p.onConsole()
	if g := p.game(p.a.Sync(false)); g.State != daemon.StateConflict || p.onConsole() != mine {
		t.Errorf("game %+v", g)
	}
	p.pcSync()
	p.keepHead()
	p.pcSync()
	if p.onPC() != unsent {
		t.Errorf("the unsent progress of the former folder is lost: %.24q", p.onPC())
	}
}

// E10-REQ-45: one game fails, and says why; the others go on.
func TestOneStatePerGame(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	p.pcPlays("level 8, on the PC")
	p.a.Mount("melonds", RoleSaves, noRename{fakeDocuments{p.root}})
	old := p.onConsole()
	s := p.a.Sync(true)
	var views []linkedView
	if err := json.Unmarshal([]byte(s.Linked), &views); err != nil || len(views) != 1 || len(views[0].Games) != 3 {
		t.Fatalf("synchronisation: %+v, %v", s, err)
	}
	labels := map[string]int{}
	for _, g := range views[0].Games {
		labels[g.Label]++
	}
	if want := map[string]int{"android.state.failed": 1, "android.state.ok": 1, "android.state.empty": 1}; !maps.Equal(labels, want) {
		t.Errorf("states %v, want %v", labels, want)
	}
	if g := p.game(s); g.Why != "android.why.write" || p.onConsole() != old {
		t.Errorf("the game that fails: %+v", g)
	}
}

// A save the player deleted leaves the list without a failure; put back, it is
// the same game, up to date.
func TestADeletedSaveLeavesTheList(t *testing.T) {
	p := newPair(t, "melonds", nil)
	p.a.Sync(false)
	kept := p.onConsole()
	if err := os.Remove(p.file()); err != nil {
		t.Fatal(err)
	}
	s := p.a.Sync(true)
	if s.Problem != "" || strings.Contains(s.Linked, "android.state.failed") || strings.Contains(s.Linked, "android.state.to_receive") {
		t.Errorf("after the deletion: %+v", s)
	}
	if _, err := os.Stat(p.file()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the deleted save came back: %v", err)
	}
	write(t, p.file(), kept)
	if found := p.a.Scan(); strings.Contains(found.Linked, "android.state.to_receive") {
		t.Errorf("seen again, before the synchronisation: %s", found.Linked)
	}
	if g := p.game(p.a.Sync(true)); g.Label != "android.state.ok" {
		t.Errorf("put back: %+v", g)
	}
}

// noRename is RetroArch before October 2025.
type noRename struct{ fakeDocuments }

func (noRename) Rename(string, string) error { return errors.New("failed: not supported") }

// INV-1, INV-2: whatever is asked, only a save and its temporary neighbours
// change in the folder of the saves, and nothing in the one of the games.
func TestOnlyTheSaveIsWritten(t *testing.T) {
	root := t.TempDir()
	tree := androidpc.Cases()["melonds"].Saves
	if err := tree.Write(root); err != nil {
		t.Fatal(err)
	}
	f := newFolders()
	f.mount("melonds", RoleSaves, fakeDocuments{root})
	f.mount("melonds", RoleGames, fakeDocuments{root})
	s := saveFiles{f}
	at := func(role, name string) string { return mountOf("melonds", role) + "/nds/" + name }
	const hex = "-0123456789abcdef"
	for _, name := range []string{"Comet Quest.nds", "Comet Quest.sav", "new.txt", "more", ".syncsave-new-", ".syncsave-other-x" + hex} {
		p := at(RoleSaves, name)
		_, err := s.Create(p, 0o644)
		for i, err := range []error{err, s.Mkdir(p, 0o755), s.Remove(p), s.RemoveAll(p), s.Symlink("x", p), s.Rename(p, p+"2")} {
			if err == nil {
				t.Errorf("%s: write %d accepted", name, i)
			}
		}
	}
	for _, move := range [][2]string{
		{"Comet Quest.nds", ".syncsave-old-Comet Quest.nds" + hex}, // a ROM
		{"Comet Quest.sav", ".syncsave-old-Other.sav" + hex},       // of another save
		{"Comet Quest.sav", "Other.sav"},
		{"Comet Quest.sav", "more/.syncsave-old-Comet Quest.sav" + hex},
	} {
		if err := s.Rename(at(RoleSaves, move[0]), at(RoleSaves, move[1])); err == nil {
			t.Errorf("%q accepted", move)
		}
	}
	temp := ".syncsave-new-Comet Quest.sav" + hex
	if _, err := s.Create(at(RoleGames, temp), 0o644); !errors.Is(err, errReadOnly) {
		t.Errorf("a write in the games: %v", err)
	}
	w, err := s.Create(at(RoleSaves, temp), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), s.Remove(at(RoleSaves, temp))); err != nil {
		t.Fatal(err)
	}
	for name, data := range tree {
		if read(t, filepath.Join(root, filepath.FromSlash(name))) != string(data) {
			t.Errorf("%s changed", name)
		}
	}
}
