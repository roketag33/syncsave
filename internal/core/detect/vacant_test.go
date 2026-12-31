package detect

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// vacantOf runs a detection where the account has the saves of wanted (an
// Adapter to a title id) and lists the places given, as adapter/profile: path
// under dir. It checks that nothing was created there.
func vacantOf(t *testing.T, env Env, dir string, wanted map[string]string) []string {
	t.Helper()
	env.Wanted = map[string]map[string]bool{}
	for a, title := range wanted {
		env.Wanted[a] = map[string]bool{title: true}
	}
	var out []string
	for _, e := range detectWith(t, env).Emulators {
		for _, s := range e.Saves {
			if !s.Vacant {
				continue
			}
			p := filepath.Join(s.Dir, s.File)
			if _, err := os.Lstat(p); !os.IsNotExist(err) {
				t.Errorf("%s exists: %v", p, err)
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, e.Adapter.ID+"/"+s.ProfileID+": "+filepath.ToSlash(rel))
		}
	}
	return out
}

func folderIn(t *testing.T, elems ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(elems...), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A game Eden or a fork shows and has no save of gets its folder in each
// profile that has one, where the emulator makes it itself. Never a profile
// (AD-08), nor a folder the emulator does not read.
func TestEdenVacantSaves(t *testing.T) {
	const title = "0400000000EF3000"
	boot := []byte("Booting game: " + title + " | Invented Quest (64-bit) | 1.0.0\n")
	place := func(emu, profile string) string {
		return emu + "/" + profile + ": " + emu + "/" + synthtest.SaveRoot + "/" + profile + "/" + title
	}
	inA := []string{place("eden", synthtest.ProfileA)}
	for name, c := range map[string]struct {
		files map[string][]byte // under the root of Eden
		setup func(t *testing.T, appdata, root string)
		want  []string
	}{
		"seen in the log":      {files: map[string][]byte{"log/eden_log.txt": boot}, want: inA},
		"in the list of games": {files: map[string][]byte{"cache/game_list/" + title + ".appname.txt": nil}, want: inA},
		"unknown to Eden":      {},
		"another game known":   {files: map[string][]byte{"cache/game_list/0400000000EF4000.jpeg": nil}},
		"two profiles": {files: map[string][]byte{"log/eden_log.txt": boot}, setup: func(t *testing.T, _, root string) {
			folderIn(t, root, synthtest.SaveRoot, synthtest.ProfileB)
		}, want: []string{place("eden", synthtest.ProfileB), place("eden", synthtest.ProfileA)}},
		"an empty folder": {files: map[string][]byte{"log/eden_log.txt": boot}, setup: func(t *testing.T, _, root string) {
			folderIn(t, root, synthtest.SaveRoot, synthtest.ProfileA, title)
		}},
		"a file in its place": {files: map[string][]byte{"log/eden_log.txt": boot, synthtest.SaveRoot + "/" + synthtest.ProfileA + "/" + title: []byte("x")}},
		"the second layout is there, empty": {files: map[string][]byte{"log/eden_log.txt": boot}, setup: func(t *testing.T, _, root string) {
			folderIn(t, root, synthtest.EdenAltRoot, synthtest.EdenRawProfile(t, synthtest.ProfileA), title)
		}},
		"no profile folder": {files: map[string][]byte{"log/eden_log.txt": boot}, setup: func(t *testing.T, _, root string) {
			if err := os.RemoveAll(filepath.Join(root, synthtest.SaveRoot, synthtest.ProfileA)); err != nil {
				t.Fatal(err)
			}
		}},
		"the saves are elsewhere": {files: map[string][]byte{"log/eden_log.txt": boot,
			"config/qt-config.ini": []byte("[Data%20Storage]\nnand_directory\\default=false\nnand_directory=E:/elsewhere/nand/\n")}},
		"the default place, written": {files: map[string][]byte{"log/eden_log.txt": boot}, setup: func(t *testing.T, _, root string) {
			write(t, filepath.Join(root, "config", "qt-config.ini"),
				[]byte("[Data%20Storage]\nnand_directory\\default=false\nnand_directory="+filepath.ToSlash(filepath.Join(root, "nand"))+"/\n"))
		}, want: inA},
	} {
		t.Run(name, func(t *testing.T) {
			appdata := t.TempDir()
			root := filepath.Join(appdata, "eden")
			synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "x"})
			writeAll(t, root, c.files)
			if c.setup != nil {
				c.setup(t, appdata, root)
			}
			env := envOf("windows", map[string]string{"APPDATA": appdata})
			if got := vacantOf(t, env, appdata, map[string]string{"eden": title}); !slices.Equal(got, c.want) {
				t.Errorf("vacant = %q, want %q", got, c.want)
			}
			if got := vacantOf(t, env, appdata, nil); len(got) != 0 {
				t.Errorf("vacant = %q for an account without the game", got)
			}
		})
	}
}

