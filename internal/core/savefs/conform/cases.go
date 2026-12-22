package conform

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// Case is one check of the suite.
type Case struct {
	Name string
	Run  func(*Target) error
}

// Cases returns the checks, each in a folder of its own.
func Cases() []Case {
	cases := []Case{
		{"driver contract", contract},
		{"same version id, folder", sameFolderID},
		{"same version id, file", sameFileID},
		{"denied files stay closed", deniedClosed},
		{"denied file inside the folder", deniedInside},
	}
	for _, kind := range []string{KindFolder, KindFile} {
		cases = append(cases,
			Case{"write, " + kind, func(t *Target) error { return write(t, kind) }},
			Case{"stale base, " + kind, func(t *Target) error { return staleBase(t, kind) }},
			Case{"change before the swap, " + kind, func(t *Target) error { return changeBeforeSwap(t, kind) }},
			Case{"one failure anywhere, " + kind, func(t *Target) error { return cutAnywhere(t, kind, false) }},
		)
	}
	return append(cases, Case{"file created before the rename", createdBeforeRename})
}

// contract checks what the Core relies on: exact names, nothing replaced,
// an absence established.
func contract(t *Target) error {
	dir := filepath.Join(t.Root, "contract")
	if err := t.FS.RemoveAll(dir); err != nil {
		return err
	}
	if err := putTree(t.FS, dir, tree{"a.srm": "a", "b.srm": "b", "sub/c.srm": "c"}); err != nil {
		return err
	}
	at := func(name string) string { return filepath.Join(dir, name) }
	var bad []error
	if f, err := t.FS.Create(at("a.srm"), 0o644); err == nil {
		_ = f.Close()
		bad = append(bad, errors.New("Create took a name in use"))
	}
	if err := t.FS.Mkdir(at("sub"), 0o755); err == nil {
		bad = append(bad, errors.New("Mkdir took a name in use"))
	}
	if !t.FS.Native() {
		if err := t.FS.Rename(at("a.srm"), at("b.srm")); err == nil {
			bad = append(bad, errors.New("Rename took the name of a file"))
		}
		if err := t.FS.Rename(at("a.srm"), at("sub")); err == nil {
			bad = append(bad, errors.New("Rename took the name of a folder"))
		}
	}
	for _, name := range []string{"absent.srm", "absent/deeper.srm"} {
		if _, err := t.FS.Lstat(at(name)); !errors.Is(err, fs.ErrNotExist) {
			bad = append(bad, fmt.Errorf("Lstat of %s: %v", name, err))
		}
	}
	if _, err := t.FS.ReadDir(at("absent")); !errors.Is(err, fs.ErrNotExist) {
		bad = append(bad, fmt.Errorf("ReadDir of an absent folder: %v", err))
	}
	if err := t.FS.RemoveAll(at("absent")); err != nil {
		bad = append(bad, fmt.Errorf("RemoveAll of an absent name: %w", err))
	}
	got, err := readTree(t.FS, dir)
	if err != nil {
		return err
	}
	if want := (tree{"a.srm": "a", "b.srm": "b", "sub/c.srm": "c"}); !got.equal(want) {
		bad = append(bad, fmt.Errorf("the folder holds %v, want %v", got, want))
	}
	if err := t.FS.Rename(at("sub"), at("renamed")); err != nil {
		bad = append(bad, fmt.Errorf("rename a folder that is not empty: %w", err))
	} else if got, err := readTree(t.FS, at("renamed")); err != nil || got["c.srm"] != "c" {
		bad = append(bad, fmt.Errorf("the renamed folder holds %v (%v)", got, err))
	}
	return errors.Join(bad...)
}

