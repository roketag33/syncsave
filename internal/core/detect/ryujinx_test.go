package detect

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/imkvdb"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// fork finds the emulator ryujinx in res.
func fork(t *testing.T, res Result) Emulator {
	t.Helper()
	for _, emu := range res.Emulators {
		if emu.Adapter.ID == "ryujinx" {
			return emu
		}
	}
	t.Fatalf("ryujinx not found in %+v", res.Emulators)
	return Emulator{}
}

// twoGames writes under root an index of TitleA and TitleB for
// RyujinxProfile, in the SaveDataIds 1 and 2, with their save folders, and
// returns the bytes of the index.
func twoGames(t *testing.T, root string) []byte {
	t.Helper()
	a := synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1)
	b := synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2)
	data := synthtest.Imkvdb(a, b)
	synthtest.RyujinxIndex(t, root, data)
	synthtest.RyujinxSave(t, root, a, map[string]string{"save.bin": "game A"})
	synthtest.RyujinxSave(t, root, b, map[string]string{"save.bin": "game B"})
	return data
}

// E03-REQ-19, OKR-6, INV-14: the fork is found at each of its default
// locations, under Windows and under Linux (native and Flatpak), with the
// method auto and no path typed.
func TestDetectRyujinxDefaultRoots(t *testing.T) {
	cases := []struct {
		name, goos string
		vars       func(home string) map[string]string
		root       string
	}{
		{"windows", "windows", func(h string) map[string]string { return map[string]string{"APPDATA": h} }, "Ryujinx"},
		{"linux xdg", "linux", func(h string) map[string]string {
			return map[string]string{"HOME": filepath.Join(h, "home"), "XDG_CONFIG_HOME": h}
		}, "Ryujinx"},
		{"linux home", "linux", func(h string) map[string]string { return map[string]string{"HOME": h} }, ".config/Ryujinx"},
		{"linux flatpak", "linux", func(h string) map[string]string { return map[string]string{"HOME": h} },
			".var/app/io.github.ryubing.Ryujinx/config/Ryujinx"},
	}
	for _, c := range cases {
		home := t.TempDir()
		root := filepath.Join(home, filepath.FromSlash(c.root))
		twoGames(t, root)
		res, err := Detect(embedded(t), envOf(c.goos, c.vars(home)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		emu := fork(t, res)
		if emu.Method != MethodAuto || emu.Root != root || len(emu.Saves) != 2 || emu.IndexFailure != "" {
			t.Errorf("%s: method %s, root %q, %d saves, failure %q", c.name, emu.Method, emu.Root, len(emu.Saves), emu.IndexFailure)
		}
	}
}

// E03-REQ-20, E03-REQ-21, AD-08: each game of the index is tied to the
// folder 0 of its SaveDataId, under the key of Eden; the entries of another
// type, rank, index, space or of a static id, the profile of the device and
// an entry without a folder give no Save; the index and the tree are left
// as they were.
func TestDetectRyujinxIndex(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Ryujinx")
	a := synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1)
	b := synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2)
	others := []synthtest.IndexEntry{}
	for i, change := range []func(*synthtest.IndexEntry){
		func(e *synthtest.IndexEntry) { e.Type = 3 },    // device save
		func(e *synthtest.IndexEntry) { e.Type = 0 },    // system save
		func(e *synthtest.IndexEntry) { e.Rank = 1 },    // secondary
		func(e *synthtest.IndexEntry) { e.Index = 1 },   // another index
		func(e *synthtest.IndexEntry) { e.SpaceID = 0 }, // system partition
		func(e *synthtest.IndexEntry) { e.StaticSaveDataID = 9 },
		func(e *synthtest.IndexEntry) { e.UserHigh, e.UserLow = 0, 0 }, // device space
	} {
		e := synthtest.AccountEntry(t, "0100000000777000", synthtest.RyujinxProfile, uint64(0x10+i))
		change(&e)
		synthtest.RyujinxSave(t, root, e, map[string]string{"save.bin": "not an account save"})
		others = append(others, e)
	}
	// A game of the index whose folder is absent: no Save.
	missing := synthtest.AccountEntry(t, "0100000000888000", synthtest.RyujinxProfile, 0x20)
	data := synthtest.Imkvdb(append([]synthtest.IndexEntry{b, a, missing}, others...)...)
	index := synthtest.RyujinxIndex(t, root, data)
	dirA := synthtest.RyujinxSave(t, root, a, map[string]string{"save.bin": "game A"})
	dirB := synthtest.RyujinxSave(t, root, b, map[string]string{"save.bin": "game B"})
	before := snapshot(t, home)

	res, err := Detect(embedded(t), windowsEnv(home))
	if err != nil {
		t.Fatal(err)
	}
	emu := fork(t, res)
	if !slices.Equal(emu.Profiles, []string{synthtest.RyujinxProfile}) || emu.IndexFailure != "" {
		t.Fatalf("profiles %v, failure %q", emu.Profiles, emu.IndexFailure)
	}
	if len(emu.Saves) != 2 {
		t.Fatalf("saves %+v, want 2", emu.Saves)
	}
	for i, want := range []struct{ title, dir string }{{synthtest.TitleA, dirA}, {synthtest.TitleB, dirB}} {
		s := emu.Saves[i]
		key := protocol.SaveKey{System: "switch", TitleID: want.title, FormatFamily: "switch-save-fs", Slot: "account"}
		if s.ProfileID != synthtest.RyujinxProfile || s.TitleID != want.title || s.Dir != want.dir || s.Key != key || s.File != "" {
			t.Errorf("save %d: %+v", i, s)
		}
	}
	if filepath.Base(dirA) != "0" || filepath.Base(filepath.Dir(dirA)) != "0000000000000001" {
		t.Errorf("save folder of game A %q", dirA)
	}
	for _, p := range emu.Parents {
		if p.ProfileID != synthtest.RyujinxProfile || p.Name != "0" || (p.TitleID != synthtest.TitleA && p.TitleID != synthtest.TitleB) {
			t.Errorf("parent %+v", p)
		}
	}
	if len(emu.Parents) != 2 {
		t.Errorf("parents %+v, want the folders of the two SaveDataIds", emu.Parents)
	}
	if got, _ := os.ReadFile(index); !bytes.Equal(got, data) {
		t.Error("the index changed")
	}
	if after := snapshot(t, home); !slices.Equal(before, after) {
		t.Errorf("detection changed the tree:\nbefore %v\nafter  %v", before, after)
	}
}

