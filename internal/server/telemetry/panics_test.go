package telemetry

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// E02-REQ-61: a panic of a handler without its own recovery is logged at
// error level, so counted and sent to syncsave-server, then the response is
// aborted.
func TestLogPanics(t *testing.T) {
	f := newFakeGlitchTip(t)
	m := NewMetrics()
	var out bytes.Buffer
	log := slog.New(NewLogHandler(slog.NewJSONHandler(&out, nil), syncReporter(f, ProjectServer), m))
	h := LogPanics(log, m.Instrument(HandlerWebhook, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("nil map in /home/alex/x")
	})))

	func() {
		defer func() {
			if v := recover(); v != http.ErrAbortHandler {
				t.Errorf("recovered %v, want http.ErrAbortHandler", v)
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/webhooks/billing", nil))
	}()

	events := f.events()
	if len(events) != 1 || !strings.Contains(events[0], "nil map in") || strings.Contains(events[0], "alex") {
		t.Errorf("events %q", events)
	}
	var metrics strings.Builder
	m.Write(&metrics)
	for _, want := range []string{
		"syncsave_internal_errors_total 1",
		`syncsave_http_requests_total{handler="webhook",code="5xx"} 1`,
	} {
		if !strings.Contains(metrics.String(), want) {
			t.Errorf("metrics lack %q:\n%s", want, metrics.String())
		}
	}
	if !strings.Contains(out.String(), `"level":"ERROR"`) {
		t.Errorf("log %s", out.String())
	}
}

func TestLogPanicsWithoutPanic(t *testing.T) {
	var out bytes.Buffer
	h := LogPanics(slog.New(slog.NewJSONHandler(&out, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusAccepted || out.Len() != 0 {
		t.Errorf("%d, log %q", rec.Code, out.String())
	}
}
