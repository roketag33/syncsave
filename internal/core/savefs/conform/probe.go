// Package conform is the conformance suite of the drivers of package savefs
// (story 10.1): the same checks run on the file system in the tests of the
// Core, and on a documents provider in the tests of the Android
// application. It holds invented saves only.
package conform

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// Event is a moment of a write where it can be cut: before an operation,
// after it, or halfway through a write of bytes.
type Event struct {
	// N counts the events of a Probe from 1.
	N     int
	Op    string // create, write, sync, close, mkdir, rename, remove, syncdir
	Name  string
	Phase string // before, half, after
}

// errInjected is the error of an operation that a Probe made fail.
var errInjected = errors.New("conform: injected failure")

// Probe observes the operations of a driver and can make one fail, or stop
// the driver for good as the death of the process would.
type Probe struct {
	inner savefs.FS
	// OnEvent, when it returns an error, makes the operation fail: not
	// carried out for "before", cut halfway for "half", carried out but
	// reported as failed for "after".
	OnEvent func(Event) error
	// Crash turns the first failure into the death of the driver: every
	// later operation fails, the reads included.
	Crash bool
	// Emulated hides that the inner driver is Native: the Core then follows
	// on the file system the path it follows on a documents provider.
	Emulated bool

	mu     sync.Mutex
	events int
	dead   bool
	opened []string
}

// NewProbe returns a Probe over fsys.
func NewProbe(fsys savefs.FS) *Probe { return &Probe{inner: fsys} }

// Events returns the number of events so far.
func (p *Probe) Events() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.events
}

// Opened returns the names opened to be read.
func (p *Probe) Opened() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.opened...)
}

func (p *Probe) event(op, name, phase string) error {
	p.mu.Lock()
	if p.dead {
		p.mu.Unlock()
		return errInjected
	}
	p.events++
	e := Event{N: p.events, Op: op, Name: name, Phase: phase}
	p.mu.Unlock()
	if p.OnEvent == nil {
		return nil
	}
	err := p.OnEvent(e)
	if err != nil && p.Crash {
		p.mu.Lock()
		p.dead = true
		p.mu.Unlock()
	}
	return err
}

func (p *Probe) alive() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dead {
		return errInjected
	}
	return nil
}

func (p *Probe) do(op, name string, run func() error) error {
	if err := p.event(op, name, "before"); err != nil {
		return err
	}
	if err := run(); err != nil {
		return err
	}
	return p.event(op, name, "after")
}

// Native implements savefs.FS.
func (p *Probe) Native() bool { return p.inner.Native() && !p.Emulated }

// ReadDir implements savefs.FS.
func (p *Probe) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := p.alive(); err != nil {
		return nil, err
	}
	return p.inner.ReadDir(name)
}

// Lstat implements savefs.FS.
func (p *Probe) Lstat(name string) (fs.FileInfo, error) {
	if err := p.alive(); err != nil {
		return nil, err
	}
	return p.inner.Lstat(name)
}

// Stat implements savefs.FS.
func (p *Probe) Stat(name string) (fs.FileInfo, error) {
	if err := p.alive(); err != nil {
		return nil, err
	}
	return p.inner.Stat(name)
}

func (p *Probe) read(name string) error {
	if err := p.alive(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.opened = append(p.opened, name)
	return nil
}

// Open implements savefs.FS.
func (p *Probe) Open(name string) (io.ReadCloser, error) {
	if err := p.read(name); err != nil {
		return nil, err
	}
	return p.inner.Open(name)
}

// OpenSame implements savefs.FS.
func (p *Probe) OpenSame(name string, seen fs.FileInfo) (io.ReadCloser, error) {
	if err := p.read(name); err != nil {
		return nil, err
	}
	return p.inner.OpenSame(name, seen)
}

// Create implements savefs.FS.
func (p *Probe) Create(name string, perm fs.FileMode) (savefs.File, error) {
	if err := p.event("create", name, "before"); err != nil {
		return nil, err
	}
	f, err := p.inner.Create(name, perm)
	if err != nil {
		return nil, err
	}
	if err := p.event("create", name, "after"); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &probeFile{p: p, f: f, name: name}, nil
}

// Mkdir implements savefs.FS.
func (p *Probe) Mkdir(name string, perm fs.FileMode) error {
	return p.do("mkdir", name, func() error { return p.inner.Mkdir(name, perm) })
}

// MkdirAll implements savefs.FS, one Mkdir at a time.
func (p *Probe) MkdirAll(name string, perm fs.FileMode) error {
	fi, err := p.Lstat(name)
	switch {
	case err == nil && fi.IsDir():
		return nil
	case err == nil:
		return fs.ErrExist
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if err := p.MkdirAll(filepath.Dir(name), perm); err != nil {
		return err
	}
	return p.Mkdir(name, perm)
}

// Rename implements savefs.FS.
func (p *Probe) Rename(oldName, newName string) error {
	if !p.Native() && filepath.Dir(oldName) != filepath.Dir(newName) {
		return errors.New("conform: a rename stays within one folder")
	}
	return p.do("rename", oldName, func() error { return p.inner.Rename(oldName, newName) })
}

// Remove implements savefs.FS.
func (p *Probe) Remove(name string) error {
	return p.do("remove", name, func() error { return p.inner.Remove(name) })
}

// RemoveAll implements savefs.FS, one Remove at a time.
func (p *Probe) RemoveAll(name string) error {
	fi, err := p.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		entries, err := p.ReadDir(name)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := p.RemoveAll(filepath.Join(name, e.Name())); err != nil {
				return err
			}
		}
	}
	return p.Remove(name)
}

// Readlink implements savefs.FS.
func (p *Probe) Readlink(name string) (string, error) { return p.inner.Readlink(name) }

// Symlink implements savefs.FS.
func (p *Probe) Symlink(target, name string) error { return p.inner.Symlink(target, name) }

// SyncDir implements savefs.FS.
func (p *Probe) SyncDir(name string) error {
	return p.do("syncdir", name, func() error { return p.inner.SyncDir(name) })
}

// EvalSymlinks implements savefs.FS.
func (p *Probe) EvalSymlinks(name string) (string, error) { return p.inner.EvalSymlinks(name) }

type probeFile struct {
	p    *Probe
	f    savefs.File
	name string
}

func (f *probeFile) Write(b []byte) (int, error) {
	if err := f.p.event("write", f.name, "before"); err != nil {
		return 0, err
	}
	half, err := f.f.Write(b[:len(b)/2])
	if err != nil {
		return half, err
	}
	if err := f.p.event("write", f.name, "half"); err != nil {
		return half, err
	}
	n, err := f.f.Write(b[len(b)/2:])
	return half + n, err
}

func (f *probeFile) Sync() error { return f.p.do("sync", f.name, f.f.Sync) }

func (f *probeFile) Close() error {
	// The descriptor is closed whatever is injected.
	err := f.f.Close()
	if injected := f.p.event("close", f.name, "after"); injected != nil {
		return injected
	}
	return err
}
