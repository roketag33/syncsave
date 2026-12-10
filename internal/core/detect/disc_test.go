package detect

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// discIDs are the Adapters of Dolphin, PCSX2 and PPSSPP in the embedded
// catalogue, in catalogue order (story 3.6).
var discIDs = []string{"dolphin-gc", "dolphin-gc-card", "dolphin-wii", "pcsx2", "pcsx2-folder", "ppsspp"}

// Synthetic saves of story 3.6: invented bytes, with the save states,
// BIOS and system files that lie next to them.
var (
	dolphinFiles = map[string][]byte{
		"GC/USA/Card A/01-GALE-synthetic.gci":           []byte("gci of an invented game"),
		"GC/MemoryCardA.USA.raw":                        []byte("raw card holding two games"),
		"Wii/title/00010000/524d4745/data/banner.bin":   []byte("banner"),
		"Wii/title/00010000/524d4745/data/save.dat":     []byte("wii progress"),
		"StateSaves/GALE01.s01":                         []byte("state"),
		"Wii/sys/SYSCONF":                               []byte("system"),
		"Wii/title/00000001/00000002/content/title.tmd": []byte("system menu"),
	}
	pcsx2Files = map[string][]byte{
		"memcards/Mcd001.ps2":                   []byte("ps2 card holding two games"),
		"memcards/Mcd002.ps2/_pcsx2_superblock": []byte("folder card"),
		"sstates/SLUS-20312 (ABCD1234).00.p2s":  []byte("state"),
		"bios/scph39001.bin":                    []byte("bios"),
	}
	ppssppFiles = map[string][]byte{
		"PSP/SAVEDATA/ULUS10041DATA00/PARAM.SFO": []byte("param"),
		"PSP/SAVEDATA/ULUS10041DATA00/DATA.BIN":  []byte("psp progress"),
		"PSP/PPSSPP_STATE/ULUS10041_1.00_0.ppst": []byte("state"),
		"PSP/flash0/font/ltn0.pgf":               []byte("font"),
	}
)

// wantDiscSaves are the game ids each Adapter finds in the synthetic trees.
var wantDiscSaves = map[string][]string{
	"dolphin-gc":      {"GALE01"},
	"dolphin-gc-card": {"MemoryCardA.USA.raw"},
	"dolphin-wii":     {"524D4745"},
	"pcsx2":           {"Mcd001.ps2"},
	"pcsx2-folder":    {"Mcd002.ps2"},
	"ppsspp":          {"ULUS10041DATA00"},
}

func titles(saves []Save) []string {
	var out []string
	for _, s := range saves {
		out = append(out, s.TitleID)
	}
	return out
}

