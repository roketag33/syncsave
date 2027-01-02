package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/engine"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// States of a Binding (INV-9, E02-REQ-40). Unverified is given by a
// prepare whose Service did not answer within the gate (cause offline).
const (
	StateUpToDate      = "up_to_date"
	StateLocalChanges  = "local_changes"
	StateBehind        = "behind"
	StateConflict      = "conflict"
	StateUnverified    = "unverified"
	StateUploadPending = "upload_pending"
	StateFailed        = "failed"
)

// States lists the seven states.
var States = []string{StateUpToDate, StateLocalChanges, StateBehind, StateConflict, StateUnverified, StateUploadPending, StateFailed}

// Causes of a state. A failed Binding always carries one; the Service codes
// (invalid_device_token, sync_disabled, a refused archive...) are causes as
// well.
const (
	CauseSaveAbsent = "save_absent"
	// CauseSaveRemoved explains behind: the player deleted the save from this
	// device, whose disk is there (removed.go). Nothing failed nor waits.
	CauseSaveRemoved        = "save_removed"
	CauseFamilyIncompatible = "format_family_incompatible"
	CauseUnstable           = "unstable"
	CauseShrinkUnconfirmed  = "shrink_unconfirmed"
	CauseEmulatorRunning    = "emulator_running"
	CauseFetchUnavailable   = "fetch_unavailable"
	// CauseFetchInvalid: the archive received for the Head did not match
	// its id; nothing was written.
	CauseFetchInvalid = "fetch_invalid"
	// CauseFetchFailed: the download of the Head failed (unreachable,
	// 5xx); it is tried again.
	CauseFetchFailed = "fetch_failed"
	// CauseOffline explains unverified: the Service did not answer in time.
	CauseOffline         = "offline"
	CauseStorageError    = "storage_error"
	CauseNonPortablePath = "non_portable_path"
	CauseUnknownAdapter  = "unknown_adapter"
	CauseInvalidPath     = "invalid_path"
	CauseReadError       = "read_error"
	// CauseFolderDenied: the system does not let the Daemon read the folder;
	// the player alone may allow it (macOS).
	CauseFolderDenied   = "folder_access_denied"
	CauseWriteError     = "write_error"
	CauseArchiveMissing = "archive_missing"
	CauseHeadUnknown    = "head_unknown"
	// CauseEmpty explains an up_to_date Binding that holds no file in scope
	// and never held one: there is nothing to synchronise.
	CauseEmpty = "empty"
)

// Actions of a sync item: what the decision was for the Binding.
const (
	ActionNothing  = "nothing"
	ActionUpload   = "upload"
	ActionFetch    = "fetch"
	ActionConflict = "conflict"
	// ActionNone: no decision (the Binding failed before, or its content
	// was not stable, or it was not a source of this finish).
	ActionNone = "none"
)

// More error codes of the operations.
const (
	CodeUnknownSave  = "unknown_save"
	CodeEmptyVersion = "empty_version"
)

const (
	// maxVersionBytes bounds a Version (AD-11).
	maxVersionBytes = 512 << 20
	// vaultKeep is the number of vault archives kept per Binding.
	vaultKeep = 10
	// retryEvery is the delay between two tries of a queue that waits.
	retryEvery = 30 * time.Second
	// versionsDir holds the archives of the queue and of the known Heads.
	versionsDir = "versions"
	vaultDir    = "vault"
)

// Clock is a monotonic clock (INV-16): Now is the time elapsed since a
// fixed start, never a wall-clock date. Tests pass a simulated clock whose
// Sleep moves time forward.
type Clock interface {
	Now() time.Duration
	Sleep(ctx context.Context, d time.Duration) error
}

type processClock struct{ start time.Time }

func newProcessClock() Clock { return processClock{start: time.Now()} }

// Now uses the monotonic reading of time.Now, which wall-clock changes do
// not move.
func (c processClock) Now() time.Duration { return time.Since(c.start) }

func (processClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SyncResult lists the outcome of every Binding.
type SyncResult struct {
	Items []SyncItem `json:"items"`
}

// SyncItem is the outcome of one Binding.
type SyncItem struct {
	// Key is the zero key, left out of the JSON, when the Adapter of the
	// Binding is no longer in the catalogue.
	Key       protocol.SaveKey `json:"key,omitzero"`
	Adapter   string           `json:"adapter"`
	ProfileID string           `json:"profile_id"`
	// State is one of the seven states; Cause explains it.
	State string `json:"state"`
	Cause string `json:"cause,omitempty"`
	// Action is the decision: nothing, upload, fetch, conflict or none.
	Action string `json:"action"`
	// VersionID is the local content, "" when no file is in scope.
	VersionID string `json:"version_id,omitempty"`
	// Head is the known Head of the Save after the synchronisation.
	Head       string `json:"head,omitempty"`
	ConflictID string `json:"conflict_id,omitempty"`
	// Written is true when a received Version was written in the folder.
	Written bool `json:"written"`
	// ExcludedFiles counts the files of the save folder that the deny list
	// of the Core kept out of the Version (keys, ROMs, BIOS, firmware, save
	// states). Their paths are never reported.
	ExcludedFiles int `json:"excluded_files"`
	// Error explains a failure to the player, without a path or a token.
	Error string `json:"error,omitempty"`
}

// PushResult and PushItem are the names of story 2.1: push is sync.
type (
	PushResult = SyncResult
	PushItem   = SyncItem
)

// StatusResult is the state of every Save of this device.
type StatusResult struct {
	// Enrolled is true when this Device is linked to an account (story 6.1:
	// the console offers nothing but the pairing before).
	Enrolled bool         `json:"enrolled"`
	Saves    []StatusSave `json:"saves"`
	// QueueLength counts the Versions waiting to be sent.
	QueueLength int `json:"queue_length"`
	// UploadDelays are the last measured delays between an emulator
	// closing and the Service accepting its Version (OKR-4).
	UploadDelays []state.UploadDelay `json:"upload_delays"`
	// Sessions are the last game sessions, from prepare to finish (OKR-3).
	Sessions []state.Session `json:"sessions"`
	// Catalog is the catalogue of Adapters in use (E03-REQ-16).
	Catalog CatalogResult `json:"catalog"`
	// Offline is true when the last synchronisation of this process could
	// not reach the Service (E04-REQ-16); false before the first one.
	Offline bool `json:"offline"`
	// Licence says whether the licence suspends the upload, and why
	// (story 7.2, E07-REQ-34).
	Licence LicenceStatus `json:"licence"`
	// UpdateFailure is the last refused update check or apply of this
	// process, until one succeeds (story 4.1, INV-9); absent otherwise.
	UpdateFailure *UpdateFailure `json:"update_failure,omitempty"`
	// DaemonVersion is the version of this Daemon (story 5.4): the Decky
	// plugin sees by it that the new version runs.
	DaemonVersion string `json:"daemon_version,omitempty"`
	// UpdateProgress is the download of an update in progress (story 5.4);
	// absent otherwise.
	UpdateProgress *UpdateProgress `json:"update_progress,omitempty"`
	// Update is what the desktop application shows of its updates; absent
	// from the other Daemons.
	Update *UpdateState `json:"update,omitempty"`
	// DeniedEmulators are the names of the emulators whose folders the system
	// (macOS) does not let the Daemon read, until the player allows it.
	DeniedEmulators []string `json:"denied_emulators,omitempty"`
	// FolderAccess is FolderAccessWaiting while the system (macOS) waits for
	// the player to say whether a folder may be read: the states are then
	// those of the last synchronisation.
	FolderAccess string `json:"folder_access,omitempty"`
}

// StatusSave is a Save, its Bindings and its open Conflict. Key is the zero
// key, left out of the JSON, for the Bindings whose Adapter is no longer in
// the catalogue: they are grouped in one StatusSave.
type StatusSave struct {
	Key      protocol.SaveKey `json:"key,omitzero"`
	Bindings []StatusBinding  `json:"bindings"`
	Conflict *StatusConflict  `json:"conflict,omitempty"`
}

// StatusBinding is the state of a Binding.
type StatusBinding struct {
	Adapter string `json:"adapter"`
	// DisplayName is the name of the emulator in the catalogue; empty when
	// the Adapter is no longer in it (E04-REQ-09).
	DisplayName   string  `json:"display_name,omitempty"`
	ProfileID     string  `json:"profile_id"`
	State         string  `json:"state"`
	Cause         string  `json:"cause,omitempty"`
	BaseVersionID *string `json:"base_version_id"`
	PendingWrite  *string `json:"pending_write"`
}

// StatusConflict is a Conflict of a Save: the Service id once the Service
// knows it, and the Versions with the Adapter of this device that holds
// each one ("" for another Device).
type StatusConflict struct {
	ConflictID string                  `json:"conflict_id,omitempty"`
	Versions   []state.ConflictVersion `json:"versions"`
}

// ConfirmResult names the Version the player confirmed.
type ConfirmResult struct {
	Adapter   string `json:"adapter"`
	ProfileID string `json:"profile_id"`
	TitleID   string `json:"title_id"`
	VersionID string `json:"version_id"`
}

// Push is Sync, under its name of story 2.1.
func (o *Ops) Push(ctx context.Context) (PushResult, error) { return o.Sync(ctx) }

// Sync decides and synchronises every Binding (E02-REQ-39): it sends what
// changed, writes what the other emulator saved, keeps what cannot be sent
// in the queue and reports the state of each Binding.
//
// Sync is the action of the player ("Sync now", syncsave sync): since story
// 6.2 the game sessions open at that moment are marked manual and are never
// counted as unattended (OKR-3, E06-REQ-53). The catch-up of the Daemon
// itself is CatchUp.
func (o *Ops) Sync(ctx context.Context) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.markManualSessions(); err != nil {
		return SyncResult{}, err
	}
	return o.runAll(ctx)
}

// CatchUp is Sync when the Daemon starts the run by itself, when it starts
// (E02-REQ-38, E06-REQ-39): the same pass, without marking any session as
// manual.
func (o *Ops) CatchUp(ctx context.Context) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.runAll(ctx)
}

// CatchUpWithout is CatchUp while the folders of the adapters aside must not
// be read, for reading them would wake an emulator at rest (E10-REQ-51): their
// Bindings stay as they are, and nothing is written there. The driver of the
// folders refuses them as well.
func (o *Ops) CatchUpWithout(ctx context.Context, aside []string) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.aside = map[string]bool{}
	for _, id := range aside {
		o.aside[id] = true
	}
	defer func() { o.aside = nil }()
	return o.runAll(ctx)
}

