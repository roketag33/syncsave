package fsx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

var all = []string{"**"}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readAll returns every regular file under dir, by '/' path.
func readAll(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func idOf(t *testing.T, dir string, patterns []string) string {
	t.Helper()
	_, id, err := current(savefs.Host{}, dir, patterns)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// archiveOf writes the archive of the files and returns its path and id.
func archiveOf(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	src := t.TempDir()
	writeFiles(t, src, files)
	m, err := version.Build(src, all)
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "v.tar.zst")
	if err := WriteArchiveFile(path, src, m); err != nil {
		t.Fatal(err)
	}
	return path, id
}

type fixture struct {
	dir, vault string
}

// newFixture makes a save folder <root>/0400000000AB1000 holding files.
func newFixture(t *testing.T, files map[string]string) fixture {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "0400000000AB1000")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, files)
	return fixture{dir: dir, vault: filepath.Join(t.TempDir(), "vault", "lichii", "p", "0400000000AB1000")}
}

func (f fixture) params(t *testing.T, archive, target string, expect *string) Params {
	return Params{Dir: f.dir, ArchivePath: archive, TargetID: target, ExpectID: expect, Patterns: all, VaultDir: f.vault, MaxSize: 1 << 20}
}

func (f fixture) siblings(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(f.dir))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.Name() != filepath.Base(f.dir) {
			out = append(out, e.Name())
		}
	}
	return out
}

// E02-REQ-24, E02-REQ-25, INV-7: the local Version goes to the vault
// before the write; the folder then holds exactly the received Version; no
// sibling folder is left.
func TestApplyWritesAndVaults(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "old", "sub/meta.dat": "m"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new progress", "other.bin": "x"})

	res, err := Apply(f.params(t, archive, target, &base))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !res.Written || res.Vaulted == "" {
		t.Fatalf("result = %+v", res)
	}
	if got := idOf(t, f.dir, all); got != target {
		t.Errorf("folder holds %s, want %s", got, target)
	}
	if got := readAll(t, f.dir); len(got) != 2 || got["save.bin"] != "new progress" || got["other.bin"] != "x" {
		t.Errorf("folder = %v", got)
	}
	if filepath.Base(res.Vaulted) != strings.TrimPrefix(base, "sha256:")+".tar.zst" || filepath.Dir(res.Vaulted) != f.vault {
		t.Errorf("vaulted at %s", res.Vaulted)
	}
	vf, err := os.Open(res.Vaulted)
	if err != nil {
		t.Fatal(err)
	}
	defer vf.Close()
	if _, err := version.VerifyArchive(vf, base, 1<<20); err != nil {
		t.Errorf("vault archive: %v", err)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}

	// Writing the same Version again changes nothing.
	again, err := Apply(f.params(t, archive, target, &base))
	if err != nil || again.Written {
		t.Errorf("second Apply = %+v, %v", again, err)
	}
}

