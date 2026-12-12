// Package telemetry holds the light observability of the Service (AD-21):
// the internal probes /readyz and /metrics, a minimal Prometheus registry
// without dependency, the reporter of errors to GlitchTip (optional DSN,
// E02-REQ-61, E02-REQ-65) and the relay of the anonymous events of the
// clients, POST /v1/telemetry (E02-REQ-64, INV-19), which removes the
// personal paths before anything is kept or passed on.
//
// No collector reads /metrics at the MVP (OQ-27): the counters only help
// the founder read the Service with docker exec.
package telemetry

import (
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Handler kinds of the request metrics.
const (
	HandlerV1      = "v1"
	HandlerWeb     = "web"
	HandlerWebhook = "webhook"
)

// ContentTypeMetrics is the media type of the Prometheus text format 0.0.4.
const ContentTypeMetrics = "text/plain; version=0.0.4; charset=utf-8"

type requestKey struct{ handler, class string }

// Metrics counts the requests, their durations, the internal errors and
// the anonymous events received. The zero value is not usable: call
// NewMetrics. A nil *Metrics counts nothing.
type Metrics struct {
	mu             sync.Mutex
	requests       map[requestKey]uint64
	durationSum    map[string]float64
	durationCount  map[string]uint64
	internalErrors uint64
	events         map[string]uint64
}

// NewMetrics returns an empty registry.
func NewMetrics() *Metrics {
	return &Metrics{
		requests:      map[requestKey]uint64{},
		durationSum:   map[string]float64{},
		durationCount: map[string]uint64{},
		events:        map[string]uint64{},
	}
}

// IncInternalError counts one internal error of the Service.
func (m *Metrics) IncInternalError() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.internalErrors++
	m.mu.Unlock()
}

// IncEvent counts one anonymous event accepted by the relay. The event
// names come from the schema of the events, so the label stays bounded.
func (m *Metrics) IncEvent(event string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.events[event]++
	m.mu.Unlock()
}

func (m *Metrics) observe(handler string, status int, d time.Duration) {
	if m == nil {
		return
	}
	class := statusClass(status)
	m.mu.Lock()
	m.requests[requestKey{handler, class}]++
	m.durationSum[handler] += d.Seconds()
	m.durationCount[handler]++
	m.mu.Unlock()
}

// statusClass turns a status code into its class, 2xx to 5xx.
func statusClass(status int) string {
	switch c := status / 100; {
	case c >= 1 && c <= 5:
		return fmt.Sprintf("%dxx", c)
	default:
		return "5xx"
	}
}

// Instrument counts the requests served by next under the handler kind.
// A nil *Metrics returns next unchanged.
func (m *Metrics) Instrument(handler string, next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			if v := recover(); v != nil {
				// The handler did not recover its own panic: the server
				// answers nothing useful, so count it as a 500.
				m.observe(handler, http.StatusInternalServerError, time.Since(start))
				panic(v)
			}
			m.observe(handler, status, time.Since(start))
		}()
		next.ServeHTTP(rec, r)
	})
}

// Handler serves the registry in the Prometheus text format 0.0.4.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", ContentTypeMetrics)
		w.Header().Set("Cache-Control", "no-store")
		m.Write(w)
	})
}

// Write writes the registry in the Prometheus text format 0.0.4.
func (m *Metrics) Write(w io.Writer) {
	var b strings.Builder
	if m != nil {
		m.mu.Lock()
		reqKeys := make([]requestKey, 0, len(m.requests))
		for k := range m.requests {
			reqKeys = append(reqKeys, k)
		}
		sort.Slice(reqKeys, func(i, j int) bool {
			if reqKeys[i].handler != reqKeys[j].handler {
				return reqKeys[i].handler < reqKeys[j].handler
			}
			return reqKeys[i].class < reqKeys[j].class
		})
		b.WriteString("# HELP syncsave_http_requests_total HTTP requests served, by handler and status class.\n")
		b.WriteString("# TYPE syncsave_http_requests_total counter\n")
		for _, k := range reqKeys {
			fmt.Fprintf(&b, "syncsave_http_requests_total{handler=%q,code=%q} %d\n", k.handler, k.class, m.requests[k])
		}

		handlers := make([]string, 0, len(m.durationCount))
		for h := range m.durationCount {
			handlers = append(handlers, h)
		}
		sort.Strings(handlers)
		b.WriteString("# HELP syncsave_http_request_duration_seconds Duration of the HTTP requests, by handler.\n")
		b.WriteString("# TYPE syncsave_http_request_duration_seconds summary\n")
		for _, h := range handlers {
			fmt.Fprintf(&b, "syncsave_http_request_duration_seconds_sum{handler=%q} %g\n", h, m.durationSum[h])
			fmt.Fprintf(&b, "syncsave_http_request_duration_seconds_count{handler=%q} %d\n", h, m.durationCount[h])
		}

		b.WriteString("# HELP syncsave_internal_errors_total Internal errors of the Service (logged at error level).\n")
		b.WriteString("# TYPE syncsave_internal_errors_total counter\n")
		fmt.Fprintf(&b, "syncsave_internal_errors_total %d\n", m.internalErrors)

		events := make([]string, 0, len(m.events))
		for e := range m.events {
			events = append(events, e)
		}
		sort.Strings(events)
		b.WriteString("# HELP syncsave_telemetry_events_total Anonymous events accepted by the relay, by event.\n")
		b.WriteString("# TYPE syncsave_telemetry_events_total counter\n")
		for _, e := range events {
			fmt.Fprintf(&b, "syncsave_telemetry_events_total{event=%q} %d\n", e, m.events[e])
		}
		m.mu.Unlock()
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	b.WriteString("# HELP go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())
	b.WriteString("# HELP go_memstats_heap_alloc_bytes Number of heap bytes allocated and still in use.\n")
	b.WriteString("# TYPE go_memstats_heap_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_heap_alloc_bytes %d\n", mem.HeapAlloc)
	_, _ = io.WriteString(w, b.String())
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
