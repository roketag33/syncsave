package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func (f *fixture) prepare(adapter string) map[string]daemon.SyncItem {
	f.t.Helper()
	res, err := f.ops.Prepare(context.Background(), adapter)
	if err != nil {
		f.t.Fatal(err)
	}
	return f.items(res)
}

// device2 is a second Device of the Player of svc (token Token2, named VM):
// Eden only, profile B, with the folder of TitleA holding files (nil: an
// empty folder, a game launched once and never saved).
func device2(t *testing.T, svc *servicetest.Service, files map[string]string) *fixture {
	t.Helper()
	f := newFixture(t)
	f.profile = synthtest.ProfileB
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, files)
	f.enrollToken(svc, servicetest.Token2)
	f.scan()
	return f
}

// codeOf is the code of an operation error, "" for another error.
func codeOf(err error) string {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		return oe.Code
	}
	return ""
}

// E02-REQ-43, E02-REQ-45, INV-14, E02-REQ-55: a second Device prepares the
// game: it downloads the Head sent by the first one, verifies it and
// writes it under its own profile, through the changes feed, never the
// list of the Saves; no folder of another profile is created.
func TestPrepareFetchesTheHeadOfAnotherDevice(t *testing.T) {
	a, svc := synced(t)
	head, _ := svc.Head(keyA())
	b := device2(t, svc, nil)
	if svc.Calls("GET", "/v1/saves") != 0 {
		t.Fatal("test setup: a list of the Saves")
	}

	items := b.prepare("eden")
	it := items["eden/"+synthtest.TitleA]
	if it.State != daemon.StateUpToDate || !it.Written || it.Action != daemon.ActionFetch || it.ProfileID != synthtest.ProfileB || it.Head != head {
		t.Fatalf("prepare: %+v", it)
	}
	if len(items) != 1 {
		t.Errorf("items %+v, want the Binding of TitleA only", items)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("B holds %s, want %s", got, head)
	}
	if got := readFile(t, filepath.Join(b.dir("eden", synthtest.TitleA), "save.bin")); got != readFile(t, filepath.Join(a.dir("eden", synthtest.TitleA), "save.bin")) {
		t.Errorf("save.bin of B: %q", got)
	}
	for _, p := range []string{
		filepath.Join(b.appdata, "eden", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileA),
		filepath.Join(b.appdata, "eden", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileB, synthtest.TitleB),
		filepath.Join(b.appdata, "lichii"),
	} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("prepare created a folder: %v", err)
		}
	}
	if n := svc.Calls("GET", "/v1/blobs/"+head); n != 1 {
		t.Errorf("%d downloads of the Head, want 1", n)
	}
	if n := svc.Calls("GET", "/v1/saves"); n != 0 {
		t.Errorf("%d lists of the Saves during prepare, want 0", n)
	}
	st := b.state()
	if st.ChangesCursor == "" || st.OpenSessions["eden"] != state.FetchOK {
		t.Errorf("cursor %q, open sessions %v", st.ChangesCursor, st.OpenSessions)
	}
	if bb := b.binding("eden", synthtest.TitleA); bb.BaseVersionID == nil || *bb.BaseVersionID != head || bb.State != daemon.StateUpToDate {
		t.Errorf("Binding %+v", bb)
	}
	if len(b.clock.slept) != 0 {
		t.Errorf("prepare waited a stability window: %v", b.clock.slept)
	}
	noLeftovers(t, b.dir("eden", synthtest.TitleA))
}

// E02-REQ-44, INV-9: the Service refuses the connection: the prepared
// Bindings are unverified (cause offline), nothing is written, and the
// fetch of the session is unverified.
func TestPrepareOfflineIsUnverified(t *testing.T) {
	f, svc := synced(t)
	svc.SetHead(keyA(), "sha256:"+strings.Repeat("d", 64))
	svc.Down()
	before := snapshot(t, f.appdata)
	items := f.prepare("eden")
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		it := items["eden/"+title]
		if it.State != daemon.StateUnverified || it.Cause != daemon.CauseOffline || it.Written {
			t.Errorf("eden %s: %+v, want unverified (offline)", title, it)
		}
	}
	sameTree(t, before, snapshot(t, f.appdata))
	if got := f.state().OpenSessions["eden"]; got != state.FetchUnverified {
		t.Errorf("fetch of the session %q", got)
	}
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if b.Adapter == "eden" && (b.State != daemon.StateUnverified || b.Cause != daemon.CauseOffline) {
				t.Errorf("status of eden %s: %+v", s.Key.TitleID, b)
			}
		}
	}
}

