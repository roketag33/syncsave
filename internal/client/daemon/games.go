package daemon

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/identity"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Codes of story 3.3. The local API answers them with their own HTTP
// status (localapi/games.go).
const (
	// CodeGameNotFound: no Save of this device has this reference (404).
	CodeGameNotFound = "game_not_found"
	// CodeAmbiguousGame: the reference names Saves of several systems; give
	// the system (409).
	CodeAmbiguousGame = "ambiguous_game"
	// CodeGameIdentityFixed: the Save is identified by its path or its
	// content; the player cannot bind it to another Game (409).
	CodeGameIdentityFixed = "game_identity_fixed"
	// CodeGameNotToConfirm: only a Game to confirm can be ignored (409).
	CodeGameNotToConfirm = "game_not_to_confirm"
)

// Statuses of a Game (GameResult.Status). Ignored wins over the others.
const (
	GameIdentified = "identified"
	GameToConfirm  = "to_confirm"
	GameIgnored    = "ignored"
)

// MessageUnknownTitle is the i18n key of the question asked for a Game the
// catalogue does not name (AD-22); its argument is titleid.
const MessageUnknownTitle = "catalog.unknown_title"

// i18n keys of a confirmation the Service refused for good (AD-22): it then
// applies on this device only. MessageConfirmationRefusedLimit when the
// Player keeps the largest number of confirmed games already;
// MessageConfirmationRefused otherwise, with the argument code, the problem
// code of the Service.
const (
	MessageConfirmationRefused      = "catalog.confirmation_refused"
	MessageConfirmationRefusedLimit = "catalog.confirmation_refused_limit"
)

// GamesResult lists the Games of the Saves of this device.
type GamesResult struct {
	Games []GameResult `json:"games"`
}

// GameResult is the Game of a Save reference of this device (AD-08).
type GameResult struct {
	System string `json:"system"`
	// Ref names the Save the same way on every Device (for Switch, the
	// canonical TitleID).
	Ref string `json:"ref"`
	// GameID is empty when the identity is only proposed and unknown.
	GameID string `json:"game_id,omitempty"`
	// Level is internal_id, rom_hash, confirmed or proposed.
	Level string `json:"level"`
	Name  string `json:"name,omitempty"`
	// NameSource is catalog, player or device, empty without a name.
	NameSource string `json:"name_source,omitempty"`
	// Status is identified, to_confirm or ignored.
	Status string `json:"status"`
	// Held is true when the Save is neither sent nor written until the
	// player confirms its Game (INV-1).
	Held bool `json:"held"`
	// Key is the key of the Save, when it is neither held nor ignored.
	Key *protocol.SaveKey `json:"key,omitempty"`
	// Adapters are the emulators of this device that hold the Save.
	Adapters []string `json:"adapters"`
	// Message is the question for the player, as an i18n key and its
	// arguments, when the Game has no name and is to confirm.
	Message *Message `json:"message,omitempty"`
	// ConfirmationPending is true while the confirmation of the player is
	// not kept by the Service yet.
	ConfirmationPending bool `json:"confirmation_pending"`
	// ConfirmationRefused is set when the Service refused the confirmation
	// of the player for good: it applies on this device only, and the other
	// Devices of the Player do not get it. Its i18n key tells why.
	ConfirmationRefused *Message `json:"confirmation_refused,omitempty"`
}

// Message is a text for the player, as an i18n key and its arguments.
type Message struct {
	Key  string            `json:"key"`
	Args map[string]string `json:"args,omitempty"`
}

// GameRequest confirms the Game of a Save reference and may name it. System
// may be empty when the reference names one system only; GameID empty
// keeps the Game of the resolution; Name empty gives no name.
type GameRequest struct {
	System string `json:"system,omitempty"`
	Ref    string `json:"ref"`
	GameID string `json:"game_id,omitempty"`
	Name   string `json:"name,omitempty"`
}

// GameRef names a Save reference; System may be empty when the reference
// names one system only.
type GameRef struct {
	System string `json:"system,omitempty"`
	Ref    string `json:"ref"`
}

// identified is a Save of an emulator with its identity.
type identified struct {
	a  *adapters.Adapter
	s  detect.Save
	ev identity.Evidence
	id identity.Identity
	// ignored: the player ignored it on this device; collision: its Game is
	// the one of another Save of the same emulator and profile.
	ignored, collision bool
	// coreUnknown: a RetroArch Save of a core no Adapter names (the generic
	// Adapter). It stays held, even confirmed: its format family is unknown
	// (AD-10, story 3.5).
	coreUnknown bool
	// duplicate: another save file of the same emulator and profile is the
	// same Game (two names of one ROM): both stay held until one is left,
	// so that neither replaces the other (INV-3, INV-4).
	duplicate bool
	// confirmedAs is the Game the player confirmed for the reference read
	// from the name of a RetroArch Save, when the hash of its ROM, found
	// since, is another Game: the Save follows its ROM, and its Binding
	// under the confirmed Game moves to it (identify).
	confirmedAs string
}

func (x identified) withheld() bool {
	return x.ignored || x.id.Held || x.collision || x.coreUnknown || x.duplicate || x.s.Compressed
}

// i18n keys of story 3.5, follow-up review: MessageDuplicateSave for the
// save files of one Game held together (argument ref);
// MessageROMFound for a Save confirmed by its name whose ROM is found
// since, and which follows the Game of its ROM (arguments ref, gameid).
const (
	MessageDuplicateSave = "catalog.duplicate_save"
	MessageROMFound      = "catalog.rom_found"
)

