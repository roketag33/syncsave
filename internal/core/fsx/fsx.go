// Package fsx writes a received Version into a save folder without ever
// losing a local change (INV-3, INV-7, E02-REQ-24, E02-REQ-25, E02-REQ-27):
// the local Version goes to the vault first, the new one is extracted and
// verified in a sibling folder, the files outside the scope are carried
// over, and the two folders are swapped by renaming. Recover undoes what a
// crash in the middle leaves behind, and never removes a folder that may
// hold the only copy of a save.
package fsx

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/core/version"
)

// Errors of Apply. Nothing was written when Apply returns one of them.
var (
	// ErrEmulatorRunning: the emulator of the folder runs, or the list of
	// processes cannot be read (E02-REQ-26).
	ErrEmulatorRunning = errors.New("fsx: the emulator is running")
	// ErrLocalChanged: the folder no longer holds its base (INV-3).
	ErrLocalChanged = errors.New("fsx: the save folder changed since its base")
	// ErrAbsent: the save folder does not exist; Apply never creates one.
	ErrAbsent = errors.New("fsx: the save folder does not exist")
	// ErrLinked: the save folder is a symbolic link or, under Windows, a
	// junction. Apply swaps a real folder only: swapping a link would put a
	// real folder in its place and leave the saves of its target behind,
	// unsent (INV-3); detection gives the target of a link it follows
	// (follow-up review of story 3.4).
	ErrLinked = errors.New("fsx: the save folder is a link")
	// ErrDeniedInside: the save folder of a driver that is not Native holds
	// a file of the deny list of the Core. Swapping the folder would mean
	// copying that file, and the Core never opens one through such a driver
	// (INV-2, story 10.1).
	ErrDeniedInside = errors.New("fsx: the save folder holds a file that is never opened")
	// ErrNoParent: the save folder is the root of its driver, so the write
	// has no room for a sibling.
	ErrNoParent = errors.New("fsx: the save folder has no parent folder to write in")
	// ErrNotWritten: what the driver holds is not what the Core sent.
	ErrNotWritten = errors.New("fsx: the files read back are not the version written")
)

// Prefixes of the sibling folders of a swap. They do not match a title
// pattern, so detection ignores them. An orphan is an old folder that
// Recover could not prove useless: it is kept aside for the player.
const (
	newPrefix    = ".syncsave-new-"
	oldPrefix    = ".syncsave-old-"
	orphanPrefix = ".syncsave-orphan-"
)

// testHookBeforeMoveAside runs between the last check of the folder and the
// rename that moves it aside; tests use it to change the folder there.
var testHookBeforeMoveAside func()

// Params describes one write.
type Params struct {
	// FS holds Dir; nil means the file system. ArchivePath and VaultDir are
	// always on the file system.
	FS savefs.FS
	// Dir is the save folder; it must exist.
	Dir string
	// ArchivePath is the archive of the Version to write.
	ArchivePath string
	// TargetID is the id of that Version.
	TargetID string
	// ExpectID is the base of the Binding: the folder must still hold it,
	// or no file in scope. nil means no base.
	ExpectID *string
	// Patterns are the save patterns of the Adapter of the folder.
	Patterns []string
	// VaultDir receives the archive of the local Version before the write:
	// <state>/vault/<adapter>/<profile>/<title>.
	VaultDir string
	// MaxSize bounds the size of the Version (AD-11).
	MaxSize int64
	// IsRunning reports whether the emulator of the folder runs; an error
	// counts as running. nil means no check.
	IsRunning func() (bool, error)
}

// Result reports a write.
type Result struct {
	// Written is false when the folder already held the Version.
	Written bool
	// Vaulted is the path of the archive of the replaced local Version,
	// "" when the folder held no file in scope or nothing was written.
	Vaulted string
	// Recovered is what the Recover that starts Apply did.
	Recovered Recovered
}

