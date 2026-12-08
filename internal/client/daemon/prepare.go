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
// game the save is not being written. It opens the session of each
// prepared emulator (OKR-3).
func (o *Ops) Prepare(ctx context.Context, adapter string) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if adapter != "" {
		a, ok := o.cfg.Catalog.Lookup(adapter)
		if !ok {
			return SyncResult{}, o.unknownAdapter(adapter)
		}
		adapter = a.ID
	}
	return o.run(ctx, adapter, modePrepare, o.cfg.Clock.Now())
}

// fetch downloads the archive of a Head into the versions folder and
// verifies it against its id; it returns "" when the archive is there,
// else the cause the Binding keeps: fetch_unavailable (the Service has no
// such archive), fetch_invalid (the archive received does not match its
// id: nothing is kept) or fetch_failed (unreachable or a 5xx: tried again).
// Nothing is downloaded when the Service did not answer in this run.
func (o *Ops) fetch(ctx context.Context, c *service.Client, id string, md mode) string {
	if !o.fresh {
		return CauseFetchFailed
	}
	if md != modePrepare {
		// Outside the gate, one download is bounded by FetchTimeout.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.cfg.FetchTimeout)
		defer cancel()
	}
	err := o.download(ctx, c, id)
	var pe *service.ProblemError
	var bad *invalidArchive
	switch {
	case err == nil:
		return ""
	case errors.As(err, &bad):
		o.cfg.Logger.Warn("an archive received from the Service does not match its version id; nothing was written", "version_id", id)
		return CauseFetchInvalid
	case errors.As(err, &pe) && pe.Status == 404:
		return CauseFetchUnavailable
	default:
		return CauseFetchFailed
	}
}

// invalidArchive is an archive received that does not match its id.
type invalidArchive struct{ err error }

func (e *invalidArchive) Error() string { return "invalid archive: " + e.err.Error() }
func (e *invalidArchive) Unwrap() error { return e.err }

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

// download writes the archive of id to <state>/versions/<64 hex>.tar.zst:
// a temporary file of that folder receives the stream while
// version.VerifyArchive reads it, then it is synced and renamed. On any
// failure the temporary file is removed and nothing else changes.
func (o *Ops) download(ctx context.Context, c *service.Client, id string) error {
	path := o.archivePath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	body, err := c.GetBlob(ctx, id, maxArchiveBytes)
	if err != nil {
		return err
	}
	defer body.Close()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".fetch-*")
	if err != nil {
		return err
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
	if _, err := version.VerifyArchive(io.TeeReader(rec, tmp), id, maxVersionBytes); err != nil {
		switch {
		case errors.Is(rec.err, service.ErrBlobTooLarge):
			return &invalidArchive{err: rec.err}
		case rec.err != nil:
			return rec.err // the connection broke: tried again
		}
		return &invalidArchive{err: err}
	}
	// The end of the stream the verification did not need (the end of the
	// compressed frame) belongs to the archive as well.
	if _, err := io.Copy(tmp, rec); err != nil {
		if errors.Is(err, service.ErrBlobTooLarge) {
			return &invalidArchive{err: err}
		}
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
	done = true
	return nil
}

// sessionAdapters lists the adapters of a run: only, or every adapter of a
// Binding of the run.
func sessionAdapters(ws []*work, only string) []string {
	if only != "" {
		return []string{only}
	}
	var out []string
	for _, w := range ws {
		if w.a != nil && !slices.Contains(out, w.b.Adapter) {
			out = append(out, w.b.Adapter)
		}
	}
	slices.Sort(out)
	return out
}

// openSessions starts the session of every prepared emulator at start
// (OKR-3) and notes the outcome of its fetch: conflict when a Binding is
// in conflict, else unverified, else failed when a Binding failed or stays
// behind, else ok.
func (o *Ops) openSessions(st *state.State, ws []*work, only string, res SyncResult, start time.Duration) {
	if st.OpenSessions == nil {
		st.OpenSessions = map[string]string{}
	}
	for _, a := range sessionAdapters(ws, only) {
		has := func(states ...string) bool {
			for _, it := range res.Items {
				if it.Adapter == a && slices.Contains(states, it.State) {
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
		st.OpenSessions[a] = fetch
		o.sessionStarts[a] = start
		delete(st.ClosedSessions, a)
	}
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
func (o *Ops) closeSessions(st *state.State, only string, res SyncResult, mark time.Duration, explicit bool) {
	var adapters []string
	if only != "" {
		adapters = []string{only}
	} else {
		for a := range st.OpenSessions {
			adapters = append(adapters, a)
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
		if start, ok := o.sessionStarts[a]; ok && open && mark >= start {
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
