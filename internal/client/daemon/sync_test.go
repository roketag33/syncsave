package daemon_test

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// synced builds Eden and Lichii with the same two saves, enrols and runs a
// first synchronisation: every Binding is up to date.
func synced(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync %s: %+v", k, it)
		}
	}
	return f, svc
}

// play writes new progress in a save folder, as the emulator does.
func (f *fixture) play(emulator, title, progress string) string {
	f.t.Helper()
	synthtest.SwitchSave(f.t, f.appdata, emulator, synthtest.ProfileA, title, map[string]string{"save.bin": progress})
	return f.idOf(emulator, title)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noLeftovers checks that no folder of an exchange is left next to the
// save folders of a profile.
func noLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".syncsave-") {
			t.Errorf("leftover of an exchange: %s", e.Name())
		}
	}
}

// E02-REQ-29, E02-REQ-24, E02-REQ-25, INV-7, OKR-1: the Service is down;
// the player plays in Eden, closes it; finish writes the progress into
// Lichii at once, after Lichii's Version went to the vault, and keeps the
// Version in the queue.
func TestFinishOfflinePropagatesToLichii(t *testing.T) {
	f, svc := synced(t)
	oldA := f.idOf("lichii", synthtest.TitleA)
	lichiiB := snapshot(t, f.dir("lichii", synthtest.TitleB))
	puts, commits := svc.Puts(), svc.Commits()
	windows := len(f.clock.slept)

	svc.Down()
	newA := f.play("eden", synthtest.TitleA, "progress after the boss")
	items := f.finish("eden")

	eden := items["eden/"+synthtest.TitleA]
	if eden.Action != daemon.ActionUpload || eden.State != daemon.StateUploadPending || eden.VersionID != newA || eden.Head != newA {
		t.Errorf("eden: %+v, want upload, upload_pending", eden)
	}
	lichii := items["lichii/"+synthtest.TitleA]
	if !lichii.Written || lichii.Action != daemon.ActionFetch || lichii.State != daemon.StateUploadPending || lichii.VersionID != newA {
		t.Errorf("lichii: %+v, want written, upload_pending", lichii)
	}
	if got := f.idOf("lichii", synthtest.TitleA); got != newA {
		t.Errorf("Lichii holds %s, want %s", got, newA)
	}
	if got := readFile(t, filepath.Join(f.dir("lichii", synthtest.TitleA), "save.bin")); got != "progress after the boss" {
		t.Errorf("Lichii save.bin = %q", got)
	}
	if got := readFile(t, filepath.Join(f.dir("lichii", synthtest.TitleA), "meta", "system.dat")); got != "game A metadata" {
		t.Errorf("Lichii meta/system.dat = %q", got)
	}
	noLeftovers(t, f.dir("lichii", synthtest.TitleA))
	for _, k := range []string{"eden/" + synthtest.TitleB, "lichii/" + synthtest.TitleB} {
		if it := items[k]; it.State != daemon.StateUpToDate || it.Written {
			t.Errorf("%s: %+v", k, it)
		}
	}
	sameTree(t, lichiiB, snapshot(t, f.dir("lichii", synthtest.TitleB)))
	if svc.Puts() != puts || svc.Commits() != commits {
		t.Errorf("the Service was called while down")
	}

	st := f.state()
	if len(st.Queue) != 1 || st.Queue[0].VersionID != newA || st.Queue[0].Adapter != "eden" ||
		st.Queue[0].BaseVersionID == nil || *st.Queue[0].BaseVersionID != oldA || !st.Queue[0].FromFinish {
		t.Errorf("queue %+v", st.Queue)
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, "versions", strings.TrimPrefix(newA, "sha256:")+".tar.zst")); err != nil {
		t.Errorf("archive of the queue: %v", err)
	}
	lb := f.binding("lichii", synthtest.TitleA)
	if lb.BaseVersionID == nil || *lb.BaseVersionID != newA {
		t.Errorf("Lichii base %v, want %s", lb.BaseVersionID, newA)
	}
	if len(lb.Vault) != 1 || !strings.Contains(lb.Vault[0], strings.TrimPrefix(oldA, "sha256:")) {
		t.Fatalf("Lichii vault %v, want the archive of %s", lb.Vault, oldA)
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, filepath.FromSlash(lb.Vault[0]))); err != nil {
		t.Errorf("vault archive: %v", err)
	}
	// One stability window, on the simulated clock.
	if len(f.clock.slept) != windows+1 || f.clock.slept[windows] != 10*time.Second {
		t.Errorf("stability windows %v, want one of 10s", f.clock.slept)
	}
}

