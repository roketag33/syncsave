package mobile

import (
	"encoding/json"
	"testing"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/client/daemon"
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
