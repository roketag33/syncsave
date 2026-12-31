package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/version"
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
	synthtest.SwitchSave(f.t, f.appdata, emulator, f.prof(), title, map[string]string{"save.bin": progress})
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
func TestIncompatibleFamiliesStayApart(t *testing.T) {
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
		// A Save of its own: sent, and never written from the other one.
		if it := items["lichii/"+title]; !sent(it) || it.Key.FormatFamily != "switch-lichii-fs" || it.Written {
			t.Errorf("lichii/%s: %+v", title, it)
		}
	}
	sameTree(t, before, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if svc.Puts() != 4 {
		t.Errorf("%d archives, want 2 of each emulator", svc.Puts())
	}

	svc2 := servicetest.New(t)
	g := newFixtureWith(t, catalogue(true))
	synthtest.EdenAndLichii(t, g.appdata)
	g.enroll(svc2)
	g.scan()
	for k, it := range g.sync() {
		// The first family of the group names the Save, although
		// switch-lichii-fs comes first in byte order.
		if it.State != daemon.StateUpToDate || it.Key.FormatFamily != "switch-save-fs" {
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
	if it := items["lichii/"+synthtest.TitleA]; it.State != daemon.StateBehind || it.Cause != daemon.CauseSaveRemoved || it.Written {
		t.Errorf("lichii/A: %+v, want behind (save_removed)", it)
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
	if _, err := f.ops.ConfirmShrink(context.Background(), "no-such-emulator", synthtest.TitleA); !errors.As(err, &opErr) || opErr.Code != daemon.CodeUnknownAdapter {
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
		"eden/" + synthtest.TitleB:   {daemon.StateBehind, daemon.CauseSaveRemoved},
	} {
		if b := got[k]; b.State != want[0] || b.Cause != want[1] {
			t.Errorf("%s: %+v, want %v", k, b, want)
		}
	}
}

// crashMidWrite leaves what a crash between the two renames of a write
// leaves: the save folder moved aside and an extraction beside it.
func crashMidWrite(t *testing.T, dir, extracted string) {
	t.Helper()
	parent, base := filepath.Dir(dir), filepath.Base(dir)
	if err := os.Rename(dir, filepath.Join(parent, ".syncsave-old-"+base+"-0123456789abcdef")); err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(parent, ".syncsave-new-"+base+"-fedcba9876543210")
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "save.bin"), []byte(extracted), 0o644); err != nil {
		t.Fatal(err)
	}
}

// E02-REQ-24, E02-REQ-33: a crash between the two renames of a write leaves
// the save folder of Lichii aside. With no write to do, status, sync and
// scan put it back before reading: it is never reported absent.
func TestRecoverAfterCrashBetweenRenames(t *testing.T) {
	f, _ := synced(t)
	dir := f.dir("lichii", synthtest.TitleA)
	before := snapshot(t, dir)

	crashMidWrite(t, dir, "half extracted")
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if b.State != daemon.StateUpToDate {
				t.Errorf("status after the crash: %s/%s %+v", b.Adapter, s.Key.TitleID, b)
			}
		}
	}
	sameTree(t, before, snapshot(t, dir))
	noLeftovers(t, dir)

	crashMidWrite(t, dir, "half extracted")
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate || it.Written {
			t.Errorf("sync after the crash: %s %+v", k, it)
		}
	}
	sameTree(t, before, snapshot(t, dir))
	noLeftovers(t, dir)

	crashMidWrite(t, dir, "half extracted")
	if res := f.scan(); len(res.Saves) != 2 || len(res.Saves[0].Bindings) != 2 || len(res.Saves[1].Bindings) != 2 {
		t.Errorf("scan after the crash: %+v", res.Saves)
	}
	sameTree(t, before, snapshot(t, dir))
	noLeftovers(t, dir)
}

