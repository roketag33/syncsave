package scope

import "testing"

// E02-REQ-07, INV-1, INV-2
func TestDenied(t *testing.T) {
	denied := []string{
		"prod.keys", "PROD.KEYS", "title.keys", "dev.keys", "console.keys",
		"keys/anything.bin", "sub/Keys/x.dat", "firmware/a.nca", "registered/000/x",
		"nand/system/save/8000000000000010", "a/NAND/System/b",
		// The system partition of the Ryujinx forks, its imkvdb index included.
		"bis/system/save/8000000000000000/0/imkvdb.arc", "Ryujinx/BIS/System/x", "bis/system. /x",
		"game.nsp", "game.NSZ", "game.xci", "dir/game.xcz", "x.nca", "x.ncz", "x.nro", "x.nso", "x.kip",
		"disc.iso", "disc.cso", "disc.chd", "disc.cue", "disc.gdi", "disc.rvz", "disc.gcm", "disc.gcz",
		"disc.wbfs", "disc.wia", "x.wad", "x.3ds", "x.cia", "x.nds", "x.gba", "x.gbc", "x.gb",
		"x.sfc", "x.smc", "x.nes", "x.n64", "x.z64", "x.v64",
		"bios.bin", "BIOS_CD_U.bin", "scph1001.bin", "SCPH-70012",
		"game.state", "game.state1", "game.state.auto", "game.ss0", "game.ss9", "game.st0", "game.st9",
		"dir\\prod.keys",
		// Switch tickets.
		"title.tik", "0100000000001000.TIK",
		// BIOS by name prefix or in a bios folder.
		"bios7.rom", "bios/anything.bin", "BIOS/x.rom", "sub/bios/x.bin",
		// Names Windows reads without their final dots and spaces.
		"prod.keys.", "prod.keys ", "PROD.KEYS. .", "title.keys...", "game.nsp.", "x.tik ",
		"keys./x.bin", "firmware /a.bin", "bios.bin.", "game.state1 ",
		// Story 3.7: the DS and DSi system files, the save states of melonDS.
		"bios7.bin", "bios9.bin", "firmware.bin", "DSi_NAND.bin", "dsi_firmware.bin", "dsi_bios7.bin", "dsi_bios9.bin",
		"game.ml1", "game.ML8", "dir/game.nds",
	}
	for _, rel := range denied {
		if !Denied(rel) {
			t.Errorf("Denied(%q) = false, want true", rel)
		}
	}
	allowed := []string{
		"save.bin", "data.dat", "0000000000000001/save.dat", "system.bin", "nand.bin",
		"keyset.txt", "mykeys/x.bin", "biosave.dat", "a.st", "a.sta", "statement.txt",
		"nand/user/save/x.bin", "bis/user/save/0000000000000001/0/x.bin", "bis.bin", "system/bis/x",
		// "bios" inside a name is not a BIOS.
		"symbiosis.bin", "Symbiosis.BIN", "mybios.bin", "save/symbiosis/x.bin", "bios.dat",
		"save.bin.", "data.dat ",
		"game.sav", "game.ml", "game.html1",
	}
	for _, rel := range allowed {
		if Denied(rel) {
			t.Errorf("Denied(%q) = true, want false", rel)
		}
	}
}

// INV-2, story 3.5: the ROMs of the RetroArch cores are refused, the saves
// and the playlists next to them are not.
func TestDeniedRetroArchROMs(t *testing.T) {
	for _, ext := range []string{".md", ".gen", ".smd", ".sms", ".gg", ".fds", ".pce", ".32x", ".a26", ".a78", ".lnx", ".ngp", ".ws", ".wsc", ".vb"} {
		for _, rel := range []string{"Invented Game (USA)" + ext, "roms/x" + ext, "X" + ext + "."} {
			if !Denied(rel) {
				t.Errorf("Denied(%q) = false, want true", rel)
			}
		}
	}
	for _, rel := range []string{"Invented Game (USA).srm", "saves/Snes9x/x.srm", "x.state.auto", "system/bios.bin"} {
		if want := rel != "Invented Game (USA).srm" && rel != "saves/Snes9x/x.srm"; Denied(rel) != want {
			t.Errorf("Denied(%q) = %v, want %v", rel, !want, want)
		}
	}
	if Denied("Snes9x.lpl") || Denied("readme.txt") {
		t.Error("a playlist or a text is not on the deny list")
	}
}

