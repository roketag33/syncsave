package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// The shelf (AD-26, AD-27): the pictures of the games, read on this console in
// the folders the player authorised, and the covers a site gives with their
// agreement. None of it goes with a synchronisation: what comes here runs while
// nothing else does, and only while SyncSave is on the screen.

// picturesSpan bounds one reading of pictures: the shelf shows them as they
// come, and the player never waits for the end.
const picturesSpan = 400 * time.Millisecond

// Turn names the moment: Interrupt and Shown(false) end what began under an
// earlier one, and keep it from beginning.
func (a *App) Turn() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.turn
}

// Shown tells whether SyncSave is what the player looks at. Otherwise a game may
// be played: no picture is read, and no cover is asked for.
func (a *App) Shown(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.shown.Store(on); !on {
		a.endIdle()
	}
}

// endIdle ends the work of the shelf. a.mu is held.
func (a *App) endIdle() {
	a.turn++
	if a.idle != nil {
		a.idle()
		a.idle = nil
	}
}

// aside returns the context of some work of the shelf; nil when its turn went by.
func (a *App) aside(turn int64) (context.Context, context.CancelFunc) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if turn != a.turn || !a.shown.Load() {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.idle = cancel
	return ctx, cancel
}

// ReadPictures reads some pictures of the games of the last Scan or
// synchronisation, and reports whether others are still to be read.
func (a *App) ReadPictures(turn int64) bool {
	ctx, done := a.aside(turn)
	if ctx == nil {
		return false
	}
	defer done()
	a.folders.resume(ctx)
	more, err := a.ops.ReadPictures(ctx, picturesSpan)
	return more && err == nil
}

// imageView names the pictures of a game, "" for none.
type imageView struct {
	System string `json:"system"`
	Title  string `json:"title"`
	Cover  string `json:"cover,omitempty"`
	Icon   string `json:"icon,omitempty"`
	// Source is the site a downloaded cover came from.
	Source string `json:"source,omitempty"`
	// Coming: no cover yet, and one is still to be looked for.
	Coming bool `json:"coming,omitempty"`
}

// Images is the JSON array of the pictures kept, by game, and of the covers
// still to come.
func (a *App) Images() string {
	out := []imageView{}
	if lib, err := a.ops.Library(context.Background()); err == nil {
		for _, g := range lib.Games {
			if g.CoverID != "" || g.IconID != "" || g.CoverComing {
				out = append(out, imageView{System: g.System, Title: g.TitleID, Cover: g.CoverID, Icon: g.IconID, Source: g.CoverSource, Coming: g.CoverComing})
			}
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// Image is a picture of Images, a PNG. It may be called during an operation.
func (a *App) Image(id string) ([]byte, error) {
	img, err := a.ops.GameImage(context.Background(), id)
	return img.PNG, err
}

// Covers is what the player chose about the covers to download.
type Covers struct {
	// Available: a site may be asked; Source is its name, and URL its page.
	Available   bool
	Source, URL string
	// Allowed: the player agreed; Answered: they said yes or no once.
	Allowed, Answered bool
}

func coversOf(res daemon.CoversResult, err error) (*Covers, error) {
	if err != nil {
		return nil, err
	}
	out := &Covers{Available: res.Available, Allowed: res.Allowed, Answered: res.Answered}
	for _, s := range res.Sources {
		if out.Source != "" {
			out.Source += ", "
		}
		out.Source += s.Name
		out.URL = s.URL
	}
	return out, nil
}

// Covers reads that choice. It may be called during an operation.
func (a *App) Covers() (*Covers, error) { return coversOf(a.ops.Covers(context.Background())) }

// AllowCovers keeps the answer of the player. A no deletes the covers
// downloaded, and never those of the player.
func (a *App) AllowCovers(yes bool, language string) (*Covers, error) {
	return coversOf(a.ops.SetCovers(context.Background(), daemon.CoversRequest{Allowed: &yes, Language: language}))
}

// ShowCovers tells whether the shelf shows covers: with cartridges, none is
// asked for.
func (a *App) ShowCovers(on bool, language string) (*Covers, error) {
	return coversOf(a.ops.SetCovers(context.Background(), daemon.CoversRequest{Shown: &on, Language: language}))
}

// RemoveCover removes the downloaded cover of a game for good. It returns a
// message key, "" when done.
func (a *App) RemoveCover(adapter, title string) string {
	_, err := a.ops.RemoveCover(context.Background(), daemon.CoverRef{Adapter: adapter, TitleID: title})
	return problem(err)
}

// FetchCover looks for the cover of one game at most, and reports whether a
// request left: false when none is to be asked for now. The catalogue, which
// allows the sites, is asked for first (AD-27).
func (a *App) FetchCover(turn int64) bool {
	if c, err := a.Covers(); err != nil || !c.Allowed {
		return false
	}
	ctx, done := a.aside(turn)
	if ctx == nil {
		return false
	}
	defer done()
	// Not under ctx: a catalogue that comes has the folders read again, and a
	// reading cut short would tell that saves are gone.
	a.folders.resume(context.Background())
	check, end := context.WithTimeout(ctx, callLimit)
	_ = a.ops.CatalogTick(check)
	end()
	return a.ops.CoversTick(ctx)
}

// noSite answers for the sites of the covers in the test build, whose invented
// games are nobody's business.
type noSite struct{}

func (noSite) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("mobile: no site of covers in this build")
}
