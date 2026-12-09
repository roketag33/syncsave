package daemon

import (
	"context"
	"sync"
	"time"
)

// bootClock reads a monotonic clock of the system that keeps counting
// while the device sleeps (CLOCK_BOOTTIME on Linux): a Steam Deck or a
// handheld left asleep for a day checks the catalogue when it wakes up,
// not 24 h of awake time later (E03-REQ-07). Like every Clock it never
// reads a wall-clock date, which the player or a dead battery may set back
// (INV-16). When a reading fails or moves back, Now goes on from its last
// value at the pace of the fallback clock, so that it never moves back.
// Sleep is the one of the fallback clock.
type bootClock struct {
	read     func() (time.Duration, error)
	fallback Clock

	mu sync.Mutex
	// start is the first reading; last the last value of Now, and
	// lastFallback the reading of the fallback clock at that moment.
	start        time.Duration
	last         time.Duration
	lastFallback time.Duration
}

// newBootClock returns a clock that follows read, or fallback itself when
// read fails at once: the system does not offer that clock.
func newBootClock(read func() (time.Duration, error), fallback Clock) Clock {
	start, err := read()
	if err != nil {
		return fallback
	}
	return &bootClock{read: read, fallback: fallback, start: start, lastFallback: fallback.Now()}
}

func (c *bootClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	fb := c.fallback.Now()
	if t, err := c.read(); err == nil && t-c.start >= c.last {
		c.last, c.lastFallback = t-c.start, fb
		return c.last
	}
	c.last += max(fb-c.lastFallback, 0)
	c.lastFallback = fb
	return c.last
}

func (c *bootClock) Sleep(ctx context.Context, d time.Duration) error {
	return c.fallback.Sleep(ctx, d)
}