// E02-REQ-27: the files outside the scope of the folder stay as they are.
func TestApplyKeepsFilesOutsideTheScope(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "old", "notes.txt": "mine", "cache/c.tmp": "c", "prod.keys": "secret"})
	patterns := []string{"*.bin"}
	base := idOf(t, f.dir, patterns)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	p := f.params(t, archive, target, &base)
	p.Patterns = patterns
	if _, err := Apply(p); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := readAll(t, f.dir)
	want := map[string]string{"save.bin": "new", "notes.txt": "mine", "cache/c.tmp": "c", "prod.keys": "secret"}
	if len(got) != len(want) {
		t.Errorf("folder = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

// E02-REQ-24: a folder with no file in scope takes the Version without a
// vault entry.
func TestApplyIntoEmptyFolder(t *testing.T) {
	f := newFixture(t, nil)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	res, err := Apply(f.params(t, archive, target, nil))
	if err != nil || !res.Written || res.Vaulted != "" {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	if got := idOf(t, f.dir, all); got != target {
		t.Errorf("folder holds %s", got)
	}
}

// INV-3: a folder that no longer holds its base is never written.
func TestNoOverwriteLocalChange(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	writeFiles(t, f.dir, map[string]string{"save.bin": "unsent progress"})
	archive, target := archiveOf(t, map[string]string{"save.bin": "from eden"})
	for _, expect := range []*string{&base, nil} {
		if _, err := Apply(f.params(t, archive, target, expect)); !errors.Is(err, ErrLocalChanged) {
			t.Errorf("expect %v: err = %v, want ErrLocalChanged", expect, err)
		}
		if got := readAll(t, f.dir); len(got) != 1 || got["save.bin"] != "unsent progress" {
			t.Errorf("folder changed: %v", got)
		}
	}
	if _, err := os.Stat(f.vault); !os.IsNotExist(err) {
		t.Errorf("vault written: %v", err)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}

// INV-3, E02-REQ-24: a change between the decision and the swap stops the
// write; the folder keeps the change.
func TestNoOverwriteChangeDuringApply(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "from eden"})
	p := f.params(t, archive, target, &base)
	calls := 0
	p.IsRunning = func() (bool, error) {
		calls++
		if calls == 2 { // the second check, after the extraction
			writeFiles(t, f.dir, map[string]string{"save.bin": "played meanwhile"})
		}
		return false, nil
	}
	if _, err := Apply(p); !errors.Is(err, ErrLocalChanged) {
		t.Fatalf("err = %v, want ErrLocalChanged", err)
	}
	if calls != 2 {
		t.Errorf("emulator checked %d times, want 2", calls)
	}
	if got := readAll(t, f.dir); got["save.bin"] != "played meanwhile" {
		t.Errorf("folder = %v", got)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}

// E02-REQ-26: no write while the emulator runs, nor when the list of
// processes cannot be read.
func TestApplyEmulatorRunning(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "from eden"})
	for name, check := range map[string]func() (bool, error){
		"running":    func() (bool, error) { return true, nil },
		"unreadable": func() (bool, error) { return false, errors.New("access denied") },
	} {
		p := f.params(t, archive, target, &base)
		p.IsRunning = check
		if _, err := Apply(p); !errors.Is(err, ErrEmulatorRunning) {
			t.Errorf("%s: err = %v, want ErrEmulatorRunning", name, err)
		}
		if got := idOf(t, f.dir, all); got != base {
			t.Errorf("%s: folder written", name)
		}
	}
}

// E02-REQ-24: an archive that is not the Version it claims leaves the
// folder as it was.
func TestApplyVerifiesTheArchive(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	archive, _ := archiveOf(t, map[string]string{"save.bin": "from eden"})
	_, other := archiveOf(t, map[string]string{"save.bin": "something else"})
	if _, err := Apply(f.params(t, archive, other, &base)); !errors.Is(err, version.ErrMismatch) {
		t.Fatalf("err = %v, want ErrMismatch", err)
	}
	if got := idOf(t, f.dir, all); got != base {
		t.Error("folder written")
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}

// Apply never creates a save folder.
func TestApplyAbsentFolder(t *testing.T) {
	f := newFixture(t, nil)
	if err := os.Remove(f.dir); err != nil {
		t.Fatal(err)
	}
	archive, target := archiveOf(t, map[string]string{"save.bin": "x"})
	if _, err := Apply(f.params(t, archive, target, nil)); !errors.Is(err, ErrAbsent) {
		t.Errorf("err = %v, want ErrAbsent", err)
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Error("folder created")
	}
}

// E02-REQ-24: Recover puts back a folder moved aside by a swap that a crash
// interrupted, and removes the leftovers.
func TestApplyRecover(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	parent := filepath.Dir(f.dir)
	base := filepath.Base(f.dir)
	baseID := idOf(t, f.dir, all)

	// Crash between the two renames: the folder is aside, the new one is
	// beside it.
	old := filepath.Join(parent, oldPrefix+base+"-0011")
	if err := os.Rename(f.dir, old); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, filepath.Join(parent, newPrefix+base+"-0022"), map[string]string{"save.bin": "half"})
	// Another title's leftovers are not touched.
	otherOld := filepath.Join(parent, oldPrefix+"0400000000CD2000-0033")
	writeFiles(t, otherOld, map[string]string{"save.bin": "other"})

	if got, err := Leftovers(parent); err != nil || len(got) != 2 || got[0] != "0400000000AB1000" || got[1] != "0400000000CD2000" {
		t.Errorf("Leftovers = %v, %v", got, err)
	}
	rec, err := Recover(f.dir, all, "")
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if !rec.Restored || len(rec.Orphans) != 0 {
		t.Errorf("Recover = %+v, want restored", rec)
	}
	if got := readAll(t, f.dir); got["save.bin"] != "base" {
		t.Errorf("folder = %v", got)
	}
	if s := f.siblings(t); len(s) != 1 || s[0] != filepath.Base(otherOld) {
		t.Errorf("siblings = %v, want only %s", s, filepath.Base(otherOld))
	}

	// Crash after the swap: the folder holds the Version the swap brought,
	// so the old folder is in the vault and is removed.
	writeFiles(t, filepath.Join(parent, oldPrefix+base+"-0044"), map[string]string{"save.bin": "replaced"})
	if rec, err := Recover(f.dir, all, baseID); err != nil || rec.Restored || len(rec.Orphans) != 0 {
		t.Fatalf("Recover = %+v, %v", rec, err)
	}
	if got := readAll(t, f.dir); got["save.bin"] != "base" {
		t.Errorf("folder = %v", got)
	}
	if s := f.siblings(t); len(s) != 1 {
		t.Errorf("siblings = %v", s)
	}
}

// INV-3, INV-7: an old folder next to a folder that does not hold the
// Version of the swap (changed since, or a Version unknown to the caller)
// is never removed: it becomes an orphan, which detection ignores.
func TestRecoverKeepsAnOldFolderAsOrphan(t *testing.T) {
	for name, c := range map[string]struct {
		target func(t *testing.T, dir string) string
	}{
		"folder changed since the swap": {target: func(t *testing.T, _ string) string {
			_, id := archiveOf(t, map[string]string{"save.bin": "the version of the swap"})
			return id
		}},
		"unknown target": {target: func(*testing.T, string) string { return "" }},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, map[string]string{"save.bin": "played after the swap"})
			parent, base := filepath.Dir(f.dir), filepath.Base(f.dir)
			old := filepath.Join(parent, oldPrefix+base+"-00ff")
			writeFiles(t, old, map[string]string{"save.bin": "before the swap", "notes.txt": "mine"})

			rec, err := Recover(f.dir, all, c.target(t, f.dir))
			if err != nil {
				t.Fatalf("Recover: %v", err)
			}
			if rec.Restored || len(rec.Orphans) != 1 || !strings.HasPrefix(rec.Orphans[0], orphanPrefix+base+"-") {
				t.Fatalf("Recover = %+v, want one orphan", rec)
			}
			if got := readAll(t, filepath.Join(parent, rec.Orphans[0])); got["save.bin"] != "before the swap" || got["notes.txt"] != "mine" {
				t.Errorf("orphan = %v", got)
			}
			if got := readAll(t, f.dir); len(got) != 1 || got["save.bin"] != "played after the swap" {
				t.Errorf("folder = %v", got)
			}
			if s := f.siblings(t); len(s) != 1 || s[0] != rec.Orphans[0] {
				t.Errorf("siblings = %v", s)
			}
			// An orphan is not a leftover: the next Recover leaves it alone.
			if got, err := Leftovers(parent); err != nil || len(got) != 0 {
				t.Errorf("Leftovers = %v, %v", got, err)
			}
			if rec, err := Recover(f.dir, all, ""); err != nil || len(rec.Orphans) != 0 || len(f.siblings(t)) != 1 {
				t.Errorf("second Recover = %+v, %v; siblings %v", rec, err, f.siblings(t))
			}
		})
	}
}

