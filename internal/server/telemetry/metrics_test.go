package telemetry

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// metricLine is a sample line of the Prometheus text format 0.0.4.
var metricLine = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*(\{[a-zA-Z_][a-zA-Z0-9_]*="[^"]*"(,[a-zA-Z_][a-zA-Z0-9_]*="[^"]*")*\})? [-+0-9.eE]+$`)

// E02-REQ-62: /metrics serves the counters of the requests by handler and
// class, the durations, the internal errors, the events and the Go gauges,
// in a text Prometheus reads.
func TestMetrics(t *testing.T) {
	m := NewMetrics()
	ok := m.Instrument(HandlerV1, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) }))
	fail := m.Instrument(HandlerWeb, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	for range 2 {
		ok.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/saves", nil))
	}
	fail.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fr", nil))
	m.IncInternalError()
	m.IncEvent(EventFirstSync)

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != ContentTypeMetrics {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		`syncsave_http_requests_total{handler="v1",code="2xx"} 2`,
		`syncsave_http_requests_total{handler="web",code="5xx"} 1`,
		`syncsave_http_request_duration_seconds_count{handler="v1"} 2`,
		`syncsave_internal_errors_total 1`,
		`syncsave_telemetry_events_total{event="first_sync"} 1`,
		`# TYPE go_goroutines gauge`,
		`go_memstats_heap_alloc_bytes `,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %q:\n%s", want, body)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		if strings.HasPrefix(line, "# ") {
			continue
		}
		if !metricLine.MatchString(line) {
			t.Errorf("not a Prometheus sample line: %q", line)
		}
	}
}

func TestNilMetrics(t *testing.T) {
	var m *Metrics
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if got := m.Instrument(HandlerV1, h); got == nil {
		t.Error("nil metrics must return the handler")
	}
	m.IncInternalError()
	m.IncEvent("first_sync")
}
