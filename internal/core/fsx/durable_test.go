package fsx

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// powerSave is a save on a memFS, whose vault is there too.
type powerSave struct {
	home  string // folder that holds the save and what a write leaves
	path  string // the save, a folder or a file
	state string // holds the vault
	// before and after are the files of home around the write.
	before, after map[string]string
	base, target  string
	apply         func(m *memFS) (Result, error)
	recover       func(m *memFS) (Recovered, error)
	vaulted       string
}

func under(prefix string, files map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range files {
		out[prefix+"/"+k] = v
	}
	return out
}

// onMem makes m the state folder of the package during the test.
func onMem(t *testing.T, m *memFS) {
	t.Helper()
	stateFS = m
	t.Cleanup(func() { stateFS = savefs.Host{} })
}

// powerSaves returns a save folder and a save of one file.
func powerSaves(t *testing.T) map[string]*powerSave {
	t.Helper()
	const title = "0400000000AB1000"
	slash := string(filepath.Separator)
	patterns := []string{"*.bin", "data/**"}
	outside := map[string]string{"notes.txt": "a note of the player", "cache/c.tmp": "cache"}
	oldFiles := map[string]string{"save.bin": strings.Repeat("old ", 50), "data/a.dat": "a", "data/deep/x.dat": "x"}
	newFiles := map[string]string{"save.bin": strings.Repeat("new ", 60), "data/b.dat": "b"}

	src := t.TempDir()
	writeFiles(t, src, oldFiles)
	folder := &powerSave{home: slash + "saves", state: slash + "state", base: idOf(t, src, all)}
	folder.path = filepath.Join(folder.home, title)
	archive, target := archiveOf(t, newFiles)
	folder.target = target
	maps.Copy(oldFiles, outside)
	maps.Copy(newFiles, outside)
	folder.before, folder.after = under(title, oldFiles), under(title, newFiles)
	vaultDir := filepath.Join(folder.state, "vault", "eden", "p", title)
	base := folder.base
	folder.apply = func(m *memFS) (Result, error) {
		return Apply(Params{FS: m, Dir: folder.path, ArchivePath: archive, TargetID: target, ExpectID: &base,
			Patterns: patterns, VaultDir: vaultDir, MaxSize: 1 << 20})
	}
	folder.recover = func(m *memFS) (Recovered, error) { return RecoverOn(m, folder.path, patterns, target) }

	neighbours := map[string]string{"Other Game (Europe).srm": "other progress"}
	file := &powerSave{home: slash + "srm", state: slash + "state"}
	file.path = filepath.Join(file.home, saveName)
	fileArchiveNew, fileTarget := fileArchive(t, "new progress")
	_, file.base = fileArchive(t, "old progress")
	file.target = fileTarget
	file.before, file.after = maps.Clone(neighbours), maps.Clone(neighbours)
	file.before[saveName], file.after[saveName] = "old progress", "new progress"
	fileVault := filepath.Join(file.state, "vault", "retroarch", "p", "x")
	fileBase := file.base
	file.apply = func(m *memFS) (Result, error) {
		return ApplyFile(FileParams{FS: m, Dir: file.home, File: saveName, Name: version.FileName, ArchivePath: fileArchiveNew,
			TargetID: fileTarget, ExpectID: &fileBase, VaultDir: fileVault, MaxSize: 1 << 20})
	}
	file.recover = func(m *memFS) (Recovered, error) {
		return RecoverFileOn(m, file.home, saveName, version.FileName, fileTarget)
	}
	for _, s := range []*powerSave{folder, file} {
		dir := vaultDir
		if s == file {
			dir = fileVault
		}
		s.vaulted = filepath.Join(dir, strings.TrimPrefix(s.base, "sha256:")+".tar.zst")
	}
	return map[string]*powerSave{"folder": folder, "file": file}
}