// evidence is what this device knows of the Game of a Save: for Switch,
// its TitleID read from the path is the internal id, as a disc serial is;
// a memory card is an internal id of a container; for RetroArch, the
// hash of its ROM (story 3.5), or only its reference, read from its name,
// when its ROM is not found; any other key family only proposes its
// reference.
func (o *Ops) evidence(a *adapters.Adapter, s detect.Save) identity.Evidence {
	ev := identity.Evidence{Ref: identity.Ref{System: a.System, Ref: s.TitleID}, KeyFamily: a.KeyFamily, DeviceName: s.Name}
	switch {
	case a.KeyFamily == adapters.KeyFamilySwitchTitleID, a.KeyFamily == adapters.KeyFamilyDiscSerial, a.KeyFamily == adapters.KeyFamilyPort:
		// A disc serial read from the path is an internal id (story 3.6), as
		// the game_id a port Adapter declares is (story 3.4).
		ev.InternalID = s.TitleID
	case a.KeyFamily == adapters.KeyFamilyMemoryCard:
		// A shared memory card holds several Games: one Save named by its
		// card, never to confirm (story 3.6).
		ev.InternalID, ev.Container = s.TitleID, true
	case a.KeyFamily == adapters.KeyFamilyROMHash && s.ROMHash != "":
		ev.ROMHash = s.ROMHash
	default:
		ev.Proposed = s.TitleID
	}
	if o.proposeOnly != nil && o.proposeOnly(a.ID, s.TitleID) {
		ev.InternalID, ev.ROMHash, ev.Proposed, ev.Container = "", "", s.TitleID, false
	}
	return ev
}

// keepNames records the names detection read for the Switch games, and gives
// back a recorded one to a Save whose name is no longer found: the logs of an
// emulator are replaced after a few games. The other names are in the save or
// in its file name, so they are always found again.
func keepNames(st *state.State, found detect.Result) {
	for _, emu := range found.Emulators {
		if emu.Adapter.KeyFamily != adapters.KeyFamilySwitchTitleID {
			continue
		}
		system := emu.Adapter.System
		for i := range emu.Saves {
			s := &emu.Saves[i]
			if s.Name == "" {
				s.Name = st.DeviceNames[system][s.TitleID]
				continue
			}
			if st.DeviceNames == nil {
				st.DeviceNames = map[string]map[string]string{}
			}
			if st.DeviceNames[system] == nil {
				st.DeviceNames[system] = map[string]string{}
			}
			st.DeviceNames[system][s.TitleID] = s.Name
		}
	}
}

// confirmedOf returns the confirmed binding of a reference, or nil.
func confirmedOf(st *state.State, ref identity.Ref) *identity.Binding {
	b := st.GameBindingOf(ref.System, ref.Ref)
	if b == nil {
		return nil
	}
	return &identity.Binding{Ref: ref, GameID: b.GameID, Name: b.Name}
}

// identities resolves the identity of every Save of an emulator. A Save
// whose resolved Game is the Game of another Save of the same profile is
// marked in collision: it stays held. A Save whose Game is its own
// reference takes its Game first, also while it is held or ignored, so that
// another Save never takes its key in the meantime.
func (o *Ops) identities(st *state.State, emu detect.Emulator) []identified {
	a := emu.Adapter
	out := make([]identified, 0, len(emu.Saves))
	type slot struct{ profile, game string }
	taken := map[slot]bool{}
	// Save files of one Game under two names (detect keeps both): each
	// stays held (follow-up review of story 3.5).
	files := map[slot]int{}
	for _, s := range emu.Saves {
		if s.File != "" {
			files[slot{s.ProfileID, s.TitleID}]++
		}
	}
	for _, s := range emu.Saves {
		ev := o.evidence(a, s)
		x := identified{a: a, s: s, ev: ev, id: identity.Resolve(ev, o.cat, confirmedOf(st, ev.Ref))}
		x.ignored = st.Ignored(a.System, s.TitleID)
		x.coreUnknown = a.UnknownCores()
		x.duplicate = s.File != "" && files[slot{s.ProfileID, s.TitleID}] > 1
		if a.KeyFamily == adapters.KeyFamilyROMHash && s.ROMHash != "" && s.Ref != "" && !strings.EqualFold(s.Ref, s.TitleID) {
			if gb := st.GameBindingOf(a.System, s.Ref); gb != nil && gb.GameID != "" && gb.GameID != s.TitleID {
				x.confirmedAs = gb.GameID
			}
		}
		if x.id.GameID == s.TitleID {
			taken[slot{s.ProfileID, s.TitleID}] = true
		}
		out = append(out, x)
	}
	for i := range out {
		x := &out[i]
		if x.withheld() || x.id.GameID == x.s.TitleID {
			continue
		}
		k := slot{x.s.ProfileID, x.id.GameID}
		if taken[k] {
			x.collision = true
			o.cfg.Logger.Warn("a confirmed Game is already the Game of another save of this emulator: the save stays held",
				"adapter", a.ID, "title_id", x.s.TitleID, "game_id", x.id.GameID)
			continue
		}
		taken[k] = true
	}
	return out
}

