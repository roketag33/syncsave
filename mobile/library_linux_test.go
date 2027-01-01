package mobile

import (
	"encoding/json"
	"testing"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// conflicted is a console and a PC that each began the same game.
func conflicted(t *testing.T) (p *pair, g gameView, here, there string) {
	t.Helper()
	p = newPair(t, "melonds", androidpc.Tree{testSaves["melonds"]: synthtest.NDSSave("another game begun here")})
	if g = p.game(p.a.Play("melonds")); g.State != daemon.StateConflict {
		t.Fatalf("game %+v", g)
	}
	res := p.a.Sides(g.Key)
	var sides []sideView
	if res.Problem != "" || json.Unmarshal([]byte(res.List), &sides) != nil || len(sides) != 2 {
		t.Fatalf("sides of %s: %+v", g.Key, res)
	}
	for _, s := range sides {
		if s.Size == 0 || s.Received == 0 || s.Device == "" {
			t.Errorf("a side says too little: %+v", s)
		}
		if s.Here {
			here = s.Version
		} else {
			there = s.Version
		}
	}
	if here == "" || there == "" {
		t.Fatalf("which side is which: %+v", sides)
	}
	return p, g, here, there
}

// INV-4: the player decides on the console itself; the version left is in the
// vault, and a second decision says that it is done.
func TestTheConsoleDecides(t *testing.T) {
	p, g, _, there := conflicted(t)
	theirs := p.onPC()
	if g := p.game(p.a.Decide(there, false)); g.State != daemon.StateUpToDate || p.onConsole() != theirs || p.vaulted() != 1 || len(g.Playthroughs) != 1 {
		t.Errorf("decided: %+v, %d in the vault", g, p.vaulted())
	}
	if res := p.a.Sides(g.Key); res.Problem != ProblemConflictClosed {
		t.Errorf("a conflict already decided: %+v", res)
	}
	if s := p.a.Decide(there, false); s.Problem != ProblemConflictClosed {
		t.Errorf("decided twice: %+v", s)
	}
}

// AD-25: both progresses are kept, each in a playthrough; the console goes
// from one to the other, and the PC follows.
func TestTheConsoleKeepsBoth(t *testing.T) {
	p, _, here, _ := conflicted(t)
	mine, theirs := p.onConsole(), p.onPC()
	g := p.game(p.a.Decide(here, true))
	if g.State != daemon.StateUpToDate || p.onConsole() != mine || len(g.Playthroughs) != 2 {
		t.Fatalf("both kept: %+v", g)
	}
	other := g.Playthroughs[1]
	if other.Active || !other.Started || other.Name == "" {
		t.Errorf("the other playthrough: %+v", other)
	}
	if p.pcSync(); p.onPC() != mine {
		t.Error("the PC did not take the version chosen")
	}
	if g = p.game(p.a.UsePlaythrough(g.Adapter, g.Title, other.ID)); p.onConsole() != theirs || !g.Playthroughs[1].Active || !g.Playthroughs[1].Here {
		t.Errorf("the other playthrough on the console: %+v", g)
	}
	if p.pcSync(); p.onPC() != theirs {
		t.Error("the PC did not follow")
	}
}

// AD-25: a playthrough begins from nothing and is played, then the first one
// comes back; an open emulator makes both wait.
func TestAPlaythroughOnTheConsole(t *testing.T) {
	p := newPair(t, "melonds", nil)
	first, before := p.onConsole(), p.others()
	g := p.game(p.a.Sync(false))
	if g.Title == "" || len(g.Playthroughs) != 1 || !g.Playthroughs[0].Active {
		t.Fatalf("a game with one playthrough: %+v", g)
	}
	g = p.game(p.a.StartPlaythrough(g.Adapter, g.Title, "No death", false))
	if len(g.Playthroughs) != 2 || !g.Playthroughs[1].Active || g.Playthroughs[1].Name != "No death" || g.Playthroughs[1].Started {
		t.Fatalf("started: %+v", g)
	}
	second := p.plays("begun again")
	p.a.Watch(&closedAs{state: EmulatorOpen})
	p.a.Sync(true)
	if g = p.game(p.a.UsePlaythrough(g.Adapter, g.Title, g.Playthroughs[0].ID)); p.onConsole() != second || !g.Pending {
		t.Errorf("an open emulator: %+v", g)
	}
	p.a.Watch(&closedAs{state: EmulatorStopped})
	if g = p.game(p.a.Sync(true)); p.onConsole() != first || g.State != daemon.StateUpToDate {
		t.Errorf("back to the first one: %+v", g)
	}
	p.unchanged(before)

	// Two devices go on with the second one apart: it is decided here too.
	p.game(p.a.UsePlaythrough(g.Adapter, g.Title, g.Playthroughs[1].ID))
	p.pcSync()
	theirs := p.pcPlays("on the PC, second playthrough")
	p.plays("on the console, second playthrough")
	if g = p.game(p.a.Play("melonds")); g.State != daemon.StateConflict {
		t.Fatalf("two progresses of one playthrough: %+v", g)
	}
	var sides []sideView
	if res := p.a.Sides(g.Key); res.Problem != "" || json.Unmarshal([]byte(res.List), &sides) != nil || len(sides) != 2 {
		t.Fatalf("sides of %s: %+v", g.Key, res)
	}
	for _, s := range sides {
		if !s.Here {
			g = p.game(p.a.Decide(s.Version, false))
		}
	}
	if g.State != daemon.StateUpToDate || p.onConsole() != theirs {
		t.Errorf("decided: %+v", g)
	}
}

// twoSaves is a console where a game has two playthroughs, both played: the
// second one is in place.
func twoSaves(t *testing.T) (p *pair, g gameView, first, second string) {
	t.Helper()
	p = newPair(t, "melonds", nil)
	first = p.onConsole()
	g = p.game(p.a.Sync(false))
	p.game(p.a.StartPlaythrough(g.Adapter, g.Title, "100 %", false))
	second = p.plays("begun again")
	g = p.game(p.a.Sync(true))
	if g.State != daemon.StateUpToDate || len(g.Playthroughs) != 2 || g.Holds != g.Playthroughs[1].ID || g.Holds == "" {
		t.Fatalf("two playthroughs: %+v", g)
	}
	// When and where each one was saved last, for the player to recognise it.
	for i, here := range []bool{false, true} {
		if l := g.Playthroughs[i]; l.LastSavedAt == nil || l.LastOnThisDevice != here || l.LastDeviceName == "" {
			t.Errorf("playthrough %d says too little: %+v", i, l)
		}
	}
	return p, g, first, second
}

func (p *pair) with(g gameView, i int) *Synced {
	return p.a.PlayWith(p.app, g.Adapter, g.Title, g.Playthroughs[i].ID)
}

// AD-25: "Play" on another save opens the game on that one only: what the
// folder holds is the proof.
func TestPlayWithAnotherSave(t *testing.T) {
	p, g, first, second := twoSaves(t)
	for _, want := range []struct {
		i    int
		data string
	}{{1, second}, {0, first}, {0, first}, {1, second}} {
		s := p.with(g, want.i)
		if now := p.game(s); s.Refused != "" || s.Problem != "" || p.onConsole() != want.data || now.Holds != g.Playthroughs[want.i].ID || !now.Playthroughs[want.i].Active {
			t.Fatalf("playthrough %d: refused %q, problem %q, %+v", want.i, s.Refused, s.Problem, now)
		}
	}
	// The PC goes on with the one in place: its last Version comes first.
	p.pcSync()
	theirs := p.pcPlays("gone on with on the PC")
	if s := p.with(g, 1); s.Refused != "" || p.onConsole() != theirs {
		t.Errorf("the last Version: %q", s.Refused)
	}
	// It makes the other one the current one meanwhile: the player chose here.
	if _, err := p.pc.PutPlaythrough(t.Context(), daemon.PlaythroughRequest{Adapter: g.Adapter, TitleID: g.Title, ID: g.Playthroughs[0].ID, Use: true}); err != nil {
		t.Fatal(err)
	}
	if s := p.with(g, 1); s.Refused != "" || p.onConsole() != theirs || !p.game(s).Playthroughs[1].Active {
		t.Errorf("after a change on the PC: %q, %+v", s.Refused, p.game(s))
	}
}

// Each reason not to open the emulator, which leaves the folder as it is
// (INV-3); once it is gone, the same press works.
func TestPlayWithRefuses(t *testing.T) {
	held := func(t *testing.T, p *pair, s *Synced, want, data string) {
		t.Helper()
		if s.Problem != "" || s.Refused != want || p.onConsole() != data {
			t.Errorf("refused %q, want %q; problem %q, changed %v", s.Refused, want, s.Problem, p.onConsole() != data)
		}
	}
	t.Run("the emulator is open", func(t *testing.T) {
		p, g, first, second := twoSaves(t)
		p.a.Watch(&closedAs{state: EmulatorOpen})
		held(t, p, p.with(g, 0), RefusedOpen, second)
		p.a.Watch(&closedAs{state: EmulatorStopped})
		held(t, p, p.with(g, 0), "", first)
	})
	t.Run("offline", func(t *testing.T) {
		p, g, first, second := twoSaves(t)
		p.svc.Down()
		held(t, p, p.with(g, 0), RefusedOffline, second)
		// The one in place still opens (E10-REQ-36).
		s := p.with(g, 1)
		held(t, p, s, "", second)
		if !s.Offline {
			t.Error("offline is not said")
		}
		p.svc.Up()
		held(t, p, p.with(g, 0), "", first)
	})
	t.Run("chosen, then offline", func(t *testing.T) {
		p, g, first, second := twoSaves(t)
		p.a.Watch(&closedAs{state: EmulatorOpen})
		held(t, p, p.with(g, 0), RefusedOpen, second)
		p.a.Watch(&closedAs{state: EmulatorStopped})
		p.svc.Down()
		held(t, p, p.with(g, 0), RefusedOffline, second)
		p.svc.Up()
		held(t, p, p.with(g, 0), "", first)
	})
	t.Run("a progress not sent yet", func(t *testing.T) {
		p, g, first, _ := twoSaves(t)
		mine := p.plays("never sent")
		p.svc.SetLicence("trial_ended", false, protocol.CodeLicenceTrialEnded)
		held(t, p, p.with(g, 0), RefusedLicence, mine)
		p.svc.SetLicence("active", true, "")
		held(t, p, p.with(g, 0), "", first)
		// Nothing was lost on the way.
		held(t, p, p.with(g, 1), "", mine)
	})
	t.Run("a Conflict", func(t *testing.T) {
		p, g, _, _ := twoSaves(t)
		p.pcSync()
		p.pcPlays("on the PC")
		mine := p.plays("on the console")
		held(t, p, p.with(g, 0), RefusedConflict, mine)
		held(t, p, p.with(g, 1), RefusedConflict, mine)
	})
}

// The reasons by what is known of the game, for those that no Service makes at
// will.
func TestRefusal(t *testing.T) {
	two := []daemon.LibraryPlaythrough{{ID: "main"}, {ID: "b", Active: true}}
	game := func(holds, state, why string, pending bool) []linkedView {
		return []linkedView{{ID: "app", Games: []gameView{{Adapter: "ad", Title: "t", Playthroughs: two, Holds: holds, State: state, Why: why, Pending: pending}}}}
	}
	for _, c := range []struct {
		name    string
		views   []linkedView
		id      string
		offline bool
		want    string
	}{
		{"in place", game("b", daemon.StateUpToDate, "", false), "b", false, ""},
		{"in place, offline", game("b", daemon.StateUnverified, "", false), "b", true, ""},
		{"in place, not sent", game("b", daemon.StateUploadPending, "", false), "b", false, ""},
		{"in place, never launched", game("b", daemon.StateBehind, "android.why.first_launch", false), "b", false, ""},
		{"in place, a newer one did not come", game("b", daemon.StateBehind, "android.why.to_receive", false), "b", false, RefusedFailed},
		{"in place, a newer one waits", game("b", daemon.StateBehind, "android.why.to_close", true), "b", false, RefusedOpen},
		{"not the current one", game("main", daemon.StateUpToDate, "", false), "main", false, RefusedFailed},
		{"not sent", game("main", daemon.StateUploadPending, "android.why.to_send", false), "b", false, RefusedUnsent},
		{"still written", game("main", daemon.StateLocalChanges, "android.why.to_send", false), "b", false, RefusedUnsent},
		{"held by the licence", game("main", daemon.StateUploadPending, "android.why.licence", false), "b", false, RefusedLicence},
		{"not received", game("main", daemon.StateBehind, "android.why.to_receive", false), "b", false, RefusedFailed},
		{"not written", game("main", daemon.StateFailed, "android.why.write", false), "b", false, RefusedFailed},
		{"the save of another player", game("", daemon.StateUpToDate, "", false), "b", false, RefusedFailed},
		{"a game that is gone", nil, "b", false, RefusedFailed},
	} {
		if got := refusal(c.views, "app", "ad", "t", c.id, c.offline); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