// The write of a Version into Lichii is interrupted between its two
// renames: the pending write stays, and the next turn of the loop puts the
// folder back and writes the Version again.
func TestInterruptedWriteIsDoneAgain(t *testing.T) {
	f, _ := synced(t)
	f.procs.set("lichii.exe")
	newA := f.play("eden", synthtest.TitleA, "played while Lichii is open")
	f.finish("eden")
	dir := f.dir("lichii", synthtest.TitleA)
	crashMidWrite(t, dir, "played while Lichii is open")
	if b := f.binding("lichii", synthtest.TitleA); b.PendingWrite == nil || *b.PendingWrite != newA {
		t.Fatalf("pending write %v", b.PendingWrite)
	}
	f.procs.set()
	f.tick()
	if got := f.idOf("lichii", synthtest.TitleA); got != newA {
		t.Errorf("Lichii holds %s, want %s", got, newA)
	}
	noLeftovers(t, dir)
	b := f.binding("lichii", synthtest.TitleA)
	if b.PendingWrite != nil || b.State != daemon.StateUpToDate {
		t.Errorf("Binding %+v", b)
	}
	if len(b.Vault) != 1 {
		t.Errorf("vault %v, want the archive of the replaced Version", b.Vault)
	}
}

// INV-3, INV-7: an old folder of an interrupted write next to a save folder
// that changed since is never removed: it is kept aside as an orphan, which
// detection ignores, and the event is logged without a path.
func TestRecoverKeepsAChangedFolderAsOrphan(t *testing.T) {
	f, _ := synced(t)
	var logs bytes.Buffer
	f.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	f.reopen()
	dir := f.dir("lichii", synthtest.TitleA)
	parent, base := filepath.Dir(dir), filepath.Base(dir)
	old := filepath.Join(parent, ".syncsave-old-"+base+"-00112233445566ff")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "save.bin"), []byte("before an interrupted write"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.play("lichii", synthtest.TitleA, "played after the write")

	res := f.status()
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	var orphans []string
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.Name(), ".syncsave-orphan-"+base+"-"):
			orphans = append(orphans, e.Name())
		case strings.HasPrefix(e.Name(), ".syncsave-"):
			t.Errorf("leftover %s", e.Name())
		}
	}
	if len(orphans) != 1 {
		t.Fatalf("orphans %v, want one", orphans)
	}
	if got := readFile(t, filepath.Join(parent, orphans[0], "save.bin")); got != "before an interrupted write" {
		t.Errorf("orphan save.bin = %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "save.bin")); got != "played after the write" {
		t.Errorf("save.bin = %q", got)
	}
	if len(res.Saves) != 2 {
		t.Errorf("status lists %d saves, want 2: the orphan is not a save", len(res.Saves))
	}
	for _, s := range res.Saves {
		for _, b := range s.Bindings {
			if b.Adapter == "lichii" && s.Key.TitleID == synthtest.TitleA && b.State != daemon.StateLocalChanges {
				t.Errorf("lichii/A: %+v, want local_changes", b)
			}
		}
	}
	out := logs.String()
	if !strings.Contains(out, "orphan") || !strings.Contains(out, synthtest.TitleA) {
		t.Errorf("log %q, want the orphan of %s", out, synthtest.TitleA)
	}
	if strings.Contains(out, f.appdata) || strings.Contains(out, filepath.ToSlash(f.appdata)) {
		t.Errorf("log names a path: %q", out)
	}
	// The next operations leave the orphan alone.
	f.sync()
	if _, err := os.Stat(filepath.Join(parent, orphans[0])); err != nil {
		t.Errorf("orphan after a sync: %v", err)
	}
}