// identify applies the identity of the Saves to what detection found
// (AD-08). A Save ignored on this device, or whose identity is only
// proposed, is removed from the Saves: it is neither bound, sent nor
// written (INV-1), and the base of its former Bindings is kept in
// KeptBases, so that confirming or unignoring it binds it again with its
// base. A Save confirmed as another Game takes the id of that Game in its
// key; the Binding under its own reference then leaves, its base kept in
// KeptBases. Parents and profiles do not change. It returns a new Result and
// leaves found as it was.
func (o *Ops) identify(st *state.State, found detect.Result) detect.Result {
	out := detect.Result{Emulators: make([]detect.Emulator, len(found.Emulators))}
	// held: the keys whose queued Versions must not leave (flush); active:
	// the keys a bound Save uses now, which stay sendable; idents: what each
	// Save resolves to, by its own reference (queueHeld); renamed: the own
	// keys of the Saves bound to another Game.
	held, active := map[bindingKey]bool{}, map[bindingKey]bool{}
	idents := map[bindingKey]resolved{}
	var renamed []bindingKey
	// moves: the Bindings under a Game confirmed by the name of a Save whose
	// ROM is found since, and the key of the hash of that ROM.
	type move struct{ from, to bindingKey }
	var moves []move
	recordFiles(savefs.Or(o.cfg.FS), st, found)
	for i, emu := range found.Emulators {
		saves := make([]detect.Save, 0, len(emu.Saves))
		for _, x := range o.identities(st, emu) {
			s := x.s
			own := bindingKey{emu.Adapter.ID, s.ProfileID, s.TitleID}
			idents[own] = resolved{game: x.id.GameID, withheld: x.withheld()}
			if x.confirmedAs != "" {
				moves = append(moves, move{from: bindingKey{emu.Adapter.ID, s.ProfileID, x.confirmedAs}, to: own})
			}
			if x.withheld() {
				keepBase(st, own)
				held[own] = true
				if x.id.GameID != "" && x.id.GameID != s.TitleID {
					other := bindingKey{emu.Adapter.ID, s.ProfileID, x.id.GameID}
					keepBase(st, other)
					held[other] = true
				}
				continue
			}
			if x.id.GameID != s.TitleID {
				// A Version queued under the reference before the player
				// bound it to another Game does not leave under that key.
				held[own] = true
				renamed = append(renamed, own)
				s.TitleID, s.Key.TitleID = x.id.GameID, x.id.GameID
			}
			active[bindingKey{emu.Adapter.ID, s.ProfileID, s.TitleID}] = true
			saves = append(saves, s)
		}
		emu.Saves = saves
		out.Emulators[i] = emu
	}
	for k := range active {
		delete(held, k)
	}
	// The Binding of a renamed Save under its own reference holds no folder
	// any more: it leaves, its base kept aside, instead of staying reported
	// absent; unless another Save uses that key now (bind keeps it), or it
	// holds what only it knows of this folder (retire).
	for _, k := range renamed {
		if !active[k] {
			retire(st, k)
		}
	}
	// A Save confirmed by its name, whose ROM is found since, follows the
	// Game of its ROM: its Binding under the confirmed Game holds no file
	// any more, and its base moves to the key of the ROM, instead of a
	// Binding reported absent and a new one without a base. When that key
	// already has a Head at the Service, the first commit with this base
	// opens a Conflict that keeps both Versions (INV-4). Unless another
	// Save uses the confirmed Game now.
	for _, m := range moves {
		if _, used := idents[m.from]; used || active[m.from] {
			continue
		}
		moveBase(st, m.from, m.to)
	}
	o.held, o.idents = held, idents
	return out
}

// moveBase moves the Binding of from (or its kept base) to the key to, kept
// in KeptBases so that bind takes it up with its base and its vault. What
// it knew of the Save of from alone (a pending write, a Conflict, a state)
// stays behind. When to has a Binding or a kept base already, the Binding
// of from leaves as retire does.
func moveBase(st *state.State, from, to bindingKey) {
	is := func(k bindingKey) func(state.Binding) bool {
		return func(b state.Binding) bool { return keyOf(b) == k }
	}
	if slices.ContainsFunc(st.Bindings, is(to)) || slices.ContainsFunc(st.KeptBases, is(to)) {
		retire(st, from)
		return
	}
	var b state.Binding
	if i := slices.IndexFunc(st.Bindings, is(from)); i >= 0 {
		b = st.Bindings[i]
		st.Bindings = slices.Delete(st.Bindings, i, i+1)
	} else if i := slices.IndexFunc(st.KeptBases, is(from)); i >= 0 {
		b = st.KeptBases[i]
		st.KeptBases = slices.Delete(st.KeptBases, i, i+1)
	} else {
		return
	}
	if b.BaseVersionID == nil && len(b.Vault) == 0 {
		return
	}
	b.TitleID = to.title
	b.State, b.Cause = "", ""
	b.PendingWrite, b.ShrinkConfirmed = nil, nil
	b.ConflictID, b.ConflictVersionID = "", nil
	st.KeptBases = append(st.KeptBases, b)
}

// resolved is what a Save resolves to: its Game, and whether it is withheld
// (held, ignored or in collision).
type resolved struct {
	game     string
	withheld bool
}

// retire moves the Binding of k to KeptBases, as keepBase does, unless it
// has no base and holds a vault, a pending write or a Conflict: such a
// Binding stays, so that nothing this device knows of a local Version is
// lost (INV-3, INV-7).
func retire(st *state.State, k bindingKey) {
	i := slices.IndexFunc(st.Bindings, func(b state.Binding) bool { return keyOf(b) == k })
	if i < 0 {
		return
	}
	if b := st.Bindings[i]; b.BaseVersionID == nil && (len(b.Vault) > 0 || b.PendingWrite != nil || b.ConflictID != "") {
		return
	}
	keepBase(st, k)
}