// E03-REQ-51, E03-REQ-52, INV-1, INV-2, story 3.6: the save states, BIOS,
// system NAND, keys and flash of Dolphin, PCSX2 and PPSSPP are refused; their
// saves (memory cards, GCI files, PSP and Wii save folders) are not.
func TestDeniedDiscEmulators(t *testing.T) {
	denied := []string{
		// Save states.
		"StateSaves/GALE01.s01", "Dolphin Emulator/StateSaves/x.bin", "GALE01.s01", "GALE01.S10", "x.s99",
		"sstates/SLUS-20312 (ABCD1234).00.p2s", "x.p2s", "memcards/Mcd002.ps2/x.p2s",
		"PSP/PPSSPP_STATE/ULUS10041_1.00_0.ppst", "x.ppst", "PSP/PPSSPP_STATE/x.jpg",
		// BIOS, NVM and MechaCon images.
		"bios/scph.bin", "PCSX2/bios/anything.txt", "Bios/x", "x.rom0", "x.rom1", "x.rom2", "x.erom", "x.nvm", "x.mec",
		// Wii system NAND and keys.
		"Wii/sys/SYSCONF", "wii/SYS/x", "Wii/title/00000001/00000002/content/title.tmd",
		"Wii/title/00010002/48414141/data/x", "Wii/title/00010008/x", "Wii/ticket/00010000/x.tik",
		"Wii/shared1/content.map", "Wii/shared2/sys/x", "Wii/import/x", "Wii/meta/x",
		"Wii/keys.bin", "keys.bin", "otp.bin", "seeprom.bin", "Wii/clientca.pem", "clientcakey.pem", "rootca.pem",
		"GC/dsp_rom.bin", "GC/dsp_coef.bin", "GC/font_western.bin", "GC/font_japanese.bin",
		// PSP system flash and executables.
		"PSP/flash0/font/x.pgf", "flash0", "PSP/GAME/X/EBOOT.PBP", "x.dol",
	}
	for _, rel := range denied {
		if !Denied(rel) {
			t.Errorf("Denied(%q) = false, want true", rel)
		}
	}
	allowed := []string{
		"memcards/Mcd001.ps2", "Mcd001.ps2", "memcards/Mcd002.ps2/_pcsx2_superblock", "memcards/Mcd002.ps2/BASLUS-20312/x",
		"GC/MemoryCardA.USA.raw", "GC/USA/Card A/01-GALE-pokemon.gci", "x.gci",
		"PSP/SAVEDATA/ULUS10041DATA00/PARAM.SFO", "PSP/SAVEDATA/ULUS10041DATA00/DATA.BIN", "ICON0.PNG",
		"Wii/title/00010000/524d4745/data/banner.bin", "Wii/title/00010000/524d4745/data/save.dat",
		"title/00010001/x", "sys/x", "wii/title/00010000/x", "x.s1", "x.s100", "x.sav",
	}
	for _, rel := range allowed {
		if Denied(rel) {
			t.Errorf("Denied(%q) = true, want false", rel)
		}
	}
}

// E03-REQ-55, INV-2, story 3.4: the asset archives that the PC ports build
// from a ROM and the executables next to them are refused, in any letter
// case and wherever they lie; the save files of the ports are not.
func TestDeniedPortAssets(t *testing.T) {
	denied := []string{
		"oot.otr", "soh.otr", "mm.o2r", "2ship.o2r", "Save/oot.otr", "saves/x.O2R", "OOT.OTR",
		"soh.exe", "2ship.exe", "Zelda64Recompiled.exe", "SDL2.dll", "x/y.DLL",
		"soh.appimage", "2ship.AppImage", "mm.n64.us.1.0.z64",
	}
	for _, rel := range denied {
		if !Denied(rel) {
			t.Errorf("Denied(%q) = false, want true", rel)
		}
	}
	allowed := []string{
		"Save/file1.sav", "Save/global.sav", "saves/file1.sav", "global.sav",
		"saves/mm.n64.us.1.0.bin", "x.bin", "shipofharkinian.json", "imgui.ini",
	}
	for _, rel := range allowed {
		if Denied(rel) {
			t.Errorf("Denied(%q) = true, want false", rel)
		}
	}
	if Included([]string{"*.sav", "**"}, "Save/oot.otr") || Included([]string{"**"}, "soh.exe") {
		t.Error("a pattern of an Adapter must not let an asset archive or an executable in")
	}
}

func TestValidPattern(t *testing.T) {
	for _, p := range []string{"**", "*.bin", "**/*.bin", "save/**", "a/*/b", "file?.dat", "[ab].bin"} {
		if err := ValidPattern(p); err != nil {
			t.Errorf("ValidPattern(%q): %v", p, err)
		}
	}
	for _, p := range []string{"", "/abs", "a\\b", "a//b", "../x", "a/./b", "a**", "**b/c", "[", "a/"} {
		if err := ValidPattern(p); err == nil {
			t.Errorf("ValidPattern(%q): expected an error", p)
		}
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, rel string
		want         bool
	}{
		{"**", "save.bin", true},
		{"**", "a/b/c.bin", true},
		{"*.bin", "save.bin", true},
		{"*.bin", "a/save.bin", false},
		{"**/*.bin", "save.bin", true},
		{"**/*.bin", "a/b/save.bin", true},
		{"**/*.bin", "a/b/save.dat", false},
		{"save/**", "save/a/b", true},
		{"save/**", "other/a", false},
		{"a/*/c", "a/b/c", true},
		{"a/*/c", "a/b/x/c", false},
		{"[", "x", false},
		{"**", "", false},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.rel); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.rel, got, c.want)
		}
	}
}

// E02-REQ-06, E02-REQ-07
func TestIncluded(t *testing.T) {
	patterns := []string{"**/*.bin", "meta.dat"}
	cases := map[string]bool{
		"save.bin":   true,
		"a/save.bin": true,
		"meta.dat":   true,
		"other.dat":  false, // not matched by the Adapter
		"keys/x.bin": false, // denied even though matched
		"bios.bin":   false,
		"game.nsp":   false,
	}
	for rel, want := range cases {
		if got := Included(patterns, rel); got != want {
			t.Errorf("Included(%q) = %v, want %v", rel, got, want)
		}
	}
	if Included(nil, "save.bin") {
		t.Error("no pattern must include nothing")
	}
}