// sameFolderID: one tree has one id on the file system and on the driver.
func sameFolderID(t *Target) error {
	files := tree{"save.bin": "progress", accented: "composed", decomposed: "decomposed", "data/deep/er/x.dat": "x",
		"data/empty.dat": "", noteFile: "out of scope", "data/" + romFile: "invented rom", "keys/" + keyFile: "invented key"}
	local, dir := filepath.Join(t.Local, "same-folder"), filepath.Join(t.Root, "same-folder")
	host := savefs.Host{}
	if err := errors.Join(host.RemoveAll(local), t.FS.RemoveAll(dir)); err != nil {
		return err
	}
	if err := errors.Join(putTree(host, local, files), putTree(t.FS, dir, files)); err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, side := range []struct {
		fsys savefs.FS
		dir  string
	}{{host, local}, {t.FS, dir}} {
		m, err := version.BuildOn(side.fsys, side.dir, folderPatterns)
		if err != nil {
			return err
		}
		id, err := m.ID()
		if err != nil {
			return err
		}
		if len(m.Files) != 5 || m.Excluded() != 2 {
			return fmt.Errorf("%d files and %d excluded, want 5 and 2", len(m.Files), m.Excluded())
		}
		ids[id] = true
	}
	if len(ids) != 1 {
		return fmt.Errorf("two ids for one tree: %v", ids)
	}
	return nil
}

func sameFileID(t *Target) error {
	s := newSubject(t, "same", KindFile)
	if err := s.reset("one"); err != nil {
		return err
	}
	_, want, err := s.received("one")
	if err != nil {
		return err
	}
	got, err := s.id()
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("the driver gives %s, the file system %s", got, want)
	}
	return nil
}

// deniedClosed: neither measuring nor writing a save opens a file of the
// deny list (INV-1, INV-2).
func deniedClosed(t *Target) error {
	s := newSubject(t, "denied", KindFile)
	if err := s.reset("old"); err != nil {
		return err
	}
	folder := newSubject(t, "denied", KindFolder)
	if err := folder.reset("old"); err != nil {
		return err
	}
	if err := putTree(t.FS, folder.dir, tree{"data/game.nsp": "invented rom", "data/title.keys": "invented key",
		"data/firmware/x.dat": "invented firmware", "data/bios.bin": "invented bios", "data/x.state1": "invented state"}); err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	base, err := s.id()
	if err != nil {
		return err
	}
	p := NewProbe(t.FS)
	if _, err := s.apply(p, archive, target, base); err != nil {
		return err
	}
	m, _, err := folder.manifest(p, folder.dir)
	if err != nil {
		return err
	}
	if m.Excluded() != 5 {
		return fmt.Errorf("%d files refused, want 5", m.Excluded())
	}
	for _, name := range p.Opened() {
		for _, denied := range []string{".sfc", ".nsp", ".keys", "firmware", "bios", ".state"} {
			if strings.Contains(name, denied) {
				return fmt.Errorf("the Core opened %s", name)
			}
		}
	}
	return nil
}

// deniedInside: a folder that holds a denied file cannot be swapped without
// copying it; on a driver that is not Native the write is refused, whole.
func deniedInside(t *Target) error {
	s := newSubject(t, "inside", KindFolder)
	if err := s.reset("old"); err != nil {
		return err
	}
	if err := putTree(t.FS, filepath.Join(s.dir, "extra"), tree{"title.keys": "invented key"}); err != nil {
		return err
	}
	base, err := s.id()
	if err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	want := s.content("old")
	want["extra/title.keys"] = "invented key"
	_, err = s.apply(t.FS, archive, target, base)
	if t.FS.Native() {
		want = s.content("new")
		want["extra/title.keys"] = "invented key"
		if err != nil {
			return err
		}
	} else if !errors.Is(err, fsx.ErrDeniedInside) {
		return fmt.Errorf("err = %v, want ErrDeniedInside", err)
	}
	return s.holds(want)
}

// write: the received Version is in place, the old one in the vault, the
// files outside the scope and the neighbours as they were (INV-7).
func write(t *Target, kind string) error {
	s := newSubject(t, "write", kind)
	if err := s.reset("old"); err != nil {
		return err
	}
	base, err := s.id()
	if err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	res, err := s.apply(t.FS, archive, target, base)
	if err != nil || !res.Written {
		return fmt.Errorf("Apply = %+v, %v", res, err)
	}
	if err := errors.Join(s.holds(s.content("new")), s.vaulted(base)); err != nil {
		return err
	}
	if got, err := s.id(); err != nil || got != target {
		return fmt.Errorf("the save holds %s, want %s (%v)", got, target, err)
	}
	if res, err := s.apply(t.FS, archive, target, base); err != nil || res.Written {
		return fmt.Errorf("second Apply = %+v, %v", res, err)
	}
	return nil
}