// E02-REQ-38, OKR-4: the Daemon restarts with a non-empty queue and the
// Service is back: the loop sends the queue without a command; the delay
// of a finish of an earlier process is unknown (interrupted).
func TestCatchUpAfterOffline(t *testing.T) {
	f, svc := synced(t)
	svc.Down()
	newA := f.play("eden", synthtest.TitleA, "offline progress")
	f.finish("eden")

	f.reopen()
	svc.Up()
	f.tick()
	if head, _ := svc.Head(keyA()); head != newA {
		t.Errorf("Head of A %s, want %s", head, newA)
	}
	st := f.state()
	if len(st.Queue) != 0 {
		t.Errorf("queue %+v", st.Queue)
	}
	if n := len(st.UploadDelays); n == 0 || st.UploadDelays[n-1] != (state.UploadDelay{VersionID: newA, Interrupted: true}) {
		t.Errorf("delays %+v", st.UploadDelays)
	}
	status := f.status()
	if status.QueueLength != 0 || len(status.Saves) != 2 {
		t.Fatalf("status %+v", status)
	}
	for _, s := range status.Saves {
		for _, b := range s.Bindings {
			if b.State != daemon.StateUpToDate {
				t.Errorf("%s/%s: %+v", b.Adapter, s.Key.TitleID, b)
			}
		}
	}
	// Nothing left to send: later ticks send nothing.
	puts := svc.Puts()
	f.clock.advance(time.Minute)
	f.tick()
	if svc.Puts() != puts {
		t.Error("a tick sent again")
	}
}

// OKR-4, INV-16: the delay from the emulator closing to the Service
// accepting the Version is measured on the monotonic clock; a queue that
// waits is tried again 30 s after the last try.
func TestUploadDelayIsMonotonic(t *testing.T) {
	f, svc := synced(t)
	v1 := f.play("eden", synthtest.TitleA, "online progress")
	f.finish("eden")
	st := f.state()
	if len(st.UploadDelays) != 1 || st.UploadDelays[0] != (state.UploadDelay{VersionID: v1, DelayMS: 10_000}) {
		t.Fatalf("online delay %+v, want the stability window (10000 ms)", st.UploadDelays)
	}

	svc.Down()
	v2 := f.play("eden", synthtest.TitleA, "offline progress")
	f.finish("eden") // 10 s of stability window
	svc.Up()
	commits := svc.Commits()
	f.clock.advance(15 * time.Second)
	f.tick() // 25 s after the last try: not yet
	if svc.Commits() != commits {
		t.Fatal("the queue was tried again before 30 s")
	}
	f.clock.advance(5 * time.Second)
	f.tick()
	if head, _ := svc.Head(keyA()); head != v2 {
		t.Fatalf("Head %s, want %s", head, v2)
	}
	st = f.state()
	if len(st.UploadDelays) != 2 || st.UploadDelays[1] != (state.UploadDelay{VersionID: v2, DelayMS: 30_000}) {
		t.Errorf("offline delay %+v, want 30000 ms", st.UploadDelays)
	}
	if got := f.status().UploadDelays; len(got) != 2 {
		t.Errorf("status delays %+v", got)
	}
}

