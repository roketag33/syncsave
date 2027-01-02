package daemon

import (
	"cmp"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Profiles and Playthroughs (AD-25). A Playthrough is a Save of its own: only
// the slot of its key differs, so its Versions, its Head and its Conflicts are
// those of any Save. The Binding knows which one its folder holds (SlotID).
// The account chooses the active one; a switch brings the folder there, and
// only a switch changes SlotID: what an emulator writes always goes to the
// Playthrough that was open.

// Causes of a Binding whose folder does not hold the active Playthrough yet.
const (
	// CausePlaythroughWaiting: the change waits for the Service, for the
	// upload of what the folder holds, or for the end of a Conflict.
	CausePlaythroughWaiting = "playthrough_waiting"
)

// Codes of the library operations; the refusals of the Service keep theirs.
const (
	CodeUnknownGame = "unknown_game"
	CodeNotPlayed   = "playthrough_not_played"
	// CodeEmulatorOpen: a copy of what the player plays now waits until the
	// emulator is closed; CodeNotSent, until its last progress is sent.
	CodeEmulatorOpen = "emulator_open"
	CodeNotSent      = "playthrough_not_sent"
	// CodeSharedCard: a memory card holds the saves of several games, which a
	// new playthrough would all take away.
	CodeSharedCard = "shared_card"
)

// LibraryResult is the library as this device shows it.
type LibraryResult struct {
	// Profile is the id of the Profile of this device.
	Profile  string           `json:"profile"`
	Profiles []LibraryProfile `json:"profiles"`
	// Games are the games of this device, sorted by system then title id.
	Games []LibraryGame `json:"games"`
}

// LibraryProfile is a Profile that is not archived; Name is empty for the main
// one until the player names it.
type LibraryProfile struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Rank is its place in the account, 0 for the main one, the archived ones
	// counted: a name or an archive never changes it, so a colour may follow it
	// on every device.
	Rank int `json:"rank"`
}

// LibraryGame is a game of this device with its Playthroughs in the Profile of
// this device, the main one first, then as the account lists them.
type LibraryGame struct {
	System  string `json:"system"`
	TitleID string `json:"title_id"`
	Adapter string `json:"adapter"`
	// FormatFamily is the one of its Save: two emulators that do not share
	// their saves have each their own Playthroughs.
	FormatFamily string `json:"format_family"`
	// Shared: a memory card of several games, which starts no Playthrough.
	Shared bool `json:"shared,omitempty"`
	// SystemName, ImageID, ImageKind and OpensGame are for the shelf (shelf.go): the name
	// of the console, the picture of the game, and whether OpenGame opens that
	// very game.
	SystemName string `json:"system_name,omitempty"`
	ImageID    string `json:"image_id,omitempty"`
	ImageKind  string `json:"image_kind,omitempty"`
	OpensGame  bool   `json:"opens_game"`
	// CoverID and IconID are its two pictures, each when this device has it, and
	// CoverSource the site a downloaded cover came from. CoverComing: none yet,
	// and it is still to be looked for.
	CoverID      string               `json:"cover_id,omitempty"`
	IconID       string               `json:"icon_id,omitempty"`
	CoverSource  string               `json:"cover_source,omitempty"`
	CoverComing  bool                 `json:"cover_coming,omitempty"`
	Playthroughs []LibraryPlaythrough `json:"playthroughs"`
}

// LibraryPlaythrough is a progress of a game.
type LibraryPlaythrough struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Active: the one every device of the Profile opens.
	Active bool `json:"active"`
	// Here: a folder of this device holds it now.
	Here bool `json:"here"`
	// Started: the account has a save of it.
	Started bool `json:"started"`
	// LastSavedAt and LastDeviceName tell when the Service received its last
	// progress (INV-16) and which device made it; LastOnThisDevice, that it is
	// this one. Absent when unknown: no save yet, or an older Service.
	LastSavedAt      *time.Time `json:"last_saved_at,omitempty"`
	LastDeviceName   string     `json:"last_device_name,omitempty"`
	LastOnThisDevice bool       `json:"last_on_this_device,omitempty"`
}

// PlaythroughRequest writes a Playthrough of a game of this device.
type PlaythroughRequest struct {
	Adapter string `json:"adapter"`
	TitleID string `json:"title_id"`
	// ID is empty for a new Playthrough.
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Copy starts a new Playthrough from the active one, instead of nothing.
	Copy bool `json:"copy,omitempty"`
	// Use makes it the active one.
	Use bool `json:"use,omitempty"`
}

