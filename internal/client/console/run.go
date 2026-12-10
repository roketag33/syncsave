package console

import (
	"context"
	"image"
	"reflect"
	"time"

	"github.com/roketag33/syncsave/i18n"
)

const (
	// tickEvery is the delay between two App.Tick calls.
	tickEvery = 250 * time.Millisecond
	// holdTickEvery is the delay between two App.Tick calls while the
	// player holds the confirm button (story 6.2): the gauge fills
	// smoothly and the choice comes close to 800 ms.
	holdTickEvery = 50 * time.Millisecond
	// inputWait is how long Input.Next waits at most for an event before
	// it returns the zero Event.
	inputWait = 250 * time.Millisecond
)

// Display shows frames.
type Display interface {
	Show(img *image.RGBA) error
	Close() error
}

// Input reads the buttons. Next returns the next press or release, or the
// zero Event when none came within wait, so that the caller can tick.
type Input interface {
	Next(ctx context.Context, wait time.Duration) (Event, error)
	Close() error
}

// Run drives app with d and in until ctx ends or the application is done.
// It shows the loading screen, starts the application, then applies every
// press and release and ticks every 250 ms on clock (every 50 ms while a
// button is held to confirm), and shows each new model.
func Run(ctx context.Context, app *App, cat *i18n.Catalog, d Display, in Input, clock Clock) error {
	if clock == nil {
		clock = SystemClock()
	}
	last := app.Model()
	if err := d.Show(Render(cat, last).Image); err != nil {
		return err
	}
	show := func(m Model) error {
		if reflect.DeepEqual(m, last) {
			return nil
		}
		last = m
		return d.Show(Render(cat, m).Image)
	}
	if err := show(app.Start(ctx)); err != nil {
		return err
	}
	nextTick := clock.Now() + tickEvery
	for !app.Done() {
		if ctx.Err() != nil {
			return nil
		}
		every := tickEvery
		if app.Holding() {
			every = holdTickEvery
			nextTick = min(nextTick, clock.Now()+every)
		}
		wait := min(inputWait, max(nextTick-clock.Now(), time.Millisecond))
		e, err := in.Next(ctx, wait)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if e.Button != ButtonNone {
			var m Model
			if e.Down {
				m = app.Press(ctx, e.Button)
			} else {
				m = app.Release(ctx, e.Button)
			}
			if err := show(m); err != nil {
				return err
			}
		}
		if now := clock.Now(); now >= nextTick && !app.Done() {
			nextTick = now + every
			if err := show(app.Tick(ctx)); err != nil {
				return err
			}
		}
	}
	return nil
}