// staleBase: a save that no longer holds its base is not written (INV-3).
func staleBase(t *Target, kind string) error {
	s := newSubject(t, "stale", kind)
	if err := s.reset("old"); err != nil {
		return err
	}
	_, other, err := s.received("other")
	if err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	for _, expect := range []string{other, ""} {
		if _, err := s.apply(t.FS, archive, target, expect); !errors.Is(err, fsx.ErrLocalChanged) {
			return fmt.Errorf("err = %v, want ErrLocalChanged", err)
		}
	}
	return s.holds(s.content("old"))
}

// progressFile is the file of the save that the emulator writes again.
func (s *subject) progressFile() string {
	if s.kind == KindFile {
		return saveFile
	}
	return "save.bin"
}

// changeBeforeSwap: the emulator writes between the last check and the
// rename that moves the save aside; its progress stays (INV-3).
func changeBeforeSwap(t *Target, kind string) error {
	s := newSubject(t, "change", kind)
	if err := s.reset("old"); err != nil {
		return err
	}
	base, err := s.id()
	if err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	changed := false
	p := NewProbe(t.FS)
	p.OnEvent = func(e Event) error {
		if e.Op == "rename" && e.Phase == "before" && e.Name == s.savePath() && !changed {
			changed = true
			return t.Outside(filepath.Join(s.dir, s.progressFile()), []byte("played meanwhile"))
		}
		return nil
	}
	_, err = s.apply(p, archive, target, base)
	if !changed {
		return errors.New("the save was never moved aside")
	}
	if !errors.Is(err, fsx.ErrLocalChanged) {
		return fmt.Errorf("err = %v, want ErrLocalChanged", err)
	}
	want := s.content("old")
	want[s.progressFile()] = "played meanwhile"
	return s.holds(want)
}

// createdBeforeRename: a save file that appears once the old one is aside
// is not replaced, and the old one is kept apart.
func createdBeforeRename(t *Target) error {
	s := newSubject(t, "created", KindFile)
	if err := s.reset("old"); err != nil {
		return err
	}
	base, err := s.id()
	if err != nil {
		return err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return err
	}
	p := NewProbe(t.FS)
	p.OnEvent = func(e Event) error {
		if e.Op == "rename" && e.Phase == "after" && e.Name == s.savePath() {
			return putTree(t.FS, s.dir, tree{saveFile: "created meanwhile"})
		}
		return nil
	}
	if _, err := s.apply(p, archive, target, base); !errors.Is(err, fsx.ErrLocalChanged) {
		return fmt.Errorf("err = %v, want ErrLocalChanged", err)
	}
	rec, err := s.recover(target)
	if err != nil || len(rec.Orphans) != 1 {
		return fmt.Errorf("Recover = %+v, %v; want one orphan", rec, err)
	}
	got, err := readTree(t.FS, s.dir)
	if err != nil {
		return err
	}
	if got[saveFile] != "created meanwhile" || got[rec.Orphans[0]] != s.scoped("old")[saveFile] {
		return fmt.Errorf("the device holds %v", got)
	}
	return nil
}

// countEvents returns the number of events of a whole write.
func (s *subject) countEvents() (int, error) {
	if err := s.reset("old"); err != nil {
		return 0, err
	}
	base, err := s.id()
	if err != nil {
		return 0, err
	}
	archive, target, err := s.received("new")
	if err != nil {
		return 0, err
	}
	p := NewProbe(s.t.FS)
	if _, err := s.apply(p, archive, target, base); err != nil {
		return 0, err
	}
	if p.Events() == 0 {
		return 0, errors.New("a write without any event")
	}
	return p.Events(), nil
}

// afterCut recovers a write of "new" over "old" that was cut, and checks
// that one of the two is whole, then that the write can be done again.
func (s *subject) afterCut(base, archive, target string) (string, error) {
	rec, err := s.recover(target)
	if err != nil {
		return "", fmt.Errorf("recover: %w", err)
	}
	if len(rec.Orphans) != 0 {
		return "", fmt.Errorf("orphans: %q", rec.Orphans)
	}
	held := "old"
	if err := s.holds(s.content("old")); err != nil {
		held = "new"
		if nerr := s.holds(s.content("new")); nerr != nil {
			return "", fmt.Errorf("neither version is whole: %w; %w", err, nerr)
		}
		if err := s.vaulted(base); err != nil {
			return "", err
		}
	}
	if _, err := s.apply(s.t.FS, archive, target, base); err != nil {
		return "", fmt.Errorf("write again: %w", err)
	}
	return held, s.holds(s.content("new"))
}