// keyWith is the key of a Save of a game: slotID is what its Playthrough adds
// to the slot of the Adapter.
func (o *Ops) keyWith(a *adapters.Adapter, title, slotID string) protocol.SaveKey {
	return protocol.SaveKey{
		System: a.System, TitleID: title, FormatFamily: o.cat.SaveFamily(a.FormatFamily),
		Slot: protocol.PlaythroughSlot(a.Slot, protocol.MainID, slotID),
	}
}

// keyHeld is the key of the Save that the folder of a game holds.
func (o *Ops) keyHeld(st *state.State, a *adapters.Adapter, profile, title string) protocol.SaveKey {
	k := bindingKey{a.ID, profile, title}
	for _, b := range append(slices.Clone(st.Bindings), st.KeptBases...) {
		if keyOf(b) == k {
			return o.keyWith(a, title, b.SlotID)
		}
	}
	return o.keyWith(a, title, o.chosenSlotID(st, a, title))
}

func profileOf(st *state.State) string { return cmp.Or(st.LibraryProfile, protocol.MainID) }

// chosenSlotID is the SlotID of the active Playthrough of a game in the
// Profile of this device.
func (o *Ops) chosenSlotID(st *state.State, a *adapters.Adapter, title string) string {
	profile := profileOf(st)
	return slotID(profile, activePlaythrough(st.Library, profile, o.keyWith(a, title, "")))
}

func slotID(profile, playthrough string) string {
	_, id := protocol.SplitSlot(protocol.PlaythroughSlot("", profile, playthrough))
	return id
}

// activePlaythrough is the id of the active Playthrough of a game, whose key
// is the one of its main Playthrough.
func activePlaythrough(lib *protocol.Library, profile string, key protocol.SaveKey) string {
	if lib != nil {
		for _, a := range lib.Active {
			if a.ProfileID == profile && a.Key == key {
				return a.PlaythroughID
			}
		}
	}
	return protocol.MainID
}

// newLibraryID draws the id of a Profile or of a Playthrough.
func newLibraryID() (string, error) {
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return libraryID(b), nil
}

func libraryID(b [5]byte) string { return strings.ToLower(base32.StdEncoding.EncodeToString(b[:])) }

// sideID is the id of the Playthrough made from a side of a Conflict: always
// the same one, so that a choice made again after a lost answer finds it.
func sideID(conflictID, version string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(conflictID) + " " + version))
	return libraryID([5]byte(sum[:5]))
}

// readLibrary reads the library of the account again when it changed. A
// Service that has none, or that does not answer, leaves the one known: a
// library never stops a synchronisation.
func (o *Ops) readLibrary(ctx context.Context, c *service.Client, st *state.State) {
	revision := int64(0)
	if st.Library != nil {
		revision = st.Library.Revision
	}
	lib, err := c.Library(ctx, revision)
	if err != nil {
		var pe *service.ProblemError
		if errors.As(err, &pe) && pe.Status != 404 {
			o.cfg.Logger.Warn("the library of the account cannot be read", "code", pe.Problem.Code)
		}
		return
	}
	if lib != nil {
		st.Library = lib
		forgetProfile(st)
	}
}

// forgetProfile brings a device whose Profile left the account back to the
// main one.
func forgetProfile(st *state.State) {
	if st.LibraryProfile != "" && !slices.ContainsFunc(st.Library.Profiles, func(p protocol.Profile) bool {
		return p.ID == st.LibraryProfile && !p.Archived
	}) {
		st.LibraryProfile = ""
	}
}

// markSwitches notes the Bindings whose folder does not hold the active
// Playthrough. A switch whose write began before a crash is settled first,
// from what the folder holds.
func (o *Ops) markSwitches(st *state.State, ws []*work) {
	for _, w := range ws {
		if w.a == nil {
			continue
		}
		b := w.b
		if b.Switch != nil && !w.failed {
			o.settleSwitch(st, w)
		}
		w.switching = o.chosenSlotID(st, w.a, b.TitleID) != b.SlotID
		if w.switching && w.gone {
			// The player deleted the save: nothing of this Playthrough is there to
			// send, and the other one takes the place.
			w.failed, w.gone, w.cause, w.item.Error = false, false, "", ""
			w.dir, w.file, w.name, w.vacant = b.At.Dir, b.At.File, b.At.Name, true
			o.measure(w)
		}
	}
}

