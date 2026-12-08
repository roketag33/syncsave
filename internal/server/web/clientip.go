package web

import (
	"net/http"
	"net/netip"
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