// Apply writes the Version of p.ArchivePath into p.Dir. It checks, in
// order: leftovers of a crash (Recover), the emulator, the local content
// against p.ExpectID; then it archives the local Version in the vault,
// extracts and verifies the Version in a sibling folder, copies there the
// files of p.Dir that are outside the scope (not matched by the patterns,
// or denied), checks the emulator and the local content again, and swaps
// the folders by renaming. The folder moved aside is measured once more: if
// it changed after the last check, or if the second rename fails, it is
// renamed back.
func Apply(p Params) (Result, error) {
	var res Result
	fsys := savefs.Or(p.FS)
	if !fsys.Native() && filepath.Dir(filepath.Clean(p.Dir)) == filepath.Clean(p.Dir) {
		return res, ErrNoParent
	}
	rec, err := RecoverOn(fsys, p.Dir, p.Patterns, p.TargetID)
	res.Recovered = rec
	if err != nil {
		return res, err
	}
	if info, err := fsys.Stat(p.Dir); err != nil || !info.IsDir() {
		return res, ErrAbsent
	}
	if linked(fsys, p.Dir) {
		return res, ErrLinked
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	local, localID, err := current(fsys, p.Dir, p.Patterns)
	if err != nil {
		return res, err
	}
	if localID == p.TargetID {
		return res, nil
	}
	if len(local.Files) > 0 && (p.ExpectID == nil || *p.ExpectID != localID) {
		return res, ErrLocalChanged
	}

	if !fsys.Native() && local.Excluded() > 0 {
		return res, ErrDeniedInside
	}

	if len(local.Files) > 0 {
		vaulted, err := vault(fsys, p.VaultDir, p.Dir, local, localID)
		if err != nil {
			return res, err
		}
		res.Vaulted = vaulted
	}

	parent, base := filepath.Split(filepath.Clean(p.Dir))
	newDir, err := siblingName(parent, newPrefix+base)
	if err != nil {
		return res, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = fsys.RemoveAll(newDir)
		}
	}()
	if err := extract(fsys, p.ArchivePath, p.TargetID, p.MaxSize, newDir); err != nil {
		return res, err
	}
	if err := carryOver(fsys, p.Dir, newDir, p.Patterns); err != nil {
		return res, err
	}
	if !fsys.Native() {
		if _, written, err := current(fsys, newDir, p.Patterns); err != nil {
			return res, err
		} else if written != p.TargetID {
			return res, ErrNotWritten
		}
	}

	// Second check, as close to the swap as possible.
	if err := checkRunning(p.IsRunning); err != nil {
		return res, err
	}
	if _, again, err := current(fsys, p.Dir, p.Patterns); err != nil {
		return res, err
	} else if again != localID {
		return res, ErrLocalChanged
	}

	oldDir, err := siblingName(parent, oldPrefix+base)
	if err != nil {
		return res, err
	}
	if testHookBeforeMoveAside != nil {
		testHookBeforeMoveAside()
	}
	if err := fsys.Rename(p.Dir, oldDir); err != nil {
		return res, fmt.Errorf("fsx: move the save folder aside: %w", err)
	}
	// A write between the second check and the rename moved aside with the
	// folder: measure it there, and put the folder back if it changed
	// (INV-3).
	if _, moved, err := current(fsys, oldDir, p.Patterns); err != nil || moved != localID {
		if back := fsys.Rename(oldDir, p.Dir); back != nil {
			return res, fmt.Errorf("%w (and the folder could not be put back: %v; Recover restores it)", ErrLocalChanged, back)
		}
		if err != nil {
			return res, err
		}
		return res, ErrLocalChanged
	}
	if err := fsys.Rename(newDir, p.Dir); err != nil {
		if back := fsys.Rename(oldDir, p.Dir); back != nil {
			return res, fmt.Errorf("fsx: put the new folder in place: %w (and the old one back: %v; Recover restores it)", err, back)
		}
		return res, fmt.Errorf("fsx: put the new folder in place: %w", err)
	}
	ok = true
	res.Written = true
	if !fsys.Native() {
		// The old folder also holds the files outside the scope, which are not
		// in the vault: it stays aside until the new one is seen in place.
		if _, placed, err := current(fsys, p.Dir, p.Patterns); err != nil || placed != p.TargetID {
			return res, nil
		}
	}
	// The old folder is in the vault; a failure to remove it is cleaned up
	// by the next Recover.
	_ = fsys.RemoveAll(oldDir)
	return res, nil
}

// Recovered reports what Recover did.
type Recovered struct {
	// Restored is true when the save folder was absent and the folder that
	// an interrupted swap had moved aside was renamed back in its place.
	Restored bool
	// Orphans are the old folders that Recover renamed
	// .syncsave-orphan-<name>-<hex> (new names) instead of removing them.
	Orphans []string
}

