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
	// inputWait is how long Input.Next waits for a press before it returns
	// ButtonNone.
	inputWait = 250 * time.Millisecond
)

// Display shows frames.
type Display interface {
	Show(img *image.RGBA) error
	Close() error
}

// Input reads the buttons. Next returns the next press, or ButtonNone when
// none came within a short wait, so that the caller can tick.
type Input interface {
	Next(ctx context.Context) (Button, error)
	Close() error
}

// Run drives app with d and in until ctx ends or the player quits. It
// shows the loading screen, starts the application, then applies every
// press and ticks every 250 ms on clock, and shows each new model.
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
		b, err := in.Next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if b != ButtonNone {
			if err := show(app.Press(ctx, b)); err != nil {
				return err
			}
		}
		if now := clock.Now(); now >= nextTick && !app.Done() {
			nextTick = now + tickEvery
			if err := show(app.Tick(ctx)); err != nil {
				return err
			}
		}
	}
	return nil
}