// runAll synchronises every Binding. When the run taught this device a Save of
// the account for a game it has and never played, it goes on at once with it:
// the first synchronisation of a new device brings its saves, not the next one.
func (o *Ops) runAll(ctx context.Context) (SyncResult, error) {
	before := o.wantedNow()
	res, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now())
	if err != nil {
		return res, err
	}
	more, err := o.awaitsMore(before)
	if err != nil || !more {
		// What this run did stands; the next one looks again.
		return res, nil
	}
	again, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now())
	if err != nil {
		return res, nil
	}
	first := map[bindingKey]SyncItem{}
	for _, it := range res.Items {
		first[bindingKey{it.Adapter, it.ProfileID, it.Key.TitleID}] = it
	}
	for i := range again.Items {
		it := &again.Items[i]
		// The state is the last one; what was done is what either run did.
		if was, ok := first[bindingKey{it.Adapter, it.ProfileID, it.Key.TitleID}]; ok && (it.Action == ActionNone || it.Action == ActionNothing) {
			it.Action, it.Written = was.Action, was.Written
		}
	}
	return again, nil
}

// awaitsMore reports whether a game of this device has a Save in the account
// that no Binding waits for yet. Those of before, wanted when the run started,
// were looked for by its own detection.
func (o *Ops) awaitsMore(before map[string]map[string]bool) (bool, error) {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil || !wantsMore(before, o.wanted(st)) {
		return false, err
	}
	found, err := o.detect(st)
	if err != nil {
		return false, err
	}
	for _, emu := range found.Emulators {
		profile := chooseProfile(st, emu)
		for _, s := range emu.Saves {
			if s.Vacant && s.ProfileID == profile && !slices.ContainsFunc(st.Bindings, func(b state.Binding) bool {
				return keyOf(b) == bindingKey{emu.Adapter.ID, profile, s.TitleID}
			}) {
				return true, nil
			}
		}
	}
	return false, nil
}

// markManualSessions marks every open session as one during which the
// player synchronised by hand (OKR-3). Called with mu held.
func (o *Ops) markManualSessions() error {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	if len(st.OpenSessions) == 0 {
		return nil
	}
	if st.ManualSessions == nil {
		st.ManualSessions = map[string]bool{}
	}
	for key := range st.OpenSessions {
		st.ManualSessions[key] = true
	}
	return o.save(st)
}

// Finish is Sync when an emulator has just closed (E02-REQ-29, E02-REQ-36):
// only the Bindings of adapter ("" for every emulator) are sources of new
// Versions, and the delay until the Service accepts them is measured from
// now (OKR-4).
func (o *Ops) Finish(ctx context.Context, adapter string) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	only, err := o.resolveAdapters(adapter)
	if err != nil {
		return SyncResult{}, err
	}
	o.sessionName = groupName(adapter, only)
	defer func() { o.sessionName = "" }()
	return o.run(ctx, only, modeFinish, o.cfg.Clock.Now())
}

// mode is the kind of a run.
type mode int

const (
	// modeSync: every Binding is a source; a stability window.
	modeSync mode = iota
	// modeFinish: an emulator was closed by the player (syncsave finish):
	// its Bindings are the sources; the upload delay is measured from the
	// mark (OKR-4) and its session ends (OKR-3).
	modeFinish
	// modeClosed is modeFinish when the loop saw the emulator close: its
	// session ends only if a prepare opened one.
	modeClosed
	// modePrepare: before a game, every call to the Service is bounded by
	// the gate, without a stability window; a Service that does not answer
	// in time leaves the Bindings unverified (E02-REQ-43, E02-REQ-44).
	modePrepare
	// modePoll is modeSync when the loop starts the run by itself (a poll
	// of the changes feed, a retry, a write after an emulator closed): a
	// Binding whose emulator runs sends nothing (local_changes,
	// emulator_running).
	modePoll
	// modeStarted (story 4.3, E04-REQ-96, E04-REQ-97): the loop saw the
	// emulator start: fetch its Heads, write nothing while it runs, send
	// nothing of it. It is modePoll with the emulator as the only source,
	// and it opens the session of the emulator when none is open (OKR-3).
	modeStarted
	// modePlaying: a save made in a running game stands still (ingame.go): it
	// leaves now. Its emulators are the sources; the session goes on.
	modePlaying
)

func (m mode) finish() bool { return m == modeFinish || m == modeClosed }

// work is one Binding during a run.
type work struct {
	b      *state.Binding
	a      *adapters.Adapter // nil when the adapter left the catalogue
	key    protocol.SaveKey
	dir    string
	file   string // the file in dir of a Save of one file (RetroArch); "" for a folder
	vacant bool   // the save does not exist yet: its first write creates it (vacant.go)
	gone   bool   // the save was at b.At, whose disk is there, and is not any more: the player deleted it
	// removed: the save was deleted, or its folder never held any (removed.go);
	// it stays set when another Playthrough takes the place.
	removed bool
	m       version.Manifest
	local   *string
	size    int64
	source  bool
	// aside: its folder is not read in this run; the Binding stays as it is.
	aside bool
	// candidate: stable new content that this run may send.
	candidate bool
	unstable  bool
	failed    bool
	// switching: the folder does not hold the active Playthrough of its game
	// (library.go); name is the one of the game, when detection gave it.
	switching bool
	name      string
	// cause explains the state: the failure, or unstable, emulator_running,
	// fetch_unavailable.
	cause string
	item  SyncItem
}

func (w *work) fail(cause, message string) {
	w.failed, w.cause, w.item.Error = true, cause, message
	w.candidate = false
}

// run is Sync (only nil, modeSync), Finish, the finish of the loop and
// Prepare. mark is the monotonic time the emulator closed, from which the
// upload delay and the session of a finish are measured (OKR-4, OKR-3),
// or the start of a prepare.
func (o *Ops) run(ctx context.Context, only []string, md mode, mark time.Duration) (SyncResult, error) {
	o.lastRun, o.ran = o.cfg.Clock.Now(), true
	o.fresh = false
	defer func() { o.fresh = false }()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return SyncResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return SyncResult{}, err
	}
	// OKR-3: a session left open too long was not played (a prepare without
	// a game): it is dropped before this run may count it.
	o.expireSessions(st, mark)
	// The gate: one time limit for every call to the Service of a prepare
	// (changes, downloads, queue).
	sctx := ctx
	if md == modePrepare && !o.driven() {
		var cancel context.CancelFunc
		sctx, cancel = context.WithTimeout(ctx, o.cfg.GateTimeout)
		defer cancel()
	}
	o.gate, o.waited = nil, 0
	if o.driven() {
		o.restoreKnown(st)
	}
	// 1. Undo what a crash during a write left, detect and bind again, as
	// scan does, without asking anything.
	found, err := o.detectRecovered(st)
	if err != nil {
		return SyncResult{}, err
	}
	// The same for the Saves of one file (RetroArch), which have no Parents.
	if o.recoverFiles(st, found) {
		if found, err = o.detect(st); err != nil {
			return SyncResult{}, err
		}
	}
	if o.driven() {
		// A detection cut short tells nothing of the saves.
		if err := ctx.Err(); err != nil {
			return SyncResult{}, err
		}
	}
	o.bind(st, found)
	ws := o.collect(st, found, only)
	if md == modePrepare && o.driven() {
		// The limit is the one of the network: the folders were read first.
		var cancel context.CancelFunc
		sctx, o.gate, cancel = newGate(ctx, o.cfg.GateTimeout)
		defer cancel()
		defer func() { o.gate = nil }()
	}
	for _, w := range ws {
		if w.a != nil {
			st.SaveOf(w.key)
		}
	}
	// 2. The Service: what changed since the cursor (AD-17); offline is not
	// an error. A Save followed for the first time, or one the Service has
	// not listed to this device yet (followed during an offline run), asks
	// for every Save: its Head may have moved before the cursor.
	unlisted := slices.ContainsFunc(st.Saves, func(sv state.SaveState) bool { return sv.SaveID == "" }) || !st.AccountSavesListed
	online, reached, serviceCause := o.refresh(sctx, c, st, ws, unlisted)
	if online && serviceCause == "" {
		o.readLibrary(sctx, c, st)
	}
	o.fresh = online && serviceCause == ""
	o.recognise(sctx, c, st, ws)
	o.markSwitches(st, ws)
	// Offline is a Service out of reach only: one that answers, even busy
	// (503 too_many_uploads), is online (E04-REQ-16).
	o.offline = !reached
	// 3, 4. One stability window for every candidate (none in a prepare).
	if err := o.stabilize(ctx, st, ws, md); err != nil {
		return SyncResult{}, err
	}
	// 5. Decide.
	if err := o.decide(st, ws, md.finish(), mark); err != nil {
		return SyncResult{}, err
	}
	if err := o.save(st); err != nil {
		return SyncResult{}, err
	}
	// 6. Write the known Heads into the Bindings that wait for them,
	// downloaded first when this device has no archive of them.
	o.propagate(sctx, c, st, ws, md)
	// The Service answered: the licence token is renewed (story 7.2), after
	// the Heads, so that a prepare does not wait for it before the game.
	o.renewLicence(sctx, c, st)
	if err := o.save(st); err != nil {
		return SyncResult{}, err
	}
	// 7. Send the queue, unless the licence token held suspends the upload:
	// the queue then waits as it is (INV-3, E07-REQ-30).
	if o.fresh && o.licenceCause(st) == "" {
		if err := o.flush(sctx, c, st, ws); err != nil {
			return SyncResult{}, err
		}
	}
	// The folders whose Playthrough is no longer the active one, now that what
	// they hold is at the Service (AD-25).
	if err := o.switchPlaythroughs(sctx, c, st, ws, md); err != nil {
		return SyncResult{}, err
	}
	// 8. States; 9. archives no longer needed; 10. sessions.
	res := o.settle(st, ws, serviceCause, md)
	if o.fresh {
		// OKR-5: the first synchronisation that reached the Service, then
		// its anonymous report, with the agreement of the player only
		// (story 4.5, INV-19).
		o.measureFirstSync(st)
		// Not before or while a game starts (prepare, started): the report
		// must not delay the launch.
		if md != modePrepare && md != modeStarted {
			o.reportFirstSync(ctx, st)
		}
	}
	o.gc(st)
	o.refreshShelf(st, found, md)
	switch md {
	case modePrepare:
		if len(only) > 0 {
			o.openSessions(st, only, res, mark)
		}
	case modeStarted:
		// A session opened by a prepare (syncsave run) stays as it is.
		if len(only) != 1 {
			break
		}
		if _, open := st.OpenSessions[only[0]]; !open {
			o.openSessions(st, only, res, mark)
		}
	case modeFinish, modeClosed:
		o.closeSessions(st, only, res, mark, md == modeFinish)
	}
	if err := o.save(st); err != nil {
		return SyncResult{}, err
	}
	return res, nil
}