// settleSwitch tells, after a crash, whether the write of a switch was done.
// What was replaced went to the vault just before: without it there, nothing
// was written. A content that is neither the old one nor the new one was played
// since: it is of the new Playthrough, but nothing says from which Version, so
// it keeps no base and never replaces one without the player (INV-3, INV-4).
func (o *Ops) settleSwitch(st *state.State, w *work) {
	b, s := w.b, *w.b.Switch
	switch {
	case sameID(w.local, b.BaseVersionID):
		b.Switch = nil
	case sameID(w.local, s.VersionID):
		o.switched(st, w, s)
	case w.local == nil:
		b.Switch = nil // nothing was put there
	case s.Held:
		// The save keeps the Playthrough it had, without its base: the player
		// decides.
		b.Switch, b.BaseVersionID, b.BaseSizeBytes = nil, nil, nil
	case b.BaseVersionID != nil && !o.vaultHolds(b, *b.BaseVersionID):
		b.Switch = nil
	default:
		o.switched(st, w, s)
		b.BaseVersionID, b.BaseSizeBytes = nil, nil
	}
}

func (o *Ops) vaultHolds(b *state.Binding, id string) bool {
	_, err := os.Stat(filepath.Join(o.cfg.StateDir, vaultDir, b.Adapter, b.ProfileID, b.TitleID, strings.TrimPrefix(id, "sha256:")+".tar.zst"))
	return err == nil
}

// switchPlaythroughs brings the folders to the active Playthrough of their
// game, once what they hold is at the Service: never before (INV-3). What is
// replaced is in the vault (INV-7). A folder that cannot be changed now keeps
// its Playthrough, and the next synchronisation tries again.
func (o *Ops) switchPlaythroughs(ctx context.Context, c *service.Client, st *state.State, ws []*work, md mode) error {
	fetched := map[string]string{}
	// The Heads were read before the library: a Playthrough without a Head is
	// asked again, before a folder is emptied for it.
	var saves *protocol.SavesResponse
	unplayed := func(key protocol.SaveKey) bool {
		if saves == nil {
			out, err := c.Saves(ctx)
			if err != nil {
				return false
			}
			saves = &out
		}
		return !slices.ContainsFunc(saves.Saves, func(si protocol.SaveInfo) bool { return si.Key == key && si.Head != nil })
	}
	for _, w := range ws {
		if !w.switching || w.aside {
			continue
		}
		b := w.b
		b.PendingWrite = nil
		w.cause = cmp.Or(w.cause, CausePlaythroughWaiting)
		switch {
		case w.failed, w.unstable, !o.fresh, !st.KnownHeadsComplete,
			inConflict(saveState(st, w.key)),
			w.local != nil && !sameID(w.local, b.BaseVersionID),
			slices.ContainsFunc(st.Queue, func(e state.QueueEntry) bool {
				return !e.Detached && e.Adapter == b.Adapter && e.ProfileID == b.ProfileID && e.TitleID == b.TitleID
			}):
			continue
		}
		to := state.Switch{SlotID: o.chosenSlotID(st, w.a, b.TitleID)}
		blind := w.local == nil && b.BaseVersionID != nil
		to.Held = blind || b.BaseVersionID != nil && o.vaultHolds(b, *b.BaseVersionID)
		key := o.keyWith(w.a, b.TitleID, to.SlotID)
		archive := ""
		if head, ok := st.KnownHeadOf(key); ok {
			to.VersionID = &head
			archive = o.archivePath(head)
			if cause := o.fetchMissing(ctx, c, st, head, md, fetched); cause != "" {
				w.cause = cause
				continue
			}
		}
		if md == modePrepare && ctx.Err() != nil {
			continue // the game may have started: see propagate
		}
		if to.VersionID == nil && !unplayed(key) {
			continue // begun elsewhere since the Heads were read: the next run has it
		}
		if sameID(w.local, to.VersionID) {
			// A copy, or nothing on both sides: only the Playthrough changes.
			to.SizeBytes = ptrInt(w.size)
			if w.vacant {
				b.Place = b.At
			}
			o.switched(st, w, to)
			b.Blind = blind
			if err := o.save(st); err != nil {
				return err
			}
			continue
		}
		if o.driven() {
			if s, err := o.emulatorState(w.a); err != nil || s == EmulatorOpen {
				w.cause = CauseEmulatorRunning
				continue
			}
			if err := o.quietBeforeWrite(ctx, w); err != nil {
				w.cause = CauseFetchFailed
				continue
			}
		}
		b.Switch = &to
		if err := o.save(st); err != nil {
			return err
		}
		res, err := o.place(w, archive, to.VersionID)
		o.recordVault(b, res.Vaulted)
		switch {
		case err == nil:
			if to.VersionID == nil && w.file != "" {
				b.Place = &state.Place{Dir: w.dir, File: w.file, Name: w.name}
			}
			if !o.measure(w) {
				break
			}
			to.SizeBytes = ptrInt(w.size)
			o.switched(st, w, to)
			b.Blind = blind
			w.item.Written, w.item.Action = true, ActionFetch
		case errors.Is(err, fsx.ErrEmulatorRunning):
			b.Switch, w.cause = nil, CauseEmulatorRunning
			// The loop tries again when the emulator closes.
			b.PendingWrite = copyID(to.VersionID)
		case errors.Is(err, fsx.ErrLocalChanged):
			b.Switch = nil
			o.measure(w)
		case errors.Is(err, fsx.ErrNotDurable):
			// The content may be either one after a power cut: Switch stays, and
			// the next run reads it.
			w.fail(CauseWriteError, "the save of the other playthrough is in place but the disk did not confirm it")
		default:
			b.Switch = nil
			w.fail(CauseWriteError, "the save of the other playthrough could not be written; the folder is unchanged")
		}
		if err := o.save(st); err != nil {
			return err
		}
	}
	return nil
}

