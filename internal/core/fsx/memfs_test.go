package fsx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// memFS is a file system in memory that knows what reached the disk: the
// content of a file at its last Sync, the entries of a folder at its last
// SyncDir. It notes its operations and can cut the power before any of them.
type memFS struct {
	root *memNode
	// foreign makes Native false.
	foreign bool
	log     []memOp
	// cutAt is the number, from 1, of the operation the power is cut before;
	// 0 never cuts.
	cutAt int
	dead  bool
	// before sees each operation before it is carried out.
	before func(memOp)
	// syncDirErr gives the error of the n-th SyncDir, from 1.
	syncDirErr func(n int) error
	syncDirs   int
}

// memOp is one operation; to is set for a rename only.
type memOp struct{ op, name, to string }

type memNode struct {
	folder bool
	data   []byte
	synced []byte // content on the disk
	kids   map[string]*memNode
	// past holds the entries on the disk, then the entries after each change
	// made since: a power cut may keep any of them.
	past []map[string]*memNode
}

// errPowerCut is a disk failure: nothing goes on, nor is reported, after it.
var errPowerCut = fmt.Errorf("memfs: power cut: %w", syscall.EIO)

func newFolder() *memNode {
	return &memNode{folder: true, kids: map[string]*memNode{}, past: []map[string]*memNode{{}}}
}

func newMemFS() *memFS { return &memFS{root: newFolder()} }

func (n *memNode) change(f func(kids map[string]*memNode)) {
	f(n.kids)
	n.past = append(n.past, maps.Clone(n.kids))
}

// flushed reports whether n is on the disk as it is; deep includes what it
// holds.
func (n *memNode) flushed(deep bool) bool {
	if !n.folder {
		return bytes.Equal(n.data, n.synced)
	}
	if len(n.past) > 1 {
		return false
	}
	if deep {
		for _, k := range n.kids {
			if !k.flushed(true) {
				return false
			}
		}
	}
	return true
}

// afterCut returns the file system found after a power cut. pick chooses,
// among n states of a folder or a file, from the one on the disk (0) to the
// current one (n-1), the one that is found.
func (m *memFS) afterCut(pick func(n int) int) *memFS {
	seen := map[*memNode]*memNode{}
	var found func(n *memNode) *memNode
	found = func(n *memNode) *memNode {
		if out, ok := seen[n]; ok {
			return out
		}
		out := &memNode{folder: n.folder}
		seen[n] = out
		if n.folder {
			out.kids = map[string]*memNode{}
			kids := n.past[pick(len(n.past))]
			for _, name := range slices.Sorted(maps.Keys(kids)) {
				out.kids[name] = found(kids[name])
			}
			out.past = []map[string]*memNode{maps.Clone(out.kids)}
			return out
		}
		states := [][]byte{n.synced}
		if !n.flushed(false) {
			states = append(states, n.data[:len(n.data)/2], n.data)
		}
		out.data = slices.Clone(states[pick(len(states))])
		out.synced = slices.Clone(out.data)
		return out
	}
	return &memFS{root: found(m.root), foreign: m.foreign}
}

func (m *memFS) node(name string) *memNode {
	n := m.root
	for part := range strings.SplitSeq(filepath.ToSlash(filepath.Clean(name)), "/") {
		if part == "" {
			continue
		}
		if n == nil || !n.folder {
			return nil
		}
		n = n.kids[part]
	}
	return n
}

func (m *memFS) do(op, name, to string) error {
	if m.dead {
		return errPowerCut
	}
	o := memOp{op, filepath.Clean(name), to}
	if len(m.log)+1 == m.cutAt {
		m.dead = true
		return errPowerCut
	}
	m.log = append(m.log, o)
	if m.before != nil {
		m.before(o)
	}
	return nil
}

func (m *memFS) count(op string) int {
	n := 0
	for _, o := range m.log {
		if o.op == op {
			n++
		}
	}
	return n
}

func absent(op, name string) error { return &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist} }

type memInfo struct {
	name string
	n    *memNode
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return int64(len(i.n.data)) }
func (i memInfo) IsDir() bool        { return i.n.folder }
func (i memInfo) ModTime() time.Time { return time.Time{} }
func (i memInfo) Sys() any           { return nil }
func (i memInfo) Mode() fs.FileMode {
	if i.n.folder {
		return fs.ModeDir | 0o755
	}
	return 0o644
}

func (m *memFS) Native() bool { return !m.foreign }

func (m *memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if m.dead {
		return nil, errPowerCut
	}
	n := m.node(name)
	if n == nil || !n.folder {
		return nil, absent("readdir", name)
	}
	var out []fs.DirEntry
	for k, v := range n.kids {
		out = append(out, fs.FileInfoToDirEntry(memInfo{k, v}))
	}
	savefs.SortEntries(out)
	return out, nil
}

func (m *memFS) Lstat(name string) (fs.FileInfo, error) {
	if m.dead {
		return nil, errPowerCut
	}
	n := m.node(name)
	if n == nil {
		return nil, absent("lstat", name)
	}
	return memInfo{filepath.Base(name), n}, nil
}

func (m *memFS) Stat(name string) (fs.FileInfo, error) { return m.Lstat(name) }

func (m *memFS) Open(name string) (io.ReadCloser, error) {
	if m.dead {
		return nil, errPowerCut
	}
	n := m.node(name)
	if n == nil || n.folder {
		return nil, absent("open", name)
	}
	return io.NopCloser(bytes.NewReader(slices.Clone(n.data))), nil
}

