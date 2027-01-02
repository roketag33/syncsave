package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// The covers of the games (E04, asked by the user on 2027-01-01): downloaded
// with the agreement of the player, from the device straight to the sites that
// allow it. Package covers asks for them and keeps them.

// CoversExecutor serves the covers. It stands apart from Executor, as
// ShelfExecutor: an executor without it answers 404 not_found.
type CoversExecutor interface {
	Covers(ctx context.Context) (CoversResult, error)
	// SetCovers keeps the answer of the player, or what the shelf shows.
	SetCovers(ctx context.Context, req CoversRequest) (CoversResult, error)
	// RemoveCover removes the downloaded cover of a game, for good.
	RemoveCover(ctx context.Context, req CoverRef) (LibraryResult, error)
}

// CoversResult is the answer of GET and POST /v1/covers.
type CoversResult struct {
	// Available: a source is in the signed catalogue in use.
	Available bool `json:"available"`
	// Allowed: the player agreed; Answered: they said yes or no once.
	Allowed  bool `json:"allowed"`
	Answered bool `json:"answered"`
	// Shown: the shelf shows covers, and not the cartridges.
	Shown   bool          `json:"shown"`
	Sources []CoverSource `json:"sources"`
}

// CoverSource is a site covers come from; URL is its home page.
type CoverSource struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// CoversRequest is the body of POST /v1/covers; an absent field stays.
type CoversRequest struct {
	Allowed *bool `json:"allowed,omitempty"`
	Shown   *bool `json:"shown,omitempty"`
	// Language is the one of the screen, two letters.
	Language string `json:"language,omitempty"`
}

// CoverRef names a game of the library.
type CoverRef struct {
	Adapter string `json:"adapter"`
	TitleID string `json:"title_id"`
}

// coversDir holds the downloaded covers, in the folder of the state.
const coversDir = "covers"

// wantedCover is a game of this device that has no cover of the player.
type wantedCover struct {
	ref  covers.Ref
	emu  detect.Emulator
	save detect.Save
	file detect.GameFile
}

// stamp changes with what the cover is looked for with.
func (w wantedCover) stamp() string { return w.file.File + "\x00" + w.save.Dir }

var _ CoversExecutor = (*Ops)(nil)

// coverSources are the sources the catalogue in use allows, on a device that has
// a shelf. It does not wait for a synchronisation.
func (o *Ops) coverSources() []covers.Source {
	cat := o.catView.Load()
	if cat == nil || o.driven() && o.cfg.Playing == nil || o.updateKind() == releasesign.KindMuOS {
		return nil
	}
	return covers.Sources(cat.CoverSources)
}

// Covers tells what the player chose, and the sources.
func (o *Ops) Covers(_ context.Context) (CoversResult, error) {
	s, src := o.covers.Settings(), o.coverSources()
	res := CoversResult{Available: len(src) > 0, Allowed: s.Allowed, Answered: s.Answered, Shown: s.Shown, Sources: []CoverSource{}}
	for _, one := range src {
		res.Sources = append(res.Sources, CoverSource{Name: one.Name, URL: one.Home})
	}
	return res, nil
}

// SetCovers keeps a choice of the player. A no stops the requests in progress
// and deletes the covers downloaded, without waiting for a synchronisation.
func (o *Ops) SetCovers(ctx context.Context, req CoversRequest) (CoversResult, error) {
	if err := o.covers.Set(req.Allowed, req.Shown, req.Language); err != nil {
		return CoversResult{}, errors.New("the choice about the covers could not be kept")
	}
	return o.Covers(ctx)
}

// RemoveCover removes the downloaded cover of a game; it does not come back.
func (o *Ops) RemoveCover(ctx context.Context, req CoverRef) (LibraryResult, error) {
	removed, err := false, error(nil)
	if a, ok := o.catView.Load().Lookup(req.Adapter); ok {
		removed, err = o.covers.Remove(covers.Ref{System: a.System, Title: req.TitleID})
	}
	if err != nil {
		return LibraryResult{}, errors.New("the cover could not be removed")
	}
	if !removed {
		return LibraryResult{}, opErr(CodeUnknownImage, "this game has no downloaded cover")
	}
	return o.Library(ctx)
}

