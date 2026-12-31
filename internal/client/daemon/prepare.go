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
	"github.com/roketag33/syncsave/internal/core/adapters"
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
	// A caller that left while this Daemon was busy (the gate of the plugin
	// already started the game) writes nothing: run checks the context
	// before each write (story 4.3, E04-REQ-100, INV-3) and the answer says
	// unverified (offline), as the contract of 4.3 wants; no error.
	only, err := o.resolveAdapters(adapter)
	if err != nil {
		return SyncResult{}, err
	}
	o.sessionName = groupName(adapter, only)
	defer func() { o.sessionName = "" }()
	return o.run(ctx, only, modePrepare, o.cfg.Clock.Now())
}

// resolveAdapters returns the Adapters a prepare or a finish names: nil for
// "" (every emulator), every retroarch_rom Adapter for the alias retroarch
// (story 6.1: the hook of a firmware does not know which core runs; the
// generic Adapter of that id is one of them), else the Adapter of that id,
// else (story 5.1) every Adapter that declares a process of that name for
// this system, such as dolphin-emu, the name a shortcut of the Steam Deck
// links to. An unknown name is unknown_adapter.
func (o *Ops) resolveAdapters(name string) ([]string, error) {
	if name == "" {
		return nil, nil
	}
	group := o.cat.Group(name)
	if len(group) == 0 {
		group = processGroup(o.cat, o.cfg.GOOS, name)
	}
	if len(group) == 0 {
		return nil, o.unknownAdapter(name)
	}
	ids := make([]string, len(group))
	for i, a := range group {
		ids[i] = a.ID
	}
	return ids, nil
}

// processGroup returns the Adapters of cat whose processes for goos name
// exe (its base name, without regard to case or to a final .exe), in the
// order of the catalogue.
func processGroup(cat *adapters.Catalog, goos, exe string) []*adapters.Adapter {
	name := executableName(exe)
	if name == "" {
		return nil
	}
	var out []*adapters.Adapter
	for i := range cat.Adapters {
		a := &cat.Adapters[i]
		if slices.ContainsFunc(a.Processes[goos], func(p string) bool { return executableName(p) == name }) {
			out = append(out, a)
		}
	}
	return out
}

// groupName is the key of the one session of a prepare, a launch or a
// finish that names several Adapters (story 5.1, OKR-3): the name given
// (retroarch, dolphin-emu); "" for one Adapter or every emulator.
func groupName(name string, only []string) string {
	if len(only) > 1 {
		return name
	}
	return ""
}

// coversAdapter reports whether key, the key of a session, is a name of
// several Adapters among which id. key may be id itself: the alias
// retroarch is also the id of the generic Adapter of RetroArch.
func (o *Ops) coversAdapter(key, id string) bool {
	ids, err := o.resolveAdapters(key)
	return err == nil && len(ids) > 1 && slices.Contains(ids, id)
}

// groupKey returns the key of m, the sessions by key, of a session opened
// by a name of several Adapters that covers id; "" when none.
func groupKey[V any](o *Ops, m map[string]V, id string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if o.coversAdapter(k, id) {
			return k
		}
	}
	return ""
}

// groupSessionOf returns the key of the open session of a name of several
// Adapters that covers id; "" when none.
func (o *Ops) groupSessionOf(open map[string]string, id string) string {
	return groupKey(o, open, id)
}

// sessionStartOf returns the start of the session of the Adapter id in this
// process: its own, or the one of a name of several Adapters that covers it.
func (o *Ops) sessionStartOf(id string) (time.Duration, bool) {
	if start, ok := o.sessionStarts[id]; ok {
		return start, true
	}
	if k := groupKey(o, o.sessionStarts, id); k != "" {
		return o.sessionStarts[k], true
	}
	return 0, false
}

// closedGroup is one run of the loop for emulators it saw close: the
// Adapters ids, and the name of the session that covers them ("" for one
// Adapter without such a session).
type closedGroup struct {
	name string
	ids  []string
}

// closedGroups groups the Adapters closed (sorted) by the open session of a
// name of several Adapters that covers them; the others run one by one, as
// before story 5.1.
func (o *Ops) closedGroups(st *state.State, closed []string) []closedGroup {
	var out []closedGroup
	at := map[string]int{}
	for _, id := range closed {
		// An Adapter with its own session runs alone, unless that session
		// is the one of a name of several Adapters (the generic Adapter
		// retroarch under the alias retroarch).
		k := o.groupSessionOf(st.OpenSessions, id)
		if _, own := st.OpenSessions[id]; own && k != id {
			k = ""
		}
		if k == "" {
			out = append(out, closedGroup{ids: []string{id}})
			continue
		}
		if i, ok := at[k]; ok {
			out[i].ids = append(out[i].ids, id)
			continue
		}
		at[k] = len(out)
		out = append(out, closedGroup{name: k, ids: []string{id}})
	}
	return out
}

