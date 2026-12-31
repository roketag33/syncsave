package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// ConflictsResult lists the open Conflicts of the Player (E02-REQ-49).
// Offline is true when the Service could not be reached: the list then
// holds the Conflicts this device knows, with what it knows of them; none
// of their Versions can be chosen until the Service is reachable (Resolve
// needs it), while postponing (Later) works offline.
type ConflictsResult struct {
	Conflicts []ConflictEntry `json:"conflicts"`
	Offline   bool            `json:"offline"`
}

// ConflictEntry is an open Conflict: its Versions in the order the Service
// received them (INV-5, INV-16). No Version is marked or preselected.
// ConflictID is "" for a Conflict found on this device and not yet sent.
// KnownHere is true when this device knows the Conflict (its game is on
// this device and a synchronisation saw the Conflict): only then can
// syncsave resolve --later postpone it.
type ConflictEntry struct {
	Key        protocol.SaveKey   `json:"key"`
	ConflictID string             `json:"conflict_id"`
	Postponed  bool               `json:"postponed"`
	KnownHere  bool               `json:"known_here"`
	Versions   []ConflictVersions `json:"versions"`
}

// ConflictVersions describes a Version for the player to recognise it:
// where it comes from, how long its session lasted, when the Service
// received it and its size. A field this device does not know is null.
type ConflictVersions struct {
	VersionID string `json:"version_id"`
	// ThisDevice is true for a Version sent by (or waiting on) this device; in a
	// Conflict, also for the one that a folder of this device holds.
	ThisDevice bool `json:"this_device"`
	// Adapter is the emulator of this device that holds the Version, ""
	// when none does.
	Adapter           string     `json:"adapter"`
	DeviceName        string     `json:"device_name"`
	SessionDurationMS *int64     `json:"session_duration_ms"`
	ReceivedAt        *time.Time `json:"received_at"`
	SizeBytes         *int64     `json:"size_bytes"`
	// DeviceSavedAt is the date the Device gave for the Version, as
	// information only: it never orders nor recommends a Version (INV-16,
	// CONF-3). ClockDoubtful is true when the clock of that Device may be
	// wrong (CONF-4). Story 6.2 shows them on the console; nothing fills
	// them yet: the Service does not carry them.
	DeviceSavedAt *time.Time `json:"device_saved_at,omitempty"`
	ClockDoubtful bool       `json:"clock_doubtful,omitempty"`
}

// ResolveResult is the outcome of syncsave resolve --take: the Conflict is
// closed with Chosen as the Head, and the synchronisation that followed
// wrote it (or kept a change not sent yet in a new Conflict, INV-3).
type ResolveResult struct {
	Key        protocol.SaveKey `json:"key"`
	ConflictID string           `json:"conflict_id"`
	Chosen     string           `json:"chosen"`
	Head       string           `json:"head"`
	Sync       SyncResult       `json:"sync"`
}

// LaterResult lists the Conflicts the player chose to decide later
// (INV-18): they stay open, the version of this device stays in place.
type LaterResult struct {
	Conflicts []LaterConflict `json:"conflicts"`
}

// LaterConflict is a postponed Conflict.
type LaterConflict struct {
	Key        protocol.SaveKey `json:"key"`
	ConflictID string           `json:"conflict_id"`
}

// HistoryResult lists the Versions the Service keeps for a Save (AD-04),
// newest reception first.
type HistoryResult struct {
	Key      protocol.SaveKey `json:"key"`
	SaveID   string           `json:"save_id"`
	Versions []HistoryEntry   `json:"versions"`
}

// HistoryEntry is a Version of the history; Head and InOpenConflict say
// why the Service may not prune it.
type HistoryEntry struct {
	ConflictVersions
	Head           bool `json:"head"`
	InOpenConflict bool `json:"in_open_conflict"`
}

// RestoreResult is the outcome of syncsave restore: VersionID is the Head
// again and the synchronisation that followed wrote it, or the Service
// kept it in a Conflict.
type RestoreResult struct {
	Key       protocol.SaveKey `json:"key"`
	VersionID string           `json:"version_id"`
	Head      string           `json:"head"`
	Sync      SyncResult       `json:"sync"`
}