// queueHeld reports whether a queued Version waits without being sent: its
// Save is ignored on this device, or held, or bound to another Game since it
// was queued (INV-1). It stays in the queue (INV-3). An entry that names the
// reference of its folder (Ref) leaves only while that Save, as the last
// detection found it, still resolves to the Game of the entry and is not
// withheld; an older entry, or one whose Save is not found, is judged by its
// key.
func (o *Ops) queueHeld(st *state.State, e state.QueueEntry) bool {
	if st.Ignored(e.Key.System, e.TitleID) {
		return true
	}
	if e.Ref != "" {
		if r, ok := o.idents[bindingKey{e.Adapter, e.ProfileID, e.Ref}]; ok {
			return r.withheld || r.game != e.TitleID
		}
	}
	return o.held[bindingKey{e.Adapter, e.ProfileID, e.TitleID}]
}

// refOf returns the reference of the folder of the Save that a Binding
// binds now: the title of the Binding, unless the player bound that Save to
// another Game (enqueue records it in QueueEntry.Ref).
func (o *Ops) refOf(b state.Binding) string {
	ref := ""
	for k, r := range o.idents {
		if k.adapter != b.Adapter || k.profile != b.ProfileID || r.withheld || r.game != b.TitleID {
			continue
		}
		if k.title == b.TitleID {
			return k.title
		}
		if ref == "" || k.title < ref {
			ref = k.title
		}
	}
	if ref == "" {
		return b.TitleID
	}
	return ref
}

// unsentVersion is the refusal of a choice of the player while a Version of
// this device for the Save of key waits in the queue (Resolve). When every
// such Version is held by the identity of its Game, syncsave sync would not
// send it: the message says what the player must do instead (INV-1, INV-3).
// It detects again to judge with what the folders hold now; st is not
// saved.
func (o *Ops) unsentVersion(st *state.State, key protocol.SaveKey) *OpError {
	generic := opErr(CodeUnsentVersion, "a version of this device for this save is not sent yet; run syncsave sync, then syncsave conflicts")
	// While the licence suspends the upload, syncsave sync would not send
	// it either (follow-up review of story 7.2).
	if cause := o.uploadCause(st); cause != "" {
		return unsentLicence(cause)
	}
	if _, err := o.detect(st); err != nil {
		return generic
	}
	var first *state.QueueEntry
	for i := range st.Queue {
		e := &st.Queue[i]
		if e.Key != key {
			continue
		}
		if !o.queueHeld(st, *e) {
			return generic
		}
		if first == nil {
			first = e
		}
	}
	if first == nil {
		return generic
	}
	ref := first.Ref
	if ref == "" {
		ref = first.TitleID
	}
	if st.Ignored(key.System, first.TitleID) || st.Ignored(key.System, ref) {
		return opErr(CodeUnsentVersion, "a version of this device for this save waits because its game is ignored on this device; run syncsave games unignore %s, then syncsave sync and syncsave conflicts", ref)
	}
	return opErr(CodeUnsentVersion, "a version of this device for this save waits until its game is confirmed; see syncsave games, confirm it with syncsave games confirm %s, then run syncsave sync and syncsave conflicts", ref)
}

// keepBase moves the Binding of k, if any, from the Bindings to KeptBases
// when it has a base (replacing a kept base of the same key); a Binding
// without a base has nothing to keep.
func keepBase(st *state.State, k bindingKey) {
	i := slices.IndexFunc(st.Bindings, func(b state.Binding) bool { return keyOf(b) == k })
	if i < 0 {
		return
	}
	b := st.Bindings[i]
	st.Bindings = slices.Delete(st.Bindings, i, i+1)
	if b.BaseVersionID == nil {
		return
	}
	st.KeptBases = slices.DeleteFunc(st.KeptBases, func(kb state.Binding) bool { return keyOf(kb) == k })
	st.KeptBases = append(st.KeptBases, b)
}

// sendableQueue reports whether the queue holds an entry that is not held:
// a held one waits without a retry (INV-1). While the licence suspends the
// upload (the token held, or the last refusal of the Service), no entry is
// sendable either: the queue waits for the PollEvery synchronisation, which
// renews the token and tries the queue again, instead of a call to the
// Service every retryEvery (follow-up review of story 7.2).
func (o *Ops) sendableQueue(st *state.State) bool {
	if !slices.ContainsFunc(st.Queue, func(e state.QueueEntry) bool { return !o.queueHeld(st, e) }) {
		return false
	}
	return o.uploadCause(st) == ""
}

// game is a Game of this device with what an operation needs of it.
type game struct {
	res GameResult
	a   *adapters.Adapter
	ev  identity.Evidence
	id  identity.Identity
}