// cutAnywhere makes a write fail at each of its events in turn: once, or
// for good when crash is set.
func cutAnywhere(t *Target, kind string, crash bool) error {
	s := newSubject(t, "cut", kind)
	total, err := s.countEvents()
	if err != nil {
		return err
	}
	held := map[string]int{}
	for n := 1; n <= total; n++ {
		if err := s.reset("old"); err != nil {
			return err
		}
		base, err := s.id()
		if err != nil {
			return err
		}
		archive, target, err := s.received("new")
		if err != nil {
			return err
		}
		var at Event
		p := NewProbe(t.FS)
		p.Crash = crash
		p.OnEvent = func(e Event) error {
			if e.N == n {
				at = e
				return errInjected
			}
			return nil
		}
		_, _ = s.apply(p, archive, target, base)
		if at.N == 0 {
			return fmt.Errorf("event %d of %d never came", n, total)
		}
		what, err := s.afterCut(base, archive, target)
		if err != nil {
			return fmt.Errorf("cut at event %d (%s %s %s): %w", n, at.Phase, at.Op, at.Name, err)
		}
		held[what]++
	}
	t.logf("%s, crash %v: %d cuts, old version kept %d times, new one %d times", kind, crash, total, held["old"], held["new"])
	return nil
}

// Crash cuts a write at each of its events as a death of the process would:
// nothing runs after the cut, not even the clean-up.
func Crash(t *Target, kind string) error { return cutAnywhere(t, kind, true) }

// Random plays steps random reads, changes, writes and cuts and compares
// the device with the expected content after each one. A failure names the
// seed.
func Random(t *Target, kind string, seed uint64, steps int) error {
	s := newSubject(t, "random", kind)
	rng := rand.New(rand.NewPCG(seed, 0))
	if err := s.reset("start"); err != nil {
		return err
	}
	model := s.content("start")
	marks := 0
	mark := func() string { marks++; return fmt.Sprintf("m%d", marks) }
	counts := map[string]int{}
	total := 40
	for step := range steps {
		wrap := func(what string, err error) error {
			return fmt.Errorf("seed %d, step %d, %s: %w", seed, step, what, err)
		}
		base, err := s.id()
		if err != nil {
			return wrap("measure", err)
		}
		action := []string{"change", "write", "stale", "race", "failure", "crash", "crash"}[rng.IntN(7)]
		counts[action]++
		if action == "change" {
			m := mark()
			if err := t.Outside(filepath.Join(s.dir, s.progressFile()), []byte(m)); err != nil {
				return wrap(action, err)
			}
			model[s.progressFile()] = m
		} else {
			next := mark()
			archive, target, err := s.received(next)
			if err != nil {
				return wrap(action, err)
			}
			p := NewProbe(t.FS)
			written := s.content(next)
			switch action {
			case "write":
				if _, err := s.apply(p, archive, target, base); err != nil {
					return wrap(action, err)
				}
				total, model = p.Events(), written
			case "stale":
				if _, err := s.apply(p, archive, target, target); !errors.Is(err, fsx.ErrLocalChanged) {
					return wrap(action, fmt.Errorf("err = %v, want ErrLocalChanged", err))
				}
			case "race":
				at, done := 1+rng.IntN(total), false
				p.OnEvent = func(e Event) error {
					moving := e.Op == "rename" && e.Phase == "before" && e.Name == s.savePath()
					if done || (e.N < at && !moving) {
						return nil
					}
					done = true
					return t.Outside(filepath.Join(s.dir, s.progressFile()), []byte(next))
				}
				if _, err := s.apply(p, archive, target, base); !errors.Is(err, fsx.ErrLocalChanged) {
					return wrap(action, fmt.Errorf("err = %v, want ErrLocalChanged", err))
				}
				model[s.progressFile()] = next
			default:
				at := 1 + rng.IntN(total)
				p.Crash = action == "crash"
				p.OnEvent = func(e Event) error {
					if e.N == at {
						return errInjected
					}
					return nil
				}
				_, _ = s.apply(p, archive, target, base)
				rec, err := s.recover(target)
				if err != nil || len(rec.Orphans) != 0 {
					return wrap(action, fmt.Errorf("event %d: Recover = %+v, %w", at, rec, err))
				}
				if got, err := s.id(); err != nil {
					return wrap(action, err)
				} else if got == target {
					if err := s.vaulted(base); err != nil {
						return wrap(action, err)
					}
					model = written
				}
			}
		}
		if err := s.holds(model); err != nil {
			return wrap(action, err)
		}
	}
	t.logf("random %s, seed %d: %d steps, %v", kind, seed, steps, counts)
	return nil
}

