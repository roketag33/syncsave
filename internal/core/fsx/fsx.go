// Package fsx writes a received Version into a save folder without ever
// losing a local change (INV-3, INV-7, E02-REQ-24, E02-REQ-25, E02-REQ-27):
// the local Version goes to the vault first, the new one is extracted and
// verified in a sibling folder, the files outside the scope are carried
// over, and the two folders are swapped by renaming. Recover undoes what a
// crash in the middle leaves behind.
package fsx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"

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
)

// Prefixes of the sibling folders of a swap. They do not match a title
// pattern, so detection ignores them.
const (
	newPrefix = ".syncsave-new-"
	oldPrefix = ".syncsave-old-"
)

// Params describes one write.
type Params struct {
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
}

// Apply writes the Version of p.ArchivePath into p.Dir. It checks, in
// order: leftovers of a crash (Recover), the emulator, the local content
// against p.ExpectID; then it archives the local Version in the vault,
// extracts and verifies the Version in a sibling folder, copies there the
// files of p.Dir that are outside the scope (not matched by the patterns,
// or denied), checks the emulator and the local content again, and swaps
// the folders by renaming, renaming back if the second rename fails.
func Apply(p Params) (Result, error) {
	if err := Recover(p.Dir); err != nil {
		return Result{}, err
	}
	if info, err := os.Stat(p.Dir); err != nil || !info.IsDir() {
		return Result{}, ErrAbsent
	}
	if err := checkRunning(p.IsRunning); err != nil {
		return Result{}, err
	}
	local, localID, err := current(p.Dir, p.Patterns)
	if err != nil {
		return Result{}, err
	}
	if localID == p.TargetID {
		return Result{}, nil
	}
	if len(local.Files) > 0 && (p.ExpectID == nil || *p.ExpectID != localID) {
		return Result{}, ErrLocalChanged
	}

	var res Result
	if len(local.Files) > 0 {
		vaulted, err := vault(p.VaultDir, p.Dir, local, localID)
		if err != nil {
			return Result{}, err
		}
		res.Vaulted = vaulted
	}

	parent, base := filepath.Split(filepath.Clean(p.Dir))
	newDir, err := siblingName(parent, newPrefix+base)
	if err != nil {
		return Result{}, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(newDir)
		}
	}()
	if err := extract(p.ArchivePath, p.TargetID, p.MaxSize, newDir); err != nil {
		return Result{}, err
	}
	if err := carryOver(p.Dir, newDir, p.Patterns); err != nil {
		return Result{}, err
	}

	// Second check, as close to the swap as possible.
	if err := checkRunning(p.IsRunning); err != nil {
		return Result{}, err
	}
	if _, again, err := current(p.Dir, p.Patterns); err != nil {
		return Result{}, err
	} else if again != localID {
		return Result{}, ErrLocalChanged
	}

	oldDir, err := siblingName(parent, oldPrefix+base)
	if err != nil {
		return Result{}, err
	}
	if err := os.Rename(p.Dir, oldDir); err != nil {
		return Result{}, fmt.Errorf("fsx: move the save folder aside: %w", err)
	}
	if err := os.Rename(newDir, p.Dir); err != nil {
		if back := os.Rename(oldDir, p.Dir); back != nil {
			return Result{}, fmt.Errorf("fsx: put the new folder in place: %w (and the old one back: %v; Recover restores it)", err, back)
		}
		return Result{}, fmt.Errorf("fsx: put the new folder in place: %w", err)
	}
	ok = true
	res.Written = true
	// The old folder is in the vault; a failure to remove it is cleaned up
	// by the next Recover.
	_ = os.RemoveAll(oldDir)
	return res, nil
}

// Recover cleans the siblings of dir that a crash during Apply left: when
// dir is absent and an old folder of it exists, the old folder is renamed
// back in place (the swap did not happen); old folders next to a present
// dir are removed (the swap happened and they are in the vault); new
// folders are always removed.
func Recover(dir string) error {
	parent, base := filepath.Split(filepath.Clean(dir))
	if parent == "" {
		parent = "."
	}
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var olds []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, newPrefix+base+"-"):
			if err := os.RemoveAll(filepath.Join(parent, name)); err != nil {
				return err
			}
		case strings.HasPrefix(name, oldPrefix+base+"-"):
			olds = append(olds, filepath.Join(parent, name))
		}
	}
	if len(olds) == 0 {
		return nil
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		// Only one swap runs at a time: there is one old folder at most.
		if err := os.Rename(olds[0], dir); err != nil {
			return fmt.Errorf("fsx: restore the save folder: %w", err)
		}
		olds = olds[1:]
	} else if err != nil {
		return err
	}
	for _, o := range olds {
		if err := os.RemoveAll(o); err != nil {
			return err
		}
	}
	return nil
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
func current(dir string, patterns []string) (version.Manifest, string, error) {
	m, err := version.Build(dir, patterns)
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
func vault(vaultDir, dir string, m version.Manifest, id string) (string, error) {
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		return "", fmt.Errorf("fsx: create the vault: %w", err)
	}
	path := filepath.Join(vaultDir, strings.TrimPrefix(id, "sha256:")+".tar.zst")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := WriteArchiveFile(path, dir, m); err != nil {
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
	if err := version.WriteArchive(tmp, dir, m); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func extract(archivePath, id string, maxSize int64, dst string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("fsx: open the archive: %w", err)
	}
	defer f.Close()
	_, err = version.Extract(f, id, maxSize, dst)
	return err
}

// carryOver copies into dst the folders of src and the files of src that
// are outside the scope: they are not part of a Version and stay as they
// are (E02-REQ-27).
func carryOver(src, dst string, patterns []string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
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
			if info, err := os.Lstat(target); err == nil && !info.IsDir() {
				return fmt.Errorf("fsx: %q is a folder here and a file in the version", name)
			}
			return os.MkdirAll(target, 0o755)
		case d.Type().IsRegular() && scope.Included(patterns, name):
			return nil // in scope: the Version brings it
		}
		if _, err := os.Lstat(target); err == nil {
			return fmt.Errorf("fsx: %q is outside the scope here and in the version", name)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("fsx: %q is neither a file, a folder nor a link", name)
		}
		return copyFile(p, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// siblingName returns parent/<prefix>-<random hex>, a name not in use.
func siblingName(parent, prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(parent, prefix+"-"+hex.EncodeToString(b[:])), nil
}