// fetch downloads the archive of a Head into the versions folder and
// verifies it against its id; it returns "" when the archive is there,
// else the cause the Binding keeps: fetch_unavailable (the Service has no
// such archive), fetch_invalid (the archive received does not match its
// id: nothing is kept), storage_kind_unsupported (the archive is in a kind
// of storage this version does not know) or fetch_failed (unreachable or a
// 5xx: tried again).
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
	case errors.Is(err, errUnknownStorageKind):
		// Not a failed download: SyncSave must be updated (E08-REQ-61).
		return CodeStorageKindUnsupported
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
// A prepare of several Adapters by a name (the alias retroarch of story
// 6.1, or a process name such as dolphin-emu, story 5.1) opens one session,
// under that name: one game counts once whichever Adapter holds its save.
func (o *Ops) openSessions(st *state.State, only []string, res SyncResult, start time.Duration) {
	key := ""
	switch {
	case len(only) == 1:
		key = only[0]
	case len(only) > 1 && o.sessionName != "":
		key = o.sessionName
	default:
		return
	}
	if st.OpenSessions == nil {
		st.OpenSessions = map[string]string{}
	}
	o.openSession(st, key, only, res, start)
}

// openSession opens the session key of the Adapters members.
func (o *Ops) openSession(st *state.State, key string, members []string, res SyncResult, start time.Duration) {
	has := func(states ...string) bool {
		for _, it := range res.Items {
			if slices.Contains(members, it.Adapter) && slices.Contains(states, it.State) && it.Cause != CauseSaveRemoved {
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
	st.OpenSessions[key] = fetch
	o.sessionStarts[key] = start
	delete(st.ClosedSessions, key)
	// Story 6.2, OKR-3: a new session starts without the manual mark of an
	// earlier one.
	delete(st.ManualSessions, key)
}

// expireSessions drops, without counting them, the sessions opened in this
// process more than maxSessionAge before now (OKR-3).
func (o *Ops) expireSessions(st *state.State, now time.Duration) {
	for a, start := range o.sessionStarts {
		if now >= start && now-start > maxSessionAge {
			delete(o.sessionStarts, a)
			delete(st.OpenSessions, a)
			delete(st.ManualSessions, a)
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
		delete(st.ManualSessions, a)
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
//
// Story 5.1: a finish by a name of several Adapters (or the close of their
// emulator by the loop) closes the one session that name opened, as the
// session of one Adapter; without such a session, it goes on as above.
func (o *Ops) closeSessions(st *state.State, only []string, res SyncResult, mark time.Duration, explicit bool) {
	defer func() {
		if len(st.Sessions) > state.MaxSessions {
			st.Sessions = slices.Clone(st.Sessions[len(st.Sessions)-state.MaxSessions:])
		}
	}()
	if key := o.sessionName; key != "" {
		if _, open := st.OpenSessions[key]; open || st.ClosedSessions[key] {
			o.closeSession(st, key, only, res, mark, explicit)
			return
		}
	}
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
		o.closeSession(st, a, []string{a}, res, mark, explicit)
	}
}

// closeSession ends the session key, whose Bindings are those of the
// Adapters members, as closeSessions says.
func (o *Ops) closeSession(st *state.State, key string, members []string, res SyncResult, mark time.Duration, explicit bool) {
	a := key
	fetch, open := st.OpenSessions[a]
	switch {
	case !open && !explicit:
		delete(st.ClosedSessions, a)
		return
	case !open && st.ClosedSessions[a]:
		delete(st.ClosedSessions, a)
		return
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
		if !slices.Contains(members, it.Adapter) {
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
	// Story 6.2, OKR-3 (E06-REQ-53): a session during which the player
	// synchronised by hand needed the player.
	manual := st.ManualSessions[a]
	s.Unattended = fetch == state.FetchOK && (upload == state.UploadSent || upload == state.UploadNothing) && !manual
	st.Sessions = append(st.Sessions, s)
	delete(st.OpenSessions, a)
	delete(st.ManualSessions, a)
	delete(o.sessionStarts, a)
}
