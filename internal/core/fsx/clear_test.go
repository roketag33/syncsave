package fsx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/version"
)

// checkVaulted verifies that the archive at path holds the Version id.
func checkVaulted(t *testing.T, path, id string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := version.VerifyArchive(f, id, 1<<20); err != nil {
		t.Errorf("vault archive: %v", err)
	}
}

// AD-25, INV-7: a cleared save is in the vault and nowhere else; what lies
// beside it stays; clearing again does nothing.
func TestClearFile(t *testing.T) {
	f := newFileFixture(t, "progress")
	base := f.id(t)
	before := readAll(t, f.dir)
	res, err := ClearFile(f.params("", "", &base))
	if err != nil || !res.Written {
		t.Fatalf("ClearFile = %+v, %v", res, err)
	}
	checkVaulted(t, res.Vaulted, base)
	after := readAll(t, f.dir)
	if _, ok := after[saveName]; ok || len(after) != len(before)-1 {
		t.Errorf("folder = %v", after)
	}
	if l := leftovers(t, f.dir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
	if res, err := ClearFile(f.params("", "", nil)); err != nil || res.Written {
		t.Errorf("second ClearFile = %+v, %v", res, err)
	}
}

// INV-3: a content that is not the base, a running emulator, and a change
// between the check and the move all leave the save in place.
func TestClearFileNeverLosesAProgress(t *testing.T) {
	f := newFileFixture(t, "unsent")
	base := f.id(t)
	other := "sha256:" + strings.Repeat("0", 64)
	for name, expect := range map[string]*string{"other base": &other, "no base": nil} {
		if _, err := ClearFile(f.params("", "", expect)); !errors.Is(err, ErrLocalChanged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := f.params("", "", &base)
	p.IsRunning = func() (bool, error) { return true, nil }
	if _, err := ClearFile(p); !errors.Is(err, ErrEmulatorRunning) {
		t.Errorf("running: %v", err)
	}
	if got := readFile(t, filepath.Join(f.dir, saveName)); got != "unsent" {
		t.Fatalf("save file = %q", got)
	}
	testHookBeforeMoveAside = func() {
		if err := os.WriteFile(filepath.Join(f.dir, saveName), []byte("saved meanwhile"), 0o644); err != nil {
			t.Error(err)
		}
	}
	defer func() { testHookBeforeMoveAside = nil }()
	if _, err := ClearFile(f.params("", "", &base)); !errors.Is(err, ErrLocalChanged) {
		t.Errorf("changed meanwhile: %v", err)
	}
	if got := readFile(t, filepath.Join(f.dir, saveName)); got != "saved meanwhile" {
		t.Errorf("save file = %q", got)
	}
	if l := leftovers(t, f.dir); len(l) != 0 {
		t.Errorf("siblings left: %v", l)
	}
}

// A crash between the move and the removal: the save comes back.
func TestClearFileInterrupted(t *testing.T) {
	f := newFileFixture(t, "progress")
	old := filepath.Join(f.dir, oldPrefix+saveName+"-0123456789abcdef")
	if err := os.Rename(filepath.Join(f.dir, saveName), old); err != nil {
		t.Fatal(err)
	}
	rec, err := RecoverFile(f.dir, saveName, "save.srm", "")
	if err != nil || !rec.Restored {
		t.Fatalf("RecoverFile = %+v, %v", rec, err)
	}
	if got := readFile(t, filepath.Join(f.dir, saveName)); got != "progress" {
		t.Errorf("save file = %q", got)
	}
}

// A cleared folder stays, with what is out of scope.
func TestClearFolder(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "progress", "deep/more.bin": "more"})
	base := idOf(t, f.dir, all)
	p := f.params(t, "", "", &base)
	p.IsRunning = func() (bool, error) { return true, nil }
	if _, err := Clear(p); !errors.Is(err, ErrEmulatorRunning) {
		t.Errorf("running: %v", err)
	}
	if _, err := Clear(f.params(t, "", "", nil)); !errors.Is(err, ErrLocalChanged) {
		t.Errorf("no base: %v", err)
	}
	res, err := Clear(f.params(t, "", "", &base))
	if err != nil || !res.Written {
		t.Fatalf("Clear = %+v, %v", res, err)
	}
	checkVaulted(t, res.Vaulted, base)
	if info, err := os.Stat(f.dir); err != nil || !info.IsDir() {
		t.Fatalf("the folder left: %v", err)
	}
	if all := readAll(t, f.dir); len(all) != 0 {
		t.Errorf("folder = %v", all)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
	if res, err := Clear(f.params(t, "", "", nil)); err != nil || res.Written {
		t.Errorf("second Clear = %+v, %v", res, err)
	}
	if err := os.RemoveAll(f.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Clear(f.params(t, "", "", nil)); !errors.Is(err, ErrAbsent) {
		t.Errorf("absent folder: %v", err)
	}
	if _, err := os.Stat(f.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder was created: %v", err)
	}
}

// Apply never empties a save: without a version it refuses.
func TestApplyNeedsAVersion(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "progress"})
	base := idOf(t, f.dir, all)
	if _, err := Apply(f.params(t, "", "", &base)); err == nil {
		t.Error("Apply without an archive")
	}
	if all := readAll(t, f.dir); all["save.bin"] != "progress" {
		t.Errorf("folder = %v", all)
	}
}