// collect builds the work of every Binding: its Save key, its folder and
// its manifest, or the reason it cannot take part.
func (o *Ops) collect(st *state.State, found detect.Result, only []string) []*work {
	ws := make([]*work, 0, len(st.Bindings))
	for i := range st.Bindings {
		b := &st.Bindings[i]
		w := &work{b: b, source: len(only) == 0 || slices.Contains(only, b.Adapter)}
		w.item = SyncItem{Adapter: b.Adapter, ProfileID: b.ProfileID, Action: ActionNone}
		ws = append(ws, w)
		a, ok := o.cat.Lookup(b.Adapter)
		if !ok {
			w.fail(CauseUnknownAdapter, "this emulator is no longer in the catalogue")
			continue
		}
		w.a = a
		w.key = o.keyWith(a, b.TitleID, b.SlotID)
		w.item.Key = w.key
	}
	for _, w := range ws {
		if w.failed {
			continue
		}
		if o.aside[w.b.Adapter] {
			w.failed, w.aside = true, true
			continue
		}
		// E02-REQ-32: two families that are not compatible are two Saves of
		// one game, each on its own: the family is in the key.
		sp, ok := spotOf(found, *w.b)
		if !ok {
			cause, message := o.absent(found, w.b)
			w.fail(cause, message)
			w.gone = o.deleted(found, w.b)
			w.removed = w.gone || o.neverHeld(found, w.b)
			continue
		}
		if at := w.b.At; at != nil && o.elsewhere(at, sp) {
			startAgain(st, w.b)
		}
		if sp.vacant && w.b.BaseVersionID != nil && !o.sameDisk(w.b.At) {
			// The disk of the save is away: what is there now is not its place.
			w.fail(CauseSaveAbsent, "the disk of this save is not there; nothing is sent nor written for it")
			continue
		}
		w.dir, w.file, w.name, w.vacant = sp.dir, sp.file, sp.name, sp.vacant
		if !o.measure(w) {
			continue
		}
		if w.b.Blind && sameID(w.local, w.b.BaseVersionID) && o.runs(w.a) {
			// The game goes on from what the switch left: what comes next is its own.
			w.b.Blind = false
		}
		if w.local == nil {
			continue
		}
		if w.b.Blind && w.b.BaseVersionID != nil && !sameID(w.local, w.b.BaseVersionID) {
			startAgain(st, w.b)
		}
		o.ofMain(st, w)
	}
	return ws
}

// measure builds the manifest of the folder of w; it reports false when w
// failed.
func (o *Ops) measure(w *work) bool {
	m, err := manifestOf(o.saveFS(), spot{dir: w.dir, file: w.file, vacant: w.vacant}, w.a)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.fail(CauseSaveAbsent, "the save folder is not on this device; nothing is sent nor written for it")
		return false
	case errors.Is(err, version.ErrInvalidPath):
		w.fail(CauseInvalidPath, "a file name of this save is not valid")
		return false
	case err != nil:
		w.fail(o.readCause(err), "the save folder cannot be read")
		return false
	}
	paths := make([]string, len(m.Files))
	for i, f := range m.Files {
		paths[i] = f.Path
	}
	if err := version.CheckPortable(paths); err != nil {
		w.fail(CauseNonPortablePath, "a file name of this save cannot be written on every system")
		return false
	}
	at := state.Place{Dir: w.dir, File: w.file, Name: w.name}
	switch old := w.b.At; {
	case o.driven():
	case len(m.Files) > 0:
		at.Volume = o.cfg.Volume(w.dir)
	case old != nil && old.Dir == at.Dir && old.File == at.File:
		at.Volume = old.Volume
	}
	w.b.At = &at
	w.m, w.size, w.local = m, m.SizeBytes(), nil
	w.item.ExcludedFiles = m.Excluded()
	if len(m.Files) > 0 {
		id, err := m.ID()
		if err != nil {
			w.fail(CauseReadError, "the save folder cannot be read")
			return false
		}
		w.local = &id
	}
	return true
}

// refresh reads what changed at the Service since the cursor of the
// changes feed (AD-17, E02-REQ-55): the Heads and open Conflicts of the
// Saves that changed, or of every Save when all is true or the Service
// answers a full list. It reports whether the Service answered in a way
// this run can go on with (online; a busy Service is not), whether it
// answered at all (reached: false only on a transport error), and the
// cause of its refusal when it answered with an error.
func (o *Ops) refresh(ctx context.Context, c *service.Client, st *state.State, ws []*work, all bool) (online, reached bool, cause string) {
	cursor := st.ChangesCursor
	// A state written before story 8.3 does not know the Heads of the Saves
	// this Device does not follow: the full list teaches them once.
	// Nor does one written before the Service told when a Head was made: the
	// full list is asked again for it, once by process, since an older Service
	// does not tell.
	undated := !o.askedDates && slices.ContainsFunc(st.KnownHeads, func(h state.KnownHead) bool { return h.Info == nil })
	if all || undated || !validCursor(cursor) || !st.KnownHeadsComplete {
		cursor = ""
	}
	out, err := c.Changes(ctx, cursor)
	var pe *service.ProblemError
	switch {
	case errors.As(err, &pe) && pe.Status == 503 && pe.Problem.Code == protocol.CodeTooManyUploads:
		return false, true, "" // busy: the queue waits, but the Service answered
	case errors.As(err, &pe):
		return true, true, causeOf(pe)
	case err != nil:
		return false, false, "" // unreachable: offline, the queue waits
	}
	o.askedDates = o.askedDates || cursor == ""
	noteAccountSaves(st, out)
	infos := map[protocol.SaveKey]protocol.SaveInfo{}
	for _, si := range out.Saves {
		infos[si.Key] = si
		// The last Head of every Save of the account, for an export without
		// the Service (E08-REQ-34): only the Service chooses it (INV-16).
		st.SetKnownHead(si.Key, si.Head, si.HeadInfo)
	}
	if out.Full {
		kept := st.KnownHeads[:0]
		for _, h := range st.KnownHeads {
			if _, ok := infos[h.Key]; ok {
				kept = append(kept, h)
			}
		}
		st.KnownHeads = kept
		st.KnownHeadsComplete = true
	}
	for i := range st.Saves {
		key := st.Saves[i].Key
		info, ok := infos[key]
		if !ok {
			switch {
			case out.Full:
				// The Service has no such Save.
				st.Saves[i].ServiceHead = nil
				o.noServiceConflict(st, ws, key, false)
			case st.Saves[i].ServiceConflictID == "":
				// Unchanged at the Service, which has no Conflict open for it: a
				// Conflict found on this device and no longer queued is
				// forgotten, as with a full list.
				o.noServiceConflict(st, ws, key, true)
			}
			continue
		}
		st.Saves[i].SaveID = info.SaveID
		st.Saves[i].ServiceHead = copyID(info.Head)
		if len(info.OpenConflicts) == 0 {
			o.noServiceConflict(st, ws, key, true)
			continue
		}
		chosen := info.OpenConflicts[len(info.OpenConflicts)-1]
		for _, cf := range info.OpenConflicts {
			for _, w := range ws {
				if w.key == key && w.b.ConflictID == cf.ConflictID {
					chosen = cf
				}
			}
		}
		sv := &st.Saves[i]
		sv.ServiceConflictID = chosen.ConflictID
		if sv.LocalConflict == nil {
			lc := &state.LocalConflict{Versions: []state.ConflictVersion{}}
			for _, v := range chosen.Versions {
				lc.Versions = append(lc.Versions, state.ConflictVersion{VersionID: v.VersionID, Adapter: holder(ws, key, v.VersionID)})
			}
			sv.LocalConflict = lc
		}
	}
	st.ChangesCursor = out.Cursor
	return true, true, ""
}

// validCursor reports whether a stored cursor of the changes feed can be
// sent as it is.
func validCursor(c string) bool {
	if c == "" || len(c) > 19 {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] < '0' || c[i] > '9' {
			return false
		}
	}
	return true
}

// noServiceConflict forgets the Conflict of a Save that the Service no
// longer has open (closed elsewhere), unless a Version of a local Conflict
// still waits to be sent. With adopt, the Service still has the Save: a
// Binding that holds a side of a Conflict the Service had open takes that
// Version as its base, as after Resolve (the Service received it), so the
// choice made on another device is followed instead of opening a new
// Conflict (INV-5).
func (o *Ops) noServiceConflict(st *state.State, ws []*work, key protocol.SaveKey, adopt bool) {
	sv := saveState(st, key)
	sv.ServiceConflictID = ""
	queued := false
	for _, e := range st.Queue {
		if e.Key == key {
			queued = true
		}
	}
	if queued {
		return
	}
	sv.LocalConflict = nil
	sv.Postponed = false
	for _, w := range ws {
		if w.key != key {
			continue
		}
		b := w.b
		if adopt && b.ConflictID != "" && b.ConflictVersionID != nil && !sameID(b.BaseVersionID, b.ConflictVersionID) {
			b.BaseVersionID, b.BaseSizeBytes = copyID(b.ConflictVersionID), nil
		}
		b.ConflictID, b.ConflictVersionID = "", nil
	}
}

// causeOf is the cause of a Service error: storage_error for a 5xx other
// than the 503 codes of the Service, else the code of the Service.
func causeOf(pe *service.ProblemError) string {
	code := pe.Problem.Code
	switch {
	case pe.Status >= 500 && code != protocol.CodeSyncDisabled && code != protocol.CodeTooManyUploads && code != protocol.CodeStorageUnavailable:
		return CauseStorageError
	case code == "":
		return "http_" + strconv.Itoa(pe.Status)
	default:
		return code
	}
}

// inConflict reports whether a Save has an open Conflict, at the Service
// or found on this device.
func inConflict(sv *state.SaveState) bool {
	return sv != nil && (sv.ServiceConflictID != "" || sv.LocalConflict != nil)
}

func saveState(st *state.State, key protocol.SaveKey) *state.SaveState {
	for i := range st.Saves {
		if st.Saves[i].Key == key {
			return &st.Saves[i]
		}
	}
	return nil
}

// knownHead returns the known Head of a Save (AD-08): the most recent
// Version of this device waiting in the queue, unless it waits as one side
// of a Conflict, else the last Head seen at the Service.
//
// When fresh, the Head of the Service was read in this run: a queue entry
// then counts only if it continues that Head (its base is the Head, or the
// Version of an entry before it that counts; any base when the Service has
// no Head yet). An entry made offline on an older Head would meet a 409: it
// is not the known Head, so it is never written into another Binding.
func knownHead(st *state.State, key protocol.SaveKey, fresh bool) *string {
	head, _ := heads(st, key, fresh)
	return head
}

// heads returns the known Head of a Save and, when fresh, the Versions of
// its queue entries that do not continue the Head of the Service.
func heads(st *state.State, key protocol.SaveKey, fresh bool) (*string, map[string]bool) {
	var tip *string
	if sv := saveState(st, key); sv != nil {
		tip = copyID(sv.ServiceHead)
	}
	var stale map[string]bool
	for _, e := range st.Queue {
		if e.Key != key || conflictEntry(st, e) {
			continue
		}
		if fresh && tip != nil && !sameID(e.BaseVersionID, tip) && e.VersionID != *tip {
			if stale == nil {
				stale = map[string]bool{}
			}
			stale[e.VersionID] = true
			continue
		}
		tip = copyID(&e.VersionID)
	}
	return tip, stale
}

// conflictEntry reports whether a queue entry is the incoming side of a
// Conflict: attached to a Conflict of the Service, or listed after the
// first Version of the local Conflict of its Save.
func conflictEntry(st *state.State, e state.QueueEntry) bool {
	if e.ConflictID != "" {
		return true
	}
	sv := saveState(st, e.Key)
	if sv == nil || sv.LocalConflict == nil {
		return false
	}
	for i, v := range sv.LocalConflict.Versions {
		if v.VersionID == e.VersionID {
			return i > 0
		}
	}
	return false
}