// Cut is a write done in a process that dies at one event. Prepare runs in
// a first process, Write in the one that dies, Check in the first again.
type Cut struct {
	s                     *subject
	base, archive, target string
}

// NewCut returns the write of a kind of save to cut.
func NewCut(t *Target, kind string) *Cut { return &Cut{s: newSubject(t, "kill", kind)} }

// Events returns the number of events of the write.
func (c *Cut) Events() (int, error) { return c.s.countEvents() }

// Prepare puts the old version on the device.
func (c *Cut) Prepare() error {
	if err := c.s.reset("old"); err != nil {
		return err
	}
	return c.load()
}

func (c *Cut) load() (err error) {
	if c.base, err = c.s.id(); err != nil {
		return err
	}
	c.archive, c.target, err = c.s.received("new")
	return err
}

// Write writes the new version and calls die at event n.
func (c *Cut) Write(n int, die func()) error {
	if err := c.load(); err != nil {
		return err
	}
	p := NewProbe(c.s.t.FS)
	p.OnEvent = func(e Event) error {
		if e.N == n {
			die()
		}
		return nil
	}
	_, err := c.s.apply(p, c.archive, c.target, c.base)
	return err
}

// Check recovers and returns which version was whole, "old" or "new".
func (c *Cut) Check() (string, error) { return c.s.afterCut(c.base, c.archive, c.target) }

// Measure measures and writes a folder of files files and size bytes, and
// returns the durations on the monotonic clock.
func Measure(t *Target, files int, size int64) (measured, written time.Duration, err error) {
	dir := filepath.Join(t.Root, "measure", "0400000000AB1000")
	src := filepath.Join(t.Local, "measure")
	host := savefs.Host{}
	if err := errors.Join(host.RemoveAll(src), t.FS.RemoveAll(filepath.Dir(dir))); err != nil {
		return 0, 0, err
	}
	rng := rand.New(rand.NewPCG(1, 2))
	fill := func() tree {
		out := tree{}
		for i := range files {
			b := make([]byte, size/int64(files))
			for j := range b {
				b[j] = byte(rng.Uint32())
			}
			out[fmt.Sprintf("data/%03d.dat", i)] = string(b)
		}
		return out
	}
	if err := errors.Join(putTree(t.FS, dir, fill()), putTree(host, filepath.Join(src, "new"), fill())); err != nil {
		return 0, 0, err
	}
	m, err := version.Build(filepath.Join(src, "new"), folderPatterns)
	if err != nil {
		return 0, 0, err
	}
	target, err := m.ID()
	if err != nil {
		return 0, 0, err
	}
	archive := filepath.Join(src, "received.tar.zst")
	if err := fsx.WriteArchiveFile(archive, filepath.Join(src, "new"), m); err != nil {
		return 0, 0, err
	}
	start := time.Now()
	old, err := version.BuildOn(t.FS, dir, folderPatterns)
	if err != nil {
		return 0, 0, err
	}
	base, err := old.ID()
	if err != nil {
		return 0, 0, err
	}
	measured = time.Since(start)
	start = time.Now()
	res, err := fsx.Apply(fsx.Params{FS: t.FS, Dir: dir, Patterns: folderPatterns, ArchivePath: archive, TargetID: target,
		ExpectID: &base, VaultDir: filepath.Join(src, "vault"), MaxSize: maxSize})
	if err != nil {
		return 0, 0, err
	}
	if !res.Written {
		return 0, 0, io.ErrUnexpectedEOF
	}
	return measured, time.Since(start), t.FS.RemoveAll(filepath.Dir(dir))
}
