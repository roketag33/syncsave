package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Problems of the folders of the games: keys of the message catalogue.
const (
	ProblemFolder     = "android.error.folder"
	ProblemWrongGames = "android.wrong.games"
	ProblemStopped    = "android.scan.stopped"
)

// Texts of an emulator, by its id: how to choose its folder, what a wrong one
// lacks, and what to do when it holds no save. An emulator that a received
// catalogue adds takes those of guideOther.
const (
	guidePrefix = "android.guide."
	wrongPrefix = "android.wrong."
	emptyPrefix = "android.empty."
	guideOther  = "other"
)

var guided = map[string]bool{"melonds": true, "retroarch": true, "eden": true}

func textOf(prefix, app string) string {
	if !guided[app] {
		app = guideOther
	}
	return prefix + app
}

// Emulator statuses of a Game, as the application shows them.
const (
	gameKnown   = "known"
	gameConfirm = "confirm"
	gameBlocked = "blocked"
	gameIgnored = "ignored"
)

// appView is an emulator of the catalogue, as JSON for the application.
type appView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Guide  string `json:"guide"`
	Empty  string `json:"empty"`
	Starts []struct {
		Storage    string `json:"storage"`
		Authority  string `json:"authority"`
		Root       string `json:"root"`
		Permission string `json:"permission"`
	} `json:"starts"`
	Packages []string `json:"packages"`
	// LeftScreens and GameScreens are its activities (adapters.AndroidApp).
	LeftScreens []string `json:"left_screens"`
	GameScreens []string `json:"game_screens"`
	// Systems are the systems it plays, whose names the folders of the games
	// often take.
	Systems []string `json:"systems"`
	// NamedByGame: its games are recognised by the hash of their ROM.
	NamedByGame bool `json:"named_by_game"`
}

// Emulators lists the emulators of the catalogue for Android, in its order,
// as a JSON array (E10-REQ-19, E10-REQ-20).
func (a *App) Emulators() (string, error) {
	out := []appView{}
	for _, app := range a.ops.AndroidApps() {
		v := appView{ID: app.ID, Name: app.Name, Packages: app.Packages,
			LeftScreens: append([]string{}, app.LeftScreens...), GameScreens: append([]string{}, app.GameScreens...),
			Guide: textOf(guidePrefix, app.ID), Empty: textOf(emptyPrefix, app.ID)}
		for _, s := range app.Starts {
			v.Starts = append(v.Starts, struct {
				Storage    string `json:"storage"`
				Authority  string `json:"authority"`
				Root       string `json:"root"`
				Permission string `json:"permission"`
			}{s.Storage, s.Authority, s.Root, s.Permission})
		}
		for _, id := range app.Adapters {
			if ad, ok := a.ops.Adapter(id); ok && !slices.Contains(v.Systems, ad.System) {
				v.Systems = append(v.Systems, ad.System)
			}
		}
		if ad, ok := a.ops.Adapter(app.Adapters[0]); ok {
			v.NamedByGame = ad.KeyFamily == adapters.KeyFamilyROMHash
		}
		out = append(out, v)
	}
	raw, err := json.Marshal(out)
	return string(raw), err
}

func (a *App) emulator(id string) (adapters.AndroidApp, bool) {
	for _, app := range a.ops.AndroidApps() {
		if app.ID == id {
			return app, true
		}
	}
	return adapters.AndroidApp{}, false
}

// Mount gives the Core a folder authorised before, at the start of the
// application; nil when Android no longer gives it. It reads nothing.
func (a *App) Mount(app, role string, d Documents) { a.folders.mount(app, role, d) }

// work returns the context of an operation on the folders: it reads as long
// as it needs, until Interrupt.
func (a *App) work() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	a.folders.begin(ctx)
	a.roms.read.Store(0)
	return ctx, func() {
		cancel()
		a.roms.save()
	}
}