// switched records that the folder of w holds the Save of to.
func (o *Ops) switched(st *state.State, w *work, to state.Switch) {
	b := w.b
	b.SlotID, b.BaseVersionID, b.BaseSizeBytes = to.SlotID, copyID(to.VersionID), copyInt(to.SizeBytes)
	b.Switch, b.PendingWrite, b.ShrinkConfirmed, b.ConflictID, b.ConflictVersionID = nil, nil, nil, "", nil
	b.Found, b.Blind = false, false
	w.key = o.keyWith(w.a, b.TitleID, b.SlotID)
	w.item.Key = w.key
	w.switching, w.candidate, w.cause = false, false, ""
	sv := st.SaveOf(w.key)
	if sv.ServiceHead == nil {
		sv.ServiceHead = copyID(to.VersionID)
	}
}

// fetchMissing downloads the archive of a Version this device does not have; it
// returns why it cannot. fetched keeps the answers of a run, so that several
// folders ask once.
func (o *Ops) fetchMissing(ctx context.Context, c *service.Client, st *state.State, id string, md mode, fetched map[string]string) string {
	if _, err := os.Stat(o.archivePath(id)); err == nil {
		return ""
	}
	cause, tried := fetched[id]
	if !tried {
		cause = o.fetch(ctx, c, st, id, md)
		fetched[id] = cause
	}
	return cause
}

// place writes the Version head of archive into the spot of w, behind the link
// its folder may be for a Save of one file (E03-REQ-47), or empties the spot
// when head is nil. It must still hold the base of the Binding (INV-3).
func (o *Ops) place(w *work, archive string, head *string) (fsx.Result, error) {
	defer o.gate.pause()() // a write once begun ends (E10-REQ-36)
	if w.vacant && head != nil {
		return o.writeFirst(w, archive, *head)
	}
	b := w.b
	vault := filepath.Join(o.cfg.StateDir, vaultDir, b.Adapter, b.ProfileID, b.TitleID)
	target := ""
	if head != nil {
		target = *head
	}
	if w.file != "" {
		p := fsx.FileParams{
			FS: o.saveFS(), Dir: w.dir, File: w.file, Name: w.a.VersionFile(), ArchivePath: archive, TargetID: target,
			ExpectID: b.BaseVersionID, VaultDir: vault, MaxSize: maxVersionBytes, IsRunning: o.isRunning(w.a),
		}
		if head == nil {
			return fsx.ClearFile(p)
		}
		return fsx.ApplyFile(p)
	}
	p := fsx.Params{
		FS: o.saveFS(), Dir: w.dir, ArchivePath: archive, TargetID: target, ExpectID: b.BaseVersionID,
		Patterns: w.a.SavePatterns, VaultDir: vault, MaxSize: maxVersionBytes, IsRunning: o.isRunning(w.a),
	}
	if head == nil {
		return fsx.Clear(p)
	}
	return fsx.Apply(p)
}

