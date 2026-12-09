package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// warningMarker is in the warning about an X-Forwarded-For from an
// untrusted peer, and in no other log.
const warningMarker = "SYNCSAVE_TRUSTED_PROXIES"

// forwardedRequest is a request from remote, with X-Forwarded-For set to
// forwarded when it is not empty.
func forwardedRequest(remote, forwarded string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/v1/accounts", nil)
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	return req
}

// noAddress fails when logs hold one of the addresses.
func noAddress(t *testing.T, logs string, addrs ...string) {
	t.Helper()
	for _, a := range addrs {
		if strings.Contains(logs, a) {
			t.Errorf("the logs hold the address %s:\n%s", a, logs)
		}
	}
}

// Follow-up review: an X-Forwarded-For from a peer that is not a trusted
// proxy is logged once, as a warning without any address; a request
// without the header, or from a trusted proxy, says nothing; a nil logger
// leaves the warning to a later call.
func TestForwardWarningLogsOnceWithoutAddress(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	var logs bytes.Buffer
	log := NewLogger(&logs)
	var f ForwardWarning

	f.Check(forwardedRequest("192.0.2.50:5000", ""), trusted, log)
	f.Check(forwardedRequest("10.0.0.2:443", "198.51.100.7"), trusted, log)
	f.Check(forwardedRequest("192.0.2.50:5000", "198.51.100.7"), trusted, nil)
	if logs.Len() != 0 {
		t.Fatalf("a request without the header, from a trusted proxy or without a logger logged:\n%s", logs.String())
	}

	f.Check(forwardedRequest("192.0.2.50:5000", "198.51.100.7, 203.0.113.9"), trusted, log)
	f.Check(forwardedRequest("192.0.2.51:5000", "198.51.100.8"), trusted, log)
	f.Check(forwardedRequest("[2001:db8::1]:443", "198.51.100.9"), nil, log)
	written := logs.String()
	if n := strings.Count(written, warningMarker); n != 1 {
		t.Fatalf("the warning is logged %d times, want once:\n%s", n, written)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(written)), &entry); err != nil {
		t.Fatalf("the warning is not one JSON line: %v\n%s", err, written)
	}
	if entry["level"] != "WARN" {
		t.Errorf("level %v, want WARN", entry["level"])
	}
	noAddress(t, written, "192.0.2", "198.51.100", "203.0.113", "10.0.0", "2001:db8")
}

// Without any trusted proxy, any peer that sends the header is warned of,
// the IPv6 or unreadable ones too.
func TestForwardWarningWithoutTrustedProxies(t *testing.T) {
	for _, remote := range []string{"[2001:db8::1]:443", "not an address", "127.0.0.1:8080"} {
		var logs bytes.Buffer
		var f ForwardWarning
		f.Check(forwardedRequest(remote, "198.51.100.7"), nil, NewLogger(&logs))
		if n := strings.Count(logs.String(), warningMarker); n != 1 {
			t.Errorf("peer %q: the warning is logged %d times, want once", remote, n)
		}
		noAddress(t, logs.String(), "2001:db8", "198.51.100", "127.0.0.1")
	}
}

// The waitlist signup warns through the warning it is given: once, however
// many forwarded requests come, and never from a trusted proxy.
func TestSignupWarnsOfUntrustedForward(t *testing.T) {
	post := func(ts *testServer, email, forwarded string) {
		t.Helper()
		req := newPost("/en/waitlist", signupForm(email))
		req.Header.Set("X-Forwarded-For", forwarded)
		if rec := ts.do(req); rec.Code != http.StatusOK {
			t.Fatalf("signup: status %d", rec.Code)
		}
	}
	direct := newTestServer(t, func(o *Options) { o.forwardWarning = &ForwardWarning{} })
	post(direct, "a@example.com", "203.0.113.5")
	post(direct, "b@example.com", "203.0.113.6")
	if n := strings.Count(direct.logs.String(), warningMarker); n != 1 {
		t.Errorf("the warning is logged %d times, want once:\n%s", n, direct.logs.String())
	}
	noAddress(t, direct.logs.String(), "203.0.113", "192.0.2.1")

	proxied := newTestServer(t, func(o *Options) {
		o.forwardWarning = &ForwardWarning{}
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	})
	post(proxied, "c@example.com", "203.0.113.7")
	if strings.Contains(proxied.logs.String(), warningMarker) {
		t.Errorf("a request from a trusted proxy is warned of:\n%s", proxied.logs.String())
	}
}

// The page and /v1 share the warning of the process: once the page logged
// it, another server of the same process logs it no more.
func TestUntrustedForwardWarningIsSharedByTheProcess(t *testing.T) {
	if UntrustedForwardWarning() != UntrustedForwardWarning() || UntrustedForwardWarning() != &processForwardWarning {
		t.Fatal("UntrustedForwardWarning does not return the warning of the process")
	}
	processForwardWarning.logged.Store(false)
	t.Cleanup(func() { processForwardWarning.logged.Store(false) })
	first, second := newTestServer(t), newTestServer(t)
	for _, ts := range []*testServer{first, second} {
		req := newPost("/en/waitlist", signupForm("shared@example.com"))
		req.Header.Set("X-Forwarded-For", "203.0.113.5")
		ts.do(req)
	}
	if n := strings.Count(first.logs.String(), warningMarker); n != 1 {
		t.Errorf("first server: the warning is logged %d times, want once", n)
	}
	if strings.Contains(second.logs.String(), warningMarker) {
		t.Error("a second server of the same process logs the warning again")
	}
}