// E02-REQ-44: a Service that takes the connection and never answers: the
// prepare gives up when the gate elapses (50 ms here), not after the time
// limit of a call, and the Bindings are unverified.
func TestPrepareGateGivesUp(t *testing.T) {
	f, svc := synced(t)
	f.gateTimeout = 50 * time.Millisecond
	f.reopen()
	svc.Hang()
	before := snapshot(t, f.appdata)
	start := time.Now()
	items := f.prepare("eden")
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("prepare took %v with a gate of 50 ms", d)
	}
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		if it := items["eden/"+title]; it.State != daemon.StateUnverified || it.Cause != daemon.CauseOffline || it.Written {
			t.Errorf("eden %s: %+v, want unverified (offline)", title, it)
		}
	}
	sameTree(t, before, snapshot(t, f.appdata))
	svc.Up()
}

// E02-REQ-46, INV-17: first reconciliation with the same content as the
// Head: the Head becomes the base, nothing is sent, no Conflict.
func TestPrepareIdenticalContentNeedsNoConflict(t *testing.T) {
	_, svc := synced(t)
	head, _ := svc.Head(keyA())
	puts, commits := svc.Puts(), svc.Commits()
	b := device2(t, svc, map[string]string{"save.bin": "progress of game A", "meta/system.dat": "game A metadata"})
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Fatalf("test data: B holds %s, want the Head %s", got, head)
	}
	before := snapshot(t, b.appdata)
	it := b.prepare("eden")["eden/"+synthtest.TitleA]
	if it.State != daemon.StateUpToDate || it.Written || it.Action != daemon.ActionNothing {
		t.Errorf("prepare: %+v", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	if bb := b.binding("eden", synthtest.TitleA); bb.BaseVersionID == nil || *bb.BaseVersionID != head {
		t.Errorf("base %v, want %s", bb.BaseVersionID, head)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 0 {
		t.Errorf("conflicts %+v", cs)
	}
	if svc.Puts() != puts || svc.Commits() != commits {
		t.Errorf("%d archives and %d commits, want none more", svc.Puts()-puts, svc.Commits()-commits)
	}
}

// E02-REQ-47, INV-17, INV-3: first reconciliation with another content:
// the Version of B goes with no base, the Service opens a Conflict with
// two Versions, nothing is written over.
func TestPrepareDifferentContentOpensConflict(t *testing.T) {
	_, svc := synced(t)
	head, _ := svc.Head(keyA())
	b := device2(t, svc, map[string]string{"save.bin": "older progress kept on the VM"})
	mine := b.idOf("eden", synthtest.TitleA)
	before := snapshot(t, b.appdata)
	it := b.prepare("eden")["eden/"+synthtest.TitleA]
	if it.State != daemon.StateConflict || it.Written || it.Action != daemon.ActionConflict || it.ConflictID == "" {
		t.Errorf("prepare: %+v", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != head || cs[0].Incoming != mine || cs[0].ID != it.ConflictID {
		t.Errorf("Service conflicts %+v", cs)
	}
	if bb := b.binding("eden", synthtest.TitleA); bb.BaseVersionID != nil || bb.ConflictVersionID == nil || *bb.ConflictVersionID != mine {
		t.Errorf("Binding %+v", bb)
	}
	if got := b.state().OpenSessions["eden"]; got != state.FetchConflict {
		t.Errorf("fetch of the session %q", got)
	}
}

// E02-REQ-43: an archive that does not match its id is never written: the
// Binding stays behind (fetch_invalid), no file is left in the versions
// folder; the next synchronisation downloads it again.
func TestFetchedArchiveIsVerified(t *testing.T) {
	_, svc := synced(t)
	head, _ := svc.Head(keyA())
	b := device2(t, svc, nil)
	svc.CorruptNextBlob()
	before := snapshot(t, b.appdata)
	it := b.prepare("eden")["eden/"+synthtest.TitleA]
	if it.State != daemon.StateBehind || it.Cause != daemon.CauseFetchInvalid || it.Written || it.Head != head {
		t.Errorf("corrupt archive: %+v, want behind (fetch_invalid)", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	if entries, err := os.ReadDir(filepath.Join(b.stateDir, "versions")); err == nil && len(entries) != 0 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("versions folder after a refused download: %v", names)
	}
	if got := b.state().OpenSessions["eden"]; got != state.FetchFailed {
		t.Errorf("fetch of the session %q", got)
	}
	if it := b.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateUpToDate || !it.Written {
		t.Errorf("next sync: %+v", it)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("B holds %s, want %s", got, head)
	}
}

// E02-REQ-55, AD-17: the loop polls the changes feed every PollEvery of
// the monotonic clock: a Head sent by the other Device arrives without a
// command, with no list of the Saves.
func TestTickPollsTheChangesFeed(t *testing.T) {
	a, svc := synced(t)
	b := device2(t, svc, nil)
	b.prepare("eden")
	cursor := b.state().ChangesCursor
	newA := a.play("eden", synthtest.TitleA, "played on the PC")
	if !sent(a.sync()["eden/"+synthtest.TitleA]) {
		t.Fatal("test setup: the PC did not send its Version")
	}
	calls := svc.Calls("GET", "/v1/changes")
	b.clock.advance(daemon.DefaultPollEvery - time.Minute)
	b.tick()
	if svc.Calls("GET", "/v1/changes") != calls {
		t.Fatal("the feed was polled before PollEvery")
	}
	if got := b.idOf("eden", synthtest.TitleA); got == newA {
		t.Fatal("written before the poll")
	}
	b.clock.advance(time.Minute)
	b.tick()
	if svc.Calls("GET", "/v1/changes") != calls+1 {
		t.Errorf("%d polls of the feed, want 1", svc.Calls("GET", "/v1/changes")-calls)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != newA {
		t.Errorf("B holds %s after the poll, want %s", got, newA)
	}
	if got := b.state().ChangesCursor; got == cursor || got == "" {
		t.Errorf("cursor %q, was %q", got, cursor)
	}
	if n := svc.Calls("GET", "/v1/saves"); n != 0 {
		t.Errorf("%d lists of the Saves, want 0", n)
	}
}

// AD-17: the desktop application asks every minute whether there is news, and
// synchronises only then; never during a game, and no other Daemon does.
func TestTheDesktopAsksForNews(t *testing.T) {
	for _, desktop := range []bool{true, false} {
		a, svc := synced(t)
		b := device2(t, svc, nil)
		if desktop {
			b.packaging = daemon.PackagingDesktop
			b.reopen()
		}
		b.sync()
		b.tick()
		lists := func() int { return svc.Calls("GET", "/v1/changes") }
		quiet := lists()
		cursor := b.state().ChangesCursor
		b.clock.advance(daemon.DefaultPeekEvery - time.Second)
		b.tick()
		if lists() != quiet {
			t.Fatal("asked too early")
		}
		b.clock.advance(time.Second)
		b.tick()
		b.tick()
		want := quiet
		if desktop {
			want++
		}
		if lists() != want || b.state().ChangesCursor != cursor {
			t.Errorf("desktop %v: asked %d times without news, want %d", desktop, lists()-quiet, want-quiet)
		}

		news := a.play("eden", synthtest.TitleA, "played on the console")
		if !sent(a.sync()["eden/"+synthtest.TitleA]) {
			t.Fatal("test setup: nothing sent")
		}
		b.clock.advance(daemon.DefaultPeekEvery)
		b.tick()
		if got := b.idOf("eden", synthtest.TitleA); (got == news) != desktop {
			t.Errorf("desktop %v: a minute later it holds %s, sent %s", desktop, got, news)
		}

		b.procs.set("dolphin.exe")
		b.tick()
		asked := lists()
		b.clock.advance(5 * daemon.DefaultPeekEvery)
		b.tick()
		if lists() != asked {
			t.Errorf("desktop %v: asked during a game", desktop)
		}
	}
}

// E02-REQ-43, AD-17: a game first bound during an offline run is not known
// to the Service on this device yet; the next online run asks for the full
// feed despite its cursor, so the Head another Device sent long before
// arrives.
func TestSaveBoundOfflineGetsItsHead(t *testing.T) {
	_, svc := synced(t)
	keyB := keyA()
	keyB.TitleID = synthtest.TitleB
	headB, ok := svc.Head(keyB)
	if !ok {
		t.Fatal("test setup: no Head of game B")
	}
	b := device2(t, svc, nil)
	if it := b.sync()["eden/"+synthtest.TitleA]; !it.Written {
		t.Fatalf("test setup: first sync of B %+v", it)
	}
	if b.state().ChangesCursor == "" {
		t.Fatal("test setup: no cursor after the first sync")
	}

	svc.Down()
	synthtest.SwitchSave(t, b.appdata, "eden", synthtest.ProfileB, synthtest.TitleB, nil)
	if it, ok := b.sync()["eden/"+synthtest.TitleB]; !ok || it.Written {
		t.Fatalf("offline sync of game B: %+v (bound %v)", it, ok)
	}
	svc.Up()
	it := b.sync()["eden/"+synthtest.TitleB]
	if it.State != daemon.StateUpToDate || !it.Written || it.Head != headB {
		t.Errorf("online sync of game B: %+v, want %s written", it, headB)
	}
	if got := b.idOf("eden", synthtest.TitleB); got != headB {
		t.Errorf("B holds %s for game B, want %s", got, headB)
	}
	if n := svc.Calls("GET", "/v1/saves"); n != 0 {
		t.Errorf("%d lists of the Saves, want 0", n)
	}
}

// E02-REQ-44, E02-REQ-41: an unverified Binding is verified again by the
// loop retryEvery after the prepare, with no command; the Head then
// arrives.
func TestUnverifiedIsRetried(t *testing.T) {
	_, svc := synced(t)
	head, _ := svc.Head(keyA())
	b := device2(t, svc, nil)
	svc.Down()
	if it := b.prepare("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateUnverified || it.Written {
		t.Fatalf("offline prepare: %+v", it)
	}
	svc.Up()
	b.clock.advance(29 * time.Second)
	b.tick()
	if bb := b.binding("eden", synthtest.TitleA); bb.State != daemon.StateUnverified {
		t.Fatalf("tried again before retryEvery: %+v", bb)
	}
	b.clock.advance(time.Second)
	b.tick()
	if bb := b.binding("eden", synthtest.TitleA); bb.State != daemon.StateUpToDate || bb.BaseVersionID == nil || *bb.BaseVersionID != head {
		t.Errorf("after the retry: %+v", bb)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("B holds %s, want %s", got, head)
	}
}

// INV-3: a change of B not sent yet meets a newer Head: prepare never
// writes over it. While Eden runs, the change is not sent (local_changes,
// emulator_running); once Eden is closed it is sent and the Service keeps
// both Versions in a Conflict.
func TestNoOverwriteUnsentChangeOnPrepare(t *testing.T) {
	a, svc := synced(t)
	b := device2(t, svc, nil)
	b.prepare("eden")
	vault := len(b.binding("eden", synthtest.TitleA).Vault)
	newA := a.play("eden", synthtest.TitleA, "played on the PC")
	a.sync()
	mine := b.play("eden", synthtest.TitleA, "played on the VM, not sent")
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	puts := svc.Puts()

	b.procs.set("eden.exe")
	it := b.prepare("eden")["eden/"+synthtest.TitleA]
	if it.State != daemon.StateLocalChanges || it.Cause != daemon.CauseEmulatorRunning || it.Written {
		t.Errorf("Eden running: %+v, want local_changes (emulator_running)", it)
	}
	if svc.Puts() != puts {
		t.Error("sent while Eden runs")
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))

	b.procs.set()
	it = b.prepare("eden")["eden/"+synthtest.TitleA]
	if it.State != daemon.StateConflict || it.Written {
		t.Errorf("Eden closed: %+v, want conflict", it)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if got := b.idOf("eden", synthtest.TitleA); got != mine {
		t.Errorf("B holds %s, want its own %s", got, mine)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != newA || cs[0].Incoming != mine {
		t.Errorf("Service conflicts %+v", cs)
	}
	if n := len(b.binding("eden", synthtest.TitleA).Vault); n != vault {
		t.Errorf("vault grew from %d to %d: something was replaced", vault, n)
	}
}

// OKR-3: a session from prepare to finish in one process: fetch ok, the
// Version sent, 2 h measured on the monotonic clock, no intervention. A
// finish without prepare has no fetch nor duration; an upload left in the
// queue is pending.
func TestSessionIsRecorded(t *testing.T) {
	a, svc := synced(t)
	b := device2(t, svc, nil)
	if it := b.prepare("eden")["eden/"+synthtest.TitleA]; !it.Written {
		t.Fatalf("prepare: %+v", it)
	}
	b.clock.advance(2 * time.Hour)
	b.play("eden", synthtest.TitleA, "two hours on the VM")
	if it := b.finish("eden")["eden/"+synthtest.TitleA]; !sent(it) {
		t.Fatalf("finish: %+v", it)
	}
	st := b.state()
	if len(st.Sessions) != 1 || len(st.OpenSessions) != 0 {
		t.Fatalf("sessions %+v, open %v", st.Sessions, st.OpenSessions)
	}
	s := st.Sessions[0]
	if s.Adapter != "eden" || s.Fetch != state.FetchOK || s.Upload != state.UploadSent || s.DurationMS == nil || *s.DurationMS != 7_200_000 || !s.Unattended {
		t.Errorf("session %+v (duration %v)", s, s.DurationMS)
	}
	if got := b.status().Sessions; len(got) != 1 || got[0].Upload != state.UploadSent {
		t.Errorf("status sessions %+v", got)
	}

	// A finish without prepare, once the PC has the Version of the VM.
	a.sync()
	a.play("eden", synthtest.TitleA, "no prepare on the PC")
	a.finish("eden")
	if ss := a.state().Sessions; len(ss) != 1 || ss[0].Fetch != state.FetchNone || ss[0].Upload != state.UploadSent || ss[0].DurationMS != nil || ss[0].Unattended {
		t.Errorf("finish without prepare: %+v", ss)
	}

	// The Service is down: unverified fetch, pending upload.
	svc.Down()
	a.prepare("eden")
	a.clock.advance(10 * time.Minute)
	a.play("eden", synthtest.TitleA, "offline on the PC")
	a.finish("eden")
	ss := a.state().Sessions
	last := ss[len(ss)-1]
	if len(ss) != 2 || last.Fetch != state.FetchUnverified || last.Upload != state.UploadPending || last.DurationMS == nil || *last.DurationMS != 600_000 || last.Unattended {
		t.Errorf("offline session %+v", ss)
	}
	// The loop seeing Eden close after an explicit finish adds no session.
	a.procs.set("eden.exe")
	a.tick()
	a.procs.set()
	a.tick()
	if got := len(a.state().Sessions); got != 2 {
		t.Errorf("%d sessions after the loop saw Eden close, want 2", got)
	}
}

// OKR-3: the duration of the session goes with the commit of its Version,
// also when the Version waited in the queue across a restart.
func TestSessionDurationGoesWithTheCommit(t *testing.T) {
	f, svc := synced(t)
	f.prepare("eden")
	f.clock.advance(90 * time.Minute)
	v := f.play("eden", synthtest.TitleA, "an hour and a half")
	f.finish("eden")
	if info, ok := svc.Version(v); !ok || info.SessionDurationMS == nil || *info.SessionDurationMS != 5_400_000 {
		t.Errorf("Version at the Service %+v", info)
	}

	svc.Down()
	f.prepare("eden")
	f.clock.advance(30 * time.Minute)
	v2 := f.play("eden", synthtest.TitleA, "half an hour offline")
	f.finish("eden")
	if q := f.state().Queue; len(q) != 1 || q[0].SessionDurationMS == nil || *q[0].SessionDurationMS != 1_800_000 {
		t.Fatalf("queue %+v", q)
	}
	f.reopen()
	svc.Up()
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != v2 {
		t.Errorf("sync after the restart: %+v", it)
	}
	if info, ok := svc.Version(v2); !ok || info.SessionDurationMS == nil || *info.SessionDurationMS != 1_800_000 {
		t.Errorf("queued Version at the Service %+v", info)
	}
	// A sync is not a session: its Version has no duration.
	v3 := f.play("eden", synthtest.TitleA, "synchronised by hand")
	f.sync()
	if info, ok := svc.Version(v3); !ok || info.SessionDurationMS != nil {
		t.Errorf("Version of a sync %+v", info)
	}
}

// OKR-3: the loop sees Eden close before the explicit finish of the same
// game: the session is recorded once, when the loop sees the close, with
// its length; the finish that follows records nothing. A later game
// without a prepare is recorded by its finish.
func TestSessionIsRecordedOnceWhenLoopClosesFirst(t *testing.T) {
	f, _ := synced(t)
	f.prepare("eden")
	f.procs.set("eden.exe")
	f.tick() // the loop sees Eden run
	f.clock.advance(time.Hour)
	f.play("eden", synthtest.TitleA, "an hour, Eden closed before the finish")
	f.tick() // Eden still runs: the mark of its close moves here
	f.procs.set()
	f.tick() // the loop sees Eden close: the session ends
	if ss := f.state().Sessions; len(ss) != 1 {
		t.Fatalf("sessions after the loop saw Eden close: %+v", ss)
	}
	f.finish("eden")
	st := f.state()
	if len(st.Sessions) != 1 || len(st.OpenSessions) != 0 || len(st.ClosedSessions) != 0 {
		t.Fatalf("sessions %+v, open %v, closed by the loop %v", st.Sessions, st.OpenSessions, st.ClosedSessions)
	}
	s := st.Sessions[0]
	if s.Adapter != "eden" || s.Fetch != state.FetchOK || s.Upload != state.UploadSent || s.DurationMS == nil || *s.DurationMS != 3_600_000 || !s.Unattended {
		t.Errorf("session %+v (duration %v)", s, s.DurationMS)
	}

	// The next game, without a prepare: its finish records it.
	f.play("eden", synthtest.TitleA, "another game, no prepare")
	f.finish("eden")
	if ss := f.state().Sessions; len(ss) != 2 || ss[1].Fetch != state.FetchNone || ss[1].Upload != state.UploadSent {
		t.Errorf("sessions after a finish without prepare: %+v", ss)
	}
}

// E02-REQ-49, E02-REQ-56: the loop polls the feed while Eden runs: the
// stable autosave of the game in progress is not sent (local_changes,
// emulator_running), nor tried again every retryEvery; the close sends it
// with the length of its session.
func TestPollSendsNothingOfARunningGame(t *testing.T) {
	f, svc := synced(t)
	f.prepare("eden")
	f.procs.set("eden.exe")
	f.tick() // the loop sees Eden run
	v := f.play("eden", synthtest.TitleA, "an autosave in the middle of the game")
	commits, changes := svc.Commits(), svc.Calls("GET", "/v1/changes")
	f.clock.advance(daemon.DefaultPollEvery)
	f.tick()
	if got := svc.Calls("GET", "/v1/changes"); got != changes+1 {
		t.Fatalf("%d polls of the feed, want 1", got-changes)
	}
	if svc.Commits() != commits {
		t.Fatal("the autosave was sent while Eden runs")
	}
	if bb := f.binding("eden", synthtest.TitleA); bb.State != daemon.StateLocalChanges || bb.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("while Eden runs: %s (%s), want local_changes (emulator_running)", bb.State, bb.Cause)
	}
	f.clock.advance(time.Minute) // more than retryEvery since the poll
	changes = svc.Calls("GET", "/v1/changes")
	f.tick()
	if svc.Calls("GET", "/v1/changes") != changes || svc.Commits() != commits {
		t.Error("the loop tried again while Eden runs")
	}
	f.procs.set()
	f.tick() // the loop sees Eden close: the autosave is sent
	if head, _ := svc.Head(keyA()); head != v {
		t.Fatalf("Head %s after the close, want %s", head, v)
	}
	want := (daemon.DefaultPollEvery + time.Minute).Milliseconds()
	if info, ok := svc.Version(v); !ok || info.SessionDurationMS == nil || *info.SessionDurationMS != want {
		t.Errorf("Version at the Service %+v, want a session of %d ms", info, want)
	}
}

// OKR-3, follow-up review I-1: a prepare of every emulator does not say
// which game is played: it opens no session. The finish that follows is a
// finish without prepare.
func TestPrepareOfEveryEmulatorOpensNoSession(t *testing.T) {
	f, _ := synced(t)
	f.prepare("")
	if st := f.state(); len(st.OpenSessions) != 0 {
		t.Fatalf("open sessions after a prepare of every emulator: %v", st.OpenSessions)
	}
	f.clock.advance(time.Hour)
	f.play("eden", synthtest.TitleA, "a game after a prepare of every emulator")
	f.finish("eden")
	ss := f.state().Sessions
	if len(ss) != 1 || ss[0].Fetch != state.FetchNone || ss[0].DurationMS != nil || ss[0].Unattended {
		t.Errorf("sessions %+v, want one finish without prepare", ss)
	}
}

// OKR-3, follow-up review I-1: a session open longer than six hours of the
// monotonic clock was not played: it is dropped without being counted and
// gives no session_duration_ms, whether the loop or a finish meets it.
// Six hours exactly still count.
func TestSessionOpenTooLongIsDropped(t *testing.T) {
	f, svc := synced(t)

	// Six hours exactly: counted, with its length.
	f.prepare("eden")
	f.clock.advance(daemon.MaxSessionAge)
	v := f.play("eden", synthtest.TitleA, "six hours")
	f.finish("eden")
	ss := f.state().Sessions
	if len(ss) != 1 || ss[0].Fetch != state.FetchOK || ss[0].DurationMS == nil || *ss[0].DurationMS != daemon.MaxSessionAge.Milliseconds() {
		t.Fatalf("session of six hours: %+v", ss)
	}
	if info, ok := svc.Version(v); !ok || info.SessionDurationMS == nil || *info.SessionDurationMS != daemon.MaxSessionAge.Milliseconds() {
		t.Errorf("Version of six hours at the Service %+v", info)
	}

	// A prepare, then nothing for longer: the poll of the loop drops it.
	f.prepare("eden")
	f.clock.advance(daemon.MaxSessionAge + time.Minute)
	f.tick()
	if st := f.state(); len(st.OpenSessions) != 0 || len(st.Sessions) != 1 {
		t.Fatalf("after the poll: open %v, sessions %+v", st.OpenSessions, st.Sessions)
	}

	// A prepare, then a finish three days later: the old session is not
	// counted, the finish is one without prepare and its Version carries
	// no duration.
	f.prepare("eden")
	f.clock.advance(72 * time.Hour)
	v = f.play("eden", synthtest.TitleA, "three days later")
	f.finish("eden")
	ss = f.state().Sessions
	last := ss[len(ss)-1]
	if len(ss) != 2 || last.Fetch != state.FetchNone || last.DurationMS != nil || last.Unattended {
		t.Errorf("sessions %+v, want the old prepare dropped", ss)
	}
	if info, ok := svc.Version(v); !ok || info.SessionDurationMS != nil {
		t.Errorf("Version three days after its prepare at the Service %+v, want no duration", info)
	}
}

// OKR-3, follow-up review I-1, story 4.3 (AD-16): when the Daemon starts,
// the sessions a prepare of an earlier process left open have no start in
// memory: they are recorded interrupted, never unattended nor completed by
// the system time. A session of this process stays open.
func TestDaemonStartRecordsOrphanSessionsInterrupted(t *testing.T) {
	f, _ := synced(t)
	f.prepare("eden")
	f.reopen()
	f.prepare("lichii")
	n, err := f.ops.AbandonOrphanSessions(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("AbandonOrphanSessions = %d, %v; want 1", n, err)
	}
	st := f.state()
	if _, ok := st.OpenSessions["eden"]; ok || st.OpenSessions["lichii"] != state.FetchOK || len(st.Sessions) != 1 {
		t.Fatalf("open %v, sessions %+v", st.OpenSessions, st.Sessions)
	}
	if s := st.Sessions[0]; s.Adapter != "eden" || !s.Interrupted || s.Unattended || s.DurationMS != nil ||
		s.Fetch != state.FetchOK || s.Upload != state.UploadNothing {
		t.Errorf("interrupted session %+v", s)
	}
	if n, err := f.ops.AbandonOrphanSessions(context.Background()); err != nil || n != 0 {
		t.Errorf("second call = %d, %v; want 0", n, err)
	}
	f.play("eden", synthtest.TitleA, "a game of eden")
	f.finish("eden")
	if ss := f.state().Sessions; len(ss) != 2 || ss[1].Fetch != state.FetchNone || ss[1].Interrupted {
		t.Errorf("finish of eden after the restart: %+v, want one without prepare after the interrupted one", ss)
	}
	if got := f.status().Sessions; len(got) != 2 || !got[0].Interrupted {
		t.Errorf("status sessions %+v", got)
	}
}

// OKR-3, follow-up review M-7: a finish of every emulator also consumes the
// marks the loop left, so that a later game of that emulator is counted.
func TestFinishOfEveryEmulatorConsumesLoopMarks(t *testing.T) {
	f, _ := synced(t)
	f.prepare("eden")
	f.procs.set("eden.exe")
	f.tick() // the loop sees Eden run
	f.clock.advance(time.Hour)
	f.play("eden", synthtest.TitleA, "an hour, Eden closed before the finish")
	f.procs.set()
	f.tick() // the loop sees Eden close: the session ends, a mark stays
	if st := f.state(); len(st.Sessions) != 1 || !st.ClosedSessions["eden"] {
		t.Fatalf("after the loop saw Eden close: sessions %+v, marks %v", st.Sessions, st.ClosedSessions)
	}
	f.finish("")
	st := f.state()
	if len(st.Sessions) != 1 || len(st.ClosedSessions) != 0 || len(st.OpenSessions) != 0 {
		t.Fatalf("after a finish of every emulator: sessions %+v, marks %v, open %v", st.Sessions, st.ClosedSessions, st.OpenSessions)
	}
	// The next game, without a prepare: its finish counts it.
	f.play("eden", synthtest.TitleA, "the next game")
	f.finish("eden")
	if ss := f.state().Sessions; len(ss) != 2 || ss[1].Fetch != state.FetchNone || ss[1].Upload != state.UploadSent {
		t.Errorf("sessions %+v, want the next game counted", ss)
	}
}

// Follow-up review M-4: the downloaded archive cannot be written on this
// device (a full disk): a local, transient failure, behind (fetch_failed)
// and tried again, never fetch_invalid; the log says the error is local and
// names no path. Nothing is left in the versions folder.
func TestFetchWriteErrorIsLocal(t *testing.T) {
	_, svc := synced(t)
	head, _ := svc.Head(keyA())
	b := device2(t, svc, nil)
	var logs bytes.Buffer
	b.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	b.reopen()
	restore := daemon.SetCreateTemp(func(dir, pattern string) (*os.File, error) {
		tmp, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return nil, err
		}
		name := tmp.Name()
		if err := tmp.Close(); err != nil {
			return nil, err
		}
		return os.Open(name) // read only: every write fails
	})
	before := snapshot(t, b.appdata)
	it := b.sync()["eden/"+synthtest.TitleA]
	restore()
	if it.State != daemon.StateBehind || it.Cause != daemon.CauseFetchFailed || it.Written || it.Head != head {
		t.Fatalf("sync with a failing write: %+v, want behind (fetch_failed)", it)
	}
	sameTree(t, before, snapshot(t, b.appdata))
	if entries, err := os.ReadDir(filepath.Join(b.stateDir, "versions")); err == nil && len(entries) != 0 {
		t.Errorf("versions folder after a failed write: %d entries", len(entries))
	}
	out := logs.String()
	if !strings.Contains(out, "local error") || strings.Contains(out, "does not match") {
		t.Errorf("log of a local write failure:\n%s", out)
	}
	// The name of the test is in the path of its temporary folder; the last
	// folder alone ("004") also matches a time or a digest of the log.
	if strings.Contains(out, "TestFetchWriteErrorIsLocal") {
		t.Errorf("the log names a path of the device:\n%s", out)
	}
	if it := b.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateUpToDate || !it.Written {
		t.Errorf("next sync: %+v", it)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != head {
		t.Errorf("B holds %s, want %s", got, head)
	}
}