// emptied are the games of emu whose current Playthrough has no save yet: the
// folder shows nothing of them, and the player must still see them.
func (o *Ops) emptied(st *state.State, emu detect.Emulator) []detect.Save {
	var out []detect.Save
	for _, b := range st.Bindings {
		p := b.Place
		if p == nil || b.Adapter != emu.Adapter.ID || slices.ContainsFunc(emu.Saves, func(s detect.Save) bool {
			return s.ProfileID == b.ProfileID && s.TitleID == b.TitleID
		}) {
			continue
		}
		s := detect.Save{
			ProfileID: b.ProfileID, TitleID: b.TitleID, Dir: p.Dir, File: p.File, Name: p.Name, Vacant: true,
			Key: o.keyWith(emu.Adapter, b.TitleID, ""),
		}
		if raw, err := hex.DecodeString(b.TitleID); err == nil && len(raw) == md5.Size {
			s.ROMHash = b.TitleID // the hash of its ROM named it (AD-08)
		} else {
			s.Ref = b.TitleID
		}
		out = append(out, s)
	}
	return out
}

// Library lists the Profiles of the account and the Playthroughs of the games
// of this device, as last read: it asks nothing of the Service.
func (o *Ops) Library(_ context.Context) (LibraryResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return LibraryResult{}, err
	}
	return o.libraryResult(st), nil
}

func (o *Ops) libraryResult(st *state.State) LibraryResult {
	res := LibraryResult{Profile: profileOf(st), Profiles: []LibraryProfile{{ID: protocol.MainID}}, Games: []LibraryGame{}}
	lib := st.Library
	if lib == nil {
		lib = &protocol.Library{}
	}
	rank := 0
	for _, p := range lib.Profiles { // in the order of their creation
		if p.ID == protocol.MainID {
			res.Profiles[0].Name = p.Name
			continue
		}
		rank++
		if !p.Archived {
			res.Profiles = append(res.Profiles, LibraryProfile{ID: p.ID, Name: p.Name, Rank: rank})
		}
	}
	index := map[protocol.SaveKey]int{}
	for _, b := range st.Bindings {
		a, ok := o.cat.Lookup(b.Adapter)
		if !ok {
			continue
		}
		key := o.keyWith(a, b.TitleID, "")
		i, seen := index[key]
		if !seen {
			i = len(res.Games)
			index[key] = i
			pics := o.imagesOf(a.System, b.TitleID)
			res.Games = append(res.Games, LibraryGame{
				System: a.System, TitleID: b.TitleID, Adapter: a.ID,
				FormatFamily: key.FormatFamily, Shared: a.KeyFamily == adapters.KeyFamilyMemoryCard,
				Playthroughs: o.playthroughs(st, lib, res.Profile, a, key),
				SystemName:   systemNames[a.System], ImageID: pics.image, ImageKind: pics.kind,
				CoverID: pics.cover, IconID: pics.icon, CoverSource: pics.source,
				CoverComing: pics.cover == "" && o.coverComing(covers.Ref{System: a.System, Title: b.TitleID}),
			})
		}
		if g := &res.Games[i]; !g.OpensGame && o.shelf.opens[gameOf{a.ID, b.TitleID}] {
			// Of the emulators that share the save, one that opens the game.
			g.Adapter, g.OpensGame = a.ID, true
		}
		for j := range res.Games[i].Playthroughs {
			p := &res.Games[i].Playthroughs[j]
			p.Here = p.Here || slotID(res.Profile, p.ID) == b.SlotID
		}
	}
	slices.SortFunc(res.Games, func(a, b LibraryGame) int {
		return cmp.Or(cmp.Compare(a.System, b.System), cmp.Compare(a.TitleID, b.TitleID), cmp.Compare(a.Adapter, b.Adapter))
	})
	return res
}

