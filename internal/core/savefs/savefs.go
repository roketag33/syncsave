// Package savefs is the access of the Core to the save folders of the
// emulators (story 10.1, OQ-21): packages version, fsx and detect read and
// write a save folder through FS only. Host is the file system of the
// device; on Android, a driver written in Kotlin goes through the documents
// provider of the emulator (package mobile).
//
// What the Core keeps for itself (the vault, the archives, the state) is
// not a save folder: it stays on the file system.
package savefs

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// ErrReplaced: OpenSame found another file than the one Lstat saw.
var ErrReplaced = errors.New("savefs: the file was replaced")

// FS reads and writes save folders. Names are paths of package filepath. An
// absent file or folder is reported by an error that matches
// fs.ErrNotExist, and only when the driver could establish the absence: a
// folder that cannot be read is another error, since the Core puts an old
// folder back in place of an absent one.
type FS interface {
	// ReadDir lists a folder, sorted by name; two entries never share a
	// name.
	ReadDir(name string) ([]fs.DirEntry, error)
	// Lstat describes name itself, Stat what a link points to.
	Lstat(name string) (fs.FileInfo, error)
	Stat(name string) (fs.FileInfo, error)
	Open(name string) (io.ReadCloser, error)
	// OpenSame opens the regular file that Lstat described as seen, and
	// fails with ErrReplaced when it is another one by now.
	OpenSame(name string, seen fs.FileInfo) (io.ReadCloser, error)
	// Create creates a file that must not exist yet, under exactly that
	// name.
	Create(name string, perm fs.FileMode) (File, error)
	// Mkdir creates a folder that must not exist yet, under exactly that
	// name.
	Mkdir(name string, perm fs.FileMode) error
	MkdirAll(name string, perm fs.FileMode) error
	// Rename gives oldName the name newName. A driver that is not Native may
	// refuse to change the folder, and must refuse an existing newName.
	Rename(oldName, newName string) error
	Remove(name string) error
	// RemoveAll removes name and what it holds; an absent name is no error.
	RemoveAll(name string) error
	Readlink(name string) (string, error)
	Symlink(target, name string) error
	// SyncDir flushes the entries of a folder to the disk: the names created,
	// renamed or removed in it, not the content of the files. A driver whose
	// system has no such operation does nothing. The error of the system is
	// returned as it is; DiskFailure tells a disk that failed from a file
	// system that does not flush folders.
	SyncDir(name string) error
	EvalSymlinks(name string) (string, error)
	// Native reports whether the names are those of the file system of the
	// device. When false, another program carries the operations out: the
	// Core renames within one folder only, and reads again what it wrote
	// before it relies on it.
	Native() bool
}

// File is a file being written. Sync flushes it to the disk.
type File interface {
	io.WriteCloser
	Sync() error
}

// Or returns fsys, or Host when it is nil.
func Or(fsys FS) FS {
	if fsys == nil {
		return Host{}
	}
	return fsys
}

// DiskFailure reports whether the error of SyncDir says that the disk failed
// or is full. Any other error only means that this file system does not
// flush folders (FAT, FUSE and network mounts answer EINVAL, ENOTSUP, EPERM
// and others): a write must go on without it.
func DiskFailure(err error) bool {
	return errors.Is(err, syscall.EIO) || errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// WalkDir is filepath.WalkDir over fsys.
func WalkDir(fsys FS, root string, fn fs.WalkDirFunc) error {
	if _, ok := fsys.(Host); ok {
		return filepath.WalkDir(root, fn)
	}
	info, err := fsys.Lstat(root)
	if err != nil {
		err = fn(root, nil, err)
	} else {
		err = walkDir(fsys, root, fs.FileInfoToDirEntry(info), fn)
	}
	if err == fs.SkipDir || err == fs.SkipAll {
		return nil
	}
	return err
}

func walkDir(fsys FS, name string, d fs.DirEntry, fn fs.WalkDirFunc) error {
	if err := fn(name, d, nil); err != nil || !d.IsDir() {
		if err == fs.SkipDir && d.IsDir() {
			err = nil // the folder is skipped, not its siblings
		}
		return err
	}
	entries, err := fsys.ReadDir(name)
	if err != nil {
		// Second call, to report the folder that cannot be read.
		if err = fn(name, d, err); err != nil {
			if err == fs.SkipDir {
				err = nil
			}
			return err
		}
	}
	for _, e := range entries {
		if err := walkDir(fsys, filepath.Join(name, e.Name()), e, fn); err != nil {
			if err == fs.SkipDir {
				break
			}
			return err
		}
	}
	return nil
}

// SortEntries sorts the entries of a folder by name, as ReadDir returns
// them.
func SortEntries(entries []fs.DirEntry) {
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
}
