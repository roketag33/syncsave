package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// The ways of losing a progress that the review of 2026-12-31 found, one test
// each (INV-3, INV-4).

func (f *fixture) openConflicts() int {
	f.t.Helper()
	return len(f.conflicts().Conflicts)
}

// The disk of a portable emulator is unplugged: an old copy, where the emulator
// usually keeps its data, never replaces the progress of the account.
func TestAnUnpluggedDiskBringsNoOldCopy(t *testing.T) {
	for _, linked := range []bool{false, true} {
		svc := servicetest.New(t)
		f := newFixture(t)
		f.enroll(svc)
		disk := filepath.Join(t.TempDir(), "disk")
		dir := filepath.Join(disk, "Cemu")
		cemuSave(t, dir, "a progress of forty hours")
		if linked {
			if _, err := f.ops.Link(context.Background(), "cemu", dir); err != nil {
				t.Fatal(err)
			}
			f.sync()
		} else {
			f.procs.folders = map[string]string{"cemu.exe": dir}
			f.tick()
			f.procs.set("cemu.exe")
			f.tick()
			f.procs.set()
			f.tick()
		}
		head, ok := svc.Head(wiiUKey)
		if !ok {
			t.Fatal("not sent")
		}
		old := filepath.Join(f.appdata, "Cemu", "mlc01", "usr", "save", "00050000", "101c9400", "user", "80000001", "save.dat")
		retroWrite(t, old, []byte("an old copy, two hours."))
		if err := os.Rename(disk, disk+" unplugged"); err != nil {
			t.Fatal(err)
		}
		it := f.sync()["cemu/"+wiiUTitle]
		if now, _ := svc.Head(wiiUKey); now != head || it.State != daemon.StateConflict || f.openConflicts() != 1 {
			t.Errorf("linked %v: head changed %v, %+v, %d conflicts", linked, now != head, it, f.openConflicts())
		}
		// Plugged again, the progress is still the one of the account.
		if err := os.Rename(disk+" unplugged", disk); err != nil {
			t.Fatal(err)
		}
		f.sync()
		if now, _ := svc.Head(wiiUKey); now != head {
			t.Errorf("linked %v: the head changed when the disk came back", linked)
		}
	}
}

