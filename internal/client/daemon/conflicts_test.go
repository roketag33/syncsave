package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func (f *fixture) conflicts() daemon.ConflictsResult {
	f.t.Helper()
	res, err := f.ops.Conflicts(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) resolve(ref string) daemon.ResolveResult {
	f.t.Helper()
	res, err := f.ops.Resolve(context.Background(), ref)
	if err != nil {
		f.t.Fatal(err)
	}
	f.items(res.Sync)
	return res
}

func (f *fixture) later(ref string) daemon.LaterResult {
	f.t.Helper()
	res, err := f.ops.Later(context.Background(), ref)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) history(adapter, title string) daemon.HistoryResult {
	f.t.Helper()
	res, err := f.ops.History(context.Background(), adapter, title)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) restore(adapter, title, ref string) daemon.RestoreResult {
	f.t.Helper()
	res, err := f.ops.Restore(context.Background(), adapter, title, ref)
	if err != nil {
		f.t.Fatal(err)
	}
	f.items(res.Sync)
	return res
}

// sizeOf is the size of the Version a save folder holds.
func (f *fixture) sizeOf(emulator, title string) int64 {
	f.t.Helper()
	m, err := version.Build(f.dir(emulator, title), []string{"**"})
	if err != nil {
		f.t.Fatal(err)
	}
	return m.SizeBytes()
}

// vaulted checks that the vault of a Binding holds an archive of id.
func (f *fixture) vaulted(adapter, title, id string) {
	f.t.Helper()
	b := f.binding(adapter, title)
	for _, rel := range b.Vault {
		if !strings.Contains(rel, strings.TrimPrefix(id, "sha256:")) {
			continue
		}
		file, err := os.Open(filepath.Join(f.stateDir, filepath.FromSlash(rel)))
		if err != nil {
			f.t.Fatal(err)
		}
		_, err = version.VerifyArchive(file, id, 1<<30)
		file.Close()
		if err != nil {
			f.t.Errorf("vault archive of %s: %v", id, err)
		}
		return
	}
	f.t.Errorf("vault of %s/%s %v holds no archive of %s", adapter, title, b.Vault, id)
}

// twoDeviceConflict builds the Conflict of E02-REQ-49: the PC (A) prepares
// Eden, plays 2 h and finishes; meanwhile the VM (B), which had the former
// Head, saved other progress outside of any prepare and synchronises: the
// Service keeps both Versions in a Conflict.
func twoDeviceConflict(t *testing.T) (a, b *fixture, svc *servicetest.Service, vA, vB, conflictID string) {
	t.Helper()
	a, svc = synced(t)
	b = device2(t, svc, nil)
	if it := b.sync()["eden/"+synthtest.TitleA]; !it.Written {
		t.Fatalf("test setup: the VM did not get the Head: %+v", it)
	}
	a.prepare("eden")
	a.clock.advance(2 * time.Hour)
	vA = a.play("eden", synthtest.TitleA, "two hours on the PC")
	if it := a.finish("eden")["eden/"+synthtest.TitleA]; !sent(it) {
		t.Fatalf("test setup: the PC did not send: %+v", it)
	}
	vB = b.play("eden", synthtest.TitleA, "played on the VM meanwhile")
	if it := b.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict || it.Written {
		t.Fatalf("test setup: the VM %+v, want conflict", it)
	}
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != vA || cs[0].Incoming != vB {
		t.Fatalf("test setup: Service conflicts %+v", cs)
	}
	return a, b, svc, vA, vB, cs[0].ID
}

// E02-REQ-49, INV-5: the two Versions of a Conflict are shown alike, in the
// order the Service received them, with where they come from, the length
// of their session, their reception time and their size; nothing marks one
// of them. The list reads the Service without writing the state; offline,
// it is what this device knows.
func TestConflictsListsBothVersions(t *testing.T) {
	a, b, svc, vA, vB, id := twoDeviceConflict(t)
	stateBefore, err := os.ReadFile(filepath.Join(b.stateDir, state.FileName))
	if err != nil {
		t.Fatal(err)
	}
	res := b.conflicts()
	if res.Offline || len(res.Conflicts) != 1 {
		t.Fatalf("conflicts %+v", res)
	}
	c := res.Conflicts[0]
	if c.Key != keyA() || c.ConflictID != id || c.Postponed || !c.KnownHere || len(c.Versions) != 2 {
		t.Fatalf("conflict %+v", c)
	}
	pc, vm := c.Versions[0], c.Versions[1]
	if pc.VersionID != vA || pc.DeviceName != servicetest.DeviceName || pc.ThisDevice || pc.Adapter != "" ||
		pc.SessionDurationMS == nil || *pc.SessionDurationMS != 7_200_000 || pc.ReceivedAt == nil ||
		pc.SizeBytes == nil || *pc.SizeBytes != a.sizeOf("eden", synthtest.TitleA) {
		t.Errorf("Version of the PC %+v", pc)
	}
	if vm.VersionID != vB || vm.DeviceName != servicetest.DeviceName2 || !vm.ThisDevice || vm.Adapter != "eden" ||
		vm.SessionDurationMS != nil || vm.ReceivedAt == nil || !vm.ReceivedAt.After(*pc.ReceivedAt) ||
		vm.SizeBytes == nil || *vm.SizeBytes != b.sizeOf("eden", synthtest.TitleA) {
		t.Errorf("Version of the VM %+v", vm)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "recommend") {
		t.Errorf("a Version is marked: %s", raw)
	}
	stateAfter, err := os.ReadFile(filepath.Join(b.stateDir, state.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stateBefore, stateAfter) {
		t.Error("conflicts wrote the state")
	}

	// Seen from the PC, the same two Versions, the other way round for
	// "this device"; the PC has not synchronised since, so it does not know
	// the Conflict yet.
	pcView := a.conflicts()
	if len(pcView.Conflicts) != 1 || len(pcView.Conflicts[0].Versions) != 2 || pcView.Conflicts[0].KnownHere {
		t.Fatalf("PC view %+v", pcView)
	}
	if v := pcView.Conflicts[0].Versions[0]; v.VersionID != vA || !v.ThisDevice || v.Adapter != "eden" {
		t.Errorf("PC view of its Version %+v", v)
	}
	if v := pcView.Conflicts[0].Versions[1]; v.VersionID != vB || v.ThisDevice || v.Adapter != "" || v.DeviceName != servicetest.DeviceName2 {
		t.Errorf("PC view of the VM Version %+v", v)
	}

	// Offline: the Conflicts known here, with what this device knows.
	svc.Down()
	off := b.conflicts()
	if !off.Offline || len(off.Conflicts) != 1 || off.Conflicts[0].ConflictID != id || len(off.Conflicts[0].Versions) != 2 {
		t.Fatalf("offline conflicts %+v", off)
	}
	ids := []string{}
	for _, v := range off.Conflicts[0].Versions {
		ids = append(ids, v.VersionID)
		if v.ReceivedAt != nil {
			t.Errorf("offline, a reception time is known: %+v", v)
		}
		if v.VersionID == vB && (!v.ThisDevice || v.Adapter != "eden") {
			t.Errorf("offline Version of the VM %+v", v)
		}
	}
	if !slices.Contains(ids, vA) || !slices.Contains(ids, vB) {
		t.Errorf("offline Versions %v", ids)
	}
}

// E02-REQ-50, INV-4, INV-7, INV-8: the player of the VM keeps the Version
// of the PC: the Conflict is closed with it as the Head, both Versions stay
// in the history, the VM folder now holds it and its own version is in the
// vault.
func TestResolveTakesTheOtherDevice(t *testing.T) {
	_, b, svc, vA, vB, id := twoDeviceConflict(t)
	res := b.resolve(strings.TrimPrefix(vA, "sha256:")[:8])
	if res.Chosen != vA || res.Head != vA || res.ConflictID != id || res.Key != keyA() {
		t.Errorf("resolve %+v", res)
	}
	it := b.items(res.Sync)["eden/"+synthtest.TitleA]
	if it.State != daemon.StateUpToDate || !it.Written || it.Head != vA {
		t.Errorf("sync after the choice: %+v", it)
	}
	if head, _ := svc.Head(keyA()); head != vA {
		t.Errorf("Head %s, want %s", head, vA)
	}
	if !svc.Resolved(id) || len(svc.Conflicts(keyA())) != 0 {
		t.Errorf("conflict %s resolved %v, open %+v", id, svc.Resolved(id), svc.Conflicts(keyA()))
	}
	if vs := svc.Versions(keyA()); !slices.Contains(vs, vA) || !slices.Contains(vs, vB) {
		t.Errorf("history %v lost a Version of the Conflict", vs)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vA {
		t.Errorf("the VM holds %s, want %s", got, vA)
	}
	b.vaulted("eden", synthtest.TitleA, vB)
	bb := b.binding("eden", synthtest.TitleA)
	if bb.ConflictID != "" || bb.ConflictVersionID != nil || bb.BaseVersionID == nil || *bb.BaseVersionID != vA {
		t.Errorf("Binding %+v", bb)
	}
	for _, sv := range b.state().Saves {
		if sv.Key == keyA() && (sv.ServiceConflictID != "" || sv.LocalConflict != nil || sv.Postponed) {
			t.Errorf("Save state %+v", sv)
		}
	}

	// The Conflict is gone: the same choice names nothing any more.
	if _, err := b.ops.Resolve(context.Background(), vA); codeOf(err) != daemon.CodeUnknownVersion {
		t.Errorf("second resolve: %v", err)
	}
	if _, err := b.ops.Resolve(context.Background(), "abc"); codeOf(err) != daemon.CodeInvalidRequest {
		t.Errorf("resolve of a short reference: %v", err)
	}
	svc.Down()
	if _, err := b.ops.Resolve(context.Background(), vA); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("resolve offline: %v", err)
	}
}

// E02-REQ-50: the player of the VM keeps its own Version: it becomes the
// Head, the VM folder is not touched, and the PC gets it at its next
// synchronisation.
func TestResolveTakesThisDevice(t *testing.T) {
	a, b, svc, vA, vB, _ := twoDeviceConflict(t)
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	res := b.resolve(vB)
	if res.Chosen != vB || res.Head != vB {
		t.Errorf("resolve %+v", res)
	}
	if it := b.items(res.Sync)["eden/"+synthtest.TitleA]; it.State != daemon.StateUpToDate || it.Written {
		t.Errorf("sync after the choice: %+v", it)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if head, _ := svc.Head(keyA()); head != vB {
		t.Errorf("Head %s, want %s", head, vB)
	}
	if vs := svc.Versions(keyA()); !slices.Contains(vs, vA) {
		t.Errorf("history %v lost the Version of the PC", vs)
	}
	items := a.sync()
	for _, emu := range []string{"eden", "lichii"} {
		if it := items[emu+"/"+synthtest.TitleA]; it.State != daemon.StateUpToDate || !it.Written {
			t.Errorf("PC %s: %+v", emu, it)
		}
		if got := a.idOf(emu, synthtest.TitleA); got != vB {
			t.Errorf("PC %s holds %s, want %s", emu, got, vB)
		}
	}
	a.vaulted("eden", synthtest.TitleA, vA)
}

// E02-REQ-51, E02-REQ-52, INV-18: deciding later asks nothing of the
// Service and writes nothing: the version of the VM stays in place, the
// Conflict stays open, a prepare leaves the folder alone; the next Version
// of the VM is attached to the open Conflict.
func TestLaterKeepsLocalVersion(t *testing.T) {
	_, b, svc, vA, _, id := twoDeviceConflict(t)
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	commits, changes, saves := svc.Commits(), svc.Calls("GET", "/v1/changes"), svc.Calls("GET", "/v1/saves")
	res := b.later("")
	if len(res.Conflicts) != 1 || res.Conflicts[0].Key != keyA() || res.Conflicts[0].ConflictID != id {
		t.Fatalf("later %+v", res)
	}
	if svc.Commits() != commits || svc.Calls("GET", "/v1/changes") != changes || svc.Calls("GET", "/v1/saves") != saves {
		t.Error("later called the Service")
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))

	if it := b.prepare("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict || it.Written {
		t.Errorf("prepare after later: %+v", it)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if cs := b.conflicts(); len(cs.Conflicts) != 1 || !cs.Conflicts[0].Postponed || cs.Conflicts[0].ConflictID != id {
		t.Errorf("conflicts after later %+v", cs)
	}

	vB2 := b.play("eden", synthtest.TitleA, "the VM plays on, the conflict postponed")
	if it := b.finish("eden")["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict || it.Written {
		t.Errorf("finish: %+v", it)
	}
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].ID != id || cs[0].Head != vA || cs[0].Incoming != vB2 {
		t.Errorf("Service conflicts %+v, want %s attached to %s", cs, vB2, id)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vB2 {
		t.Errorf("the VM holds %s, want %s", got, vB2)
	}

	// A reference that names no Conflict of this device.
	if _, err := b.ops.Later(context.Background(), "0190a1b2-c3d4-7e5f-8a9b-999999999999"); codeOf(err) != daemon.CodeUnknownVersion {
		t.Errorf("later of an unknown conflict: %v", err)
	}
}

// E02-REQ-53, E02-REQ-54, INV-7: the history lists the Versions newest
// first; restoring the 8th of 10 makes it the Head and writes it, the
// local version going to the vault. A pruned archive is gone; a Save with
// an open Conflict is decided first.
func TestRestoreOlderVersion(t *testing.T) {
	f, svc := synced(t)
	head, _ := svc.Head(keyA())
	versions := []string{head}
	for i := 1; i < 10; i++ {
		v := f.play("eden", synthtest.TitleA, fmt.Sprintf("progress %d", i))
		if it := f.sync()["eden/"+synthtest.TitleA]; !sent(it) {
			t.Fatalf("Version %d: %+v", i, it)
		}
		versions = append(versions, v)
	}
	h := f.history("eden", synthtest.TitleA)
	if h.Key != keyA() || h.SaveID == "" || len(h.Versions) != 10 {
		t.Fatalf("history %+v", h)
	}
	for i, v := range h.Versions {
		if v.VersionID != versions[9-i] || v.Head != (i == 0) || v.DeviceName != servicetest.DeviceName || v.ReceivedAt == nil {
			t.Errorf("history[%d] = %+v, want %s", i, v, versions[9-i])
		}
	}

	res := f.restore("eden", synthtest.TitleA, versions[7])
	if res.VersionID != versions[7] || res.Head != versions[7] || res.Key != keyA() {
		t.Errorf("restore %+v", res)
	}
	if got, _ := svc.Head(keyA()); got != versions[7] {
		t.Errorf("Head %s, want the 8th Version", got)
	}
	for _, emu := range []string{"eden", "lichii"} {
		if got := f.idOf(emu, synthtest.TitleA); got != versions[7] {
			t.Errorf("%s holds %s, want the 8th Version", emu, got)
		}
	}
	f.vaulted("eden", synthtest.TitleA, versions[9])
	if h := f.history("eden", synthtest.TitleA); len(h.Versions) != 10 {
		t.Errorf("restoring added a Version: %d", len(h.Versions))
	}

	if _, err := f.ops.Restore(context.Background(), "eden", synthtest.TitleA, "deadbeef"); codeOf(err) != daemon.CodeUnknownVersion {
		t.Errorf("unknown Version: %v", err)
	}
	svc.DropBlob(versions[2])
	if _, err := f.ops.Restore(context.Background(), "eden", synthtest.TitleA, versions[2]); codeOf(err) != daemon.CodeVersionGone {
		t.Errorf("pruned Version: %v", err)
	}
	if _, err := f.ops.History(context.Background(), "eden", "0400000000FF9000"); codeOf(err) != daemon.CodeUnknownSave {
		t.Errorf("history of an unknown save: %v", err)
	}

	svc.SetHead(keyA(), "sha256:"+strings.Repeat("e", 64))
	f.play("eden", synthtest.TitleA, "progress against another Head")
	if it := f.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict {
		t.Fatalf("test setup: %+v, want conflict", it)
	}
	if _, err := f.ops.Restore(context.Background(), "eden", synthtest.TitleA, versions[3]); codeOf(err) != daemon.CodeConflictOpen {
		t.Errorf("restore with an open conflict: %v", err)
	}
}

// INV-3: after deciding later, the VM plays on offline: its new Version
// waits in the queue, attached to the open Conflict. Back online, choosing
// the Version of the PC is refused: the Service does not know the waiting
// Version, which the chosen Head would replace. The folder keeps it byte
// for byte and it stays queued; the Conflict stays open.
func TestNoOverwriteResolveWithQueuedVersion(t *testing.T) {
	_, b, svc, vA, _, id := twoDeviceConflict(t)
	b.later("")
	svc.Down()
	vB2 := b.play("eden", synthtest.TitleA, "the VM plays on offline, the conflict postponed")
	if it := b.finish("eden")["eden/"+synthtest.TitleA]; it.Written {
		t.Fatalf("test setup: the offline finish wrote: %+v", it)
	}
	queued := func() bool {
		return slices.ContainsFunc(b.state().Queue, func(q state.QueueEntry) bool {
			return q.VersionID == vB2 && q.ConflictID == id
		})
	}
	if !queued() {
		t.Fatalf("test setup: queue %+v, want %s attached to %s", b.state().Queue, vB2, id)
	}
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	svc.Up()
	if _, err := b.ops.Resolve(context.Background(), vA); codeOf(err) != daemon.CodeUnsentVersion {
		t.Fatalf("resolve with a queued Version: %v, want %s", err, daemon.CodeUnsentVersion)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if got := b.idOf("eden", synthtest.TitleA); got != vB2 {
		t.Errorf("the VM holds %s, want its unsent %s", got, vB2)
	}
	if !queued() {
		t.Errorf("the unsent Version left the queue: %+v", b.state().Queue)
	}
	if svc.Resolved(id) || len(svc.Conflicts(keyA())) != 1 {
		t.Errorf("conflict %s resolved %v, open %+v", id, svc.Resolved(id), svc.Conflicts(keyA()))
	}
}

// INV-3: the player keeps the Version of the PC while Eden runs on the VM:
// nothing is written (behind, emulator_running); the write happens once
// the loop sees Eden close.
func TestNoOverwriteResolveWhileEmulatorRuns(t *testing.T) {
	_, b, _, vA, vB, _ := twoDeviceConflict(t)
	b.procs.set("eden.exe")
	before := snapshot(t, b.dir("eden", synthtest.TitleA))
	res := b.resolve(vA)
	it := b.items(res.Sync)["eden/"+synthtest.TitleA]
	if it.State != daemon.StateBehind || it.Cause != daemon.CauseEmulatorRunning || it.Written || it.Head != vA {
		t.Errorf("while Eden runs: %+v, want behind (emulator_running)", it)
	}
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	if bb := b.binding("eden", synthtest.TitleA); bb.PendingWrite == nil || *bb.PendingWrite != vA {
		t.Errorf("pending write %v", bb.PendingWrite)
	}
	b.tick() // Eden still runs
	sameTree(t, before, snapshot(t, b.dir("eden", synthtest.TitleA)))
	b.procs.set()
	b.tick() // Eden closed: the chosen Version is written
	if got := b.idOf("eden", synthtest.TitleA); got != vA {
		t.Errorf("after Eden closed: %s, want %s", got, vA)
	}
	b.vaulted("eden", synthtest.TitleA, vB)
	if bb := b.binding("eden", synthtest.TitleA); bb.PendingWrite != nil || bb.State != daemon.StateUpToDate {
		t.Errorf("Binding after the write %+v", bb)
	}
}

// INV-4, INV-5, follow-up review M-2: resolving a Conflict clears only the
// Bindings of that Conflict; a Binding that holds a side of another open
// Conflict of the same Save keeps it, and nothing is written while that
// Conflict stays open (INV-3).
func TestResolveKeepsTheSideOfAnotherConflict(t *testing.T) {
	f, svc, e, l := setupLocalConflict(t)
	f.sync()
	svc.Up()
	f.sync()
	cs := svc.Conflicts(keyA())
	if len(cs) != 1 || cs[0].Head != e || cs[0].Incoming != l {
		t.Fatalf("test setup: Service conflicts %+v", cs)
	}
	first := cs[0].ID
	// A second Conflict of the same Save, whose Head side Eden holds.
	other := "sha256:" + strings.Repeat("f", 64)
	second := svc.AddConflict(keyA(), e, other)
	st := f.state()
	for i := range st.Bindings {
		if b := &st.Bindings[i]; b.Adapter == "eden" && b.TitleID == synthtest.TitleA {
			side := e
			b.ConflictID, b.ConflictVersionID = second, &side
		}
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}

	res := f.resolve(strings.TrimPrefix(l, "sha256:")[:8])
	if res.ConflictID != first || res.Head != l || !svc.Resolved(first) {
		t.Fatalf("resolve %+v, resolved %v", res, svc.Resolved(first))
	}
	if eden := f.binding("eden", synthtest.TitleA); eden.ConflictID != second || eden.ConflictVersionID == nil || *eden.ConflictVersionID != e {
		t.Errorf("Eden lost its side of the other Conflict: %+v", eden)
	}
	if lichii := f.binding("lichii", synthtest.TitleA); lichii.ConflictID != "" || lichii.ConflictVersionID != nil || lichii.BaseVersionID == nil || *lichii.BaseVersionID != l {
		t.Errorf("Lichii after the choice: %+v", lichii)
	}
	if got := f.idOf("eden", synthtest.TitleA); got != e {
		t.Errorf("Eden was written while a Conflict of its Save stays open: %s", got)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].ID != second {
		t.Errorf("Service conflicts %+v, want the other one still open", cs)
	}
	for _, sv := range f.state().Saves {
		if sv.Key == keyA() && sv.ServiceConflictID != second {
			t.Errorf("Save state %+v, want it to follow the Conflict still open", sv)
		}
	}
}

// INV-3, INV-5, follow-up review M-3: a Version attached to a Conflict
// whose incoming side moved meanwhile is kept by the Service without
// becoming a side; the Binding then holds no side. When the Conflict is
// decided elsewhere, that Version, never offered to the choice, is not
// taken for its outcome: the folder keeps it and a new Conflict offers it.
func TestNoOverwriteAttachToAMovedConflict(t *testing.T) {
	a, b, svc, vA, vB, id := twoDeviceConflict(t)
	svc.Down()
	vB2 := b.play("eden", synthtest.TitleA, "the VM plays on from its side, offline")
	b.finish("eden")
	if q := b.state().Queue; len(q) != 1 || q[0].VersionID != vB2 || q[0].ConflictID != id || q[0].BaseVersionID == nil || *q[0].BaseVersionID != vB {
		t.Fatalf("test setup: queue %+v", q)
	}
	other := "sha256:" + strings.Repeat("e", 64)
	svc.SetIncoming(id, other) // another Binding moved the incoming side
	svc.Up()

	it := b.sync()["eden/"+synthtest.TitleA]
	if it.State != daemon.StateConflict || it.Written {
		t.Fatalf("sync of the attached Version: %+v, want conflict", it)
	}
	if bb := b.binding("eden", synthtest.TitleA); bb.ConflictID != id || bb.ConflictVersionID != nil {
		t.Errorf("Binding %+v, want no side of the Conflict", bb)
	}
	if vs := svc.Versions(keyA()); !slices.Contains(vs, vB2) {
		t.Errorf("history %v lost the attached Version", vs)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != vA || cs[0].Incoming != other {
		t.Fatalf("Service conflicts %+v", cs)
	}

	// The PC decides the Conflict: the VM does not adopt its Version as the
	// outcome; its folder keeps it and a new Conflict offers it.
	a.resolve(strings.TrimPrefix(vA, "sha256:")[:8])
	it = b.sync()["eden/"+synthtest.TitleA]
	if it.State != daemon.StateConflict || it.Written {
		t.Errorf("sync after the choice on the PC: %+v, want conflict", it)
	}
	if got := b.idOf("eden", synthtest.TitleA); got != vB2 {
		t.Errorf("the VM holds %s, want its own %s", got, vB2)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != vA || cs[0].Incoming != vB2 {
		t.Errorf("Service conflicts %+v, want a Conflict offering %s", cs, vB2)
	}
}

// Follow-up review M-5: a Service that answers with an error is not
// offline: conflicts returns service_error, as the other operations do;
// only an unreachable Service gives the list of this device.
func TestConflictsServiceErrorIsNotOffline(t *testing.T) {
	_, b, svc, _, _, _ := twoDeviceConflict(t)
	for _, c := range []struct {
		status int
		code   string
	}{{500, protocol.CodeInternalError}, {503, protocol.CodeSyncDisabled}} {
		svc.FailNextList(c.status, c.code)
		res, err := b.ops.Conflicts(context.Background())
		if codeOf(err) != daemon.CodeServiceError {
			t.Errorf("%d %s: conflicts = %+v, %v; want service_error", c.status, c.code, res, err)
		}
	}
	svc.Down()
	if res := b.conflicts(); !res.Offline || len(res.Conflicts) != 1 {
		t.Errorf("unreachable: %+v, want the offline list", res)
	}
}
