package web

import (
	"container/list"
	"net/netip"
	"sync"
	"time"
)

// Limits of the wrong attempts per client address (story 7.3): unknown
// licence keys, shared by /v1 and the web account space (E07-REQ-75), and
// wrong pairing codes typed in the web account space. The counters live in
// memory only: no address is written to the database or to a log.
const (
	// MaxWrongAttemptsPerHour is the number of wrong attempts in a sliding
	// hour that blocks an address for an hour.
	MaxWrongAttemptsPerHour = 10

	attemptWindow  = time.Hour
	attemptBlock   = time.Hour
	attemptMaxKeys = 100_000
	attemptSweep   = time.Minute
)

// AttemptLimiter counts the wrong attempts of each client address in a
// sliding window of an hour. The attempt that reaches the threshold blocks
// the address for an hour from then, and its count starts again from zero.
// An admitted request holds a slot until Done settles it, so that
// concurrent requests cannot pass the threshold together. It tracks a
// bounded number of addresses: a new address on a full table evicts the one
// used least recently that has no request in flight.
type AttemptLimiter struct {
	threshold int
	now       func() time.Time
	maxKeys   int

	mu        sync.Mutex
	entries   map[netip.Prefix]*list.Element
	recent    *list.List
	lastSweep time.Time
}

type attemptEntry struct {
	key          netip.Prefix
	events       []time.Time
	blockedUntil time.Time
	pending      int
}

// NewAttemptLimiter returns a limiter of threshold wrong attempts per hour
// (MaxWrongAttemptsPerHour when zero or negative), on the clock now
// (time.Now when nil).
func NewAttemptLimiter(threshold int, now func() time.Time) *AttemptLimiter {
	if threshold <= 0 {
		threshold = MaxWrongAttemptsPerHour
	}
	if now == nil {
		now = time.Now
	}
	return &AttemptLimiter{
		threshold: threshold,
		now:       now,
		maxKeys:   attemptMaxKeys,
		entries:   map[netip.Prefix]*list.Element{},
		recent:    list.New(),
	}
}

// Admit is asked before an attempt is read. It refuses a blocked address,
// with the time left until the block ends, before anything is read; and an
// address whose wrong attempts and attempts in flight already reach the
// threshold, for a second. Every admitted attempt must be settled by Done
// exactly once.
func (l *AttemptLimiter) Admit(key netip.Prefix) (ok bool, retryAfter time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= attemptSweep {
		l.sweep(now)
	}
	el, found := l.entries[key]
	if found {
		l.recent.MoveToFront(el)
	} else {
		for len(l.entries) >= l.maxKeys {
			if !l.evictOne() {
				return false, time.Second
			}
		}
		el = l.recent.PushFront(&attemptEntry{key: key})
		l.entries[key] = el
	}
	e := el.Value.(*attemptEntry)
	if now.Before(e.blockedUntil) {
		return false, e.blockedUntil.Sub(now)
	}
	e.prune(now)
	if len(e.events)+e.pending >= l.threshold {
		return false, time.Second
	}
	e.pending++
	return true, 0
}

// Done settles an admitted attempt; wrong counts it. The wrong attempt that
// reaches the threshold blocks the address for an hour.
func (l *AttemptLimiter) Done(key netip.Prefix, wrong bool) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	el, found := l.entries[key]
	if !found {
		return
	}
	e := el.Value.(*attemptEntry)
	if e.pending > 0 {
		e.pending--
	}
	if !wrong {
		return
	}
	e.prune(now)
	e.events = append(e.events, now)
	if len(e.events) >= l.threshold {
		e.blockedUntil = now.Add(attemptBlock)
		e.events = nil
	}
}

func (e *attemptEntry) prune(now time.Time) {
	kept := e.events[:0]
	for _, t := range e.events {
		if now.Before(t.Add(attemptWindow)) {
			kept = append(kept, t)
		}
	}
	e.events = kept
}

func (e *attemptEntry) expiry() time.Time {
	end := e.blockedUntil
	for _, t := range e.events {
		if w := t.Add(attemptWindow); w.After(end) {
			end = w
		}
	}
	return end
}

func (l *AttemptLimiter) sweep(now time.Time) {
	for _, el := range l.entries {
		if e := el.Value.(*attemptEntry); e.pending == 0 && !now.Before(e.expiry()) {
			l.remove(el)
		}
	}
	l.lastSweep = now
}

func (l *AttemptLimiter) evictOne() bool {
	for el := l.recent.Back(); el != nil; el = el.Prev() {
		if el.Value.(*attemptEntry).pending == 0 {
			l.remove(el)
			return true
		}
	}
	return false
}

func (l *AttemptLimiter) remove(el *list.Element) {
	delete(l.entries, el.Value.(*attemptEntry).key)
	l.recent.Remove(el)
}