// E02-REQ-26, E02-REQ-36: Lichii runs: its folder is not written, the
// Version waits; when Lichii closes the loop writes it. A process list
// that cannot be read counts as "Lichii may run".
func TestEmulatorRunningDefersWrite(t *testing.T) {
	f, svc := synced(t)
	f.procs.set("lichii.exe")
	before := snapshot(t, f.dir("lichii", synthtest.TitleA))
	newA := f.play("eden", synthtest.TitleA, "played while Lichii is open")
	items := f.finish("eden")
	if eden := items["eden/"+synthtest.TitleA]; !sent(eden) {
		t.Errorf("eden: %+v", eden)
	}
	lichii := items["lichii/"+synthtest.TitleA]
	if lichii.Written || lichii.State != daemon.StateBehind || lichii.Cause != daemon.CauseEmulatorRunning || lichii.Head != newA {
		t.Errorf("lichii: %+v, want behind (emulator_running)", lichii)
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if b := f.binding("lichii", synthtest.TitleA); b.PendingWrite == nil || *b.PendingWrite != newA {
		t.Errorf("pending write %v", b.PendingWrite)
	}
	var pending *daemon.StatusBinding
	for _, s := range f.status().Saves {
		for i, b := range s.Bindings {
			if b.Adapter == "lichii" && s.Key.TitleID == synthtest.TitleA {
				pending = &s.Bindings[i]
			}
		}
	}
	if pending == nil || pending.PendingWrite == nil || *pending.PendingWrite != newA || pending.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("status of Lichii: %+v", pending)
	}

	f.tick() // Lichii still runs: nothing is written
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	f.procs.set()
	f.tick() // Lichii closed: finish lichii writes the Version
	if got := f.idOf("lichii", synthtest.TitleA); got != newA {
		t.Fatalf("after Lichii closed: %s, want %s", got, newA)
	}
	b := f.binding("lichii", synthtest.TitleA)
	if b.PendingWrite != nil || b.State != daemon.StateUpToDate || b.BaseVersionID == nil || *b.BaseVersionID != newA {
		t.Errorf("Binding after the write: %+v", b)
	}
	noLeftovers(t, f.dir("lichii", synthtest.TitleA))

	// The process list cannot be read.
	f.procs.fail(errors.New("access denied"))
	before = snapshot(t, f.dir("lichii", synthtest.TitleA))
	v3 := f.play("eden", synthtest.TitleA, "played again once Lichii was closed")
	if lichii := f.finish("eden")["lichii/"+synthtest.TitleA]; lichii.Written || lichii.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("unreadable process list: %+v", lichii)
	}
	f.tick()
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	f.procs.fail(nil)
	f.tick()
	if got := f.idOf("lichii", synthtest.TitleA); got != v3 {
		t.Errorf("after the list came back: %s, want %s", got, v3)
	}
	if svc.Puts() != 4 {
		t.Errorf("%d archives, want 4", svc.Puts())
	}
}

// E02-REQ-36: the loop runs finish for an emulator whose process was seen
// at the previous tick and is gone.
func TestTickFinishesWhenEmulatorExits(t *testing.T) {
	f, svc := synced(t)
	f.procs.set("eden.exe")
	f.tick()
	newA := f.play("eden", synthtest.TitleA, "session")
	puts := svc.Puts()
	f.tick() // Eden still runs
	if svc.Puts() != puts {
		t.Fatal("sent while Eden runs")
	}
	f.procs.set()
	f.tick()
	if head, _ := svc.Head(keyA()); head != newA {
		t.Errorf("Head %s, want %s", head, newA)
	}
	if got := f.idOf("lichii", synthtest.TitleA); got != newA {
		t.Errorf("Lichii %s, want %s", got, newA)
	}
	if d := f.state().UploadDelays; len(d) != 1 || d[0].VersionID != newA || d[0].Interrupted {
		t.Errorf("delays %+v", d)
	}
}

