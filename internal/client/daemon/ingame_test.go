package daemon_test

import (
	"os"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// What the player saves while the game runs (ingame.go).

// plays lets the game run for d, a turn of the loop every few seconds.
func (f *fixture) plays(d time.Duration) {
	f.t.Helper()
	for left := d; left > 0; left -= 15 * time.Second {
		f.clock.advance(15 * time.Second)
		f.tick()
	}
}

// savesInGame writes the save as the emulator does, at the time of the simulated
// clock: two writes of a test are closer than the clock of some file systems.
func (f *fixture) savesInGame(content []byte) {
	f.t.Helper()
	retroWrite(f.t, f.melonFile(), content)
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Add(f.clock.Now())
	if err := os.Chtimes(f.melonFile(), at, at); err != nil {
		f.t.Fatal(err)
	}
}

func inGame(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	f, svc := melonAlone(t)
	f.tick()
	f.procs.set("melonds.exe")
	f.tick()
	f.plays(time.Minute)
	return f, svc
}

func TestASaveLeavesDuringTheGame(t *testing.T) {
	f, svc := inGame(t)
	if n := len(svc.Versions(ndsKey)); n != 1 {
		t.Fatalf("%d versions before any save in the game", n)
	}
	one, two, three := synthtest.NDSSave("hour one"), synthtest.NDSSave("hour two"), synthtest.NDSSave("the last minute")
	f.savesInGame(one)
	f.plays(45 * time.Second)
	wantHead(t, svc, ndsKey, progress1) // it may still be written
	f.plays(time.Minute)
	wantHead(t, svc, ndsKey, one)
	wantFile(t, f.melonFile(), one)

	// Nothing new: nothing leaves, whatever the time.
	f.plays(20 * time.Minute)
	if n := len(svc.Versions(ndsKey)); n != 2 {
		t.Errorf("%d versions, want 2", n)
	}
	// Two saves close to one another: the second one waits its turn.
	f.savesInGame(two)
	f.plays(90 * time.Second)
	wantHead(t, svc, ndsKey, two)
	f.savesInGame(three)
	f.plays(5 * time.Minute)
	wantHead(t, svc, ndsKey, two)
	// The end of the game never waits.
	f.procs.set()
	f.tick()
	wantHead(t, svc, ndsKey, three)
	if n := f.openConflicts(); n != 0 || len(svc.Versions(ndsKey)) != 4 {
		t.Errorf("%d conflicts, %d versions", n, len(svc.Versions(ndsKey)))
	}
}

func TestASaveThatMovesDoesNotLeave(t *testing.T) {
	f, svc := inGame(t)
	for i := range 12 {
		f.savesInGame(synthtest.NDSSave("writing " + string(rune('a'+i))))
		f.plays(30 * time.Second)
	}
	wantHead(t, svc, ndsKey, progress1)
}

// The power goes during the game: what was saved a while ago is at the Service.
func TestThePowerGoesDuringTheGame(t *testing.T) {
	f, svc := inGame(t)
	f.savesInGame(progress2)
	f.plays(2 * time.Minute)
	if err := os.Remove(f.melonFile()); err != nil { // the disk with it
		t.Fatal(err)
	}
	wantHead(t, svc, ndsKey, progress2)
}

// Played on another device meanwhile: nothing is written under the game, both
// progresses are kept, and the player decides (INV-3, INV-4).
func TestAnotherDevicePlaysDuringTheGame(t *testing.T) {
	f, svc := inGame(t)
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	theirs := synthtest.NDSSave("on the console")
	retroWrite(t, b.melonFile(), theirs)
	b.sync()
	wantHead(t, svc, ndsKey, theirs)

	f.plays(3 * time.Minute)
	wantFile(t, f.melonFile(), progress1)
	mine := synthtest.NDSSave("on the PC, in the game")
	f.savesInGame(mine)
	f.plays(2 * time.Minute)
	wantFile(t, f.melonFile(), mine)
	wantHead(t, svc, ndsKey, theirs)
	if n := f.openConflicts(); n != 1 {
		t.Errorf("%d conflicts, want the choice of the player", n)
	}
}

// The player asked for another playthrough with the game open: what they save
// is still of the one they play.
func TestASaveInTheGameKeepsItsPlaythrough(t *testing.T) {
	f, svc := inGame(t)
	id := activeID(t, f.playthrough(newOne), ndsHash)
	mine := synthtest.NDSSave("the first one goes on")
	f.savesInGame(mine)
	f.plays(2 * time.Minute)
	wantHead(t, svc, ndsKey, mine)
	wantFile(t, f.melonFile(), mine)
	if head, ok := svc.Head(slotKey(ndsKey, id)); ok {
		t.Errorf("the other playthrough begins with %s", head)
	}
	f.procs.set()
	f.tick()
	f.sync()
	wantFile(t, f.melonFile(), nil)
	wantHead(t, svc, ndsKey, mine)
}

// Without the network, it waits in the queue and leaves when it is back.
func TestASaveInTheGameWithoutTheNetwork(t *testing.T) {
	f, svc := inGame(t)
	svc.Down()
	f.savesInGame(progress2)
	f.plays(2 * time.Minute)
	svc.Up()
	f.plays(2 * time.Minute)
	wantHead(t, svc, ndsKey, progress2)
	if it := f.sync()[melonItem]; it.State != daemon.StateUpToDate {
		t.Errorf("%+v", it)
	}
}