// Choose links the folder the player just authorised for an emulator, when
// it holds what is expected there (E10-REQ-24, E10-REQ-25); else the folder
// linked before stays. It returns the message key of the refusal, "" when
// linked. It lists folders, and opens no file.
func (a *App) Choose(app, role string, d Documents) string {
	ctx, done := a.work()
	defer done()
	e, ok := a.emulator(app)
	if !ok || d == nil {
		return ProblemGeneric
	}
	old := a.folders.mount(app, role, d)
	at := mountOf(app, role)
	var err error
	if role == RoleGames {
		if err = detect.HoldsROMs(a.folders, a.extensions(e), at); err == nil {
			err = a.ops.LinkContent(ctx, e.Adapters, []string{at})
		}
	} else {
		var root string
		if root, err = a.locate(e, at); err == nil {
			err = a.ops.LinkFolders(ctx, e.Adapters, root, !sameFolder(old, d))
		}
	}
	if err == nil {
		return ""
	}
	a.folders.mount(app, role, old)
	switch {
	case ctx.Err() != nil:
		return ProblemStopped
	case errors.Is(err, detect.ErrNoLayout) && role == RoleGames:
		return ProblemWrongGames
	case errors.Is(err, detect.ErrNoLayout):
		return textOf(wrongPrefix, app)
	}
	return ProblemFolder
}

// locate finds the root of an emulator in the folder at: the one of the first
// of its Adapters whose layout is there. PPSSPP keeps its saves under the folder
// PSP of the one it was given, or in that one itself when it has this name.
func (a *App) locate(e adapters.AndroidApp, at string) (string, error) {
	err := error(detect.ErrNoLayout)
	tried := map[string]bool{}
	for _, id := range e.Adapters {
		ad, ok := a.ops.Adapter(id)
		if !ok {
			continue
		}
		first, _, _ := strings.Cut(ad.SaveLayout, "/")
		if tried[first] {
			continue
		}
		tried[first] = true
		var root string
		if root, err = detect.Locate(a.folders, ad, at); !errors.Is(err, detect.ErrNoLayout) {
			return root, err
		}
	}
	return "", err
}

// sameFolder reports whether two accesses lead to one folder; false when
// unknown.
func sameFolder(a, b Documents) bool {
	if a == nil || b == nil {
		return false
	}
	x, errX := a.Identify("/")
	y, errY := b.Identify("/")
	return errX == nil && errY == nil && x == y
}

func (a *App) extensions(e adapters.AndroidApp) []string {
	var out []string
	for _, id := range e.Adapters {
		if ad, ok := a.ops.Adapter(id); ok {
			out = append(out, ad.ROMExtensions...)
		}
	}
	return out
}

// linkedView is what the folders of an emulator hold, as JSON.
type linkedView struct {
	ID string `json:"id"`
	// Unread: the access is lost, or the folder is gone (E10-REQ-31).
	Unread bool `json:"unread"`
	// GamesFolder: the player authorised the folder of the games apart;
	// NeedsGames: a game would be recognised with it (E10-REQ-27).
	GamesFolder bool `json:"games_folder"`
	NeedsGames  bool `json:"needs_games"`
	// Profiles, more than one only while the player must choose
	// (E10-REQ-29).
	Profiles []profileView `json:"profiles"`
	Games    []gameView    `json:"games"`
}

type profileView struct {
	Adapter string `json:"adapter"`
	ID      string `json:"id"`
	Saves   int    `json:"saves"`
}

