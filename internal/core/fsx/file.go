package fsx

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// ErrNotFileVersion: the received Version does not hold exactly the one
// file of a Save of one file; nothing was written.
var ErrNotFileVersion = errors.New("fsx: the version is not a save of one file")

// testHookBeforeRenameNew runs between the check of the file moved aside and
// the rename of the new file into place; tests use it.
var testHookBeforeRenameNew func()

// FileParams describes the write of a Version into a Save of one file (a
// RetroArch .srm, story 3.5).
type FileParams struct {
	// FS holds Dir; nil means the file system. ArchivePath and VaultDir are
	// always on the file system.
	FS savefs.FS
	// Dir is the folder of the save file, as detection found it; when it is
	// a symbolic link (EmuDeck links saves elsewhere), the write happens in
	// its target and the link stays as it is (E03-REQ-47).
	Dir string
	// File is the name of the save file in Dir.
	File string
	// Name is the path of that file in a Version (version.FileName).
	Name string
	// ArchivePath, TargetID, ExpectID, VaultDir, MaxSize and IsRunning are
	// those of Params.
	ArchivePath string
	TargetID    string
	ExpectID    *string
	VaultDir    string
	MaxSize     int64
	IsRunning   func() (bool, error)
}

// ApplyFile writes the Version of p.ArchivePath into the file p.File of
// p.Dir. It follows the link p.Dir may be, then works in its target only:
// it undoes what a crash left (RecoverFile), checks the emulator and the
// local content against p.ExpectID (INV-3), archives the local Version in
// the vault (INV-7), extracts and verifies the Version in a sibling folder
// where it must find the file p.Name alone, checks the emulator and the
// local content again, moves the local file aside, measures it there once
// more, and renames the new file into place. A crash leaves the old file or
// the new one in place, or the old one aside for RecoverFile to put back.
func ApplyFile(p FileParams) (Result, error) {
	var res Result
	if p.File == "" || p.File != filepath.Base(p.File) {
		return res, fmt.Errorf("fsx: %q is not a file name", p.File)
	}
	fsys := savefs.Or(p.FS)
	real, err := fsys.EvalSymlinks(p.Dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return res, ErrAbsent
		}
		return res, err
	}
	if info, err := fsys.Stat(real); err != nil || !info.IsDir() {
		return res, ErrAbsent
	}
	rec, err := RecoverFileOn(fsys, real, p.File, p.Name, p.TargetID)
	res.Recovered = rec
	if err != nil {
		return res, err
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	local, localID, err := currentFile(fsys, real, p.File, p.Name)
	if err != nil {
		return res, err
	}
	if localID == p.TargetID {
		return res, nil
	}
	if len(local.Files) > 0 && (p.ExpectID == nil || *p.ExpectID != localID) {
		return res, ErrLocalChanged
	}
	if len(local.Files) > 0 {
		vaulted, err := vault(fsys, p.VaultDir, real, local, localID)
		if err != nil {
			return res, err
		}
		res.Vaulted = vaulted
	}

	// staged is what the write leaves beside the save file, newFile the file
	// to rename into place: in a folder that holds the extracted Version, or
	// alone when renames stay within one folder.
	staged, err := siblingName(real, newPrefix+p.File)
	if err != nil {
		return res, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = fsys.RemoveAll(staged)
		}
	}()
	newFile := staged
	if fsys.Native() {
		if err := extract(fsys, p.ArchivePath, p.TargetID, p.MaxSize, staged); err != nil {
			return res, err
		}
		if newFile, err = onlyFile(fsys, staged, p.Name); err != nil {
			return res, err
		}
		if err := syncDir(fsys, staged); err != nil {
			return res, err
		}
	} else {
		if err := extractFile(fsys, p.ArchivePath, p.TargetID, p.MaxSize, p.Name, staged); err != nil {
			return res, err
		}
		if _, written, err := currentFile(fsys, real, filepath.Base(staged), p.Name); err != nil {
			return res, err
		} else if written != p.TargetID {
			return res, ErrNotWritten
		}
	}
	if err := syncDir(fsys, real); err != nil {
		return res, err
	}

	// Second check, as close to the rename as possible.
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	if _, again, err := currentFile(fsys, real, p.File, p.Name); err != nil {
		return res, err
	} else if again != localID {
		return res, ErrLocalChanged
	}
	if err := checkLast(fsys, p.IsRunning); err != nil {
		return res, err
	}

	target := filepath.Join(real, p.File)
	oldFile := ""
	if testHookBeforeMoveAside != nil {
		testHookBeforeMoveAside()
	}
	switch _, err := fsys.Lstat(target); {
	case err == nil:
		if oldFile, err = siblingName(real, oldPrefix+p.File); err != nil {
			return res, err
		}
		if err := fsys.Rename(target, oldFile); err != nil {
			return res, fmt.Errorf("fsx: move the save file aside: %w", err)
		}
		if err := syncDir(fsys, real); err != nil {
			if back := putBack(fsys, oldFile, target); back != nil {
				return res, fmt.Errorf("%w (and the file could not be put back: %v; RecoverFile restores it)", err, back)
			}
			return res, err
		}
		// A write between the second check and the rename moved aside with
		// the file: measure it there, and put it back if it changed (INV-3).
		if _, moved, err := currentFile(fsys, real, filepath.Base(oldFile), p.Name); err != nil || moved != localID {
			if back := putBack(fsys, oldFile, target); back != nil {
				return res, fmt.Errorf("%w (and the file could not be put back: %v; RecoverFile restores it)", ErrLocalChanged, back)
			}
			if err != nil {
				return res, err
			}
			return res, ErrLocalChanged
		}
	case !errors.Is(err, fs.ErrNotExist):
		return res, err
	case localID != "":
		// The file disappeared after the second check.
		return res, ErrLocalChanged
	}
	if testHookBeforeRenameNew != nil {
		testHookBeforeRenameNew()
	}
	// A file the emulator created meanwhile is never replaced: the old one
	// stays aside, and RecoverFile keeps it as an orphan.
	if _, err := fsys.Lstat(target); err == nil {
		return res, ErrLocalChanged
	}
	if err := fsys.Rename(newFile, target); err != nil {
		if oldFile != "" {
			if back := putBack(fsys, oldFile, target); back != nil {
				return res, fmt.Errorf("fsx: put the new file in place: %w (and the old one back: %v; RecoverFile restores it)", err, back)
			}
		}
		return res, fmt.Errorf("fsx: put the new file in place: %w", err)
	}
	ok = true
	res.Written = true
	// The folder the new file left goes first: on a FAT card, two entries for
	// one file would let the removal of the first destroy the second.
	if fsys.Native() {
		err = syncDir(fsys, staged)
	}
	if err = errors.Join(err, syncDir(fsys, real)); err != nil {
		return res, fmt.Errorf("%w: %w", ErrNotDurable, err)
	}
	if !fsys.Native() {
		// The old file stays aside until the new one is seen in place.
		if _, placed, err := currentFile(fsys, real, p.File, p.Name); err != nil || placed != p.TargetID {
			return res, nil
		}
	}
	// The old file is in the vault; a failure to remove it is cleaned up by
	// the next RecoverFile.
	if oldFile != "" {
		_ = fsys.Remove(oldFile)
	}
	_ = fsys.RemoveAll(staged)
	return res, nil
}

