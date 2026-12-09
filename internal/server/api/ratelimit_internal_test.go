package api

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/server/web"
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

// tracked returns the tracked keys, the most recently used first, and
// checks that the map and the order agree.
func tracked(t *testing.T, l *limiter) []netip.Prefix {
	t.Helper()
	var keys []netip.Prefix
	for el := l.recent.Front(); el != nil; el = el.Next() {
		k := el.Value.(*limitEntry).key
		if l.entries[k] != el {
			t.Errorf("the map does not hold the entry of %v", k)
		}
		keys = append(keys, k)
	}
	if len(keys) != len(l.entries) {
		t.Errorf("%d entries in the order, %d in the map", len(keys), len(l.entries))
	}
	return keys
}

// network returns the IPv6 /64 network number i, in 2001:db8::/32.
func network(i int) netip.Prefix {
	var b [16]byte
	b[0], b[1], b[2], b[3] = 0x20, 0x01, 0x0d, 0xb8
	b[4], b[5], b[6], b[7] = byte(i>>24), byte(i>>16), byte(i>>8), byte(i)
	return netip.PrefixFrom(netip.AddrFrom16(b), 64)
}

// Follow-up review: a full table no longer refuses a new address; it
// evicts the entry used least recently, whose count is forgotten, and
// keeps serving the addresses it still tracks.
func TestLimiterFullTableEvictsLeastRecentlyUsed(t *testing.T) {
	l := newLimiter(2)
	l.maxKeys = 2
	a, b, c := netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("192.0.2.2/32"), netip.MustParsePrefix("192.0.2.3/32")
	at := func(m int) time.Time { return limiterStart.Add(time.Duration(m) * time.Minute) }
	count(t, l, a, at(0))
	count(t, l, b, at(1))
	// a is used again: b becomes the entry used least recently.
	if ok, _ := l.admit(a, at(2)); !ok {
		t.Fatal("a tracked key must be served")
	}
	l.done(a, at(2), false)
	if ok, retry := l.admit(c, at(3)); !ok {
		t.Fatalf("new key on a full table: refused (retry %v); want the entry used least recently evicted", retry)
	}
	l.done(c, at(3), true)
	if got, want := tracked(t, l), []netip.Prefix{c, a}; !slices.Equal(got, want) {
		t.Errorf("tracked keys %v, want %v: b evicted", got, want)
	}

	// a kept its count: its second event reaches the threshold.
	count(t, l, a, at(4))
	if ok, retry := l.admit(a, at(4)); ok || retry != time.Hour {
		t.Errorf("a after its second event: ok %v, retry %v; want blocked for an hour", ok, retry)
	}
	// b comes back without its event of minute 1, and evicts c, now the
	// entry used least recently: one event does not block it.
	count(t, l, b, at(5))
	if ok, retry := l.admit(b, at(5)); !ok {
		t.Errorf("b after its eviction: refused (retry %v); want its old event forgotten", retry)
	}
	l.done(b, at(5), false)
	if got, want := tracked(t, l), []netip.Prefix{b, a}; !slices.Equal(got, want) {
		t.Errorf("tracked keys %v, want %v: c evicted", got, want)
	}
}

// Follow-up review: an entry with a request in flight is never evicted, so
// that admit and done stay paired; when every tracked key has one, a new
// key is refused for a second and nothing is evicted.
func TestLimiterEvictionSparesRequestsInFlight(t *testing.T) {
	l := newLimiter(5)
	l.maxKeys = 2
	a, b, c, d := netip.MustParsePrefix("192.0.2.1/32"), netip.MustParsePrefix("192.0.2.2/32"),
		netip.MustParsePrefix("192.0.2.3/32"), netip.MustParsePrefix("192.0.2.4/32")
	at := func(m int) time.Time { return limiterStart.Add(time.Duration(m) * time.Minute) }

	// a, used least recently, has a request in flight; b has none.
	if ok, _ := l.admit(a, at(0)); !ok {
		t.Fatal("first request of a refused")
	}
	count(t, l, b, at(1))
	if ok, retry := l.admit(c, at(2)); !ok {
		t.Fatalf("new key: refused (retry %v); want b evicted", retry)
	}
	if got, want := tracked(t, l), []netip.Prefix{c, a}; !slices.Equal(got, want) {
		t.Fatalf("tracked keys %v, want %v: a in flight kept, b evicted", got, want)
	}
	// The request of a is settled as usual: its slot is freed, its event
	// counted.
	l.done(a, at(3), true)
	if e := l.entries[a].Value.(*limitEntry); e.pending != 0 || len(e.events) != 1 {
		t.Errorf("a after done: %d in flight, %d events; want 0 and 1", e.pending, len(e.events))
	}

	// a and c both have a request in flight: d waits a second.
	if ok, _ := l.admit(a, at(4)); !ok {
		t.Fatal("second request of a refused")
	}
	if ok, retry := l.admit(d, at(4)); ok || retry != time.Second {
		t.Fatalf("new key while every entry is in flight: ok %v, retry %v; want a refusal for a second", ok, retry)
	}
	if got, want := tracked(t, l), []netip.Prefix{a, c}; !slices.Equal(got, want) {
		t.Errorf("tracked keys %v, want %v: nothing evicted", got, want)
	}
	// Once c is settled, d evicts it, within the same minute (no sweep).
	l.done(c, at(4), false)
	if ok, retry := l.admit(d, at(4)); !ok {
		t.Fatalf("new key once c is settled: refused (retry %v)", retry)
	}
	if got, want := tracked(t, l), []netip.Prefix{d, a}; !slices.Equal(got, want) {
		t.Errorf("tracked keys %v, want %v: c evicted", got, want)
	}
	l.done(d, at(4), false)
	l.done(a, at(4), false)
	if e := l.entries[a].Value.(*limitEntry); e.pending != 0 {
		t.Errorf("a still has %d requests in flight", e.pending)
	}
}

