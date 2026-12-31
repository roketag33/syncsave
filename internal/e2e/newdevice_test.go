package e2e

// Verify of story 3.4 with the real Service: a new device, first under
// Windows then under Linux, that carries the whole starting list (Eden,
// Lichii, Ryujinx, RetroArch with its ROM, Dolphin, PCSX2, PPSSPP and the
// three PC ports, melonDS since story 3.7) at their default locations and no local state. The Daemon
// finds every emulator by itself, records the catalogue version of each
// detection, binds and sends every Save at its first synchronisation, and
// asks neither a path nor a profile. Synthetic saves, ROMs and assets only.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// newDeviceTree describes where a system keeps each emulator of the
// starting list, under one temporary folder.
type newDeviceTree struct {
	vars map[string]string
	// switchData is the folder that holds the eden and lichii roots.
	switchData string
	ryujinx    string
	retroarch  string
	roms       string
	dolphin    string
	pcsx2      string
	ppsspp     string
	soh        string
	s2h        string
	recomp     string
	melonds    string
}

// newDeviceOps returns the enrolled operations of a new device of the given
// system and variables, with a simulated clock and no emulator running, and
// its state folder.
func newDeviceOps(t *testing.T, svc *service, goos string, vars map[string]string, token string) (*daemon.Ops, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	ops, err := daemon.New(daemon.Config{
		StateDir:  dir,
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
	return ops, dir
}

// E03-REQ-53 to E03-REQ-57, OKR-5, OKR-6, INV-1, INV-2, INV-14: on a new
// device, under Windows then under Linux, every emulator of the starting
// list is found auto, with the catalogue version of its detection; no path
// and no profile is asked; every Save is bound and sent at the first
// synchronisation, the ports identified by the Game of their Adapter, the
// other Saves to confirm at most and never held; no Version holds an asset
// archive, a ROM, an executable, a setting, a save state, a BIOS or a key.
func TestE2ENewDeviceFindsTheWholeStartingList(t *testing.T) {
	svc := startService(t)
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	// The emulators added at the end of 2026 are not on this device, but the
	// cores of RetroArch, which is; detect/more_test.go finds them.
	var allIDs []string
	added := false
	for i := range cat.Adapters {
		a := &cat.Adapters[i]
		added = added || a.ID == "eglantine"
		if !added || a.InRetroArch() {
			allIDs = append(allIDs, a.ID)
		}
	}

	systems := []struct {
		goos string
		tree func(d string) newDeviceTree
		// link makes the save folder of Ship of Harkinian a link to
		// Emulation/saves, as EmuDeck does.
		link bool
	}{
		{"windows", func(d string) newDeviceTree {
			appdata := filepath.Join(d, "AppData", "Roaming")
			local := filepath.Join(d, "AppData", "Local")
			return newDeviceTree{
				vars:       map[string]string{"APPDATA": appdata, "USERPROFILE": d, "LOCALAPPDATA": local},
				switchData: appdata,
				ryujinx:    filepath.Join(appdata, "Ryujinx"),
				retroarch:  filepath.Join(appdata, "RetroArch"),
				roms:       filepath.Join(d, "Roms"),
				dolphin:    filepath.Join(appdata, "Dolphin Emulator"),
				pcsx2:      filepath.Join(d, "Documents", "PCSX2"),
				ppsspp:     filepath.Join(d, "Documents", "PPSSPP"),
				soh:        filepath.Join(d, "Documents", "Ship of Harkinian"),
				s2h:        filepath.Join(d, "Documents", "2 Ship 2 Harkinian"),
				recomp:     filepath.Join(local, "Zelda64Recompiled"),
				melonds:    filepath.Join(appdata, "EmuDeck", "Emulators", "melonDS"),
			}
		}, false},
		{"linux", func(d string) newDeviceTree {
			flatpak := filepath.Join(d, ".var", "app")
			return newDeviceTree{
				vars:       map[string]string{"HOME": d},
				switchData: filepath.Join(d, ".local", "share"),
				ryujinx:    filepath.Join(d, ".config", "Ryujinx"),
				retroarch:  filepath.Join(flatpak, "org.libretro.RetroArch", "config", "retroarch"),
				roms:       filepath.Join(d, "Emulation", "roms"),
				dolphin:    filepath.Join(flatpak, "org.DolphinEmu.dolphin-emu", "data", "dolphin-emu"),
				pcsx2:      filepath.Join(d, ".config", "PCSX2"),
				ppsspp:     filepath.Join(d, ".config", "ppsspp"),
				soh:        filepath.Join(flatpak, "com.shipofharkinian.ShipOfHarkinian", "data", "soh"),
				s2h:        filepath.Join(d, ".local", "share", "2s2h"),
				recomp:     filepath.Join(d, ".config", "Zelda64Recompiled"),
				melonds:    filepath.Join(d, ".config", "melonDS"),
			}
		}, true},
	}
	for _, sys := range systems {
		t.Run(sys.goos, func(t *testing.T) {
			ctx := context.Background()
			d := t.TempDir()
			tr := sys.tree(d)

			// Eden and Lichii: the same game A, identical; a key next to it.
			switchFiles := map[string]string{"save.bin": "progress of game A", "meta/system.dat": "game A metadata"}
			for _, emu := range []string{"eden", "lichii"} {
				synthtest.SwitchSave(t, tr.switchData, emu, synthtest.ProfileA, synthtest.TitleA, switchFiles)
				synthtest.SwitchSave(t, tr.switchData, emu, synthtest.ProfileA, synthtest.TitleA, map[string]string{"prod.keys": "never sent"})
			}
			// Ryujinx: game B, found by its imkvdb index.
			entry := synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2)
			synthtest.RyujinxIndex(t, tr.ryujinx, synthtest.Imkvdb(entry))
			synthtest.RyujinxSave(t, tr.ryujinx, entry, map[string]string{"save.bin": "progress of game B"})
			// RetroArch: a save sorted by core, its ROM in the content folder.
			writeTestFile(t, filepath.Join(tr.roms, "snes", "Invented Game (USA).sfc"), e2eROM)
			writeTestFile(t, filepath.Join(tr.retroarch, "retroarch.cfg"), []byte("rgui_browser_directory = \""+tr.roms+"\"\n"))
			srm := []byte("snes progress")
			writeTestFile(t, filepath.Join(tr.retroarch, "saves", "Snes9x", "Invented Game (USA).srm"), srm)
			writeTestFile(t, filepath.Join(tr.retroarch, "states", "Snes9x", "Invented Game (USA).state"), []byte("a save state"))
			// Dolphin: a GCI file, a save state and a key.
			gci := []byte("gci of an invented game")
			discTree(t, tr.dolphin, map[string][]byte{
				"GC/USA/Card A/01-GALE-synthetic.gci": gci,
				"StateSaves/GALE01.s01":               []byte("a save state"),
				"Wii/keys.bin":                        []byte("keys"),
			})
			// PCSX2: a memory card, a save state and a BIOS.
			card := discCard("ps2 card holding two games")
			discTree(t, tr.pcsx2, map[string][]byte{
				"memcards/Mcd001.ps2":                  card,
				"sstates/SLUS-20312 (ABCD1234).00.p2s": []byte("a save state"),
				"bios/scph39001.bin":                   []byte("a bios"),
			})
			// PPSSPP: a PSP save folder, a save state and the system flash.
			psp := map[string][]byte{"PARAM.SFO": []byte("param"), "DATA.BIN": []byte("psp progress")}
			discTree(t, tr.ppsspp, map[string][]byte{
				"PSP/SAVEDATA/ULUS10041DATA00/PARAM.SFO": psp["PARAM.SFO"],
				"PSP/SAVEDATA/ULUS10041DATA00/DATA.BIN":  psp["DATA.BIN"],
				"PSP/PPSSPP_STATE/ULUS10041_1.00_0.ppst": []byte("a save state"),
				"PSP/flash0/font/ltn0.pgf":               []byte("font"),
			})
			// The ports: their saves, and the asset archives built from the
			// ROM, settings, logs, mods, executables and ROMs next to them.
			soh := map[string][]byte{"file1.sav": []byte("ocarina slot 1"), "global.sav": []byte("ocarina flags")}
			discTree(t, tr.soh, map[string][]byte{
				"oot.otr":              []byte("assets built from the ROM"),
				"soh.otr":              []byte("assets of the port"),
				"shipofharkinian.json": []byte("settings"),
				"imgui.ini":            []byte("window settings"),
				"logs/soh.log":         []byte("log"),
				"mods/custom.otr":      []byte("a mod"),
				"soh.exe":              []byte("an executable"),
				"soh.appimage":         []byte("an executable"),
			})
			sohSaves := filepath.Join(tr.soh, "Save")
			if sys.link {
				target := filepath.Join(d, "Emulation", "saves", "soh")
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, sohSaves); err == nil {
					sohSaves = target
				} else {
					t.Logf("symbolic links unavailable: the save folder of Ship of Harkinian is a real folder: %v", err)
				}
			}
			discTree(t, sohSaves, soh)
			discTree(t, sohSaves, map[string][]byte{"stray.otr": []byte("an asset archive dropped in the saves")})
			s2h := map[string][]byte{"file1.sav": []byte("majora slot 1")}
			discTree(t, tr.s2h, map[string][]byte{
				"saves/file1.sav":      s2h["file1.sav"],
				"mm.o2r":               []byte("assets built from the ROM"),
				"2ship.o2r":            []byte("assets of the port"),
				"2ship2harkinian.json": []byte("settings"),
				"2ship.exe":            []byte("an executable"),
			})
			recomp := map[string][]byte{"mm.n64.us.1.0.bin": []byte("recompiled majora progress")}
			discTree(t, tr.recomp, map[string][]byte{
				"saves/mm.n64.us.1.0.bin": recomp["mm.n64.us.1.0.bin"],
				"saves/mm.n64.us.1.0.z64": []byte("a ROM dropped in the saves"),
				"mm.n64.us.1.0.z64":       []byte("the ROM the port copied"),
				"config.json":             []byte("settings"),
			})

			// melonDS (story 3.7): the save beside its ROM, as by default; save
			// states and system files around them.
			ndsROM, ndsSave := synthtest.NDSROM("new device", 0), synthtest.NDSSave("ds progress")
			discTree(t, tr.melonds, map[string][]byte{
				"melonDS.toml": synthtest.MelonDS("", filepath.Join(tr.roms, "nds")),
				"firmware.bin": []byte("a firmware"),
				"bios7.bin":    []byte("a bios"),
			})
			discTree(t, filepath.Join(tr.roms, "nds"), map[string][]byte{
				"Invented DS Game.nds": ndsROM,
				"Invented DS Game.sav": ndsSave,
				"Invented DS Game.ml1": []byte("a save state"),
			})

			token, player := svc.enroll(t, "", "New "+sys.goos)
			ops, stateDir := newDeviceOps(t, svc, sys.goos, tr.vars, token)

			// Found without a typed path, and without a choice of profile.
			scan, err := ops.Scan(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, e := range scan.Emulators {
				found = append(found, e.Adapter)
				if e.Method != "auto" {
					t.Errorf("%s: method %q", e.Adapter, e.Method)
				}
			}
			if !slices.Equal(found, allIDs) {
				t.Errorf("emulators %v, want %v", found, allIDs)
			}
			if len(scan.ProfileChoices) != 0 {
				t.Errorf("profile choices %+v", scan.ProfileChoices)
			}
			for _, e := range scan.Emulators {
				switch e.Adapter {
				case "ship-of-harkinian", "2-ship-2-harkinian", "zelda64recomp", "dolphin-gc", "pcsx2", "ppsspp", "melonds":
					if e.Profile != "device" {
						t.Errorf("%s: profile %q", e.Adapter, e.Profile)
					}
				}
			}
			st, err := state.Load(stateDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range allIDs {
				if st.Detections[id] != "auto" || st.DetectionCatalogs[id] != cat.CatalogVersion {
					t.Errorf("%s: detection %q, catalogue %d; want auto, %d", id, st.Detections[id], st.DetectionCatalogs[id], cat.CatalogVersion)
				}
			}

			// The Games: none held; each port is the Game of its Adapter.
			games, err := ops.Games(ctx)
			if err != nil {
				t.Fatal(err)
			}
			byRef := map[string]daemon.GameResult{}
			for _, g := range games.Games {
				byRef[g.System+"/"+g.Ref] = g
				if g.Held {
					t.Errorf("game %s/%s is held: %+v", g.System, g.Ref, g)
				}
			}
			for ref, name := range map[string]string{
				"n64/SOH":           "The Legend of Zelda: Ocarina of Time (Ship of Harkinian)",
				"n64/2S2H":          "The Legend of Zelda: Majora's Mask (2 Ship 2 Harkinian)",
				"n64/ZELDA64RECOMP": "The Legend of Zelda: Majora's Mask (Zelda64Recomp)",
			} {
				if g, ok := byRef[ref]; !ok || g.Status != daemon.GameIdentified || g.Level != "internal_id" || g.Name != name {
					t.Errorf("game %s: %+v", ref, g)
				}
			}

			// The first synchronisation sends every Save, each Version holding
			// its save files alone.
			switchBytes := map[string][]byte{}
			for rel, content := range switchFiles {
				switchBytes[rel] = []byte(content)
			}
			switchID := discVersion(t, switchBytes)
			hash := romhash.Sum(romhash.RuleSNES, e2eROM)
			want := map[string]struct {
				key protocol.SaveKey
				id  string
			}{
				"eden/" + synthtest.TitleA:   {protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}, switchID},
				"lichii/" + synthtest.TitleA: {protocol.SaveKey{System: "switch", TitleID: synthtest.TitleA, FormatFamily: "switch-save-fs", Slot: "account"}, switchID},
				"ryujinx/" + synthtest.TitleB: {protocol.SaveKey{System: "switch", TitleID: synthtest.TitleB, FormatFamily: "switch-save-fs", Slot: "account"},
					discVersion(t, map[string][]byte{"save.bin": []byte("progress of game B")})},
				"retroarch-snes9x/" + hash: {protocol.SaveKey{System: "snes", TitleID: hash, FormatFamily: "retroarch-snes9x", Slot: "battery"}, oneFileVersion(t, srm)},
				"dolphin-gc/GALE01":        {protocol.SaveKey{System: "gc", TitleID: "GALE01", FormatFamily: "gc-gci", Slot: "save"}, discVersion(t, map[string][]byte{"save.gci": gci})},
				"pcsx2/Mcd001.ps2":         {protocol.SaveKey{System: "ps2", TitleID: "Mcd001.ps2", FormatFamily: "ps2-memcard-file", Slot: "card"}, discVersion(t, map[string][]byte{"card.ps2": card})},
				"ppsspp/ULUS10041DATA00":   {protocol.SaveKey{System: "psp", TitleID: "ULUS10041DATA00", FormatFamily: "psp-savedata", Slot: "save"}, discVersion(t, psp)},
				"ship-of-harkinian/SOH":    {protocol.SaveKey{System: "n64", TitleID: "SOH", FormatFamily: "n64-soh-save", Slot: "save"}, discVersion(t, soh)},
				"2-ship-2-harkinian/2S2H":  {protocol.SaveKey{System: "n64", TitleID: "2S2H", FormatFamily: "n64-2s2h-save", Slot: "save"}, discVersion(t, s2h)},
				"zelda64recomp/ZELDA64RECOMP": {protocol.SaveKey{System: "n64", TitleID: "ZELDA64RECOMP", FormatFamily: "n64-zelda64recomp-save", Slot: "save"},
					discVersion(t, recomp)},
				"melonds/" + romhash.Sum(romhash.RuleNDS, ndsROM): {protocol.SaveKey{System: "nds", TitleID: romhash.Sum(romhash.RuleNDS, ndsROM), FormatFamily: "nds-raw-sram", Slot: "battery"},
					oneFileVersion(t, ndsSave)},
			}
			// One Game per reference of the Saves of the tree (Eden and Lichii
			// share game A), whatever the number of Adapters of the catalogue.
			wantRefs := map[string]bool{}
			for _, w := range want {
				wantRefs[w.key.System+"/"+w.key.TitleID] = true
			}
			if len(games.Games) != len(wantRefs) || len(byRef) != len(wantRefs) {
				t.Errorf("%d games, want %d: %+v", len(games.Games), len(wantRefs), games.Games)
			}
			for ref := range wantRefs {
				if _, ok := byRef[ref]; !ok {
					t.Errorf("no game %s", ref)
				}
			}

			items := discSync(t, ops)
			if len(items) != len(want) {
				t.Errorf("items %v, want %d", items, len(want))
			}
			for k, w := range want {
				it, ok := items[k]
				if !ok {
					t.Errorf("no item %s", k)
					continue
				}
				// Lichii holds the Version Eden sends.
				action := daemon.ActionUpload
				if it.Adapter == "lichii" {
					action = daemon.ActionNothing
				}
				if it.Action != action || it.State != daemon.StateUpToDate || it.VersionID != w.id || it.Head != w.id || it.Key != w.key {
					t.Errorf("first sync %s: %+v, want %s under %+v", k, it, w.id, w.key)
				}
				if !svc.blobExists(t, player, w.id) {
					t.Errorf("archive of %s (%s) missing", k, w.id)
				}
			}

			// The link of the EmuDeck is still a link.
			if sys.link && sohSaves != filepath.Join(tr.soh, "Save") {
				if info, err := os.Lstat(filepath.Join(tr.soh, "Save")); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("the save folder of Ship of Harkinian is no longer a link: %v", err)
				}
			}
		})
	}
}