// E03-REQ-25: an absent index is no failure and no save; an index that
// cannot be read, truncated, of an unknown format or naming a game of a
// profile twice gives its failure and no profile, Save or Parent, even with
// the save folders in place; nothing is written.
func TestDetectRyujinxIndexFailures(t *testing.T) {
	good := func(t *testing.T) []byte {
		return synthtest.Imkvdb(
			synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1),
			synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2))
	}
	cases := []struct {
		name  string
		index func(t *testing.T, root string)
		want  string
	}{
		{"absent", func(*testing.T, string) {}, ""},
		{"truncated", func(t *testing.T, root string) {
			data := good(t)
			synthtest.RyujinxIndex(t, root, data[:len(data)-10])
		}, IndexUnreadable},
		{"empty file", func(t *testing.T, root string) { synthtest.RyujinxIndex(t, root, nil) }, IndexUnreadable},
		{"unknown magic", func(t *testing.T, root string) {
			data := good(t)
			copy(data, "XXXX")
			synthtest.RyujinxIndex(t, root, data)
		}, IndexUnknownFormat},
		{"key size", func(t *testing.T, root string) {
			data := good(t)
			binary.LittleEndian.PutUint32(data[12+4:], 0x60)
			synthtest.RyujinxIndex(t, root, data)
		}, IndexUnknownFormat},
		{"same game twice", func(t *testing.T, root string) {
			synthtest.RyujinxIndex(t, root, synthtest.Imkvdb(
				synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1),
				synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 2)))
		}, IndexUnknownFormat},
		{"a folder", func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(imkvdb.IndexPath)), 0o755); err != nil {
				t.Fatal(err)
			}
		}, IndexUnreadable},
	}
	for _, c := range cases {
		home := t.TempDir()
		root := filepath.Join(home, "Ryujinx")
		for _, e := range []synthtest.IndexEntry{
			synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1),
			synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2),
		} {
			synthtest.RyujinxSave(t, root, e, map[string]string{"save.bin": "x"})
		}
		c.index(t, root)
		before := snapshot(t, home)
		res, err := Detect(embedded(t), windowsEnv(home))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		emu := fork(t, res)
		if emu.IndexFailure != c.want || len(emu.Saves) != 0 || len(emu.Profiles) != 0 || len(emu.Parents) != 0 {
			t.Errorf("%s: failure %q (want %q), saves %+v, profiles %v, parents %+v",
				c.name, emu.IndexFailure, c.want, emu.Saves, emu.Profiles, emu.Parents)
		}
		if after := snapshot(t, home); !slices.Equal(before, after) {
			t.Errorf("%s: detection changed the tree", c.name)
		}
	}
}

