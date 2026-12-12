package telemetry

import (
	"context"
	"net/http"
	"time"
)

// DefaultReadyTimeout bounds the check of the database by /readyz.
const DefaultReadyTimeout = 2 * time.Second

// forwardedHeaders mark a request that came through Traefik: the probes
// answer only on the internal network (AD-21, E02-REQ-62).
var forwardedHeaders = []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip"}

// Probes serves /readyz.
type Probes struct {
	// Ping checks the database; nil means always ready.
	Ping func(ctx context.Context) error
	// Timeout bounds Ping; 0 means DefaultReadyTimeout.
	Timeout time.Duration
}

// Ready answers 200 "ok" when the database answers within the timeout, 503
// "unavailable" otherwise. The cause is never written in the answer.
func (p Probes) Ready() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if p.Ping != nil {
			timeout := p.Timeout
			if timeout <= 0 {
				timeout = DefaultReadyTimeout
			}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			err := p.Ping(ctx)
			cancel()
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("unavailable\n"))
				return
			}
		}
		_, _ = w.Write([]byte("ok\n"))
	})
}

// InternalOnly answers 404 to a request that carries a header set by a
// reverse proxy (X-Forwarded-For, X-Forwarded-Host or X-Real-Ip): such a
// request came from outside through Traefik, while the probes serve the
// internal network only. Traefik does not route them either (compose.yaml);
// this is the second fence.
func InternalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, h := range forwardedHeaders {
			if len(r.Header.Values(h)) > 0 {
				http.NotFound(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
