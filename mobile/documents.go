// Package mobile is the facade of the Core for the Android application,
// bound by gomobile (story 10.1, AD-02): only its exported functions and
// types that gomobile accepts reach Kotlin. The Core stays the only one to
// read, write and decide on the saves (AD-03); Kotlin gives it the folders
// the player authorised, through Documents.
package mobile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// Documents reads and writes one folder the player authorised, "/", through
// the documents provider that serves it. Kotlin implements it. Paths are
// absolute and use '/'. An error whose message starts with "absent:" says
// that the folder above was read and holds no such name.
type Documents interface {
	// List adds each entry of a folder to into.
	List(path string, into *Listing) error
	// OpenRead returns a file descriptor, which Go closes.
	OpenRead(path string) (int32, error)
	// Create creates an empty file under exactly that name, or fails and
	// leaves nothing. It returns a file descriptor to write it, which Go
	// closes.
	Create(path string) (int32, error)
	// CreateFolder creates a folder under exactly that name, or fails and
	// leaves nothing.
	CreateFolder(path string) error
	// Rename renames within one folder. It refuses a name in use, and gives
	// the old name back when the provider chose another name than to.
	Rename(from, to string) error
	// Delete deletes a file or an empty folder.
	Delete(path string) error
	// Identify names the document of a file or folder: the same name when
	// another authorised folder leads to the same document.
	Identify(path string) (string, error)
}

// Prefix of the message of an error of Documents about an absent document.
const absentPrefix = "absent:"

// Listing receives the entries of a folder.
type Listing struct {
	entries []fs.DirEntry
	err     error
}

// Add adds one entry. A size under 0, or a modified of 0, means that the
// provider gave none. modified only tells whether a ROM already read has
// changed (AD-05): it never reaches a decision on a save (INV-16).
func (l *Listing) Add(name string, folder bool, size, modified int64) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		l.err = errors.New("mobile: the provider lists an entry with an invalid name")
		return
	}
	l.entries = append(l.entries, info{name: name, folder: folder, size: size, modified: modified})
}

// info is an entry of a folder. It shows no date (INV-16): Sys gives the one
// of the provider to the cache of the ROMs alone.
type info struct {
	name     string
	folder   bool
	size     int64
	modified int64
}

func (i info) Name() string               { return i.name }
func (i info) IsDir() bool                { return i.folder }
func (i info) Type() fs.FileMode          { return i.Mode().Type() }
func (i info) Info() (fs.FileInfo, error) { return i, nil }
func (i info) Size() int64                { return i.size }
func (i info) ModTime() time.Time         { return time.Time{} }
func (i info) Sys() any                   { return i.modified }
func (i info) Mode() fs.FileMode {
	if i.folder {
		return fs.ModeDir | 0o755
	}
	return 0o644
}

// FS returns the driver of the Core over d. gomobile does not bind it.
func FS(d Documents) savefs.FS { return documents{d} }

type documents struct{ d Documents }

var errUnsupported = errors.New("mobile: a documents provider has no link")

func (f documents) Native() bool { return false }

// fail turns an error of Documents into an fs.PathError.
func fail(op, name string, err error) error {
	if strings.HasPrefix(err.Error(), absentPrefix) {
		err = fs.ErrNotExist
	}
	return &fs.PathError{Op: op, Path: name, Err: err}
}

func (f documents) ReadDir(name string) ([]fs.DirEntry, error) {
	var l Listing
	if err := f.d.List(path.Clean(name), &l); err != nil {
		return nil, fail("list", name, err)
	}
	if l.err != nil {
		return nil, fail("list", name, l.err)
	}
	savefs.SortEntries(l.entries)
	for i := 1; i < len(l.entries); i++ {
		if l.entries[i-1].Name() == l.entries[i].Name() {
			return nil, fail("list", name, errors.New("mobile: the provider lists two entries of one name"))
		}
	}
	return l.entries, nil
}