// Conflicts lists the open Conflicts of the Player (E02-REQ-49): with the
// Service reachable, every open Conflict of the account (GET /v1/saves,
// read only: the state is not written), then the Conflicts found on this
// device and not sent yet; when the Service cannot be reached, the
// Conflicts this device knows, with Offline set. A Service that answers
// with an error (a 5xx, sync_disabled) is not offline: its error is
// returned (service_error), as for the other operations. The Versions keep
// the order of reception at the Service and none is marked (INV-5).
func (o *Ops) Conflicts(ctx context.Context) (ConflictsResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ConflictsResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return ConflictsResult{}, err
	}
	out, err := c.Saves(ctx)
	var pe *service.ProblemError
	switch {
	case errors.As(err, &pe):
		// The Service answered with an error (a 5xx, sync_disabled, a
		// token it no longer knows): not offline.
		return ConflictsResult{}, serviceError(err, "list the conflicts")
	case err != nil:
		// Unreachable: what this device knows.
		return o.knownConflicts(st), nil
	}
	res := ConflictsResult{Conflicts: []ConflictEntry{}}
	listed := map[protocol.SaveKey]bool{}
	for _, si := range out.Saves {
		for _, cf := range si.OpenConflicts {
			listed[si.Key] = true
			sv := saveState(st, si.Key)
			known := sv != nil && strings.EqualFold(sv.ServiceConflictID, cf.ConflictID)
			e := ConflictEntry{Key: si.Key, ConflictID: cf.ConflictID, Postponed: postponed(st, si.Key), KnownHere: known, Versions: []ConflictVersions{}}
			for _, v := range cf.Versions {
				cv := o.describe(st, si.Key, v)
				// The side of this device is the one its folder holds, whoever
				// sent the same content first.
				cv.ThisDevice = cv.ThisDevice || cv.Adapter != ""
				e.Versions = append(e.Versions, cv)
			}
			res.Conflicts = append(res.Conflicts, e)
		}
	}
	for i := range st.Saves {
		sv := &st.Saves[i]
		// A Conflict the Service no longer lists was closed elsewhere: the
		// next synchronisation forgets it.
		if sv.LocalConflict == nil || listed[sv.Key] || sv.ServiceConflictID != "" {
			continue
		}
		res.Conflicts = append(res.Conflicts, o.localEntry(st, sv))
	}
	return res, nil
}

// knownConflicts lists the Conflicts the state knows, for Conflicts
// without the Service.
func (o *Ops) knownConflicts(st *state.State) ConflictsResult {
	res := ConflictsResult{Conflicts: []ConflictEntry{}, Offline: true}
	for i := range st.Saves {
		if sv := &st.Saves[i]; inConflict(sv) {
			res.Conflicts = append(res.Conflicts, o.localEntry(st, sv))
		}
	}
	return res
}

// localEntry describes a Conflict from the state: what this device knows
// of its Versions (the size and the session of a Version that waits in the
// queue), nothing of the Service.
func (o *Ops) localEntry(st *state.State, sv *state.SaveState) ConflictEntry {
	e := ConflictEntry{Key: sv.Key, ConflictID: sv.ServiceConflictID, Postponed: sv.Postponed, KnownHere: true, Versions: []ConflictVersions{}}
	if sv.LocalConflict == nil {
		return e
	}
	for _, v := range sv.LocalConflict.Versions {
		cv := ConflictVersions{VersionID: v.VersionID, ThisDevice: v.Adapter != "", Adapter: v.Adapter}
		for _, q := range st.Queue {
			if q.Key == sv.Key && q.VersionID == v.VersionID {
				cv.SizeBytes, cv.SessionDurationMS = ptrInt(q.SizeBytes), copyInt(q.SessionDurationMS)
			}
		}
		e.Versions = append(e.Versions, cv)
	}
	return e
}

// describe is a Version of the Service as the player sees it: the emulator
// of this device that holds it, if any.
func (o *Ops) describe(st *state.State, key protocol.SaveKey, v protocol.VersionInfo) ConflictVersions {
	cv := ConflictVersions{
		VersionID: v.VersionID, ThisDevice: st.DeviceID != "" && v.DeviceID == st.DeviceID,
		Adapter: o.holderOf(st, key, v.VersionID), DeviceName: v.DeviceName,
		SessionDurationMS: copyInt(v.SessionDurationMS),
	}
	if !v.ReceivedAt.IsZero() {
		t := v.ReceivedAt.UTC()
		cv.ReceivedAt, cv.SizeBytes = &t, ptrInt(v.SizeBytes)
	}
	return cv
}