// Follow-up review: a flood of IPv6 networks in turn, more than the table
// holds, keeps the memory bounded to limitMaxKeys and never shuts the
// limiter: the next new address gets in, and a network flooding again is
// counted again.
func TestLimiterFloodStaysBoundedAndOpen(t *testing.T) {
	l := newLimiter(maxWrongCodesPerHour)
	if l.maxKeys != limitMaxKeys || limitMaxKeys != 100_000 {
		t.Fatalf("maxKeys %d, limitMaxKeys %d; want 100000", l.maxKeys, limitMaxKeys)
	}
	const flood = limitMaxKeys + 500
	for i := 0; i < flood; i++ {
		count(t, l, network(i), limiterStart)
	}
	if len(l.entries) != limitMaxKeys || l.recent.Len() != limitMaxKeys {
		t.Fatalf("%d entries, %d in the order; want %d", len(l.entries), l.recent.Len(), limitMaxKeys)
	}
	if _, found := l.entries[network(0)]; found {
		t.Error("the first network of the flood, used least recently, is still tracked")
	}
	if _, found := l.entries[network(flood-1)]; !found {
		t.Error("the last network of the flood is not tracked")
	}
	newDevice := netip.MustParsePrefix("198.51.100.7/32")
	if ok, retry := l.admit(newDevice, limiterStart); !ok {
		t.Fatalf("a new Device after the flood: refused (retry %v)", retry)
	}
	l.done(newDevice, limiterStart, false)
	if len(l.entries) != limitMaxKeys {
		t.Errorf("%d entries after the new Device, want %d", len(l.entries), limitMaxKeys)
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

// Follow-up review: the key of a /v1 limit warns once per process, without
// any address, of an X-Forwarded-For from a peer that is not a trusted
// proxy; such a peer stays the client.
func TestClientKeyWarnsOfUntrustedForward(t *testing.T) {
	var logs bytes.Buffer
	s := &server{
		log:     slog.New(slog.NewJSONHandler(&logs, nil)),
		trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
		forward: &web.ForwardWarning{},
	}
	request := func(remote, forwarded string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/v1/accounts", nil)
		r.RemoteAddr = remote
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		return r
	}
	if got := s.clientKey(request("10.0.0.2:443", "198.51.100.7")); got != netip.MustParsePrefix("198.51.100.7/32") {
		t.Errorf("behind the trusted proxy: key %v, want the forwarded client", got)
	}
	s.clientKey(request("192.0.2.50:5000", ""))
	if logs.Len() != 0 {
		t.Fatalf("a trusted proxy or a request without the header logged:\n%s", logs.String())
	}
	if got := s.clientKey(request("192.0.2.50:5000", "198.51.100.7")); got != netip.MustParsePrefix("192.0.2.50/32") {
		t.Errorf("from an untrusted peer: key %v, want the peer", got)
	}
	s.clientKey(request("192.0.2.51:5000", "198.51.100.8"))
	written := logs.String()
	if n := strings.Count(written, "SYNCSAVE_TRUSTED_PROXIES"); n != 1 || !strings.Contains(written, `"level":"WARN"`) {
		t.Errorf("the warning is logged %d times, want once as a warning:\n%s", n, written)
	}
	for _, addr := range []string{"192.0.2", "198.51.100", "10.0.0"} {
		if strings.Contains(written, addr) {
			t.Errorf("the logs hold the address %s:\n%s", addr, written)
		}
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
