package fsx

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/core/version"
)

// firstWrite is the first write of a save, on the file system of a test.
type firstWrite struct {
	home, path string
	// before and after are the files of home around the write.
	before, after map[string]string
	apply         func(m *memFS, running func() (bool, error)) (Result, error)
	recover       func(m *memFS) (Recovered, error)
}

func firstWrites(t *testing.T) map[string]*firstWrite {
	t.Helper()
	slash := string(filepath.Separator)
	const title = "0400000000AB1000"
	files := map[string]string{"save.bin": "progress", "data/deep/a.dat": "a"}
	archive, target := archiveOf(t, files)
	neighbour := map[string]string{"0400000000AB2000/save.bin": "another game"}
	folder := &firstWrite{home: slash + "saves", before: neighbour, after: under(title, files)}
	maps.Copy(folder.after, neighbour)
	folder.path = filepath.Join(folder.home, title)
	folder.apply = func(m *memFS, running func() (bool, error)) (Result, error) {
		return ApplyFirst(Params{FS: m, Dir: folder.path, ArchivePath: archive, TargetID: target, Patterns: all, MaxSize: 1 << 20, IsRunning: running})
	}
	folder.recover = func(m *memFS) (Recovered, error) { return RecoverOn(m, folder.path, all, target) }

	// The folder of the title is not there either (Nintendo 3DS).
	deep := &firstWrite{home: folder.home, before: neighbour, after: under(title+"/data", files)}
	maps.Copy(deep.after, neighbour)
	deep.path = filepath.Join(deep.home, title, "data")
	deep.apply = func(m *memFS, running func() (bool, error)) (Result, error) {
		return ApplyFirst(Params{FS: m, Dir: deep.path, ArchivePath: archive, TargetID: target, Patterns: all, MaxSize: 1 << 20, IsRunning: running})
	}
	deep.recover = func(m *memFS) (Recovered, error) { return RecoverOn(m, deep.path, all, target) }

	fileArchive, fileTarget := fileArchive(t, "progress")
	other := map[string]string{"Other Game (Europe).srm": "other progress"}
	file := &firstWrite{home: slash + "srm", before: other, after: map[string]string{"Snes9x/" + saveName: "progress"}}
	maps.Copy(file.after, other)
	dir := filepath.Join(file.home, "Snes9x")
	file.path = filepath.Join(dir, saveName)
	file.apply = func(m *memFS, running func() (bool, error)) (Result, error) {
		return ApplyFirstFile(FileParams{FS: m, Dir: dir, File: saveName, Name: version.FileName, ArchivePath: fileArchive,
			TargetID: fileTarget, MaxSize: 1 << 20, IsRunning: running})
	}
	file.recover = func(m *memFS) (Recovered, error) {
		return RecoverFileOn(m, dir, saveName, version.FileName, fileTarget)
	}
	return map[string]*firstWrite{"folder": folder, "deep": deep, "file": file}
}

func (w *firstWrite) device(t *testing.T) *memFS {
	t.Helper()
	m := newMemFS()
	if err := m.put(w.home, w.before); err != nil {
		t.Fatal(err)
	}
	onMem(t, m)
	return m
}

// AD-07: the power is cut before each operation of a first write. The save is
// then absent or whole, never in part, its neighbours stay, a write that was
// reported is not lost, and the next write ends the work and leaves nothing
// beside the save.
func TestFirstWritePowerCut(t *testing.T) {
	for name, w := range firstWrites(t) {
		t.Run(name, func(t *testing.T) {
			full := w.device(t)
			if res, err := w.apply(full, nil); err != nil || !res.Written || !maps.Equal(full.files(w.home), w.after) {
				t.Fatalf("write = %+v, %v: %q", res, err, full.files(w.home))
			}
			for n := 1; n <= len(full.log)+1; n++ {
				m := w.device(t)
				m.cutAt = n
				res, err := w.apply(m, nil)
				reported := err == nil && res.Written
				for how, pick := range picks() {
					where := fmt.Sprintf("cut before operation %d of %d, unflushed %s", n, len(full.log), how)
					again := m.afterCut(pick)
					stateFS = again
					if again.node(w.path) == nil && reported {
						t.Fatalf("%s: the write was reported and is lost", where)
					}
					if rec, err := w.recover(again); err != nil || rec.Restored || len(rec.Orphans) != 0 {
						t.Fatalf("%s: Recover = %+v, %v", where, rec, err)
					}
					if again.node(w.path) == nil {
						if !maps.Equal(again.files(w.home), w.before) {
							t.Fatalf("%s: a part of the save is left: %q", where, again.files(w.home))
						}
						if res, err := w.apply(again, nil); err != nil || !res.Written {
							t.Fatalf("%s: the next write = %+v, %v", where, res, err)
						}
					}
					if !maps.Equal(again.files(w.home), w.after) {
						t.Fatalf("%s: the device holds %q", where, again.files(w.home))
					}
				}
			}
		})
	}
}

