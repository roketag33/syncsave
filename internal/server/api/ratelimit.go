package api

import (
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/server/web"
)

// Anti-abuse limits of the account and pairing routes, per client address
// (E07-REQ-11, E07-REQ-12). The counters live in memory only: no address is
// written to the database or to a log.
const (
	// maxWrongCodesPerHour: approvals refused with 404, 409 or 410.
	maxWrongCodesPerHour = 10
	// maxAccountsPerHour: successful account creations.
	maxAccountsPerHour = 5
	// maxPairingsPerHour: pairing codes issued.
	maxPairingsPerHour = 30

	// limitWindow is the sliding window in which events are counted.
	limitWindow = time.Hour
	// limitBlock is how long a key stays blocked once it reaches its
	// threshold.
	limitBlock = time.Hour
	// limitMaxKeys bounds the memory of each limiter. Beyond it, new
	// addresses are refused (fail closed) until an entry expires.
	limitMaxKeys = 100_000
	// limitSweepEvery spaces the removal of expired entries.
	limitSweepEvery = time.Minute
)

// limiter counts events per client key in a sliding window. A key that
// reaches the threshold is blocked for limitBlock from that event, and its
// count starts again from zero.
type limiter struct {
	threshold int
	window    time.Duration
	block     time.Duration
	maxKeys   int

	mu        sync.Mutex
	entries   map[netip.Prefix]*limitEntry
	lastSweep time.Time
	// fullUntil is when the first entry of a full table expires, computed
	// when the table is found full; until then a new key is refused without
	// scanning the table.
	fullUntil time.Time
}

type limitEntry struct {
	// events are the instants of the counted events, oldest first.
	events       []time.Time
	blockedUntil time.Time
	// pending counts the admitted requests that done has not settled yet.
	pending int
}

func newLimiter(threshold int) *limiter {
	return &limiter{
		threshold: threshold,
		window:    limitWindow,
		block:     limitBlock,
		maxKeys:   limitMaxKeys,
		entries:   map[netip.Prefix]*limitEntry{},
	}
}

// admit is asked before a request is processed. It refuses a blocked key,
// with the time left until the block ends; a key whose counted events and
// requests in flight already reach the threshold, for a second; and a new
// key when the table is full, with the time until an entry expires. An
// admitted request holds a slot until done settles it, so concurrent
// requests cannot pass the threshold together: every admitted request must
// be settled by done exactly once.
func (l *limiter) admit(key netip.Prefix, now time.Time) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= limitSweepEvery {
		l.sweep(now)
	}
	e, found := l.entries[key]
	if !found {
		if len(l.entries) >= l.maxKeys && !now.Before(l.fullUntil) {
			// The cached expiry has passed (or was never computed): free
			// the expired entries, then look again.
			l.sweep(now)
			if len(l.entries) >= l.maxKeys {
				l.fullUntil = l.firstExpiry(now)
			}
		}
		if len(l.entries) >= l.maxKeys {
			return false, l.fullUntil.Sub(now)
		}
		e = &limitEntry{}
		l.entries[key] = e
	}
	if now.Before(e.blockedUntil) {
		return false, e.blockedUntil.Sub(now)
	}
	e.prune(now, l.window)
	if len(e.events)+e.pending >= l.threshold {
		// The requests in flight may still reach the threshold: retry once
		// they are settled.
		return false, time.Second
	}
	e.pending++
	return true, 0
}

// done settles at now a request admitted by admit. A counted request adds
// an event: the event that reaches the threshold blocks the key until
// now + block and empties its count.
func (l *limiter) done(key netip.Prefix, now time.Time, counted bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, found := l.entries[key]
	if !found {
		// Only for a request that was not admitted: an entry with a request
		// in flight is never swept.
		return
	}
	if e.pending > 0 {
		e.pending--
	}
	if !counted {
		return
	}
	e.prune(now, l.window)
	e.events = append(e.events, now)
	if len(e.events) >= l.threshold {
		e.blockedUntil = now.Add(l.block)
		e.events = nil
	}
}

// prune drops the events that left the window.
func (e *limitEntry) prune(now time.Time, window time.Duration) {
	kept := e.events[:0]
	for _, t := range e.events {
		if now.Before(t.Add(window)) {
			kept = append(kept, t)
		}
	}
	e.events = kept
}

// expiry is when the entry no longer holds anything: its block has ended
// and its last event has left the window.
func (e *limitEntry) expiry(window time.Duration) time.Time {
	end := e.blockedUntil
	for _, t := range e.events {
		if w := t.Add(window); w.After(end) {
			end = w
		}
	}
	return end
}

// sweep removes the expired entries without a request in flight.
func (l *limiter) sweep(now time.Time) {
	for key, e := range l.entries {
		if e.pending == 0 && !now.Before(e.expiry(l.window)) {
			delete(l.entries, key)
		}
	}
	l.lastSweep = now
}

// firstExpiry returns when the first entry expires, or one window from now
// when none is tracked. An entry with a request in flight expires a second
// from now at the earliest: it cannot be swept before it is settled.
func (l *limiter) firstExpiry(now time.Time) time.Time {
	first := now.Add(l.window)
	for _, e := range l.entries {
		end := e.expiry(l.window)
		if soon := now.Add(time.Second); e.pending > 0 && end.Before(soon) {
			end = soon
		}
		if end.Before(first) {
			first = end
		}
	}
	return first
}

// clientKey is the limiter key of the client of r: its address by the rule
// of the waitlist (SYNCSAVE_TRUSTED_PROXIES), its /64 network for IPv6.
func (s *server) clientKey(r *http.Request) netip.Prefix {
	return web.ClientKey(web.ClientIP(r, s.trusted))
}

// tooMany answers 429 with Retry-After in whole seconds, rounded up, at
// least 1.
func (s *server) tooMany(w http.ResponseWriter, r *http.Request, retry time.Duration, code, detail string) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retry)))
	s.problem(w, r, http.StatusTooManyRequests, code, detail)
}

// retryAfterSeconds rounds a wait up to whole seconds, at least 1.
func retryAfterSeconds(d time.Duration) int {
	n := int((d + time.Second - 1) / time.Second)
	if n < 1 {
		return 1
	}
	return n
}
