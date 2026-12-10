package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
)

// Story 6.2: the console plays without network, sends at the power-off and
// catches up when the Wi-Fi comes back. Every scenario runs on a muOS
// console simulated under a temporary rootfs, with the fake Service.

const pcSRM = "Invented Game (USA).srm"

func muosKey() string { return "retroarch-snes9x/" + retroHash(retroROM) }

// offlineConsole is muosPair, then the console takes the progress of the PC
// in a prepare and plays: the Wi-Fi is read through wifi, down at first.
func offlineConsole(t *testing.T) (pc, console *fixture, save string, wifi *atomic.Bool, svc *servicetest.Service) {
	t.Helper()
	pc, console, save, s := muosPair(t)
	wifi = &atomic.Bool{}
	wifi.Store(true)
	console.networkUp = wifi.Load
	console.reopen()
	if it := console.prepare("retroarch")[muosKey()]; !it.Written {
		t.Fatalf("prepare: %+v", it)
	}
	return pc, console, save, wifi, s
}

// E06-REQ-34, E06-REQ-38, INV-3: the game is closed without network: the
// save waits as upload_pending and its file is never touched; the tick
// that sees the Wi-Fi come back sends it at once, without waiting for the
// 30 s of the retry, and the PC then fetches it.
func TestNoOverwriteMuOSOfflineExitThenWifiReturns(t *testing.T) {
	pc, console, save, wifi, svc := offlineConsole(t)
	wifi.Store(false)
	svc.Down()
	retroWrite(t, save, []byte("progress offline"))
	if it := console.finish("retroarch")[muosKey()]; it.State != daemon.StateUploadPending {
		t.Fatalf("finish offline: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress offline")) {
		t.Fatalf("save %q after the finish offline", got)
	}
	console.tick() // first reading of the Wi-Fi: down
	if q := console.state().Queue; len(q) != 1 {
		t.Fatalf("queue %+v, want the save waiting", q)
	}
	svc.Up()
	console.tick() // the Wi-Fi still down: the retry waits its 30 s
	if q := console.state().Queue; len(q) != 1 {
		t.Fatalf("queue %+v sent before the Wi-Fi", q)
	}
	console.clock.advance(12 * time.Second)
	wifi.Store(true)
	console.tick()
	st := console.state()
	if len(st.Queue) != 0 {
		t.Fatalf("queue %+v after the Wi-Fi came back", st.Queue)
	}
	// OKR-4: the delay counts from the exit, on the monotonic clock.
	if d := st.UploadDelays; len(d) == 0 || d[len(d)-1].Interrupted || d[len(d)-1].DelayMS < 12_000 || d[len(d)-1].DelayMS >= 30_000 {
		t.Errorf("delays %+v, want about 12 s", d)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress offline")) {
		t.Errorf("save %q after the upload", got)
	}
	pc.sync()
	if got := pc.retroRead("Snes9x", pcSRM); !bytes.Equal(got, []byte("progress offline")) {
		t.Errorf("PC save %q, want the progress of the console", got)
	}
}

