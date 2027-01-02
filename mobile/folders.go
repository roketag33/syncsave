package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// Roles of a folder the player authorised for an emulator.
const (
	// RoleSaves is the folder of its saves, or the one of its games when it
	// keeps its saves beside them.
	RoleSaves = "saves"
	// RoleGames is the folder of its games, read for their hash only.
	RoleGames = "games"
)

// folders is the driver of the detection over the folders the player
// authorised (story 10.4): the one of an emulator and a role is
// "/<emulator>/<role>". It only reads (E10-REQ-34); saveFiles writes.
//
// The listings are kept from begin to the next one: detection asks for the
// same folder many times, and a provider answers slowly.
type folders struct {
	mu       sync.Mutex
	mounts   map[string]Documents
	ctx      context.Context
	listings map[string]listing
}

type listing struct {
	entries []fs.DirEntry
	err     error
}

func newFolders() *folders {
	return &folders{mounts: map[string]Documents{}, ctx: context.Background(), listings: map[string]listing{}}
}

var (
	errReadOnly      = errors.New("mobile: the authorised folders are only read")
	errNotAuthorised = errors.New("mobile: no access to this folder")
)

func mountOf(app, role string) string { return "/" + app + "/" + role }

// mount puts the folder of an emulator in place, or takes it away when d is
// nil, and returns the one it replaces.
func (f *folders) mount(app, role string, d Documents) Documents {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := mountOf(app, role)
	old := f.mounts[at]
	delete(f.mounts, at)
	if d != nil {
		f.mounts[at] = d
	}
	f.listings = map[string]listing{}
	return old
}

// begin starts an operation: it reads the folders again, until ctx ends.
func (f *folders) begin(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ctx, f.listings = ctx, map[string]listing{}
}

// resume goes on with the listings of the last operation, until ctx ends: the
// pictures are where it just looked.
func (f *folders) resume(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ctx = ctx
}

// resolve returns the documents that hold name and its path in them, while
// the operation goes on.
func (f *folders) resolve(name string) (Documents, string, context.Context, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.ctx.Err(); err != nil {
		return nil, "", nil, err
	}
	d, _, rest, err := f.at(name)
	return d, rest, f.ctx, err
}

// at returns the documents that hold name, their role and the path of name in
// them. f.mu is held.
func (f *folders) at(name string) (d Documents, role, rest string, err error) {
	parts := strings.SplitN(strings.TrimPrefix(path.Clean(name), "/"), "/", 3)
	if len(parts) < 2 {
		return nil, "", "", errNotAuthorised
	}
	d, ok := f.mounts[mountOf(parts[0], parts[1])]
	if !ok {
		return nil, "", "", errNotAuthorised
	}
	rest = "/"
	if len(parts) == 3 {
		rest += parts[2]
	}
	return d, parts[1], rest, nil
}

func (f *folders) Native() bool { return false }

func (f *folders) ReadDir(name string) ([]fs.DirEntry, error) {
	name = path.Clean(name)
	d, at, ctx, err := f.resolve(name)
	if err != nil {
		return nil, fail("list", name, err)
	}
	f.mu.Lock()
	l, ok := f.listings[name]
	f.mu.Unlock()
	if !ok {
		l.entries, l.err = documents{d}.ReadDir(at)
		f.mu.Lock()
		if f.ctx == ctx {
			f.listings[name] = l
		}
		f.mu.Unlock()
	}
	return l.entries, l.err
}