func (m *memFS) OpenSame(name string, _ fs.FileInfo) (io.ReadCloser, error) { return m.Open(name) }

// add creates an entry that must not exist yet.
func (m *memFS) add(op, name string, n *memNode) error {
	parent := m.node(filepath.Dir(name))
	if parent == nil || !parent.folder {
		return absent(op, name)
	}
	if m.node(name) != nil {
		return &fs.PathError{Op: op, Path: name, Err: fs.ErrExist}
	}
	parent.change(func(kids map[string]*memNode) { kids[filepath.Base(name)] = n })
	return nil
}

func (m *memFS) Create(name string, _ fs.FileMode) (savefs.File, error) {
	if err := m.do("create", name, ""); err != nil {
		return nil, err
	}
	n := &memNode{}
	if err := m.add("create", name, n); err != nil {
		return nil, err
	}
	return &memFile{m, n, name}, nil
}

func (m *memFS) Mkdir(name string, _ fs.FileMode) error {
	if err := m.do("mkdir", name, ""); err != nil {
		return err
	}
	return m.add("mkdir", name, newFolder())
}

func (m *memFS) MkdirAll(name string, perm fs.FileMode) error {
	if m.dead {
		return errPowerCut
	}
	if n := m.node(name); n != nil && n.folder {
		return nil
	}
	if err := m.MkdirAll(filepath.Dir(name), perm); err != nil {
		return err
	}
	return m.Mkdir(name, perm)
}

func (m *memFS) Rename(oldName, newName string) error {
	if err := m.do("rename", oldName, filepath.Clean(newName)); err != nil {
		return err
	}
	n, from, to := m.node(oldName), m.node(filepath.Dir(oldName)), m.node(filepath.Dir(newName))
	if n == nil || to == nil {
		return absent("rename", oldName)
	}
	if there := m.node(newName); there != nil && (there.folder || m.foreign) {
		return &fs.PathError{Op: "rename", Path: newName, Err: fs.ErrExist}
	}
	if from == to {
		from.change(func(kids map[string]*memNode) {
			delete(kids, filepath.Base(oldName))
			kids[filepath.Base(newName)] = n
		})
		return nil
	}
	to.change(func(kids map[string]*memNode) { kids[filepath.Base(newName)] = n })
	from.change(func(kids map[string]*memNode) { delete(kids, filepath.Base(oldName)) })
	return nil
}

func (m *memFS) Remove(name string) error {
	if err := m.do("remove", name, ""); err != nil {
		return err
	}
	n := m.node(name)
	if n == nil {
		return absent("remove", name)
	}
	if len(n.kids) > 0 {
		return errors.New("memfs: the folder is not empty")
	}
	m.node(filepath.Dir(name)).change(func(kids map[string]*memNode) { delete(kids, filepath.Base(name)) })
	return nil
}

func (m *memFS) RemoveAll(name string) error {
	n := m.node(name)
	if n == nil {
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(n.kids)) {
		if err := m.RemoveAll(filepath.Join(name, k)); err != nil {
			return err
		}
	}
	return m.Remove(name)
}

func (m *memFS) Readlink(name string) (string, error) { return "", absent("readlink", name) }
func (m *memFS) Symlink(_, name string) error         { return absent("symlink", name) }

func (m *memFS) EvalSymlinks(name string) (string, error) {
	if _, err := m.Lstat(name); err != nil {
		return "", err
	}
	return filepath.Clean(name), nil
}

func (m *memFS) SyncDir(name string) error {
	if err := m.do("syncdir", name, ""); err != nil {
		return err
	}
	m.syncDirs++
	if m.syncDirErr != nil {
		if err := m.syncDirErr(m.syncDirs); err != nil {
			return &fs.PathError{Op: "sync", Path: name, Err: err}
		}
	}
	n := m.node(name)
	if n == nil || !n.folder {
		return absent("syncdir", name)
	}
	n.past = []map[string]*memNode{maps.Clone(n.kids)}
	return nil
}

type memFile struct {
	m    *memFS
	n    *memNode
	name string
}

func (f *memFile) Write(b []byte) (int, error) {
	if err := f.m.do("write", f.name, ""); err != nil {
		return 0, err
	}
	f.n.data = append(f.n.data, b...)
	return len(b), nil
}

func (f *memFile) Sync() error {
	if err := f.m.do("sync", f.name, ""); err != nil {
		return err
	}
	f.n.synced = slices.Clone(f.n.data)
	return nil
}

func (f *memFile) Close() error { return nil }

// put writes files under dir and flushes everything, without a trace.
func (m *memFS) put(dir string, files map[string]string) error {
	if err := m.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := m.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := m.Create(p, 0o644)
		if err != nil {
			return err
		}
		if _, err := f.Write([]byte(content)); err != nil {
			return err
		}
	}
	*m = *m.afterCut(func(n int) int { return n - 1 })
	return nil
}

// files returns the content of every file under dir, by '/' path.
func (m *memFS) files(dir string) map[string]string {
	out := map[string]string{}
	var walk func(rel string, n *memNode)
	walk = func(rel string, n *memNode) {
		if !n.folder {
			out[rel] = string(n.data)
		}
		for name, k := range n.kids {
			walk(strings.TrimPrefix(rel+"/"+name, "/"), k)
		}
	}
	if n := m.node(dir); n != nil {
		walk("", n)
	}
	return out
}