// INV-3, INV-4: while the console played offline, the PC sent newer
// progress; the catch-up at the next start opens a Conflict and writes
// nothing into the save of the console.
func TestNoOverwriteMuOSCatchUpOpensAConflict(t *testing.T) {
	pc, console, save, _, svc := offlineConsole(t)
	svc.Down()
	retroWrite(t, save, []byte("progress offline"))
	console.finish("retroarch")
	svc.Up()
	pc.retroPlay("Snes9x", pcSRM, []byte("newer progress of the PC"))
	if it := pc.sync()[muosKey()]; !sent(it) {
		t.Fatalf("PC: %+v", it)
	}
	console.reopen() // the next start
	res, err := console.ops.CatchUp(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if it := console.items(res)[muosKey()]; it.State != daemon.StateConflict || it.Written {
		t.Fatalf("catch-up: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress offline")) {
		t.Errorf("save %q after the catch-up", got)
	}
	noFileLeftovers(t, filepath.Dir(save))
}

// INV-3, AD-07: RetroArch runs when a newer Head arrives: the write waits
// (emulator_running) and the save stays as it is.
func TestNoOverwriteMuOSWhileRetroArchRuns(t *testing.T) {
	pc, console, save, _, _ := offlineConsole(t)
	console.procs.set("retroarch")
	console.tick() // RetroArch is seen running
	pc.retroPlay("Snes9x", pcSRM, []byte("newer progress of the PC"))
	pc.sync()
	it := console.sync()[muosKey()]
	if it.Written || it.Cause != daemon.CauseEmulatorRunning {
		t.Fatalf("sync while RetroArch runs: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress of the PC")) {
		t.Errorf("save %q while RetroArch runs", got)
	}
	// E06-REQ-42: a process list that cannot be read counts as RetroArch
	// running: still nothing written.
	console.procs.set()
	console.procs.fail(errors.New("access denied"))
	console.clock.advance(time.Minute)
	console.tick()
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress of the PC")) {
		t.Errorf("save %q with an unreadable process list", got)
	}
	// RetroArch closed: the write waiting is done.
	console.procs.fail(nil)
	for range 3 {
		console.clock.advance(time.Minute)
		console.tick()
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("newer progress of the PC")) {
		t.Errorf("save %q once RetroArch closed, want the newer progress of the PC", got)
	}
}

// E06-REQ-41 on the muOS tree: the SRAM is rewritten during the stability
// window: nothing is sent until it is stable, then the stable version is.
func TestNoOverwriteMuOSUnstableSaveWaits(t *testing.T) {
	_, console, save, _, svc := offlineConsole(t)
	retroWrite(t, save, []byte("half written"))
	console.clock.onSleep = func() { retroWrite(t, save, []byte("fully written")) }
	puts := svc.Puts()
	it := console.finish("retroarch")[muosKey()]
	if sent(it) || it.Cause != daemon.CauseUnstable {
		t.Fatalf("finish during the rewrite: %+v, want unstable", it)
	}
	console.clock.onSleep = nil
	if svc.Puts() != puts {
		t.Fatal("an archive was sent before the save was stable")
	}
	console.clock.advance(time.Minute)
	console.tick()
	if head, _ := svc.Head(it.Key); head != fileVersion(t, []byte("fully written")) {
		t.Errorf("Head %s, want the stable version", head)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("fully written")) {
		t.Errorf("save %q", got)
	}
}

// INV-3: the Service applies the commit sent at the power-off but the
// answer is lost. At the next start the entry is still queued or accepted;
// the resend is accepted once: the Head is that Version, kept once, with
// no Conflict and nothing half written.
func TestNoOverwriteMuOSCommitAnswerLost(t *testing.T) {
	_, console, save, _, svc := offlineConsole(t)
	content := []byte("progress before the power-off")
	retroWrite(t, save, content)
	v := fileVersion(t, content)
	svc.LoseNextCommitResponse()
	it := console.finish("retroarch")[muosKey()]
	key := it.Key
	if head, _ := svc.Head(key); head != v {
		t.Fatalf("Head %s, want the commit applied by the Service", head)
	}
	console.reopen() // the next start
	if q := console.state().Queue; len(q) > 1 || (len(q) == 1 && q[0].VersionID != v) {
		t.Fatalf("queue %+v, want the entry of %s or nothing", q, v)
	}
	if it := console.sync()[muosKey()]; it.State != daemon.StateUpToDate && !sent(it) {
		t.Fatalf("sync at the next start: %+v", it)
	}
	if q := console.state().Queue; len(q) != 0 {
		t.Errorf("queue %+v after the resend", q)
	}
	if head, _ := svc.Head(key); head != v {
		t.Errorf("Head %s, want %s", head, v)
	}
	n := 0
	for _, id := range svc.Versions(key) {
		if id == v {
			n++
		}
	}
	if n != 1 || len(svc.Conflicts(key)) != 0 {
		t.Errorf("Version kept %d times, conflicts %+v", n, svc.Conflicts(key))
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, content) {
		t.Errorf("save %q", got)
	}
	noFileLeftovers(t, filepath.Dir(save))
}