func postponed(st *state.State, key protocol.SaveKey) bool {
	sv := saveState(st, key)
	return sv != nil && sv.Postponed
}

// keyOfBinding is the Save key of a stored Binding; false when its Adapter
// left the catalogue.
func (o *Ops) keyOfBinding(b state.Binding) (protocol.SaveKey, bool) {
	a, ok := o.cat.Lookup(b.Adapter)
	if !ok {
		return protocol.SaveKey{}, false
	}
	return o.keyWith(a, b.TitleID, b.SlotID), true
}

// holderOf returns the Adapter of a stored Binding of the Save that holds
// a Version (its side of a Conflict, then its content, then its base), ""
// when none.
func (o *Ops) holderOf(st *state.State, key protocol.SaveKey, id string) string {
	for _, field := range []func(b state.Binding) *string{
		func(b state.Binding) *string { return b.ConflictVersionID },
		func(b state.Binding) *string { return b.LocalVersionID },
		func(b state.Binding) *string { return b.BaseVersionID },
	} {
		for _, b := range st.Bindings {
			if k, ok := o.keyOfBinding(b); ok && k == key && sameID(field(b), &id) {
				return b.Adapter
			}
		}
	}
	return ""
}

// parseRef reads a reference to a Version: its id, or at least its first 8
// hex digits, with or without "sha256:". It returns the hex prefix.
func parseRef(ref string) (string, error) {
	p := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ref)), "sha256:")
	ok := len(p) >= 8 && len(p) <= 64
	for i := 0; ok && i < len(p); i++ {
		ok = (p[i] >= '0' && p[i] <= '9') || (p[i] >= 'a' && p[i] <= 'f')
	}
	if !ok {
		return "", opErr(CodeInvalidRequest, "give a Version as its id, or as its first 8 characters or more, as syncsave conflicts or syncsave history shows them")
	}
	return p, nil
}

// matchVersion returns the one id of ids that starts with the hex prefix.
func matchVersion(prefix string, ids []string, where string) (string, error) {
	var found []string
	for _, id := range ids {
		if strings.HasPrefix(strings.TrimPrefix(id, "sha256:"), prefix) && !slices.Contains(found, id) {
			found = append(found, id)
		}
	}
	switch len(found) {
	case 0:
		return "", opErr(CodeUnknownVersion, "no Version %s in %s", prefix, where)
	case 1:
		return found[0], nil
	default:
		return "", opErr(CodeAmbiguousVersion, "%d Versions of %s start with %s: give more characters", len(found), where, prefix)
	}
}

// serviceError turns a failed call to the Service into an error for the
// player.
func serviceError(err error, what string) error {
	var pe *service.ProblemError
	switch {
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return opErr(CodeInvalidDeviceToken, "the Service no longer knows the device token: enrol again")
	case errors.As(err, &pe):
		return opErr(CodeServiceError, "the Service refused to %s (%s)", what, pe.Problem.Code)
	default:
		return opErr(CodeServiceUnreachable, "the Service cannot be reached, so it cannot %s now; try again when it is reachable", what)
	}
}

// restoreBlobError tells why a Version whose archive is in the storage of
// the Player cannot be restored; the text never holds the address, the
// user name nor the password.
func restoreBlobError(err error) error {
	switch {
	case errors.Is(err, blob.ErrNotFound):
		return opErr(CodeStorageBlobMissing, "the archive of this Version is missing from the storage of the player (removed there by hand or by its provider): nothing was restored and the files of this device are unchanged")
	case errors.Is(err, errStorageCredential):
		return opErr(CodeServiceUnreachable, "the archive of this Version is in the storage of the player, whose credential the Service could not give now; try again when it is reachable")
	case errors.Is(err, errStorageBlocked):
		return opErr(CodeStorageAuthFailed, "the archive of this Version is in the storage of the player, which refused its credential: run syncsave storage reconnect")
	}
	if oe := storageError(err).(*OpError); oe.Code != CodeStorageTestFailed {
		oe.Message = "the archive of this Version is in the storage of the player: " + oe.Message
		return oe
	}
	return opErr(CodeStorageUnavailable, "the archive of this Version could not be checked in the storage of the player; try again")
}

