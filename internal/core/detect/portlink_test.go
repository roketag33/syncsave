package detect

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// Follow-up review of story 3.4: the save folder of a port linked elsewhere
// (EmuDeck) is read and written in its target only when that target can be
// a save folder. Synthetic trees only.

// symlinkOrSkip makes link a symbolic link to target, or skips the test
// when the system refuses it (Windows without the right).
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
}

// junctionOrSkip makes link a junction to the folder target under
// Windows, or skips the test elsewhere or when mklink fails.
func junctionOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("junctions are a Windows feature")
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("junctions unavailable: %v: %s", err, out)
	}
}

// stillLinked reports whether p is still a symbolic link or a junction.
func stillLinked(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && isLink(savefs.Host{}, p, fi)
}

// sohLinux is the Linux root of Ship of Harkinian under home.
func sohLinux(home string) string { return filepath.Join(home, ".local", "share", "soh") }

// INV-3, E03-REQ-53: a relative link, a chain of links and, under Windows,
// a junction are followed to the real target folder: the Save and its
// Parent are there, its Version holds the save files of the target, and
// the link stays as it is.
func TestPortLinkFollowedToItsTarget(t *testing.T) {
	cases := []struct {
		name string
		link func(t *testing.T, home, target, link string)
	}{
		{"relative link", func(t *testing.T, home, target, link string) {
			rel, err := filepath.Rel(filepath.Dir(link), target)
			if err != nil {
				t.Fatal(err)
			}
			symlinkOrSkip(t, rel, link)
		}},
		{"chain of links", func(t *testing.T, home, target, link string) {
			middle := filepath.Join(home, "Emulation", "saves", "soh-link")
			symlinkOrSkip(t, target, middle)
			symlinkOrSkip(t, middle, link)
		}},
		{"junction", func(t *testing.T, home, target, link string) { junctionOrSkip(t, target, link) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			target := filepath.Join(home, "Emulation", "saves", "soh")
			writeAll(t, target, map[string][]byte{"file1.sav": []byte("slot 1"), "x.otr": []byte("archive")})
			root := sohLinux(home)
			writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
			link := filepath.Join(root, "Save")
			c.link(t, home, target, link)
			res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
			e := emulator(t, res, "ship-of-harkinian")
			real, err := filepath.EvalSymlinks(target)
			if err != nil {
				t.Fatal(err)
			}
			if len(e.Saves) != 1 || e.Saves[0].Dir != real || e.Saves[0].TitleID != "SOH" {
				t.Fatalf("saves %+v, want one in %s", e.Saves, real)
			}
			if got := versionFiles(t, e.Adapter, e.Saves[0].Dir); !slices.Equal(got, []string{"file1.sav"}) {
				t.Errorf("Version files %v", got)
			}
			if len(e.Parents) != 1 || e.Parents[0].Dir != filepath.Dir(real) || e.Parents[0].Name != filepath.Base(real) {
				t.Errorf("parents %+v", e.Parents)
			}
			if !stillLinked(link) {
				t.Error("the link changed")
			}
		})
	}
}

// INV-1 to INV-3: a link whose target cannot be a save folder gives no
// Save, and its Parent stays the link, so that nothing is ever written
// there: a volume root, the root of the port, the home folder (a folder
// that holds the link), a ROM folder, a loop of links. Detection never
// fails for it.
func TestPortLinkToAnUnsafeTargetGivesNoSave(t *testing.T) {
	cases := []struct {
		name   string
		target func(t *testing.T, home, root, link string) string
	}{
		{"volume root", func(t *testing.T, home, root, link string) string {
			return filepath.VolumeName(home) + string(filepath.Separator)
		}},
		{"root of the port", func(t *testing.T, home, root, link string) string { return root }},
		{"root of the port, relative", func(t *testing.T, home, root, link string) string { return "." }},
		{"home folder", func(t *testing.T, home, root, link string) string { return home }},
		{"ROM folder", func(t *testing.T, home, root, link string) string {
			roms := filepath.Join(home, "Emulation", "roms", "n64")
			writeAll(t, roms, map[string][]byte{"file1.sav": []byte("a save next to the ROMs"), "oot.z64": []byte("a ROM")})
			return roms
		}},
		{"loop of two links", func(t *testing.T, home, root, link string) string {
			other := filepath.Join(home, "loop")
			symlinkOrSkip(t, link, other)
			return other
		}},
		{"link to itself", func(t *testing.T, home, root, link string) string { return link }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			root := sohLinux(home)
			writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
			link := filepath.Join(root, "Save")
			symlinkOrSkip(t, c.target(t, home, root, link), link)
			res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
			e := emulator(t, res, "ship-of-harkinian")
			if len(e.Saves) != 0 {
				t.Errorf("saves %+v, want none", e.Saves)
			}
			if len(e.Parents) != 1 || e.Parents[0].Dir != root || e.Parents[0].Name != "Save" || e.Parents[0].TitleID != "SOH" {
				t.Errorf("parents %+v, want the link", e.Parents)
			}
			if !stillLinked(link) {
				t.Error("the link changed")
			}
		})
	}
}

