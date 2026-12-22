package fsx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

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

// INV-3, follow-up review of story 3.4: Apply never swaps a save folder
// that is a symbolic link or a junction: the swap would put a real folder
// in place of the link and leave the saves of its target, never sent,
// behind. Nothing is written, vaulted or left next to the link; the target
// keeps its local save.
func TestApplyRefusesALinkedSaveFolder(t *testing.T) {
	for _, kind := range []string{"symlink", "junction"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "Emulation", "saves", "soh")
			writeFiles(t, target, map[string]string{"file1.sav": "local, never sent"})
			link := filepath.Join(root, "soh", "Save")
			if kind == "symlink" {
				symlinkOrSkip(t, target, link)
			} else {
				junctionOrSkip(t, target, link)
			}
			if !linked(savefs.Host{}, link) {
				t.Fatalf("%s is not seen as a link", kind)
			}
			archive, id := archiveOf(t, map[string]string{"file1.sav": "received"})
			vault := filepath.Join(t.TempDir(), "vault")
			res, err := Apply(Params{Dir: link, ArchivePath: archive, TargetID: id, Patterns: []string{"*.sav"}, VaultDir: vault, MaxSize: 1 << 20})
			if !errors.Is(err, ErrLinked) || res.Written || res.Vaulted != "" {
				t.Fatalf("Apply = %+v, %v; want ErrLinked", res, err)
			}
			if !linked(savefs.Host{}, link) {
				t.Error("the link was replaced")
			}
			if got := readAll(t, target); len(got) != 1 || got["file1.sav"] != "local, never sent" {
				t.Errorf("target = %v", got)
			}
			entries, err := os.ReadDir(filepath.Dir(link))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "Save" {
				t.Errorf("next to the link: %v", entries)
			}
			if _, err := os.Stat(vault); !os.IsNotExist(err) {
				t.Errorf("a vault was made: %v", err)
			}
		})
	}
}

// INV-1, INV-2, INV-3, follow-up review of story 3.4: a link inside a save
// folder is never followed. A write keeps it as a link to the same place
// and never writes its target; a Version that brings a file of its name is
// refused, the folder unchanged.
func TestApplyNeverWritesThroughALinkInside(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "old"})
	outside := filepath.Join(t.TempDir(), "secret.bin")
	if err := os.WriteFile(outside, []byte("not a save"), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(f.dir, "other.bin")
	symlinkOrSkip(t, outside, inside)
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	if res, err := Apply(f.params(t, archive, target, &base)); err != nil || !res.Written {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	check := func(when, save string) {
		t.Helper()
		if raw, err := os.ReadFile(outside); err != nil || string(raw) != "not a save" {
			t.Errorf("%s: the target of the inner link = %q, %v", when, raw, err)
		}
		if got, err := os.Readlink(inside); err != nil || got != outside {
			t.Errorf("%s: the inner link points to %q, %v", when, got, err)
		}
		if raw, err := os.ReadFile(filepath.Join(f.dir, "save.bin")); err != nil || string(raw) != save {
			t.Errorf("%s: save.bin = %q, %v", when, raw, err)
		}
	}
	check("after a write", "new")

	again := idOf(t, f.dir, all)
	archive, target = archiveOf(t, map[string]string{"save.bin": "newer", "other.bin": "through the link"})
	if res, err := Apply(f.params(t, archive, target, &again)); err == nil || res.Written {
		t.Fatalf("a Version over the inner link: %+v, %v", res, err)
	}
	check("after a refused write", "new")
	if l := f.siblings(t); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
}