// Lstat reads the folder above name, as documents.Lstat does.
func (f *folders) Lstat(name string) (fs.FileInfo, error) {
	name = path.Clean(name)
	_, at, _, err := f.resolve(name)
	if err != nil {
		return nil, fail("stat", name, err)
	}
	if at == "/" {
		if _, err := f.ReadDir(name); err != nil {
			return nil, err
		}
		return info{name: path.Base(name), folder: true}, nil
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

func (f *folders) Stat(name string) (fs.FileInfo, error) { return f.Lstat(name) }

func (f *folders) Open(name string) (io.ReadCloser, error) {
	d, at, ctx, err := f.resolve(name)
	if err != nil {
		return nil, fail("open", name, err)
	}
	r, err := documents{d}.Open(at)
	if err != nil {
		return nil, err
	}
	file, ok := r.(savedFile)
	if !ok {
		return r, nil
	}
	return openFile{file.File, ctx}, nil
}

func (f *folders) OpenSame(name string, _ fs.FileInfo) (io.ReadCloser, error) { return f.Open(name) }

// openFile is a file that stops being read when the operation is given up.
type openFile struct {
	*os.File
	ctx context.Context
}

func (o openFile) Read(p []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	return o.File.Read(p)
}

func (o openFile) ReadAt(p []byte, off int64) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	return o.File.ReadAt(p, off)
}

// WriteTo hides the one of os.File, which would read to the end at once.
func (o openFile) WriteTo(w io.Writer) (int64, error) {
	return io.Copy(w, struct{ io.Reader }{o})
}

func (f *folders) EvalSymlinks(name string) (string, error) {
	if _, err := f.Lstat(name); err != nil {
		return "", err
	}
	return path.Clean(name), nil
}

// identify names the document behind a path, the same whichever authorised
// folder leads to it.
func (f *folders) identify(name string) (string, error) {
	d, at, _, err := f.resolve(name)
	if err != nil {
		return "", err
	}
	return d.Identify(at)
}

func (f *folders) Create(name string, _ fs.FileMode) (savefs.File, error) {
	return nil, fail("create", name, errReadOnly)
}
func (f *folders) Mkdir(name string, _ fs.FileMode) error    { return fail("mkdir", name, errReadOnly) }
func (f *folders) MkdirAll(name string, _ fs.FileMode) error { return fail("mkdir", name, errReadOnly) }
func (f *folders) Rename(name, _ string) error               { return fail("rename", name, errReadOnly) }
func (f *folders) Remove(name string) error                  { return fail("remove", name, errReadOnly) }
func (f *folders) RemoveAll(name string) error               { return fail("remove", name, errReadOnly) }
func (f *folders) Readlink(name string) (string, error) {
	return "", fail("readlink", name, errUnsupported)
}
func (f *folders) Symlink(_, name string) error { return fail("symlink", name, errReadOnly) }
func (f *folders) SyncDir(string) error         { return nil }

// romCacheFile keeps the hashes of the ROMs already read, in the private
// storage: Android stops applications often, and reading the games of a
// console again takes long.
const romCacheFile = "rom-hashes.json"

// romCacheMax bounds the hashes kept: past it, the cache starts again.
const romCacheMax = 8192

// romHashes caches the hash of a ROM by its document and its rule, while its
// size and the date its provider gives stay the same. AD-05 allows that date
// here: it only spares a reading, and never decides on a save. A ROM without
// a size or a date is read each time.
type romHashes struct {
	fs   *folders
	file string
	// read counts the ROMs hashed since the start of the operation, those of
	// the cache included.
	read atomic.Int64

	mu      sync.Mutex
	known   map[string]romHash
	changed bool
}

type romHash struct {
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Hash     string `json:"hash"`
}

func newROMHashes(f *folders, dir string) *romHashes {
	c := &romHashes{fs: f, file: filepath.Join(dir, romCacheFile), known: map[string]romHash{}}
	if raw, err := os.ReadFile(c.file); err == nil && json.Unmarshal(raw, &c.known) != nil {
		c.known = map[string]romHash{}
	}
	return c
}

// hash is detect.Env.HashROM.
func (c *romHashes) hash(rule, p string) (string, error) {
	defer c.read.Add(1)
	file := p
	if archive, _, ok := romhash.SplitArchive(p); ok {
		if _, err := c.fs.Lstat(p); err != nil {
			file = archive
		}
	}
	key, now := "", romHash{Size: -1}
	if fi, err := c.fs.Lstat(file); err == nil {
		now.Size = fi.Size()
		now.Modified, _ = fi.Sys().(int64)
	}
	if id, err := c.fs.identify(file); err == nil && id != "" && now.Size >= 0 && now.Modified > 0 {
		key = rule + "|" + id + "|" + strings.TrimPrefix(p, file)
		c.mu.Lock()
		k, ok := c.known[key]
		c.mu.Unlock()
		if ok && k.Size == now.Size && k.Modified == now.Modified {
			return k.Hash, nil
		}
	}
	h, err := romhash.FileOn(c.fs, rule, p)
	if err != nil || key == "" {
		return h, err
	}
	now.Hash = h
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.known) >= romCacheMax {
		clear(c.known)
	}
	c.known[key], c.changed = now, true
	return h, nil
}

// save writes the cache; a failure only costs a reading.
func (c *romHashes) save() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.changed {
		return
	}
	if raw, err := json.Marshal(c.known); err == nil && state.WriteFileAtomic(c.file, raw) == nil {
		c.changed = false
	}
}