// games lists the Games of the Saves of the chosen profiles, one per
// reference, sorted by system then reference.
func (o *Ops) games(st *state.State, found detect.Result) []game {
	index := map[identity.Ref]int{}
	var out []game
	for _, emu := range found.Emulators {
		profile := chooseProfile(st, emu)
		if profile == "" {
			continue
		}
		emu.Saves = append(slices.Clone(emu.Saves), o.emptied(st, emu)...)
		for _, x := range o.identities(st, emu) {
			if x.s.ProfileID != profile {
				continue
			}
			ref := x.ev.Ref
			if i, ok := index[ref]; ok {
				g := &out[i]
				if !slices.Contains(g.res.Adapters, x.a.ID) {
					g.res.Adapters = append(g.res.Adapters, x.a.ID)
				}
				// One emulator that must hold its Save holds the Game, which
				// is then to confirm.
				if x.withheld() && !g.res.Held && !x.ignored {
					g.res.Held, g.res.Key = true, nil
					if g.res.Status == GameIdentified {
						g.res.Status = GameToConfirm
					}
					if x.coreUnknown {
						g.res.Message = unknownCore(g.res.Ref)
					} else if x.s.Compressed {
						g.res.Message = compressedSave(g.res.Ref)
					} else if x.duplicate {
						g.res.Message = duplicateSave(g.res.Ref)
					} else if g.res.Name == "" && g.res.Message == nil {
						title := g.res.GameID
						if title == "" {
							title = g.res.Ref
						}
						g.res.Message = &Message{Key: MessageUnknownTitle, Args: map[string]string{"titleid": title}}
					}
				}
				continue
			}
			index[ref] = len(out)
			out = append(out, o.gameOf(st, x))
		}
	}
	for i := range out {
		slices.Sort(out[i].res.Adapters)
	}
	slices.SortFunc(out, func(a, b game) int {
		if c := strings.Compare(a.res.System, b.res.System); c != 0 {
			return c
		}
		return strings.Compare(a.res.Ref, b.res.Ref)
	})
	return out
}

func (o *Ops) gameOf(st *state.State, x identified) game {
	a, id := x.a, x.id
	r := GameResult{
		System: a.System, Ref: x.ev.Ref.Ref, GameID: id.GameID, Level: id.Level,
		Name: id.Name, NameSource: id.NameSource, Held: id.Held || x.collision || x.coreUnknown || x.duplicate || x.s.Compressed,
		Adapters: []string{a.ID},
	}
	if b := st.GameBindingOf(a.System, r.Ref); b != nil {
		r.ConfirmationPending = b.Pending
		if b.Refused != "" {
			r.ConfirmationRefused = refusalOf(b.Refused)
		}
	}
	switch {
	case x.ignored:
		r.Status = GameIgnored
	case id.ToConfirm || x.collision || x.coreUnknown || x.duplicate || x.s.Compressed:
		r.Status = GameToConfirm
	default:
		r.Status = GameIdentified
	}
	if !r.Held && !x.ignored && id.GameID != "" {
		r.Key = &protocol.SaveKey{System: a.System, TitleID: id.GameID, FormatFamily: o.cat.SaveFamily(a.FormatFamily), Slot: a.Slot}
	}
	switch {
	case x.coreUnknown && r.Status == GameToConfirm:
		r.Message = unknownCore(r.Ref)
	case x.s.Compressed && r.Status == GameToConfirm:
		r.Message = compressedSave(r.Ref)
	case x.duplicate && r.Status == GameToConfirm:
		r.Message = duplicateSave(r.Ref)
	case x.confirmedAs != "" && !x.ignored:
		r.Message = &Message{Key: MessageROMFound, Args: map[string]string{"ref": x.s.Ref, "gameid": x.confirmedAs}}
	case r.Name == "" && r.Status == GameToConfirm:
		title := id.GameID
		if title == "" {
			title = r.Ref
		}
		r.Message = &Message{Key: MessageUnknownTitle, Args: map[string]string{"titleid": title}}
	}
	return game{res: r, a: a, ev: x.ev, id: id}
}

// duplicateSave is the text of the save files of one Game held together.
func duplicateSave(ref string) *Message {
	return &Message{Key: MessageDuplicateSave, Args: map[string]string{"ref": ref}}
}

func gameResults(gs []game) GamesResult {
	out := GamesResult{Games: make([]GameResult, 0, len(gs))}
	for _, g := range gs {
		out.Games = append(out.Games, g.res)
	}
	return out
}

// listGames detects the emulators, without the identity filter, and lists
// their Games.
func (o *Ops) listGames(st *state.State) ([]game, error) {
	found, err := o.detectRaw(st)
	if err != nil {
		return nil, err
	}
	return o.games(st, found), nil
}

// findGame returns the Game of a reference, compared without case, in a
// system when one is given.
func findGame(gs []game, system, ref string) (game, error) {
	var match []game
	for _, g := range gs {
		if strings.EqualFold(g.res.Ref, ref) && (system == "" || g.res.System == system) {
			match = append(match, g)
		}
	}
	switch len(match) {
	case 0:
		return game{}, opErr(CodeGameNotFound, "no save of this device is the game %q; list them with: syncsave games", ref)
	case 1:
		return match[0], nil
	default:
		return game{}, opErr(CodeAmbiguousGame, "%q names saves of several systems; give the system with --system", ref)
	}
}

// Games lists the Games of the Saves of this device, without calling the
// Service (E03-REQ-29, E03-REQ-30).
func (o *Ops) Games(_ context.Context) (GamesResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return GamesResult{}, err
	}
	gs, err := o.listGames(st)
	if err != nil {
		return GamesResult{}, err
	}
	return gameResults(gs), nil
}

// rebind detects and binds again with the identities of st, then saves it.
func (o *Ops) rebind(st *state.State) error {
	found, err := o.detectRecovered(st)
	if err != nil {
		return err
	}
	o.bind(st, found)
	return o.save(st)
}

// gameAfter returns the Game of a reference once st changed.
func (o *Ops) gameAfter(st *state.State, system, ref string) (GameResult, error) {
	gs, err := o.listGames(st)
	if err != nil {
		return GameResult{}, err
	}
	g, err := findGame(gs, system, ref)
	if err != nil {
		return GameResult{}, err
	}
	return g.res, nil
}

