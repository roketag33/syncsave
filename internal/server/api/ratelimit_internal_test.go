package api

import (
	"net/netip"
	"testing"
	"time"
)

var limiterStart = time.Date(2031, 3, 4, 5, 0, 0, 0, time.UTC)

// A full table refuses a new address until an entry expires, and keeps
// serving the addresses it tracks (fail closed, like the waitlist limiter).
func TestLimiterTableIsBounded(t *testing.T) {
	l := newLimiter(2)
	l.maxKeys = 2
	a, b, c := netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("192.0.2.2/32"), netip.MustParsePrefix("192.0.2.3/32")
	l.record(a, limiterStart)
	l.record(b, limiterStart.Add(time.Minute))
	ok, retry := l.admit(c, limiterStart.Add(2*time.Minute))
	if ok || retry != 58*time.Minute {
		t.Fatalf("new key on a full table: ok %v, retry %v; want a refusal until the first entry expires", ok, retry)
	}
	if ok, _ := l.admit(a, limiterStart.Add(2*time.Minute)); !ok {
		t.Error("a tracked key must still be served")
	}
	l.record(c, limiterStart.Add(2*time.Minute))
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
	l.record(k, at(0))
	l.record(k, at(30))
	l.record(k, at(61)) // the event at 0 left the window: 2 events
	if ok, _ := l.admit(k, at(61)); !ok {
		t.Fatal("2 events in the last hour must not block")
	}
	l.record(k, at(62)) // 30, 61, 62: the threshold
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
	l.record(k, at(122))
	l.record(k, at(123))
	if ok, _ := l.admit(k, at(123)); !ok {
		t.Error("the count must start again after a block")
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