// E03-REQ-48, INV-14: Dolphin, PCSX2 and PPSSPP are found at their default
// locations, without a typed path: Windows, Linux, Flatpak, and EmuDeck whose
// save folders are links; each Adapter with the method auto and the profile
// device.
func TestDiscEmulatorsFoundOnEachSystem(t *testing.T) {
	cases := []struct {
		name, goos             string
		vars                   func(dir string) map[string]string
		dolphin, pcsx2, ppsspp string
	}{
		{"windows", "windows", func(d string) map[string]string {
			return map[string]string{"APPDATA": filepath.Join(d, "AppData", "Roaming"), "USERPROFILE": d}
		}, "AppData/Roaming/Dolphin Emulator", "Documents/PCSX2", "Documents/PPSSPP"},
		{"windows documents", "windows", func(d string) map[string]string {
			return map[string]string{"APPDATA": filepath.Join(d, "AppData", "Roaming"), "USERPROFILE": d}
		}, "Documents/Dolphin Emulator", "Documents/PCSX2", "Documents/PPSSPP"},
		{"linux xdg", "linux", func(d string) map[string]string {
			return map[string]string{"XDG_DATA_HOME": filepath.Join(d, "data"), "XDG_CONFIG_HOME": filepath.Join(d, "config"), "HOME": d}
		}, "data/dolphin-emu", "config/PCSX2", "config/ppsspp"},
		{"linux home", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} },
			".local/share/dolphin-emu", ".config/PCSX2", ".config/ppsspp"},
		{"linux old dolphin", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} },
			".dolphin-emu", ".config/PCSX2", ".config/ppsspp"},
		{"flatpak", "linux", func(d string) map[string]string { return map[string]string{"HOME": d} },
			".var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu", ".var/app/net.pcsx2.PCSX2/config/PCSX2", ".var/app/org.ppsspp.PPSSPP/config/ppsspp"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		roots := map[string]string{}
		for _, r := range []struct {
			rel   string
			files map[string][]byte
			ids   []string
		}{
			{c.dolphin, dolphinFiles, discIDs[:3]},
			{c.pcsx2, pcsx2Files, discIDs[3:5]},
			{c.ppsspp, ppssppFiles, discIDs[5:]},
		} {
			root := filepath.Join(dir, filepath.FromSlash(r.rel))
			writeAll(t, root, r.files)
			for _, id := range r.ids {
				roots[id] = root
			}
		}
		res := detectWith(t, envOf(c.goos, c.vars(dir)))
		if got := ids(res); !slices.Equal(got, discIDs) {
			t.Errorf("%s: emulators %v, want %v", c.name, got, discIDs)
			continue
		}
		for _, e := range res.Emulators {
			id := e.Adapter.ID
			if e.Method != MethodAuto || e.Root != roots[id] || !slices.Equal(e.Profiles, []string{adapters.DeviceProfile}) {
				t.Errorf("%s: %s method %s, root %q, profiles %v", c.name, id, e.Method, e.Root, e.Profiles)
			}
			if got := titles(e.Saves); !slices.Equal(got, wantDiscSaves[id]) {
				t.Errorf("%s: %s saves %v, want %v", c.name, id, got, wantDiscSaves[id])
			}
			for _, s := range e.Saves {
				if s.ProfileID != adapters.DeviceProfile {
					t.Errorf("%s: %s save profile %q", c.name, id, s.ProfileID)
				}
			}
		}
		// No folder of these emulators: nothing found, no error.
		if res := detectWith(t, envOf(c.goos, c.vars(t.TempDir()))); len(res.Emulators) != 0 {
			t.Errorf("%s: empty device found %v", c.name, ids(res))
		}
	}

	// EmuDeck: the Flatpak emulators whose save folders link to Emulation/.
	home := t.TempDir()
	saves := filepath.Join(home, "Emulation", "saves")
	writeAll(t, filepath.Join(saves, "pcsx2", "saves"), map[string][]byte{
		"Mcd001.ps2": []byte("ps2 card"), "Mcd002.ps2/_pcsx2_superblock": []byte("folder card"),
	})
	writeAll(t, filepath.Join(saves, "ppsspp", "saves"), map[string][]byte{"ULUS10041DATA00/DATA.BIN": []byte("psp")})
	writeAll(t, filepath.Join(saves, "dolphin", "GC"), map[string][]byte{
		"USA/Card A/01-GALE-synthetic.gci": []byte("gci"), "MemoryCardA.USA.raw": []byte("raw"),
	})
	writeAll(t, filepath.Join(saves, "dolphin", "Wii"), map[string][]byte{"title/00010000/524d4745/data/save.dat": []byte("wii")})
	dolphin := filepath.Join(home, ".var", "app", "org.DolphinEmu.dolphin-emu", "data", "dolphin-emu")
	pcsx2 := filepath.Join(home, ".var", "app", "net.pcsx2.PCSX2", "config", "PCSX2")
	ppsspp := filepath.Join(home, ".var", "app", "org.ppsspp.PPSSPP", "config", "ppsspp")
	for _, d := range []string{dolphin, pcsx2, filepath.Join(ppsspp, "PSP")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	links := [][2]string{
		{filepath.Join(saves, "pcsx2", "saves"), filepath.Join(pcsx2, "memcards")},
		{filepath.Join(saves, "ppsspp", "saves"), filepath.Join(ppsspp, "PSP", "SAVEDATA")},
		{filepath.Join(saves, "dolphin", "GC"), filepath.Join(dolphin, "GC")},
		{filepath.Join(saves, "dolphin", "Wii"), filepath.Join(dolphin, "Wii")},
	}
	for _, l := range links {
		if err := os.Symlink(l[0], l[1]); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
	}
	res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
	if got := ids(res); !slices.Equal(got, discIDs) {
		t.Fatalf("EmuDeck: emulators %v, want %v", got, discIDs)
	}
	for _, e := range res.Emulators {
		if got := titles(e.Saves); e.Method != MethodAuto || !slices.Equal(got, wantDiscSaves[e.Adapter.ID]) {
			t.Errorf("EmuDeck: %s method %s, saves %v", e.Adapter.ID, e.Method, got)
		}
	}
	if card := emulator(t, res, "pcsx2"); card.Saves[0].Dir != filepath.Join(pcsx2, "memcards") || card.Saves[0].File != "Mcd001.ps2" ||
		!slices.Equal(card.FileDirs, []string{filepath.Join(pcsx2, "memcards")}) {
		t.Errorf("EmuDeck: pcsx2 save %+v, file folders %v", card.Saves[0], card.FileDirs)
	}
	if gci := emulator(t, res, "dolphin-gc"); gci.Saves[0].Dir != filepath.Join(dolphin, "GC", "USA", "Card A") {
		t.Errorf("EmuDeck: gci save %+v", gci.Saves[0])
	}
	if psp := emulator(t, res, "ppsspp"); psp.Saves[0].Dir != filepath.Join(ppsspp, "PSP", "SAVEDATA", "ULUS10041DATA00") {
		t.Errorf("EmuDeck: ppsspp save %+v", psp.Saves[0])
	}
}