// holder returns the Adapter of a Binding of the Save that holds a Version,
// "" when none (a Version of another Device).
func holder(ws []*work, key protocol.SaveKey, id string) string {
	for _, match := range []func(b *state.Binding, local *string) bool{
		func(b *state.Binding, _ *string) bool { return sameID(b.ConflictVersionID, &id) },
		func(_ *state.Binding, local *string) bool { return sameID(local, &id) },
		func(b *state.Binding, _ *string) bool { return sameID(b.BaseVersionID, &id) },
	} {
		for _, w := range ws {
			if w.a != nil && w.key == key && match(w.b, w.local) {
				return w.b.Adapter
			}
		}
	}
	return ""
}

// stabilize waits one stability window for every candidate and measures
// them again (E02-REQ-34); a candidate that changed meanwhile is unstable.
// A candidate much smaller than its base waits for a confirmation
// (E02-REQ-35).
//
// A prepare has no window: before a game the save is not being written,
// so a candidate is sent at once, unless its emulator runs (local_changes,
// emulator_running): it is then sent by the finish. A run the loop starts
// by itself (modePoll) sends nothing of a game in progress either: the
// close or the finish sends it, with the length of its session
// (E02-REQ-49, E02-REQ-56). The run of an emulator the loop saw start
// (modeStarted) is treated as modePoll. Only a save that stood still for a
// minute leaves during the game (modePlaying).
func (o *Ops) stabilize(ctx context.Context, st *state.State, ws []*work, md mode) error {
	if o.driven() {
		return o.stabilizeDriven(ctx, st, ws, md)
	}
	var cands []*work
	for _, w := range ws {
		if !isCandidate(st, w) {
			continue
		}
		if md == modePrepare || md == modePoll || md == modeStarted {
			if running := o.isRunning(w.a); running != nil {
				// A prepare also waits when the process list cannot be read.
				if on, err := running(); on || (err != nil && md == modePrepare) {
					w.unstable, w.cause = true, CauseEmulatorRunning
					continue
				}
			}
		}
		cands = append(cands, w)
	}
	if md == modePrepare {
		for _, w := range cands {
			o.checkShrink(w)
		}
		return nil
	}
	wait := 0
	for _, w := range cands {
		wait = max(wait, w.a.StabilitySeconds)
	}
	if len(cands) == 0 {
		return nil
	}
	if err := o.cfg.Clock.Sleep(ctx, time.Duration(wait)*time.Second); err != nil {
		return err
	}
	for _, w := range cands {
		before := w.local
		if !o.measure(w) {
			continue
		}
		if !sameID(before, w.local) {
			w.unstable, w.cause = true, CauseUnstable
			continue
		}
		o.checkShrink(w)
	}
	return nil
}

// checkShrink makes a stable candidate of w, unless it is much smaller than
// its base and not confirmed (E02-REQ-35).
func (o *Ops) checkShrink(w *work) {
	b := w.b
	if w.local != nil && b.BaseSizeBytes != nil && *b.BaseSizeBytes > 0 && w.size*2 < *b.BaseSizeBytes && !sameID(b.ShrinkConfirmed, w.local) {
		w.fail(CauseShrinkUnconfirmed, fmt.Sprintf("this save is much smaller than before; confirm it with: syncsave confirm %s %s", b.Adapter, b.TitleID))
		return
	}
	w.candidate = true
}

// isCandidate reports whether w holds new content this run may send: a
// source with files, other than its base, in a Save without Conflict, or
// a later Version of the side it holds in an open Conflict.
func isCandidate(st *state.State, w *work) bool {
	if w.failed || !w.source || w.local == nil || sameID(w.local, w.b.BaseVersionID) {
		return false
	}
	if inConflict(saveState(st, w.key)) {
		return w.b.ConflictVersionID != nil && *w.b.ConflictVersionID != *w.local
	}
	return true
}

// decide applies engine.Decide to every Binding with the known Head of its
// Save, and queues what must be sent.
func (o *Ops) decide(st *state.State, ws []*work, finish bool, mark time.Duration) error {
	headAdapter := map[protocol.SaveKey]string{}
	for _, w := range ws {
		if w.failed || w.unstable {
			continue
		}
		b := w.b
		if inConflict(saveState(st, w.key)) {
			// INV-3: nothing is written while a Conflict is open; the side this
			// Binding holds may only move on (INV-18).
			if w.candidate {
				if err := o.enqueue(st, w, finish, mark); err != nil {
					return err
				}
				if !w.failed && !w.unstable {
					w.item.Action = ActionConflict
					replaceConflictVersion(saveState(st, w.key), b.Adapter, *w.local)
					b.ConflictVersionID = copyID(w.local)
				}
			}
			continue
		}
		if w.local != nil && !sameID(w.local, b.BaseVersionID) && !w.candidate {
			continue // a change this run does not send (another emulator's finish)
		}
		head := knownHead(st, w.key, o.fresh)
		if head == nil {
			head = copyID(b.BaseVersionID)
		}
		switch engine.Decide(b.BaseVersionID, w.local, head) {
		case engine.Upload:
			if err := o.enqueue(st, w, finish, mark); err != nil {
				return err
			}
			if w.failed || w.unstable {
				continue
			}
			w.item.Action = ActionUpload
			// The Version is the known Head of its Save on this device now: the
			// Binding met it, so it is its base for the next decisions. The
			// queue entry keeps the base the Service knows.
			b.BaseVersionID, b.BaseSizeBytes = copyID(w.local), ptrInt(w.size)
			headAdapter[w.key] = b.Adapter
		case engine.Conflict:
			from := headAdapter[w.key]
			if from == "" {
				from = holder(ws, w.key, *head)
			}
			if err := o.enqueue(st, w, finish, mark); err != nil {
				return err
			}
			if w.failed || w.unstable {
				continue
			}
			w.item.Action = ActionConflict
			sv := saveState(st, w.key)
			addConflictVersion(sv, *head, from)
			addConflictVersion(sv, *w.local, b.Adapter)
			b.ConflictVersionID = copyID(w.local)
		case engine.Fetch:
			w.item.Action = ActionFetch
		case engine.Nothing:
			w.item.Action = ActionNothing
			if w.local != nil && sameID(w.local, head) && !sameID(b.BaseVersionID, head) {
				b.BaseVersionID, b.BaseSizeBytes = copyID(head), ptrInt(w.size)
			}
		}
	}
	return nil
}

func addConflictVersion(sv *state.SaveState, id, adapter string) {
	if sv.LocalConflict == nil {
		sv.LocalConflict = &state.LocalConflict{Versions: []state.ConflictVersion{}}
	}
	for _, v := range sv.LocalConflict.Versions {
		if v.VersionID == id {
			return
		}
	}
	sv.LocalConflict.Versions = append(sv.LocalConflict.Versions, state.ConflictVersion{VersionID: id, Adapter: adapter})
}

// replaceConflictVersion records that the side of adapter in the Conflict
// moved on to id.
func replaceConflictVersion(sv *state.SaveState, adapter, id string) {
	if sv.LocalConflict == nil {
		sv.LocalConflict = &state.LocalConflict{Versions: []state.ConflictVersion{}}
	}
	for i, v := range sv.LocalConflict.Versions {
		if v.Adapter == adapter {
			sv.LocalConflict.Versions[i].VersionID = id
			return
		}
	}
	sv.LocalConflict.Versions = append(sv.LocalConflict.Versions, state.ConflictVersion{VersionID: id, Adapter: adapter})
}

// enqueue writes the archive of the local Version of w in the versions
// folder, then puts it in the queue: in place of the entry of the same
// Binding if one waits (never sent, so its base and Conflict stay), else
// at the end with the base of the Binding, attached to the Conflict whose
// side the Binding holds.
func (o *Ops) enqueue(st *state.State, w *work, finish bool, mark time.Duration) error {
	id := *w.local
	path := o.archivePath(id)
	if _, err := os.Stat(path); err != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := fsx.WriteArchiveFileOn(o.saveFS(), path, w.dir, w.m); err != nil {
			if errors.Is(err, version.ErrChanged) {
				w.unstable, w.cause, w.candidate = true, CauseUnstable, false
				return nil
			}
			w.fail(CauseWriteError, "the archive of this save could not be written in the state folder")
			return nil
		}
	}
	b := w.b
	entry := state.QueueEntry{
		Key: w.key, Adapter: b.Adapter, ProfileID: b.ProfileID, TitleID: b.TitleID,
		VersionID: id, SizeBytes: w.size, FromFinish: finish, Ref: o.refOf(*b),
	}
	// OKR-3: the session of a finish lasted from its prepare to the mark,
	// when that prepare ran in this process less than maxSessionAge before;
	// the duration goes with the commit.
	if start, ok := o.sessionStartOf(b.Adapter); ok && finish && mark >= start && mark-start <= maxSessionAge {
		entry.SessionDurationMS = ptrInt((mark - start).Milliseconds())
	}
	// An entry made by the folder of another Save (story 3.3: the player
	// bound that Save to this Game, then to another one) is not replaced:
	// it waits apart (INV-3).
	if i := slices.IndexFunc(st.Queue, func(e state.QueueEntry) bool {
		return !e.Detached && e.Adapter == b.Adapter && e.ProfileID == b.ProfileID && e.TitleID == b.TitleID &&
			(e.Ref == "" || e.Ref == entry.Ref)
	}); i >= 0 {
		old := st.Queue[i]
		entry.BaseVersionID, entry.BaseSizeBytes, entry.ConflictID = old.BaseVersionID, old.BaseSizeBytes, old.ConflictID
		delete(o.marks, old.VersionID)
		st.Queue[i] = entry
	} else {
		// The size of the base goes with it: a 409 or a refusal gives both
		// back to the Bindings (conflicted, rejected).
		entry.BaseVersionID, entry.BaseSizeBytes = copyID(b.BaseVersionID), copyInt(b.BaseSizeBytes)
		if b.ConflictID != "" && b.ConflictVersionID != nil && inConflict(saveState(st, w.key)) {
			entry.BaseVersionID, entry.BaseSizeBytes, entry.ConflictID = copyID(b.ConflictVersionID), nil, b.ConflictID
		}
		st.Queue = append(st.Queue, entry)
	}
	if finish {
		o.marks[id] = o.newMark(mark)
	}
	return nil
}

func (o *Ops) archivePath(id string) string {
	return filepath.Join(o.cfg.StateDir, versionsDir, strings.TrimPrefix(id, "sha256:")+".tar.zst")
}

// errNoProcessName: the catalogue has no version of the emulator for macOS.
var errNoProcessName = errors.New("the catalogue names no process of this emulator on this system")

