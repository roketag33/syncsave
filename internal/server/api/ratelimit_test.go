package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
)

// limitClock is the clock of the limits, moved by hand: no real waiting.
type limitClock struct {
	mu  sync.Mutex
	now time.Time
}

func newLimitClock() *limitClock {
	return &limitClock{now: time.Date(2031, 3, 4, 5, 0, 0, 0, time.UTC)}
}

func (c *limitClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *limitClock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// lockedBuffer collects the logs of a handler.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// limitedAPI is an API on the store and blobs of e whose limits follow
// clock, behind the trusted proxies; its logs go to the returned buffer.
func (e *env) limitedAPI(clock *limitClock, trusted ...netip.Prefix) (http.Handler, *lockedBuffer) {
	e.t.Helper()
	logs := &lockedBuffer{}
	h, err := api.New(api.Options{
		Store: e.st, Blobs: e.blobs, Now: clock.Now, TrustedProxies: trusted,
		Logger: slog.New(slog.NewJSONHandler(logs, nil)),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return h, logs
}

// serveFrom sends a request to h from the TCP peer remote, with
// X-Forwarded-For when forwarded is not empty, and v as the JSON body when
// it is not nil.
func serveFrom(t *testing.T, h http.Handler, method, path, token, remote, forwarded string, v any) response {
	t.Helper()
	var body io.Reader
	if v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, body)
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

// tooMany checks a 429 answer with its code and Retry-After in seconds.
func tooMany(t *testing.T, r response, code, retryAfter string) {
	t.Helper()
	problem(t, r, http.StatusTooManyRequests, code)
	if got := r.header.Get("Retry-After"); got != retryAfter {
		t.Errorf("Retry-After = %q, want %q", got, retryAfter)
	}
}

// E07-REQ-11: 10 wrong codes (refused with 404, 409 or 410) from one address
// in an hour, then an 11th, even valid, is refused with 429 and
// Retry-After; it is accepted an hour after the 10th; another address is
// not touched. No code, token nor address reaches the logs.
func TestAPIWrongCodesAreLimited(t *testing.T) {
	e := newEnv(t, 0)
	clock := newLimitClock()
	h, logs := e.limitedAPI(clock)
	const addr, other = "198.51.100.7:40000", "198.51.100.8:40000"
	pair := func(name string) protocol.PairingResponse {
		t.Helper()
		return decode[protocol.PairingResponse](t, serveFrom(t, h, http.MethodPost, "/v1/pairings", "", addr, "", protocol.PairingRequest{DeviceName: name}), http.StatusCreated)
	}
	approve := func(remote, code string) response {
		t.Helper()
		return serveFrom(t, h, http.MethodPost, "/v1/pairings/approval", e.token, remote, "", protocol.ApprovalRequest{PairingCode: code})
	}
	valid, reused, expired := pair("Deck"), pair("Reused"), pair("Expired")
	decode[protocol.ApprovalResponse](t, approve(addr, reused.PairingCode), http.StatusOK)
	digest := sha256.Sum256([]byte(expired.WaitToken))
	if _, err := e.pool.Exec(context.Background(), `UPDATE pairing_codes SET expires_at = $2 WHERE wait_sha256 = $1`, digest[:], time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}

	// A successful approval and a malformed body do not count.
	problem(t, serveFrom(t, h, http.MethodPost, "/v1/pairings/approval", e.token, addr, "", "not an object"), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, approve(addr, reused.PairingCode), http.StatusConflict, protocol.CodePairingCodeUsed)
	problem(t, approve(addr, expired.PairingCode), http.StatusGone, protocol.CodePairingCodeExpired)
	for i := 0; i < 8; i++ {
		wrong, _ := api.NewPairingCode()
		problem(t, approve(addr, wrong), http.StatusNotFound, protocol.CodePairingCodeInvalid)
	}
	tooMany(t, approve(addr, valid.PairingCode), protocol.CodeTooManyCodeAttempts, "3600")
	clock.Add(30 * time.Minute)
	tooMany(t, approve(addr, valid.PairingCode), protocol.CodeTooManyCodeAttempts, "1800")
	clock.Add(30*time.Minute - 1500*time.Millisecond)
	tooMany(t, approve(addr, valid.PairingCode), protocol.CodeTooManyCodeAttempts, "2")

	wrong, _ := api.NewPairingCode()
	problem(t, approve(other, wrong), http.StatusNotFound, protocol.CodePairingCodeInvalid)
	if n := e.countRows(`SELECT count(*) FROM pairing_codes WHERE approved_at IS NOT NULL`); n != 1 {
		t.Errorf("%d approved codes, want only the reused one", n)
	}

	clock.Add(1500 * time.Millisecond)
	decode[protocol.ApprovalResponse](t, approve(addr, valid.PairingCode), http.StatusOK)
	got := decode[protocol.PairingTokenResponse](t, serveFrom(t, h, http.MethodPost, "/v1/pairings/token", "", addr, "", protocol.PairingTokenRequest{WaitToken: valid.WaitToken}), http.StatusOK)
	if got.Status != protocol.PairingApproved || got.DeviceToken == "" {
		t.Fatalf("collection = %+v", got)
	}

	written := logs.String()
	if !strings.Contains(written, `"path":"/v1/pairings/approval"`) {
		t.Fatalf("no access log written: %s", written)
	}
	for _, secret := range []string{
		valid.PairingCode, strings.ReplaceAll(valid.PairingCode, "-", ""), valid.WaitToken, got.DeviceToken, e.token, "198.51.100",
	} {
		if strings.Contains(written, secret) {
			t.Errorf("the logs hold a code, a token or an address: %s", written)
		}
	}
}

// E07-REQ-12: 5 accounts created from one address in an hour, then the 6th
// is refused with 429 and Retry-After, and accepted an hour later; a
// refused creation does not count; an IPv6 /64 is one address.
func TestAPIAccountCreationsAreLimited(t *testing.T) {
	e := newEnv(t, 0)
	clock := newLimitClock()
	h, _ := e.limitedAPI(clock)
	create := func(remote, name string) response {
		t.Helper()
		return serveFrom(t, h, http.MethodPost, "/v1/accounts", "", remote, "", protocol.AccountRequest{DeviceName: name})
	}
	const addr = "203.0.113.10:5000"
	problem(t, create(addr, ""), http.StatusBadRequest, protocol.CodeInvalidRequest)
	for i := 1; i <= 5; i++ {
		decode[protocol.AccountResponse](t, create(addr, fmt.Sprintf("Device %d", i)), http.StatusCreated)
	}
	players := e.countRows(`SELECT count(*) FROM players`)
	tooMany(t, create(addr, "Sixth"), protocol.CodeTooManyAccounts, "3600")
	if n := e.countRows(`SELECT count(*) FROM players`); n != players {
		t.Errorf("%d players after a refused creation, want %d", n, players)
	}

	for i := 1; i <= 5; i++ {
		decode[protocol.AccountResponse](t, create(fmt.Sprintf("[2001:db8:1:2::%x]:5000", i), "IPv6"), http.StatusCreated)
	}
	tooMany(t, create("[2001:db8:1:2:ffff::9]:5000", "Same /64"), protocol.CodeTooManyAccounts, "3600")
	decode[protocol.AccountResponse](t, create("[2001:db8:1:3::1]:5000", "Next /64"), http.StatusCreated)

	clock.Add(time.Hour)
	decode[protocol.AccountResponse](t, create(addr, "Sixth"), http.StatusCreated)
}

// Limits behind a reverse proxy (SYNCSAVE_TRUSTED_PROXIES): X-Forwarded-For
// names the client only when the TCP peer is a trusted proxy, read from
// right to left past the trusted hops; from any other peer it is ignored.
func TestAPIClientAddressBehindTrustedProxy(t *testing.T) {
	e := newEnv(t, 0)
	clock := newLimitClock()
	h, logs := e.limitedAPI(clock, netip.MustParsePrefix("10.0.0.0/8"))
	create := func(remote, forwarded string) response {
		t.Helper()
		return serveFrom(t, h, http.MethodPost, "/v1/accounts", "", remote, forwarded, protocol.AccountRequest{DeviceName: "Behind a proxy"})
	}
	const proxy = "10.0.0.2:443"
	for i := 0; i < 5; i++ {
		decode[protocol.AccountResponse](t, create(proxy, fmt.Sprintf("198.51.100.%d, 203.0.113.5", i)), http.StatusCreated)
	}
	// The same client, whatever the spoofed entries on the left or the
	// trusted hops on the right.
	tooMany(t, create(proxy, "192.0.2.99, 203.0.113.5"), protocol.CodeTooManyAccounts, "3600")
	tooMany(t, create(proxy, "203.0.113.5, 10.0.0.7"), protocol.CodeTooManyAccounts, "3600")
	// Another client behind the same proxy, and the proxy itself without
	// the header, are other addresses.
	decode[protocol.AccountResponse](t, create(proxy, "203.0.113.6"), http.StatusCreated)
	decode[protocol.AccountResponse](t, create(proxy, ""), http.StatusCreated)

	// From an untrusted peer the header is ignored: the peer is the client.
	const direct = "192.0.2.50:5000"
	for i := 0; i < 5; i++ {
		decode[protocol.AccountResponse](t, create(direct, fmt.Sprintf("203.0.113.%d", 100+i)), http.StatusCreated)
	}
	tooMany(t, create(direct, "203.0.113.200"), protocol.CodeTooManyAccounts, "3600")
	// ...and the addresses it named were not counted.
	decode[protocol.AccountResponse](t, create(proxy, "203.0.113.100"), http.StatusCreated)

	written := logs.String()
	for _, addr := range []string{"203.0.113", "198.51.100", "192.0.2", "10.0.0"} {
		if strings.Contains(written, addr) {
			t.Errorf("the logs hold a client address: %s", written)
		}
	}
}