// ClearFile removes the save file p.File of p.Dir, so that the game starts
// from nothing (AD-25): the checks and the vault of ApplyFile, then the file
// moves aside, is measured there once more, and is removed. ArchivePath,
// TargetID and MaxSize are not read. A crash before the removal leaves the old
// file aside for RecoverFile to put back: the save is then as it was.
func ClearFile(p FileParams) (Result, error) {
	var res Result
	if p.File == "" || p.File != filepath.Base(p.File) {
		return res, fmt.Errorf("fsx: %q is not a file name", p.File)
	}
	fsys := savefs.Or(p.FS)
	real, err := fsys.EvalSymlinks(p.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return res, ErrAbsent
	}
	if err != nil {
		return res, err
	}
	rec, err := RecoverFileOn(fsys, real, p.File, p.Name, "")
	res.Recovered = rec
	if err != nil {
		return res, err
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	local, localID, err := currentFile(fsys, real, p.File, p.Name)
	if err != nil {
		return res, err
	}
	target := filepath.Join(real, p.File)
	if len(local.Files) == 0 {
		// Absent, or empty as an emulator leaves it before the first save.
		return res, nil
	}
	if p.ExpectID == nil || *p.ExpectID != localID {
		return res, ErrLocalChanged
	}
	if res.Vaulted, err = vault(fsys, p.VaultDir, real, local, localID); err != nil {
		return res, err
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	oldFile, err := siblingName(real, oldPrefix+p.File)
	if err != nil {
		return res, err
	}
	if testHookBeforeMoveAside != nil {
		testHookBeforeMoveAside()
	}
	if err := fsys.Rename(target, oldFile); err != nil {
		return res, fmt.Errorf("fsx: move the save file aside: %w", err)
	}
	// A write since the first measure moved aside with the file (INV-3).
	if _, moved, err := currentFile(fsys, real, filepath.Base(oldFile), p.Name); err != nil || moved != localID {
		if back := putBack(fsys, oldFile, target); back != nil {
			return res, fmt.Errorf("%w (and the file could not be put back: %v; RecoverFile restores it)", ErrLocalChanged, back)
		}
		if err != nil {
			return res, err
		}
		return res, ErrLocalChanged
	}
	if err := fsys.Remove(oldFile); err != nil {
		if back := putBack(fsys, oldFile, target); back != nil {
			return res, fmt.Errorf("fsx: remove the save file: %w (and it could not be put back: %v; RecoverFile restores it)", err, back)
		}
		return res, fmt.Errorf("fsx: remove the save file: %w", err)
	}
	res.Written = true
	if err := syncDir(fsys, real); err != nil {
		return res, fmt.Errorf("%w: %w", ErrNotDurable, err)
	}
	return res, nil
}

// RecoverFile cleans the siblings of dir/file that a crash during ApplyFile
// left, and never removes a file that may hold the only copy of a save:
//
//   - new folders (.syncsave-new-<file>-<hex>) are removed, once an old file
//     is back in place: they only hold the Version of an archive of the state
//     folder, which the next ApplyFile writes again;
//   - when dir/file is absent, an old file (.syncsave-old-<file>-<hex>),
//     moved aside, is renamed back in place;
//   - when dir/file is present and holds target, the old files are removed
//     (their content is in the vault); otherwise each one is renamed
//     .syncsave-orphan-<file>-<hex> and kept.
//
// name is the path of the file in a Version (version.FileName).
func RecoverFile(dir, file, name, target string) (Recovered, error) {
	return RecoverFileOn(savefs.Host{}, dir, file, name, target)
}

// RecoverFileOn is RecoverFile for a folder of fsys, where the new sibling
// is a file when fsys is not Native.
func RecoverFileOn(fsys savefs.FS, dir, file, name, target string) (Recovered, error) {
	var rec Recovered
	entries, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	var news, olds []string
	for _, e := range entries {
		n := e.Name()
		switch {
		case isSibling(n, newPrefix, file):
			news = append(news, filepath.Join(dir, n))
		case isSibling(n, oldPrefix, file) && e.Type().IsRegular():
			olds = append(olds, filepath.Join(dir, n))
		}
	}
	if len(news) == 0 && len(olds) == 0 {
		return rec, nil
	}
	path := filepath.Join(dir, file)
	_, err = fsys.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && len(olds) == 0:
	case errors.Is(err, fs.ErrNotExist):
		// Only one write runs at a time: one old file at most; any other one
		// becomes an orphan below.
		if err := fsys.Rename(olds[0], path); err != nil {
			return rec, fmt.Errorf("fsx: restore the save file: %w", err)
		}
		rec.Restored = true
		olds = olds[1:]
		if err := syncDir(fsys, dir); err != nil {
			return rec, err
		}
	case err != nil:
		return rec, err
	case len(olds) > 0 && target != "":
		if _, id, err := currentFile(fsys, dir, file, name); err == nil && id == target {
			// The rename may not be on the disk yet when ApplyFile stopped
			// after it.
			if err := syncDir(fsys, dir); err != nil {
				return rec, err
			}
			news, olds = append(news, olds...), nil
		}
	}
	for _, n := range news {
		if err := fsys.RemoveAll(n); err != nil {
			return rec, err
		}
	}
	for _, o := range olds {
		orphan, err := siblingName(dir, orphanPrefix+file)
		if err != nil {
			return rec, err
		}
		if err := fsys.Rename(o, orphan); err != nil {
			return rec, fmt.Errorf("fsx: keep an old save file aside: %w", err)
		}
		rec.Orphans = append(rec.Orphans, filepath.Base(orphan))
	}
	return rec, nil
}

// FileLeftovers returns, sorted and once each, the names of the save files
// of dir that an interrupted ApplyFile left an old file beside: the files
// RecoverFile may have to put back. A missing dir has none.
func FileLeftovers(dir string) ([]string, error) {
	return FileLeftoversOn(savefs.Host{}, dir)
}

// FileLeftoversOn is FileLeftovers for a folder of fsys.
func FileLeftoversOn(fsys savefs.FS, dir string) ([]string, error) {
	entries, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, e := range entries {
		rest, ok := cutSibling(e.Name(), oldPrefix)
		if !ok || !e.Type().IsRegular() || seen[rest] {
			continue
		}
		seen[rest] = true
		out = append(out, rest)
	}
	slices.Sort(out)
	return out, nil
}

// cutSibling returns base when name is <prefix><base>-<hex>.
func cutSibling(name, prefix string) (string, bool) {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return "", false
	}
	i := strings.LastIndexByte(rest, '-')
	if i <= 0 || !isHex(rest[i+1:]) {
		return "", false
	}
	return rest[:i], true
}

