package e2e

// Verify of story 3.6 with the real Service: two Daemons of one Player, a
// Windows PC whose Dolphin holds GC/, Wii/ and StateSaves/ (as on the PC of
// the founder) and whose PCSX2 holds a memory card, and a Linux device whose
// PCSX2 holds the same card and whose PPSSPP holds a PSP save. Synthetic
// saves only.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// discTree writes files under root, '/'-separated paths.
func discTree(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for rel, content := range files {
		writeTestFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
}

// discVersion is the id of the Version that holds files, and nothing else.
func discVersion(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	discTree(t, dir, files)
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

// discCard returns invented bytes of a memory card holding two games.
func discCard(header string) []byte {
	b := make([]byte, 8192)
	copy(b, header)
	copy(b[2048:], "block of the first invented game")
	copy(b[4096:], "block of the second invented game")
	for i := 6144; i < len(b); i++ {
		b[i] = byte(i)
	}
	return b
}

// discDaemon returns the enrolled operations of a device of the given
// system and variables, with a simulated clock and no emulator running.
func discDaemon(t *testing.T, svc *service, goos string, vars map[string]string, token string) *daemon.Ops {
	t.Helper()
	ops, err := daemon.New(daemon.Config{
		StateDir:  filepath.Join(t.TempDir(), "SyncSave"),
		GOOS:      goos,
		Getenv:    func(k string) string { return vars[k] },
		Clock:     &fakeClock{},
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Enroll(context.Background(), svc.url, token); err != nil {
		t.Fatal(err)
	}
	return ops
}

func discSync(t *testing.T, ops *daemon.Ops) map[string]daemon.SyncItem {
	t.Helper()
	res, err := ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return byKey(res)
}

// E03-REQ-48 to E03-REQ-52, INV-1, INV-2, INV-14: the emulators are found
// without a typed path on both devices; each save carries the id read from
// its path; the shared PCSX2 card is one Save, identified, written whole on
// the other device; no Version holds a save state, a BIOS or a system file.
func TestE2EDiscEmulatorsAcrossWindowsAndLinux(t *testing.T) {
	svc := startService(t)
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Linux")

	blank := discCard("blank ps2 card")
	gci := []byte("gci of an invented game")
	raw := discCard("gc card holding two games")
	wii := map[string][]byte{"banner.bin": []byte("banner"), "save.dat": []byte("wii progress")}
	psp := map[string][]byte{"PARAM.SFO": []byte("param"), "DATA.BIN": []byte("psp progress")}

	// The PC: Dolphin under APPDATA, PCSX2 under the Documents.
	appdata, user := t.TempDir(), t.TempDir()
	dolphin := filepath.Join(appdata, "Dolphin Emulator")
	discTree(t, dolphin, map[string][]byte{
		"GC/USA/Card A/01-GALE-synthetic.gci":           gci,
		"GC/MemoryCardA.USA.raw":                        raw,
		"Wii/title/00010000/524d4745/data/banner.bin":   wii["banner.bin"],
		"Wii/title/00010000/524d4745/data/save.dat":     wii["save.dat"],
		"StateSaves/GALE01.s01":                         []byte("a save state"),
		"StateSaves/RMGE01.s02":                         []byte("another save state"),
		"Wii/sys/SYSCONF":                               []byte("system"),
		"Wii/title/00000001/00000002/content/title.tmd": []byte("system menu"),
		"Wii/keys.bin":                                  []byte("keys"),
	})
	pcsx2A := filepath.Join(user, "Documents", "PCSX2")
	discTree(t, pcsx2A, map[string][]byte{
		"memcards/Mcd001.ps2":                  blank,
		"sstates/SLUS-20312 (ABCD1234).00.p2s": []byte("a save state"),
		"bios/scph39001.bin":                   []byte("a bios"),
	})
	a := discDaemon(t, svc, "windows", map[string]string{"APPDATA": appdata, "USERPROFILE": user}, tokenA)

	// The Linux device: PCSX2 and PPSSPP under ~/.config.
	home := t.TempDir()
	pcsx2B := filepath.Join(home, ".config", "PCSX2")
	discTree(t, pcsx2B, map[string][]byte{
		"memcards/Mcd001.ps2":      blank,
		"sstates/X.00.p2s":         []byte("a save state"),
		"bios/scph39001.bin":       []byte("a bios"),
		"memcards/Mcd001.ps2.p2s":  []byte("not a card"),
		"inis/PCSX2.ini":           []byte("settings"),
		"memcards/.hidden.ps2":     []byte("hidden"),
		"memcards/Mcd 2 (old).ps2": []byte("a name the protocol refuses"),
	})
	ppsspp := filepath.Join(home, ".config", "ppsspp")
	discTree(t, ppsspp, map[string][]byte{
		"PSP/SAVEDATA/ULUS10041DATA00/PARAM.SFO":  psp["PARAM.SFO"],
		"PSP/SAVEDATA/ULUS10041DATA00/DATA.BIN":   psp["DATA.BIN"],
		"PSP/SAVEDATA/ULUS10041DATA00/state.ppst": []byte("a state dropped in the save"),
		"PSP/PPSSPP_STATE/ULUS10041_1.00_0.ppst":  []byte("a save state"),
		"PSP/flash0/font/ltn0.pgf":                []byte("font"),
		"PSP/SYSTEM/ppsspp.ini":                   []byte("settings"),
		"PSP/GAME/HOMEBREW/EBOOT.PBP":             []byte("an executable"),
	})
	b := discDaemon(t, svc, "linux", map[string]string{"HOME": home}, tokenB)

	// Found without a typed path.
	for _, d := range []struct {
		name string
		ops  *daemon.Ops
		want []string
	}{
		{"PC", a, []string{"dolphin-gc", "dolphin-gc-card", "dolphin-wii", "pcsx2", "pcsx2-folder"}},
		{"Linux", b, []string{"pcsx2", "pcsx2-folder", "ppsspp"}},
	} {
		res, err := d.ops.Scan(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range res.Emulators {
			got = append(got, e.Adapter)
			if e.Method != "auto" || e.Profile != "device" {
				t.Errorf("%s: %s method %q, profile %q", d.name, e.Adapter, e.Method, e.Profile)
			}
		}
		if !slices.Equal(got, d.want) {
			t.Errorf("%s: emulators %v, want %v", d.name, got, d.want)
		}
	}

	ps2Key := protocol.SaveKey{System: "ps2", TitleID: "Mcd001.ps2", FormatFamily: "ps2-memcard-file", Slot: "card"}
	blankID := discVersion(t, map[string][]byte{"card.ps2": blank})
	wantA := map[string]struct {
		key protocol.SaveKey
		id  string
	}{
		"dolphin-gc/GALE01":                   {protocol.SaveKey{System: "gc", TitleID: "GALE01", FormatFamily: "gc-gci", Slot: "save"}, discVersion(t, map[string][]byte{"save.gci": gci})},
		"dolphin-gc-card/MemoryCardA.USA.raw": {protocol.SaveKey{System: "gc", TitleID: "MemoryCardA.USA.raw", FormatFamily: "gc-raw-card", Slot: "card"}, discVersion(t, map[string][]byte{"card.raw": raw})},
		"dolphin-wii/524D4745":                {protocol.SaveKey{System: "wii", TitleID: "524D4745", FormatFamily: "wii-save-data", Slot: "save"}, discVersion(t, wii)},
		"pcsx2/Mcd001.ps2":                    {ps2Key, blankID},
	}
	itemsA := discSync(t, a)
	if len(itemsA) != len(wantA) {
		t.Errorf("PC items %v", itemsA)
	}
	for k, w := range wantA {
		if it := itemsA[k]; it.Action != daemon.ActionUpload || it.State != daemon.StateUpToDate || it.VersionID != w.id || it.Key != w.key {
			t.Errorf("first sync of the PC %s: %+v, want %s under %+v", k, it, w.id, w.key)
		}
	}
	pspID := discVersion(t, psp)
	itemsB := discSync(t, b)
	if it := itemsB["pcsx2/Mcd001.ps2"]; it.State != daemon.StateUpToDate || it.Written || it.VersionID != blankID {
		t.Errorf("first sync of the Linux card: %+v", it)
	}
	pspKey := protocol.SaveKey{System: "psp", TitleID: "ULUS10041DATA00", FormatFamily: "psp-savedata", Slot: "save"}
	if it := itemsB["ppsspp/ULUS10041DATA00"]; it.Action != daemon.ActionUpload || it.VersionID != pspID || it.Key != pspKey {
		t.Errorf("first sync of the PSP save: %+v, want %s", it, pspID)
	}
	if len(itemsB) != 2 {
		t.Errorf("Linux items %v", itemsB)
	}

	// The ids read from the paths; the shared card is identified.
	gamesA, err := a.Games(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	gamesB, err := b.Games(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	levels := map[string]daemon.GameResult{}
	for _, g := range append(gamesA.Games, gamesB.Games...) {
		levels[g.System+"/"+g.Ref] = g
	}
	for ref, status := range map[string]string{
		"gc/GALE01": daemon.GameToConfirm, "wii/524D4745": daemon.GameToConfirm, "psp/ULUS10041DATA00": daemon.GameToConfirm,
		"ps2/Mcd001.ps2": daemon.GameIdentified, "gc/MemoryCardA.USA.raw": daemon.GameIdentified,
	} {
		if g, ok := levels[ref]; !ok || g.Level != "internal_id" || g.Held || g.Status != status {
			t.Errorf("game %s: %+v, want internal_id, %s", ref, g, status)
		}
	}

	// The PC saves two games on its card: the Linux device gets it whole.
	full := discCard("ps2 card holding two games")
	writeTestFile(t, filepath.Join(pcsx2A, "memcards", "Mcd001.ps2"), full)
	fullID := discVersion(t, map[string][]byte{"card.ps2": full})
	if it := discSync(t, a)["pcsx2/Mcd001.ps2"]; it.VersionID != fullID || it.Head != fullID {
		t.Fatalf("the PC did not send its card: %+v", it)
	}
	if it := discSync(t, b)["pcsx2/Mcd001.ps2"]; !it.Written || it.VersionID != fullID || it.Key != ps2Key {
		t.Fatalf("the Linux device did not write the card: %+v", it)
	}
	cardB := filepath.Join(pcsx2B, "memcards", "Mcd001.ps2")
	if got, err := os.ReadFile(cardB); err != nil || !bytes.Equal(got, full) {
		t.Errorf("card of the Linux device: %d bytes, %v; want the %d bytes sent", len(got), err, len(full))
	}
	if got, err := os.ReadFile(filepath.Join(pcsx2B, "sstates", "X.00.p2s")); err != nil || string(got) != "a save state" {
		t.Errorf("the save state of the Linux device changed: %q, %v", got, err)
	}

	// INV-1, INV-2: every Version the Service keeps is one of the expected
	// ones, whose files hold no save state, BIOS, key or system file.
	for _, id := range []string{blankID, fullID, pspID, wantA["dolphin-gc/GALE01"].id, wantA["dolphin-gc-card/MemoryCardA.USA.raw"].id, wantA["dolphin-wii/524D4745"].id} {
		if !svc.blobExists(t, player, id) {
			t.Errorf("archive of %s missing", id)
		}
	}
	for _, dir := range []string{filepath.Join(pcsx2A, "memcards"), filepath.Join(pcsx2B, "memcards")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if len(e.Name()) > 10 && e.Name()[:10] == ".syncsave-" {
				t.Errorf("leftover of a write in %s: %s", dir, e.Name())
			}
		}
	}
}