// Resolve closes the open Conflict that holds the Version ref, with that
// Version as the Head (E02-REQ-50, INV-5): only this explicit choice of the
// player closes a Conflict. Both Versions stay in the history of the
// Service (INV-4, INV-8). A Head that moved meanwhile is read again and the
// choice tried once more. Then a synchronisation writes the chosen Version
// into the folders of this device, the replaced version going to the
// vault (INV-7); a change not sent yet is never written over: it opens a
// new Conflict (INV-3). While a Version of this device for the Save waits
// in the queue, the choice is refused (unsent_version): the Service does
// not know that Version yet.
func (o *Ops) Resolve(ctx context.Context, ref string) (ResolveResult, error) {
	return o.resolve(ctx, ref, false)
}

// ResolveKeepBoth is Resolve that loses nothing from sight: each Version that
// is not chosen becomes the first one of a new Playthrough of the game, named
// after its origin and not active (AD-25).
func (o *Ops) ResolveKeepBoth(ctx context.Context, ref string) (ResolveResult, error) {
	return o.resolve(ctx, ref, true)
}

func (o *Ops) resolve(ctx context.Context, ref string, keep bool) (ResolveResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	prefix, err := parseRef(ref)
	if err != nil {
		return ResolveResult{}, err
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ResolveResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return ResolveResult{}, err
	}
	out, err := c.Saves(ctx)
	if err != nil {
		return ResolveResult{}, serviceError(err, "decide a conflict")
	}
	var ids []string
	for _, si := range out.Saves {
		for _, cf := range si.OpenConflicts {
			for _, v := range cf.Versions {
				ids = append(ids, v.VersionID)
			}
		}
	}
	id, err := matchVersion(prefix, ids, "the open conflicts")
	if err != nil {
		// A Conflict found on this device is not known to the Service while
		// the licence suspends the upload of its Version (follow-up review
		// of story 7.2): the message names the cause and the export.
		var oe *OpError
		if errors.As(err, &oe) && oe.Code == CodeUnknownVersion && localVersion(st, prefix) {
			if cause := o.uploadCause(st); cause != "" {
				return ResolveResult{}, unsentLicence(cause)
			}
		}
		return ResolveResult{}, err
	}
	si, cf := findConflict(out, func(cf protocol.ConflictInfo) bool {
		return slices.ContainsFunc(cf.Versions, func(v protocol.VersionInfo) bool { return v.VersionID == id })
	})
	// A Version of this device still waiting to be sent is not known to the
	// Service: it would not be the base of any Binding, and the Head
	// written after the choice would replace it (INV-3).
	if slices.ContainsFunc(st.Queue, func(q state.QueueEntry) bool { return q.Key == si.Key }) {
		// A Version held by the identity of its Game is not sent by syncsave
		// sync: the message names what the player must do (games.go).
		return ResolveResult{}, o.unsentVersion(st, si.Key)
	}
	if keep {
		err := o.keepOthers(ctx, c, st, out, si.Key, cf, id)
		if serr := o.save(st); serr != nil {
			return ResolveResult{}, serr
		}
		if err != nil {
			return ResolveResult{}, err
		}
	}
	resp, err := c.Resolve(ctx, cf.ConflictID, protocol.ResolveRequest{VersionID: id, BaseVersionID: copyID(si.Head)})
	if service.IsCode(err, protocol.CodeHeadChanged) {
		// The Head moved since it was read: read it again, try once more.
		again, rerr := c.Saves(ctx)
		if rerr != nil {
			return ResolveResult{}, serviceError(rerr, "decide a conflict")
		}
		var found bool
		si, found = saveOfConflict(again, cf.ConflictID)
		if !found {
			return ResolveResult{}, opErr(CodeConflictClosed, "this conflict was already decided, maybe on another device; see syncsave conflicts")
		}
		resp, err = c.Resolve(ctx, cf.ConflictID, protocol.ResolveRequest{VersionID: id, BaseVersionID: copyID(si.Head)})
	}
	switch {
	case service.IsCode(err, protocol.CodeConflictClosed), service.IsCode(err, protocol.CodeConflictNotFound):
		return ResolveResult{}, opErr(CodeConflictClosed, "this conflict was already decided, maybe on another device; see syncsave conflicts")
	case service.IsCode(err, protocol.CodeHeadChanged):
		return ResolveResult{}, opErr(CodeServiceError, "the save changed again on another device while this conflict was decided; see syncsave conflicts and try again")
	case err != nil:
		return ResolveResult{}, serviceError(err, "decide a conflict")
	}

	// The Service closed the Conflict: each Binding that holds a side of it
	// takes that Version as its base (the Service knows it), so the next
	// decision writes the Head over it only if the folder still holds it. A
	// Binding of another open Conflict of the Save keeps its side.
	sizes := map[string]int64{}
	for _, v := range cf.Versions {
		if !v.ReceivedAt.IsZero() {
			sizes[v.VersionID] = v.SizeBytes
		}
	}
	for _, q := range st.Queue {
		if _, ok := sizes[q.VersionID]; !ok {
			sizes[q.VersionID] = q.SizeBytes
		}
	}
	sv := st.SaveOf(si.Key)
	sv.ServiceHead, sv.SaveID = copyID(&resp.Head), resp.SaveID
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if k, ok := o.keyOfBinding(*b); !ok || k != si.Key || !strings.EqualFold(b.ConflictID, cf.ConflictID) {
			continue
		}
		if b.ConflictVersionID != nil {
			b.BaseVersionID, b.BaseSizeBytes = copyID(b.ConflictVersionID), nil
			if n, ok := sizes[*b.ConflictVersionID]; ok {
				b.BaseSizeBytes = ptrInt(n)
			}
		}
		b.ConflictID, b.ConflictVersionID = "", nil
	}
	// The state of the Save follows the resolved Conflict only; another one
	// it follows stays until the next synchronisation reads the Service.
	if sv.ServiceConflictID == "" || strings.EqualFold(sv.ServiceConflictID, cf.ConflictID) {
		sv.ServiceConflictID, sv.LocalConflict, sv.Postponed = "", nil, false
	}
	if err := o.save(st); err != nil {
		return ResolveResult{}, err
	}
	// Story 4.3: a launch of syncsave run that waits for this choice starts
	// its game once the chosen Version is written by the run below (or the
	// run failed): the release runs before mu is unlocked.
	defer o.releaseKeys(si.Key)
	res, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now())
	if err != nil {
		return ResolveResult{}, err
	}
	return ResolveResult{Key: si.Key, ConflictID: resp.ConflictID, Chosen: id, Head: resp.Head, Sync: res}, nil
}