// setupLocalConflict makes Eden and Lichii both play from the same base
// while the Service is down, then syncs.
func setupLocalConflict(t *testing.T) (*fixture, *servicetest.Service, string, string) {
	t.Helper()
	f, svc := synced(t)
	svc.Down()
	e := f.play("eden", synthtest.TitleA, "eden progress")
	l := f.play("lichii", synthtest.TitleA, "lichii progress")
	return f, svc, e, l
}

// INV-4, INV-5, E02-REQ-30: Eden and Lichii both changed: both Versions are
// kept, none is written over the other, the Service gets both and opens a
// Conflict; a later Version of Lichii is attached to it (INV-18).
func TestLocalConflictKeepsBoth(t *testing.T) {
	f, svc, e, l := setupLocalConflict(t)
	edenBefore := snapshot(t, f.dir("eden", synthtest.TitleA))
	lichiiBefore := snapshot(t, f.dir("lichii", synthtest.TitleA))
	items := f.sync()
	eden, lichii := items["eden/"+synthtest.TitleA], items["lichii/"+synthtest.TitleA]
	if eden.State != daemon.StateConflict || lichii.State != daemon.StateConflict || lichii.Action != daemon.ActionConflict || eden.Written || lichii.Written {
		t.Errorf("offline: eden %+v, lichii %+v", eden, lichii)
	}
	sameTree(t, edenBefore, snapshot(t, f.dir("eden", synthtest.TitleA)))
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	conflictOf := func() *daemon.StatusConflict {
		for _, s := range f.status().Saves {
			if s.Key == keyA() {
				return s.Conflict
			}
		}
		return nil
	}
	c := conflictOf()
	want := []state.ConflictVersion{{VersionID: e, Adapter: "eden"}, {VersionID: l, Adapter: "lichii"}}
	if c == nil || len(c.Versions) != 2 || c.Versions[0] != want[0] || c.Versions[1] != want[1] {
		t.Fatalf("local conflict %+v, want %+v", c, want)
	}

	svc.Up()
	puts := svc.Puts()
	items = f.sync()
	eden, lichii = items["eden/"+synthtest.TitleA], items["lichii/"+synthtest.TitleA]
	if eden.State != daemon.StateConflict || lichii.State != daemon.StateConflict || lichii.ConflictID == "" || eden.ConflictID != lichii.ConflictID {
		t.Errorf("online: eden %+v, lichii %+v", eden, lichii)
	}
	if svc.Puts() != puts+2 {
		t.Errorf("%d archives sent, want both Versions", svc.Puts()-puts)
	}
	if head, _ := svc.Head(keyA()); head != e {
		t.Errorf("Head %s, want %s", head, e)
	}
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != e || cs[0].Incoming != l || cs[0].ID != lichii.ConflictID {
		t.Fatalf("Service conflicts %+v", cs)
	}
	sameTree(t, edenBefore, snapshot(t, f.dir("eden", synthtest.TitleA)))
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if c := conflictOf(); c == nil || c.ConflictID != cs[0].ID {
		t.Errorf("status conflict %+v", c)
	}

	// Lichii plays on from its side: the Version is attached to the Conflict.
	l2 := f.play("lichii", synthtest.TitleA, "lichii plays on")
	items = f.sync()
	if lichii := items["lichii/"+synthtest.TitleA]; lichii.State != daemon.StateConflict || lichii.Action != daemon.ActionConflict || lichii.ConflictID != cs[0].ID {
		t.Errorf("lichii plays on: %+v", lichii)
	}
	cs = svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != e || cs[0].Incoming != l2 {
		t.Errorf("Service conflicts after Lichii played on: %+v", cs)
	}
	if head, _ := svc.Head(keyA()); head != e {
		t.Errorf("Head moved to %s", head)
	}
	if got := f.idOf("eden", synthtest.TitleA); got != e {
		t.Errorf("Eden was written: %s", got)
	}
	if c := conflictOf(); c == nil || len(c.Versions) != 2 || c.Versions[1] != (state.ConflictVersion{VersionID: l2, Adapter: "lichii"}) {
		t.Errorf("status conflict %+v", c)
	}
}

