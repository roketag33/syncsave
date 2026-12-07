package web

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Signup limit per client address (E01-REQ-54). The counters live in memory
// only: no IP address is written to the database or to a log.
const (
	// DefaultSignupLimitPerHour applies when Options.SignupLimitPerHour is
	// zero or negative: high enough for a shared connection.
	DefaultSignupLimitPerHour = 20

	signupWindow = time.Hour
	// sweepInterval spaces the removal of expired counters.
	sweepInterval = time.Minute
	// maxTrackedKeys bounds the memory of the limiter. Beyond it, new
	// addresses are refused (fail closed) until the oldest window ends.
	maxTrackedKeys = 100_000
)

// signupLimiter counts signups per key in fixed windows of one hour, each
// opened by the first attempt of its key.
type signupLimiter struct {
	limit   int
	window  time.Duration
	maxKeys int
	now     func() time.Time

	mu        sync.Mutex
	entries   map[netip.Prefix]*limitEntry
	lastSweep time.Time
	// fullUntil is the end of the oldest window, computed when the table is
	// full; until then, a new key is refused without scanning the table.
	fullUntil time.Time
}

type limitEntry struct {
	start time.Time
	count int
}

func newSignupLimiter(limit int, now func() time.Time) *signupLimiter {
	if limit <= 0 {
		limit = DefaultSignupLimitPerHour
	}
	return &signupLimiter{
		limit:   limit,
		window:  signupWindow,
		maxKeys: maxTrackedKeys,
		now:     now,
		entries: map[netip.Prefix]*limitEntry{},
	}
}

// allow counts one attempt for key. It reports whether the attempt is within
// the limit and, if not, how long until the key may try again. full reports a
// refusal because the table of counters is full, not because key is over its
// limit: then retryAfter runs to the end of the oldest window, when a place
// frees up.
func (l *signupLimiter) allow(key netip.Prefix) (ok bool, retryAfter time.Duration, full bool) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= sweepInterval {
		l.sweep(now)
	}
	e, found := l.entries[key]
	if found && !now.Before(e.start.Add(l.window)) {
		delete(l.entries, key)
		found = false
	}
	if !found {
		if len(l.entries) >= l.maxKeys && !now.Before(l.fullUntil) {
			// The cached end of the oldest window has passed (or was never
			// computed): free the expired counters, then look again.
			l.sweep(now)
			if len(l.entries) >= l.maxKeys {
				l.fullUntil = l.oldestEnd(now)
			}
		}
		if len(l.entries) >= l.maxKeys {
			return false, l.fullUntil.Sub(now), true
		}
		l.entries[key] = &limitEntry{start: now, count: 1}
		return true, 0, false
	}
	if e.count >= l.limit {
		return false, e.start.Add(l.window).Sub(now), false
	}
	e.count++
	return true, 0, false
}

// oldestEnd returns the end of the oldest open window, or one window from now
// if no counter is tracked.
func (l *signupLimiter) oldestEnd(now time.Time) time.Time {
	end := now.Add(l.window)
	for _, e := range l.entries {
		if windowEnd := e.start.Add(l.window); windowEnd.Before(end) {
			end = windowEnd
		}
	}
	return end
}

// sweep removes the counters whose window has ended.
func (l *signupLimiter) sweep(now time.Time) {
	for key, e := range l.entries {
		if !now.Before(e.start.Add(l.window)) {
			delete(l.entries, key)
		}
	}
	l.lastSweep = now
}

// retryAfterSeconds rounds a wait up to whole seconds, at least 1, for the
// Retry-After header.
func retryAfterSeconds(d time.Duration) int {
	s := int((d + time.Second - 1) / time.Second)
	if s < 1 {
		return 1
	}
	return s
}

// clientKey is the limiter key of an address: the address itself for IPv4,
// its /64 network for IPv6, since one subscriber usually holds a whole /64.
// IPv4-mapped IPv6 addresses count as IPv4. An invalid address gives the zero
// prefix, a key shared by every unreadable address.
func clientKey(addr netip.Addr) netip.Prefix {
	if !addr.IsValid() {
		return netip.Prefix{}
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return netip.PrefixFrom(addr, 32)
	}
	p, err := addr.Prefix(64)
	if err != nil {
		return netip.Prefix{}
	}
	return p
}

// clientIP returns the address of the visitor. It is the TCP peer
// (RemoteAddr), unless the peer is a trusted proxy: then the X-Forwarded-For
// values are read from right to left, skipping trusted proxies, and the first
// other valid address is the visitor. A malformed entry stops the reading and
// the peer is kept, as when the header is missing. An unreadable RemoteAddr
// gives the zero Addr.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	peer := parseRemoteAddr(r.RemoteAddr)
	if !peer.IsValid() || !isTrusted(peer, trusted) {
		return peer
	}
	entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(entries) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil {
			return peer
		}
		addr = addr.Unmap().WithZone("")
		if isTrusted(addr, trusted) {
			continue
		}
		return addr
	}
	return peer
}

// parseRemoteAddr reads "host:port" or a bare address, unmapped.
func parseRemoteAddr(remote string) netip.Addr {
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		return ap.Addr().Unmap().WithZone("")
	}
	if addr, err := netip.ParseAddr(remote); err == nil {
		return addr.Unmap().WithZone("")
	}
	return netip.Addr{}
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}