type gameView struct {
	Adapter string `json:"adapter"`
	System  string `json:"system"`
	Ref     string `json:"ref"`
	// Name is the one of the catalogue or of the player, else the name of
	// the save file; "" when only an id is known.
	Name   string `json:"name"`
	Status string `json:"status"`
	// Message and Args explain a blocked game.
	Message string            `json:"message,omitempty"`
	Args    map[string]string `json:"args,omitempty"`
	// State is one of the seven states, "" before the first synchronisation;
	// Label names it and Why explains it, as message keys (E10-REQ-45).
	State string `json:"state,omitempty"`
	Label string `json:"label,omitempty"`
	Why   string `json:"why,omitempty"`
	// Pending: a received Version waits for the emulator to be closed.
	// Arrived: this synchronisation wrote one.
	Pending bool `json:"pending,omitempty"`
	Arrived bool `json:"arrived,omitempty"`
	// Title names the game for its playthroughs, "" while it is held; they are
	// more than one only once the player started another (AD-25).
	Title        string                      `json:"title,omitempty"`
	Playthroughs []daemon.LibraryPlaythrough `json:"playthroughs,omitempty"`
	// Holds is the id of the playthrough that the folder of this emulator holds
	// now, "" when it is none of Playthroughs: one of another player.
	Holds string `json:"holds,omitempty"`
	// Opens: the emulator can be told to open this game (Opening).
	Opens bool `json:"opens,omitempty"`
	// Key is the key of the Save, "" while it is held; Paths are its files
	// in the authorised folders.
	Key   string   `json:"key,omitempty"`
	Paths []string `json:"paths"`
}

// Scanned is the result of Scan.
type Scanned struct {
	// Linked is a JSON array of the emulators linked.
	Linked  string
	Problem string
}

// Scan reads the folders of the emulators linked and binds their saves to the
// Saves of the account (E10-REQ-26). It writes nothing in them, and sends
// nothing. Interrupt gives it up: nothing is then changed.
func (a *App) Scan() *Scanned {
	ctx, done := a.work()
	defer done()
	linked, problem := a.linked(ctx, daemon.SyncResult{})
	return &Scanned{Linked: linked, Problem: problem}
}

// linked is views as JSON.
func (a *App) linked(ctx context.Context, res daemon.SyncResult) (string, string) {
	views, problem := a.views(ctx, res)
	if problem != "" {
		return "", problem
	}
	raw, err := json.Marshal(views)
	if err != nil {
		return "", ProblemGeneric
	}
	return string(raw), ""
}

// views describes the emulators linked, after a synchronisation that gave res;
// or it returns the message key of the failure.
func (a *App) views(ctx context.Context, res daemon.SyncResult) ([]linkedView, string) {
	found, err := a.ops.ScanFolders(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ProblemStopped
		}
		return nil, ProblemGeneric
	}
	byID := map[string]daemon.FolderEmulator{}
	for _, f := range found {
		byID[f.Adapter] = f
	}
	played, profile := map[string][]daemon.LibraryPlaythrough{}, ""
	if lib, err := a.ops.Library(ctx); err == nil {
		profile = lib.Profile
		for _, g := range lib.Games {
			// A memory card of several games starts no playthrough.
			if !g.Shared {
				played[g.System+"/"+g.TitleID+"/"+g.FormatFamily] = g.Playthroughs
			}
		}
	}
	out, openings := []linkedView{}, map[string]Opening{}
	for _, app := range a.ops.AndroidApps() {
		v := linkedView{ID: app.ID, Profiles: []profileView{}, Games: []gameView{}}
		linked := false
		for _, id := range app.Adapters {
			f, ok := byID[id]
			if !ok {
				continue
			}
			linked = true
			v.Unread = v.Unread || f.Unread
			v.GamesFolder = v.GamesFolder || len(f.Content) > 0
			if f.Profile == "" && len(f.Profiles) > 1 {
				for _, p := range f.Profiles {
					v.Profiles = append(v.Profiles, profileView{Adapter: id, ID: p.ID, Saves: p.Saves})
				}
			}
			for _, g := range f.Games {
				gv := viewOf(id, g)
				if gv.Status == gameKnown && g.State != "" {
					gv.State, gv.Pending = g.State, g.Pending
					gv.Label, gv.Why = stateTexts(app.ID, g.State, g.Cause, g.Pending)
				}
				gv.Arrived = slices.ContainsFunc(res.Items, func(it daemon.SyncItem) bool {
					return it.Written && it.Adapter == id && g.Key != nil && it.Key.TitleID == g.Key.TitleID
				})
				if gv.Status == gameKnown && g.Key != nil {
					if gv.Playthroughs = played[g.Key.System+"/"+g.Key.TitleID+"/"+g.Key.FormatFamily]; gv.Playthroughs != nil {
						gv.Title = g.Key.TitleID
					}
				}
				ad, _ := a.ops.Adapter(id)
				if ad != nil && gv.Title != "" {
					for _, p := range gv.Playthroughs {
						if protocol.PlaythroughSlot(ad.Slot, profile, p.ID) == g.Key.Slot {
							gv.Holds = p.ID
						}
					}
				}
				if o, ok := openingOf(app.ID, g); ok && gv.Title != "" {
					gv.Opens, openings[openingKey(app.ID, id, gv.Title)] = true, o
				}
				if gv.Status == gameConfirm && ad != nil && ad.KeyFamily == adapters.KeyFamilyROMHash {
					v.NeedsGames = true
				}
				v.Games = append(v.Games, gv)
			}
		}
		if linked {
			out = append(out, v)
		}
	}
	a.mu.Lock()
	a.openings = openings
	a.mu.Unlock()
	return out, ""
}

