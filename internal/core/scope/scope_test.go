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
