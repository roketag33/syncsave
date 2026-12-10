package console

import (
	"context"
	"time"
)

// GateOutcome is how the launch gate ended (ECR-42).
type GateOutcome string

// Gate outcomes.
const (
	// GateDone: the preparation ended in time.
	GateDone GateOutcome = "done"
	// GateUnverified: 10 s passed, or the caller gave up; the game starts
	// with the save of this device (E06-REQ-22).
	GateUnverified GateOutcome = "unverified"
	// GateFailed: the preparation returned an error.
	GateFailed GateOutcome = "failed"
)

const (
	// GateShowAfter is how long the gate stays invisible (E06-REQ-21).
	GateShowAfter = time.Second
	// GateLimit is how long the gate waits for the preparation at most
	// (E06-REQ-22).
	GateLimit = 10 * time.Second
	// gateStep is the step of the gate on the clock.
	gateStep = 100 * time.Millisecond
)

// RunGate runs prepare before a game starts. Nothing is shown during the
// first second on clock; then show is called once (the caller draws
// GateFrame). After 10 s RunGate cancels the context of prepare and returns
// GateUnverified without waiting for it. It waits in steps of 100 ms on
// clock, so that a simulated clock drives it.
func RunGate(ctx context.Context, clock Clock, prepare func(context.Context) error, show func()) GateOutcome {
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- prepare(pctx) }()
	start := clock.Now()
	shown := false
	for {
		select {
		case err := <-done:
			return gateOutcome(err)
		default:
		}
		elapsed := clock.Now() - start
		if elapsed >= GateLimit {
			return GateUnverified
		}
		if !shown && elapsed >= GateShowAfter {
			shown = true
			if show != nil {
				show()
			}
		}
		// The step sleeps in its own goroutine so that the end of prepare
		// is seen at once, whatever the clock does.
		slept := make(chan error, 1)
		go func() { slept <- clock.Sleep(pctx, gateStep) }()
		select {
		case err := <-done:
			return gateOutcome(err)
		case err := <-slept:
			if err != nil {
				return GateUnverified
			}
		case <-ctx.Done():
			return GateUnverified
		}
	}
}

func gateOutcome(err error) GateOutcome {
	if err != nil {
		return GateFailed
	}
	return GateDone
}