// INV-3: a broken link (its target moved aside by an interrupted write)
// gives no Save and a Parent where the target was, so that the Daemon puts
// the folder back there; a broken link into a ROM folder keeps the link as
// its Parent.
func TestPortBrokenLink(t *testing.T) {
	home := t.TempDir()
	saves := filepath.Join(home, "Emulation", "saves")
	if err := os.MkdirAll(saves, 0o755); err != nil {
		t.Fatal(err)
	}
	root := sohLinux(home)
	writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
	link := filepath.Join(root, "Save")
	symlinkOrSkip(t, filepath.Join(saves, "soh"), link)
	e := emulator(t, detectWith(t, envOf("linux", map[string]string{"HOME": home})), "ship-of-harkinian")
	real, err := filepath.EvalSymlinks(saves)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Saves) != 0 || len(e.Parents) != 1 || e.Parents[0].Dir != real || e.Parents[0].Name != "soh" {
		t.Errorf("broken link: saves %+v, parents %+v", e.Saves, e.Parents)
	}

	home = t.TempDir()
	root = sohLinux(home)
	writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
	link = filepath.Join(root, "Save")
	symlinkOrSkip(t, filepath.Join(home, "Emulation", "roms", "soh"), link)
	e = emulator(t, detectWith(t, envOf("linux", map[string]string{"HOME": home})), "ship-of-harkinian")
	if len(e.Saves) != 0 || len(e.Parents) != 1 || e.Parents[0].Dir != root || e.Parents[0].Name != "Save" {
		t.Errorf("broken link into roms: saves %+v, parents %+v", e.Saves, e.Parents)
	}
}

// INV-3: a port linked to a folder that holds the root of another emulator,
// to the target of another port, or into the save folder of another
// emulator gives no Save, and its Parent is the link: a write would swap
// the saves of the other emulator with it.
func TestPortLinkOverlapsAnotherEmulator(t *testing.T) {
	flatpak := func(home string) string {
		return filepath.Join(home, ".var", "app", "com.shipofharkinian.ShipOfHarkinian", "data", "soh")
	}
	t.Run("holds another root", func(t *testing.T) {
		home := t.TempDir()
		share := filepath.Join(home, ".local", "share")
		writeAll(t, filepath.Join(share, "eden"), map[string][]byte{"qt-config.ini": []byte("settings")})
		writeAll(t, share, map[string][]byte{"file1.sav": []byte("slot 1")})
		root := flatpak(home)
		writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
		symlinkOrSkip(t, share, filepath.Join(root, "Save"))
		res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
		emulator(t, res, "eden")
		e := emulator(t, res, "ship-of-harkinian")
		if len(e.Saves) != 0 || len(e.Parents) != 1 || e.Parents[0].Dir != root || e.Parents[0].Name != "Save" {
			t.Errorf("saves %+v, parents %+v", e.Saves, e.Parents)
		}
	})
	t.Run("two ports, one target", func(t *testing.T) {
		home := t.TempDir()
		shared := filepath.Join(home, "Emulation", "saves", "shared")
		writeAll(t, shared, map[string][]byte{"file1.sav": []byte("whose slot?")})
		soh := flatpak(home)
		s2h := filepath.Join(home, ".local", "share", "2s2h")
		writeAll(t, soh, map[string][]byte{"oot.otr": []byte("assets")})
		writeAll(t, s2h, map[string][]byte{"mm.o2r": []byte("assets")})
		symlinkOrSkip(t, shared, filepath.Join(soh, "Save"))
		symlinkOrSkip(t, shared, filepath.Join(s2h, "saves"))
		res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
		for id, root := range map[string]string{"ship-of-harkinian": soh, "2-ship-2-harkinian": s2h} {
			e := emulator(t, res, id)
			if len(e.Saves) != 0 || len(e.Parents) != 1 || e.Parents[0].Dir != root {
				t.Errorf("%s: saves %+v, parents %+v", id, e.Saves, e.Parents)
			}
		}
	})
	t.Run("inside another save folder", func(t *testing.T) {
		home := t.TempDir()
		psp := filepath.Join(home, ".config", "ppsspp", "PSP", "SAVEDATA", "ULUS10041DATA00")
		writeAll(t, psp, map[string][]byte{"DATA.BIN": []byte("psp progress"), "soh/file1.sav": []byte("slot 1")})
		root := flatpak(home)
		writeAll(t, root, map[string][]byte{"oot.otr": []byte("assets")})
		symlinkOrSkip(t, filepath.Join(psp, "soh"), filepath.Join(root, "Save"))
		res := detectWith(t, envOf("linux", map[string]string{"HOME": home}))
		if p := emulator(t, res, "ppsspp"); len(p.Saves) != 1 {
			t.Fatalf("ppsspp saves %+v", p.Saves)
		}
		if e := emulator(t, res, "ship-of-harkinian"); len(e.Saves) != 0 {
			t.Errorf("saves %+v", e.Saves)
		}
	})
}

// INV-1, INV-2: a link inside the save folder of a port is never followed:
// the file or the folder it names never enters the Version.
func TestPortLinkInsideTheSaveFolder(t *testing.T) {
	home := t.TempDir()
	outside := filepath.Join(home, "outside")
	writeAll(t, outside, map[string][]byte{"secret.sav": []byte("not a save of the port"), "deep.sav": []byte("not either")})
	root := sohLinux(home)
	writeAll(t, root, map[string][]byte{"Save/file1.sav": []byte("slot 1")})
	symlinkOrSkip(t, filepath.Join(outside, "secret.sav"), filepath.Join(root, "Save", "link.sav"))
	symlinkOrSkip(t, outside, filepath.Join(root, "Save", "sub"))
	e := emulator(t, detectWith(t, envOf("linux", map[string]string{"HOME": home})), "ship-of-harkinian")
	if len(e.Saves) != 1 || e.Saves[0].Dir != filepath.Join(root, "Save") {
		t.Fatalf("saves %+v", e.Saves)
	}
	if got := versionFiles(t, e.Adapter, e.Saves[0].Dir); !slices.Equal(got, []string{"file1.sav"}) {
		t.Errorf("Version files %v, want file1.sav alone", got)
	}
}
