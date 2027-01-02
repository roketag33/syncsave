package daemon

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// macOS holds the system call that opens a folder of the player (Documents,
// Desktop, Downloads, another disk) until they answer whether SyncSave may read
// it, minutes or hours later. Every detection of a Mac therefore reads through
// a folderGate, which stops waiting: the pass is put off as a whole, before it
// decided, wrote or sent anything, and starts again once the player answered
// (Tick). A folder that waits is never taken for an empty one (INV-3).

// CodeFolderWaiting: macOS waits for the player to answer whether a folder may
// be read; the operation did nothing, and the Daemon goes on by itself after
// the answer.
const CodeFolderWaiting = "folder_access_waiting"

// FolderAccessWaiting is the folder_access of a status or of a scan while the
// system waits for that answer.
const FolderAccessWaiting = "waiting"

// folderPatience is how long one read may take before it counts as waiting for
// the player. A disk that wakes up may take longer: the pass is then only late.
const folderPatience = time.Second

// slowPatience is the same for a folder that already answered late once: a
// slow disk must not put every pass off for ever.
const slowPatience = 30 * time.Second

var errFolderWaiting = errors.New("daemon: the system waits for the player before it shows this folder")

func folderWaiting() *OpError {
	return opErr(CodeFolderWaiting, "your Mac waits for your answer: allow SyncSave to read your saves; nothing was changed")
}

// isFolderWaiting reports whether err puts a pass off until the player answers.
func isFolderWaiting(err error) bool {
	var oe *OpError
	return errors.As(err, &oe) && oe.Code == CodeFolderWaiting
}

// folderGate is the file system of the detections of a Mac. A read that lasts
// goes on alone; until it ends, every other one fails at once, so that one
// question of the system holds one thread and never the lock of Ops. Writes do
// not go through it: they only follow a detection that read their folder.
type folderGate struct {
	savefs.FS
	patience time.Duration

	mu sync.Mutex
	// pending counts the reads the system still holds.
	pending int
	// missed: a read failed for that reason since the last begin.
	missed bool
	// answered holds the names whose read came late: the system has nothing
	// left to ask there, so what is slow is the disk, and it gets slowPatience.
	answered map[string]bool
}

// begin starts a detection, whose reads tell then whether one was missed.
func (g *folderGate) begin() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.missed = false
}

func (g *folderGate) incomplete() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.missed
}

func (g *folderGate) waiting() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pending > 0
}

// throughGate runs read, and stops waiting for it after the patience of g; late
// then receives what nobody waits for any more.
func throughGate[T any](g *folderGate, name string, read func() (T, error), late func(T)) (T, error) {
	var zero T
	g.mu.Lock()
	if g.pending > 0 {
		g.missed = true
		g.mu.Unlock()
		return zero, errFolderWaiting
	}
	patience := g.patience
	if g.answered[name] {
		patience = slowPatience
	}
	g.mu.Unlock()
	type answer struct {
		value T
		err   error
	}
	done := make(chan answer, 1)
	left := false // under g.mu
	go func() {
		v, err := read()
		g.mu.Lock()
		defer g.mu.Unlock()
		if !left {
			done <- answer{v, err}
			return
		}
		g.pending--
		if g.answered == nil {
			g.answered = map[string]bool{}
		}
		g.answered[name] = true
		if err == nil && late != nil {
			late(v)
		}
	}()
	t := time.NewTimer(patience)
	defer t.Stop()
	select {
	case a := <-done:
		return a.value, a.err
	case <-t.C:
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case a := <-done: // just in time
		return a.value, a.err
	default:
	}
	left = true
	g.pending++
	g.missed = true
	return zero, errFolderWaiting
}

func (g *folderGate) ReadDir(name string) ([]fs.DirEntry, error) {
	return throughGate(g, name, func() ([]fs.DirEntry, error) { return g.FS.ReadDir(name) }, nil)
}

func (g *folderGate) Lstat(name string) (fs.FileInfo, error) {
	return throughGate(g, name, func() (fs.FileInfo, error) { return g.FS.Lstat(name) }, nil)
}

func (g *folderGate) Stat(name string) (fs.FileInfo, error) {
	return throughGate(g, name, func() (fs.FileInfo, error) { return g.FS.Stat(name) }, nil)
}

func (g *folderGate) Open(name string) (io.ReadCloser, error) {
	return throughGate(g, name, func() (io.ReadCloser, error) { return g.FS.Open(name) }, func(r io.ReadCloser) { _ = r.Close() })
}

func (g *folderGate) OpenSame(name string, seen fs.FileInfo) (io.ReadCloser, error) {
	return throughGate(g, name, func() (io.ReadCloser, error) { return g.FS.OpenSame(name, seen) }, func(r io.ReadCloser) { _ = r.Close() })
}

func (g *folderGate) Readlink(name string) (string, error) {
	return throughGate(g, name, func() (string, error) { return g.FS.Readlink(name) }, nil)
}

func (g *folderGate) EvalSymlinks(name string) (string, error) {
	return throughGate(g, name, func() (string, error) { return g.FS.EvalSymlinks(name) }, nil)
}

// hashROM is hash, once the system opens the ROM: a link may lead to another
// folder than the one that was listed.
func (g *folderGate) hashROM(hash func(rule, path string) (string, error)) func(rule, path string) (string, error) {
	return func(rule, path string) (string, error) {
		file := path
		if archive, _, ok := romhash.SplitArchive(path); ok {
			file = archive
		}
		if r, err := g.Open(file); err == nil {
			_ = r.Close()
		} else if errors.Is(err, errFolderWaiting) {
			return "", err
		}
		return hash(rule, path)
	}
}

// detectFS is the file system detection reads through.
func (o *Ops) detectFS() savefs.FS {
	if o.access != nil {
		return o.access
	}
	return savefs.Or(o.cfg.FS)
}

// detectGated is detect.Detect. On a Mac whose system waits for the player, it
// fails with CodeFolderWaiting instead of a result that lacks what was not
// read. What it found, and the folders of the Bindings, are opened here: what
// the pass does next with them does not wait.
func (o *Ops) detectGated(st *state.State) (detect.Result, error) {
	g := o.access
	if g == nil {
		return detect.Detect(o.cat, o.detectEnv(st))
	}
	unread, barred := o.unread, o.barred
	g.begin()
	found, err := detect.Detect(o.cat, o.detectEnv(st))
	opened := map[string]bool{}
	open := func(dir string) {
		if dir != "" && !opened[dir] && !g.incomplete() {
			opened[dir] = true
			_, _ = g.ReadDir(dir) // a refusal is judged by who reads it
		}
	}
	for _, emu := range found.Emulators {
		for _, s := range emu.Saves {
			if !s.Vacant {
				open(filepath.Clean(s.Dir))
			}
		}
	}
	for _, b := range st.Bindings {
		if b.At != nil {
			open(filepath.Clean(b.At.Dir))
		}
	}
	if g.incomplete() {
		o.unread, o.barred = unread, barred
		if !o.postponed {
			o.cfg.Logger.Info("the system waits for the player before it shows a folder: the pass is put off")
		}
		o.postponed = true
		return detect.Result{}, folderWaiting()
	}
	return found, err
}

// goOn runs the pass that was put off: the one of the start of the Daemon.
// Another folder may make it wait again.
func (o *Ops) goOn(ctx context.Context, st *state.State) error {
	o.postponed = false
	var err error
	if st.Enrolled() {
		_, err = o.runAll(ctx)
	} else {
		_, err = o.scanAndSave(st)
	}
	if isFolderWaiting(err) {
		return nil
	}
	return err
}
