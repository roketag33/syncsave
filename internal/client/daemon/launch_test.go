package daemon_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// Tests of story 4.3: the emulator seen starting by the loop, the launches
// of syncsave run and the measures of OKR-3 and OKR-4.

func (f *fixture) launch(req daemon.LaunchRequest) daemon.LaunchResult {
	f.t.Helper()
	res, err := f.ops.Launch(context.Background(), req)
	if err != nil {
		f.t.Fatal(err)
	}
	f.items(res.Sync)
	return res
}

// appReads is a read of the waiting launches by the application, which
// marks it present.
func (f *fixture) appReads() daemon.LaunchesResult {
	f.t.Helper()
	res, err := f.ops.Launches(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	if res.Launches == nil {
		f.t.Fatal("launches is null")
	}
	return res
}

func (f *fixture) launchWaits(id string) bool {
	f.t.Helper()
	st, err := f.ops.LaunchState(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	if st.LaunchID != id || st.Conflicts == nil || st.Waiting != (len(st.Conflicts) > 0) {
		f.t.Errorf("launch state %+v", st)
	}
	return st.Waiting
}

// archived reports whether the archive of a Version is in the versions
// folder of the state.
func (f *fixture) archived(id string) bool {
	_, err := os.Stat(filepath.Join(f.stateDir, "versions", strings.TrimPrefix(id, "sha256:")+".tar.zst"))
	return err == nil
}

// E04-REQ-96, E04-REQ-97, INV-3: Eden starts outside of syncsave run while
// the Service holds a newer Head: the loop fetches it at once (its archive
// is downloaded), writes nothing while Eden runs (behind, emulator_running,
// pending write) and opens the session of the game; the write happens once
// the loop sees Eden close.
func TestE04REQ096NoOverwriteWhileStartedEmulatorRuns(t *testing.T) {
	a, svc := synced(t)
	head := a.play("eden", synthtest.TitleA, "newer progress of the PC")
	a.sync()
	b := device2(t, svc, nil)
	b.tick() // the first tick of the process: the list of reference
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	changes := svc.Calls(http.MethodGet, "/v1/changes")

	b.procs.set("eden.exe")
	b.tick() // the loop sees Eden start
	// The feed is read (how many pages it takes is not the point); the
	// archive below is the proof of the fetch.
	if got := svc.Calls(http.MethodGet, "/v1/changes"); got <= changes {
		t.Fatal("the feed was not read when Eden started")
	}
	if !b.archived(head) {
		t.Error("the archive of the Head was not fetched when Eden started")
	}
	bb := b.binding("eden", synthtest.TitleA)
	if bb.State != daemon.StateBehind || bb.Cause != daemon.CauseEmulatorRunning || bb.PendingWrite == nil || *bb.PendingWrite != head {
		t.Errorf("while Eden runs: %s (%s), pending %v; want behind (emulator_running) with the Head pending", bb.State, bb.Cause, bb.PendingWrite)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if _, open := b.state().OpenSessions["eden"]; !open {
		t.Error("no session opened when Eden started")
	}

	b.clock.advance(time.Minute)
	b.tick() // Eden still runs: nothing is written
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))

	b.procs.set()
	b.tick() // Eden closed: the Head is written
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("after Eden closed: %s, want %s", got, head)
	}
	if bb := b.binding("eden", synthtest.TitleA); bb.PendingWrite != nil || bb.State != daemon.StateUpToDate {
		t.Errorf("Binding after the close %+v", bb)
	}
	if ss := b.state().Sessions; len(ss) != 1 || ss[0].Adapter != "eden" || ss[0].DurationMS == nil || *ss[0].DurationMS != 60_000 {
		t.Errorf("sessions after the close %+v, want one of 60 s", ss)
	}
}