// Recover cleans the siblings of dir that a crash during Apply left, and
// never removes a folder that may hold the only copy of a save:
//
//   - new folders are removed: unfinished or not swapped in, they only hold
//     the Version of an archive of the state folder and copies of files of
//     dir;
//   - when dir is absent, the swap did not happen: the old folder, moved
//     aside, is renamed back in place;
//   - when dir is present, the swap happened: an old folder is removed only
//     when dir holds target, the Version the swap brought (the old content
//     is then in the vault and its files outside the scope were carried
//     over). Otherwise dir changed since, or target is unknown (""): the
//     old folder is renamed as an orphan, which detection ignores, and kept.
//
// patterns are the save patterns of the Adapter of dir.
func Recover(dir string, patterns []string, target string) (Recovered, error) {
	return RecoverOn(savefs.Host{}, dir, patterns, target)
}

// RecoverOn is Recover for a save folder of fsys.
func RecoverOn(fsys savefs.FS, dir string, patterns []string, target string) (Recovered, error) {
	var rec Recovered
	parent, base := filepath.Split(filepath.Clean(dir))
	if parent == "" {
		parent = "."
	}
	entries, err := fsys.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	var olds []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case isSibling(name, newPrefix, base):
			if err := fsys.RemoveAll(filepath.Join(parent, name)); err != nil {
				return rec, err
			}
		case isSibling(name, oldPrefix, base):
			olds = append(olds, filepath.Join(parent, name))
		}
	}
	if len(olds) == 0 {
		return rec, nil
	}
	_, err = fsys.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Only one swap runs at a time: there is one old folder at most; any
		// other one becomes an orphan below.
		if err := fsys.Rename(olds[0], dir); err != nil {
			return rec, fmt.Errorf("fsx: restore the save folder: %w", err)
		}
		rec.Restored = true
		olds = olds[1:]
	case err != nil:
		return rec, err
	case target != "":
		if _, id, err := current(fsys, dir, patterns); err == nil && id == target {
			for _, o := range olds {
				if err := fsys.RemoveAll(o); err != nil {
					return rec, err
				}
			}
			return rec, nil
		}
	}
	for _, o := range olds {
		orphan, err := siblingName(parent, orphanPrefix+base)
		if err != nil {
			return rec, err
		}
		if err := fsys.Rename(o, orphan); err != nil {
			return rec, fmt.Errorf("fsx: keep an old save folder aside: %w", err)
		}
		rec.Orphans = append(rec.Orphans, filepath.Base(orphan))
	}
	return rec, nil
}

// Leftovers returns, sorted and once each, the names of the save folders of
// parent that an interrupted Apply left a new or an old sibling for. A
// missing parent has none.
func Leftovers(parent string) ([]string, error) {
	return LeftoversOn(savefs.Host{}, parent)
}

// LeftoversOn is Leftovers for a folder of fsys.
func LeftoversOn(fsys savefs.FS, parent string) ([]string, error) {
	entries, err := fsys.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		for _, prefix := range []string{newPrefix, oldPrefix} {
			rest, ok := strings.CutPrefix(e.Name(), prefix)
			if !ok {
				continue
			}
			i := strings.LastIndexByte(rest, '-')
			if i <= 0 || !isHex(rest[i+1:]) || seen[rest[:i]] {
				continue
			}
			seen[rest[:i]] = true
			out = append(out, rest[:i])
		}
	}
	slices.Sort(out)
	return out, nil
}

// isSibling reports whether name is <prefix><base>-<hex>.
func isSibling(name, prefix, base string) bool {
	rest, ok := strings.CutPrefix(name, prefix+base+"-")
	return ok && isHex(rest)
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}

// linked reports whether p is a symbolic link or, under Windows, a
// junction: since Go 1.23 a junction is ModeIrregular, and only os.Readlink
// tells it from another reparse point (a cloud placeholder is not a link).
func linked(fsys savefs.FS, p string) bool {
	fi, err := fsys.Lstat(p)
	switch {
	case err != nil:
		return false
	case fi.Mode()&fs.ModeSymlink != 0:
		return true
	case fi.Mode()&fs.ModeIrregular != 0:
		_, err := fsys.Readlink(p)
		return err == nil
	}
	return false
}

