package daemon

import (
	"context"
	"errors"
	"testing"
	"time"
)

// stepClock is a simulated monotonic clock moved by hand.
type stepClock struct{ now time.Duration }

func (c *stepClock) Now() time.Duration { return c.now }

func (c *stepClock) Sleep(ctx context.Context, d time.Duration) error {
	c.now += d
	return ctx.Err()
}

// bootReading is a simulated reading of CLOCK_BOOTTIME.
type bootReading struct {
	now time.Duration
	err error
}

func (r *bootReading) read() (time.Duration, error) { return r.now, r.err }

// E03-REQ-07, INV-16: the clock of the catalogue follows the clock of the
// system that counts the time asleep; when a reading fails or moves back,
// it goes on at the pace of the fallback clock and never moves back.
func TestBootClockCountsTheTimeAsleep(t *testing.T) {
	boot := &bootReading{now: 5 * time.Hour}
	fallback := &stepClock{now: time.Minute}
	c := newBootClock(boot.read, fallback)
	if _, ok := c.(*bootClock); !ok {
		t.Fatalf("newBootClock = %T, want a *bootClock", c)
	}
	want := func(step string, d time.Duration) {
		t.Helper()
		if got := c.Now(); got != d {
			t.Errorf("%s: Now = %v, want %v", step, got, d)
		}
	}
	want("start", 0)
	// A day asleep: the system clock counts it, the fallback does not.
	boot.now += 24 * time.Hour
	fallback.now += time.Second
	want("after a day asleep", 24*time.Hour)
	// A failed reading: 10 min on the fallback clock.
	boot.err = errors.New("no clock")
	fallback.now += 10 * time.Minute
	want("failed reading", 24*time.Hour+10*time.Minute)
	// The system clock is back, ahead of the last value.
	boot.err = nil
	boot.now += time.Hour
	fallback.now += time.Hour
	want("reading back", 25*time.Hour)
	// A reading that moves back is not followed.
	boot.now -= 2 * time.Hour
	fallback.now += time.Minute
	want("backward reading", 25*time.Hour+time.Minute)
	// Sleep is the one of the fallback clock.
	if err := c.Sleep(context.Background(), time.Hour); err != nil || fallback.now != 2*time.Hour+12*time.Minute+time.Second {
		t.Errorf("Sleep: %v, fallback at %v", err, fallback.now)
	}
}

// Without the clock of the system, the clock of the catalogue is the
// fallback clock itself.
func TestBootClockFallsBackWhenUnavailable(t *testing.T) {
	fallback := &stepClock{}
	c := newBootClock((&bootReading{err: errors.New("EINVAL")}).read, fallback)
	if c != Clock(fallback) {
		t.Errorf("newBootClock = %T, want the fallback clock", c)
	}
}
