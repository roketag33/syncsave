package telemetry

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
)

// E02-REQ-65: without a DSN the reporter is nil, sends nothing and makes no
// request.
func TestReporterWithoutDSN(t *testing.T) {
	counting := &countingTransport{}
	r := NewReporter(ReporterOptions{Project: ProjectServer, RoundTripper: counting})
	if r != nil || r.Enabled() {
		t.Fatal("a reporter without DSN must be nil and disabled")
	}
	r.Capture(errors.New("boom"), map[string]string{"component": "api"})
	r.CaptureMessage("boom", nil)
	r.Flush(0)
	if counting.count() != 0 {
		t.Errorf("%d requests left the Service without a DSN", counting.count())
	}
}

// An invalid DSN is logged without its content, turns the reporting off,
// and nothing stops.
func TestReporterInvalidDSN(t *testing.T) {
	var logs bytes.Buffer
	r := NewReporter(ReporterOptions{DSN: "https://secret-key@", Project: ProjectServer, Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	if r.Enabled() {
		t.Fatal("an invalid DSN must disable the reporter")
	}
	r.Capture(errors.New("boom"), nil)
	if !strings.Contains(logs.String(), "invalid DSN") || strings.Contains(logs.String(), "secret-key") {
		t.Errorf("log %q", logs.String())
	}
}

// E02-REQ-61: with a DSN, an error arrives at the project, with its tags.
func TestReporterSendsToGlitchTip(t *testing.T) {
	f := newFakeGlitchTip(t)
	r := syncReporter(f, ProjectServer)
	if !r.Enabled() {
		t.Fatal("reporter disabled")
	}
	r.Capture(errors.New("commit failed: deadlock detected"), map[string]string{"component": "api", "request_id": "abc123"})
	events := f.events()
	if len(events) != 1 {
		t.Fatalf("%d events received, want 1", len(events))
	}
	for _, want := range []string{"deadlock detected", `"component":"api"`, `"request_id":"abc123"`, `"server_name":"syncsave-server"`} {
		if !strings.Contains(events[0], want) {
			t.Errorf("event lacks %q:\n%s", want, events[0])
		}
	}
}

// E02-REQ-61: a send that fails is logged, without the key of the DSN, and
// the caller goes on.
func TestReporterFailedSendIsLogged(t *testing.T) {
	var logs bytes.Buffer
	r := NewReporter(ReporterOptions{
		DSN:          "http://publickey@127.0.0.1:1/1",
		Project:      ProjectServer,
		Logger:       slog.New(slog.NewJSONHandler(&logs, nil)),
		RoundTripper: failingTransport{},
		Transport:    sentry.NewHTTPSyncTransport(),
	})
	r.Capture(errors.New("boom"), nil)
	if !strings.Contains(logs.String(), "GlitchTip send failed") || strings.Contains(logs.String(), "publickey") {
		t.Errorf("log %q", logs.String())
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}