// playthroughs lists those of a game in a Profile, the main one first unless
// it is archived and another one is active.
func (o *Ops) playthroughs(st *state.State, lib *protocol.Library, profile string, a *adapters.Adapter, key protocol.SaveKey) []LibraryPlaythrough {
	active := activePlaythrough(lib, profile, key)
	entry := func(id, name string) LibraryPlaythrough {
		save := o.keyWith(a, key.TitleID, slotID(profile, id))
		_, started := st.KnownHeadOf(save)
		p := LibraryPlaythrough{ID: id, Name: name, Active: id == active, Started: started || knownHead(st, save, false) != nil}
		if info := st.HeadInfoOf(save); info != nil {
			p.LastSavedAt, p.LastDeviceName = &info.ReceivedAt, info.DeviceName
			p.LastOnThisDevice = st.DeviceID != "" && info.DeviceID == st.DeviceID
		}
		return p
	}
	main, out := entry(protocol.MainID, ""), []LibraryPlaythrough{}
	hidden := false
	for _, p := range lib.Playthroughs {
		if p.ProfileID != profile || p.Key != key {
			continue
		}
		switch {
		case p.ID == protocol.MainID:
			main.Name, hidden = p.Name, p.Archived
		case !p.Archived:
			out = append(out, entry(p.ID, p.Name))
		}
	}
	if hidden && !main.Active {
		return out
	}
	return append([]LibraryPlaythrough{main}, out...)
}

// PutProfile creates a Profile, without an id, else names or archives it.
func (o *Ops) PutProfile(ctx context.Context, p protocol.Profile) (LibraryResult, error) {
	return o.changeLibrary(ctx, func(ctx context.Context, c *service.Client, st *state.State) error {
		var err error
		if p.ID == "" {
			if p.ID, err = newLibraryID(); err != nil {
				return err
			}
		}
		if p.Name, err = protocol.CleanGameName(p.Name); err != nil || p.Validate() != nil {
			return opErr(CodeInvalidRequest, "a profile needs a name of 1 to %d characters", protocol.MaxLibraryNameRunes)
		}
		lib, err := c.PutProfile(ctx, p)
		return keepLibrary(st, lib, reread(ctx, c, &lib, err, func() bool { return slices.Contains(lib.Profiles, p) }))
	})
}

// UseProfile makes this device the one of a Profile: each game then opens the
// active Playthrough of that Profile.
func (o *Ops) UseProfile(ctx context.Context, id string) (LibraryResult, error) {
	return o.changeLibrary(ctx, func(ctx context.Context, c *service.Client, st *state.State) error {
		o.readLibrary(ctx, c, st)
		if id != protocol.MainID && (st.Library == nil || !slices.ContainsFunc(st.Library.Profiles, func(p protocol.Profile) bool { return p.ID == id && !p.Archived })) {
			return opErr(protocol.CodeUnknownProfile, "the account has no profile %q", id)
		}
		st.LibraryProfile = id
		if id == protocol.MainID {
			st.LibraryProfile = ""
		}
		return nil
	})
}

