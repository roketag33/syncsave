package daemon_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// The content of TitleA that synced writes in Eden: the Head of keyA.
var headFilesA = map[string]string{"save.bin": "progress of game A", "meta/system.dat": "game A metadata"}

// forkRoot is the root of the Ryujinx fork under the APPDATA of f.
func (f *fixture) forkRoot() string { return filepath.Join(f.appdata, "Ryujinx") }

// forkSave writes the index of the fork of f, with the entries of the games
// of RyujinxProfile, and the save folder of each game that has files (nil:
// an entry without a folder); it returns the index bytes and the folders by
// game.
func (f *fixture) forkSave(games map[string]map[string]string) ([]byte, map[string]string) {
	f.t.Helper()
	var entries []synthtest.IndexEntry
	dirs := map[string]string{}
	id := uint64(1)
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		files, ok := games[title]
		if !ok {
			continue
		}
		e := synthtest.AccountEntry(f.t, title, synthtest.RyujinxProfile, id)
		id++
		entries = append(entries, e)
		if files != nil {
			dirs[title] = synthtest.RyujinxSave(f.t, f.forkRoot(), e, files)
		}
	}
	data := synthtest.Imkvdb(entries...)
	synthtest.RyujinxIndex(f.t, f.forkRoot(), data)
	return data, dirs
}

// indexOf reads the index of the fork of f.
func (f *fixture) indexOf() []byte {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.forkRoot(), "bis", "system", "save", "8000000000000000", "0", "imkvdb.arc"))
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

// idIn is the Version id of a save folder.
func idIn(t *testing.T, dir string) string {
	t.Helper()
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// forkDevice is a Device of the Player of svc (token Token2) with the Ryujinx
// fork only, whose index holds the given games.
func forkDevice(t *testing.T, svc *servicetest.Service, games map[string]map[string]string) (*fixture, []byte, map[string]string) {
	t.Helper()
	f := newFixture(t)
	data, dirs := f.forkSave(games)
	f.enrollToken(svc, servicetest.Token2)
	f.scan()
	return f, data, dirs
}

// findStatus returns the status of the Binding of adapter in the Save key,
// nil when there is none.
func findStatus(res daemon.StatusResult, key protocol.SaveKey, adapter string) *daemon.StatusBinding {
	for _, s := range res.Saves {
		if s.Key != key {
			continue
		}
		for i, b := range s.Bindings {
			if b.Adapter == adapter {
				return &s.Bindings[i]
			}
		}
	}
	return nil
}

// E03-REQ-20, E03-REQ-21, E03-REQ-22, AD-07: a save made in Eden on a first
// Device goes on in the fork on a second Device, where the game already has
// a save: the Version is written in the folder 0 of its SaveDataId and
// nowhere else, the index stays the same byte for byte. While the fork runs,
// the write waits and neither the index nor the folder is touched.
func TestForkFollowsEdenOnAnotherDevice(t *testing.T) {
	a, svc := synced(t)
	head, _ := svc.Head(keyA())
	b, index, dirs := forkDevice(t, svc, map[string]map[string]string{synthtest.TitleA: headFilesA})
	dir := dirs[synthtest.TitleA]
	if idIn(t, dir) != head {
		t.Fatal("test data: the fork does not hold the Head")
	}
	// The first synchronisation finds the same content: the Head is its base.
	it := b.sync()["ryujinx/"+synthtest.TitleA]
	if it.State != daemon.StateUpToDate || it.Written || it.ProfileID != synthtest.RyujinxProfile {
		t.Fatalf("first sync of the fork: %+v", it)
	}
	if bb := b.binding("ryujinx", synthtest.TitleA); bb.BaseVersionID == nil || *bb.BaseVersionID != head {
		t.Fatalf("base %v, want %s", bb.BaseVersionID, head)
	}

	newA := a.play("eden", synthtest.TitleA, "played in Eden on the PC")
	a.finish("eden")
	if h, _ := svc.Head(keyA()); h != newA {
		t.Fatalf("Head %s, want %s", h, newA)
	}

	// The fork runs: nothing is written, the index and the folder stay.
	b.procs.set("ryujinx.exe")
	before := snapshot(t, b.forkRoot())
	it = b.sync()["ryujinx/"+synthtest.TitleA]
	if it.Written || it.State != daemon.StateBehind || it.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("fork running: %+v, want behind (emulator_running)", it)
	}
	b.tick()
	sameTree(t, before, snapshot(t, b.forkRoot()))
	if !bytes.Equal(b.indexOf(), index) {
		t.Fatal("the index changed while the fork ran")
	}

	// The fork closes: the loop writes the Version in place.
	b.procs.set()
	b.tick()
	if got := idIn(t, dir); got != newA {
		t.Fatalf("the fork holds %s, want %s", got, newA)
	}
	if got := readFile(t, filepath.Join(dir, "save.bin")); got != "played in Eden on the PC" {
		t.Errorf("save.bin %q", got)
	}
	if !bytes.Equal(b.indexOf(), index) {
		t.Error("the index changed")
	}
	bb := b.binding("ryujinx", synthtest.TitleA)
	if bb.PendingWrite != nil || bb.BaseVersionID == nil || *bb.BaseVersionID != newA {
		t.Errorf("Binding after the write: %+v", bb)
	}
	// Nothing else was created: only the folder 0 of the SaveDataId changed.
	after := snapshot(t, b.forkRoot())
	for p := range after {
		if _, ok := before[p]; !ok && filepath.Dir(p) != dir && p != dir {
			t.Errorf("created %s", p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok && filepath.Dir(p) != dir {
			t.Errorf("removed %s", p)
		}
	}
	noLeftovers(t, dir)
	for _, p := range []string{
		filepath.Join(b.appdata, "eden"),
		filepath.Join(b.forkRoot(), "bis", "user", "save", "0000000000000002"),
	} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s was created: %v", p, err)
		}
	}
}

