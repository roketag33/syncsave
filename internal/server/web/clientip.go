package web

import (
	"log/slog"
	"net/http"
	"net/netip"
	"sync/atomic"
)

// ClientIP returns the address of the client of r by the rule of the
// waitlist limiter (E01-REQ-54): the TCP peer, unless the peer is one of the
// trusted proxies; then X-Forwarded-For is read from right to left, skipping
// trusted proxies, and the first other valid address is the client. A
// malformed entry, or no entry, keeps the peer. An unreadable RemoteAddr
// gives the zero Addr. The /v1 limits use it too, with the same
// SYNCSAVE_TRUSTED_PROXIES.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr { return clientIP(r, trusted) }

// ClientKey returns the limiter key of a client address: the address itself
// for IPv4 (IPv4-mapped IPv6 included), its /64 network for IPv6. An invalid
// address gives the zero prefix, a key shared by every unreadable address.
// Keys live in memory only: no address is written to the database or to a
// log.
func ClientKey(addr netip.Addr) netip.Prefix { return clientKey(addr) }

// ForwardWarning warns, once, that a request carried an X-Forwarded-For
// header while its TCP peer is not one of the trusted proxies. Behind a
// reverse proxy left out of SYNCSAVE_TRUSTED_PROXIES, every client has the
// address of the proxy, so the limits per client address become one limit
// shared by everyone. The zero value is ready to use.
type ForwardWarning struct{ logged atomic.Bool }

// Check logs the warning to log, without any address, when r carries
// X-Forwarded-For from a peer that is not trusted, unless f logged it
// already. A nil log logs nothing and leaves the warning to a later call.
func (f *ForwardWarning) Check(r *http.Request, trusted []netip.Prefix, log *slog.Logger) {
	if f.logged.Load() || log == nil || len(r.Header.Values("X-Forwarded-For")) == 0 {
		return
	}
	if peer := parseRemoteAddr(r.RemoteAddr); peer.IsValid() && isTrusted(peer, trusted) {
		return
	}
	if !f.logged.CompareAndSwap(false, true) {
		return
	}
	log.LogAttrs(r.Context(), slog.LevelWarn,
		"X-Forwarded-For received from a peer that is not a trusted proxy: the limits per client address count every client behind it as one; declare the reverse proxy in SYNCSAVE_TRUSTED_PROXIES (logged once)")
}

// processForwardWarning is the warning of this process.
var processForwardWarning ForwardWarning

// UntrustedForwardWarning returns the warning of this process, which the
// page and /v1 share, so that it is logged at most once per process.
func UntrustedForwardWarning() *ForwardWarning { return &processForwardWarning }