// device returns a file system that holds the old save, all of it on the
// disk.
func (s *powerSave) device(t *testing.T, foreign bool) *memFS {
	t.Helper()
	m := newMemFS()
	m.foreign = foreign
	if err := m.MkdirAll(s.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.put(s.home, s.before); err != nil {
		t.Fatal(err)
	}
	onMem(t, m)
	return m
}

// eachPowerSave runs f for each kind of save, on the file system and through
// a driver that is not Native.
func eachPowerSave(t *testing.T, f func(t *testing.T, s *powerSave, foreign bool)) {
	for name, s := range powerSaves(t) {
		for _, foreign := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, native %v", name, !foreign), func(t *testing.T) { f(t, s, foreign) })
		}
	}
}

// whole returns which version home holds, alone and whole.
func (s *powerSave) whole(m *memFS) (string, error) {
	got := m.files(s.home)
	switch {
	case maps.Equal(got, s.before):
		return "old", nil
	case maps.Equal(got, s.after):
		return "new", nil
	}
	return "", fmt.Errorf("neither version is whole: %q", got)
}

// INV-3, INV-7: the order written at the top of fsx.go, seen on the disk at
// each rename and removal.
func TestNoOverwriteFlushOrder(t *testing.T) {
	eachPowerSave(t, func(t *testing.T, s *powerSave, foreign bool) {
		m := s.device(t, foreign)
		var aside, placed, removed int
		m.before = func(o memOp) {
			parentFlushed := m.node(s.home).flushed(false)
			switch {
			case o.op == "rename" && o.name == s.path:
				aside++
				if m.node(s.vaulted) == nil || !m.node(s.state).flushed(true) {
					t.Errorf("the save is moved aside before the vault is on the disk")
				}
				if !m.node(s.home).flushed(true) {
					t.Errorf("the save is moved aside before the new sibling is on the disk")
				}
			case o.op == "rename" && o.to == s.path:
				placed++
				if aside != 1 || !parentFlushed {
					t.Errorf("the new content is put in place before the first rename is on the disk")
				}
			case o.op == "remove" && strings.Contains(o.name, oldPrefix):
				removed++
				if placed != 1 || !parentFlushed {
					t.Errorf("the old content is removed before the new one is on the disk in place")
				}
			}
		}
		if res, err := s.apply(m); err != nil || !res.Written {
			t.Fatalf("write = %+v, %v", res, err)
		}
		if aside != 1 || placed != 1 || removed == 0 {
			t.Errorf("%d moves aside, %d in place, %d removals", aside, placed, removed)
		}
		if what, err := s.whole(m); what != "new" {
			t.Errorf("the device holds %q, %v", what, err)
		}
		if t.Failed() {
			for i, o := range m.log {
				t.Logf("%d %s %s %s", i+1, o.op, o.name, o.to)
			}
		}
	})
}

// picks are the ways a power cut treats what was not flushed: all lost, all
// kept, then random mixes.
func picks() map[string]func(int) int {
	out := map[string]func(int) int{
		"lost": func(int) int { return 0 },
		"kept": func(n int) int { return n - 1 },
	}
	for seed := range uint64(8) {
		rng := rand.New(rand.NewPCG(seed, 11))
		out[fmt.Sprintf("seed %d", seed)] = rng.IntN
	}
	return out
}