// PPSSPP, the Wii, the PS2 cards in folders and the ports: the folder above
// must be there, and the name must be the one the emulator reads.
func TestFolderVacantSaves(t *testing.T) {
	const slots = "[MemoryCards]\nSlot1_Enable = true\nSlot1_Filename = Shared.ps2\nSlot2_Enable = false\nSlot2_Filename = Off.ps2\n"
	for name, c := range map[string]struct {
		root           string // under the folder of the player
		adapter, title string
		files          map[string][]byte
		dirs           []string
		also           map[string]string
		want           string // under root, "" for none
	}{
		"PSP": {root: "Documents/PPSSPP", adapter: "ppsspp", title: "ULUS10041DATA00", dirs: []string{"PSP/SAVEDATA"},
			want: "PSP/SAVEDATA/ULUS10041DATA00"},
		"PSP, a file in its place": {root: "Documents/PPSSPP", adapter: "ppsspp", title: "ULUS10041DATA00",
			files: map[string][]byte{"PSP/SAVEDATA/ULUS10041DATA00": []byte("x")}},
		"PSP, never started": {root: "Documents/PPSSPP", adapter: "ppsspp", title: "ULUS10041DATA00", dirs: []string{"PSP"}},
		"Wii": {root: "Documents/Dolphin Emulator", adapter: "dolphin-wii", title: "524D4745", dirs: []string{"Wii/title/00010000/524d4745"},
			want: "Wii/title/00010000/524d4745/data"},
		"Wii, never launched": {root: "Documents/Dolphin Emulator", adapter: "dolphin-wii", title: "524D4745", dirs: []string{"Wii/title/00010000"}},
		"PS2 card of a slot": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Shared.ps2", dirs: []string{"memcards"},
			files: map[string][]byte{"inis/PCSX2.ini": []byte(slots)}, want: "memcards/Shared.ps2"},
		"PS2 card of a slot not in use": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Off.ps2", dirs: []string{"memcards"},
			files: map[string][]byte{"inis/PCSX2.ini": []byte(slots)}},
		"PS2 card without settings": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Shared.ps2", dirs: []string{"memcards"}},
		"PS2 card that is a file here": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Shared.ps2",
			files: map[string][]byte{"inis/PCSX2.ini": []byte(slots), "memcards/Shared.ps2": []byte("a card")}},
		"PS2 card that is also a file in the account": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Shared.ps2", dirs: []string{"memcards"},
			files: map[string][]byte{"inis/PCSX2.ini": []byte(slots)}, also: map[string]string{"pcsx2": "Shared.ps2"}},
		"PS2 cards elsewhere": {root: "Documents/PCSX2", adapter: "pcsx2-folder", title: "Shared.ps2", dirs: []string{"memcards"},
			files: map[string][]byte{"inis/PCSX2.ini": []byte(slots + "[Folders]\nMemoryCards = E:\\cards\n")}},
		"port":                  {root: "Documents/Ship of Harkinian", adapter: "ship-of-harkinian", title: "SOH", want: "Save"},
		"port, an empty folder": {root: "Documents/Ship of Harkinian", adapter: "ship-of-harkinian", title: "SOH", dirs: []string{"Save"}},
	} {
		t.Run(name, func(t *testing.T) {
			user := t.TempDir()
			root := filepath.Join(user, filepath.FromSlash(c.root))
			folderIn(t, root)
			for _, d := range c.dirs {
				folderIn(t, root, d)
			}
			writeAll(t, root, c.files)
			wanted := map[string]string{c.adapter: c.title}
			for a, title := range c.also {
				wanted[a] = title
			}
			var want []string
			if c.want != "" {
				want = []string{c.adapter + "/device: " + c.want}
			}
			env := envOf("windows", map[string]string{"USERPROFILE": user})
			if got := vacantOf(t, env, root, wanted); !slices.Equal(got, want) {
				t.Errorf("vacant = %q, want %q", got, want)
			}
		})
	}
}