// findConflict returns the first open Conflict that match accepts, and its
// Save.
func findConflict(out protocol.SavesResponse, match func(protocol.ConflictInfo) bool) (protocol.SaveInfo, protocol.ConflictInfo) {
	for _, si := range out.Saves {
		for _, cf := range si.OpenConflicts {
			if match(cf) {
				return si, cf
			}
		}
	}
	return protocol.SaveInfo{}, protocol.ConflictInfo{}
}

// saveOfConflict returns the Save of an open Conflict.
func saveOfConflict(out protocol.SavesResponse, conflictID string) (protocol.SaveInfo, bool) {
	si, cf := findConflict(out, func(cf protocol.ConflictInfo) bool { return cf.ConflictID == conflictID })
	return si, cf.ConflictID != ""
}

// Later postpones Conflicts (E02-REQ-51, INV-18): the one named by ref (a
// Version of it, or its id), or every Conflict when ref is "". The version
// of this device stays in place, the Conflict stays open at the Service;
// nothing is asked of the Service and no folder is written. A later
// Version of this device is committed attached to the Conflict.
func (o *Ops) Later(_ context.Context, ref string) (LaterResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return LaterResult{}, err
	}
	ref = strings.TrimSpace(ref)
	var targets []*state.SaveState
	switch {
	case ref == "":
		for i := range st.Saves {
			if inConflict(&st.Saves[i]) {
				targets = append(targets, &st.Saves[i])
			}
		}
	case isUUID(ref):
		for i := range st.Saves {
			sv := &st.Saves[i]
			if inConflict(sv) && strings.EqualFold(sv.ServiceConflictID, ref) {
				targets = append(targets, sv)
			}
		}
		if len(targets) == 0 {
			return LaterResult{}, opErr(CodeUnknownVersion, "no open conflict %s on this device; list them with syncsave conflicts", ref)
		}
	default:
		prefix, err := parseRef(ref)
		if err != nil {
			return LaterResult{}, err
		}
		var ids []string
		for _, sv := range st.Saves {
			if inConflict(&sv) && sv.LocalConflict != nil {
				for _, v := range sv.LocalConflict.Versions {
					ids = append(ids, v.VersionID)
				}
			}
		}
		id, err := matchVersion(prefix, ids, "the conflicts of this device")
		if err != nil {
			return LaterResult{}, err
		}
		for i := range st.Saves {
			sv := &st.Saves[i]
			if inConflict(sv) && sv.LocalConflict != nil && slices.ContainsFunc(sv.LocalConflict.Versions, func(v state.ConflictVersion) bool { return v.VersionID == id }) {
				targets = append(targets, sv)
			}
		}
	}
	res := LaterResult{Conflicts: []LaterConflict{}}
	keys := make([]protocol.SaveKey, 0, len(targets))
	for _, sv := range targets {
		sv.Postponed = true
		res.Conflicts = append(res.Conflicts, LaterConflict{Key: sv.Key, ConflictID: sv.ServiceConflictID})
		keys = append(keys, sv.Key)
	}
	if len(targets) > 0 {
		if err := o.save(st); err != nil {
			return LaterResult{}, err
		}
	}
	// Story 4.3, INV-18: a launch of syncsave run that waits for these
	// Conflicts starts its game with the save of this Device.
	o.releaseKeys(keys...)
	return res, nil
}