// E02-REQ-30: a Service that takes the connection and never answers does
// not hold the Daemon: the call gives up after its time limit, and finish
// writes the progress into Lichii as when the Service is down.
func TestFinishPropagatesWhenServiceHangs(t *testing.T) {
	f, svc := synced(t)
	// Short enough for the test, long enough for the sync that follows
	// once the Service answers again, on a busy CI runner.
	f.serviceTimeout = time.Second
	f.reopen()
	svc.Hang()
	newA := f.play("eden", synthtest.TitleA, "progress while the Service hangs")
	start := time.Now()
	items := f.finish("eden")
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("finish took %v", d)
	}
	if eden := items["eden/"+synthtest.TitleA]; eden.State != daemon.StateUploadPending || eden.Action != daemon.ActionUpload {
		t.Errorf("eden: %+v, want upload_pending", eden)
	}
	if lichii := items["lichii/"+synthtest.TitleA]; !lichii.Written || lichii.State != daemon.StateUploadPending {
		t.Errorf("lichii: %+v, want written, upload_pending", lichii)
	}
	if got := f.idOf("lichii", synthtest.TitleA); got != newA {
		t.Errorf("Lichii holds %s, want %s", got, newA)
	}
	svc.Up()
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != newA {
		t.Errorf("once the Service answers: %+v", it)
	}
}

// E02-REQ-34, E02-REQ-36: a save that was still changing is sent once
// stable: the loop runs a sync again retryEvery after the last one, with no
// command of the player.
func TestTickRetriesAnUnstableSave(t *testing.T) {
	f, svc := synced(t)
	f.play("eden", synthtest.TitleA, "half written")
	f.clock.onSleep = func() { f.play("eden", synthtest.TitleA, "fully written") }
	if it := f.finish("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != daemon.CauseUnstable {
		t.Fatalf("eden: %+v, want local_changes (unstable)", it)
	}
	f.clock.onSleep = nil
	full := f.idOf("eden", synthtest.TitleA)
	puts := svc.Puts()
	f.tick() // 10 s after the start of the finish: not yet
	if svc.Puts() != puts {
		t.Fatal("tried again before retryEvery")
	}
	f.clock.advance(20 * time.Second)
	f.tick()
	if head, _ := svc.Head(keyA()); head != full {
		t.Errorf("Head %s, want %s", head, full)
	}
	if got := f.idOf("lichii", synthtest.TitleA); got != full {
		t.Errorf("Lichii holds %s, want %s", got, full)
	}
}

// E02-REQ-41: a failure that may pass (here a 5xx of the Service while
// nothing waits in the queue) is tried again by the loop retryEvery after
// the last synchronisation.
func TestTickRetriesATransientFailure(t *testing.T) {
	f, svc := synced(t)
	svc.FailNextList(http.StatusBadGateway, "")
	for k, it := range f.sync() {
		if it.State != daemon.StateFailed || it.Cause != daemon.CauseStorageError {
			t.Errorf("%s: %+v, want failed (storage_error)", k, it)
		}
	}
	if len(f.state().Queue) != 0 {
		t.Fatalf("queue %+v", f.state().Queue)
	}
	f.clock.advance(29 * time.Second)
	f.tick()
	if b := f.binding("eden", synthtest.TitleA); b.State != daemon.StateFailed {
		t.Fatalf("tried again before retryEvery: %+v", b)
	}
	f.clock.advance(time.Second)
	f.tick()
	for _, b := range f.state().Bindings {
		if b.State != daemon.StateUpToDate {
			t.Errorf("%s/%s after the retry: %+v", b.Adapter, b.TitleID, b)
		}
	}
	// Nothing more to try: later ticks do not synchronise.
	f.clock.advance(time.Minute)
	f.tick()
}