// isRunning returns the check of the emulator of a: nil when the catalogue
// declares no process for this system, but on macOS, where it then never says
// that the emulator is closed.
func (o *Ops) isRunning(a *adapters.Adapter) func() (bool, error) {
	if o.driven() {
		return func() (bool, error) {
			s, err := o.emulatorState(a)
			return s == EmulatorOpen, err
		}
	}
	names := a.Processes[o.cfg.GOOS]
	if len(names) == 0 && o.cfg.GOOS == "darwin" {
		// Nothing would tell that it runs: nothing is written under it.
		return func() (bool, error) { return false, errNoProcessName }
	}
	if len(names) == 0 {
		return nil
	}
	return func() (bool, error) {
		if o.justOpened(a.Program()) {
			return true, nil // the system may not list it yet
		}
		set, err := o.cfg.Processes()
		if err != nil {
			return false, err
		}
		for _, n := range names {
			if procs.Has(set, n) {
				return true, nil
			}
		}
		return false, nil
	}
}

// runs reports whether the emulator of a is seen running now.
func (o *Ops) runs(a *adapters.Adapter) bool {
	running := o.isRunning(a)
	if running == nil {
		return false
	}
	yes, err := running()
	return err == nil && yes
}

// propagate writes the known Head of each Save into its Bindings that
// still hold their base (E02-REQ-24 to E02-REQ-28): never over a local
// change, never over a Version of the queue that the Service will not take
// as it is (a 409 is coming: the Conflict keeps it), never while a Conflict
// is open, never while the emulator runs. A Head of another Device is
// downloaded first, once per run, when the Service answered in this run
// (E02-REQ-43); it arrives in the folder of the local Binding, under the
// profile of this device (E02-REQ-45).
func (o *Ops) propagate(ctx context.Context, c *service.Client, st *state.State, ws []*work, md mode) {
	fetched := map[string]string{} // Head -> cause of a failed download
	for _, w := range ws {
		b := w.b
		if w.aside {
			continue
		}
		if w.switching {
			continue // switchPlaythroughs writes the Save of the active one
		}
		if w.failed || w.unstable {
			// No write waits for a Binding that cannot take one now: the loop
			// would otherwise try again at every turn.
			b.PendingWrite = nil
			continue
		}
		head, stale := heads(st, w.key, o.fresh)
		switch {
		case inConflict(saveState(st, w.key)),
			head == nil, sameID(head, b.BaseVersionID), sameID(head, w.local),
			w.local != nil && !sameID(w.local, b.BaseVersionID),
			w.local != nil && stale[*w.local]:
			b.PendingWrite = nil
			continue
		}
		archive := o.archivePath(*head)
		if cause := o.fetchMissing(ctx, c, st, *head, md, fetched); cause != "" {
			b.PendingWrite, w.cause = nil, cause
			continue
		}
		if o.driven() {
			if s, err := o.emulatorState(w.a); err != nil || s == EmulatorOpen {
				// Asked before the wait: the player closes it first.
				b.PendingWrite, w.cause = copyID(head), CauseEmulatorRunning
				w.item.Action = ActionFetch
				continue
			}
			if err := o.quietBeforeWrite(ctx, w); err != nil {
				b.PendingWrite, w.cause = nil, CauseFetchFailed
				continue
			}
		}
		if (md == modePrepare || o.driven()) && ctx.Err() != nil {
			// Story 4.3, INV-3, E04-REQ-100: a prepare past its gate, or
			// whose caller left (syncsave run gave up waiting for a busy
			// Daemon), writes nothing: the game may have started on the save
			// of this Device and be reading the folder, which the process
			// list does not always show. The Binding stays behind, unverified;
			// a later run writes the Head while the emulator does not run.
			b.PendingWrite, w.cause = nil, CauseFetchFailed
			continue
		}
		res, err := o.place(w, archive, head)
		switch {
		case err == nil:
			o.recordVault(b, res.Vaulted)
			b.PendingWrite = nil
			if !o.measure(w) {
				continue
			}
			if o.driven() && !sameID(w.local, head) {
				// Something else is in place already: it does not continue the
				// Version received, so the base stays, and the next
				// synchronisation opens a Conflict (INV-3, INV-4).
				continue
			}
			b.BaseVersionID, b.BaseSizeBytes = copyID(head), ptrInt(w.size)
			w.item.Written = res.Written
			w.item.Action = ActionFetch
		case errors.Is(err, fsx.ErrEmulatorRunning):
			b.PendingWrite, w.cause = copyID(head), CauseEmulatorRunning
			w.item.Action = ActionFetch
		case errors.Is(err, fsx.ErrLocalChanged):
			// Changed between the decision and the write: nothing written,
			// the state is measured again (local_changes).
			b.PendingWrite = nil
			o.measure(w)
		case errors.Is(err, fsx.ErrAbsent):
			b.PendingWrite = nil
			w.fail(CauseSaveAbsent, "the save folder is not on this device; nothing is sent nor written for it")
		case errors.Is(err, version.ErrNotPortable):
			b.PendingWrite = nil
			w.fail(CauseNonPortablePath, "a file name of the received save cannot be written on this system")
		case errors.Is(err, fsx.ErrLinked):
			// INV-3: a link is never replaced by a real folder (follow-up
			// review of story 3.4).
			b.PendingWrite = nil
			w.fail(CauseWriteError, "the save folder is a link this emulator does not follow; the link and its target are unchanged")
		case errors.Is(err, fsx.ErrNotDurable):
			// A power cut may still bring the old content back: the base does
			// not move, or that content would pass for a change made on the
			// Version received. The next run recovers and measures again.
			o.recordVault(b, res.Vaulted)
			b.PendingWrite = nil
			w.fail(CauseWriteError, "the received save is in place but the disk did not confirm it; the previous one is kept beside it")
		case errors.Is(err, fsx.ErrNotFileVersion):
			b.PendingWrite = nil
			w.fail(CauseWriteError, "the received save is not a save of one file; the save file is unchanged")
		default:
			b.PendingWrite = nil
			w.fail(CauseWriteError, "the received save could not be written; the folder is unchanged")
		}
	}
}

// recordVault keeps the vault archive of a Binding in its list, and the
// last vaultKeep archives only.
func (o *Ops) recordVault(b *state.Binding, vaulted string) {
	if vaulted == "" {
		return
	}
	rel, err := filepath.Rel(o.cfg.StateDir, vaulted)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)
	b.Vault = slices.DeleteFunc(b.Vault, func(v string) bool { return v == rel })
	b.Vault = append(b.Vault, rel)
	for len(b.Vault) > vaultKeep {
		_ = os.Remove(filepath.Join(o.cfg.StateDir, filepath.FromSlash(b.Vault[0])))
		b.Vault = b.Vault[1:]
	}
}

type sendOutcome int

const (
	sentOK sendOutcome = iota
	sentConflict
	sendOffline   // unreachable or busy: the entry and the rest wait
	sendKeepError // refused for now: the entry waits, its Binding fails
	sendDropError // refused for good: the entry leaves, its Binding fails
	// sendLicenceRefused: refused by the licence (403, story 7.2): the
	// entry and the rest wait, nothing fails (INV-3, INV-15).
	sendLicenceRefused
)

// flush sends the queue in order (PutBlob, then Commit); it stops at the
// first entry the Service cannot take now (unreachable or busy).
func (o *Ops) flush(ctx context.Context, c *service.Client, st *state.State, ws []*work) error {
	for i := 0; i < len(st.Queue); {
		e := st.Queue[i]
		if o.queueHeld(st, e) {
			// The player ignored this Save on this Device, or its Game waits
			// for a confirmation or changed: its Version is not sent and
			// stays in the queue (INV-1, INV-3).
			i++
			continue
		}
		outcome, cause, resp, problem := o.send(ctx, c, st, e)
		switch outcome {
		case sendOffline:
			return nil
		case sendLicenceRefused:
			// The Service refused the upload for the licence: the queue
			// waits as it is and the Saves say why (E07-REQ-36).
			st.LicenceRefusal = cause
			return o.save(st)
		case sentOK:
			st.Queue = slices.Delete(st.Queue, i, i+1)
			// cause is the licence refusal of the archive when the Service
			// validated a Version it already kept (commitRefusedBlob): the
			// refusal still holds for the next entries.
			st.LicenceRefusal = cause
			o.accepted(st, e, resp)
			// The Version of this Binding went to the Service in this run, even
			// when it was queued by an earlier one.
			for _, w := range ws {
				if !w.failed && w.b.Adapter == e.Adapter && w.b.ProfileID == e.ProfileID && w.b.TitleID == e.TitleID {
					w.item.Action = ActionUpload
				}
			}
		case sentConflict:
			st.Queue = slices.Delete(st.Queue, i, i+1)
			o.conflicted(st, ws, e, problem)
		case sendKeepError:
			failHolders(ws, e, cause)
			i++
			if cause == CauseStorageUnavailable || cause == CauseStorageRefused {
				// The storage of the player does not answer, or refuses to
				// write: the next entries would each wait for it as well.
				// They stay queued, failed with the same cause, for the next
				// tick.
				for _, rest := range st.Queue[i:] {
					failHolders(ws, rest, cause)
				}
				i = len(st.Queue)
			}
		case sendDropError:
			st.Queue = slices.Delete(st.Queue, i, i+1)
			failHolders(ws, e, cause)
			o.rejected(st, e)
		}
		if err := o.save(st); err != nil {
			return err
		}
	}
	// The whole queue went through without a licence refusal (sent, in
	// conflict, refused for another reason, or empty): a refusal recorded
	// earlier no longer holds anything back (E07-REQ-34).
	if st.LicenceRefusal != "" {
		st.LicenceRefusal = ""
		return o.save(st)
	}
	return nil
}