// A link that leads nowhere is not a free place: the save folder of a port may
// be on a disk that is not there.
func TestVacantIsNotADeadLink(t *testing.T) {
	user := t.TempDir()
	root := filepath.Join(user, "Documents", "Ship of Harkinian")
	folderIn(t, root)
	if err := os.Symlink(filepath.Join(user, "gone"), filepath.Join(root, "Save")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	env := envOf("windows", map[string]string{"USERPROFILE": user})
	env.Wanted = map[string]map[string]bool{"ship-of-harkinian": {"SOH": true}}
	if e := emulator(t, detectWith(t, env), "ship-of-harkinian"); len(e.Saves) != 0 {
		t.Errorf("saves %+v", e.Saves)
	}
}

// The GCI file of a game goes to the card of its region that Dolphin keeps as
// a folder; its name is known with the Version only.
func TestGCIVacantSaves(t *testing.T) {
	const usa = "dolphin-gc/device: GC/USA/Card A/.syncsave-GALE01"
	for name, c := range map[string]struct {
		title, ini string
		noINI      bool
		dirs       []string
		files      map[string][]byte
		want       string
	}{
		"slot A by default":      {title: "GALE01", want: usa},
		"slot A, a folder":       {title: "GALE01", ini: "SlotA = 8\nSlotB = 8\n", dirs: []string{"GC/USA/Card A"}, want: usa},
		"slot B, a folder":       {title: "GALE01", ini: "SlotA = 1\nSlotB = 8\n", want: "dolphin-gc/device: GC/USA/Card B/.syncsave-GALE01"},
		"cards in one file":      {title: "GALE01", ini: "SlotA = 1\nSlotB = 255\n"},
		"a card file in use":     {title: "GALE01", files: map[string][]byte{"GC/MemoryCardA.USA.raw": []byte("card")}},
		"a folder elsewhere":     {title: "GALE01", ini: "SlotA = 8\nGCIFolderAPath = E:/cards\n"},
		"no settings":            {title: "GALE01", noINI: true},
		"Europe":                 {title: "GALP01", want: "dolphin-gc/device: GC/EUR/Card A/.syncsave-GALP01"},
		"Japan":                  {title: "GALJ01", want: "dolphin-gc/device: GC/JAP/Card A/.syncsave-GALJ01"},
		"a region not certain":   {title: "GALK01"},
		"a save of the game":     {title: "GALE01", files: map[string][]byte{"GC/USA/Card B/01-GALE-mine.gci": []byte("mine")}},
		"a file, not a card":     {title: "GALE01", files: map[string][]byte{"GC/USA/Card A": []byte("x")}},
		"another game of a card": {title: "GALE01", files: map[string][]byte{"GC/USA/Card A/8P-GZ2E-zelda.gci": []byte("zelda")}, want: usa},
	} {
		t.Run(name, func(t *testing.T) {
			appdata := t.TempDir()
			root := filepath.Join(appdata, "Dolphin Emulator")
			for _, d := range append([]string{"GC/USA", "GC/EUR", "GC/JAP"}, c.dirs...) {
				folderIn(t, root, d)
			}
			writeAll(t, root, c.files)
			if !c.noINI {
				write(t, filepath.Join(root, "Config", "Dolphin.ini"), []byte("[General]\nSlotA = 5\n[Core]\n"+c.ini))
			}
			var want []string
			if c.want != "" {
				want = []string{c.want}
			}
			env := envOf("windows", map[string]string{"APPDATA": appdata})
			if got := vacantOf(t, env, root, map[string]string{"dolphin-gc": c.title}); !slices.Equal(got, want) {
				t.Errorf("vacant = %q, want %q", got, want)
			}
		})
	}
}

// Under Linux the settings of Dolphin are not with its saves.
func TestGCIVacantSaveUnderLinux(t *testing.T) {
	home := t.TempDir()
	for _, place := range []struct{ root, ini string }{
		{".local/share/dolphin-emu", ".config/dolphin-emu/Dolphin.ini"},
		{".var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu", ".var/app/org.DolphinEmu.dolphin-emu/config/dolphin-emu/Dolphin.ini"},
	} {
		dir := filepath.Join(home, filepath.Base(filepath.Dir(place.ini)), filepath.Base(filepath.Dir(place.root)))
		root := filepath.Join(dir, filepath.FromSlash(place.root))
		folderIn(t, root, "GC", "USA")
		env := envOf("linux", map[string]string{"HOME": dir})
		if got := vacantOf(t, env, root, map[string]string{"dolphin-gc": "GALE01"}); len(got) != 0 {
			t.Errorf("%s: vacant = %q without settings", place.root, got)
		}
		write(t, filepath.Join(dir, filepath.FromSlash(place.ini)), []byte("[Core]\nSlotA = 8\n"))
		if got := vacantOf(t, env, root, map[string]string{"dolphin-gc": "GALE01"}); len(got) != 1 {
			t.Errorf("%s: vacant = %q", place.root, got)
		}
	}
}

// The name of a GCI file is the one Dolphin gives; a file that is not whole,
// or whose name Dolphin would escape, has none.
func TestGCIFile(t *testing.T) {
	for name, c := range map[string]struct {
		game, internal string
		size           int64
		title, want    string
	}{
		"plain":            {"GALE01", "SuperSmashBros0110290334", 0x4040, "GALE01", "01-GALE-SuperSmashBros0110290334.gci"},
		"spaces and signs": {"GZ2E8P", "a b-c_d.dat", 0x4040, "GZ2E8P", "8P-GZ2E-a b-c_d.dat.gci"},
		"32 characters":    {"GALE01", "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345", 0x4040, "GALE01", "01-GALE-ABCDEFGHIJKLMNOPQRSTUVWXYZ012345.gci"},
		"cut short":        {"GALE01", "save", 0x4000, "", ""},
		"a path":           {"GALE01", `..\..\save`, 0x4040, "", ""},
		"a slash":          {"GALE01", "a/b", 0x4040, "", ""},
		"escaped":          {"GALE01", "a__b", 0x4040, "", ""},
		"another alphabet": {"GALE01", "\x83\x5a\x81\x5b", 0x4040, "", ""},
		"no name":          {"GALE01", "", 0x4040, "", ""},
		"no game":          {"G/LE01", "save", 0x4040, "", ""},
	} {
		title, file, err := GCIFile(synthtest.GCI(c.game, c.internal, 2, "")[:0x40], c.size)
		if title != c.title || file != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: %q, %q, %v", name, title, file, err)
		}
		if err != nil && !errors.Is(err, ErrNotGCI) {
			t.Errorf("%s: %v", name, err)
		}
		if file != "" && scope.Denied(file) {
			t.Errorf("%s: %q is denied", name, file)
		}
	}
	if _, _, err := GCIFile([]byte("GALE01"), 6); !errors.Is(err, ErrNotGCI) {
		t.Errorf("a short file: %v", err)
	}
}
