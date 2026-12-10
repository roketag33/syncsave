package console

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// gateClock is a simulated clock driven by the test: each Sleep asks the
// test, which moves the time forward and wakes it, or leaves it asleep.
type gateClock struct {
	mu   sync.Mutex
	now  time.Duration
	reqs chan sleepReq
}

type sleepReq struct {
	d    time.Duration
	wake chan struct{}
}

func newGateClock() *gateClock { return &gateClock{reqs: make(chan sleepReq)} }

func (c *gateClock) Now() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *gateClock) advance(d time.Duration) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
	return c.now
}

func (c *gateClock) Sleep(ctx context.Context, d time.Duration) error {
	r := sleepReq{d: d, wake: make(chan struct{})}
	select {
	case c.reqs <- r:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-r.wake:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// shows records the clock time of each show call.
type shows struct {
	mu    sync.Mutex
	times []time.Duration
}

func (s *shows) add(t time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.times = append(s.times, t)
}

func (s *shows) get() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.times...)
}

// guard bounds a test in real time; it is never reached when the code is
// right.
const guard = 10 * time.Second

// E06-REQ-21: nothing is shown during the first second, the gate once
// after; a preparation of 2 s ends the gate with done.
func TestGateShowsAfterOneSecond(t *testing.T) {
	clk := newGateClock()
	release := make(chan struct{})
	prepare := func(ctx context.Context) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var s shows
	res := make(chan GateOutcome, 1)
	go func() { res <- RunGate(context.Background(), clk, prepare, func() { s.add(clk.Now()) }) }()
	timeout := time.After(guard)
	for {
		select {
		case out := <-res:
			if out != GateDone {
				t.Fatalf("outcome %q, want done", out)
			}
			if got := s.get(); len(got) != 1 || got[0] != GateShowAfter {
				t.Fatalf("shown at %v, want once at 1 s", got)
			}
			return
		case r := <-clk.reqs:
			// RunGate has decided what to show at the current time.
			now := clk.Now()
			got := s.get()
			if now < GateShowAfter && len(got) != 0 {
				t.Fatalf("shown at %v, before 1 s", got)
			}
			if now >= GateShowAfter && len(got) != 1 {
				t.Fatalf("at %v shown %v, want once", now, got)
			}
			if clk.advance(r.d) >= 2*time.Second {
				// The preparation ends; the sleep is left pending so that
				// only the end of prepare can end the gate.
				close(release)
				continue
			}
			close(r.wake)
		case <-timeout:
			t.Fatal("RunGate did not end")
		}
	}
}

// E06-REQ-22: after 10 s the gate gives up, cancels the preparation and
// returns unverified without waiting for it.
func TestGateGivesUpAfterTenSeconds(t *testing.T) {
	clk := newGateClock()
	cancelled := make(chan struct{})
	prepare := func(ctx context.Context) error {
		<-ctx.Done() // a preparation of 12 s, longer than the gate
		close(cancelled)
		return ctx.Err()
	}
	var s shows
	res := make(chan GateOutcome, 1)
	go func() { res <- RunGate(context.Background(), clk, prepare, func() { s.add(clk.Now()) }) }()
	timeout := time.After(guard)
	for {
		select {
		case out := <-res:
			if out != GateUnverified {
				t.Fatalf("outcome %q, want unverified", out)
			}
			if now := clk.Now(); now != GateLimit {
				t.Fatalf("returned at %v, want 10 s", now)
			}
			if got := s.get(); len(got) != 1 || got[0] != GateShowAfter {
				t.Fatalf("shown at %v, want once at 1 s", got)
			}
			select {
			case <-cancelled:
			case <-time.After(guard):
				t.Fatal("the context of prepare was not cancelled")
			}
			return
		case r := <-clk.reqs:
			if clk.Now() >= 12*time.Second {
				t.Fatal("RunGate still waits after 12 s")
			}
			clk.advance(r.d)
			close(r.wake)
		case <-timeout:
			t.Fatal("RunGate did not end")
		}
	}
}

func TestGateFailed(t *testing.T) {
	clk := newGateClock()
	// Story 6.2: a context error is a preparation out of time
	// (unverified); any other error is a failure.
	prepare := func(context.Context) error { return errors.New("the state folder cannot be read") }
	res := make(chan GateOutcome, 1)
	go func() { res <- RunGate(context.Background(), clk, prepare, nil) }()
	timeout := time.After(guard)
	for {
		select {
		case out := <-res:
			if out != GateFailed {
				t.Fatalf("outcome %q, want failed", out)
			}
			return
		case <-clk.reqs:
			// Left asleep: the error of prepare ends the gate.
		case <-timeout:
			t.Fatal("RunGate did not end")
		}
	}
}
