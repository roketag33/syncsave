package console

import (
	"context"
	"errors"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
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
	// GateOffline (story 6.2, E06-REQ-32): the preparation ended before its
	// deadline without the Service (service_unreachable, or a Save left
	// unverified because the Service was offline): the offline screen is
	// shown for 3 s, during which B cancels the launch.
	GateOffline GateOutcome = "offline"
	// GateConflict (story 6.2, E06-REQ-43): a Conflict is open on a Save of
	// the game: ECR-43 is shown before the game.
	GateConflict GateOutcome = "conflict"
)

const (
	// GateShowAfter is how long the gate stays invisible (E06-REQ-21).
	GateShowAfter = time.Second
	// GateLimit is how long the gate waits for the preparation at most
	// (E06-REQ-22).
	GateLimit = 10 * time.Second
	// OfflineFor is how long the offline screen stays before the game
	// starts (E06-REQ-32). [HYPOTHÈSE : 3 s]
	OfflineFor = 3 * time.Second
	// gateStep is the step of the gate on the clock.
	gateStep = 100 * time.Millisecond
)

// GateResult is the end of the launch gate: its outcome, the result of the
// preparation when it ended, and the Saves in conflict.
type GateResult struct {
	Outcome   GateOutcome
	Sync      daemon.SyncResult
	Conflicts []protocol.SaveKey
}

// RunGate runs prepare before a game starts. Nothing is shown during the
// first second on clock; then show is called once (the caller draws
// GateFrame). After 10 s RunGate cancels the context of prepare and returns
// GateUnverified without waiting for it. It waits in steps of 100 ms on
// clock, so that a simulated clock drives it.
func RunGate(ctx context.Context, clock Clock, prepare func(context.Context) error, show func()) GateOutcome {
	return RunGateSync(ctx, clock, GateLimit, func(ctx context.Context) (daemon.SyncResult, error) {
		return daemon.SyncResult{}, prepare(ctx)
	}, show).Outcome
}

// RunGateSync is RunGate with the result of the preparation and a limit
// (at most GateLimit; the caller may have spent part of the 10 s already,
// waiting for the lock). A preparation that ends with a context error ran
// out of time: GateUnverified, without the offline screen, so that the
// launch never waits more than 10 s for a Service that does not answer.
func RunGateSync(ctx context.Context, clock Clock, limit time.Duration, prepare func(context.Context) (daemon.SyncResult, error), show func()) GateResult {
	limit = min(limit, GateLimit)
	if limit <= 0 {
		return GateResult{Outcome: GateUnverified}
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		res daemon.SyncResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := prepare(pctx)
		done <- outcome{res, err}
	}()
	start := clock.Now()
	shown := false
	for {
		select {
		case o := <-done:
			return classify(o.res, o.err)
		default:
		}
		elapsed := clock.Now() - start
		if elapsed >= limit {
			return GateResult{Outcome: GateUnverified}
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
		case o := <-done:
			return classify(o.res, o.err)
		case err := <-slept:
			if err != nil {
				return GateResult{Outcome: GateUnverified}
			}
		case <-ctx.Done():
			return GateResult{Outcome: GateUnverified}
		}
	}
}

// classify is the outcome of a preparation that ended: a Conflict first
// (ECR-43 comes before the game, E06-REQ-43), then the Service out of
// reach (E06-REQ-32); a context error is a preparation that ran out of
// time.
func classify(res daemon.SyncResult, err error) GateResult {
	out := GateResult{Outcome: GateDone, Sync: res}
	if err != nil {
		var oe *daemon.OpError
		switch {
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			out.Outcome = GateUnverified
		case errors.As(err, &oe) && oe.Code == daemon.CodeServiceUnreachable:
			out.Outcome = GateOffline
		default:
			out.Outcome = GateFailed
		}
		return out
	}
	offline := false
	for _, it := range res.Items {
		switch {
		case it.State == daemon.StateConflict:
			out.Conflicts = append(out.Conflicts, it.Key)
		case it.State == daemon.StateUnverified && it.Cause == daemon.CauseOffline:
			offline = true
		}
	}
	switch {
	case len(out.Conflicts) > 0:
		out.Outcome = GateConflict
	case offline:
		out.Outcome = GateOffline
	}
	return out
}

// RunOffline shows the offline screen for 3 s on clock (show draws it
// once) and reads the buttons meanwhile: B cancels the launch
// (E06-REQ-33) and RunOffline returns true; otherwise the game starts
// (false). Without buttons, it only waits.
func RunOffline(ctx context.Context, clock Clock, in Input, layout string, show func()) bool {
	if show != nil {
		show()
	}
	start := clock.Now()
	for {
		left := OfflineFor - (clock.Now() - start)
		if left <= 0 || ctx.Err() != nil {
			return false
		}
		if in == nil {
			_ = clock.Sleep(ctx, left)
			return false
		}
		e, err := in.Next(ctx, min(left, inputWait))
		if err != nil {
			// Buttons that fail can no longer cancel: wait out the 3 s.
			_ = clock.Sleep(ctx, OfflineFor-(clock.Now()-start))
			return false
		}
		if e.Down && ActionOf(layout, e.Button) == ActionBack {
			return true
		}
	}
}