// ConfirmGame confirms the Game of a Save reference, and may name it
// (E03-REQ-32, E03-REQ-33). The binding applies at once on this device: a
// held Save is bound and goes with the next synchronisation. It is then
// sent to the Service; when the Service cannot take it now, it stays
// pending and GamesTick sends it later.
func (o *Ops) ConfirmGame(ctx context.Context, req GameRequest) (GameResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if strings.TrimSpace(req.Ref) == "" {
		return GameResult{}, opErr(CodeInvalidRequest, "give the game to confirm")
	}
	if req.Name != "" && strings.TrimSpace(req.Name) == "" {
		return GameResult{}, opErr(CodeInvalidRequest, "the name of the game is empty")
	}
	name, err := protocol.CleanGameName(req.Name)
	if err != nil {
		return GameResult{}, opErr(CodeInvalidRequest, "invalid name of the game: %v", err)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return GameResult{}, err
	}
	gs, err := o.listGames(st)
	if err != nil {
		return GameResult{}, err
	}
	g, err := findGame(gs, req.System, strings.TrimSpace(req.Ref))
	if err != nil {
		return GameResult{}, err
	}
	gameID := g.id.GameID
	if req.GameID != "" {
		if !g.a.MatchTitle(req.GameID) {
			return GameResult{}, opErr(CodeInvalidRequest, "%q is not an id of a game of %s", req.GameID, g.a.DisplayName)
		}
		gameID = g.a.CanonicalTitle(req.GameID)
	}
	fixed := g.ev.InternalID
	if fixed == "" {
		fixed = g.ev.ROMHash
	}
	if fixed != "" && gameID != fixed {
		return GameResult{}, opErr(CodeGameIdentityFixed, "this save is the game %s, read from its folder or its ROM; it cannot be bound to another game", fixed)
	}
	if gameID == "" {
		return GameResult{}, opErr(CodeInvalidRequest, "give the id of the game with --game-id")
	}
	binding := protocol.GameBinding{System: g.res.System, Ref: g.res.Ref, GameID: gameID, Name: name}
	if err := binding.Validate(); err != nil {
		return GameResult{}, opErr(CodeInvalidRequest, "invalid game: %v", err)
	}

	st.GameBindings = slices.DeleteFunc(st.GameBindings, func(b state.GameBinding) bool {
		return b.System == binding.System && strings.EqualFold(b.Ref, binding.Ref)
	})
	st.GameBindings = append(st.GameBindings, state.GameBinding{
		System: binding.System, Ref: binding.Ref, GameID: binding.GameID, Name: binding.Name, Pending: true,
	})
	unignore(st, binding.System, binding.Ref)
	if err := o.rebind(st); err != nil {
		return GameResult{}, err
	}
	if st.Enrolled() {
		if c, err := o.client(st); err == nil {
			o.sendBinding(ctx, c, st, binding)
			if err := o.save(st); err != nil {
				return GameResult{}, err
			}
		}
	}
	return o.gameAfter(st, binding.System, binding.Ref)
}

// sendBinding sends a pending binding to the Service and applies the answer
// to st (applySent).
func (o *Ops) sendBinding(ctx context.Context, c *service.Client, st *state.State, b protocol.GameBinding) {
	_, err := c.PutGameBinding(ctx, b)
	o.applySent(st, sentOf(b, err))
}

// bindingOutcome is what became of a confirmation sent to the Service.
type bindingOutcome int

const (
	// bindingKept: the Service keeps it; it is no longer pending.
	bindingKept bindingOutcome = iota
	// bindingRefused: the Service refused it for good (400, 409
	// too_many_game_bindings, 413, 422); it is no longer pending, applies on
	// this device only, and the player is told why (Refused).
	bindingRefused
	// bindingRetry: the Service answered without keeping it for now (5xx,
	// 401, 403, 408, 429, another 409...); it stays pending.
	bindingRetry
	// bindingOld: the Service does not know the route (404, 405, 501), as a
	// Service older than this Daemon answers; it stays pending, sent again
	// at the PollEvery rhythm (gamesOld).
	bindingOld
	// bindingUnreachable: no answer; it stays pending and the next
	// confirmations wait for the next try.
	bindingUnreachable
)

// sentBinding is a confirmation sent to the Service, what became of it, and
// the problem code of a refusal.
type sentBinding struct {
	b       protocol.GameBinding
	outcome bindingOutcome
	code    string
}

// sentOf classifies the answer of the Service to a confirmation.
func sentOf(b protocol.GameBinding, err error) sentBinding {
	s := sentBinding{b: b}
	var pe *service.ProblemError
	switch {
	case err == nil:
		s.outcome = bindingKept
	case !errors.As(err, &pe):
		s.outcome = bindingUnreachable
	case pe.Status == 404 || pe.Status == 405 || pe.Status == 501:
		s.outcome = bindingOld
	case pe.Status == 400 || pe.Status == 413 || pe.Status == 422 ||
		pe.Status == 409 && pe.Problem.Code == protocol.CodeTooManyGameBindings:
		s.outcome, s.code = bindingRefused, pe.Problem.Code
		if s.code == "" {
			s.code = "http_" + strconv.Itoa(pe.Status)
		}
	default:
		s.outcome = bindingRetry
	}
	return s
}

