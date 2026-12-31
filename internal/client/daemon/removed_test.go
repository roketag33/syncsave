package daemon_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// deleteMelon deletes the save of the DS game, as the player does.
func (f *fixture) deleteMelon() {
	f.t.Helper()
	if err := os.Remove(f.melonFile()); err != nil {
		f.t.Fatal(err)
	}
}

// wantMelon checks the state of the DS game after a synchronisation, and the
// one the status gives.
func (f *fixture) wantMelon(it daemon.SyncItem, state, cause string) {
	f.t.Helper()
	if it.State != state || it.Cause != cause || it.Written {
		f.t.Errorf("synchronisation: %+v, want %s (%s)", it, state, cause)
	}
	if sb := findStatus(f.status(), it.Key, "melonds"); sb == nil || sb.State != state || sb.Cause != cause {
		f.t.Errorf("status: %+v, want %s (%s)", sb, state, cause)
	}
}

func (f *fixture) attention() string {
	f.t.Helper()
	res, err := f.ops.Launches(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res.Attention
}

// Deleting a game is no failure: nothing is told, nothing waits, nothing is
// written in its place nor deleted elsewhere. Put back, the save goes on from
// its base.
func TestADeletedSaveIsNoFailure(t *testing.T) {
	f, svc := melonAlone(t)
	quiet := f.attention()
	f.deleteMelon()
	if sb := findStatus(f.status(), ndsKey, "melonds"); sb == nil || sb.State != daemon.StateBehind || sb.Cause != daemon.CauseSaveRemoved {
		t.Errorf("before the synchronisation: %+v", sb)
	}
	it := f.sync()[melonItem]
	f.wantMelon(it, daemon.StateBehind, daemon.CauseSaveRemoved)
	if it.Error != "" {
		t.Errorf("an error is told: %q", it.Error)
	}
	f.clock.advance(6 * time.Minute)
	if f.attention() != quiet {
		t.Error("a deleted save wakes the application")
	}
	wantHead(t, svc, ndsKey, progress1)

	// The game goes on elsewhere: it does not come back by itself.
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	retroWrite(t, b.melonFile(), progress2)
	b.sync()
	wantHead(t, svc, ndsKey, progress2)
	f.wantMelon(f.sync()[melonItem], daemon.StateBehind, daemon.CauseSaveRemoved)
	wantFile(t, f.melonFile(), nil)

	retroWrite(t, f.melonFile(), progress1)
	if it := f.sync()[melonItem]; it.State != daemon.StateUpToDate || !it.Written {
		t.Errorf("put back: %+v", it)
	}
	wantFile(t, f.melonFile(), progress2)
	if n := f.openConflicts(); n != 0 {
		t.Errorf("%d useless questions", n)
	}
}

// What is played after a deletion follows the last progress of the account.
func TestASavePlayedAgainAfterItsDeletionIsSent(t *testing.T) {
	f, svc := melonAlone(t)
	f.deleteMelon()
	f.sync()
	retroWrite(t, f.melonFile(), progress2)
	if it := f.sync()[melonItem]; !sent(it) {
		t.Errorf("%+v", it)
	}
	wantHead(t, svc, ndsKey, progress2)
	if n := f.openConflicts(); n != 0 {
		t.Errorf("%d useless questions", n)
	}
}

// The card of the save is out: that stays a problem.
func TestASaveWhoseDiskIsAwayStaysAFailure(t *testing.T) {
	f, _ := melonAlone(t)
	f.disk = "card"
	f.sync()
	f.deleteMelon()
	f.disk = "console"
	f.wantMelon(f.sync()[melonItem], daemon.StateFailed, daemon.CauseSaveAbsent)
}

// A progress not sent yet leaves although its save was deleted since; until
// then, the account does not have it, and the state says so.
func TestADeletedSaveStillSendsWhatWaits(t *testing.T) {
	f, svc := melonAlone(t)
	svc.Down()
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	f.deleteMelon()
	f.wantMelon(f.sync()[melonItem], daemon.StateUploadPending, "")
	svc.Up()
	f.wantMelon(f.sync()[melonItem], daemon.StateBehind, daemon.CauseSaveRemoved)
	wantHead(t, svc, ndsKey, progress2)
}

// Without the Service, a prepare leaves a deleted save as it is: there is
// nothing to check before the game.
func TestADeletedSaveBeforeAGame(t *testing.T) {
	f, svc := melonAlone(t)
	f.deleteMelon()
	svc.Down()
	f.wantMelon(f.prepare("melonds")[melonItem], daemon.StateBehind, daemon.CauseSaveRemoved)
}

// The player deletes the save, then asks for another playthrough while the
// emulator runs: it waits, without a failure, and comes once it is closed.
func TestAPlaythroughAskedAfterADeletedSaveWaits(t *testing.T) {
	f, _ := melonAlone(t)
	f.playthrough(newOne)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	f.deleteMelon()
	f.sync()
	f.procs.set("melonds.exe")
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	if b := f.binding("melonds", ndsHash); b.State != daemon.StateBehind || b.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("while it runs: %s (%s)", b.State, b.Cause)
	}
	wantFile(t, f.melonFile(), nil)
	f.procs.set()
	f.sync()
	wantFile(t, f.melonFile(), progress1)
}
