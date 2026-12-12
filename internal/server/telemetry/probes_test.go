package telemetry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// E02-REQ-62: /readyz answers 200 while the database answers, 503 when it
// does not, within its timeout.
func TestReady(t *testing.T) {
	ok := Probes{Ping: func(context.Context) error { return nil }}.Ready()
	rec := httptest.NewRecorder()
	ok.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Errorf("database up: %d %q", rec.Code, rec.Body.String())
	}

	down := Probes{Ping: func(context.Context) error { return errors.New("connection refused to secret-host") }}.Ready()
	rec = httptest.NewRecorder()
	down.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "secret-host") {
		t.Errorf("database down: %d %q", rec.Code, rec.Body.String())
	}

	slow := Probes{Timeout: 20 * time.Millisecond, Ping: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}.Ready()
	rec = httptest.NewRecorder()
	slow.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("database too slow: %d", rec.Code)
	}
}

// E02-REQ-62, AD-21: a probe reached through Traefik answers 404.
func TestInternalOnly(t *testing.T) {
	h := InternalOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("probe")) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "probe" {
		t.Errorf("direct request: %d %q", rec.Code, rec.Body.String())
	}
	for _, header := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip"} {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		req.Header.Set(header, "203.0.113.7")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "probe") {
			t.Errorf("%s: %d %q, want 404", header, rec.Code, rec.Body.String())
		}
	}
}