func checkRunning(isRunning func() (bool, error)) error {
	if isRunning == nil {
		return nil
	}
	running, err := isRunning()
	if err != nil {
		return fmt.Errorf("%w: the process list cannot be read: %v", ErrEmulatorRunning, err)
	}
	if running {
		return ErrEmulatorRunning
	}
	return nil
}

// current returns the manifest of the folder and its id ("" when empty).
func current(fsys savefs.FS, dir string, patterns []string) (version.Manifest, string, error) {
	m, err := version.BuildOn(fsys, dir, patterns)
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

// vault writes the archive of the local Version to vaultDir/<64 hex>.tar.zst
// through a temporary file and a rename (INV-7). An archive already there
// is kept: its name is its content.
func vault(fsys savefs.FS, vaultDir, dir string, m version.Manifest, id string) (string, error) {
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		return "", fmt.Errorf("fsx: create the vault: %w", err)
	}
	path := filepath.Join(vaultDir, strings.TrimPrefix(id, "sha256:")+".tar.zst")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := writeArchiveFile(fsys, path, dir, m); err != nil {
		if errors.Is(err, version.ErrChanged) {
			return "", ErrLocalChanged
		}
		return "", fmt.Errorf("fsx: vault the local version: %w", err)
	}
	return path, nil
}

// WriteArchiveFile writes the archive of the Version m of dir to path
// through a temporary sibling, synced, then renamed.
func WriteArchiveFile(path, dir string, m version.Manifest) error {
	return writeArchiveFile(savefs.Host{}, path, dir, m)
}

// writeArchiveFile is WriteArchiveFile for a folder dir of fsys; path is on
// the file system.
func writeArchiveFile(fsys savefs.FS, path, dir string, m version.Manifest) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*.tar.zst")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if err := version.WriteArchiveOn(fsys, tmp, dir, m); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := fsys.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func extract(fsys savefs.FS, archivePath, id string, maxSize int64, dst string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("fsx: open the archive: %w", err)
	}
	defer f.Close()
	_, err = version.ExtractOn(fsys, f, id, maxSize, dst)
	return err
}

// carryOver copies into dst the folders of src and the files of src that
// are outside the scope: they are not part of a Version and stay as they
// are (E02-REQ-27).
func carryOver(fsys savefs.FS, src, dst string, patterns []string) error {
	return savefs.WalkDir(fsys, src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == src {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		name := norm.NFC.String(filepath.ToSlash(rel))
		switch {
		case d.IsDir():
			if info, err := fsys.Lstat(target); err == nil && !info.IsDir() {
				return fmt.Errorf("fsx: %q is a folder here and a file in the version", name)
			}
			return fsys.MkdirAll(target, 0o755)
		case d.Type().IsRegular() && scope.Included(patterns, name):
			return nil // in scope: the Version brings it
		}
		if _, err := fsys.Lstat(target); err == nil {
			return fmt.Errorf("fsx: %q is outside the scope here and in the version", name)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			link, err := fsys.Readlink(p)
			if err != nil {
				return err
			}
			return fsys.Symlink(link, target)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("fsx: %q is neither a file, a folder nor a link", name)
		}
		if !fsys.Native() && scope.Denied(name) {
			return ErrDeniedInside
		}
		return copyFile(fsys, p, target)
	})
}

func copyFile(fsys savefs.FS, src, dst string) error {
	info, err := fsys.Lstat(src)
	if err != nil {
		return err
	}
	in, err := fsys.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fsys.Create(dst, info.Mode().Perm())
	if err != nil {
		return err
	}
	sent := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, sent), in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil || fsys.Native() {
		return err
	}
	// The vault does not hold this file: read the copy again before the
	// original goes away.
	back, err := fsys.Open(dst)
	if err != nil {
		return err
	}
	defer back.Close()
	held := sha256.New()
	if _, err := io.Copy(held, back); err != nil {
		return err
	}
	if !bytes.Equal(sent.Sum(nil), held.Sum(nil)) {
		return ErrNotWritten
	}
	return nil
}

// siblingName returns parent/<prefix>-<random hex>, a name not in use.
func siblingName(parent, prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(parent, prefix+"-"+hex.EncodeToString(b[:])), nil
}