// CoversTick looks for the cover of one game at most, when the player agreed,
// the shelf shows covers, the signed catalogue was asked for by this process and
// allows a source, and no game runs. The games that no source can name for sure
// are passed over. The requests leave without mu held, and never through the
// client of the Service. It reports whether one left.
func (o *Ops) CoversTick(ctx context.Context) bool {
	for range coversPass {
		if s := o.covers.Settings(); !s.Allowed || !s.Shown || ctx.Err() != nil {
			return false
		}
		w, code, ok := o.nextCover()
		// A reading given up tells no code: the game is looked for another time.
		if !ok || ctx.Err() != nil {
			return false
		}
		if o.fetchCover(ctx, w, code) {
			return true
		}
	}
	return false
}

// coversPass bounds the games passed over in one tick.
const coversPass = 100

// fetchCover looks for one cover; it reports whether a request left.
func (o *Ops) fetchCover(ctx context.Context, w wantedCover, code string) bool {
	g := covers.Game{System: w.ref.System, File: filepath.Base(w.file.File)}
	if w.file.File == "" {
		g.File = ""
	}
	if covers.ValidCode(g.System, code) {
		g.Code = code
	}
	src := o.coverSources()
	return o.covers.Fetch(ctx, w.ref, w.stamp(), g, src, func() bool {
		return !o.mayPlayNow() && slices.EqualFunc(src, o.coverSources(), func(a, b covers.Source) bool { return a.ID == b.ID })
	})
}

// mayPlay reports, with mu held, whether a game may run now; mayPlayNow takes mu.
func (o *Ops) mayPlay() bool {
	if o.driven() {
		return o.cfg.Playing == nil || o.cfg.Playing()
	}
	return o.gameRunning()
}

func (o *Ops) mayPlayNow() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.mayPlay()
}

// nextCover is the next game whose cover is to be looked for, with its code.
func (o *Ops) nextCover() (w wantedCover, code string, ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	src := o.coverSources()
	if len(src) == 0 || !o.catChecked || len(o.shelf.wanted) == 0 {
		return w, "", false
	}
	i := slices.IndexFunc(o.shelf.wanted, func(w wantedCover) bool { return o.covers.Wants(w.ref, src, w.stamp()) })
	if i < 0 || o.mayPlay() {
		return w, "", false
	}
	w = o.shelf.wanted[i]
	return w, detect.CoverCode(w.emu, w.save, w.file, detect.Env{FS: o.cfg.FS}), true
}

// coverComing reports whether the cover of a game is still to come: the player
// agreed, a source may be asked now, and it did not say yet that it has none.
// Called with mu held.
func (o *Ops) coverComing(r covers.Ref) bool {
	src := o.coverSources()
	// A device whose folders are reached through a driver asks for the catalogue
	// with the first cover.
	if len(src) == 0 || !o.catChecked && !o.driven() {
		return false
	}
	i := slices.IndexFunc(o.shelf.wanted, func(w wantedCover) bool { return w.ref == r })
	return i >= 0 && o.covers.Wants(r, src, o.shelf.wanted[i].stamp())
}

// wantCovers keeps the games of this device without a cover of the player, none
// before all of those were looked for (whole), and drops the downloaded covers of the others. Called with mu held.
func (o *Ops) wantCovers(st *state.State, found detect.Result, whole bool, own func(covers.Ref) bool) {
	o.shelf.wanted = nil
	seen := map[covers.Ref]int{}
	for _, emu := range found.Emulators {
		for _, sv := range emu.Saves {
			r := covers.Ref{System: emu.Adapter.System, Title: sv.TitleID}
			if !whole || emu.Adapter.KeyFamily == adapters.KeyFamilyMemoryCard || own(r) {
				continue // a card is no game
			}
			w := wantedCover{r, emu, sv, o.shelf.games[gameOf{emu.Adapter.ID, sv.TitleID}]}
			if i, twice := seen[r]; !twice {
				seen[r] = len(o.shelf.wanted)
				o.shelf.wanted = append(o.shelf.wanted, w)
			} else if o.shelf.wanted[i].file.File == "" {
				o.shelf.wanted[i] = w // the emulator that knows the file tells more
			}
		}
	}
	if err := o.covers.Keep(func(r covers.Ref) bool { return !own(r) && o.follows(st, r.System, r.Title) }); err != nil {
		o.cfg.Logger.Warn("the covers of the games could not be tidied")
	}
}

// follows reports whether this device follows a game.
func (o *Ops) follows(st *state.State, system, title string) bool {
	return slices.ContainsFunc(st.Bindings, func(b state.Binding) bool {
		a, ok := o.cat.Lookup(b.Adapter)
		return ok && a.System == system && b.TitleID == title
	})
}