// applySent applies to st what the Service answered to a confirmation: kept
// or refused, the binding of its reference is no longer pending, when it is
// still the one that was sent; a refusal is kept in Refused and logged. It
// also records whether the Service is older than the game bindings.
func (o *Ops) applySent(st *state.State, s sentBinding) {
	switch s.outcome {
	case bindingKept:
		o.gamesOld = false
	case bindingOld:
		o.gamesOld = true
		return
	case bindingRefused:
		o.cfg.Logger.Warn("the Service refused a confirmed game: it applies on this device only", "code", s.code, "system", s.b.System, "title_id", s.b.Ref)
	default:
		return
	}
	kept := st.GameBindingOf(s.b.System, s.b.Ref)
	if kept == nil || !kept.Pending || kept.GameID != s.b.GameID || kept.Name != s.b.Name {
		return
	}
	kept.Pending, kept.Refused = false, s.code
}

// refusalOf is the message of a confirmation the Service refused with code.
func refusalOf(code string) *Message {
	if code == protocol.CodeTooManyGameBindings {
		return &Message{Key: MessageConfirmationRefusedLimit}
	}
	return &Message{Key: MessageConfirmationRefused, Args: map[string]string{"code": code}}
}

func unignore(st *state.State, system, ref string) {
	st.IgnoredGames = slices.DeleteFunc(st.IgnoredGames, func(g state.GameRef) bool {
		return g.System == system && strings.EqualFold(g.Ref, ref)
	})
}

// IgnoreGame ignores a Game to confirm on this device (E03-REQ-36): its
// Save is neither sent nor written, its Bindings leave and keep their base.
// Ignoring is never sent to the Service.
func (o *Ops) IgnoreGame(_ context.Context, ref GameRef) (GameResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if strings.TrimSpace(ref.Ref) == "" {
		return GameResult{}, opErr(CodeInvalidRequest, "give the game to ignore")
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return GameResult{}, err
	}
	gs, err := o.listGames(st)
	if err != nil {
		return GameResult{}, err
	}
	g, err := findGame(gs, ref.System, strings.TrimSpace(ref.Ref))
	if err != nil {
		return GameResult{}, err
	}
	switch g.res.Status {
	case GameIgnored:
		return g.res, nil
	case GameToConfirm:
	default:
		return GameResult{}, opErr(CodeGameNotToConfirm, "%s is identified: only a game to confirm can be ignored", g.res.Ref)
	}
	st.IgnoredGames = append(st.IgnoredGames, state.GameRef{System: g.res.System, Ref: g.res.Ref})
	if err := o.rebind(st); err != nil {
		return GameResult{}, err
	}
	return o.gameAfter(st, g.res.System, g.res.Ref)
}

// UnignoreGame undoes IgnoreGame: the Save is bound again, with its base.
// It succeeds when the reference is not ignored, or when its Save is gone,
// and answers the Games of this device.
func (o *Ops) UnignoreGame(_ context.Context, ref GameRef) (GamesResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	r := strings.TrimSpace(ref.Ref)
	if r == "" {
		return GamesResult{}, opErr(CodeInvalidRequest, "give the game to stop ignoring")
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return GamesResult{}, err
	}
	systems := map[string]bool{}
	for _, g := range st.IgnoredGames {
		if strings.EqualFold(g.Ref, r) && (ref.System == "" || g.System == ref.System) {
			systems[g.System] = true
		}
	}
	if len(systems) > 1 {
		return GamesResult{}, opErr(CodeAmbiguousGame, "%q names saves of several systems; give the system with --system", r)
	}
	if len(systems) == 1 {
		for system := range systems {
			unignore(st, system, r)
		}
		if err := o.rebind(st); err != nil {
			return GamesResult{}, err
		}
	}
	gs, err := o.listGames(st)
	if err != nil {
		return GamesResult{}, err
	}
	return gameResults(gs), nil
}

// GamesTick shares the confirmed games with the Service when it is due: at
// the first call of the process or for another Player, then PollEvery
// after the last try on the monotonic clock, or retryEvery while a
// confirmation waits to be sent, unless the Service is older than the game
// bindings (E03-REQ-35, INV-16). It sends the pending confirmations in
// order, then reads the bindings of the Player: they replace the bindings
// that are not pending, which keep the place of their reference, and apply
// without a question. It asks nothing before enrolment; a Service that does
// not answer is not an error. The requests run without o.mu, as the check
// of the catalogue does (beginGamesCheck, endGamesCheck), so that a slow
// Service never delays a prepare of the launcher nor any other operation.
func (o *Ops) GamesTick(ctx context.Context) error {
	req, err := o.beginGamesCheck()
	if err != nil || req == nil {
		return err
	}
	return o.endGamesCheck(req, req.exchange(ctx))
}

// gamesRequest is a check of the confirmed games begun under o.mu: the
// client of the Service, the Player and the device token it speaks for, the
// bindings when it began and the pending confirmations to send.
type gamesRequest struct {
	client        *service.Client
	player, token string
	before        []state.GameBinding
	pending       []protocol.GameBinding
}

// gamesAnswer is what the Service answered to a gamesRequest: one outcome
// per confirmation tried, in order, and the bindings of the Player, nil
// when they were not read.
type gamesAnswer struct {
	sent []sentBinding
	list *protocol.GameBindingsResponse
}

// exchange sends the pending confirmations in order, then reads the
// bindings of the Player, without o.mu. An unreachable Service stops it:
// the rest waits for the next try.
func (r *gamesRequest) exchange(ctx context.Context) gamesAnswer {
	var ans gamesAnswer
	for _, b := range r.pending {
		_, err := r.client.PutGameBinding(ctx, b)
		s := sentOf(b, err)
		ans.sent = append(ans.sent, s)
		if s.outcome == bindingUnreachable {
			return ans
		}
	}
	if resp, err := r.client.GameBindings(ctx); err == nil {
		ans.list = &resp
	}
	return ans
}