// E03-REQ-23, E03-REQ-24, INV-17: a third Device whose fork has no entry
// for a game of the account writes nothing and asks, through the local API,
// to launch the game once. Once the game made its save, its Binding is a
// first Binding: another content opens a Conflict of two Versions; the same
// content takes the Head as its base.
func TestForkGameNotLaunched(t *testing.T) {
	for _, same := range []bool{false, true} {
		_, svc := synced(t)
		head, _ := svc.Head(keyA())
		c, index, _ := forkDevice(t, svc, map[string]map[string]string{})
		before := snapshot(t, c.appdata)
		items := c.sync()
		if len(items) != 0 {
			t.Errorf("items %+v, want none", items)
		}
		sameTree(t, before, snapshot(t, c.appdata))
		if !bytes.Equal(c.indexOf(), index) {
			t.Error("the index changed")
		}
		st := c.status()
		for _, key := range []protocol.SaveKey{keyA(), keyB()} {
			sb := findStatus(st, key, "ryujinx")
			if sb == nil || sb.State != daemon.StateFailed || sb.Cause != daemon.CauseGameNotLaunched || sb.DisplayName != "Ryujinx (Ryubing)" {
				t.Errorf("status of %s: %+v, want failed (game_not_launched)", key.TitleID, sb)
			}
		}
		sameTree(t, before, snapshot(t, c.appdata))

		// The player launches the game once: the fork creates its save.
		files := map[string]string{"save.bin": "a new game started on the fork"}
		if same {
			files = headFilesA
		}
		_, dirs := c.forkSave(map[string]map[string]string{synthtest.TitleA: files})
		mine := idIn(t, dirs[synthtest.TitleA])
		// Status does not bind: the save it finds is enough to stop asking.
		st = c.status()
		if sb := findStatus(st, keyA(), "ryujinx"); sb != nil && sb.Cause == daemon.CauseGameNotLaunched {
			t.Errorf("same %v: status right after the launch %+v", same, sb)
		}
		if sb := findStatus(st, keyB(), "ryujinx"); sb == nil || sb.Cause != daemon.CauseGameNotLaunched {
			t.Errorf("same %v: status of TitleB right after the launch %+v", same, sb)
		}
		it := c.sync()["ryujinx/"+synthtest.TitleA]
		if it.Written {
			t.Errorf("same %v: the first Binding was written over: %+v", same, it)
		}
		cs := svc.Conflicts(keyA())
		bb := c.binding("ryujinx", synthtest.TitleA)
		if same {
			if it.State != daemon.StateUpToDate || len(cs) != 0 || bb.BaseVersionID == nil || *bb.BaseVersionID != head {
				t.Errorf("same content: %+v, conflicts %+v, base %v", it, cs, bb.BaseVersionID)
			}
		} else {
			if it.State != daemon.StateConflict || len(cs) != 1 || cs[0].Head != head || cs[0].Incoming != mine {
				t.Errorf("another content: %+v, conflicts %+v", it, cs)
			}
			if got := idIn(t, dirs[synthtest.TitleA]); got != mine {
				t.Errorf("the fork holds %s, want its own %s", got, mine)
			}
		}
		if sb := findStatus(c.status(), keyA(), "ryujinx"); sb == nil || sb.Cause == daemon.CauseGameNotLaunched {
			t.Errorf("same %v: status after the launch %+v", same, sb)
		}
		// TitleB is still not launched on the fork.
		if sb := findStatus(c.status(), keyB(), "ryujinx"); sb == nil || sb.Cause != daemon.CauseGameNotLaunched {
			t.Errorf("same %v: status of TitleB %+v", same, sb)
		}
	}
}

