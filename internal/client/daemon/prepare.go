package daemon

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// maxArchiveBytes bounds a downloaded archive: a Version of maxVersionBytes
// and the tar headers around its files, compressed.
const maxArchiveBytes = maxVersionBytes + 64<<20

// Prepare is the step before a game (E02-REQ-43, E02-REQ-44): it fetches
// the Heads of the Service and writes them into the save folders of
// adapter ("" for every emulator) before the game starts. Every call to
// the Service is bounded by the gate (GateTimeout, 10 s by default): a
// Service that does not answer in time leaves the Bindings unverified
// (cause offline) and the game starts with what the device holds. A local
// change that waits is sent at once, without a stability window: before a
// game the save is not being written. It opens the session of the named
// emulator (OKR-3); a prepare of every emulator opens none.
func (o *Ops) Prepare(ctx context.Context, adapter string) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	only, err := o.resolveAdapters(adapter)
	if err != nil {
		return SyncResult{}, err
	}
	return o.run(ctx, only, modePrepare, o.cfg.Clock.Now())
}

// resolveAdapters returns the Adapters a prepare or a finish names: nil for
// "" (every emulator), every retroarch_rom Adapter for the alias retroarch
// (story 6.1: the hook of a firmware does not know which core runs; the
// generic Adapter of that id is one of them), else the Adapter of that id.
// An unknown name is unknown_adapter.
func (o *Ops) resolveAdapters(name string) ([]string, error) {
	if name == "" {
		return nil, nil
	}
	group := o.cat.Group(name)
	if len(group) == 0 {
		return nil, o.unknownAdapter(name)
	}
	ids := make([]string, len(group))
	for i, a := range group {
		ids[i] = a.ID
	}
	return ids, nil
}

// fetch downloads the archive of a Head into the versions folder and
// verifies it against its id; it returns "" when the archive is there,
// else the cause the Binding keeps: fetch_unavailable (the Service has no
// such archive), fetch_invalid (the archive received does not match its
// id: nothing is kept) or fetch_failed (unreachable or a 5xx: tried again).
// Nothing is downloaded when the Service did not answer in this run.
func (o *Ops) fetch(ctx context.Context, c *service.Client, st *state.State, id string, md mode) string {
	if !o.fresh {
		return CauseFetchFailed
	}
	if md != modePrepare {
		// Outside the gate, one download is bounded by FetchTimeout.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.cfg.FetchTimeout)
		defer cancel()
	}
	err := o.download(ctx, c, st, id)
	var pe *service.ProblemError
	var bad *invalidArchive
	var local *localWriteError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &local):
		// The error text of the file system names a path: it is not logged.
		o.cfg.Logger.Warn("an archive received from the Service could not be written in the state folder (a local error, such as a full disk); it will be downloaded again", "version_id", id)
		return CauseFetchFailed
	case errors.As(err, &bad):
		o.cfg.Logger.Warn("an archive received from the Service does not match its version id; nothing was written", "version_id", id)
		return CauseFetchInvalid
	case errors.As(err, &pe) && pe.Status == 404:
		return CauseFetchUnavailable
	case errors.Is(err, blob.ErrNotFound):
		// No such archive in the storage of the Player.
		return CauseFetchUnavailable
	default:
		return CauseFetchFailed
	}
}

// invalidArchive is an archive received that does not match its id.
type invalidArchive struct{ err error }

func (e *invalidArchive) Error() string { return "invalid archive: " + e.err.Error() }
func (e *invalidArchive) Unwrap() error { return e.err }

// localWriteError is a failure of this device to keep a downloaded archive
// (the versions folder, the temporary file, its sync or its renaming): a
// transient local cause such as a full disk, never the archive itself.
type localWriteError struct{ err error }

func (e *localWriteError) Error() string { return "write the archive: " + e.err.Error() }
func (e *localWriteError) Unwrap() error { return e.err }

// readRecorder keeps the first error of the reads of a download, to tell a
// broken connection from an archive that does not match.
type readRecorder struct {
	r   io.Reader
	err error
}

func (r *readRecorder) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if err != nil && err != io.EOF && r.err == nil {
		r.err = err
	}
	return n, err
}

// writeRecorder keeps the first error of the writes into the temporary
// file, to tell a local failure from an archive that does not match.
type writeRecorder struct {
	w   io.Writer
	err error
}

func (w *writeRecorder) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}

// createTemp creates the temporary file of a download; tests replace it.
var createTemp = os.CreateTemp

