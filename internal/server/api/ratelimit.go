package api

import (
	"container/list"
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
	// limitMaxKeys bounds the memory of each limiter. Beyond it, a new
	// address evicts the entry used least recently that has no request in
	// flight: a flood of addresses (IPv6 networks in turn) never shuts the
	// routes to a new Device.
	limitMaxKeys = 100_000
	// limitSweepEvery spaces the removal of expired entries.
	limitSweepEvery = time.Minute
)

// limiter counts events per client key in a sliding window. A key that
// reaches the threshold is blocked for limitBlock from that event, and its
// count starts again from zero. It tracks maxKeys keys at most.
type limiter struct {
	threshold int
	window    time.Duration
	block     time.Duration
	maxKeys   int

	mu sync.Mutex
	// entries holds the element of recent of each tracked key.
	entries map[netip.Prefix]*list.Element
	// recent orders the entries (*limitEntry) by last use, the most recent
	// first: a full table evicts from its back.
	recent    *list.List
	lastSweep time.Time
}

type limitEntry struct {
	key netip.Prefix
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
		entries:   map[netip.Prefix]*list.Element{},
		recent:    list.New(),
	}
}

// admit is asked before a request is processed. It refuses a blocked key,
// with the time left until the block ends; and a key whose counted events
// and requests in flight already reach the threshold, for a second. A new
// key on a full table evicts the entry used least recently that has no
// request in flight; only when every tracked key has one is the new key
// refused, for a second. An admitted request holds a slot until done
// settles it, so concurrent requests cannot pass the threshold together:
// every admitted request must be settled by done exactly once.
func (l *limiter) admit(key netip.Prefix, now time.Time) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= limitSweepEvery {
		l.sweep(now)
	}
	el, found := l.entries[key]
	if found {
		l.recent.MoveToFront(el)
	} else {
		for len(l.entries) >= l.maxKeys {
			if !l.evictOne() {
				// Every tracked key has a request in flight: retry once one
				// is settled.
				return false, time.Second
			}
		}
		el = l.recent.PushFront(&limitEntry{key: key})
		l.entries[key] = el
	}
	e := el.Value.(*limitEntry)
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
	el, found := l.entries[key]
	if !found {
		// Only for a request that was not admitted: an entry with a request
		// in flight is never swept nor evicted.
		return
	}
	e := el.Value.(*limitEntry)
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
	for _, el := range l.entries {
		if e := el.Value.(*limitEntry); e.pending == 0 && !now.Before(e.expiry(l.window)) {
			l.remove(el)
		}
	}
	l.lastSweep = now
}

// evictOne removes the entry used least recently that has no request in
// flight, expired or not; false when every entry has one. Its count and its
// block are forgotten: the table stays bounded and open to new keys.
func (l *limiter) evictOne() bool {
	for el := l.recent.Back(); el != nil; el = el.Prev() {
		if el.Value.(*limitEntry).pending == 0 {
			l.remove(el)
			return true
		}
	}
	return false
}

// remove forgets the entry of el.
func (l *limiter) remove(el *list.Element) {
	delete(l.entries, el.Value.(*limitEntry).key)
	l.recent.Remove(el)
}

// clientKey is the limiter key of the client of r: its address by the rule
// of the waitlist (SYNCSAVE_TRUSTED_PROXIES), its /64 network for IPv6. An
// X-Forwarded-For from a peer that is not a trusted proxy is logged once
// per process, without the address.
func (s *server) clientKey(r *http.Request) netip.Prefix {
	s.forward.Check(r, s.trusted, s.log)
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