// INV-3, INV-4: an entry queued offline on a base that is no longer the
// Head of the Service would meet a 409: once the Service is back with
// another Head, it is not written into Lichii, whose write was pending; the
// Service keeps it in a Conflict.
func TestStaleQueueEntryIsNotPropagated(t *testing.T) {
	f, svc := synced(t)
	oldA := f.idOf("lichii", synthtest.TitleA)
	f.procs.set("lichii.exe")
	svc.Down()
	newA := f.play("eden", synthtest.TitleA, "offline, while Lichii is open")
	f.finish("eden")
	if b := f.binding("lichii", synthtest.TitleA); b.PendingWrite == nil || *b.PendingWrite != newA {
		t.Fatalf("pending write %v", b.PendingWrite)
	}
	lichiiBefore := snapshot(t, f.dir("lichii", synthtest.TitleA))
	other := "sha256:" + strings.Repeat("e", 64)
	svc.Up()
	svc.SetHead(keyA(), other)
	f.procs.set()

	items := f.sync()
	for _, emu := range []string{"eden", "lichii"} {
		if it := items[emu+"/"+synthtest.TitleA]; it.Written || it.State != daemon.StateConflict {
			t.Errorf("%s: %+v, want conflict, nothing written", emu, it)
		}
	}
	sameTree(t, lichiiBefore, snapshot(t, f.dir("lichii", synthtest.TitleA)))
	if got := f.idOf("lichii", synthtest.TitleA); got != oldA {
		t.Errorf("Lichii holds %s, want %s", got, oldA)
	}
	if got := f.idOf("eden", synthtest.TitleA); got != newA {
		t.Errorf("Eden holds %s, want %s", got, newA)
	}
	if b := f.binding("lichii", synthtest.TitleA); b.PendingWrite != nil {
		t.Errorf("pending write %v", b.PendingWrite)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != other || cs[0].Incoming != newA {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// E02-REQ-40: upload_pending only when the content of a Binding is the
// Version that waits in the queue; content that moved on since follows its
// content, in sync as in status.
func TestUploadPendingFollowsTheContent(t *testing.T) {
	f, svc := synced(t)
	svc.Down()
	v1 := f.play("eden", synthtest.TitleA, "queued offline")
	f.finish("eden")
	f.play("eden", synthtest.TitleA, "half written")
	f.clock.onSleep = func() { f.play("eden", synthtest.TitleA, "fully written") }
	items := f.finish("eden")
	f.clock.onSleep = nil
	if it := items["eden/"+synthtest.TitleA]; it.State != daemon.StateLocalChanges || it.Cause != daemon.CauseUnstable {
		t.Errorf("eden: %+v, want local_changes (unstable), not upload_pending", it)
	}
	if it := items["lichii/"+synthtest.TitleA]; it.VersionID != v1 || it.State != daemon.StateUploadPending {
		t.Errorf("lichii: %+v, want upload_pending (it holds the queued Version)", it)
	}
	if q := f.state().Queue; len(q) != 1 || q[0].VersionID != v1 {
		t.Fatalf("queue %+v", q)
	}

	// The player loads back the save that waits: status measures the folder
	// again and finds the queued Version.
	if got := f.play("eden", synthtest.TitleA, "queued offline"); got != v1 {
		t.Fatalf("Eden holds %s, want %s", got, v1)
	}
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if s.Key.TitleID == synthtest.TitleA && b.State != daemon.StateUploadPending {
				t.Errorf("status %s/A: %+v, want upload_pending", b.Adapter, b)
			}
		}
	}
}

// OKR-4: for an emulator whose exit the loop sees, the delay counts from
// the last tick that saw it run, an upper bound of the real exit: it is
// never under-estimated.
func TestTickDelayCountsFromTheLastTickThatSawTheEmulator(t *testing.T) {
	f, svc := synced(t)
	f.procs.set("eden.exe")
	f.tick()
	newA := f.play("eden", synthtest.TitleA, "session")
	f.clock.advance(5 * time.Second)
	f.tick() // Eden still runs: the mark moves to this tick
	f.clock.advance(5 * time.Second)
	f.procs.set()
	f.tick() // Eden is gone: finish, 10 s of stability window, then sent
	if head, _ := svc.Head(keyA()); head != newA {
		t.Fatalf("Head %s, want %s", head, newA)
	}
	d := f.state().UploadDelays
	if len(d) != 1 || d[0] != (state.UploadDelay{VersionID: newA, DelayMS: 15_000}) {
		t.Errorf("delays %+v, want 15000 ms (5 s since the last tick that saw Eden, 10 s of window)", d)
	}
}

// E02-REQ-35: the size of the base comes back with the base after a
// refusal or a 409, so that no shrink is seen where there is none.
func TestBaseSizeIsRestoredWithTheBase(t *testing.T) {
	f, svc := synced(t)
	size := func(emulator string) int64 {
		m, err := version.Build(f.dir(emulator, synthtest.TitleA), []string{"**"})
		if err != nil {
			t.Fatal(err)
		}
		return m.SizeBytes()
	}
	oldA, oldSize := f.idOf("eden", synthtest.TitleA), size("eden")
	// Lichii stays open: nothing is written into it, only Eden's base moves.
	f.procs.set("lichii.exe")

	f.play("eden", synthtest.TitleA, strings.Repeat("big progress ", 200))
	svc.FailNextCommit(http.StatusBadRequest, protocol.CodeInvalidRequest)
	f.sync()
	b := f.binding("eden", synthtest.TitleA)
	if b.BaseVersionID == nil || *b.BaseVersionID != oldA || b.BaseSizeBytes == nil || *b.BaseSizeBytes != oldSize {
		t.Fatalf("after a refusal: base %v, size %v; want %s, %d", b.BaseVersionID, b.BaseSizeBytes, oldA, oldSize)
	}
	// Smaller than half the refused Version, not than half the base: sent.
	small := f.play("eden", synthtest.TitleA, "small save")
	if size("eden")*2 < oldSize {
		t.Fatal("test data: the small save must not shrink the base")
	}
	if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) || it.VersionID != small {
		t.Errorf("small save: %+v, want sent", it)
	}

	// A 409 gives the base back with its size as well: a Version queued
	// offline moves the base, then the Service is back with another Head.
	baseA, baseSize := small, size("eden")
	svc.Down()
	f.play("eden", synthtest.TitleA, strings.Repeat("other big progress ", 200))
	f.sync()
	svc.Up()
	svc.SetHead(keyA(), "sha256:"+strings.Repeat("f", 64))
	f.sync()
	if cs := svc.Conflicts(keyA()); len(cs) != 1 {
		t.Fatalf("Service conflicts %+v, want the 409 of the queued Version", cs)
	}
	b = f.binding("eden", synthtest.TitleA)
	if b.BaseVersionID == nil || *b.BaseVersionID != baseA || b.BaseSizeBytes == nil || *b.BaseSizeBytes != baseSize {
		t.Errorf("after a 409: base %v, size %v; want %s, %d", b.BaseVersionID, b.BaseSizeBytes, baseA, baseSize)
	}
}