// beginGamesCheck, under o.mu, decides whether GamesTick asks the Service:
// when the Device is enrolled and the check is due. It then records the
// moment and the Player of the request and returns it; otherwise req is
// nil.
func (o *Ops) beginGamesCheck() (*gamesRequest, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if !st.Enrolled() {
		return nil, nil
	}
	now := o.cfg.Clock.Now()
	// The rhythm runs per Player: after a move to another Player (adopt),
	// its bindings are read at once.
	if o.gamesChecked && o.gamesPlayer == st.PlayerID {
		every := o.cfg.PollEvery
		pending := slices.ContainsFunc(st.GameBindings, func(b state.GameBinding) bool { return b.Pending })
		if pending && !o.gamesOld && every > retryEvery {
			every = retryEvery
		}
		if now-o.gamesLast < every {
			return nil, nil
		}
	}
	o.gamesChecked, o.gamesLast, o.gamesPlayer = true, now, st.PlayerID
	c, err := o.client(st)
	if err != nil {
		return nil, nil
	}
	req := &gamesRequest{client: c, player: st.PlayerID, token: st.DeviceToken, before: slices.Clone(st.GameBindings)}
	for _, b := range st.GameBindings {
		if b.Pending {
			req.pending = append(req.pending, protocol.GameBinding{System: b.System, Ref: b.Ref, GameID: b.GameID, Name: b.Name})
		}
	}
	return req, nil
}

// endGamesCheck, under o.mu again, reads the state anew (another operation
// may have saved it during the requests) and applies the answer: nothing
// when the Device left the Player of the request meanwhile; else the
// outcome of each confirmation, then the bindings of the Player, unless a
// confirmation changed the bindings during the requests: the list may be
// older than it, and the next GamesTick reads it again.
func (o *Ops) endGamesCheck(req *gamesRequest, ans gamesAnswer) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	if !st.Enrolled() || st.PlayerID != req.player || st.DeviceToken != req.token {
		// What the Service answered belongs to the former account.
		return nil
	}
	before := slices.Clone(st.GameBindings)
	changed := !slices.Equal(before, req.before)
	for _, s := range ans.sent {
		o.applySent(st, s)
		if s.outcome != bindingKept {
			continue
		}
		// A confirmation of the same reference, kept meanwhile by
		// ConfirmGame, may have reached the Service before this one: it is
		// sent again, so that the last choice of the player wins.
		if kept := st.GameBindingOf(s.b.System, s.b.Ref); kept != nil && !kept.Pending && kept.Refused == "" &&
			(kept.GameID != s.b.GameID || kept.Name != s.b.Name) {
			kept.Pending = true
		}
	}
	if ans.list == nil {
		return o.saveIfChanged(st, before)
	}
	if changed {
		o.gamesChecked = false
		return o.saveIfChanged(st, before)
	}
	merged := mergeBindings(st.GameBindings, ans.list.Bindings)
	if sameBindings(merged, st.GameBindings) {
		return o.saveIfChanged(st, before)
	}
	st.GameBindings = merged
	return o.rebind(st)
}

func (o *Ops) saveIfChanged(st *state.State, before []state.GameBinding) error {
	if slices.Equal(before, st.GameBindings) {
		return nil
	}
	return o.save(st)
}

// mergeBindings returns the bindings of the Service, where a pending local
// binding keeps the place of its reference, plus the local bindings the
// Service does not have, sorted by system then reference: a confirmation
// the Service refused stays on this device, since the Service has no way to
// remove a binding. A binding of the Service that breaks the rules is left
// out.
func mergeBindings(local []state.GameBinding, remote []protocol.GameBindingRecord) []state.GameBinding {
	pending := map[identity.Ref]state.GameBinding{}
	kept := map[identity.Ref]state.GameBinding{}
	for _, b := range local {
		k := identity.Ref{System: b.System, Ref: strings.ToUpper(b.Ref)}
		if b.Pending {
			pending[k] = b
		} else {
			kept[k] = b
		}
	}
	out := []state.GameBinding{}
	used := map[identity.Ref]bool{}
	for _, r := range remote {
		if r.Validate() != nil {
			continue
		}
		k := identity.Ref{System: r.System, Ref: strings.ToUpper(r.Ref)}
		if used[k] {
			continue
		}
		used[k] = true
		if p, ok := pending[k]; ok {
			out = append(out, p)
			continue
		}
		out = append(out, state.GameBinding{System: r.System, Ref: r.Ref, GameID: r.GameID, Name: r.Name})
	}
	for k, p := range pending {
		if !used[k] {
			out = append(out, p)
		}
	}
	for k, b := range kept {
		if _, ok := pending[k]; !ok && !used[k] {
			out = append(out, b)
		}
	}
	sortBindingsOfGames(out)
	return out
}

func sortBindingsOfGames(bs []state.GameBinding) {
	slices.SortFunc(bs, func(a, b state.GameBinding) int {
		if c := strings.Compare(a.System, b.System); c != 0 {
			return c
		}
		return strings.Compare(a.Ref, b.Ref)
	})
}

// sameBindings compares two sets of bindings, whatever their order.
func sameBindings(a, b []state.GameBinding) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	sortBindingsOfGames(a)
	sortBindingsOfGames(b)
	return slices.Equal(a, b)
}