// E03-REQ-49, E03-REQ-50: the id of each save is read from its path: a PSP
// folder by its whole name, a GCI file by its game and maker codes, a Wii
// title folder by its 8 hex digits, a memory card by its name; names of
// another shape are not read.
func TestDiscIdentities(t *testing.T) {
	appdata := t.TempDir()
	user := t.TempDir()
	dolphin := filepath.Join(appdata, "Dolphin Emulator")
	writeAll(t, dolphin, map[string][]byte{
		"GC/USA/Card A/01-GALE-pokemon.gci":   []byte("a"),
		"GC/USA/Card A/01-gale-second.gci":    []byte("b"),
		"GC/USA/Card A/8P-GZ2E-zelda.GCI":     []byte("c"),
		"GC/USA/Card A/bad.gci":               []byte("d"),
		"GC/USA/Card A/01-GA-short.gci":       []byte("e"),
		"GC/USA/Card A/01-GALE-x.sav":         []byte("f"),
		"GC/USA/Card A/.01-GALE-hidden.gci":   []byte("g"),
		"GC/EUR/Card B/41-GXYP-other.gci":     []byte("h"),
		"GC/EUR/Card C/41-GXZP-unknown.gci":   []byte("i"),
		"GC/MemoryCardA.USA.raw":              []byte("j"),
		"GC/MemoryCardB.EUR.raw":              []byte("k"),
		"GC/MemoryCardC.USA.raw":              []byte("l"),
		"GC/other.raw":                        []byte("m"),
		"Wii/title/00010000/524d4745/data/x":  []byte("n"),
		"Wii/title/00010000/5350ABCD/data/x":  []byte("o"),
		"Wii/title/00010000/524d47450/data/x": []byte("p"),
		"Wii/title/00010000/53504d45/other/x": []byte("q"),
		"Wii/title/00010001/48414141/data/x":  []byte("r"),
	})
	writeAll(t, filepath.Join(user, "Documents", "PPSSPP"), map[string][]byte{
		"PSP/SAVEDATA/ULUS10041DATA00/x": []byte("s"),
		"PSP/SAVEDATA/NPJH50465/x":       []byte("t"),
		"PSP/SAVEDATA/ULJM05500save/x":   []byte("u"),
		"PSP/SAVEDATA/ABC/x":             []byte("v"),
		"PSP/SAVEDATA/ULUS10041 DATA/x":  []byte("w"),
	})
	writeAll(t, filepath.Join(user, "Documents", "PCSX2"), map[string][]byte{
		"memcards/Mcd001.ps2":     []byte("x"),
		"memcards/Mcd 3.ps2":      []byte("y"),
		"memcards/Mcd001.ps2.bak": []byte("z"),
		"memcards/Mcd002.ps2/x":   []byte("folder"),
		"memcards/Folder/x":       []byte("not a card"),
	})
	res := detectWith(t, envOf("windows", map[string]string{"APPDATA": appdata, "USERPROFILE": user}))
	want := map[string][]string{
		// Two files of one game are both kept: the Daemon holds them.
		"dolphin-gc":      {"GALE01", "GALE01", "GXYP41", "GZ2E8P"},
		"dolphin-gc-card": {"MemoryCardA.USA.raw", "MemoryCardB.EUR.raw"},
		"dolphin-wii":     {"524D4745"},
		"pcsx2":           {"Mcd001.ps2"},
		"pcsx2-folder":    {"Mcd002.ps2"},
		"ppsspp":          {"NPJH50465", "ULJM05500SAVE", "ULUS10041DATA00"},
	}
	for id, titlesWanted := range want {
		e := emulator(t, res, id)
		if got := titles(e.Saves); !slices.Equal(got, titlesWanted) {
			t.Errorf("%s: saves %v, want %v", id, got, titlesWanted)
		}
		for _, s := range e.Saves {
			k := protocol.SaveKey{System: e.Adapter.System, TitleID: s.TitleID, FormatFamily: e.Adapter.FormatFamily, Slot: e.Adapter.Slot}
			if s.Key != k || s.ProfileID != adapters.DeviceProfile || k.Validate() != nil {
				t.Errorf("%s: save %+v", id, s)
			}
			if e.Adapter.SavesInFiles() != (s.File != "") {
				t.Errorf("%s: save %+v: a save of one file has a file", id, s)
			}
		}
	}
	gci := emulator(t, res, "dolphin-gc")
	cardA, cardB := filepath.Join(dolphin, "GC", "USA", "Card A"), filepath.Join(dolphin, "GC", "EUR", "Card B")
	if !slices.Equal(gci.FileDirs, []string{cardB, cardA}) {
		t.Errorf("gci file folders %v", gci.FileDirs)
	}
	files := map[string]bool{}
	for _, s := range gci.Saves {
		files[s.File] = true
	}
	if !files["01-GALE-pokemon.gci"] || !files["01-gale-second.gci"] || !files["8P-GZ2E-zelda.GCI"] || len(files) != 4 {
		t.Errorf("gci files %v", files)
	}
	card := emulator(t, res, "dolphin-gc-card")
	if card.Saves[0].Dir != filepath.Join(dolphin, "GC") || card.Saves[0].File != "MemoryCardA.USA.raw" {
		t.Errorf("raw card save %+v", card.Saves[0])
	}
	wii := emulator(t, res, "dolphin-wii")
	if wii.Saves[0].Dir != filepath.Join(dolphin, "Wii", "title", "00010000", "524d4745", "data") {
		t.Errorf("wii save %+v", wii.Saves[0])
	}
	for _, p := range wii.Parents {
		if p.ProfileID != adapters.DeviceProfile {
			t.Errorf("wii parent %+v", p)
		}
	}
	folder := emulator(t, res, "pcsx2-folder")
	if folder.Saves[0].Dir != filepath.Join(user, "Documents", "PCSX2", "memcards", "Mcd002.ps2") || folder.Saves[0].File != "" {
		t.Errorf("folder card save %+v", folder.Saves[0])
	}
	if len(folder.Parents) != 1 || folder.Parents[0].Dir != filepath.Join(user, "Documents", "PCSX2", "memcards") || folder.Parents[0].ProfileID != adapters.DeviceProfile {
		t.Errorf("folder card parents %+v", folder.Parents)
	}
}