// A Binding of an emulator no longer in the catalogue has no Save key: the
// key is left out of the JSON, as the contract of the local API says.
func TestUnknownAdapterHasNoKey(t *testing.T) {
	f, _ := synced(t)
	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	c.Adapters = slices.DeleteFunc(c.Adapters, func(a adapters.Adapter) bool { return a.ID == "lichii" })
	f.cat = c
	f.reopen()
	res, err := f.ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	unknown := 0
	for _, it := range res.Items {
		if it.Adapter != "lichii" {
			continue
		}
		unknown++
		if it.State != daemon.StateFailed || it.Cause != daemon.CauseUnknownAdapter || it.Key != (protocol.SaveKey{}) {
			t.Errorf("lichii item %+v", it)
		}
		raw, err := json.Marshal(it)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"key"`) {
			t.Errorf("item JSON %s holds a key", raw)
		}
	}
	if unknown != 2 {
		t.Errorf("%d items of lichii, want 2", unknown)
	}
	st := f.status()
	keyless := 0
	for _, s := range st.Saves {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if s.Key == (protocol.SaveKey{}) {
			keyless++
			if strings.Contains(string(raw), `"key"`) || len(s.Bindings) != 2 {
				t.Errorf("save without key: %s", raw)
			}
			continue
		}
		if !strings.Contains(string(raw), `"key"`) {
			t.Errorf("save %s has no key", raw)
		}
	}
	if keyless != 1 {
		t.Errorf("%d saves without key, want 1", keyless)
	}
}

// Follow-up review M-11: a Save first committed by this device takes the
// id the Service answers, so that the next run follows it through the
// cursor of the changes feed instead of asking every Save again.
func TestCommitRecordsTheSaveID(t *testing.T) {
	f, _ := synced(t)
	st := f.state()
	if len(st.Saves) == 0 {
		t.Fatal("test setup: no Save")
	}
	for _, sv := range st.Saves {
		if sv.SaveID == "" {
			t.Errorf("Save %+v has no id after its first commit", sv.Key)
		}
	}
}

// E04-REQ-09: status names each emulator by its display name in the
// catalogue, so that an interface never shows an Adapter id; a Binding
// whose Adapter left the catalogue has no name.
func TestStatusNamesTheEmulator(t *testing.T) {
	f, _ := synced(t)
	names := map[string]string{"eden": "Eden", "lichii": "Lichii"}
	seen := 0
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			seen++
			if want := names[b.Adapter]; b.DisplayName != want {
				t.Errorf("%s/%s: display name %q, want %q", b.Adapter, s.Key.TitleID, b.DisplayName, want)
			}
			raw, err := json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"display_name":"`+names[b.Adapter]+`"`) {
				t.Errorf("binding JSON %s has no display_name", raw)
			}
		}
	}
	if seen != 4 {
		t.Fatalf("%d bindings, want 4", seen)
	}

	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	c.Adapters = slices.DeleteFunc(c.Adapters, func(a adapters.Adapter) bool { return a.ID == "lichii" })
	f.cat = c
	f.reopen()
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if b.Adapter == "lichii" && b.DisplayName != "" {
				t.Errorf("lichii out of the catalogue: display name %q, want none", b.DisplayName)
			}
			if b.Adapter == "eden" && b.DisplayName != "Eden" {
				t.Errorf("eden: display name %q", b.DisplayName)
			}
		}
	}
}