// INV-3, E04-REQ-100 (follow-up review): a launch or a prepare whose caller
// left, or whose gate passed, writes nothing, even when the archive of the
// Head is already on this device: syncsave run gave up waiting for a busy
// Daemon and started the game, which the process list may not show. The
// Binding stays unverified; a prepare with its caller there writes it.
func TestE04REQ100PrepareAfterItsCallerLeftWritesNothing(t *testing.T) {
	a, svc := synced(t)
	head := a.play("eden", synthtest.TitleA, "newer progress of the PC")
	a.sync()
	b := device2(t, svc, nil)
	b.procs.set("eden.exe")
	b.prepare("eden") // Eden runs: the archive is fetched, nothing written
	if !b.archived(head) {
		t.Fatal("test data: the archive of the Head was not fetched")
	}
	b.procs.set() // Eden is not seen any more: only the gate protects
	before := snapshot(t, b.dir("eden", synthtest.TitleA))

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.ops.Launch(gone, daemon.LaunchRequest{Adapter: "eden"}); !errors.Is(err, context.Canceled) {
		t.Errorf("launch of a caller that left: %v, want context.Canceled", err)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))

	res, err := b.ops.Prepare(gone, "eden")
	if err != nil {
		t.Fatalf("prepare of a caller that left: %v", err)
	}
	if it := b.items(res)["eden/"+synthtest.TitleA]; it.Written || it.State != daemon.StateUnverified || it.Cause != daemon.CauseOffline {
		t.Errorf("prepare of a caller that left: %+v, want unverified (offline), nothing written", it)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))

	if it := b.prepare("eden")["eden/"+synthtest.TitleA]; !it.Written {
		t.Errorf("prepare with its caller there: %+v, want the Head written", it)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("after the prepare: %s, want %s", got, head)
	}
}

// E04-REQ-96: an emulator already running at the first tick of the process
// is no start; nor is the start of an emulator whose session a prepare
// opened (syncsave run fetched its Heads already).
func TestE04REQ096NoFetchWithoutAStart(t *testing.T) {
	_, svc := synced(t)
	b := device2(t, svc, nil)
	b.procs.set("eden.exe")
	changes := svc.Calls(http.MethodGet, "/v1/changes")
	b.tick()
	if got := svc.Calls(http.MethodGet, "/v1/changes"); got != changes {
		t.Errorf("the first tick read the feed %d times", got-changes)
	}
	if st := b.state(); len(st.OpenSessions) != 0 {
		t.Errorf("the first tick opened sessions %v", st.OpenSessions)
	}

	c := device2(t, svc, nil)
	c.tick()
	c.prepare("eden")
	opened := c.state().OpenSessions["eden"]
	c.procs.set("eden.exe")
	changes = svc.Calls(http.MethodGet, "/v1/changes")
	c.clock.advance(time.Second)
	c.tick()
	if got := svc.Calls(http.MethodGet, "/v1/changes"); got != changes {
		t.Errorf("the start after a prepare read the feed %d times", got-changes)
	}
	if got := c.state().OpenSessions["eden"]; got != opened {
		t.Errorf("session %q after the start, want %q from the prepare", got, opened)
	}
}

// E04-REQ-98: the loop saw Eden start, the game wrote its save, Eden
// closes: the Version is sent and the Binding is up to date.
func TestE04REQ098ClosedEmulatorSendsItsSave(t *testing.T) {
	f, svc := synced(t)
	f.tick()
	f.procs.set("eden.exe")
	f.tick() // start: nothing to fetch, nothing sent
	v := f.play("eden", synthtest.TitleA, "a game started outside of syncsave run")
	f.clock.advance(time.Minute)
	f.tick()
	if head, _ := svc.Head(keyA()); head == v {
		t.Fatal("sent while Eden runs")
	}
	f.procs.set()
	f.tick()
	if head, _ := svc.Head(keyA()); head != v {
		t.Fatalf("Head %s after the close, want %s", head, v)
	}
	if bb := f.binding("eden", synthtest.TitleA); bb.State != daemon.StateUpToDate {
		t.Errorf("Binding after the close: %s (%s)", bb.State, bb.Cause)
	}
}

// E04-REQ-99: the launch names its emulator by its executable, whatever
// the folder and the case; an executable of several Adapters (RetroArch)
// or of none prepares every emulator; an unknown adapter is refused.
func TestE04REQ099LaunchFindsTheEmulator(t *testing.T) {
	f, _ := synced(t)
	for _, c := range []struct {
		req  daemon.LaunchRequest
		want string
	}{
		{daemon.LaunchRequest{Executable: "eden.exe"}, "eden"},
		{daemon.LaunchRequest{Executable: `C:\Program Files\Eden Emu\EDEN.EXE`}, "eden"},
		{daemon.LaunchRequest{Executable: "/opt/Lichii Emu/Lichii.exe"}, "lichii"},
		{daemon.LaunchRequest{Executable: "eden"}, "eden"},
		{daemon.LaunchRequest{Executable: "retroarch.exe"}, ""},
		{daemon.LaunchRequest{Executable: "notepad.exe"}, ""},
		{daemon.LaunchRequest{}, ""},
		{daemon.LaunchRequest{Adapter: "lichii", Executable: "eden.exe"}, "lichii"},
	} {
		res := f.launch(c.req)
		if res.Adapter != c.want || res.Waiting || res.LaunchID != "" || res.Conflicts == nil {
			t.Errorf("%+v: %+v, want adapter %q without a wait", c.req, res, c.want)
		}
	}
	if _, err := f.ops.Launch(context.Background(), daemon.LaunchRequest{Adapter: "nope"}); codeOf(err) != daemon.CodeUnknownAdapter {
		t.Errorf("unknown adapter: %v", err)
	}
	// A launch of one emulator opens its session, as a prepare does.
	if _, open := f.state().OpenSessions["eden"]; !open {
		t.Error("no session for the launch of Eden")
	}
}

