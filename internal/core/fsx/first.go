package fsx

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// firstPrefix names the sibling a first write prepares. It is not newPrefix:
// Recover may put a new sibling in place of an absent save, without asking
// whether the emulator runs, while what a first write left is only removed. It
// holds nothing but a Version of the state folder, written again when due.
const firstPrefix = ".syncsave-first-"

// testHookBeforeFirst runs between the last check of a first write and the
// rename that puts it in place; tests use it.
var testHookBeforeFirst func()

// ApplyFirst writes the Version of p.ArchivePath as the save folder p.Dir,
// which must not exist: the game was never played on this device. The folder
// that holds it is created when it is absent and the one above exists, as an
// emulator does for the folder of a title, and removed again when nothing was
// written; no other one is created. Whatever is found at
// p.Dir, even an empty folder or a link, is left as it is (ErrLocalChanged).
// The Version is extracted and verified in a sibling, and the rename that puts
// it in place is the only step the emulator can see. p.ExpectID and p.VaultDir
// are not used: nothing is replaced.
func ApplyFirst(p Params) (Result, error) {
	var res Result
	fsys := savefs.Or(p.FS)
	dir := filepath.Clean(p.Dir)
	parent, base := filepath.Dir(dir), filepath.Base(dir)
	info, err := fsys.Stat(parent)
	missing := errors.Is(err, fs.ErrNotExist)
	if !fsys.Native() || parent == dir || (err != nil && !missing) || (err == nil && !info.IsDir()) {
		return res, ErrAbsent
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	if missing {
		above := filepath.Dir(parent)
		if info, err := fsys.Stat(above); above == parent || err != nil || !info.IsDir() {
			return res, ErrAbsent
		}
		if err := fsys.Mkdir(parent, 0o755); err != nil {
			return res, fmt.Errorf("fsx: create the folder of the first save: %w", err)
		}
		defer func() {
			if !res.Written {
				_ = fsys.Remove(parent) // only when it is empty
			}
		}()
		if err := syncDir(fsys, above); err != nil {
			return res, err
		}
	}
	rec, err := RecoverOn(fsys, dir, p.Patterns, p.TargetID)
	res.Recovered = rec
	if err != nil {
		return res, err
	}
	if err := vacant(fsys, dir); err != nil {
		return res, err
	}
	staged, err := siblingName(parent, firstPrefix+base)
	if err != nil {
		return res, err
	}
	defer func() {
		if !res.Written {
			_ = fsys.RemoveAll(staged)
		}
	}()
	if err := extract(fsys, p.ArchivePath, p.TargetID, p.MaxSize, staged); err != nil {
		return res, err
	}
	// Every file must be in the scope of this Adapter, or the folder would
	// hold another Version than the one recorded.
	if _, id, err := current(fsys, staged, p.Patterns); err != nil {
		return res, err
	} else if id != p.TargetID {
		return res, ErrNotWritten
	}
	if err := syncTree(fsys, staged); err != nil {
		return res, err
	}
	if err := syncDir(fsys, parent); err != nil {
		return res, err
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	if testHookBeforeFirst != nil {
		testHookBeforeFirst()
	}
	if err := vacant(fsys, dir); err != nil {
		return res, err
	}
	if err := fsys.Rename(staged, dir); err != nil {
		return res, fmt.Errorf("fsx: put the first save in place: %w", err)
	}
	res.Written = true
	if err := syncDir(fsys, parent); err != nil {
		return res, fmt.Errorf("%w: %w", ErrNotDurable, err)
	}
	return res, nil
}

// ApplyFirstFile is ApplyFile for a save file that must not exist yet. When
// p.Dir is absent, as the folder RetroArch gives to a core or Dolphin to a
// card before their first game, it is created in the folder above, which must
// exist, and removed again when nothing was written in it.
func ApplyFirstFile(p FileParams) (Result, error) {
	fsys := savefs.Or(p.FS)
	if err := checkRunning(p.IsRunning); err != nil {
		return Result{}, err
	}
	if err := vacant(fsys, filepath.Join(p.Dir, p.File)); err != nil {
		return Result{}, err
	}
	made := false
	if _, err := fsys.Lstat(p.Dir); errors.Is(err, fs.ErrNotExist) {
		parent := filepath.Dir(filepath.Clean(p.Dir))
		if info, err := fsys.Stat(parent); !fsys.Native() || err != nil || !info.IsDir() {
			return Result{}, ErrAbsent
		}
		if err := fsys.Mkdir(p.Dir, 0o755); err != nil {
			return Result{}, fmt.Errorf("fsx: create the folder of the save file: %w", err)
		}
		made = true
		if err := syncDir(fsys, parent); err != nil {
			_ = fsys.Remove(p.Dir)
			return Result{}, err
		}
	}
	res, err := ApplyFile(p)
	if made && !res.Written {
		_ = fsys.Remove(p.Dir) // fails on a folder that is not empty
	}
	return res, err
}

// vacant returns nil when nothing is at p, ErrLocalChanged when something is.
func vacant(fsys savefs.FS, p string) error {
	_, err := fsys.Lstat(p)
	switch {
	case err == nil:
		return ErrLocalChanged
	case errors.Is(err, fs.ErrNotExist):
		return nil
	}
	return err
}
