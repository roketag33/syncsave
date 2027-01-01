package daemon_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// The mark over the game (play.go).

func markedGame(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	f, svc := melonAlone(t)
	f.packaging = releasesign.KindDesktop
	f.reopen()
	f.tick()
	f.procs.set("melonds.exe")
	f.tick()
	f.plays(time.Minute)
	return f, svc
}

func (f *fixture) notice() daemon.PlayNotice {
	f.t.Helper()
	res, err := f.ops.PlayState(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	if res.Notice == nil {
		return daemon.PlayNotice{}
	}
	return *res.Notice
}

func (f *fixture) shortcut(want string) {
	f.t.Helper()
	res, err := f.ops.SendPlayed(context.Background())
	if err != nil || res.Outcome != want {
		f.t.Errorf("the shortcut answers %q, %v, want %q", res.Outcome, err, want)
	}
}

func TestTheMarkKnowsTheEmulators(t *testing.T) {
	f, _ := markedGame(t)
	res, err := f.ops.PlayState(context.Background())
	if err != nil || !slices.Contains(res.Processes, "melonds.exe") || !slices.IsSorted(res.Processes) || res.Notice != nil {
		t.Errorf("%+v, %v", res, err)
	}
	// On a Mac, the application knows them too, and has no mark.
	mac := newFixture(t)
	mac.goos, mac.packaging = "darwin", releasesign.KindDesktop
	home := t.TempDir()
	mac.getenv = func(name string) string { return map[string]string{"HOME": home}[name] }
	mac.reopen()
	if res, err := mac.ops.PlayState(context.Background()); err != nil || !slices.Contains(res.Processes, "melonds") || res.Notice != nil {
		t.Errorf("on a Mac: %+v, %v", res, err)
	}
	// Without the application, nobody asks.
	other, _ := melonAlone(t)
	if res, err := other.ops.PlayState(context.Background()); err != nil || len(res.Processes) != 0 {
		t.Errorf("without the application: %+v, %v", res, err)
	}
}

func TestTheFirstSaveSentIsToldOnce(t *testing.T) {
	f, svc := markedGame(t)
	f.savesInGame(synthtest.NDSSave("one"))
	f.plays(90 * time.Second)
	first := f.notice()
	if first.Kind != daemon.PlayNoticeSent || first.ID == "" {
		t.Fatalf("after the first save sent: %+v", first)
	}
	f.plays(2 * time.Minute)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("two minutes later: %+v", n)
	}
	two := synthtest.NDSSave("two")
	f.savesInGame(two)
	f.plays(12 * time.Minute)
	wantHead(t, svc, ndsKey, two)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("after the second one: %+v", n)
	}
	// Another game: told again.
	f.procs.set()
	f.tick()
	f.plays(time.Minute)
	f.procs.set("melonds.exe")
	f.tick()
	f.plays(time.Minute)
	f.savesInGame(synthtest.NDSSave("three"))
	f.plays(12 * time.Minute)
	f.savesInGame(synthtest.NDSSave("four"))
	f.plays(75 * time.Second)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("the second save of the second game: %+v", n)
	}
}

func TestTheShortcutSendsTheLastSave(t *testing.T) {
	f, svc := markedGame(t)
	f.shortcut(daemon.PlayNothing)
	if n := len(svc.Versions(ndsKey)); n != 1 {
		t.Errorf("%d versions after a shortcut without a save", n)
	}
	// Right after the save, and again within the ten minutes of savedInGame.
	for _, name := range []string{"one", "two"} {
		f.plays(15 * time.Second)
		save := synthtest.NDSSave(name)
		f.savesInGame(save)
		f.shortcut(daemon.PlaySent)
		wantHead(t, svc, ndsKey, save)
		wantFile(t, f.melonFile(), save)
		f.shortcut(daemon.PlayNothing)
	}
	// The player knows: nothing more is said of what leaves by itself.
	f.plays(15 * time.Second)
	f.savesInGame(synthtest.NDSSave("three"))
	f.plays(12 * time.Minute)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("after the shortcut: %+v", n)
	}
	f.procs.set()
	f.shortcut(daemon.PlayNothing)
}