// INV-3: while a Conflict is open nothing is written, even when Eden plays
// on.
func TestNoOverwriteWhileConflictOpen(t *testing.T) {
	f, svc, _, l := setupLocalConflict(t)
	f.sync()
	svc.Up()
	f.sync()
	e2 := f.play("eden", synthtest.TitleA, "eden plays on")
	lichiiBefore := snapshot(t, f.dir("lichii", synthtest.TitleA))
	for k, it := range f.sync() {
		if it.Written {
			t.Errorf("%s written during a conflict: %+v", k, it)
		}
		if strings.HasSuffix(k, synthtest.TitleA) && it.State != daemon.StateConflict {
			t.Errorf("%s: %+v", k, it)
		}
	}
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if got := f.idOf("lichii", synthtest.TitleA); got != l {
		t.Errorf("Lichii holds %s, want its own %s", got, l)
	}
	if got := f.idOf("eden", synthtest.TitleA); got != e2 {
		t.Errorf("Eden holds %s, want %s", got, e2)
	}
}

// INV-3, E02-REQ-27: a change of Lichii not sent yet is never replaced by
// the finish of Eden; the next sync keeps both.
func TestNoOverwriteUnsentLichiiChange(t *testing.T) {
	f, svc := synced(t)
	l := f.play("lichii", synthtest.TitleA, "lichii, not finished")
	lichiiBefore := snapshot(t, f.dir("lichii", synthtest.TitleA))
	e := f.play("eden", synthtest.TitleA, "eden session")
	items := f.finish("eden")
	if eden := items["eden/"+synthtest.TitleA]; !sent(eden) {
		t.Errorf("eden: %+v", eden)
	}
	lichii := items["lichii/"+synthtest.TitleA]
	if lichii.Written || lichii.State != daemon.StateLocalChanges || lichii.Action != daemon.ActionNone {
		t.Errorf("lichii: %+v, want local_changes, nothing written", lichii)
	}
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))

	items = f.sync()
	if lichii := items["lichii/"+synthtest.TitleA]; lichii.State != daemon.StateConflict || lichii.Written {
		t.Errorf("sync: %+v, want conflict", lichii)
	}
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != e || cs[0].Incoming != l {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// E02-REQ-32: a family neither equal nor declared compatible is never
// synchronised; declared compatible, both name one Save.
func TestIncompatibleFamilyFails(t *testing.T) {
	catalogue := func(compatible bool) *adapters.Catalog {
		c, err := adapters.Embedded()
		if err != nil {
			t.Fatal(err)
		}
		for i := range c.Adapters {
			if c.Adapters[i].ID == "lichii" {
				c.Adapters[i].FormatFamily = "switch-lichii-fs"
			}
		}
		if compatible {
			c.CompatibleFormatFamilies = [][]string{{"switch-save-fs", "switch-lichii-fs"}}
		}
		return c
	}

	svc := servicetest.New(t)
	f := newFixtureWith(t, catalogue(false))
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	before := snapshot(t, f.dir("lichii", synthtest.TitleA))
	f.play("eden", synthtest.TitleA, "eden only")
	items := f.sync()
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		if it := items["eden/"+title]; !sent(it) {
			t.Errorf("eden/%s: %+v", title, it)
		}
		if it := items["lichii/"+title]; it.State != daemon.StateFailed || it.Cause != daemon.CauseFamilyIncompatible || it.Written {
			t.Errorf("lichii/%s: %+v", title, it)
		}
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if svc.Puts() != 2 {
		t.Errorf("%d archives, want Eden's 2 only", svc.Puts())
	}

	svc2 := servicetest.New(t)
	g := newFixtureWith(t, catalogue(true))
	synthtest.EdenAndLichii(t, g.appdata)
	g.enroll(svc2)
	g.scan()
	for k, it := range g.sync() {
		if it.State != daemon.StateUpToDate || it.Key.FormatFamily != "switch-lichii-fs" {
			t.Errorf("compatible %s: %+v", k, it)
		}
	}
	if svc2.Puts() != 2 {
		t.Errorf("%d archives, want 2 (one Save per game)", svc2.Puts())
	}
	newA := g.play("eden", synthtest.TitleA, "shared progress")
	if it := g.finish("eden")["lichii/"+synthtest.TitleA]; !it.Written || g.idOf("lichii", synthtest.TitleA) != newA {
		t.Errorf("compatible families: Lichii not written: %+v", it)
	}
}

// E02-REQ-31: a Binding whose folder is gone gets nothing; no folder is
// created for a game the other emulator never saved.
func TestAbsentSaveIsNotPropagated(t *testing.T) {
	f, _ := synced(t)
	if err := os.RemoveAll(f.dir("lichii", synthtest.TitleA)); err != nil {
		t.Fatal(err)
	}
	const titleC = "0400000000EF3000"
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, titleC, map[string]string{"save.bin": "game C"})
	f.play("eden", synthtest.TitleA, "eden progress")
	items := f.finish("eden")
	if it := items["lichii/"+synthtest.TitleA]; it.State != daemon.StateFailed || it.Cause != daemon.CauseSaveAbsent || it.Written {
		t.Errorf("lichii/A: %+v, want failed (save_absent)", it)
	}
	if _, ok := items["lichii/"+titleC]; ok {
		t.Error("a Binding of Lichii appeared for a game it never saved")
	}
	for _, title := range []string{synthtest.TitleA, titleC} {
		if _, err := os.Stat(f.dir("lichii", title)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Lichii folder of %s: %v, want absent", title, err)
		}
		if it := items["eden/"+title]; !sent(it) {
			t.Errorf("eden/%s: %+v", title, it)
		}
	}
}

