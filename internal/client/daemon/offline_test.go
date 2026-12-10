package daemon_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// Story 6.2: the console plays without network, sends at the power-off and
// catches up when the Wi-Fi comes back. Every scenario runs on a muOS
// console simulated under a temporary rootfs, with the fake Service.

const pcSRM = "Invented Game (USA).srm"

func muosKey() string { return "retroarch-snes9x/" + retroHash(retroROM) }

// offlineConsole is muosPair, then the console takes the progress of the PC
// in a prepare and plays: the Wi-Fi is read through wifi, down at first.
func offlineConsole(t *testing.T) (pc, console *fixture, save string, wifi *atomic.Bool, svc interface {
	Down()
	Up()
	FailNextCommit(int, string)
}) {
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
	retroWrite(t, save, []byte("progress"))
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
	retroWrite(t, save, []byte("more progress"))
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
