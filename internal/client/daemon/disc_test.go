package daemon_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 3.6: Dolphin, PCSX2 and PPSSPP on a Windows device. Dolphin lives
// under APPDATA, PCSX2 and PPSSPP under the Documents of USERPROFILE.
// Synthetic saves only.

// newDiscFixture returns a fixture whose USERPROFILE is a temporary folder.
func newDiscFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.vars = map[string]string{"USERPROFILE": t.TempDir()}
	f.reopen()
	return f
}

func (f *fixture) dolphinRoot() string { return filepath.Join(f.appdata, "Dolphin Emulator") }
func (f *fixture) pcsx2Root() string {
	return filepath.Join(f.vars["USERPROFILE"], "Documents", "PCSX2")
}
func (f *fixture) ppssppRoot() string {
	return filepath.Join(f.vars["USERPROFILE"], "Documents", "PPSSPP")
}

// discWrite writes files under a root, '/'-separated paths.
func discWrite(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for rel, content := range files {
		retroWrite(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
}

func discRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// treeVersion is the id of the Version that holds files, and nothing else.
func treeVersion(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	discWrite(t, dir, files)
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != len(files) {
		t.Fatalf("a file of the expected Version is excluded: %v", m.Files)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// card returns invented bytes of a memory card that holds the saves of two
// games: a header, then the blocks of each game.
func card(header string, size int) []byte {
	b := make([]byte, size)
	copy(b, header)
	copy(b[size/4:], "block of the first invented game")
	copy(b[size/2:], "block of the second invented game")
	for i := 3 * size / 4; i < size; i++ {
		b[i] = byte(i)
	}
	return b
}

var (
	ps2Key = protocol.SaveKey{System: "ps2", TitleID: "Mcd001.ps2", FormatFamily: "ps2-memcard-file", Slot: "card"}
	rawKey = protocol.SaveKey{System: "gc", TitleID: "MemoryCardA.USA.raw", FormatFamily: "gc-raw-card", Slot: "card"}
)

const (
	ps2Item = "pcsx2/Mcd001.ps2"
	rawItem = "dolphin-gc-card/MemoryCardA.USA.raw"
)

// cardPair enrols two Devices of the Player whose PCSX2 and Dolphin hold the
// same blank memory cards, and synchronises both.
func cardPair(t *testing.T) (a, b *fixture, svc *servicetest.Service) {
	t.Helper()
	svc = servicetest.New(t)
	a, b = newDiscFixture(t), newDiscFixture(t)
	for _, f := range []*fixture{a, b} {
		discWrite(t, f.pcsx2Root(), map[string][]byte{
			"memcards/Mcd001.ps2":                  card("blank ps2 card", 8192),
			"sstates/SLUS-20312 (ABCD1234).00.p2s": []byte("a save state, never sent"),
			"bios/scph39001.bin":                   []byte("a bios, never sent"),
		})
		discWrite(t, f.dolphinRoot(), map[string][]byte{
			"GC/MemoryCardA.USA.raw": card("blank gc card", 4096),
			"StateSaves/GALE01.s01":  []byte("a save state, never sent"),
		})
	}
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	a.scan()
	b.scan()
	items := a.sync()
	for _, k := range []string{ps2Item, rawItem} {
		if !sent(items[k]) {
			t.Fatalf("first Device %s: %+v", k, items[k])
		}
	}
	items = b.sync()
	for _, k := range []string{ps2Item, rawItem} {
		if it := items[k]; it.State != daemon.StateUpToDate || it.Written {
			t.Fatalf("second Device %s: %+v", k, it)
		}
	}
	return a, b, svc
}

// E03-REQ-50, AD-10: a PCSX2 card file and a GameCube card shared by two
// Devices are one Save each, identified and never to confirm, whose Version
// holds card.ps2 or card.raw alone; the second Device gets the whole card
// byte for byte, never while its emulator runs.
func TestDiscSharedCardsAreOneSave(t *testing.T) {
	a, b, svc := cardPair(t)
	if svc.Puts() != 2 {
		t.Fatalf("%d archives, want 2: the second Device holds the same Versions", svc.Puts())
	}
	if head, ok := svc.Head(ps2Key); !ok || head != treeVersion(t, map[string][]byte{"card.ps2": card("blank ps2 card", 8192)}) {
		t.Errorf("Head of the ps2 card %q", head)
	}
	if head, ok := svc.Head(rawKey); !ok || head != treeVersion(t, map[string][]byte{"card.raw": card("blank gc card", 4096)}) {
		t.Errorf("Head of the gc card %q", head)
	}
	for ref, key := range map[string]protocol.SaveKey{"Mcd001.ps2": ps2Key, "MemoryCardA.USA.raw": rawKey} {
		g := b.games()[ref]
		if g.Status != daemon.GameIdentified || g.Level != "internal_id" || g.Held || g.Key == nil || *g.Key != key || g.Message != nil {
			t.Errorf("game of the card %s: %+v", ref, g)
		}
	}

	// The first Device saves two games on its cards.
	ps2 := card("ps2 card with two games", 8192)
	raw := card("gc card with two games", 4096)
	retroWrite(t, filepath.Join(a.pcsx2Root(), "memcards", "Mcd001.ps2"), ps2)
	retroWrite(t, filepath.Join(a.dolphinRoot(), "GC", "MemoryCardA.USA.raw"), raw)
	ps2ID := treeVersion(t, map[string][]byte{"card.ps2": ps2})
	rawID := treeVersion(t, map[string][]byte{"card.raw": raw})
	items := a.sync()
	if it := items[ps2Item]; !sent(it) || it.VersionID != ps2ID || it.Key != ps2Key {
		t.Fatalf("first Device ps2: %+v, want %s", it, ps2ID)
	}
	if it := items[rawItem]; !sent(it) || it.VersionID != rawID || it.Key != rawKey {
		t.Fatalf("first Device gc: %+v, want %s", it, rawID)
	}

	// PCSX2 runs on the second Device: its card is not written.
	b.procs.set("pcsx2-qt.exe")
	items = b.sync()
	if it := items[ps2Item]; it.Written || it.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("second Device ps2 while PCSX2 runs: %+v", it)
	}
	if got := discRead(t, filepath.Join(b.pcsx2Root(), "memcards", "Mcd001.ps2")); !bytes.Equal(got, card("blank ps2 card", 8192)) {
		t.Error("the card was written while PCSX2 runs")
	}
	if it := items[rawItem]; !it.Written || it.VersionID != rawID {
		t.Errorf("second Device gc: %+v", it)
	}
	b.procs.set()
	if it := b.sync()[ps2Item]; !it.Written || it.VersionID != ps2ID || it.State != daemon.StateUpToDate {
		t.Errorf("second Device ps2 once PCSX2 closed: %+v", it)
	}
	if got := discRead(t, filepath.Join(b.pcsx2Root(), "memcards", "Mcd001.ps2")); !bytes.Equal(got, ps2) {
		t.Errorf("ps2 card of the second Device: %d bytes, not the %d bytes sent", len(got), len(ps2))
	}
	if got := discRead(t, filepath.Join(b.dolphinRoot(), "GC", "MemoryCardA.USA.raw")); !bytes.Equal(got, raw) {
		t.Errorf("gc card of the second Device: %d bytes, not the %d bytes sent", len(got), len(raw))
	}
	if got := discRead(t, filepath.Join(b.pcsx2Root(), "sstates", "SLUS-20312 (ABCD1234).00.p2s")); string(got) != "a save state, never sent" {
		t.Error("the save state next to the card changed")
	}
	noFileLeftovers(t, filepath.Join(b.pcsx2Root(), "memcards"))
	noFileLeftovers(t, filepath.Join(b.dolphinRoot(), "GC"))
	if svc.Puts() != 4 {
		t.Errorf("%d archives, want 4", svc.Puts())
	}
}

// INV-3, INV-4: a card changed on a Device and not sent is never replaced:
// both Versions are kept in a Conflict.
func TestDiscCardNoOverwriteOfALocalChange(t *testing.T) {
	a, b, svc := cardPair(t)
	retroWrite(t, filepath.Join(a.pcsx2Root(), "memcards", "Mcd001.ps2"), card("first Device", 8192))
	if it := a.sync()[ps2Item]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	local := card("second Device, not sent", 8192)
	retroWrite(t, filepath.Join(b.pcsx2Root(), "memcards", "Mcd001.ps2"), local)
	if it := b.sync()[ps2Item]; it.Written || it.State != daemon.StateConflict {
		t.Errorf("second Device: %+v, want a conflict without a write", it)
	}
	if got := discRead(t, filepath.Join(b.pcsx2Root(), "memcards", "Mcd001.ps2")); !bytes.Equal(got, local) {
		t.Error("the local change of the card was replaced")
	}
	if cs := svc.Conflicts(ps2Key); len(cs) != 1 {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// INV-3: a crash during the write of a card leaves it moved aside
// (.syncsave-old-<file>-<hex>) and the card absent; the next sync puts it
// back in place, sends nothing and leaves no sibling.
func TestDiscCardRecoversAFileMovedAside(t *testing.T) {
	svc := servicetest.New(t)
	f := newDiscFixture(t)
	content := card("ps2 card", 8192)
	discWrite(t, f.pcsx2Root(), map[string][]byte{"memcards/Mcd001.ps2": content})
	discWrite(t, f.dolphinRoot(), map[string][]byte{"GC/USA/Card A/01-GALE-synthetic.gci": []byte("gci progress")})
	f.enroll(svc)
	f.scan()
	items := f.sync()
	if !sent(items[ps2Item]) || !sent(items["dolphin-gc/GALE01"]) {
		t.Fatalf("first sync: %+v", items)
	}
	cards := filepath.Join(f.pcsx2Root(), "memcards")
	gci := filepath.Join(f.dolphinRoot(), "GC", "USA", "Card A")
	if err := os.Rename(filepath.Join(cards, "Mcd001.ps2"), filepath.Join(cards, ".syncsave-old-Mcd001.ps2-0a1b2c3d")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(gci, "01-GALE-synthetic.gci"), filepath.Join(gci, ".syncsave-old-01-GALE-synthetic.gci-0a1b2c3d")); err != nil {
		t.Fatal(err)
	}
	items = f.sync()
	if it := items[ps2Item]; it.State != daemon.StateUpToDate || it.Written || it.VersionID != treeVersion(t, map[string][]byte{"card.ps2": content}) {
		t.Errorf("ps2 card after the crash: %+v", it)
	}
	if it := items["dolphin-gc/GALE01"]; it.State != daemon.StateUpToDate || it.Written || it.VersionID != treeVersion(t, map[string][]byte{"save.gci": []byte("gci progress")}) {
		t.Errorf("gci after the crash: %+v", it)
	}
	if got := discRead(t, filepath.Join(cards, "Mcd001.ps2")); !bytes.Equal(got, content) {
		t.Error("the card was not put back")
	}
	if got := discRead(t, filepath.Join(gci, "01-GALE-synthetic.gci")); string(got) != "gci progress" {
		t.Errorf("gci file = %q", got)
	}
	noFileLeftovers(t, cards)
	noFileLeftovers(t, gci)
	if svc.Puts() != 2 {
		t.Errorf("%d archives, want 2", svc.Puts())
	}
}

// E03-REQ-49, E03-REQ-51, E03-REQ-52: the save folders of PPSSPP, of the
// Wii and of a PCSX2 card in a folder are sent without the save states and
// system files around or inside them; a PSP or Wii save is identified by
// the id read from its path, to confirm for its name only; a card in a
// folder is a container, never to confirm.
func TestDiscFolderSavesLeaveStatesOut(t *testing.T) {
	svc := servicetest.New(t)
	f := newDiscFixture(t)
	psp := map[string][]byte{"PARAM.SFO": []byte("param"), "DATA.BIN": []byte("psp progress"), "ICON0.PNG": []byte("icon")}
	wii := map[string][]byte{"banner.bin": []byte("banner"), "save.dat": []byte("wii progress")}
	folderCard := map[string][]byte{"_pcsx2_superblock": []byte("superblock"), "BASLUS-20312/x.bin": []byte("ps2 progress")}
	for rel, content := range psp {
		discWrite(t, f.ppssppRoot(), map[string][]byte{"PSP/SAVEDATA/ULUS10041DATA00/" + rel: content})
	}
	discWrite(t, f.ppssppRoot(), map[string][]byte{
		"PSP/SAVEDATA/ULUS10041DATA00/old.ppst":  []byte("a state dropped in the save"),
		"PSP/PPSSPP_STATE/ULUS10041_1.00_0.ppst": []byte("state"),
		"PSP/flash0/font/ltn0.pgf":               []byte("font"),
	})
	for rel, content := range wii {
		discWrite(t, f.dolphinRoot(), map[string][]byte{"Wii/title/00010000/524d4745/data/" + rel: content})
	}
	discWrite(t, f.dolphinRoot(), map[string][]byte{
		"Wii/title/00010000/524d4745/data/old.s01": []byte("a state dropped in the save"),
		"Wii/sys/SYSCONF":                          []byte("system"),
		"Wii/keys.bin":                             []byte("keys"),
		"StateSaves/RMGE01.s01":                    []byte("state"),
	})
	for rel, content := range folderCard {
		discWrite(t, f.pcsx2Root(), map[string][]byte{"memcards/Mcd002.ps2/" + rel: content})
	}
	discWrite(t, f.pcsx2Root(), map[string][]byte{"memcards/Mcd002.ps2/x.p2s": []byte("a state dropped in the card")})
	f.enroll(svc)
	f.scan()
	items := f.sync()
	want := map[string]struct {
		files map[string][]byte
		key   protocol.SaveKey
	}{
		"ppsspp/ULUS10041DATA00": {psp, protocol.SaveKey{System: "psp", TitleID: "ULUS10041DATA00", FormatFamily: "psp-savedata", Slot: "save"}},
		"dolphin-wii/524D4745":   {wii, protocol.SaveKey{System: "wii", TitleID: "524D4745", FormatFamily: "wii-save-data", Slot: "save"}},
		"pcsx2-folder/Mcd002.ps2": {folderCard, protocol.SaveKey{
			System: "ps2", TitleID: "Mcd002.ps2", FormatFamily: "ps2-memcard-folder", Slot: "card",
		}},
	}
	for k, w := range want {
		it := items[k]
		if id := treeVersion(t, w.files); !sent(it) || it.VersionID != id || it.Key != w.key {
			t.Errorf("%s: %+v, want %s under %+v", k, it, id, w.key)
		}
	}
	if len(items) != len(want) || svc.Puts() != len(want) {
		t.Errorf("items %v, %d archives", items, svc.Puts())
	}
	games := f.games()
	for ref, status := range map[string]string{"ULUS10041DATA00": daemon.GameToConfirm, "524D4745": daemon.GameToConfirm, "Mcd002.ps2": daemon.GameIdentified} {
		g := games[ref]
		if g.Level != "internal_id" || g.Held || g.Key == nil || g.Status != status {
			t.Errorf("game %s: %+v, want %s", ref, g, status)
		}
	}
}

// E03-REQ-49: two GCI files of one game in a card are both kept by
// detection and both held by the Daemon: nothing is sent nor written; the
// other games of the card are sent, each Version holding save.gci alone.
func TestDiscDuplicateGCIAreHeld(t *testing.T) {
	svc := servicetest.New(t)
	f := newDiscFixture(t)
	discWrite(t, f.dolphinRoot(), map[string][]byte{
		"GC/USA/Card A/01-GALE-first.gci":  []byte("first file"),
		"GC/USA/Card A/01-GALE-second.gci": []byte("second file"),
		"GC/USA/Card A/8P-GZ2E-zelda.gci":  []byte("zelda progress"),
		"GC/USA/Card A/unreadable.gci":     []byte("a name Dolphin does not give"),
	})
	f.enroll(svc)
	f.scan()
	items := f.sync()
	if it := items["dolphin-gc/GZ2E8P"]; !sent(it) || it.VersionID != treeVersion(t, map[string][]byte{"save.gci": []byte("zelda progress")}) {
		t.Errorf("zelda: %+v", it)
	}
	if _, ok := items["dolphin-gc/GALE01"]; ok || len(items) != 1 || svc.Puts() != 1 {
		t.Errorf("duplicate GCI files were synchronised: %+v, %d archives", items, svc.Puts())
	}
	if hasBinding(f.state(), "dolphin-gc", "GALE01") {
		t.Error("a duplicate GCI file is bound")
	}
	g := f.games()["GALE01"]
	if !g.Held || g.Status != daemon.GameToConfirm || g.Message == nil || g.Message.Key != daemon.MessageDuplicateSave {
		t.Errorf("game of duplicate GCI files: %+v", g)
	}
	dir := filepath.Join(f.dolphinRoot(), "GC", "USA", "Card A")
	if a, b := discRead(t, filepath.Join(dir, "01-GALE-first.gci")), discRead(t, filepath.Join(dir, "01-GALE-second.gci")); string(a) != "first file" || string(b) != "second file" {
		t.Errorf("a duplicate GCI file changed: %q, %q", a, b)
	}
}
