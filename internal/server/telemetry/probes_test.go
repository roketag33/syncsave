package telemetry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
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

// Review 2.4: a container of the Traefik network "proxy" reaches the
// Service directly, without a forwarded header; its address lies in the
// proxy subnet and the probes answer it 404. The internal network and the
// loopback healthcheck still reach them.
func TestInternalOnlyOutsideProxyNetwork(t *testing.T) {
	proxy := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("127.0.0.0/8")}
	h := InternalOnlyOutside(proxy, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("probe")) }))
	cases := []struct {
		remote string
		want   int
	}{
		{"172.18.0.5:41000", http.StatusNotFound},
		{"[::ffff:172.18.3.9]:41000", http.StatusNotFound},
		{"172.19.0.4:41000", http.StatusOK},
		{"127.0.0.1:41000", http.StatusOK},
		{"[::1]:41000", http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		req.RemoteAddr = c.remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("peer %s: %d, want %d", c.remote, rec.Code, c.want)
		}
		if c.want == http.StatusNotFound && strings.Contains(rec.Body.String(), "probe") {
			t.Errorf("peer %s: the probe answered %q", c.remote, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "172.19.0.4:41000"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("forwarded header from the internal network: %d, want 404", rec.Code)
	}
}