// The player showed the folder of an emulator, then moves it: its saves are
// followed again from its next start, without a question.
func TestAnEmulatorShownThenMovedIsFollowed(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	disk := t.TempDir()
	first, second := filepath.Join(disk, "Cemu"), filepath.Join(disk, "Jeux", "Cemu")
	cemuSave(t, first, "ten hours")
	if _, err := f.ops.Link(context.Background(), "cemu", first); err != nil {
		t.Fatal(err)
	}
	f.sync()
	if err := os.MkdirAll(filepath.Dir(second), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(first, second); err != nil {
		t.Fatal(err)
	}
	f.sync()
	f.procs.folders = map[string]string{"cemu.exe": second}
	f.tick()
	f.procs.set("cemu.exe")
	f.tick()
	cemuSave(t, second, "eleven hours")
	f.procs.set()
	f.tick()
	f.sync()
	if b := f.binding("cemu", wiiUTitle); b.State != daemon.StateUpToDate || b.At.Dir == "" || !strings.HasPrefix(b.At.Dir, second) {
		t.Errorf("%+v", b)
	}
	if n := len(svc.Versions(wiiUKey)); n != 2 || f.openConflicts() != 0 {
		t.Errorf("%d versions, %d conflicts", n, f.openConflicts())
	}
}

// The player deletes the save, then begins another playthrough: the new game is
// of the new one, and the first one comes back when asked.
func TestANewPlaythroughAfterADeletedSave(t *testing.T) {
	f, svc := melonAlone(t)
	if err := os.Remove(f.melonFile()); err != nil {
		t.Fatal(err)
	}
	if it := f.sync()[melonItem]; it.State != daemon.StateBehind || it.Cause != daemon.CauseSaveRemoved {
		t.Errorf("a deleted save: %+v", it)
	}
	wantFile(t, f.melonFile(), nil)
	id := activeID(t, f.playthrough(newOne), ndsHash)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
	wantHead(t, svc, ndsKey, progress1)
	wantFile(t, f.melonFile(), progress2)

	if err := os.Remove(f.melonFile()); err != nil {
		t.Fatal(err)
	}
	f.sync()
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	wantFile(t, f.melonFile(), progress1)
}

// The saves are on a card that is taken out: what is played or opened meanwhile
// never makes them pass for the ones of another playthrough when it is back.
func TestACardTakenOutMixesNoPlaythrough(t *testing.T) {
	for _, tc := range []struct {
		name string
		// away is the disk seen without the card: another card in the same slot
		// may have the same name.
		away   string
		unsent bool
	}{{"mount point", "console", false}, {"mount point, unsent", "console", true}, {"another card", "card", false}, {"another card, unsent", "card", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f, svc := melonAlone(t)
			f.disk = "card"
			f.sync()
			id := activeID(t, f.playthrough(newOne), ndsHash)
			retroWrite(t, f.melonFile(), progress2)
			f.sync()
			use := func(id string) {
				f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: id, Use: true})
			}
			use(protocol.MainID)
			wantFile(t, f.melonFile(), progress1)
			onCard := progress1
			if tc.unsent {
				onCard = synthtest.NDSSave("played on the card since")
			}
			if err := os.Remove(f.melonFile()); err != nil {
				t.Fatal(err)
			}
			f.disk = tc.away
			f.sync()
			use(id)
			f.sync()
			if tc.away != "card" {
				wantFile(t, f.melonFile(), nil)
			}
			f.disk = "card"
			retroWrite(t, f.melonFile(), onCard)
			it := f.sync()[melonItem]
			wantHead(t, svc, slotKey(ndsKey, id), progress2)
			switch {
			case !tc.unsent:
				// The first playthrough, already at the Service, gives its place.
				wantHead(t, svc, ndsKey, progress1)
				f.sync()
				wantFile(t, f.melonFile(), progress2)
			case tc.away == "card":
				wantFile(t, f.melonFile(), onCard)
				if it.State != daemon.StateConflict {
					t.Errorf("%+v", it)
				}
			default:
				wantHead(t, svc, ndsKey, onCard)
			}
		})
	}
}

// The card was out when this device got the save of the account: the one of the
// card, never synchronised, does not pass for what follows it.
func TestACardComesBackWithAnotherSave(t *testing.T) {
	f, svc := melonAlone(t)
	f.disk = "console"
	f.sync()
	f.disk = "card"
	onCard := synthtest.NDSSave("an old progress on the card")
	retroWrite(t, f.melonFile(), onCard)
	if it := f.sync()[melonItem]; it.State != daemon.StateConflict {
		t.Errorf("%+v", it)
	}
	wantHead(t, svc, ndsKey, progress1)
	wantFile(t, f.melonFile(), onCard)
}

// A game that begins writes the same blank save each time: it stays in the
// playthrough the player opened, whatever the first one began with.
func TestABlankSaveStaysInThePlaythroughOpened(t *testing.T) {
	blank := synthtest.NDSSave("blank")
	svc := servicetest.New(t)
	f := newFixture(t)
	f.melon()
	retroWrite(t, f.melonFile(), blank)
	f.enroll(svc)
	f.sync()
	retroWrite(t, f.melonFile(), progress1)
	f.sync()
	wantHead(t, svc, ndsKey, progress1)

	id := activeID(t, f.playthrough(newOne), ndsHash)
	f.procs.set("melonds.exe")
	f.tick()
	retroWrite(t, f.melonFile(), blank)
	f.tick()
	f.sync()
	retroWrite(t, f.melonFile(), progress2)
	f.procs.set()
	f.tick()
	f.sync()
	wantHead(t, svc, ndsKey, progress1)
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
	if n := f.openConflicts(); n != 0 {
		t.Errorf("%d conflicts", n)
	}
}

