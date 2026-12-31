package mobile

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// saveFiles measures and writes the saves in the folders the player
// authorised (story 10.2). Unlike folders:
//
//   - it reads the folder each time: a write never relies on a listing kept;
//   - it goes on when the operation is given up: a write once begun ends;
//   - it writes, in the folders of the saves only, and there nothing but the
//     save the Core writes and its temporary neighbours (allowed). That folder
//     may hold every game of the player: whatever the Core asks for, no other
//     file is created, renamed or deleted.
type saveFiles struct{ f *folders }

var errOutside = errors.New("mobile: only a save and its temporary neighbours are written")

func (s saveFiles) read(op, name string) (documents, string, error) {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	d, _, at, err := s.f.at(name)
	if err != nil {
		return documents{}, "", fail(op, name, err)
	}
	return documents{d}, at, nil
}

// write runs do on the documents of name, and drops the listings kept.
func (s saveFiles) write(op, name string, allowed bool, do func(d documents, at string) error) error {
	s.f.mu.Lock()
	d, role, at, err := s.f.at(name)
	s.f.mu.Unlock()
	switch {
	case err != nil:
		return fail(op, name, err)
	case role != RoleSaves:
		return fail(op, name, errReadOnly)
	case !allowed:
		return fail(op, name, errOutside)
	}
	defer func() {
		s.f.mu.Lock()
		s.f.listings = map[string]listing{}
		s.f.mu.Unlock()
	}()
	return do(documents{d}, at)
}

// temporary reports whether name is a temporary neighbour of a save, or
// inside one.
func temporary(name string) bool {
	for _, part := range strings.Split(path.Clean(name), "/") {
		if _, ok := fsx.SiblingOf(part); ok {
			return true
		}
	}
	return false
}

// movable reports whether a rename takes a save aside, or puts one in place:
// both names are of one save, and one of them at least is temporary.
func movable(from, to string) bool {
	from, to = path.Clean(from), path.Clean(to)
	if path.Dir(from) != path.Dir(to) {
		return false
	}
	if temporary(path.Dir(from)) {
		return true
	}
	a, b := path.Base(from), path.Base(to)
	ofA, asideA := fsx.SiblingOf(a)
	ofB, asideB := fsx.SiblingOf(b)
	switch {
	case asideA && asideB:
		return ofA == ofB
	case asideA:
		return ofA == b && !scope.Denied(b)
	case asideB:
		return ofB == a && !scope.Denied(a)
	}
	return false
}

func (s saveFiles) Native() bool { return false }

func (s saveFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	d, at, err := s.read("list", name)
	if err != nil {
		return nil, err
	}
	return d.ReadDir(at)
}

func (s saveFiles) Lstat(name string) (fs.FileInfo, error) {
	d, at, err := s.read("stat", name)
	if err != nil {
		return nil, err
	}
	return d.Lstat(at)
}

func (s saveFiles) Stat(name string) (fs.FileInfo, error) { return s.Lstat(name) }

func (s saveFiles) Open(name string) (io.ReadCloser, error) {
	d, at, err := s.read("open", name)
	if err != nil {
		return nil, err
	}
	return d.Open(at)
}

func (s saveFiles) OpenSame(name string, _ fs.FileInfo) (io.ReadCloser, error) { return s.Open(name) }

func (s saveFiles) EvalSymlinks(name string) (string, error) {
	if _, err := s.Lstat(name); err != nil {
		return "", err
	}
	return path.Clean(name), nil
}

func (s saveFiles) Create(name string, perm fs.FileMode) (savefs.File, error) {
	var out savefs.File
	err := s.write("create", name, temporary(name), func(d documents, at string) error {
		f, err := d.Create(at, perm)
		out = f
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s saveFiles) Mkdir(name string, perm fs.FileMode) error {
	return s.write("mkdir", name, temporary(name), func(d documents, at string) error { return d.Mkdir(at, perm) })
}

func (s saveFiles) MkdirAll(name string, perm fs.FileMode) error {
	if fi, err := s.Lstat(name); err == nil && fi.IsDir() {
		return nil
	}
	return s.write("mkdir", name, temporary(name), func(d documents, at string) error { return d.MkdirAll(at, perm) })
}

func (s saveFiles) Rename(oldName, newName string) error {
	return s.write("rename", oldName, movable(oldName, newName), func(d documents, at string) error {
		return d.Rename(at, path.Join(path.Dir(at), path.Base(newName)))
	})
}

func (s saveFiles) Remove(name string) error {
	return s.write("remove", name, temporary(name), func(d documents, at string) error { return d.Remove(at) })
}

func (s saveFiles) RemoveAll(name string) error {
	return s.write("remove", name, temporary(name), func(d documents, at string) error { return d.RemoveAll(at) })
}

func (s saveFiles) Readlink(name string) (string, error) {
	return "", fail("readlink", name, errUnsupported)
}
func (s saveFiles) Symlink(_, name string) error { return fail("symlink", name, errUnsupported) }
func (s saveFiles) SyncDir(string) error         { return nil }