// E04-REQ-16: status says whether the last synchronisation reached the
// Service: false before any, true after a run that could not reach it,
// false again once a run reaches it.
func TestStatusReportsOffline(t *testing.T) {
	f, svc := synced(t)
	if f.status().Offline {
		t.Error("offline after a synchronisation that reached the Service")
	}
	svc.Down()
	f.sync()
	st := f.status()
	if !st.Offline {
		t.Error("not offline after a synchronisation that could not reach the Service")
	}
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"offline":true`) {
		t.Errorf("status JSON %s has no offline:true", raw)
	}
	svc.Up()
	f.sync()
	if f.status().Offline {
		t.Error("still offline after a synchronisation that reached the Service")
	}

	// A new process has not tried to reach the Service yet: not offline.
	svc.Down()
	f.sync()
	f.reopen()
	if f.status().Offline {
		t.Error("offline before any synchronisation of this process")
	}
}

// E04-REQ-16: a Service that answers, even busy (503 too_many_uploads), is
// online; only a Service out of reach makes status offline.
func TestStatusBusyServiceIsNotOffline(t *testing.T) {
	f, svc := synced(t)
	svc.FailNextList(http.StatusServiceUnavailable, protocol.CodeTooManyUploads)
	f.sync()
	if f.status().Offline {
		t.Error("offline after a synchronisation that the Service answered with 503 too_many_uploads")
	}
	// A gateway that answers for a stopped Service (502) is no transport
	// error either.
	svc.FailNextList(http.StatusBadGateway, "")
	f.sync()
	if f.status().Offline {
		t.Error("offline after a synchronisation that a gateway answered with 502")
	}
	svc.Down()
	f.sync()
	if !f.status().Offline {
		t.Error("not offline after a synchronisation that could not reach the Service")
	}
}