// isUUID reports whether s has the form of a Conflict id.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return true
}

// saveKey returns the key of a game of an emulator, with the canonical title
// id: the one of its main Playthrough.
func (o *Ops) saveKey(adapter, titleID string) (protocol.SaveKey, string, error) {
	a, ok := o.cat.Lookup(adapter)
	if !ok {
		return protocol.SaveKey{}, "", o.unknownAdapter(adapter)
	}
	key := o.keyWith(a, a.CanonicalTitle(strings.TrimSpace(titleID)), "")
	if err := key.Validate(); err != nil {
		return protocol.SaveKey{}, "", opErr(CodeInvalidRequest, "%q is not a game id of %s", titleID, a.DisplayName)
	}
	return key, a.ID, nil
}

// history reads the history of a Save at the Service; the id of the Save
// comes from the state, else from the list of the Saves.
func (o *Ops) history(ctx context.Context, c *service.Client, st *state.State, key protocol.SaveKey) (protocol.HistoryResponse, error) {
	unknown := opErr(CodeUnknownSave, "the Service has no save %s yet", key.TitleID)
	saveID := ""
	if sv := saveState(st, key); sv != nil {
		saveID = sv.SaveID
	}
	if saveID == "" {
		out, err := c.Saves(ctx)
		if err != nil {
			return protocol.HistoryResponse{}, serviceError(err, "list the history")
		}
		for _, si := range out.Saves {
			if si.Key == key {
				saveID = si.SaveID
			}
		}
		if saveID == "" {
			return protocol.HistoryResponse{}, unknown
		}
	}
	h, err := c.History(ctx, saveID)
	switch {
	case service.IsCode(err, protocol.CodeNotFound):
		return protocol.HistoryResponse{}, unknown
	case err != nil:
		return protocol.HistoryResponse{}, serviceError(err, "list the history")
	}
	return h, nil
}

// openKey is the key of the active Playthrough of the game of a main key: the
// one whose history the player sees and restores (AD-25).
func (o *Ops) openKey(st *state.State, key protocol.SaveKey) protocol.SaveKey {
	profile := profileOf(st)
	key.Slot = protocol.PlaythroughSlot(key.Slot, profile, activePlaythrough(st.Library, profile, key))
	return key
}

// History lists the Versions the Service keeps for the Save of a game
// (E02-REQ-53, AD-04), newest reception first.
func (o *Ops) History(ctx context.Context, adapter, titleID string) (HistoryResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	key, _, err := o.saveKey(adapter, titleID)
	if err != nil {
		return HistoryResult{}, err
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return HistoryResult{}, err
	}
	key = o.openKey(st, key)
	c, err := o.client(st)
	if err != nil {
		return HistoryResult{}, err
	}
	h, err := o.history(ctx, c, st, key)
	if err != nil {
		return HistoryResult{}, err
	}
	res := HistoryResult{Key: key, SaveID: h.SaveID, Versions: []HistoryEntry{}}
	for _, v := range h.Versions {
		res.Versions = append(res.Versions, HistoryEntry{ConflictVersions: o.describe(st, key, v.VersionInfo), Head: v.Head, InOpenConflict: v.InOpenConflict})
	}
	return res, nil
}