// E02-REQ-34: a save that changes during the stability window is not sent.
func TestUnstableSaveIsNotSent(t *testing.T) {
	f, svc := synced(t)
	before := snapshot(t, f.dir("lichii", synthtest.TitleA))
	puts := svc.Puts()
	f.play("eden", synthtest.TitleA, "half written")
	f.clock.onSleep = func() { f.play("eden", synthtest.TitleA, "fully written") }
	items := f.finish("eden")
	if it := items["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != daemon.CauseUnstable || it.Action != daemon.ActionNone {
		t.Errorf("eden: %+v, want local_changes (unstable)", it)
	}
	if svc.Puts() != puts || len(f.state().Queue) != 0 {
		t.Errorf("an unstable save was queued or sent")
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))

	f.clock.onSleep = nil
	full := f.idOf("eden", synthtest.TitleA)
	if it := f.finish("eden")["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != full {
		t.Errorf("stable again: %+v", it)
	}
	if got := readFile(t, filepath.Join(f.dir("lichii", synthtest.TitleA), "save.bin")); got != "fully written" {
		t.Errorf("Lichii save.bin = %q", got)
	}
}

// E02-REQ-35: a save much smaller than its base, or empty, is not sent
// without a confirmation; confirmed, it is.
func TestShrinkNeedsConfirmation(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	big := strings.Repeat("progress ", 500)
	for _, emu := range []string{"eden", "lichii"} {
		synthtest.SwitchSave(t, f.appdata, emu, synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": big})
	}
	f.enroll(svc)
	f.scan()
	f.sync()
	puts := svc.Puts()

	tiny := f.play("eden", synthtest.TitleA, "tiny")
	before := snapshot(t, f.dir("lichii", synthtest.TitleA))
	eden := f.finish("eden")["eden/"+synthtest.TitleA]
	if eden.State != daemon.StateFailed || eden.Cause != daemon.CauseShrinkUnconfirmed ||
		!strings.Contains(eden.Error, "syncsave confirm eden "+synthtest.TitleA) {
		t.Errorf("shrunk: %+v", eden)
	}
	if svc.Puts() != puts {
		t.Error("a shrunk save was sent")
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))

	res, err := f.ops.ConfirmShrink(context.Background(), "eden", strings.ToLower(synthtest.TitleA))
	if err != nil {
		t.Fatal(err)
	}
	if res.VersionID != tiny || res.TitleID != synthtest.TitleA || res.Adapter != "eden" || res.ProfileID != synthtest.ProfileA {
		t.Errorf("confirm %+v", res)
	}
	items := f.finish("eden")
	if it := items["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != tiny {
		t.Errorf("confirmed: %+v", it)
	}
	if it := items["lichii/"+synthtest.TitleA]; !it.Written || f.idOf("lichii", synthtest.TitleA) != tiny {
		t.Errorf("Lichii after the confirmation: %+v", it)
	}

	// An emptied folder is never sent; it cannot be confirmed.
	if err := os.Remove(filepath.Join(f.dir("eden", synthtest.TitleA), "save.bin")); err != nil {
		t.Fatal(err)
	}
	puts = svc.Puts()
	items = f.sync()
	if it := items["eden/"+synthtest.TitleA]; it.State != daemon.StateFailed || it.Cause != daemon.CauseShrinkUnconfirmed {
		t.Errorf("emptied: %+v", it)
	}
	if it := items["lichii/"+synthtest.TitleA]; it.Written || f.idOf("lichii", synthtest.TitleA) != tiny {
		t.Errorf("Lichii after Eden was emptied: %+v", it)
	}
	if svc.Puts() != puts {
		t.Error("an empty save was sent")
	}
	var opErr *daemon.OpError
	if _, err := f.ops.ConfirmShrink(context.Background(), "eden", synthtest.TitleA); !errors.As(err, &opErr) || opErr.Code != daemon.CodeEmptyVersion {
		t.Errorf("confirm an empty save: %v", err)
	}
	if _, err := f.ops.ConfirmShrink(context.Background(), "eden", synthtest.TitleB); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownSave {
		t.Errorf("confirm an unknown save: %v", err)
	}
	if _, err := f.ops.ConfirmShrink(context.Background(), "yuzu", synthtest.TitleA); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
		t.Errorf("confirm for an unknown emulator: %v", err)
	}
}

