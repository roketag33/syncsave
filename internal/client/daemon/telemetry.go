package daemon

import (
	"context"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
)

// The anonymous report of the first synchronisation (story 4.5,
// E04-REQ-76, AD-21): once measured (or interrupted), the Daemon sends it
// once to the telemetry relay of the Service, only when the player agreed
// to the anonymous reports (INV-19). The event holds no device token, no
// path, no name of a game and no date: a duration in whole milliseconds on
// the monotonic clock (INV-16). Its schema is
// contracts/telemetry/events.schema.json.
//
// The relay comes with story 2.4: until then the Service answers 404. A
// refused or failed send keeps the measure unsent, shows no failure and no
// Problem, and is tried again by the next process of the Daemon.

// Values of the event of the first synchronisation.
const (
	TelemetrySchema             = 1
	EventFirstSync              = "first_sync"
	FirstSyncMeasured           = "measured"
	FirstSyncInterruptedOutcome = "interrupted"

	// Clients of an event.
	TelemetryClientDesktop = "desktop"
	TelemetryClientConsole = "console"
	TelemetryClientDaemon  = "daemon"
)

// telemetryTimeout bounds the send of an event: it runs under the lock of
// the operations, after a synchronisation.
const telemetryTimeout = 5 * time.Second

// FirstSyncEvent is the anonymous event of the first synchronisation.
type FirstSyncEvent struct {
	Schema  int    `json:"schema"`
	Event   string `json:"event"`
	Outcome string `json:"outcome"`
	// DurationMS is set when Outcome is measured.
	DurationMS *int64 `json:"duration_ms,omitempty"`
	Client     string `json:"client"`
}

// firstSyncEvent is the event of the first synchronisation of st, and
// whether there is one to send.
func firstSyncEvent(st *state.State, client string) (FirstSyncEvent, bool) {
	ev := FirstSyncEvent{Schema: TelemetrySchema, Event: EventFirstSync, Client: client}
	switch {
	case st.FirstSyncDurationMS != nil:
		d := max(*st.FirstSyncDurationMS, 0)
		ev.Outcome, ev.DurationMS = FirstSyncMeasured, &d
	case st.FirstSyncInterrupted:
		ev.Outcome = FirstSyncInterruptedOutcome
	default:
		return FirstSyncEvent{}, false
	}
	return ev, true
}

// telemetryClient names the kind of client of this Daemon in an event: the
// desktop application, a handheld (a firmware was recognised), else the
// Daemon alone.
func (o *Ops) telemetryClient() string {
	switch {
	case o.cfg.Packaging == "desktop":
		return TelemetryClientDesktop
	case o.firmware != "":
		return TelemetryClientConsole
	default:
		return TelemetryClientDaemon
	}
}

// reportFirstSync sends the event of the first synchronisation once, after
// a run that reached the Service, under the lock of the operations. Nothing
// is sent without the agreement of the player (INV-19), once sent, or when
// this process already tried. Success marks st; the caller saves it.
func (o *Ops) reportFirstSync(ctx context.Context, st *state.State) {
	if !st.ReportsConsent || st.FirstSyncReported || o.telemetryTried || !st.Enrolled() {
		return
	}
	ev, ok := firstSyncEvent(st, o.telemetryClient())
	if !ok {
		return
	}
	o.telemetryTried = true
	c, err := o.anonymous(st.ServerURL)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, telemetryTimeout)
	defer cancel()
	if err := c.SendTelemetry(ctx, ev); err != nil {
		// No state of failure, no Problem: the next process tries again.
		o.cfg.Logger.Info("first synchronisation not reported; tried again at the next start")
		return
	}
	st.FirstSyncReported = true
	o.cfg.Logger.Info("first synchronisation reported", "outcome", ev.Outcome)
}