// INV-3, E06-REQ-36: the upload at the power-off fails in the middle (the
// Service answers an error): the save stays, the queue keeps it for the
// next start.
func TestNoOverwriteMuOSUploadCutAtShutdown(t *testing.T) {
	_, console, save, _, svc := offlineConsole(t)
	retroWrite(t, save, []byte("progress before the power-off"))
	svc.FailNextCommit(http.StatusServiceUnavailable, "")
	it := console.finish("retroarch")[muosKey()]
	if sent(it) {
		t.Fatalf("finish with a failed commit: %+v", it)
	}
	if got, _ := os.ReadFile(save); !bytes.Equal(got, []byte("progress before the power-off")) {
		t.Errorf("save %q", got)
	}
	if q := console.state().Queue; len(q) != 1 {
		t.Errorf("queue %+v, want the save kept", q)
	}
	console.reopen() // the next start
	if it := console.sync()[muosKey()]; !sent(it) {
		t.Errorf("sync at the next start: %+v", it)
	}
}

// OKR-4: a save that waits across a restart has no measured delay: it is
// interrupted.
func TestOfflineDelayInterruptedByARestart(t *testing.T) {
	_, console, save, _, svc := offlineConsole(t)
	svc.Down()
	retroWrite(t, save, []byte("progress offline"))
	console.finish("retroarch")
	svc.Up()
	console.reopen()
	console.tick()
	st := console.state()
	if len(st.Queue) != 0 {
		t.Fatalf("queue %+v", st.Queue)
	}
	if d := st.UploadDelays; len(d) == 0 || !d[len(d)-1].Interrupted {
		t.Errorf("delays %+v, want the last one interrupted", d)
	}
}

// OKR-3: a session during which the player synchronised by hand is not
// unattended; the catch-up of a start marks nothing.
func TestManualSyncMakesTheSessionAttended(t *testing.T) {
	_, console, save, _, _ := offlineConsole(t)
	console.sync()
	if m := console.state().ManualSessions; !m["retroarch"] {
		t.Fatalf("manual sessions %v after Sync", m)
	}
	retroWrite(t, save, []byte("progress of the console")) // not a shrink of the 18 bytes of the PC (E02-REQ-35)
	console.finish("retroarch")
	st := console.state()
	if ss := st.Sessions; len(ss) == 0 || ss[len(ss)-1].Unattended {
		t.Errorf("sessions %+v, want the last one attended", ss)
	}
	if len(st.ManualSessions) != 0 {
		t.Errorf("manual sessions %v after the finish", st.ManualSessions)
	}

	if it := console.prepare("retroarch")[muosKey()]; it.State != daemon.StateUpToDate {
		t.Fatalf("prepare: %+v", it)
	}
	if _, err := console.ops.CatchUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := console.state().ManualSessions; len(m) != 0 {
		t.Fatalf("manual sessions %v after the catch-up", m)
	}
	retroWrite(t, save, []byte("more progress of the console"))
	console.finish("retroarch")
	if ss := console.state().Sessions; len(ss) == 0 || !ss[len(ss)-1].Unattended {
		t.Errorf("sessions %+v, want the last one unattended", ss)
	}
}

// E06-REQ-38: without a reading of the network, or at its first reading,
// nothing is retried before the 30 s.
func TestNetworkFirstReadingIsNoRise(t *testing.T) {
	_, console, save, wifi, svc := offlineConsole(t)
	svc.Down()
	retroWrite(t, save, []byte("progress offline"))
	console.finish("retroarch")
	svc.Up()
	wifi.Store(true)
	console.tick() // the first reading is up: no rise
	if q := console.state().Queue; len(q) != 1 {
		t.Fatalf("queue %+v sent at the first reading", q)
	}
	console.clock.advance(30 * time.Second)
	console.tick()
	if q := console.state().Queue; len(q) != 0 {
		t.Fatalf("queue %+v after 30 s", q)
	}
}