// E02-REQ-40, E02-REQ-41: a failed Binding always carries its cause: the
// code of the Service, storage_error for a 5xx without a known code; an
// entry refused for good leaves the queue, one that may pass later stays;
// a busy Service only delays.
func TestFailedCarriesCause(t *testing.T) {
	f, svc := synced(t)
	oldA := f.idOf("eden", synthtest.TitleA)

	newA := f.play("eden", synthtest.TitleA, "refused once")
	svc.FailNextCommit(http.StatusBadRequest, protocol.CodeInvalidRequest)
	items := f.sync()
	if it := items["eden/"+synthtest.TitleA]; it.State != daemon.StateFailed || it.Cause != protocol.CodeInvalidRequest {
		t.Errorf("400: %+v", it)
	}
	if b := f.binding("eden", synthtest.TitleA); len(f.state().Queue) != 0 || b.BaseVersionID == nil || *b.BaseVersionID != oldA {
		t.Errorf("400: queue %+v, base %v (want the entry dropped and the base %s)", f.state().Queue, b.BaseVersionID, oldA)
	}
	if head, _ := svc.Head(keyA()); head != oldA {
		t.Errorf("400: Head %s", head)
	}
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != newA {
		t.Errorf("after 400, next sync: %+v", it)
	}

	for _, c := range []struct {
		status    int
		code      string
		wantState string
		wantCause string
	}{
		{http.StatusInternalServerError, "", daemon.StateFailed, daemon.CauseStorageError},
		{http.StatusBadGateway, protocol.CodeInternalError, daemon.StateFailed, daemon.CauseStorageError},
		{http.StatusServiceUnavailable, protocol.CodeSyncDisabled, daemon.StateFailed, protocol.CodeSyncDisabled},
		{http.StatusUnauthorized, protocol.CodeInvalidDeviceToken, daemon.StateFailed, protocol.CodeInvalidDeviceToken},
		{http.StatusServiceUnavailable, protocol.CodeTooManyUploads, daemon.StateUploadPending, ""},
	} {
		v := f.play("eden", synthtest.TitleA, "progress for "+c.code+http.StatusText(c.status))
		svc.FailNextCommit(c.status, c.code)
		it := f.sync()["eden/"+synthtest.TitleA]
		if it.State != c.wantState || it.Cause != c.wantCause {
			t.Errorf("%d %q: %+v, want %s (%s)", c.status, c.code, it, c.wantState, c.wantCause)
		}
		if q := f.state().Queue; len(q) != 1 || q[0].VersionID != v {
			t.Errorf("%d %q: queue %+v, want the entry kept", c.status, c.code, q)
		}
		if it := f.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateUpToDate || it.Head != v {
			t.Errorf("%d %q: next sync %+v", c.status, c.code, it)
		}
	}
}