// An index larger than imkvdb.MaxIndexBytes is not read.
func TestDetectRyujinxIndexTooLarge(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Ryujinx")
	p := synthtest.RyujinxIndex(t, root, nil)
	if err := os.Truncate(p, imkvdb.MaxIndexBytes+1); err != nil {
		t.Fatal(err)
	}
	res, err := Detect(embedded(t), windowsEnv(home))
	if err != nil {
		t.Fatal(err)
	}
	if emu := fork(t, res); emu.IndexFailure != IndexUnreadable {
		t.Errorf("failure %q", emu.IndexFailure)
	}
}

// E03-REQ-27, AD-08: the second layout of Eden alone, then the main one
// alone, are each read in place; a profile has one form in both; when both
// hold a game of a profile, the second one is used, as Eden does; nothing
// is created.
func TestDetectEdenSecondLayout(t *testing.T) {
	saveRoot := func(appdata string) string {
		return filepath.Join(appdata, "eden", filepath.FromSlash(synthtest.SaveRoot))
	}
	t.Run("second only", func(t *testing.T) {
		appdata := t.TempDir()
		dir := synthtest.EdenAltSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
		before := snapshot(t, appdata)
		res, err := Detect(embedded(t), windowsEnv(appdata))
		if err != nil {
			t.Fatal(err)
		}
		emu := res.Emulators[0]
		if emu.Adapter.ID != "eden" || !slices.Equal(emu.Profiles, []string{synthtest.ProfileA}) {
			t.Fatalf("%s: profiles %v", emu.Adapter.ID, emu.Profiles)
		}
		if len(emu.Saves) != 1 || emu.Saves[0].Dir != dir || emu.Saves[0].ProfileID != synthtest.ProfileA || emu.Saves[0].TitleID != synthtest.TitleA {
			t.Fatalf("saves %+v", emu.Saves)
		}
		if len(emu.Parents) != 1 || emu.Parents[0] != (Parent{ProfileID: synthtest.ProfileA, TitleID: synthtest.TitleA, Name: "0", Dir: filepath.Dir(dir)}) {
			t.Errorf("parents %+v", emu.Parents)
		}
		if isDirectory(saveRoot(appdata)) {
			t.Error("a folder of the main layout was created")
		}
		if after := snapshot(t, appdata); !slices.Equal(before, after) {
			t.Error("detection changed the tree")
		}
	})
	t.Run("main only", func(t *testing.T) {
		appdata := t.TempDir()
		dir := synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
		res, err := Detect(embedded(t), windowsEnv(appdata))
		if err != nil {
			t.Fatal(err)
		}
		emu := res.Emulators[0]
		if len(emu.Saves) != 1 || emu.Saves[0].Dir != dir {
			t.Fatalf("saves %+v", emu.Saves)
		}
		if isDirectory(filepath.Join(appdata, "eden", filepath.FromSlash(synthtest.EdenAltRoot))) {
			t.Error("a folder of the second layout was created")
		}
	})
	t.Run("both", func(t *testing.T) {
		appdata := t.TempDir()
		synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "main"})
		dirB := synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "main"})
		altA := synthtest.EdenAltSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "second"})
		altB := synthtest.EdenAltSave(t, appdata, "eden", synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "second"})
		res, err := Detect(embedded(t), windowsEnv(appdata))
		if err != nil {
			t.Fatal(err)
		}
		emu := res.Emulators[0]
		want := []string{synthtest.ProfileB, synthtest.ProfileA}
		slices.Sort(want)
		if !slices.Equal(emu.Profiles, want) {
			t.Errorf("profiles %v, want %v", emu.Profiles, want)
		}
		got := map[[2]string]string{}
		for _, s := range emu.Saves {
			got[[2]string{s.ProfileID, s.TitleID}] = s.Dir
		}
		wantSaves := map[[2]string]string{
			{synthtest.ProfileA, synthtest.TitleA}: altA,
			{synthtest.ProfileA, synthtest.TitleB}: dirB,
			{synthtest.ProfileB, synthtest.TitleB}: altB,
		}
		if len(got) != len(emu.Saves) || len(got) != len(wantSaves) {
			t.Fatalf("saves %+v", emu.Saves)
		}
		for k, v := range wantSaves {
			if got[k] != v {
				t.Errorf("save %v in %q, want %q", k, got[k], v)
			}
		}
		// The parents of both layouts.
		if len(emu.Parents) != 3 {
			t.Errorf("parents %+v", emu.Parents)
		}
	})
	t.Run("profile forms", func(t *testing.T) {
		raw := synthtest.EdenRawProfile(t, synthtest.ProfileA)
		if raw == synthtest.ProfileA || rawProfile(raw) != synthtest.ProfileA {
			t.Errorf("raw %q gives %q", raw, rawProfile(raw))
		}
		if rawProfile("not hex") != "not hex" {
			t.Error("a name that is not hex must stay as it is")
		}
	})
}
