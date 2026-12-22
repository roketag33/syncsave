package conform

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// Target is a driver under test.
type Target struct {
	FS savefs.FS
	// Root is an existing folder of FS that the suite may fill and empty.
	Root string
	// Local is a private folder of the file system, for the archives and the
	// vault.
	Local string
	// Outside writes a file of FS as the emulator would, without the Core.
	Outside func(name string, data []byte) error
	// Logf receives what a run measured; nil discards it.
	Logf func(format string, args ...any)
}

func (t *Target) logf(format string, args ...any) {
	if t.Logf != nil {
		t.Logf(format, args...)
	}
}

// Kinds of saves.
const (
	KindFolder = "folder" // a save folder (Eden)
	KindFile   = "file"   // one file per game (RetroArch)
)

const maxSize = 64 << 20

// Synthetic names. accented is in NFC; decomposed is the same letter in NFD,
// written with a rune because an editor may recompose it.
var (
	accented   = "data/" + string(rune(0xE9)) + "tat.dat"
	decomposed = "data/cl" + "e" + string(rune(0x0301)) + ".dat"
)

const (
	saveFile = "Jeu Invent (France).srm"
	romFile  = "Jeu Invent (France).sfc"
	keyFile  = "prod.keys"
	noteFile = "notes.txt"
)

var folderPatterns = []string{"*.bin", "data/**"}

// tree is the content of a folder by '/'-separated path.
type tree map[string]string

func (t tree) equal(o tree) bool { return maps.Equal(t, o) }

func (t tree) String() string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(t)) {
		v := t[k]
		if len(v) > 24 {
			v = fmt.Sprintf("%s...(%d bytes)", v[:24], len(v))
		}
		out = append(out, fmt.Sprintf("%q=%q", k, v))
	}
	return "{" + strings.Join(out, " ") + "}"
}

// subject is a save under test: a folder, or a file among neighbours.
type subject struct {
	t    *Target
	kind string
	// home holds the save and what a write leaves beside it.
	home  string
	dir   string // folder of the save
	vault string
	local string
}

func newSubject(t *Target, name, kind string) *subject {
	s := &subject{t: t, kind: kind, home: filepath.Join(t.Root, name+"-"+kind), local: filepath.Join(t.Local, name+"-"+kind)}
	s.vault = filepath.Join(s.local, "vault")
	s.dir = s.home
	if kind == KindFolder {
		s.dir = filepath.Join(s.home, "0400000000AB1000")
	}
	return s
}

// moves reports whether e is the rename that moves the save aside. Only the
// names are compared: the Core may have resolved the links above them.
func (s *subject) moves(e Event, phase string) bool {
	name := filepath.Base(s.dir)
	if s.kind == KindFile {
		name = saveFile
	}
	return e.Op == "rename" && e.Phase == phase && filepath.Base(e.Name) == name
}

// neighbours are the files a write must leave alone.
func (s *subject) neighbours() tree {
	if s.kind == KindFile {
		return tree{romFile: "invented rom", keyFile: "invented key", "Autre Jeu.srm": "progress of another game"}
	}
	return tree{noteFile: "a note of the player"}
}

// content returns the whole folder of a save whose progress is mark.
func (s *subject) content(mark string) tree {
	out := s.neighbours()
	maps.Copy(out, s.scoped(mark))
	return out
}

// scoped returns the files in scope of a save whose progress is mark, by
// their name on the device.
func (s *subject) scoped(mark string) tree {
	big := strings.Repeat(mark+" ", 60_000/(len(mark)+1))
	if s.kind == KindFile {
		return tree{saveFile: big}
	}
	return tree{"save.bin": big, accented: "accent " + mark, "data/" + mark + ".dat": mark, "data/empty.dat": ""}
}

// reset puts the save on the device with the progress mark, alone.
func (s *subject) reset(mark string) error {
	if err := s.t.FS.RemoveAll(s.home); err != nil {
		return fmt.Errorf("empty %s: %w", s.home, err)
	}
	if err := os.RemoveAll(s.local); err != nil {
		return err
	}
	if err := os.MkdirAll(s.local, 0o700); err != nil {
		return err
	}
	return putTree(s.t.FS, s.dir, s.content(mark))
}