// send uploads and commits one entry. For sendOffline, cause is
// too_many_uploads when the Service is busy, "" when unreachable. A Player
// with a storage of their own gets the archive there, and the commit
// declares it (story 8.1); st.Storage may change (the caller saves st).
func (o *Ops) send(ctx context.Context, c *service.Client, st *state.State, e state.QueueEntry) (sendOutcome, string, protocol.CommitResponse, protocol.Problem) {
	f, err := os.Open(o.archivePath(e.VersionID))
	if err != nil {
		return sendDropError, CauseArchiveMissing, protocol.CommitResponse{}, protocol.Problem{}
	}
	// A closure: f is opened again below.
	defer func() { f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return sendDropError, CauseArchiveMissing, protocol.CommitResponse{}, protocol.Problem{}
	}
	if st.Storage == nil {
		// NopCloser: net/http closes a request body that is an io.Closer;
		// f is closed here.
		if _, err := c.PutBlob(ctx, e.VersionID, io.NopCloser(f), info.Size()); err != nil {
			if code := licenceRefusal(err); code != "" {
				// The commit is still tried: the Service validates a Version
				// its Save already keeps (follow-up review of story 7.2).
				return commitRefusedBlob(ctx, c, e, code)
			}
			if !service.IsCode(err, protocol.CodePlayerStorageConnected) {
				outcome, cause := classify(err)
				return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
			}
			// Another Device connected the storage of the Player.
			if ok, outcome, cause := o.sendAdopted(ctx, c, st); !ok {
				return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
			}
			// The transport of the refused PUT may still read f after
			// PutBlob returned: the archive is read again from a new file
			// (follow-up review of story 8.1).
			f.Close()
			if f, err = os.Open(o.archivePath(e.VersionID)); err != nil {
				return sendDropError, CauseArchiveMissing, protocol.CommitResponse{}, protocol.Problem{}
			}
		}
	}
	if st.Storage != nil && st.LicenceRefusal != "" {
		// The licence refused new Versions at the last try (story 7.2): the
		// commit is tried first, so that a refused Version is not written
		// again to the storage of the Player at every try; a Version the
		// Save keeps is still validated (follow-up review of story 8.1).
		// blob_missing means the licence no longer refuses this Version
		// (it would answer 403): its archive is sent as usual.
		resp, err := c.Commit(ctx, commitRequest(e))
		if !service.IsCode(err, protocol.CodeBlobMissing) {
			return refusedCommit(resp, err, st.LicenceRefusal)
		}
	}
	var blob *protocol.CommitBlob
	if st.Storage != nil && st.Storage.Error == CauseStorageAuthFailed {
		if err := o.refreshStorage(ctx, c, st); err != nil {
			return sendKeepError, CodeStorageKindUnsupported, protocol.CommitResponse{}, protocol.Problem{}
		}
	}
	if st.Storage != nil {
		var outcome sendOutcome
		var cause string
		if blob, outcome, cause = o.putStorageBlob(ctx, c, st, e, f, info.Size()); blob == nil {
			return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
		}
	}
	req := commitRequest(e)
	req.Blob = blob
	resp, err := c.Commit(ctx, req)
	if blob != nil && service.IsCode(err, protocol.CodeStorageChanged) {
		// The storage of the Player was replaced, on the web account space
		// or another Device, since this Device read its credential (story
		// 8.4): the credential is read again, the archive written to the
		// new storage, and the commit tried once more. Any failure leaves
		// the entry queued (INV-3).
		if ok, outcome, cause := o.sendAdopted(ctx, c, st); !ok {
			return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
		}
		f.Close()
		if f, err = os.Open(o.archivePath(e.VersionID)); err != nil {
			return sendDropError, CauseArchiveMissing, protocol.CommitResponse{}, protocol.Problem{}
		}
		var outcome sendOutcome
		var cause string
		if blob, outcome, cause = o.putStorageBlob(ctx, c, st, e, f, info.Size()); blob == nil {
			return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
		}
		req.Blob = blob
		resp, err = c.Commit(ctx, req)
		if service.IsCode(err, protocol.CodeStorageChanged) {
			// Changed again in between: the next sync tries again.
			return sendKeepError, protocol.CodeStorageChanged, protocol.CommitResponse{}, protocol.Problem{}
		}
	}
	if err == nil {
		if blob != nil {
			o.recheckPlayerBlob(ctx, c, st, e, f)
		}
		return sentOK, "", resp, protocol.Problem{}
	}
	var pe *service.ProblemError
	if errors.As(err, &pe) && pe.Status == 409 && pe.Problem.Code == protocol.CodeHeadChanged {
		if blob != nil {
			// The Version is kept in a Conflict: its archive must be there
			// as well.
			o.recheckPlayerBlob(ctx, c, st, e, f)
		}
		return sentConflict, "", protocol.CommitResponse{}, pe.Problem
	}
	if code := licenceRefusal(err); code != "" {
		return sendLicenceRefused, code, protocol.CommitResponse{}, protocol.Problem{}
	}
	outcome, cause := classify(err)
	return outcome, cause, protocol.CommitResponse{}, protocol.Problem{}
}

// commitRequest is the commit of a queue entry, without an archive of the
// storage of the Player.
func commitRequest(e state.QueueEntry) protocol.CommitRequest {
	req := protocol.CommitRequest{Key: e.Key, VersionID: e.VersionID, BaseVersionID: e.BaseVersionID, SessionDurationMS: e.SessionDurationMS}
	if e.ConflictID != "" {
		req.ConflictID = &e.ConflictID
	}
	return req
}

// commitRefusedBlob tries the commit of an entry whose archive the Service
// refused for the licence (refused, the code of that refusal): the Service
// still validates a Version its Save already keeps (INV-15: a Version an
// earlier upload or another Device left in the Backup), so the entry
// leaves the queue instead of waiting for nothing (follow-up review of
// story 7.2). A Version it does not keep is refused (403 with a licence
// code, or blob_missing when its archive never reached the Service): the
// entry and the rest of the queue wait, nothing fails and nothing is
// dropped (INV-3). A 409 is the Conflict of a kept Version, as for any
// commit; unreachable or busy, the queue waits as usual.
func commitRefusedBlob(ctx context.Context, c *service.Client, e state.QueueEntry, refused string) (sendOutcome, string, protocol.CommitResponse, protocol.Problem) {
	resp, err := c.Commit(ctx, commitRequest(e))
	return refusedCommit(resp, err, refused)
}

// refusedCommit sorts the answer of a commit tried under a licence refusal,
// as commitRefusedBlob tells.
func refusedCommit(resp protocol.CommitResponse, err error, refused string) (sendOutcome, string, protocol.CommitResponse, protocol.Problem) {
	if err == nil {
		return sentOK, refused, resp, protocol.Problem{}
	}
	var pe *service.ProblemError
	if !errors.As(err, &pe) {
		return sendOffline, "", protocol.CommitResponse{}, protocol.Problem{}
	}
	if pe.Status == 409 && pe.Problem.Code == protocol.CodeHeadChanged {
		return sentConflict, "", protocol.CommitResponse{}, pe.Problem
	}
	if pe.Status == 503 && pe.Problem.Code == protocol.CodeTooManyUploads {
		return sendOffline, protocol.CodeTooManyUploads, protocol.CommitResponse{}, protocol.Problem{}
	}
	if code := licenceRefusal(err); code != "" {
		refused = code
	}
	return sendLicenceRefused, refused, protocol.CommitResponse{}, protocol.Problem{}
}

// classify sorts a failed call: unreachable or busy (the queue waits), an
// error that may pass later (5xx, 401, sync_disabled: the entry waits), or
// a refusal of this Version (other 4xx: the entry leaves; the next sync
// tries again from the save folder).
func classify(err error) (sendOutcome, string) {
	var pe *service.ProblemError
	if !errors.As(err, &pe) {
		return sendOffline, ""
	}
	switch {
	case pe.Status == 503 && pe.Problem.Code == protocol.CodeTooManyUploads:
		return sendOffline, protocol.CodeTooManyUploads
	case pe.Status >= 500, pe.Status == 401, pe.Problem.Code == protocol.CodeSyncDisabled:
		return sendKeepError, causeOf(pe)
	default:
		return sendDropError, causeOf(pe)
	}
}

// failHolders fails the Binding of an entry and the Bindings that hold its
// Version.
func failHolders(ws []*work, e state.QueueEntry, cause string) {
	for _, w := range ws {
		if w.failed && !w.onlyRemoved() || w.a == nil {
			continue
		}
		if (w.b.Adapter == e.Adapter && w.b.ProfileID == e.ProfileID && w.b.TitleID == e.TitleID) || sameID(w.local, &e.VersionID) {
			if storageCauses[cause] {
				w.fail(cause, "the storage of the player did not take this save ("+cause+"); it stays queued on this device")
				continue
			}
			w.fail(cause, "the Service did not accept this save ("+cause+")")
		}
	}
}

// accepted records a Version the Service made the Head (200), and the id
// of its Save: a Save first committed by this device is then followed
// through the cursor of the changes feed, without a full list at each run.
func (o *Ops) accepted(st *state.State, e state.QueueEntry, resp protocol.CommitResponse) {
	sv := st.SaveOf(e.Key)
	sv.ServiceHead = copyID(&resp.Head)
	st.SetKnownHead(e.Key, &resp.Head, resp.HeadInfo)
	if resp.SaveID != "" {
		sv.SaveID = resp.SaveID
	}
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if b.Adapter != e.Adapter || b.ProfileID != e.ProfileID || b.TitleID != e.TitleID {
			continue
		}
		if sameID(b.BaseVersionID, &e.VersionID) || sameID(b.ConflictVersionID, &e.VersionID) {
			b.BaseVersionID, b.BaseSizeBytes = copyID(&e.VersionID), ptrInt(e.SizeBytes)
		}
		if sameID(b.ConflictVersionID, &e.VersionID) {
			b.ConflictID, b.ConflictVersionID = "", nil
		}
	}
	// OKR-4: the delay from the emulator closing, on the monotonic clock of
	// this process; a Version of a finish in an earlier process has none.
	// Story 5.1, INV-16: a sleep in between makes the measure interrupted;
	// it is never completed by the system time.
	if m, ok := o.marks[e.VersionID]; ok && o.sleptSince(m) {
		st.UploadDelays = append(st.UploadDelays, state.UploadDelay{VersionID: e.VersionID, Interrupted: true})
		delete(o.marks, e.VersionID)
	} else if ok {
		st.UploadDelays = append(st.UploadDelays, state.UploadDelay{VersionID: e.VersionID, DelayMS: (o.cfg.Clock.Now() - m.at).Milliseconds()})
		delete(o.marks, e.VersionID)
	} else if e.FromFinish {
		st.UploadDelays = append(st.UploadDelays, state.UploadDelay{VersionID: e.VersionID, Interrupted: true})
	}
}

// conflicted records a 409 head_changed: the Service kept the Version in
// an open Conflict (INV-4). A Binding whose base had moved to that Version
// gets back the base the Service knows.
//
// The Binding of the entry holds a side of the Conflict only when the
// answer names its Version as one (conflict_versions): a commit attached to
// a Conflict whose incoming side moved meanwhile keeps the Version in the
// history without making it a side. The Binding then holds no side
// (conflict, no Version to adopt as its base when the Conflict is closed
// elsewhere), so that a Version never offered to the choice is never taken
// for the outcome of the Conflict (INV-5); its folder is left as it is
// (INV-3).
func (o *Ops) conflicted(st *state.State, ws []*work, e state.QueueEntry, p protocol.Problem) {
	sv := st.SaveOf(e.Key)
	sv.ServiceConflictID = p.ConflictID
	if p.Head != nil {
		sv.ServiceHead = copyID(p.Head)
	}
	if p.SaveID != "" {
		sv.SaveID = p.SaveID
	}
	side := slices.Contains(p.ConflictVersions, e.VersionID)
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if sameID(b.BaseVersionID, &e.VersionID) {
			b.BaseVersionID, b.BaseSizeBytes = copyID(e.BaseVersionID), copyInt(e.BaseSizeBytes)
		}
		if !e.Detached && b.Adapter == e.Adapter && b.ProfileID == e.ProfileID && b.TitleID == e.TitleID {
			b.ConflictID, b.ConflictVersionID = p.ConflictID, nil
			if side {
				b.ConflictVersionID = copyID(&e.VersionID)
			}
		}
	}
	if p.Head != nil {
		addConflictVersion(sv, *p.Head, holder(ws, e.Key, *p.Head))
	}
	if side {
		addConflictVersion(sv, e.VersionID, e.Adapter)
	} else if sv.LocalConflict != nil {
		// A side recorded when the entry was queued, which the Service did
		// not take: the local list shows the sides the Service names.
		sv.LocalConflict.Versions = slices.DeleteFunc(sv.LocalConflict.Versions, func(v state.ConflictVersion) bool {
			return v.VersionID == e.VersionID
		})
		for _, id := range p.ConflictVersions {
			addConflictVersion(sv, id, holder(ws, e.Key, id))
		}
	}
	delete(o.marks, e.VersionID)
	// The items of the Save say what happened: the Binding of the entry is
	// in the Conflict; a fetch decided before the 409 wrote nothing.
	for _, w := range ws {
		if w.failed || w.key != e.Key {
			continue
		}
		switch {
		case w.b.Adapter == e.Adapter && w.b.ProfileID == e.ProfileID && w.b.TitleID == e.TitleID:
			w.item.Action = ActionConflict
		case w.item.Action == ActionFetch && !w.item.Written:
			w.item.Action = ActionNone
		}
	}
}