// E03-REQ-51, E03-REQ-52, INV-1, INV-2: the save states, BIOS, system
// folders and flash next to the saves are never candidates; a root that
// reaches the deny list gives no save.
func TestDiscStatesAndSystemNeverSaves(t *testing.T) {
	appdata := t.TempDir()
	user := t.TempDir()
	dolphin := filepath.Join(appdata, "Dolphin Emulator")
	writeAll(t, dolphin, dolphinFiles)
	writeAll(t, dolphin, map[string][]byte{
		"GC/bios/Card A/01-GBIO-x.gci":               []byte("a region named bios"),
		"GC/USA/Card A/01-GALE-x.gci.s01":            []byte("state"),
		"Wii/title/00010000/00000001/data/x":         []byte("not a system title"),
		"Wii/shared2/title/00010000/53504d45/data/x": []byte("system"),
		"StateSaves/Wii/title/00010000/x/data/x":     []byte("state folder"),
	})
	pcsx2 := filepath.Join(user, "Documents", "PCSX2")
	writeAll(t, pcsx2, pcsx2Files)
	writeAll(t, pcsx2, map[string][]byte{
		"memcards/Mcd002.ps2/x.p2s": []byte("a state dropped in a folder card"),
		"memcards/x.p2s":            []byte("state"),
	})
	ppsspp := filepath.Join(user, "Documents", "PPSSPP")
	writeAll(t, ppsspp, ppssppFiles)
	res := detectWith(t, envOf("windows", map[string]string{"APPDATA": appdata, "USERPROFILE": user}))
	roots := map[string]string{}
	for _, e := range res.Emulators {
		roots[e.Adapter.ID] = e.Root
		for _, s := range e.Saves {
			rel, err := filepath.Rel(e.Root, filepath.Join(s.Dir, s.File))
			if err != nil {
				t.Fatal(err)
			}
			rel = filepath.ToSlash(rel)
			if scope.Denied(rel) || strings.Contains(strings.ToLower(rel), "statesaves") || strings.Contains(rel, "GBIO") {
				t.Errorf("%s: a save reaches the deny list: %s", e.Adapter.ID, rel)
			}
		}
	}
	if got := titles(emulator(t, res, "dolphin-gc").Saves); !slices.Equal(got, []string{"GALE01"}) {
		t.Errorf("dolphin-gc saves %v", got)
	}
	// A Wii folder named like a system title under the games of discs is a
	// save folder of a game: only the system titles of the NAND are denied.
	if got := titles(emulator(t, res, "dolphin-wii").Saves); !slices.Equal(got, []string{"00000001", "524D4745"}) {
		t.Errorf("dolphin-wii saves %v", got)
	}
	if got := titles(emulator(t, res, "pcsx2").Saves); !slices.Equal(got, []string{"Mcd001.ps2"}) {
		t.Errorf("pcsx2 saves %v", got)
	}

	// Roots linked by hand whose name is on the deny list give no save.
	bios := filepath.Join(t.TempDir(), "bios")
	writeAll(t, bios, pcsx2Files)
	flash := filepath.Join(t.TempDir(), "flash0")
	writeAll(t, flash, ppssppFiles)
	states := filepath.Join(t.TempDir(), "StateSaves")
	writeAll(t, states, dolphinFiles)
	env := envOf("windows", nil)
	env.ManualRoots = map[string]string{
		"pcsx2": bios, "pcsx2-folder": bios, "ppsspp": flash,
		"dolphin-gc": states, "dolphin-gc-card": states, "dolphin-wii": states,
	}
	res = detectWith(t, env)
	if got := ids(res); !slices.Equal(got, discIDs) {
		t.Fatalf("manual roots: emulators %v, want %v", got, discIDs)
	}
	for _, e := range res.Emulators {
		if len(e.Saves) != 0 || len(e.FileDirs) != 0 {
			t.Errorf("manual root %s: saves %v, file folders %v", e.Adapter.ID, titles(e.Saves), e.FileDirs)
		}
	}
}