// E03-REQ-25, INV-9: the index of a bound fork becomes truncated, then of an
// unknown format: its Bindings and the games of the account fail with the
// cause, nothing is written even though the Head moved, and the index is
// left as it is.
func TestForkIndexUnreadable(t *testing.T) {
	a, svc := synced(t)
	b, good, dirs := forkDevice(t, svc, map[string]map[string]string{synthtest.TitleA: headFilesA})
	b.sync()
	a.play("eden", synthtest.TitleA, "played in Eden after the fork was bound")
	a.finish("eden")
	for _, c := range []struct {
		name  string
		index []byte
		cause string
	}{
		{"truncated", good[:len(good)-7], daemon.CauseSaveIndexUnreadable},
		{"unknown format", append([]byte("XXXX"), good[4:]...), daemon.CauseSaveIndexUnknownFormat},
	} {
		synthtest.RyujinxIndex(t, b.forkRoot(), c.index)
		before := snapshot(t, b.forkRoot())
		it := b.sync()["ryujinx/"+synthtest.TitleA]
		if it.State != daemon.StateFailed || it.Cause != c.cause || it.Written || it.Error == "" {
			t.Errorf("%s: %+v, want failed (%s)", c.name, it, c.cause)
		}
		sameTree(t, before, snapshot(t, b.forkRoot()))
		if !bytes.Equal(b.indexOf(), c.index) {
			t.Errorf("%s: the index changed", c.name)
		}
		st := b.status()
		for _, key := range []protocol.SaveKey{keyA(), keyB()} {
			if sb := findStatus(st, key, "ryujinx"); sb == nil || sb.State != daemon.StateFailed || sb.Cause != c.cause {
				t.Errorf("%s: status of %s: %+v", c.name, key.TitleID, sb)
			}
		}
		if got := readFile(t, filepath.Join(dirs[synthtest.TitleA], "save.bin")); got != headFilesA["save.bin"] {
			t.Errorf("%s: save.bin %q", c.name, got)
		}
	}
	// The index is readable again: the write happens.
	synthtest.RyujinxIndex(t, b.forkRoot(), good)
	if it := b.sync()["ryujinx/"+synthtest.TitleA]; !it.Written || it.State != daemon.StateUpToDate {
		t.Errorf("readable index: %+v", it)
	}
	if !bytes.Equal(b.indexOf(), good) {
		t.Error("the index changed")
	}
}