// The device stops while it opens another playthrough, after the vault had the
// first one already: what is played then takes the place of none, and begins
// none.
func TestACutInASecondSwitch(t *testing.T) {
	for _, begun := range []bool{true, false} {
		f, svc := melonAlone(t)
		id := activeID(t, f.playthrough(newOne), ndsHash)
		retroWrite(t, f.melonFile(), progress2)
		f.sync()
		use := func(id string) {
			f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: id, Use: true})
		}
		use(protocol.MainID)
		// The state on the disk while the write goes on.
		var cut []byte
		f.procs.onList = func() {
			raw, err := os.ReadFile(filepath.Join(f.stateDir, state.FileName))
			if err == nil && bytes.Contains(raw, []byte(`"switch":`)) {
				cut = raw
			}
		}
		opened := id
		if begun {
			use(id)
		} else {
			opened = activeID(t, f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, Name: "Troisième", Use: true}), ndsHash)
		}
		f.procs.onList = nil
		if cut == nil {
			t.Fatal("no switch seen")
		}
		if err := os.WriteFile(filepath.Join(f.stateDir, state.FileName), cut, 0o600); err != nil {
			t.Fatal(err)
		}
		played := synthtest.NDSSave("the first playthrough goes on")
		retroWrite(t, f.melonFile(), played)
		f.sync()
		wantHead(t, svc, slotKey(ndsKey, id), progress2)
		wantHead(t, svc, ndsKey, progress1)
		wantFile(t, f.melonFile(), played)
		if head, ok := svc.Head(slotKey(ndsKey, opened)); ok != begun {
			t.Errorf("begun %v: the head of the playthrough opened is %q", begun, head)
		}
		if n := f.openConflicts(); n != 1 {
			t.Errorf("begun %v: %d conflicts, want the choice of the player", begun, n)
		}
	}
}

// What somebody played stays theirs, though another person chooses their Profile
// before it was sent.
func TestAProgressStaysWithItsPerson(t *testing.T) {
	for _, online := range []bool{true, false} {
		svc := servicetest.New(t)
		f := newFixture(t)
		f.melon()
		f.enroll(svc)
		f.sync()
		res, err := f.ops.PutProfile(context.Background(), protocol.Profile{Name: "Bob"})
		if err != nil {
			t.Fatal(err)
		}
		bob := res.Profiles[1].ID
		if !online {
			svc.Down()
		}
		f.procs.set("melonds.exe")
		f.tick()
		retroWrite(t, f.melonFile(), progress1)
		f.sync()
		f.procs.set()
		svc.Up()
		if _, err := f.ops.UseProfile(context.Background(), bob); err != nil {
			t.Fatal(err)
		}
		f.sync()
		f.sync()
		wantHead(t, svc, ndsKey, progress1)
		if head, ok := svc.Head(slotKey(ndsKey, bob)); ok {
			t.Errorf("online %v: the save went to the other person: %s", online, head)
		}
		wantFile(t, f.melonFile(), nil)
	}
}

// A save that was away for a moment, put back after a playthrough was opened, is
// still the one of the first playthrough.
func TestASavePutBackBeginsNoPlaythrough(t *testing.T) {
	f, svc := melonAlone(t)
	if err := os.Remove(f.melonFile()); err != nil {
		t.Fatal(err)
	}
	f.sync()
	id := activeID(t, f.playthrough(newOne), ndsHash)
	retroWrite(t, f.melonFile(), progress1)
	f.sync()
	f.sync()
	if head, ok := svc.Head(slotKey(ndsKey, id)); ok {
		t.Errorf("the new playthrough begins with %s", head)
	}
	wantHead(t, svc, ndsKey, progress1)
	wantFile(t, f.melonFile(), nil)
}

// The save was deleted, then another playthrough opened and played: it goes on,
// and nothing is asked.
func TestAPlaythroughOpenedAfterADeletedSaveGoesOn(t *testing.T) {
	f, svc := melonAlone(t)
	id := activeID(t, f.playthrough(newOne), ndsHash)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	if err := os.Remove(f.melonFile()); err != nil {
		t.Fatal(err)
	}
	f.sync()
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: id, Use: true})
	wantFile(t, f.melonFile(), progress2)
	f.tick()
	f.procs.set("melonds.exe")
	f.tick()
	later := synthtest.NDSSave("the second playthrough goes on")
	retroWrite(t, f.melonFile(), later)
	f.procs.set()
	f.tick()
	f.sync()
	wantHead(t, svc, slotKey(ndsKey, id), later)
	wantHead(t, svc, ndsKey, progress1)
	if n := f.openConflicts(); n != 0 {
		t.Errorf("%d conflicts", n)
	}
}

