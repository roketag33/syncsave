package savefs

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Host is the file system of the device.
type Host struct{}

// ReadDir implements FS.
func (Host) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(name) }

// Lstat implements FS.
func (Host) Lstat(name string) (fs.FileInfo, error) { return os.Lstat(name) }

// Stat implements FS.
func (Host) Stat(name string) (fs.FileInfo, error) { return os.Stat(name) }

// Open implements FS.
func (Host) Open(name string) (io.ReadCloser, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// OpenSame implements FS.
func (Host) OpenSame(name string, seen fs.FileInfo) (io.ReadCloser, error) {
	// Under Windows, os.SameFile reads the identity of a file seen by
	// os.Lstat at its first call, by its path: read it before the file is
	// opened, while the path is still the file seen.
	os.SameFile(seen, seen)
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(seen, opened) {
		_ = f.Close()
		return nil, ErrReplaced
	}
	return f, nil
}

// Create implements FS.
func (Host) Create(name string, perm fs.FileMode) (File, error) {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Mkdir implements FS.
func (Host) Mkdir(name string, perm fs.FileMode) error { return os.Mkdir(name, perm) }

// MkdirAll implements FS.
func (Host) MkdirAll(name string, perm fs.FileMode) error { return os.MkdirAll(name, perm) }

// Rename implements FS.
func (Host) Rename(oldName, newName string) error { return os.Rename(oldName, newName) }

// Remove implements FS.
func (Host) Remove(name string) error { return os.Remove(name) }

// RemoveAll implements FS.
func (Host) RemoveAll(name string) error { return os.RemoveAll(name) }

// Readlink implements FS.
func (Host) Readlink(name string) (string, error) { return os.Readlink(name) }

// Symlink implements FS.
func (Host) Symlink(target, name string) error { return os.Symlink(target, name) }

// SyncDir implements FS. Windows has no flush of a folder: NTFS keeps its
// entries consistent through its journal, and nothing is done here.
func (Host) SyncDir(name string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(name)
	if err != nil {
		return err
	}
	err = d.Sync()
	_ = d.Close()
	return err
}

// EvalSymlinks implements FS.
func (Host) EvalSymlinks(name string) (string, error) { return filepath.EvalSymlinks(name) }

// Native implements FS.
func (Host) Native() bool { return true }