// PutPlaythrough creates a Playthrough of a game, without an id, else names or
// archives it; with Use it becomes the active one of the Profile of this
// device, on every device.
func (o *Ops) PutPlaythrough(ctx context.Context, req PlaythroughRequest) (LibraryResult, error) {
	if copied := req.ID == "" && req.Copy; copied {
		// The copy is the one of what the player has now: it is sent first.
		if err := o.sendForCopy(ctx, req); err != nil {
			return LibraryResult{}, err
		}
	}
	return o.changeLibrary(ctx, func(ctx context.Context, c *service.Client, st *state.State) error {
		a, ok := o.cat.Lookup(req.Adapter)
		if !ok {
			return o.unknownAdapter(req.Adapter)
		}
		key, _, err := o.saveKey(a.ID, req.TitleID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(st.Bindings, func(b state.Binding) bool {
			ba, ok := o.cat.Lookup(b.Adapter)
			return ok && o.keyWith(ba, b.TitleID, "") == key
		}) {
			return opErr(CodeUnknownGame, "no save of this device is the game %s", key.TitleID)
		}
		profile := profileOf(st)
		p := protocol.Playthrough{ID: req.ID, ProfileID: profile, Key: key, Archived: req.Archived}
		created := p.ID == ""
		if created && a.KeyFamily == adapters.KeyFamilyMemoryCard {
			return opErr(CodeSharedCard, "%s is a memory card of several games: a playthrough of its own would take them all away", key.TitleID)
		}
		if created {
			if p.ID, err = newLibraryID(); err != nil {
				return err
			}
		}
		var from *string
		if created && req.Copy {
			active := o.keyWith(a, key.TitleID, o.chosenSlotID(st, a, key.TitleID))
			head, ok := st.KnownHeadOf(active)
			if !ok {
				return opErr(CodeNotPlayed, "this game has no save to copy yet")
			}
			from = &head
		}
		if created || req.Name != "" || req.Archived {
			if p.Name, err = protocol.CleanGameName(req.Name); err != nil || p.Validate() != nil {
				return opErr(CodeInvalidRequest, "a playthrough needs a name of 1 to %d characters", protocol.MaxLibraryNameRunes)
			}
			if err := putPlaythrough(ctx, c, st, p); err != nil {
				return err
			}
		}
		if from != nil {
			// The Service keeps the archive: the Version is only listed again, as
			// a restoration does.
			if err := o.startFrom(ctx, c, st, o.keyWith(a, key.TitleID, slotID(profile, p.ID)), *from); err != nil {
				return err
			}
		}
		if !req.Use || req.Archived {
			return nil
		}
		lib, err := c.PutActive(ctx, protocol.ActivePlaythrough{ProfileID: profile, Key: key, PlaythroughID: p.ID})
		return keepLibrary(st, lib, err)
	})
}

// sendForCopy sends what the folders hold of a game before it is copied. An
// emulator that runs may still write, and a progress that did not leave would
// be missing in the copy: the player closes the emulator, or tries again.
func (o *Ops) sendForCopy(ctx context.Context, req PlaythroughRequest) error {
	a, ok := o.cat.Lookup(req.Adapter)
	if !ok {
		return o.unknownAdapter(req.Adapter)
	}
	key, _, err := o.saveKey(a.ID, req.TitleID)
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now()); err != nil {
		return err
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	for _, b := range st.Bindings {
		ba, ok := o.cat.Lookup(b.Adapter)
		if !ok || o.keyWith(ba, b.TitleID, "") != key {
			continue
		}
		if running := o.isRunning(ba); running != nil && !o.driven() {
			if on, err := running(); on || err != nil {
				return opErr(CodeEmulatorOpen, "close %s first: the copy takes what you saved last", ba.DisplayName)
			}
		}
		if b.LocalVersionID != nil && b.State != StateUpToDate {
			return opErr(CodeNotSent, "the last progress of this game did not reach the account yet: try again once it is synchronised")
		}
	}
	return nil
}

func putPlaythrough(ctx context.Context, c *service.Client, st *state.State, p protocol.Playthrough) error {
	lib, err := c.PutPlaythrough(ctx, p)
	return keepLibrary(st, lib, reread(ctx, c, &lib, err, func() bool { return slices.Contains(lib.Playthroughs, p) }))
}

// reread tells whether a write whose answer was lost was done, before the
// player makes it again under another id: it reads the library and returns nil
// when done finds the write in it.
func reread(ctx context.Context, c *service.Client, lib *protocol.Library, err error, done func() bool) error {
	var pe *service.ProblemError
	if err == nil || errors.As(err, &pe) {
		return err
	}
	if now, rerr := c.Library(ctx, 0); rerr == nil && now != nil {
		if *lib = *now; done() {
			return nil
		}
	}
	return err
}

// startFrom makes a Version the account has the first one of a Playthrough.
func (o *Ops) startFrom(ctx context.Context, c *service.Client, st *state.State, key protocol.SaveKey, version string) error {
	resp, err := c.Commit(ctx, protocol.CommitRequest{Key: key, VersionID: version})
	switch {
	case service.IsCode(err, protocol.CodeBlobMissing):
		return opErr(CodeVersionGone, "the Service no longer keeps this Version")
	case err != nil:
		return serviceError(err, "start this playthrough")
	}
	st.SetKnownHead(key, &resp.Head, resp.HeadInfo)
	return nil
}

// changeLibrary runs an operation on the library, then a synchronisation that
// brings the folders to it.
func (o *Ops) changeLibrary(ctx context.Context, change func(context.Context, *service.Client, *state.State) error) (LibraryResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return LibraryResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return LibraryResult{}, err
	}
	changeErr := change(ctx, c, st)
	// What the Service accepted before a refusal stays.
	if err := o.save(st); err != nil {
		return LibraryResult{}, err
	}
	if changeErr != nil {
		return LibraryResult{}, changeErr
	}
	if _, err := o.run(ctx, nil, modeSync, o.cfg.Clock.Now()); err != nil {
		return LibraryResult{}, err
	}
	if st, err = state.Load(o.cfg.StateDir); err != nil {
		return LibraryResult{}, err
	}
	return o.libraryResult(st), nil
}