// download writes the archive of id to <state>/versions/<64 hex>.tar.zst:
// a temporary file of that folder receives the stream while
// version.VerifyArchive reads it, then it is synced and renamed. On any
// failure the temporary file is removed and nothing else changes. A failure
// on the side of the writes is a *localWriteError, one of the stream is
// returned as it is (tried again), an archive that does not match its id
// is an *invalidArchive.
func (o *Ops) download(ctx context.Context, c *service.Client, st *state.State, id string) error {
	path := o.archivePath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return &localWriteError{err: err}
	}
	body, err := c.GetBlob(ctx, id, maxArchiveBytes)
	if service.IsCode(err, protocol.CodeBlobInPlayerStorage) {
		// The archive is in the storage of the Player (E08-REQ-20): it is
		// read there and checked the same way.
		body, err = o.playerBlob(ctx, c, st, id)
	}
	if err != nil {
		return err
	}
	defer body.Close()
	tmp, err := createTemp(filepath.Dir(path), ".fetch-*")
	if err != nil {
		return &localWriteError{err: err}
	}
	name := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	rec := &readRecorder{r: body}
	out := &writeRecorder{w: tmp}
	if _, err := version.VerifyArchive(io.TeeReader(rec, out), id, maxVersionBytes); err != nil {
		switch {
		case out.err != nil:
			return &localWriteError{err: out.err}
		case errors.Is(rec.err, service.ErrBlobTooLarge):
			return &invalidArchive{err: rec.err}
		case rec.err != nil:
			return rec.err // the connection broke: tried again
		}
		return &invalidArchive{err: err}
	}
	// The end of the stream the verification did not need (the end of the
	// compressed frame) belongs to the archive as well.
	if _, err := io.Copy(out, rec); err != nil {
		switch {
		case out.err != nil:
			return &localWriteError{err: out.err}
		case errors.Is(err, service.ErrBlobTooLarge):
			return &invalidArchive{err: err}
		}
		return err
	}
	if err := tmp.Sync(); err != nil {
		return &localWriteError{err: err}
	}
	if err := tmp.Close(); err != nil {
		return &localWriteError{err: err}
	}
	if err := os.Rename(name, path); err != nil {
		return &localWriteError{err: err}
	}
	done = true
	return nil
}

// maxSessionAge is how long a session may stay open (OKR-3): a session
// opened by a prepare longer ago than that, on the monotonic clock of this
// process, and never closed, was not played (a prepare without a game). It
// is dropped without being counted and gives no session_duration_ms. A
// measure, not a decision of synchronisation: the monotonic clock of the
// process is allowed (AD-16).
const maxSessionAge = 6 * time.Hour

// openSessions starts the session of the prepared emulator only at start
// (OKR-3) and notes the outcome of its fetch: conflict when a Binding is in
// conflict, else unverified, else failed when a Binding failed or stays
// behind, else ok. A prepare of every emulator opens none: it does not say
// which game is played.
//
// A prepare of several Adapters (the alias retroarch, story 6.1) opens none
// either: the hook does not say which core runs, and one game must not
// count several sessions.
func (o *Ops) openSessions(st *state.State, only []string, res SyncResult, start time.Duration) {
	if len(only) != 1 {
		return
	}
	if st.OpenSessions == nil {
		st.OpenSessions = map[string]string{}
	}
	o.openSession(st, only[0], res, start)
}

// openSession opens the session of one Adapter.
func (o *Ops) openSession(st *state.State, only string, res SyncResult, start time.Duration) {
	has := func(states ...string) bool {
		for _, it := range res.Items {
			if it.Adapter == only && slices.Contains(states, it.State) {
				return true
			}
		}
		return false
	}
	fetch := state.FetchOK
	switch {
	case has(StateConflict):
		fetch = state.FetchConflict
	case has(StateUnverified):
		fetch = state.FetchUnverified
	case has(StateFailed, StateBehind):
		fetch = state.FetchFailed
	}
	st.OpenSessions[only] = fetch
	o.sessionStarts[only] = start
	delete(st.ClosedSessions, only)
}

// expireSessions drops, without counting them, the sessions opened in this
// process more than maxSessionAge before now (OKR-3).
func (o *Ops) expireSessions(st *state.State, now time.Duration) {
	for a, start := range o.sessionStarts {
		if now >= start && now-start > maxSessionAge {
			delete(o.sessionStarts, a)
			delete(st.OpenSessions, a)
			o.cfg.Logger.Info("a game session opened by a prepare and never closed was dropped", "adapter", a)
		}
	}
}