// INV-3, INV-7: the power is cut before each operation of a write, then
// before each operation of the Recover that follows. One of the two versions
// is always found whole, and the old one is in the vault with the new one. A
// write that was reported is never lost.
func TestNoOverwritePowerCut(t *testing.T) {
	eachPowerSave(t, func(t *testing.T, s *powerSave, foreign bool) {
		full := s.device(t, foreign)
		if _, err := s.apply(full); err != nil {
			t.Fatal(err)
		}
		total := len(full.log)
		held := map[string]int{}
		for n := 1; n <= total+1; n++ {
			m := s.device(t, foreign)
			m.cutAt = n
			res, err := s.apply(m)
			reported := err == nil && res.Written
			if n > total && !reported {
				t.Fatalf("write = %+v, %v", res, err)
			}
			for how, pick := range picks() {
				where := fmt.Sprintf("cut before operation %d of %d, unflushed %s", n, total, how)
				found := m.afterCut(pick)
				again := found.afterCut(pick) // a copy: found is flushed
				stateFS = again
				rec, rerr := s.recover(again)
				if rerr != nil || len(rec.Orphans) != 0 {
					t.Fatalf("%s: Recover = %+v, %v", where, rec, rerr)
				}
				what, werr := s.whole(again)
				if werr != nil {
					t.Fatalf("%s: %v", where, werr)
				}
				held[what]++
				if reported && what != "new" {
					t.Fatalf("%s: the write was reported and is lost", where)
				}
				if what == "new" && !wholeArchive(s.vaulted, s.base) {
					t.Fatalf("%s: the old version is not in the vault", where)
				}

				for k := 1; k <= len(again.log); k++ {
					twice := found.afterCut(pick)
					twice.cutAt = k
					_, _ = s.recover(twice)
					twice = twice.afterCut(pick)
					if _, err := s.recover(twice); err != nil {
						t.Fatalf("%s, Recover cut before %d: %v", where, k, err)
					}
					if _, err := s.whole(twice); err != nil {
						t.Fatalf("%s, Recover cut before %d: %v", where, k, err)
					}
				}
			}
		}
		if held["old"] == 0 || held["new"] == 0 {
			t.Errorf("versions held: %v", held)
		}
		t.Logf("%d operations, versions held after a cut: %v", total, held)
	})
}

// A file system that does not flush folders is written as before.
func TestApplyWhereFoldersAreNotFlushed(t *testing.T) {
	for _, refusal := range []error{syscall.EINVAL, syscall.ENOTSUP, syscall.EPERM, syscall.EACCES, syscall.ENOSYS} {
		eachPowerSave(t, func(t *testing.T, s *powerSave, foreign bool) {
			m := s.device(t, foreign)
			m.syncDirErr = func(int) error { return refusal }
			if res, err := s.apply(m); err != nil || !res.Written {
				t.Fatalf("%v: write = %+v, %v", refusal, res, err)
			}
			if what, err := s.whole(m); what != "new" {
				t.Errorf("%v: the device holds %q, %v", refusal, what, err)
			}
		})
	}
}

// INV-3: a disk that fails to flush a folder stops the write with the old
// save in place; after the last rename both contents stay, the write is not
// reported, and Recover ends it.
func TestNoOverwriteFailingDisk(t *testing.T) {
	eachPowerSave(t, func(t *testing.T, s *powerSave, foreign bool) {
		full := s.device(t, foreign)
		if _, err := s.apply(full); err != nil {
			t.Fatal(err)
		}
		for _, failure := range []error{syscall.EIO, syscall.ENOSPC} {
			for at := 1; at <= full.syncDirs; at++ {
				m := s.device(t, foreign)
				m.syncDirErr = func(n int) error {
					if n == at {
						return failure
					}
					return nil
				}
				res, err := s.apply(m)
				if !errors.Is(err, failure) {
					t.Fatalf("flush %d of %d: err = %v, want %v", at, full.syncDirs, err, failure)
				}
				if errors.Is(err, ErrNotDurable) != res.Written || at == full.syncDirs && !res.Written {
					t.Fatalf("flush %d of %d: write = %+v, %v", at, full.syncDirs, res, err)
				}
				want := "old"
				if res.Written {
					want = "new"
					// The disk still fails: Recover removes nothing.
					n := len(m.files(s.home))
					m.syncDirErr = func(int) error { return failure }
					if _, err := s.recover(m); !errors.Is(err, failure) || len(m.files(s.home)) != n {
						t.Fatalf("Recover on a failing disk: %v, %q", err, m.files(s.home))
					}
					m.syncDirErr = nil
					if rec, err := s.recover(m); err != nil || len(rec.Orphans) != 0 {
						t.Fatalf("Recover = %+v, %v", rec, err)
					}
				}
				if what, err := s.whole(m); what != want {
					t.Fatalf("flush %d of %d: the device holds %q, want %q (%v)", at, full.syncDirs, what, want, err)
				}
			}
		}
	})
}