// keepLibrary keeps the answer of a write to the library, or explains its
// refusal.
func keepLibrary(st *state.State, lib protocol.Library, err error) error {
	switch {
	case err == nil:
		st.Library = &lib
		forgetProfile(st)
		return nil
	case service.IsCode(err, protocol.CodeTooManyProfiles):
		return opErr(protocol.CodeTooManyProfiles, "an account holds %d profiles at most", protocol.MaxProfiles)
	case service.IsCode(err, protocol.CodeTooManyPlaythroughs):
		return opErr(protocol.CodeTooManyPlaythroughs, "a game holds %d playthroughs at most", protocol.MaxPlaythroughs)
	case service.IsCode(err, protocol.CodeMainProfile):
		return opErr(protocol.CodeMainProfile, "the main profile cannot be archived")
	case service.IsCode(err, protocol.CodeUnknownProfile):
		return opErr(protocol.CodeUnknownProfile, "the account has no such profile any more")
	case service.IsCode(err, protocol.CodeUnknownPlaythrough):
		return opErr(protocol.CodeUnknownPlaythrough, "the account has no such playthrough any more")
	default:
		return serviceError(err, "change the profiles and playthroughs")
	}
}

// keepOthers gives each side of a Conflict but the chosen one a Playthrough of
// its own, before the Conflict closes: nothing then depends on the history. A
// side that is already the Head of a Playthrough of the game is not kept
// twice, so the same choice may be made again after a failure.
func (o *Ops) keepOthers(ctx context.Context, c *service.Client, st *state.State, saves protocol.SavesResponse, key protocol.SaveKey, cf protocol.ConflictInfo, chosen string) error {
	a := o.adapterOfKey(key)
	if a == nil {
		return opErr(CodeUnknownGame, "no emulator of this device plays this game")
	}
	base := o.keyWith(a, key.TitleID, "")
	profile := profileOf(st)
	kept := func(id string) bool {
		return slices.ContainsFunc(saves.Saves, func(si protocol.SaveInfo) bool {
			slot, _ := protocol.SplitSlot(si.Key.Slot)
			game := si.Key
			game.Slot = slot
			return si.Key != key && game == base && sameID(si.Head, &id)
		})
	}
	for _, v := range cf.Versions {
		if v.VersionID == chosen || kept(v.VersionID) {
			continue
		}
		id := sideID(cf.ConflictID, v.VersionID)
		if err := putPlaythrough(ctx, c, st, protocol.Playthrough{ID: id, ProfileID: profile, Key: base, Name: o.originName(st, key, v)}); err != nil {
			return err
		}
		if err := o.startFrom(ctx, c, st, o.keyWith(a, key.TitleID, slotID(profile, id)), v.VersionID); err != nil {
			return err
		}
	}
	return nil
}

// originName names the Playthrough made from a side of a Conflict: the
// emulator of this device that holds it, else its device.
func (o *Ops) originName(st *state.State, key protocol.SaveKey, v protocol.VersionInfo) string {
	name := v.DeviceName
	if a, ok := o.cat.Lookup(o.holderOf(st, key, v.VersionID)); ok {
		name, _, _ = strings.Cut(a.DisplayName, " (")
	}
	if r := []rune(name); len(r) > protocol.MaxLibraryNameRunes {
		name = string(r[:protocol.MaxLibraryNameRunes])
	}
	if clean, err := protocol.CleanGameName(name); err == nil && clean != "" {
		return clean
	}
	return "2"
}

// adapterOfKey returns an Adapter whose saves have this key.
func (o *Ops) adapterOfKey(key protocol.SaveKey) *adapters.Adapter {
	slot, _ := protocol.SplitSlot(key.Slot)
	for i := range o.cat.Adapters {
		a := &o.cat.Adapters[i]
		if a.System == key.System && a.Slot == slot && o.cat.SaveFamily(a.FormatFamily) == key.FormatFamily {
			return a
		}
	}
	return nil
}