// rejected undoes the base moved to a Version the Service refused for
// good: its Bindings get back the base of the entry, so that the Version
// is neither lost nor written over. A refused Version that was to join an
// open Conflict gives back the side the Service holds, the base of the
// entry: only a Version the Service received may become a base when the
// Conflict is closed elsewhere.
func (o *Ops) rejected(st *state.State, e state.QueueEntry) {
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if sameID(b.BaseVersionID, &e.VersionID) {
			b.BaseVersionID, b.BaseSizeBytes = copyID(e.BaseVersionID), copyInt(e.BaseSizeBytes)
		}
		if e.ConflictID != "" && b.Adapter == e.Adapter && b.ProfileID == e.ProfileID && b.TitleID == e.TitleID &&
			sameID(b.ConflictVersionID, &e.VersionID) {
			b.ConflictVersionID = copyID(e.BaseVersionID)
		}
	}
	delete(o.marks, e.VersionID)
}

// settle gives every Binding its state (E02-REQ-40), in this order:
// failed, conflict, upload_pending, local_changes, behind, an emptied
// folder (failed), up_to_date.
//
// In a prepare, a source Binding that would be up_to_date or behind is
// unverified (cause offline) when the Service did not answer within the
// gate, or its Head could not be downloaded in it (E02-REQ-44).
func (o *Ops) settle(st *state.State, ws []*work, serviceCause string, md mode) SyncResult {
	res := SyncResult{Items: make([]SyncItem, 0, len(ws))}
	licenceCause := o.uploadCause(st)
	for _, w := range ws {
		b := w.b
		if w.aside {
			it := w.item
			it.State, it.Cause = b.State, b.Cause
			res.Items = append(res.Items, it)
			continue
		}
		sv := saveState(st, w.key)
		head := knownHead(st, w.key, o.fresh)
		var s, cause string
		switch {
		case w.onlyRemoved():
			s, cause = o.removedState(st, *b, w.a, w.key)
			w.item.Error = ""
			if s == StateUploadPending && serviceCause != "" {
				// What was played before the deletion could not be sent.
				s, cause = StateFailed, serviceCause
				w.item.Error = "the Service answered with an error (" + serviceCause + ")"
			}
		case w.failed:
			s, cause = StateFailed, w.cause
		case serviceCause != "":
			s, cause = StateFailed, serviceCause
			w.item.Error = "the Service answered with an error (" + serviceCause + ")"
		case inConflict(sv):
			s = StateConflict
		case queued(st, w.key, w.local):
			s = StateUploadPending
		case w.unstable:
			s, cause = StateLocalChanges, w.cause
		case w.local != nil && !sameID(w.local, b.BaseVersionID):
			s = StateLocalChanges
		case head != nil && !sameID(head, b.BaseVersionID):
			s, cause = StateBehind, w.cause
		case w.local == nil && b.BaseVersionID != nil && w.removed:
			// Another Playthrough could not take the place yet.
			s, cause = StateBehind, cmp.Or(w.cause, CauseSaveRemoved)
		case w.local == nil && b.BaseVersionID != nil:
			// The folder holds no file any more: the deletion is never sent.
			s, cause = StateFailed, CauseShrinkUnconfirmed
			w.item.Error = "this save holds no file any more; an empty save is never sent"
		case b.BaseVersionID == nil && head == nil:
			s, cause = StateUpToDate, CauseEmpty
		case sv != nil && sameID(sv.ServiceHead, b.BaseVersionID):
			s = StateUpToDate
		default:
			s, cause = StateBehind, CauseHeadUnknown
		}
		if w.switching && s == StateUpToDate {
			// What the folder holds is safe, but another progress is to come.
			s, cause = StateBehind, w.cause
		}
		s, cause = withLicence(s, cause, licenceCause)
		if md == modePrepare && w.source && w.a != nil && (s == StateUpToDate || s == StateBehind) && cause != CauseSaveRemoved &&
			(!o.fresh || cause == CauseFetchFailed) {
			s, cause = StateUnverified, CauseOffline
		}
		if w.a != nil {
			b.State, b.Cause = s, cause
			b.LocalVersionID = copyID(w.local)
		}
		it := w.item
		it.State, it.Cause = s, cause
		if w.local != nil {
			it.VersionID = *w.local
		}
		if head != nil {
			it.Head = *head
		}
		it.ConflictID = b.ConflictID
		if it.ConflictID == "" && sv != nil {
			it.ConflictID = sv.ServiceConflictID
		}
		res.Items = append(res.Items, it)
	}
	return res
}

// queued reports whether the content local of a Binding of the Save key
// waits in the queue: an entry carries exactly that Version, whichever
// Binding queued it. An entry of the Binding whose Version is no longer its
// content does not count: the state then follows the content.
func queued(st *state.State, key protocol.SaveKey, local *string) bool {
	if local == nil {
		return false
	}
	for _, e := range st.Queue {
		if e.Key == key && e.VersionID == *local {
			return true
		}
	}
	return false
}

// gc removes the archives of the versions folder that neither the queue,
// nor a known Head, nor a pending write needs.
func (o *Ops) gc(st *state.State) {
	dir := filepath.Join(o.cfg.StateDir, versionsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	keep := map[string]bool{}
	add := func(id *string) {
		if id != nil {
			keep[strings.TrimPrefix(*id, "sha256:")+".tar.zst"] = true
		}
	}
	for _, e := range st.Queue {
		add(&e.VersionID)
	}
	for _, sv := range st.Saves {
		add(knownHead(st, sv.Key, o.fresh))
	}
	for _, b := range st.Bindings {
		add(b.PendingWrite)
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// Status reports the state of every Binding without calling the Service:
// the states of the last synchronisation, measured again for a folder that
// changed since or that was never synchronised.
func (o *Ops) Status(_ context.Context) (StatusResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return StatusResult{}, err
	}
	found, err := o.detectRecovered(st)
	// While macOS waits for the player, the states are those of the last
	// synchronisation: nothing is deduced from the folders.
	waiting := isFolderWaiting(err)
	if err != nil && !waiting {
		return StatusResult{}, err
	}
	res := StatusResult{Enrolled: st.Enrolled(), Saves: []StatusSave{}, QueueLength: len(st.Queue), UploadDelays: slices.Clone(st.UploadDelays),
		Offline: o.offline}
	if res.UploadDelays == nil {
		res.UploadDelays = []state.UploadDelay{}
	}
	res.Sessions = slices.Clone(st.Sessions)
	if res.Sessions == nil {
		res.Sessions = []state.Session{}
	}
	res.Catalog = o.catalogResult(st)
	res.Licence = o.licenceStatus(st)
	res.UpdateFailure = o.updateFailureCopy()
	res.DaemonVersion = o.cfg.DaemonVersion
	res.UpdateProgress = o.updateProgress()
	res.Update = o.updateStateOf()
	res.DeniedEmulators = o.deniedEmulators()
	if waiting {
		res.FolderAccess = FolderAccessWaiting
	}
	index := map[protocol.SaveKey]int{}
	for _, b := range st.Bindings {
		sb := StatusBinding{Adapter: b.Adapter, ProfileID: b.ProfileID, State: b.State, Cause: b.Cause,
			BaseVersionID: copyID(b.BaseVersionID), PendingWrite: copyID(b.PendingWrite)}
		var key protocol.SaveKey
		if a, ok := o.cat.Lookup(b.Adapter); ok {
			sb.DisplayName = a.DisplayName
			key = o.keyWith(a, b.TitleID, b.SlotID)
			if !waiting {
				o.statusOf(&sb, b, a, found, st, key)
			} else if sb.State == "" {
				sb.State, sb.Cause = StateUnverified, CodeFolderWaiting
			}
			// The licence may have changed since the last synchronisation.
			sb.State, sb.Cause = withLicence(sb.State, sb.Cause, res.Licence.Cause)
		} else {
			// No key: the Adapter is no longer in the catalogue.
			sb.State, sb.Cause = StateFailed, CauseUnknownAdapter
		}
		i, ok := index[key]
		if !ok {
			i = len(res.Saves)
			index[key] = i
			res.Saves = append(res.Saves, StatusSave{Key: key, Bindings: []StatusBinding{}})
			if sv := saveState(st, key); inConflict(sv) {
				c := &StatusConflict{ConflictID: sv.ServiceConflictID, Versions: []state.ConflictVersion{}}
				if sv.LocalConflict != nil {
					c.Versions = append(c.Versions, sv.LocalConflict.Versions...)
				}
				res.Saves[i].Conflict = c
			}
		}
		res.Saves[i].Bindings = append(res.Saves[i].Bindings, sb)
	}
	res.Saves = o.launchNeeded(st, found, res.Saves)
	slices.SortStableFunc(res.Saves, func(a, b StatusSave) int {
		if c := strings.Compare(a.Key.TitleID, b.Key.TitleID); c != 0 {
			return c
		}
		return strings.Compare(a.Key.FormatFamily, b.Key.FormatFamily)
	})
	return res, nil
}

// statusOf measures a Binding of the Save key again when its folder changed
// since the last synchronisation or was never synchronised; content that
// waits in the queue is upload_pending, as in settle.
func (o *Ops) statusOf(sb *StatusBinding, b state.Binding, a *adapters.Adapter, found detect.Result, st *state.State, key protocol.SaveKey) {
	sv := saveState(st, key)
	sp, ok := spotOf(found, b)
	if !ok {
		if !o.deleted(found, &b) && !o.neverHeld(found, &b) {
			sb.State = StateFailed
			sb.Cause, _ = o.absent(found, &b)
			return
		}
		s, cause := o.removedState(st, b, a, key)
		if s == StateUploadPending && b.State == StateFailed && b.Cause != CauseSaveAbsent {
			return // why the last synchronisation could not send it
		}
		sb.State, sb.Cause = s, cause
		return
	}
	m, err := manifestOf(o.saveFS(), sp, a)
	if err != nil {
		if sb.State == "" {
			sb.State, sb.Cause = StateFailed, o.readCause(err)
		}
		return
	}
	var local *string
	if len(m.Files) > 0 {
		if id, err := m.ID(); err == nil {
			local = &id
		}
	}
	if sb.State != "" && sameID(local, b.LocalVersionID) {
		return
	}
	sb.Cause = ""
	switch {
	case inConflict(sv):
		sb.State = StateConflict
	case queued(st, key, local):
		sb.State = StateUploadPending
	case local != nil && !sameID(local, b.BaseVersionID):
		sb.State = StateLocalChanges
	case local == nil && b.BaseVersionID != nil:
		sb.State, sb.Cause = StateFailed, CauseShrinkUnconfirmed
	case local == nil:
		sb.State, sb.Cause = StateUpToDate, CauseEmpty
	case sv != nil && sameID(sv.ServiceHead, b.BaseVersionID):
		sb.State = StateUpToDate
	default:
		sb.State, sb.Cause = StateBehind, CauseHeadUnknown
	}
}

// ConfirmShrink records that the player wants to send the current Version
// of a save although it is much smaller than its base (E02-REQ-35); the
// next synchronisation sends it.
func (o *Ops) ConfirmShrink(_ context.Context, adapter, titleID string) (ConfirmResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	a, ok := o.cat.Lookup(adapter)
	if !ok {
		return ConfirmResult{}, o.unknownAdapter(adapter)
	}
	title := a.CanonicalTitle(strings.TrimSpace(titleID))
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ConfirmResult{}, err
	}
	found, err := o.detect(st)
	if err != nil {
		return ConfirmResult{}, err
	}
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if b.Adapter != a.ID || b.TitleID != title {
			continue
		}
		sp, ok := spotOf(found, *b)
		if !ok {
			return ConfirmResult{}, opErr(CodeUnknownSave, "the save %s of %s is not on this device", title, a.DisplayName)
		}
		m, err := manifestOf(o.saveFS(), sp, a)
		if err != nil {
			return ConfirmResult{}, err
		}
		if len(m.Files) == 0 {
			return ConfirmResult{}, opErr(CodeEmptyVersion, "the save %s of %s holds no file: an empty save is never sent", title, a.DisplayName)
		}
		id, err := m.ID()
		if err != nil {
			return ConfirmResult{}, err
		}
		b.ShrinkConfirmed = &id
		if err := o.save(st); err != nil {
			return ConfirmResult{}, err
		}
		return ConfirmResult{Adapter: a.ID, ProfileID: b.ProfileID, TitleID: title, VersionID: id}, nil
	}
	return ConfirmResult{}, opErr(CodeUnknownSave, "%s has no linked save %s; run syncsave scan", a.DisplayName, title)
}