// INV-3: a save that appears while the first write is prepared stays as it is,
// and an emulator that starts meanwhile stops the write; nothing is left.
func TestNoOverwriteFirstWrite(t *testing.T) {
	for name, w := range firstWrites(t) {
		t.Run(name+", created meanwhile", func(t *testing.T) {
			m := w.device(t)
			mine := func() {
				if m.node(w.path) != nil {
					t.Fatal("the save is there already")
				}
				content := map[string]string{filepath.Base(w.path): "a game started here"}
				if name == "folder" {
					content = map[string]string{filepath.Base(w.path) + "/save.bin": "a game started here"}
				}
				if err := m.put(filepath.Dir(w.path), content); err != nil {
					t.Fatal(err)
				}
			}
			testHookBeforeFirst, testHookBeforeRenameNew = mine, mine
			defer func() { testHookBeforeFirst, testHookBeforeRenameNew = nil, nil }()
			res, err := w.apply(m, nil)
			if !errors.Is(err, ErrLocalChanged) || res.Written {
				t.Fatalf("write = %+v, %v, want ErrLocalChanged", res, err)
			}
			got := m.files(w.home)
			if len(got) != len(w.before)+1 {
				t.Errorf("files %q", got)
			}
			for p, content := range got {
				if _, neighbour := w.before[p]; !neighbour && content != "a game started here" {
					t.Errorf("%s holds %q", p, content)
				}
			}
			// The same when the save is there from the start.
			testHookBeforeFirst, testHookBeforeRenameNew = nil, nil
			if res, err := w.apply(m, nil); !errors.Is(err, ErrLocalChanged) || res.Written || !maps.Equal(m.files(w.home), got) {
				t.Errorf("second write = %+v, %v", res, err)
			}
		})
		for at := 1; at <= 2; at++ {
			t.Run(fmt.Sprintf("%s, emulator seen at check %d", name, at), func(t *testing.T) {
				m := w.device(t)
				calls := 0
				res, err := w.apply(m, func() (bool, error) { calls++; return calls >= at, nil })
				if !errors.Is(err, ErrEmulatorRunning) || res.Written || !maps.Equal(m.files(w.home), w.before) {
					t.Errorf("write = %+v, %v: %q", res, err, m.files(w.home))
				}
				if len(m.node(w.home).kids) != len(newChildren(w.before)) {
					t.Errorf("something is left: %v", m.node(w.home).kids)
				}
			})
		}
	}
}

// newChildren are the first segments of the paths of files.
func newChildren(files map[string]string) map[string]bool {
	out := map[string]bool{}
	for p := range files {
		for filepath.Dir(p) != "." {
			p = filepath.Dir(p)
		}
		out[p] = true
	}
	return out
}

// An empty folder is not absent, only the folder right above is created, and a
// Version with a file out of the scope of the Adapter is not written.
func TestFirstWriteRefusals(t *testing.T) {
	archive, target := archiveOf(t, map[string]string{"save.bin": "progress"})
	parent := t.TempDir()
	p := Params{Dir: filepath.Join(parent, "game"), ArchivePath: archive, TargetID: target, Patterns: all, MaxSize: 1 << 20}
	scoped := p
	scoped.Patterns = []string{"*.sav"}
	if _, err := ApplyFirst(scoped); !errors.Is(err, ErrNotWritten) {
		t.Errorf("out of scope: %v", err)
	}
	far := p
	far.Dir = filepath.Join(parent, "absent", "title", "game")
	if _, err := ApplyFirst(far); !errors.Is(err, ErrAbsent) {
		t.Errorf("no folder two levels above: %v", err)
	}
	// The folder made for a write that did not happen goes away.
	wrong := scoped
	wrong.Dir = filepath.Join(parent, "title", "game")
	if _, err := ApplyFirst(wrong); !errors.Is(err, ErrNotWritten) {
		t.Errorf("out of scope, in a new title: %v", err)
	}
	if err := os.Mkdir(p.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyFirst(p); !errors.Is(err, ErrLocalChanged) {
		t.Errorf("empty folder: %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 1 {
		t.Errorf("entries %v, %v", entries, err)
	}
}
