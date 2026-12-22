package fsx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// Review of story 10.1: on the file system, the files carried over keep
// their mode, a read-only one included, and nothing is left beside the
// folder.
func TestApplyKeepsTheModeOfCarriedFiles(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "old", "locked.txt": "mine", "run.sh": "tool"})
	modes := map[string]fs.FileMode{"locked.txt": 0o444, "run.sh": 0o750}
	for name, mode := range modes {
		if err := os.Chmod(filepath.Join(f.dir, name), mode); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(f.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		modes[name] = info.Mode() // Windows only keeps the read-only bit
	}
	patterns := []string{"*.bin"}
	base := idOf(t, f.dir, patterns)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	p := f.params(t, archive, target, &base)
	p.Patterns = patterns
	if res, err := Apply(p); err != nil || !res.Written {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	for name, want := range modes {
		info, err := os.Stat(filepath.Join(f.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != want {
			t.Errorf("%s has mode %v, want %v", name, info.Mode(), want)
		}
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}

// Review of story 10.1: under Windows, a save the emulator holds open stops
// the swap; the error of the system goes through the driver as it is, and
// the folder stays whole.
func TestApplyReportsAnOpenSave(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to rename a folder with an open file")
	}
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	held, err := os.Open(filepath.Join(f.dir, "save.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	const sharingViolation = syscall.Errno(32)
	res, err := Apply(f.params(t, archive, target, &base))
	if res.Written || (!errors.Is(err, fs.ErrPermission) && !errors.Is(err, sharingViolation)) {
		t.Fatalf("Apply = %+v, %v; want a refusal of the system", res, err)
	}
	if got := readAll(t, f.dir); len(got) != 1 || got["save.bin"] != "base" {
		t.Errorf("folder = %v", got)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}