// received writes the archive of a Version whose progress is mark, as the
// Service would send it, and returns its path and id.
func (s *subject) received(mark string) (string, string, error) {
	src := filepath.Join(s.local, "src")
	if err := os.RemoveAll(src); err != nil {
		return "", "", err
	}
	if err := putTree(savefs.Host{}, src, s.scoped(mark)); err != nil {
		return "", "", err
	}
	m, id, err := s.manifest(savefs.Host{}, src)
	if err != nil {
		return "", "", err
	}
	path := filepath.Join(s.local, "received.tar.zst")
	if err := fsx.WriteArchiveFile(path, src, m); err != nil {
		return "", "", err
	}
	return path, id, nil
}

func (s *subject) manifest(fsys savefs.FS, dir string) (version.Manifest, string, error) {
	var m version.Manifest
	var err error
	if s.kind == KindFile {
		m, err = version.BuildFileOn(fsys, dir, saveFile, version.FileName)
	} else {
		m, err = version.BuildOn(fsys, dir, folderPatterns)
	}
	if err != nil || len(m.Files) == 0 {
		return m, "", err
	}
	id, err := m.ID()
	return m, id, err
}

func (s *subject) id() (string, error) {
	_, id, err := s.manifest(s.t.FS, s.dir)
	return id, err
}

func (s *subject) apply(fsys savefs.FS, archive, target, expect string) (fsx.Result, error) {
	var base *string
	if expect != "" {
		base = &expect
	}
	if s.kind == KindFile {
		return fsx.ApplyFile(fsx.FileParams{FS: fsys, Dir: s.dir, File: saveFile, Name: version.FileName,
			ArchivePath: archive, TargetID: target, ExpectID: base, VaultDir: s.vault, MaxSize: maxSize})
	}
	return fsx.Apply(fsx.Params{FS: fsys, Dir: s.dir, Patterns: folderPatterns,
		ArchivePath: archive, TargetID: target, ExpectID: base, VaultDir: s.vault, MaxSize: maxSize})
}

func (s *subject) recover(target string) (fsx.Recovered, error) {
	if s.kind == KindFile {
		return fsx.RecoverFileOn(s.t.FS, s.dir, saveFile, version.FileName, target)
	}
	return fsx.RecoverOn(s.t.FS, s.dir, folderPatterns, target)
}

// siblings lists what a write left beside the save.
func (s *subject) siblings() ([]string, error) {
	entries, err := s.t.FS.ReadDir(s.home)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".syncsave-") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// holds checks that the device holds exactly want, with nothing beside.
func (s *subject) holds(want tree) error {
	got, err := readTree(s.t.FS, s.dir)
	if err != nil {
		return err
	}
	if !got.equal(want) {
		return fmt.Errorf("the device holds %v, want %v", got, want)
	}
	left, err := s.siblings()
	if err != nil {
		return err
	}
	if len(left) != 0 {
		return fmt.Errorf("left beside the save: %q", left)
	}
	if s.kind == KindFolder {
		entries, err := s.t.FS.ReadDir(s.home)
		if err != nil || len(entries) != 1 {
			return fmt.Errorf("the parent folder holds %d entries, want 1 (%v)", len(entries), err)
		}
	}
	return nil
}

// vaulted checks that the vault holds the Version id.
func (s *subject) vaulted(id string) error {
	f, err := os.Open(filepath.Join(s.vault, strings.TrimPrefix(id, "sha256:")+".tar.zst"))
	if err != nil {
		return fmt.Errorf("the vault does not hold the old version: %w", err)
	}
	defer f.Close()
	_, err = version.VerifyArchive(f, id, maxSize)
	return err
}

// putTree writes files under dir, which it creates.
func putTree(fsys savefs.FS, dir string, files tree) error {
	if err := fsys.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := fsys.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := fsys.Create(p, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, files[name]); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// readTree reads every file under dir.
func readTree(fsys savefs.FS, dir string) (tree, error) {
	out := tree{}
	err := savefs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(f)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	return out, err
}