// E04-REQ-103, E04-REQ-104, INV-18: a Conflict open, the application open,
// "Later": the launch waits with the key of the Conflict, the application
// lists it, Later releases it; the folder keeps the version of this Device
// and the Conflict stays open.
func TestE04REQ103LaunchWaitsThenLaterReleases(t *testing.T) {
	_, b, svc, _, vB, id := twoDeviceConflict(t)
	b.appReads()
	res := b.launch(daemon.LaunchRequest{Executable: "eden.exe"})
	if !res.Waiting || res.LaunchID == "" || res.Adapter != "eden" || len(res.Conflicts) != 1 || res.Conflicts[0] != keyA() {
		t.Fatalf("launch %+v, want a wait on the Conflict of A", res)
	}
	list := b.appReads()
	if len(list.Launches) != 1 || list.Launches[0].LaunchID != res.LaunchID || !list.Launches[0].Waiting ||
		len(list.Launches[0].Conflicts) != 1 || list.Launches[0].Conflicts[0] != keyA() {
		t.Fatalf("launches read by the application %+v", list)
	}
	b.clock.advance(30 * time.Second)
	if !b.launchWaits(res.LaunchID) {
		t.Fatal("the launch stopped waiting before the choice")
	}
	b.later(id)
	if b.launchWaits(res.LaunchID) {
		t.Error("the launch still waits after Later")
	}
	if got := b.appReads(); len(got.Launches) != 0 {
		t.Errorf("launches after Later %+v", got)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vB {
		t.Errorf("the VM holds %s, want its own %s", got, vB)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || svc.Resolved(id) {
		t.Errorf("the Conflict was closed: %+v", cs)
	}

	// The next launch shows the postponed Conflict again.
	if again := b.launch(daemon.LaunchRequest{Adapter: "eden"}); !again.Waiting || len(again.Conflicts) != 1 {
		t.Errorf("launch after Later %+v, want the postponed Conflict to wait again", again)
	}
}

// E04-REQ-103: the choice of the player releases the launch once the
// chosen Version is written, before the game starts.
func TestE04REQ103ResolveReleasesTheLaunch(t *testing.T) {
	_, b, _, vA, _, _ := twoDeviceConflict(t)
	b.appReads()
	res := b.launch(daemon.LaunchRequest{Adapter: "eden"})
	if !res.Waiting {
		t.Fatalf("launch %+v", res)
	}
	b.resolve(vA)
	if b.launchWaits(res.LaunchID) {
		t.Error("the launch still waits after the choice")
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vA {
		t.Errorf("the VM holds %s after the choice, want %s", got, vA)
	}
}

// E04-REQ-105, INV-18: a Conflict open and no application (never read, or
// last read more than 65 s ago): nothing waits, the folder keeps the
// version of this Device, the Conflict stays open.
func TestE04REQ105NoApplicationNoWait(t *testing.T) {
	_, b, svc, _, vB, id := twoDeviceConflict(t)
	res := b.launch(daemon.LaunchRequest{Executable: "eden.exe"})
	if res.Waiting || res.LaunchID != "" || len(res.Conflicts) != 1 || res.Conflicts[0] != keyA() {
		t.Errorf("launch without the application %+v, want the Conflict reported without a wait", res)
	}
	b.appReads()
	b.clock.advance(daemon.AppPresence + time.Second)
	if res := b.launch(daemon.LaunchRequest{Executable: "eden.exe"}); res.Waiting {
		t.Errorf("launch 66 s after the last read of the application %+v", res)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vB {
		t.Errorf("the VM holds %s, want its own %s", got, vB)
	}
	if svc.Resolved(id) || len(svc.Conflicts(keyA())) != 1 {
		t.Error("the Conflict was closed")
	}
}

// E04-REQ-105: the application leaves during the wait: the launch is
// released 65 s after its last read; an application that stays still
// releases it after 10 minutes. A launch released by the application, or
// one the Daemon does not know, waits for nothing.
func TestE04REQ105WaitEnds(t *testing.T) {
	_, b, _, _, _, _ := twoDeviceConflict(t)
	b.appReads()
	res := b.launch(daemon.LaunchRequest{Adapter: "eden"})
	b.clock.advance(daemon.AppPresence)
	if !b.launchWaits(res.LaunchID) {
		t.Fatal("released at 65 s exactly")
	}
	b.clock.advance(time.Second)
	if b.launchWaits(res.LaunchID) {
		t.Error("still waiting 66 s after the last read of the application")
	}

	b.appReads()
	res = b.launch(daemon.LaunchRequest{Adapter: "eden"})
	for elapsed := time.Duration(0); elapsed < daemon.LaunchDecisionTimeout; elapsed += 30 * time.Second {
		b.clock.advance(30 * time.Second)
		b.appReads()
	}
	if !b.launchWaits(res.LaunchID) {
		t.Fatal("released before 10 minutes while the application stays")
	}
	b.clock.advance(time.Second)
	b.appReads()
	if b.launchWaits(res.LaunchID) {
		t.Error("still waiting after 10 minutes")
	}

	res = b.launch(daemon.LaunchRequest{Adapter: "eden"})
	if !res.Waiting {
		t.Fatalf("launch %+v", res)
	}
	if st, err := b.ops.ReleaseLaunch(context.Background(), res.LaunchID); err != nil || st.Waiting {
		t.Errorf("ReleaseLaunch = %+v, %v", st, err)
	}
	if b.launchWaits(res.LaunchID) || b.launchWaits("00000000000000000000000000000000") {
		t.Error("a released or unknown launch waits")
	}
}

// commitDelay makes the Service accept the next commit after arm 3 s after
// it is sent, on the simulated clock of the fixture; once only, so that the
// delay measured does not depend on how many commits a run makes.
type commitDelay struct {
	mu      sync.Mutex
	advance func()
}

func (c *commitDelay) arm(advance func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.advance = advance
}

func (c *commitDelay) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPost && req.URL.Path == "/v1/commits" {
		c.mu.Lock()
		advance := c.advance
		c.advance = nil
		c.mu.Unlock()
		if advance != nil {
			advance()
		}
	}
	return http.DefaultTransport.RoundTrip(req)
}

// E04-REQ-106 (OKR-4), INV-16: the Service accepts the Version 3 s after
// the emulator closed, on the monotonic clock: the delay is 3000 ms. (The
// catalogue of this test has no stability window.)
func TestE04REQ106UploadDelayOfThreeSeconds(t *testing.T) {
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for i := range cat.Adapters {
		cat.Adapters[i].StabilitySeconds = 0
	}
	svc := servicetest.New(t)
	f := newFixtureWith(t, cat)
	delay := &commitDelay{}
	f.httpClient = &http.Client{Transport: delay}
	f.reopen()
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	f.sync()
	if d := f.state().UploadDelays; len(d) != 0 {
		t.Fatalf("delays after a sync %+v, want none", d)
	}
	v := f.play("eden", synthtest.TitleA, "three seconds to the Service")
	delay.arm(func() { f.clock.advance(3 * time.Second) })
	if it := f.finish("eden")["eden/"+synthtest.TitleA]; !sent(it) {
		t.Fatalf("finish %+v", it)
	}
	d := f.state().UploadDelays
	if len(d) != 1 || d[0] != (state.UploadDelay{VersionID: v, DelayMS: 3000}) {
		t.Errorf("delays %+v, want 3000 ms for %s", d, v)
	}
}

// E04-REQ-107 (OKR-3): a session that needed nothing (prepare, game,
// finish, all sent) counts without intervention; one where the player
// decided a Conflict before the game does not.
func TestE04REQ107SessionWithoutIntervention(t *testing.T) {
	a, b, _, vA, _, _ := twoDeviceConflict(t)
	if ss := a.state().Sessions; len(ss) != 1 || !ss[0].Unattended || ss[0].Fetch != state.FetchOK || ss[0].Upload != state.UploadSent {
		t.Fatalf("session of the PC %+v, want one without intervention", ss)
	}
	if it := b.prepare("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict {
		t.Fatalf("prepare of the VM %+v, want conflict", it)
	}
	b.resolve(vA)
	b.clock.advance(time.Hour)
	b.finish("eden")
	ss := b.state().Sessions
	if len(ss) != 1 || ss[0].Unattended || ss[0].Fetch != state.FetchConflict || ss[0].Interrupted {
		t.Errorf("session of the VM %+v, want one with intervention (fetch conflict)", ss)
	}
	if ss[0].DurationMS == nil || *ss[0].DurationMS < 3_600_000 {
		t.Errorf("session length %v, want 1 h at least", ss[0].DurationMS)
	}
}