// E03-REQ-26: Eden and the fork on one Device keep the same TitleID: one
// Save, two Bindings; a game played in Eden reaches the fork at its finish.
func TestEdenAndForkShareTheSave(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, headFilesA)
	index, dirs := f.forkSave(map[string]map[string]string{synthtest.TitleA: headFilesA})
	f.enroll(svc)
	res := f.scan()
	if len(res.Saves) != 1 || res.Saves[0].Key != keyA() || len(res.Saves[0].Bindings) != 2 {
		t.Fatalf("saves %+v, want one Save with two Bindings", res.Saves)
	}
	got := map[string]string{}
	for _, b := range res.Saves[0].Bindings {
		got[b.Adapter] = b.ProfileID
	}
	if got["eden"] != synthtest.ProfileA || got["ryujinx"] != synthtest.RyujinxProfile {
		t.Errorf("bindings %v", got)
	}
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate {
			t.Fatalf("first sync %s: %+v", k, it)
		}
	}
	newA := f.play("eden", synthtest.TitleA, "played in Eden next to the fork")
	if it := f.finish("eden")["ryujinx/"+synthtest.TitleA]; !it.Written {
		t.Errorf("fork after the finish of Eden: %+v", it)
	}
	if idIn(t, dirs[synthtest.TitleA]) != newA {
		t.Error("the fork does not hold the Version of Eden")
	}
	if !bytes.Equal(f.indexOf(), index) {
		t.Error("the index changed")
	}
}

// INV-3: the fork holds a change not sent yet when a newer Head arrives:
// nothing is written over it; the change leaves first and, the Head having
// moved, opens a Conflict.
func TestForkUnsentChangeIsNotOverwritten(t *testing.T) {
	a, svc := synced(t)
	b, _, dirs := forkDevice(t, svc, map[string]map[string]string{synthtest.TitleA: headFilesA})
	dir := dirs[synthtest.TitleA]
	b.sync()
	newA := a.play("eden", synthtest.TitleA, "played on the PC")
	a.finish("eden")
	synthtest.RyujinxSave(t, b.forkRoot(), synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1),
		map[string]string{"save.bin": "played in the fork, not sent"})
	mine := idIn(t, dir)
	it := b.sync()["ryujinx/"+synthtest.TitleA]
	if it.Written || it.State != daemon.StateConflict {
		t.Errorf("fork: %+v, want conflict, nothing written", it)
	}
	if got := idIn(t, dir); got != mine {
		t.Errorf("the fork holds %s, want its own %s", got, mine)
	}
	if cs := svc.Conflicts(keyA()); len(cs) != 1 || cs[0].Head != newA || cs[0].Incoming != mine {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// E03-REQ-23: a Daemon upgraded from before story 3.2 holds a valid cursor
// and listed Saves but no list of the Saves of the account: its next
// synchronisation asks the changes feed without a cursor once, so that a
// game of the account that does not move (TitleB) is known.
func TestAccountSavesListedOnceAfterUpgrade(t *testing.T) {
	_, svc := synced(t)
	b, _, _ := forkDevice(t, svc, map[string]map[string]string{synthtest.TitleA: headFilesA})
	b.sync()
	st := b.state()
	if st.ChangesCursor == "" || !st.AccountSavesListed {
		t.Fatalf("test setup: cursor %q, listed %v", st.ChangesCursor, st.AccountSavesListed)
	}
	st.AccountSaves, st.AccountSavesListed = nil, false
	if err := state.Save(b.stateDir, st); err != nil {
		t.Fatal(err)
	}
	b.sync()
	st = b.state()
	if !st.AccountSavesListed || !slices.Equal(st.AccountSaves, []protocol.SaveKey{keyA(), keyB()}) {
		t.Errorf("account saves %+v, listed %v; want the full list", st.AccountSaves, st.AccountSavesListed)
	}
	if sb := findStatus(b.status(), keyB(), "ryujinx"); sb == nil || sb.Cause != daemon.CauseGameNotLaunched {
		t.Errorf("status of TitleB %+v", sb)
	}
}