// The cost of a write: one flush per file, as before, and one per folder of
// the new sibling, plus a fixed number for the vault and the renames.
func TestApplyFlushCount(t *testing.T) {
	files := func(mark string) map[string]string {
		out := map[string]string{}
		for i := range 200 {
			out[fmt.Sprintf("d%d/f%03d.dat", i%10, i)] = fmt.Sprint(mark, i)
		}
		return out
	}
	slash := string(filepath.Separator)
	src := t.TempDir()
	writeFiles(t, src, files("old"))
	base := idOf(t, src, all)
	archive, target := archiveOf(t, files("new"))
	m := newMemFS()
	dir, state := filepath.Join(slash+"saves", "T"), filepath.Join(slash+"state", "vault", "a", "p", "T")
	if err := m.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.put(dir, files("old")); err != nil {
		t.Fatal(err)
	}
	onMem(t, m)
	if res, err := Apply(Params{FS: m, Dir: dir, ArchivePath: archive, TargetID: target, ExpectID: &base, Patterns: all,
		VaultDir: state, MaxSize: 1 << 20}); err != nil || !res.Written {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	// 200 files and the archive of the vault; the folder of the vault, the
	// new folder and its 10 folders, and 3 times the folder of the save.
	if f, d := m.count("sync"), m.count("syncdir"); f != 201 || d != 15 {
		t.Errorf("%d flushes of files and %d of folders, want 201 and 15", f, d)
	}
}

// INV-7: an archive of the vault damaged by a power cut is written again
// before the save it should hold is replaced.
func TestApplyReplacesADamagedVaultArchive(t *testing.T) {
	f := newFixture(t, map[string]string{"save.bin": "old"})
	base := idOf(t, f.dir, all)
	archive, target := archiveOf(t, map[string]string{"save.bin": "new"})
	name := strings.TrimPrefix(base, "sha256:") + ".tar.zst"
	writeFiles(t, f.vault, map[string]string{name: ""})
	res, err := Apply(f.params(t, archive, target, &base))
	if err != nil || !res.Written {
		t.Fatalf("Apply = %+v, %v", res, err)
	}
	if !wholeArchive(filepath.Join(f.vault, name), base) {
		t.Error("the vault does not hold the old version")
	}
}

// A memory card may lose the entry of the old folder in a power cut (a rename
// is two writes on FAT): the new folder then holds the only copy of the files
// outside the scope.
func TestRecoverWithoutTheOldFolder(t *testing.T) {
	for name, c := range map[string]struct {
		save     string
		restored bool
	}{
		"whole":   {"new", true},
		"damaged": {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, nil)
			if err := os.Remove(f.dir); err != nil {
				t.Fatal(err)
			}
			_, target := archiveOf(t, map[string]string{"save.bin": "new"})
			held := map[string]string{"save.bin": c.save, "notes.txt": "mine"}
			writeFiles(t, filepath.Join(filepath.Dir(f.dir), newPrefix+filepath.Base(f.dir)+"-0a"), held)
			rec, err := Recover(f.dir, []string{"*.bin"}, target)
			if err != nil || rec.Restored != c.restored {
				t.Fatalf("Recover = %+v, %v", rec, err)
			}
			at := f.dir
			if !c.restored {
				if len(rec.Orphans) != 1 {
					t.Fatalf("Recover = %+v, want one orphan", rec)
				}
				at = filepath.Join(filepath.Dir(f.dir), rec.Orphans[0])
			}
			if got := readAll(t, at); !maps.Equal(got, held) {
				t.Errorf("the folder holds %q, want %q", got, held)
			}
			if s := f.siblings(t); len(s) != len(rec.Orphans) {
				t.Errorf("siblings = %v", s)
			}
		})
	}
}