// Restore makes an older Version of the history the Head again
// (E02-REQ-54): a commit of that Version on the current Head, without
// upload (the Service keeps its archive). Then a synchronisation writes it
// into the folders of this device, the local version going to the vault
// (INV-7). A Save with an open Conflict is decided first (conflict_open);
// a pruned Version is gone (version_gone); a Head that moved meanwhile
// keeps the Version in a Conflict (INV-4).
func (o *Ops) Restore(ctx context.Context, adapter, titleID, ref string) (RestoreResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	prefix, err := parseRef(ref)
	if err != nil {
		return RestoreResult{}, err
	}
	key, _, err := o.saveKey(adapter, titleID)
	if err != nil {
		return RestoreResult{}, err
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return RestoreResult{}, err
	}
	key = o.openKey(st, key)
	c, err := o.client(st)
	if err != nil {
		return RestoreResult{}, err
	}
	conflictOpen := opErr(CodeConflictOpen, "this save has an open conflict: decide it first (syncsave conflicts)")
	if cause := o.uploadCause(st); cause != "" && waitsUnsent(st, key) {
		// The Version of this device in the Conflict cannot be sent while
		// the licence suspends the upload, so the Conflict cannot be
		// decided (follow-up review of story 7.2).
		conflictOpen = opErr(CodeConflictOpen, "this save has a conflict with a version of this device that waits in the queue, and the licence suspends the upload (%s): the conflict cannot be decided until the licence allows the upload again; %s", cause, suspendedExport)
	}
	if inConflict(saveState(st, key)) {
		return RestoreResult{}, conflictOpen
	}
	h, err := o.history(ctx, c, st, key)
	if err != nil {
		return RestoreResult{}, err
	}
	ids := make([]string, 0, len(h.Versions))
	for _, v := range h.Versions {
		if v.InOpenConflict {
			return RestoreResult{}, conflictOpen
		}
		ids = append(ids, v.VersionID)
	}
	id, err := matchVersion(prefix, ids, "the history of this save")
	if err != nil {
		return RestoreResult{}, err
	}
	for _, v := range h.Versions {
		if v.VersionID == id && v.BlobLocation == protocol.BlobLocationPlayer {
			// The Service keeps the Version, but its archive is in the storage
			// of the Player, where the player or their provider may have
			// removed it: committing it would make a Head no Device can read
			// (E08-REQ-32, INV-9).
			if err := o.checkPlayerBlob(ctx, c, st, id); err != nil {
				_ = o.save(st) // a refused credential is kept
				return RestoreResult{}, restoreBlobError(err)
			}
		}
	}
	resp, err := c.Commit(ctx, protocol.CommitRequest{Key: key, VersionID: id, BaseVersionID: copyID(h.Head)})
	var pe *service.ProblemError
	sv := st.SaveOf(key)
	head := ""
	switch {
	case service.IsCode(err, protocol.CodeBlobMissing):
		return RestoreResult{}, opErr(CodeVersionGone, "the Service no longer keeps this Version")
	case errors.As(err, &pe) && pe.Status == 409 && pe.Problem.Code == protocol.CodeHeadChanged:
		// The Head moved since the history was read: the Service keeps the
		// Version in a Conflict with it.
		sv.ServiceConflictID = pe.Problem.ConflictID
		if pe.Problem.Head != nil {
			sv.ServiceHead, head = copyID(pe.Problem.Head), *pe.Problem.Head
			addConflictVersion(sv, head, o.holderOf(st, key, head))
		}
		addConflictVersion(sv, id, o.holderOf(st, key, id))
	case err != nil:
		return RestoreResult{}, serviceError(err, "restore this Version")
	default:
		sv.ServiceHead, sv.SaveID, head = copyID(&resp.Head), resp.SaveID, resp.Head
	}
	if err := o.save(st); err != nil {
		return RestoreResult{}, err
	}
	res, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now())
	if err != nil {
		return RestoreResult{}, err
	}
	return RestoreResult{Key: key, VersionID: id, Head: head, Sync: res}, nil
}
