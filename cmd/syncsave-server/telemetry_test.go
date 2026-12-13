package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/telemetry"
)

// observabilityHandler is the root handler with the probes, the metrics
// and a stub relay; ping is the database check of /readyz.
func observabilityHandler(t *testing.T, ping func(context.Context) error) (http.Handler, *telemetry.Metrics) {
	t.Helper()
	sync, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			_, _ = io.WriteString(w, "ok\n")
		case "/boom":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "page "+r.URL.Path)
		}
	})
	relay := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
	m := telemetry.NewMetrics()
	return rootHandlerWith(sync, page, nil, serviceRoutes{
		Ready:     telemetry.Probes{Ping: ping}.Ready(),
		Metrics:   m,
		Telemetry: relay,
	}), m
}

func request(h http.Handler, method, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// E02-REQ-62: on the internal network, /healthz answers 200, /readyz 200
// while the database answers and 503 otherwise, /metrics the Prometheus
// text; through Traefik (X-Forwarded-For), all three answer 404.
func TestProbesAreInternal(t *testing.T) {
	h, _ := observabilityHandler(t, func(context.Context) error { return nil })
	for path, want := range map[string]string{"/healthz": "ok\n", "/readyz": "ok\n"} {
		if rec := request(h, http.MethodGet, path, nil); rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body.String())
		}
	}
	rec := request(h, http.MethodGet, "/metrics", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != telemetry.ContentTypeMetrics ||
		!strings.Contains(rec.Body.String(), "# TYPE syncsave_http_requests_total counter") {
		t.Errorf("/metrics: %d %q %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		rec := request(h, http.MethodGet, path, map[string]string{"X-Forwarded-For": "203.0.113.9"})
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "ok") || strings.Contains(rec.Body.String(), "syncsave_") {
			t.Errorf("%s through Traefik: %d %q, want 404", path, rec.Code, rec.Body.String())
		}
	}

	down, _ := observabilityHandler(t, func(context.Context) error { return errors.New("down") })
	if rec := request(down, http.MethodGet, "/readyz", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/readyz with the database down: %d", rec.Code)
	}
}

// The relay takes /v1/telemetry before the API; the rest of /v1 and the
// page keep their routes, and the requests are counted by handler.
func TestRootHandlerRoutesTheRelayAndCounts(t *testing.T) {
	h, m := observabilityHandler(t, nil)
	if rec := request(h, http.MethodPost, "/v1/telemetry", nil); rec.Code != http.StatusAccepted {
		t.Errorf("/v1/telemetry: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/v1/unknown", nil); rec.Code != http.StatusNotFound {
		t.Errorf("/v1/unknown: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/boom", nil); rec.Code != http.StatusInternalServerError {
		t.Errorf("/boom: %d", rec.Code)
	}
	var out strings.Builder
	m.Write(&out)
	for _, want := range []string{
		`syncsave_http_requests_total{handler="v1",code="2xx"} 1`,
		`syncsave_http_requests_total{handler="v1",code="4xx"} 1`,
		`syncsave_http_requests_total{handler="web",code="5xx"} 1`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("metrics lack %q:\n%s", want, out.String())
		}
	}
}

// Review 2.4: a container of the Traefik network reaches syncsave-server
// directly, without a forwarded header. With SYNCSAVE_TRUSTED_PROXIES as
// the proxy networks, the probes answer it 404, while Traefik, from the
// same network, still reaches the page and /v1.
func TestProbesRefuseTheProxyNetwork(t *testing.T) {
	sync, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	h := rootHandlerWith(sync, page, nil, serviceRoutes{
		Ready:         telemetry.Probes{}.Ready(),
		Metrics:       telemetry.NewMetrics(),
		ProxyNetworks: []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")},
	})
	get := func(path, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		if rec := get(path, "172.18.0.7:50000"); rec.Code != http.StatusNotFound {
			t.Errorf("%s from the proxy network: %d, want 404", path, rec.Code)
		}
		if rec := get(path, "172.20.0.3:50000"); rec.Code != http.StatusOK {
			t.Errorf("%s from the internal network: %d, want 200", path, rec.Code)
		}
		if rec := get(path, "127.0.0.1:50000"); rec.Code != http.StatusOK {
			t.Errorf("%s from the loopback healthcheck: %d, want 200", path, rec.Code)
		}
	}
	if rec := get("/", "172.18.0.7:50000"); rec.Code != http.StatusOK {
		t.Errorf("page from the proxy network: %d, want 200", rec.Code)
	}
}
