package daemon

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/identity"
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
	// NameSource is catalog or player, empty without a name.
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
}

func (x identified) withheld() bool {
	return x.ignored || x.id.Held || x.collision || x.coreUnknown
}

// evidence is what this device knows of the Game of a Save: for Switch,
// its TitleID read from the path is the internal id; for RetroArch, the
// hash of its ROM (story 3.5), or only its reference, read from its name,
// when its ROM is not found; any other key family only proposes its
// reference.
func (o *Ops) evidence(a *adapters.Adapter, s detect.Save) identity.Evidence {
	ev := identity.Evidence{Ref: identity.Ref{System: a.System, Ref: s.TitleID}, KeyFamily: a.KeyFamily}
	switch {
	case a.KeyFamily == adapters.KeyFamilySwitchTitleID:
		ev.InternalID = s.TitleID
	case a.KeyFamily == adapters.KeyFamilyROMHash && s.ROMHash != "":
		ev.ROMHash = s.ROMHash
	default:
		ev.Proposed = s.TitleID
	}
	if o.proposeOnly != nil && o.proposeOnly(a.ID, s.TitleID) {
		ev.InternalID, ev.ROMHash, ev.Proposed = "", "", s.TitleID
	}
	return ev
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
// marked in collision: it stays held.
func (o *Ops) identities(st *state.State, emu detect.Emulator) []identified {
	a := emu.Adapter
	out := make([]identified, 0, len(emu.Saves))
	type slot struct{ profile, game string }
	taken := map[slot]bool{}
	for _, s := range emu.Saves {
		ev := o.evidence(a, s)
		x := identified{a: a, s: s, ev: ev, id: identity.Resolve(ev, o.cat, confirmedOf(st, ev.Ref))}
		x.ignored = st.Ignored(a.System, s.TitleID)
		x.coreUnknown = a.UnknownCores()
		if x.id.GameID == s.TitleID && !x.withheld() {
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
// key. Parents and profiles do not change. It returns a new Result and
// leaves found as it was.
func (o *Ops) identify(st *state.State, found detect.Result) detect.Result {
	out := detect.Result{Emulators: make([]detect.Emulator, len(found.Emulators))}
	// held: the keys whose queued Versions must not leave (flush); active:
	// the keys a bound Save uses now, which stay sendable.
	held, active := map[bindingKey]bool{}, map[bindingKey]bool{}
	for i, emu := range found.Emulators {
		saves := make([]detect.Save, 0, len(emu.Saves))
		for _, x := range o.identities(st, emu) {
			s := x.s
			own := bindingKey{emu.Adapter.ID, s.ProfileID, s.TitleID}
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
	o.held = held
	return out
}

// queueHeld reports whether a queued Version waits without being sent: its
// Save is ignored on this device, or held, or bound to another Game since it
// was queued (INV-1). It stays in the queue (INV-3).
func (o *Ops) queueHeld(st *state.State, e state.QueueEntry) bool {
	return st.Ignored(e.Key.System, e.TitleID) || o.held[bindingKey{e.Adapter, e.ProfileID, e.TitleID}]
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
// a held one waits without a retry (INV-1).
func (o *Ops) sendableQueue(st *state.State) bool {
	return slices.ContainsFunc(st.Queue, func(e state.QueueEntry) bool { return !o.queueHeld(st, e) })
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
		Name: id.Name, NameSource: id.NameSource, Held: id.Held || x.collision || x.coreUnknown,
		Adapters: []string{a.ID},
	}
	if b := st.GameBindingOf(a.System, r.Ref); b != nil {
		r.ConfirmationPending = b.Pending
	}
	switch {
	case x.ignored:
		r.Status = GameIgnored
	case id.ToConfirm || x.collision || x.coreUnknown:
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
	case r.Name == "" && r.Status == GameToConfirm:
		title := id.GameID
		if title == "" {
			title = r.Ref
		}
		r.Message = &Message{Key: MessageUnknownTitle, Args: map[string]string{"titleid": title}}
	}
	return game{res: r, a: a, ev: x.ev, id: id}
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

// sendBinding sends a pending binding to the Service and reports whether
// the Service answered: kept, it is no longer pending; refused (a 4xx other
// than 401, 408 and 429), it is no longer pending either, stays on this
// device and the refusal is logged; an unreachable Service, a 5xx, a 401, a
// 408 or a 429 leaves it pending.
func (o *Ops) sendBinding(ctx context.Context, c *service.Client, st *state.State, b protocol.GameBinding) bool {
	_, err := c.PutGameBinding(ctx, b)
	var pe *service.ProblemError
	switch {
	case err == nil:
	case !errors.As(err, &pe):
		return false
	case pe.Status >= 500 || pe.Status == 401 || pe.Status == 408 || pe.Status == 429:
		return true
	default:
		o.cfg.Logger.Warn("the Service refused a confirmed game", "code", pe.Problem.Code, "system", b.System, "title_id", b.Ref)
	}
	if kept := st.GameBindingOf(b.System, b.Ref); kept != nil && kept.GameID == b.GameID && kept.Name == b.Name {
		kept.Pending = false
	}
	return true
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
// the first call of the process, then PollEvery after the last try on the
// monotonic clock, or retryEvery while a confirmation waits to be sent
// (E03-REQ-35, INV-16). It sends the pending confirmations in order, then
// reads the bindings of the Player: they replace the bindings that are not
// pending, which keep the place of their reference, and apply without a
// question. It asks nothing before enrolment; a Service that does not
// answer is not an error.
func (o *Ops) GamesTick(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	if !st.Enrolled() {
		return nil
	}
	now := o.cfg.Clock.Now()
	if o.gamesChecked {
		every := o.cfg.PollEvery
		if slices.ContainsFunc(st.GameBindings, func(b state.GameBinding) bool { return b.Pending }) && every > retryEvery {
			every = retryEvery
		}
		if now-o.gamesLast < every {
			return nil
		}
	}
	o.gamesChecked, o.gamesLast = true, now
	c, err := o.client(st)
	if err != nil {
		return nil
	}
	before := slices.Clone(st.GameBindings)
	for _, b := range before {
		if !b.Pending {
			continue
		}
		if !o.sendBinding(ctx, c, st, protocol.GameBinding{System: b.System, Ref: b.Ref, GameID: b.GameID, Name: b.Name}) {
			// Unreachable: the rest waits for the next try.
			return o.saveIfChanged(st, before)
		}
	}
	resp, err := c.GameBindings(ctx)
	if err != nil {
		return o.saveIfChanged(st, before)
	}
	merged := mergeBindings(st.GameBindings, resp.Bindings)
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