// AbandonOrphanSessions closes the open sessions of the state whose start
// is not in the memory of this process: they were opened by a prepare of an
// earlier process, whose length is unknown. Each is recorded interrupted
// (story 4.3, AD-16), never unattended, so that it stays out of the count
// of sessions without intervention and is never completed by the system
// time. The Daemon calls it once when it starts (OKR-3); it returns how
// many it closed.
func (o *Ops) AbandonOrphanSessions(_ context.Context) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return 0, err
	}
	var orphans []string
	for a := range st.OpenSessions {
		if _, ok := o.sessionStarts[a]; !ok {
			orphans = append(orphans, a)
		}
	}
	if len(orphans) == 0 {
		return 0, nil
	}
	slices.Sort(orphans)
	for _, a := range orphans {
		st.Sessions = append(st.Sessions, state.Session{
			Adapter: a, Fetch: st.OpenSessions[a], Upload: state.UploadNothing, Interrupted: true,
		})
		delete(st.OpenSessions, a)
	}
	if len(st.Sessions) > state.MaxSessions {
		st.Sessions = slices.Clone(st.Sessions[len(st.Sessions)-state.MaxSessions:])
	}
	return len(orphans), o.save(st)
}

// closeSessions ends the session of the emulator of a finish (only, or
// every open session for a finish of every emulator) and records it: the
// outcome of its upload (failed, conflict, pending, sent, nothing, in that
// order), the outcome of its fetch (none without a prepare), its duration
// when the prepare ran in this process, and whether it needed nothing from
// the player. When the loop saw the emulator close (explicit false), a
// session is recorded only if a prepare opened it, and marked as closed by
// the loop: the explicit finish of the same game that follows consumes the
// mark and records nothing, so one game counts once (OKR-3). A close seen
// by the loop without an open session is another game: it drops the mark.
// A finish of every emulator consumes every mark left by the loop as well,
// so that no mark outlives it and makes a later game go uncounted.
//
// A finish of several Adapters (the alias retroarch, story 6.1) closes the
// sessions of those that hold an open session or a mark of the loop, and
// records one for those whose Bindings sent something; the others played
// nothing.
func (o *Ops) closeSessions(st *state.State, only []string, res SyncResult, mark time.Duration, explicit bool) {
	var adapters []string
	switch {
	case len(only) == 1:
		adapters = only
	case len(only) > 1:
		for _, a := range only {
			_, open := st.OpenSessions[a]
			sent := slices.ContainsFunc(res.Items, func(it SyncItem) bool {
				return it.Adapter == a && it.Action == ActionUpload
			})
			if open || st.ClosedSessions[a] || sent {
				adapters = append(adapters, a)
			}
		}
	default:
		for a := range st.OpenSessions {
			adapters = append(adapters, a)
		}
		for a := range st.ClosedSessions {
			if !slices.Contains(adapters, a) {
				adapters = append(adapters, a)
			}
		}
		slices.Sort(adapters)
	}
	for _, a := range adapters {
		fetch, open := st.OpenSessions[a]
		switch {
		case !open && !explicit:
			delete(st.ClosedSessions, a)
			continue
		case !open && st.ClosedSessions[a]:
			delete(st.ClosedSessions, a)
			continue
		case !open:
			fetch = state.FetchNone
		case !explicit:
			if st.ClosedSessions == nil {
				st.ClosedSessions = map[string]bool{}
			}
			st.ClosedSessions[a] = true
		}
		upload := state.UploadNothing
		rank := map[string]int{state.UploadNothing: 0, state.UploadSent: 1, state.UploadPending: 2, state.UploadConflict: 3, state.UploadFailed: 4}
		for _, it := range res.Items {
			if it.Adapter != a {
				continue
			}
			u := state.UploadNothing
			switch {
			case it.State == StateFailed:
				u = state.UploadFailed
			case it.State == StateConflict:
				u = state.UploadConflict
			case it.State == StateUploadPending, it.State == StateLocalChanges:
				u = state.UploadPending
			case it.Action == ActionUpload:
				u = state.UploadSent
			}
			if rank[u] > rank[upload] {
				upload = u
			}
		}
		s := state.Session{Adapter: a, Fetch: fetch, Upload: upload}
		if start, ok := o.sessionStarts[a]; ok && open && mark >= start && mark-start <= maxSessionAge {
			s.DurationMS = ptrInt((mark - start).Milliseconds())
		}
		s.Unattended = fetch == state.FetchOK && (upload == state.UploadSent || upload == state.UploadNothing)
		st.Sessions = append(st.Sessions, s)
		delete(st.OpenSessions, a)
		delete(o.sessionStarts, a)
	}
	if len(st.Sessions) > state.MaxSessions {
		st.Sessions = slices.Clone(st.Sessions[len(st.Sessions)-state.MaxSessions:])
	}
}