// The emulator is started from a folder that holds an old save, just after a
// playthrough was opened: that save does not begin it.
func TestAnOldCopyBeginsNoPlaythrough(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	run := func(dir string) {
		f.procs.folders = map[string]string{"cemu.exe": dir}
		f.procs.set("cemu.exe")
		f.tick()
		f.procs.set()
		f.tick()
	}
	first, second := filepath.Join(t.TempDir(), "Cemu"), filepath.Join(t.TempDir(), "Cemu old")
	cemuSave(t, first, "the first playthrough")
	f.tick()
	run(first)
	head, _ := svc.Head(wiiUKey)
	id := activeID(t, f.playthrough(daemon.PlaythroughRequest{Adapter: "cemu", TitleID: wiiUTitle, Name: "Deuxième", Use: true}), wiiUTitle)
	cemuSave(t, second, "an old save of last year")
	run(second)
	if got, ok := svc.Head(slotKey(wiiUKey, id)); ok {
		t.Errorf("the new playthrough begins with %s", got)
	}
	if now, _ := svc.Head(wiiUKey); now != head || f.openConflicts() != 1 {
		t.Errorf("head changed %v, %d conflicts", now != head, f.openConflicts())
	}
}

// A power cut in a switch, then a session before the next synchronisation: what
// was played is of the playthrough opened, and never takes the place of another.
func TestAPowerCutInASwitchThenASession(t *testing.T) {
	f, svc := melonAlone(t)
	id := activeID(t, f.playthrough(newOne), ndsHash)
	first := fileVersion(t, progress1)
	st := f.state()
	for i := range st.Bindings {
		if b := &st.Bindings[i]; b.Adapter == "melonds" {
			b.SlotID, b.BaseVersionID, b.LocalVersionID, b.Place = "", &first, &first, nil
			b.Switch = &state.Switch{SlotID: id}
		}
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	wantFile(t, f.melonFile(), progress2)
	wantHead(t, svc, ndsKey, progress1)
	wantHead(t, svc, slotKey(ndsKey, id), progress2)

	// Towards a playthrough that has a save, the player decides.
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	second, third := fileVersion(t, progress2), synthtest.NDSSave("played after the cut")
	st = f.state()
	for i := range st.Bindings {
		if b := &st.Bindings[i]; b.Adapter == "melonds" {
			b.SlotID, b.BaseVersionID, b.LocalVersionID = id, &second, &second
			b.Switch = &state.Switch{VersionID: &first}
		}
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	retroWrite(t, f.melonFile(), third)
	if it := f.sync()[melonItem]; it.State != daemon.StateConflict {
		t.Errorf("%+v", it)
	}
	wantFile(t, f.melonFile(), third)
	wantHead(t, svc, ndsKey, progress1)
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
}

// An emulator no longer made that the player still uses keeps synchronising,
// whatever its successor gets.
func TestARetiredEmulatorInUseGoesOn(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.play("yuzu", synthtest.TitleA, "hour 1")
	f.enroll(svc)
	f.sync()
	f.play("eden", synthtest.TitleB, "another game")
	f.play("eden", synthtest.TitleA, "hour 1")
	f.sync()
	want := f.play("yuzu", synthtest.TitleA, "hour 2")
	if it := f.sync()["yuzu/"+synthtest.TitleA]; !sent(it) {
		t.Errorf("%+v", it)
	}
	if head, _ := svc.Head(keyA()); head != want {
		t.Error("the progress did not leave")
	}

	// Never synchronised, it is left out, and said to be.
	g := newFixture(t)
	g.play("yuzu", synthtest.TitleA, "fifty hours")
	g.play("eden", synthtest.TitleA, "tried once")
	res := g.scan()
	for _, e := range res.Emulators {
		if e.Adapter == "yuzu" && e.LeftOut != 1 {
			t.Errorf("%+v", e)
		}
	}
	if _, err := g.ops.Link(context.Background(), "yuzu", filepath.Join(g.appdata, "yuzu")); err != nil {
		t.Fatal(err)
	}
	g.enrollToken(svc, servicetest.Token2)
	if g.sync(); g.openConflicts() == 0 {
		t.Error("the player asked for it: nothing to decide")
	}
}

// A folder found after another playthrough began holds the save of the first
// one: it never becomes the beginning of the new one.
func TestAFolderFoundLateIsOfTheMainPlaythrough(t *testing.T) {
	for _, same := range []bool{true, false} {
		f, svc := melonAlone(t)
		b := newFixture(t)
		b.enrollToken(svc, servicetest.Token2)
		b.sync()
		id := activeID(t, f.playthrough(newOne), ndsHash)
		b.sync()
		b.melon()
		old := progress1
		if !same {
			old = synthtest.NDSSave("what was on the second device")
		}
		retroWrite(t, b.melonFile(), old)
		it := b.sync()[melonItem]
		if head, ok := svc.Head(slotKey(ndsKey, id)); ok {
			t.Errorf("same %v: the new playthrough begins with %s", same, head)
		}
		wantHead(t, svc, ndsKey, progress1)
		if same {
			// The first playthrough, already at the Service: the device opens the
			// one that is current.
			wantFile(t, b.melonFile(), nil)
			continue
		}
		wantFile(t, b.melonFile(), old)
		if it.State != daemon.StateConflict {
			t.Errorf("%+v", it)
		}
	}
}

// The emulator is copied elsewhere while the second playthrough is open: its
// save is still the one of that playthrough.
func TestACopiedEmulatorKeepsItsPlaythrough(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.enroll(svc)
	run := func(dir string) {
		f.procs.folders = map[string]string{"cemu.exe": dir}
		f.procs.set("cemu.exe")
		f.tick()
		f.procs.set()
		f.tick()
	}
	first, second := filepath.Join(t.TempDir(), "Cemu"), filepath.Join(t.TempDir(), "Cemu copy")
	cemuSave(t, first, "the first playthrough")
	f.tick()
	run(first)
	id := activeID(t, f.playthrough(daemon.PlaythroughRequest{Adapter: "cemu", TitleID: wiiUTitle, Name: "Deuxième", Use: true}), wiiUTitle)
	cemuSave(t, first, "the second playthrough")
	run(first)
	head, ok := svc.Head(slotKey(wiiUKey, id))
	if !ok {
		t.Fatal("the second playthrough was not sent")
	}
	cemuSave(t, second, "the second playthrough")
	run(second)
	if b := f.binding("cemu", wiiUTitle); b.SlotID != id || f.openConflicts() != 0 {
		t.Errorf("%+v, %d conflicts", b, f.openConflicts())
	}
	if now, _ := svc.Head(slotKey(wiiUKey, id)); now != head {
		t.Error("the head of the second playthrough changed")
	}
}

// A copy takes what the player saved last: never an older progress, and it waits
// while the emulator may still write.
func TestACopyTakesTheLastProgress(t *testing.T) {
	f, svc := melonAlone(t)
	late := synthtest.NDSSave("saved just now")
	retroWrite(t, f.melonFile(), late)
	f.procs.set("melonds.exe")
	copied := daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, Name: "Copie", Copy: true, Use: true}
	var oe *daemon.OpError
	if _, err := f.ops.PutPlaythrough(context.Background(), copied); !errors.As(err, &oe) || oe.Code != daemon.CodeEmulatorOpen {
		t.Fatalf("an open emulator: %v", err)
	}
	if g := gameOf(t, f.library(), ndsHash); len(g.Playthroughs) != 1 {
		t.Errorf("a refused copy left %+v", g.Playthroughs)
	}
	f.procs.set()
	id := activeID(t, f.playthrough(copied), ndsHash)
	wantHead(t, svc, slotKey(ndsKey, id), late)
	wantFile(t, f.melonFile(), late)
}

// A memory card holds several games: it starts no playthrough.
func TestAMemoryCardStartsNoPlaythrough(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	card := filepath.Join(f.appdata, "PCSX2", "memcards", "Mcd001.ps2")
	retroWrite(t, card, []byte("a card of twelve games"))
	if _, err := f.ops.Link(context.Background(), "pcsx2", filepath.Join(f.appdata, "PCSX2")); err != nil {
		t.Fatal(err)
	}
	f.enroll(svc)
	f.sync()
	var oe *daemon.OpError
	for _, copied := range []bool{false, true} {
		_, err := f.ops.PutPlaythrough(context.Background(), daemon.PlaythroughRequest{Adapter: "pcsx2", TitleID: "Mcd001.ps2", Name: "x", Copy: copied, Use: true})
		if !errors.As(err, &oe) || oe.Code != daemon.CodeSharedCard {
			t.Errorf("copy %v: %v", copied, err)
		}
	}
	wantFile(t, card, []byte("a card of twelve games"))
	if g := gameOf(t, f.library(), "Mcd001.ps2"); !g.Shared {
		t.Errorf("%+v", g)
	}
}

// Two emulators of one game that cannot share their saves have each their own:
// neither stops the other, and none gets a save the player did not put there.
func TestTwoFormatsOfOneGame(t *testing.T) {
	rom := append([]byte("invented GBA game"), make([]byte, romhash.MinBytes)...)
	hash := romhash.Sum(romhash.RulePlain, rom)
	key := func(family string) protocol.SaveKey {
		return protocol.SaveKey{System: "gba", TitleID: hash, FormatFamily: family, Slot: "battery"}
	}
	svc := servicetest.New(t)
	retro, both := newFixture(t), newFixture(t)
	retro.retroROMs(map[string][]byte{"Quest.gba": rom})
	retro.retroPlay("mGBA", "Quest.srm", []byte("played in RetroArch"))
	retro.enroll(svc)
	retro.sync()

	roms := filepath.Join(both.appdata, "Roms")
	retroWrite(t, filepath.Join(roms, "Quest.gba"), rom)
	retroWrite(t, filepath.Join(roms, "Quest.sav"), []byte("played in mGBA"))
	retroWrite(t, filepath.Join(both.appdata, "mGBA", "config.ini"), []byte("[ports.qt]\nlastDirectory="+filepath.ToSlash(roms)+"\n"))
	both.retroROMs(map[string][]byte{"Quest.gba": rom})
	both.retroPlay("mGBA", "Other.srm", []byte("another game"))
	both.enrollToken(svc, servicetest.Token2)
	for range 2 {
		both.sync()
	}
	if _, ok := svc.Head(key("gba-raw-sav")); !ok {
		t.Error("the save of mGBA did not leave")
	}
	retroWrite(t, filepath.Join(roms, "Quest.sav"), []byte("played on in mGBA"))
	if it := both.sync()["mgba/"+hash]; !sent(it) {
		t.Errorf("mGBA: %+v", it)
	}
	if _, err := os.Stat(filepath.Join(both.retroRoot(), "saves", "mGBA", "Quest.srm")); !os.IsNotExist(err) {
		t.Errorf("a save was put in RetroArch: %v", err)
	}
	// Played in both: each one goes on.
	both.retroPlay("mGBA", "Quest.srm", []byte("played in RetroArch"))
	retroWrite(t, filepath.Join(roms, "Quest.sav"), []byte("once more in mGBA"))
	items := both.sync()
	if it := items["mgba/"+hash]; !sent(it) {
		t.Errorf("mGBA beside RetroArch: %+v", it)
	}
	if it := items["retroarch-mgba/"+hash]; it.State != daemon.StateUpToDate {
		t.Errorf("RetroArch beside mGBA: %+v", it)
	}
}

// Two copies of one DS game: nothing tells which one the player opens, and no
// save is put beside either.
func TestTwoCopiesOfAROMGetNoSave(t *testing.T) {
	_, svc := melonAlone(t)
	b := newFixture(t)
	b.melon()
	retroWrite(t, filepath.Join(filepath.Dir(b.melonFile()), "Mon jeu (copie).nds"), ndsROM)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	b.sync()
	wantFile(t, b.melonFile(), nil)
	wantFile(t, filepath.Join(filepath.Dir(b.melonFile()), "Mon jeu (copie).sav"), nil)
	// The one the player chose then goes on by itself.
	retroWrite(t, b.melonFile(), progress1)
	if it := b.sync()[melonItem]; it.State != daemon.StateUpToDate {
		t.Errorf("%+v", it)
	}
}

// A playthrough begun elsewhere between two readings of the Service has a save:
// the folder is not emptied for it.
func TestAPlaythroughBegunMeanwhileIsNotEmpty(t *testing.T) {
	f, svc := melonAlone(t)
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	id := activeID(t, f.playthrough(newOne), ndsHash)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	// The second device knows the playthrough, not its Head yet.
	b.sync()
	wantFile(t, b.melonFile(), progress2)
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
}

// The application sleeps with its window closed: what concerns the player, and
// only that, changes the mark it compares.
func TestAttentionChangesWhenThePlayerIsNeeded(t *testing.T) {
	mark := func(f *fixture) string {
		res, err := f.ops.Launches(context.Background())
		if err != nil || res.Attention == "" {
			t.Fatalf("%+v, %v", res, err)
		}
		return res.Attention
	}
	f, svc := synced(t)
	quiet := mark(f)
	f.play("eden", synthtest.TitleA, "a progress like any other")
	f.sync()
	if mark(f) != quiet {
		t.Error("a progress sent wakes the application")
	}
	b := newFixture(t)
	b.play("eden", synthtest.TitleA, "another progress")
	before := mark(b)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	told := mark(b)
	if told == before {
		t.Error("a choice to make does not wake the application")
	}
	if _, err := b.ops.Later(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if mark(b) == told {
		t.Error("a choice put off still calls")
	}
}

// What waits a few minutes, and an update that failed, wake it as well; what
// waits a moment does not. The mark is known from the start of the Daemon.
func TestAttentionTellsWhatLasts(t *testing.T) {
	mark := func(f *fixture) string {
		res, err := f.ops.Launches(context.Background())
		if err != nil || res.Attention == "" {
			t.Fatalf("%+v, %v", res, err)
		}
		return res.Attention
	}
	f, svc := synced(t)
	quiet := mark(f)
	svc.Down()
	f.play("eden", synthtest.TitleA, "played without the network")
	f.sync()
	if mark(f) != quiet {
		t.Error("a save that waits for a moment wakes the application")
	}
	f.clock.advance(6 * time.Minute)
	waits := mark(f)
	if waits == quiet {
		t.Error("a save that waits for minutes is not told")
	}
	f.reopen()
	if mark(f) != quiet {
		t.Error("the wait starts again with the Daemon")
	}
	svc.Up()
	f.sync()
	f.clock.advance(6 * time.Minute)
	if mark(f) != quiet {
		t.Error("everything is sent, and the mark says otherwise")
	}
}

// A game in progress is told to the application, which opens nothing meanwhile;
// what it holds until its end does not count as something that waits.
func TestAttentionDuringAGame(t *testing.T) {
	read := func(f *fixture) daemon.LaunchesResult {
		res, err := f.ops.Launches(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	f, _ := melonAlone(t)
	f.tick()
	before := read(f)
	if before.Playing {
		t.Error("nobody plays")
	}
	f.procs.set("melonds.exe")
	f.tick()
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	held := read(f)
	f.clock.advance(time.Hour)
	if now := read(f); !now.Playing || now.Attention != held.Attention {
		t.Errorf("an hour of play: %+v, first %+v", now, held)
	}
	f.procs.set()
	f.tick()
	f.sync()
	if after := read(f); after.Playing || after.Attention != before.Attention {
		t.Errorf("after the game: %+v, before %+v", after, before)
	}
}