func viewOf(adapter string, g daemon.FolderGame) gameView {
	v := gameView{Adapter: adapter, System: g.System, Ref: g.Ref, Name: g.Name, Paths: g.Paths}
	if v.Name == "" {
		v.Name = strings.Join(g.Files, ", ")
	}
	switch {
	case g.Status == daemon.GameIgnored:
		v.Status = gameIgnored
	case !g.Held:
		v.Status = gameKnown
		if g.Key != nil {
			v.Key = keyText(*g.Key)
		}
	case g.Nameless:
		v.Status = gameConfirm
	default:
		v.Status = gameBlocked
		if g.Message != nil {
			v.Message, v.Args = g.Message.Key, maps.Clone(g.Message.Args)
			if _, ok := v.Args["ref"]; ok && v.Name != "" {
				v.Args["ref"] = v.Name
			}
		}
	}
	return v
}

// keyText writes the key of a Save on one line.
func keyText(k protocol.SaveKey) string {
	return strings.Join([]string{k.System, k.TitleID, k.FormatFamily, k.Slot}, "/")
}

// ReadGames is the number of games read by the Scan in progress. It may be
// called meanwhile.
func (a *App) ReadGames() int { return int(a.roms.read.Load()) }

// ChooseProfile keeps the profile of the player (E10-REQ-29). It returns a
// message key, "" when done.
func (a *App) ChooseProfile(adapter, profile string) string {
	ctx, done := a.work()
	defer done()
	_, err := a.ops.SetProfile(ctx, adapter, profile)
	return problem(err)
}

// Confirm keeps a game under the name of its save file, when its ROM is not
// found (E10-REQ-28).
func (a *App) Confirm(system, ref string) string {
	return a.onGame(func(ctx context.Context) error {
		_, err := a.ops.ConfirmGame(ctx, daemon.GameRequest{System: system, Ref: ref})
		return err
	})
}

// Ignore leaves a game to confirm out of the synchronisation on this device;
// Unignore takes it back.
func (a *App) Ignore(system, ref string) string {
	return a.onGame(func(ctx context.Context) error {
		_, err := a.ops.IgnoreGame(ctx, daemon.GameRef{System: system, Ref: ref})
		return err
	})
}

// Unignore undoes Ignore.
func (a *App) Unignore(system, ref string) string {
	return a.onGame(func(ctx context.Context) error {
		_, err := a.ops.UnignoreGame(ctx, daemon.GameRef{System: system, Ref: ref})
		return err
	})
}

// onGame runs a choice about a game: it reads the folders as long as needed,
// and calls the Service within callLimit.
func (a *App) onGame(do func(context.Context) error) string {
	work, done := a.work()
	defer done()
	ctx, cancel := context.WithTimeout(work, callLimit)
	defer cancel()
	return problem(do(ctx))
}