// Lstat reads the folder above name: an absence is then established.
func (f documents) Lstat(name string) (fs.FileInfo, error) {
	name = path.Clean(name)
	if name == "/" {
		if _, err := f.ReadDir(name); err != nil {
			return nil, err
		}
		return info{name: "/", folder: true}, nil
	}
	entries, err := f.ReadDir(path.Dir(name))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Name() == path.Base(name) {
			return e.Info()
		}
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

func (f documents) Stat(name string) (fs.FileInfo, error) { return f.Lstat(name) }

func (f documents) Open(name string) (io.ReadCloser, error) {
	fd, err := f.d.OpenRead(path.Clean(name))
	if err != nil {
		return nil, fail("open", name, err)
	}
	return newFile("open", name, fd)
}

// OpenSame opens name: a provider gives no identity to compare. The callers
// hash what they read, and a link is never listed as one.
func (f documents) OpenSame(name string, _ fs.FileInfo) (io.ReadCloser, error) {
	return f.Open(name)
}

func (f documents) Create(name string, _ fs.FileMode) (savefs.File, error) {
	fd, err := f.d.Create(path.Clean(name))
	if err != nil {
		return nil, fail("create", name, err)
	}
	return newFile("create", name, fd)
}

func newFile(op, name string, fd int32) (savedFile, error) {
	if fd < 0 || fd > math.MaxInt32 {
		return savedFile{}, fail(op, name, fmt.Errorf("mobile: invalid file descriptor %d", fd))
	}
	fh := os.NewFile(uintptr(fd), name)
	if fh == nil {
		return savedFile{}, fail(op, name, errors.New("mobile: invalid file descriptor"))
	}
	return savedFile{fh}, nil
}

// savedFile is a file of a provider: a descriptor of a regular file, or a
// pipe the provider reads, which cannot be flushed from here.
type savedFile struct{ *os.File }

func (s savedFile) Sync() error {
	err := s.File.Sync()
	if errors.Is(err, syscall.EINVAL) {
		return nil
	}
	return err
}

func (f documents) Mkdir(name string, _ fs.FileMode) error {
	if err := f.d.CreateFolder(path.Clean(name)); err != nil {
		return fail("mkdir", name, err)
	}
	return nil
}

func (f documents) MkdirAll(name string, perm fs.FileMode) error {
	name = path.Clean(name)
	fi, err := f.Lstat(name)
	switch {
	case err == nil && fi.IsDir():
		return nil
	case err == nil:
		return &fs.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := f.MkdirAll(path.Dir(name), perm); err != nil {
		return err
	}
	return f.Mkdir(name, perm)
}

func (f documents) Rename(oldName, newName string) error {
	oldName, newName = path.Clean(oldName), path.Clean(newName)
	if path.Dir(oldName) != path.Dir(newName) {
		return fail("rename", oldName, errors.New("mobile: a rename stays within one folder"))
	}
	if err := f.d.Rename(oldName, newName); err != nil {
		return fail("rename", oldName, err)
	}
	return nil
}

func (f documents) Remove(name string) error {
	if err := f.d.Delete(path.Clean(name)); err != nil {
		return fail("remove", name, err)
	}
	return nil
}

// RemoveAll deletes the content of a folder first: some providers refuse to
// delete a folder that is not empty.
func (f documents) RemoveAll(name string) error {
	name = path.Clean(name)
	if name == "/" {
		return fail("remove", name, errors.New("mobile: the authorised folder is never removed"))
	}
	fi, err := f.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.removeTree(name, fi.IsDir())
}

func (f documents) removeTree(name string, folder bool) error {
	if folder {
		entries, err := f.ReadDir(name)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := f.removeTree(path.Join(name, e.Name()), e.IsDir()); err != nil {
				return err
			}
		}
	}
	return f.Remove(name)
}

func (f documents) Readlink(name string) (string, error) {
	return "", fail("readlink", name, errUnsupported)
}

func (f documents) Symlink(_, name string) error { return fail("symlink", name, errUnsupported) }

// SyncDir does nothing: a provider has no such operation and decides alone
// when its folders reach the disk.
func (f documents) SyncDir(string) error { return nil }

func (f documents) EvalSymlinks(name string) (string, error) {
	if _, err := f.Lstat(name); err != nil {
		return "", err
	}
	return path.Clean(name), nil
}