// Follow-up (3) of 2.1: content equal to the base but a Head of the Service
// that differs is not up to date; a Head of another Device without a local
// archive waits for story 2.3, nothing is written.
func TestSyncNotUpToDateWhenServiceHeadDiffers(t *testing.T) {
	f, svc := synced(t)
	other := "sha256:" + strings.Repeat("d", 64)
	svc.SetHead(keyA(), other)
	before := snapshot(t, f.dir("lichii", synthtest.TitleA))
	items := f.sync()
	for _, emu := range []string{"eden", "lichii"} {
		it := items[emu+"/"+synthtest.TitleA]
		if it.State != daemon.StateBehind || it.Cause != daemon.CauseFetchUnavailable || it.Head != other || it.Written {
			t.Errorf("%s: %+v, want behind (fetch_unavailable)", emu, it)
		}
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
}

// E02-REQ-40: status gives every Binding one of the seven states without
// calling the Service, measured again when a folder changed since the last
// synchronisation.
func TestStatusReportsStates(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.scan()
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if b.State != daemon.StateLocalChanges || b.BaseVersionID != nil {
				t.Errorf("never synchronised %s/%s: %+v", b.Adapter, s.Key.TitleID, b)
			}
		}
	}
	f.sync()
	svc.Down() // status never calls the Service
	f.play("lichii", synthtest.TitleB, "not synchronised")
	if err := os.RemoveAll(f.dir("eden", synthtest.TitleB)); err != nil {
		t.Fatal(err)
	}
	got := map[string]daemon.StatusBinding{}
	res := f.status()
	if len(res.Saves) != 2 || res.QueueLength != 0 {
		t.Fatalf("status %+v", res)
	}
	for _, s := range res.Saves {
		if s.Conflict != nil {
			t.Errorf("conflict %+v", s.Conflict)
		}
		for _, b := range s.Bindings {
			got[b.Adapter+"/"+s.Key.TitleID] = b
		}
	}
	for k, want := range map[string][2]string{
		"eden/" + synthtest.TitleA:   {daemon.StateUpToDate, ""},
		"lichii/" + synthtest.TitleA: {daemon.StateUpToDate, ""},
		"lichii/" + synthtest.TitleB: {daemon.StateLocalChanges, ""},
		"eden/" + synthtest.TitleB:   {daemon.StateFailed, daemon.CauseSaveAbsent},
	} {
		if b := got[k]; b.State != want[0] || b.Cause != want[1] {
			t.Errorf("%s: %+v, want %v", k, b, want)
		}
	}
}