// currentFile returns the manifest of a Save of one file and its id (""
// when empty).
func currentFile(fsys savefs.FS, dir, file, name string) (version.Manifest, string, error) {
	m, err := version.BuildFileOn(fsys, dir, file, name)
	if err != nil {
		return version.Manifest{}, "", err
	}
	if len(m.Files) == 0 {
		return m, "", nil
	}
	id, err := m.ID()
	if err != nil {
		return version.Manifest{}, "", err
	}
	return m, id, nil
}

// onlyFile returns the path of the file name in dir, the folder a Version
// was extracted to, when it is a regular file and the only entry.
func onlyFile(fsys savefs.FS, dir, name string) (string, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) != 1 || entries[0].Name() != name || !entries[0].Type().IsRegular() {
		return "", fmt.Errorf("%w: it must hold %q alone", ErrNotFileVersion, name)
	}
	return filepath.Join(dir, name), nil
}

// extractFile writes to dst, a new file of fsys, the only file of the Version
// of the archive, which must be named name. dst is removed on any error.
func extractFile(fsys savefs.FS, archivePath, id string, maxSize int64, name, dst string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("fsx: open the archive: %w", err)
	}
	defer f.Close()
	created := false
	info, err := version.Walk(f, id, maxSize, func(vf version.File) (io.WriteCloser, error) {
		if created || vf.Path != name {
			return nil, fmt.Errorf("%w: it must hold %q alone", ErrNotFileVersion, name)
		}
		out, err := fsys.Create(dst, 0o644)
		if err != nil {
			return nil, err
		}
		created = true
		return synced{out}, nil
	})
	if err == nil && info.FileCount != 1 {
		err = ErrNotFileVersion
	}
	if err != nil && created {
		_ = fsys.Remove(dst)
	}
	return err
}

// synced flushes a file to the disk before it closes it.
type synced struct{ savefs.File }

func (s synced) Close() error {
	if err := s.Sync(); err != nil {
		_ = s.File.Close()
		return err
	}
	return s.File.Close()
}