func TestTheShortcutWithoutTheNetwork(t *testing.T) {
	f, svc := markedGame(t)
	svc.Down()
	f.savesInGame(progress2)
	f.shortcut(daemon.PlayOffline)
	// Pressed again: it still waits.
	f.shortcut(daemon.PlayOffline)
	svc.Up()
	// Back online: what waited leaves now, and the player is told so once.
	f.shortcut(daemon.PlaySent)
	wantHead(t, svc, ndsKey, progress2)
	f.shortcut(daemon.PlayNothing)
}

// Another device played meanwhile: nothing is written under the game, and the
// choice waits in the application.
func TestTheShortcutWithAChoiceToMake(t *testing.T) {
	f, svc := markedGame(t)
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	retroWrite(t, b.melonFile(), synthtest.NDSSave("on the console"))
	b.sync()
	mine := synthtest.NDSSave("on the PC")
	f.savesInGame(mine)
	f.shortcut(daemon.PlayAttention)
	wantFile(t, f.melonFile(), mine)
	if n := f.openConflicts(); n != 1 {
		t.Errorf("%d conflicts", n)
	}
}

func TestTheReminderComesOncePerSilence(t *testing.T) {
	f, _ := markedGame(t)
	f.plays(43 * time.Minute)
	if n := f.notice(); n.Kind != "" {
		t.Fatalf("before 45 minutes: %+v", n)
	}
	f.plays(3 * time.Minute)
	first := f.notice()
	if first.Kind != daemon.PlayNoticeSilence {
		t.Fatalf("after 46 minutes: %+v", first)
	}
	f.plays(3 * time.Hour)
	if n := f.notice(); n != first {
		t.Errorf("three hours later: %+v, want the same %+v", n, first)
	}
	// A save, then another long silence.
	f.savesInGame(synthtest.NDSSave("at last"))
	f.plays(30 * time.Second)
	if n := f.notice(); n.Kind == daemon.PlayNoticeSilence {
		t.Errorf("after the save: %+v", n)
	}
	f.plays(40 * time.Minute)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("40 minutes after the save: %+v", n)
	}
	f.plays(7 * time.Minute)
	if n := f.notice(); n.Kind != daemon.PlayNoticeSilence || n.ID == first.ID {
		t.Errorf("the second silence: %+v, first %+v", n, first)
	}
	// The end of the game ends it.
	f.procs.set()
	f.tick()
	f.plays(30 * time.Second)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("after the game: %+v", n)
	}
}

// INV-16: neither the date of a file nor a sleep of the PC counts as time
// played.
func TestTheReminderCountsTimePlayedOnly(t *testing.T) {
	f, _ := markedGame(t)
	f.clock.advance(8 * time.Hour)
	f.tick()
	f.plays(time.Minute)
	if n := f.notice(); n.Kind != "" {
		t.Errorf("after a night asleep: %+v", n)
	}
	// An old date on a save just made is a save all the same.
	f.plays(40 * time.Minute)
	f.savesInGame(synthtest.NDSSave("dated from long ago"))
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(f.melonFile(), old, old); err != nil {
		t.Fatal(err)
	}
	f.plays(30 * time.Minute)
	if n := f.notice(); n.Kind == daemon.PlayNoticeSilence {
		t.Errorf("30 minutes after a save: %+v", n)
	}
}

// The first save of a game this device does not know yet: the player is not
// told that they did not save.
func TestTheReminderSeesTheSaveOfANewGame(t *testing.T) {
	f, _ := markedGame(t)
	f.plays(40 * time.Minute)
	dir := filepath.Dir(f.melonFile())
	retroWrite(t, filepath.Join(dir, "New game.nds"), synthtest.NDSROM("another invented DS game", 0))
	retroWrite(t, filepath.Join(dir, "New game.sav"), synthtest.NDSSave("a new game"))
	f.plays(20 * time.Minute)
	if n := f.notice(); n.Kind == daemon.PlayNoticeSilence {
		t.Errorf("after the first save of a new game: %+v", n)
	}
}