// Only one swap runs at a time; should two old folders exist next to an
// absent folder, one is put back and the other is kept as an orphan.
func TestRecoverTwoOldFolders(t *testing.T) {
	f := newFixture(t, nil)
	parent, base := filepath.Dir(f.dir), filepath.Base(f.dir)
	if err := os.Remove(f.dir); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, filepath.Join(parent, oldPrefix+base+"-01"), map[string]string{"save.bin": "one"})
	writeFiles(t, filepath.Join(parent, oldPrefix+base+"-02"), map[string]string{"save.bin": "two"})
	rec, err := Recover(f.dir, all, "")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Restored || len(rec.Orphans) != 1 {
		t.Fatalf("Recover = %+v", rec)
	}
	kept := readAll(t, filepath.Join(parent, rec.Orphans[0]))["save.bin"]
	restored := readAll(t, f.dir)["save.bin"]
	if !(kept == "one" && restored == "two" || kept == "two" && restored == "one") {
		t.Errorf("restored %q, kept %q", restored, kept)
	}
}

// INV-3: a write that lands between the last check and the rename that
// moves the folder aside is seen in the folder moved aside: the folder is
// put back with the change, nothing is written.
func TestNoOverwriteChangeBeforeMoveAside(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "base"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "from eden"})
	testHookBeforeMoveAside = func() {
		writeFiles(t, f.dir, map[string]string{"save.bin": "written by the emulator at the last moment"})
	}
	t.Cleanup(func() { testHookBeforeMoveAside = nil })
	if _, err := Apply(f.params(t, archive, target, &base)); !errors.Is(err, ErrLocalChanged) {
		t.Fatalf("err = %v, want ErrLocalChanged", err)
	}
	if got := readAll(t, f.dir); len(got) != 1 || got["save.bin"] != "written by the emulator at the last moment" {
		t.Errorf("folder = %v", got)
	}
	if s := f.siblings(t); len(s) != 0 {
		t.Errorf("siblings left: %v", s)
	}
}
