package api

import (
	"net/netip"
	"testing"
	"time"
)

var limiterStart = time.Date(2031, 3, 4, 5, 0, 0, 0, time.UTC)

// count admits one request of k at now and settles it as a counted event.
func count(t *testing.T, l *limiter, k netip.Prefix, now time.Time) {
	t.Helper()
	if ok, retry := l.admit(k, now); !ok {
		t.Fatalf("request of %v at %v refused (retry %v)", k, now, retry)
	}
	l.done(k, now, true)
}

// A full table refuses a new address until an entry expires, and keeps
// serving the addresses it tracks (fail closed, like the waitlist limiter).
func TestLimiterTableIsBounded(t *testing.T) {
	l := newLimiter(2)
	l.maxKeys = 2
	a, b, c := netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("192.0.2.2/32"), netip.MustParsePrefix("192.0.2.3/32")
	count(t, l, a, limiterStart)
	count(t, l, b, limiterStart.Add(time.Minute))
	ok, retry := l.admit(c, limiterStart.Add(2*time.Minute))
	if ok || retry != 58*time.Minute {
		t.Fatalf("new key on a full table: ok %v, retry %v; want a refusal until the first entry expires", ok, retry)
	}
	if ok, _ := l.admit(a, limiterStart.Add(2*time.Minute)); !ok {
		t.Error("a tracked key must still be served")
	}
	l.done(a, limiterStart.Add(2*time.Minute), false)
	l.done(c, limiterStart.Add(2*time.Minute), true) // c was refused: nothing to settle
	if len(l.entries) != 2 {
		t.Errorf("%d entries, want the table bounded to 2", len(l.entries))
	}
	if ok, _ := l.admit(c, limiterStart.Add(time.Hour)); !ok {
		t.Error("once the first entry expired, a new key must get in")
	}
}

// Events are counted in a sliding hour; the event that reaches the
// threshold blocks the key for an hour from it and starts the count again.
func TestLimiterSlidingWindow(t *testing.T) {
	l := newLimiter(3)
	k := netip.MustParsePrefix("2001:db8:1:2::/64")
	at := func(m int) time.Time { return limiterStart.Add(time.Duration(m) * time.Minute) }
	count(t, l, k, at(0))
	count(t, l, k, at(30))
	count(t, l, k, at(61)) // the event at 0 left the window: 2 events
	if ok, _ := l.admit(k, at(61)); !ok {
		t.Fatal("2 events in the last hour must not block")
	}
	l.done(k, at(62), true) // 30, 61, 62: the threshold
	ok, retry := l.admit(k, at(62))
	if ok || retry != time.Hour {
		t.Fatalf("after the threshold: ok %v, retry %v; want blocked for an hour", ok, retry)
	}
	if ok, retry := l.admit(k, at(121)); ok || retry != time.Minute {
		t.Errorf("a minute before the end: ok %v, retry %v", ok, retry)
	}
	if ok, _ := l.admit(k, at(122)); !ok {
		t.Fatal("the block must end an hour after the event that reached the threshold")
	}
	l.done(k, at(122), true)
	count(t, l, k, at(123))
	if ok, _ := l.admit(k, at(123)); !ok {
		t.Error("the count must start again after a block")
	}
}

// Requests in flight hold their slot: a burst of concurrent requests from
// one address cannot pass the threshold before the first ones are settled
// (E07-REQ-11, E07-REQ-12).
func TestLimiterCountsRequestsInFlight(t *testing.T) {
	l := newLimiter(2)
	k := netip.MustParsePrefix("192.0.2.9/32")
	for i := 0; i < 2; i++ {
		if ok, _ := l.admit(k, limiterStart); !ok {
			t.Fatalf("request %d in flight: refused", i+1)
		}
	}
	if ok, retry := l.admit(k, limiterStart); ok || retry != time.Second {
		t.Fatalf("a third request in flight: ok %v, retry %v; want a refusal for a second", ok, retry)
	}
	l.done(k, limiterStart, false)
	if ok, _ := l.admit(k, limiterStart); !ok {
		t.Fatal("a request settled without counting must free its slot")
	}
	l.done(k, limiterStart, true)
	l.done(k, limiterStart, true)
	if ok, retry := l.admit(k, limiterStart); ok || retry != time.Hour {
		t.Errorf("after two counted requests: ok %v, retry %v; want blocked for an hour", ok, retry)
	}
}

// An entry with a request in flight is not swept, even when it holds no
// event yet.
func TestLimiterKeepsEntriesInFlight(t *testing.T) {
	l := newLimiter(1)
	k := netip.MustParsePrefix("192.0.2.10/32")
	if ok, _ := l.admit(k, limiterStart); !ok {
		t.Fatal("first request refused")
	}
	if ok, _ := l.admit(netip.MustParsePrefix("192.0.2.11/32"), limiterStart.Add(2*limitSweepEvery)); !ok {
		t.Fatal("other key refused")
	}
	if _, found := l.entries[k]; !found {
		t.Fatal("the entry of a request in flight was swept")
	}
	l.done(k, limiterStart.Add(2*limitSweepEvery), true)
	if ok, retry := l.admit(k, limiterStart.Add(2*limitSweepEvery)); ok || retry != time.Hour {
		t.Errorf("after the counted request: ok %v, retry %v; want blocked for an hour", ok, retry)
	}
}

func TestRetryAfterSeconds(t *testing.T) {
	for d, want := range map[time.Duration]int{
		-time.Second:            1,
		0:                       1,
		time.Nanosecond:         1,
		time.Second:             1,
		time.Second + 1:         2,
		1500 * time.Millisecond: 2,
		time.Hour:               3600,
	} {
		if got := retryAfterSeconds(d); got != want {
			t.Errorf("retryAfterSeconds(%v) = %d, want %d", d, got, want)
		}
	}
}
