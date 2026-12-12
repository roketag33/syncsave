package telemetry

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// E02-REQ-61: an internal error logged at error level, such as a handler
// panic turned into a 500, is counted and arrives at syncsave-server,
// rid of personal paths and with only the allowed attributes as tags; the
// record still reaches the logs.
func TestLogHandlerReportsErrors(t *testing.T) {
	f := newFakeGlitchTip(t)
	m := NewMetrics()
	var out bytes.Buffer
	log := slog.New(NewLogHandler(slog.NewJSONHandler(&out, nil), syncReporter(f, ProjectServer), m)).With("component", "api")

	log.Info("request", "request_id", "r1")
	log.Warn("waiting for the database")
	if n := len(f.events()); n != 0 {
		t.Fatalf("%d events for info and warn records, want 0", n)
	}

	log.Error("internal error", "request_id", "r2", "error", `panic: open /home/alex/x: boom`, "email", "jane@example.test")
	events := f.events()
	if len(events) != 1 {
		t.Fatalf("%d events, want 1", len(events))
	}
	ev := events[0]
	for _, want := range []string{"internal error", `"component":"api"`, `"request_id":"r2"`, ": boom"} {
		if !strings.Contains(ev, want) {
			t.Errorf("event lacks %q:\n%s", want, ev)
		}
	}
	for _, never := range []string{"alex", "jane@example.test"} {
		if strings.Contains(ev, never) {
			t.Errorf("event holds %q:\n%s", never, ev)
		}
	}
	if !strings.Contains(out.String(), "internal error") {
		t.Errorf("the record did not reach the logs: %s", out.String())
	}
	var metrics bytes.Buffer
	m.Write(&metrics)
	if !strings.Contains(metrics.String(), "syncsave_internal_errors_total 1") {
		t.Errorf("internal errors not counted:\n%s", metrics.String())
	}
}

// E02-REQ-65: without a DSN the handler only counts and logs.
func TestLogHandlerWithoutReporter(t *testing.T) {
	var out bytes.Buffer
	m := NewMetrics()
	log := slog.New(NewLogHandler(slog.NewJSONHandler(&out, nil), nil, m))
	log.WithGroup("g").Error("boom", "error", "x")
	if !strings.Contains(out.String(), "boom") {
		t.Errorf("log %q", out.String())
	}
	var metrics bytes.Buffer
	m.Write(&metrics)
	if !strings.Contains(metrics.String(), "syncsave_internal_errors_total 1") {
		t.Errorf("internal errors not counted:\n%s", metrics.String())
	}
}