// Tick is one turn of the Daemon loop (E02-REQ-36, E02-REQ-38), every few
// seconds: an emulator that ran at the previous turn and runs no more gets
// a finish, and one that runs now and did not run then gets its Heads
// fetched without any write while it runs (story 4.3, E04-REQ-96,
// E04-REQ-97), unless a prepare opened its session; else a Binding whose
// pending write may now happen gets a sync;
// else, retryEvery after the last synchronisation, a sync is run again for
// a queue that waits, a save that was not stable yet (it is sent once
// stable) or a failure that may pass (retryable); else, PollEvery after
// the last synchronisation, a sync polls the changes feed (AD-17). Nothing
// happens before enrolment. On a Mac whose system waits for the player, it does
// nothing; the pass that was put off runs at the first turn after the answer.
func (o *Ops) Tick(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.updateLeft("") {
		// An installer is about to stop this Daemon: nothing starts.
		return nil
	}
	if o.access != nil && o.access.waiting() {
		return nil
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	if o.postponed {
		return o.goOn(ctx, st)
	}
	// Story 5.1, E05-REQ-26: a sleep since the previous tick (the device
	// woke up, often without network before) makes the catch-up due at
	// once, without waiting for retryEvery.
	woke := o.wokeSinceLastTick()
	// Story 6.2, E06-REQ-38: the network coming back (the Wi-Fi of a
	// handheld) makes the catch-up due at once as well.
	rose := o.networkRose()
	if !st.Enrolled() {
		return nil
	}
	now := o.cfg.Clock.Now()
	set, perr := o.cfg.Processes()
	if perr == nil {
		running := runningAdapters(o.cat, o.cfg.GOOS, set)
		if o.learnPrograms(st, running) {
			if err := o.save(st); err != nil {
				return err
			}
		}
		var closed, started []string
		for id := range o.running {
			if !running[id] {
				closed = append(closed, id)
			}
		}
		// Story 4.3, E04-REQ-96: an emulator that runs now and did not run
		// at the previous tick has started. The first tick of the process
		// knows no previous list: an emulator already running then is not
		// a start.
		if o.running != nil {
			for id := range running {
				if !o.running[id] {
					started = append(started, id)
				}
			}
		}
		o.running = running
		// The end of a game counts once its save is dealt with.
		if len(running) > 0 {
			o.notice.play(true)
		}
		defer func() { o.notice.play(len(o.running) > 0) }()
		for id := range running {
			o.seen[id] = now
		}
		if len(closed) > 0 || len(started) > 0 {
			slices.Sort(closed)
			slices.Sort(started)
			var errs []error
			ran := false
			// Story 5.1, OKR-3: the emulators closed that a session opened by
			// an alias covers (dolphin-emu: three Adapters) close it in one run,
			// so that one game counts once.
			for _, c := range o.closedGroups(st, closed) {
				// OKR-4: the emulator exited after the last tick that saw it
				// run. That tick is the mark: the delay is never under-estimated
				// (it may be over-estimated by one tick period at most), and a
				// tick whose process list could not be read does not move it.
				mark, known := time.Duration(0), false
				for _, id := range c.ids {
					if m, ok := o.seen[id]; ok && (!known || m > mark) {
						mark, known = m, true
					}
					delete(o.seen, id)
				}
				if !known {
					mark = now
				}
				ran = true
				o.sessionName = c.name
				_, err := o.run(ctx, c.ids, modeClosed, mark)
				o.sessionName = ""
				if err != nil {
					errs = append(errs, err)
				}
			}
			if ran {
				// The runs of the closes changed the state: read it again.
				if st, err = state.Load(o.cfg.StateDir); err != nil {
					return errors.Join(append(errs, err)...)
				}
			}
			for _, id := range started {
				// A session opened by a prepare (syncsave run) already fetched
				// the Heads of this game: nothing to do.
				// The same for a session opened by an alias that covers it.
				if _, open := st.OpenSessions[id]; open || o.groupSessionOf(st.OpenSessions, id) != "" {
					continue
				}
				ran = true
				if _, err := o.run(ctx, []string{id}, modeStarted, now); err != nil {
					errs = append(errs, err)
				}
			}
			if ran {
				return errors.Join(errs...)
			}
		}
		if ids := o.savedInGame(st, now); len(ids) > 0 {
			res, err := o.run(ctx, ids, modePlaying, now)
			if err == nil {
				o.playTold(res, ids)
			}
			return err
		}
		if o.playUnsure() {
			_, err := o.run(ctx, nil, modePoll, now)
			return err
		}
		for _, b := range st.Bindings {
			if b.PendingWrite != nil && !running[b.Adapter] {
				_, err := o.run(ctx, nil, modePoll, now)
				return err
			}
		}
	}
	if (o.sendableQueue(st) || retryable(st)) && (!o.ran || now-o.lastRun >= retryEvery || woke || rose) {
		_, err := o.run(ctx, nil, modePoll, now)
		return err
	}
	// AD-17: the changes feed is polled every PollEvery on the monotonic
	// clock, so that a Head sent by another Device arrives without a
	// command.
	elapsed := now
	if o.ran {
		elapsed = now - o.lastRun
	}
	if elapsed >= o.cfg.PollEvery || perr == nil && min(elapsed, now-o.lastPeek) >= o.cfg.PeekEvery && o.news(ctx, st, now) {
		_, err := o.run(ctx, nil, modePoll, now)
		return err
	}
	return nil
}

// news asks the changes feed, for the desktop application and while no emulator
// runs, whether another Device sent something since the last synchronisation: a
// small question, where a synchronisation measures every save. A Service that
// does not answer has no news. Called with mu held.
func (o *Ops) news(ctx context.Context, st *state.State, now time.Duration) bool {
	if !o.isDesktop() || len(o.running) > 0 || !validCursor(st.ChangesCursor) {
		return false
	}
	o.lastPeek = now
	c, err := o.client(st)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, peekTimeout)
	defer cancel()
	out, err := c.Changes(ctx, st.ChangesCursor)
	return err == nil && (o.offline || out.Full || len(out.Saves) > 0)
}

// networkRose reports whether Config.NetworkUp went from down to up since
// the previous reading, and notes this one; false at the first reading and
// without NetworkUp. Called with mu held.
func (o *Ops) networkRose() bool {
	if o.cfg.NetworkUp == nil {
		return false
	}
	up := o.cfg.NetworkUp()
	rose := o.netKnown && !o.netUp && up
	o.netUp, o.netKnown = up, true
	return rose
}

// transientCauses are the failures that may pass without the player: a
// folder that could not be read or written, an error of the Service
// (storage_error stands for its 5xx), a synchronisation the Service
// disabled for a while.
var transientCauses = map[string]bool{
	CauseReadError:            true,
	CauseFolderDenied:         true,
	CauseWriteError:           true,
	CauseStorageError:         true,
	protocol.CodeSyncDisabled: true,
	// The storage of the Player (story 8.1): out of reach, refusing the
	// credential until a reconnection, or refusing to write for a while
	// (the run then leaves it alone), or holding a file that is not the
	// archive under the key of a Version.
	CauseStorageUnavailable: true,
	CauseStorageAuthFailed:  true,
	CauseStorageRefused:     true,
	CauseStorageBlobInvalid: true,
	// The storage changed again while the Daemon took the new one (story
	// 8.4): the next sync reads the credential again.
	protocol.CodeStorageChanged: true,
	// A kind of storage this version does not know (story 8.2): the next
	// sync asks again, once SyncSave is updated or the storage replaced.
	CodeStorageKindUnsupported: true,
}

// retryable reports whether a Binding waits for a synchronisation that may
// succeed later without the player: content that was still changing
// (local_changes, unstable: E02-REQ-34, E02-REQ-36), a Binding a prepare
// left unverified, a Head whose download failed (behind, fetch_failed, or a
// kind of storage this version does not know), or
// a failure of transientCauses.
func retryable(st *state.State) bool {
	for _, b := range st.Bindings {
		switch {
		case b.State == StateLocalChanges && b.Cause == CauseUnstable,
			b.State == StateUnverified,
			b.State == StateBehind && (b.Cause == CauseFetchFailed || b.Cause == CodeStorageKindUnsupported),
			b.State == StateFailed && transientCauses[b.Cause]:
			return true
		}
	}
	return false
}

func sameID(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func copyID(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func ptrInt(v int64) *int64 { return &v }

func copyInt(p *int64) *int64 {
	if p == nil {
		return nil
	}
	return ptrInt(*p)
}
