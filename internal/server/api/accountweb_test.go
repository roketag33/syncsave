package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// sellKey records an unattached paid product holding key.
func (e *env) sellKey(order string, product billing.Product, key string) {
	e.t.Helper()
	ev := billing.Event{ID: "evt_" + order, Kind: billing.KindPaid, OrderID: order, Products: []billing.Product{product}, LicenceKey: key}
	if _, err := e.st.ApplyBillingEvent(context.Background(), "fake", ev); err != nil {
		e.t.Fatal(err)
	}
}

// E07-REQ-67: the account space approves a pairing code by the same rule
// as /v1.
func TestPairingMinLeftMatchesTheAccountSpace(t *testing.T) {
	if web.PairingMinLeft != api.MinApprovalLeft {
		t.Errorf("web.PairingMinLeft = %v, api.MinApprovalLeft = %v", web.PairingMinLeft, api.MinApprovalLeft)
	}
}

// E07-REQ-61: a linked Device gets the path of a single-use access link,
// valid 10 minutes, whose token names neither the Player nor the Device.
func TestAccountLinkPath(t *testing.T) {
	e := newEnv(t, 0)
	before := time.Now().Add(-time.Second)
	r := e.do(http.MethodPost, "/v1/account-links", e.token, nil)
	res := decode[protocol.AccountLinkResponse](t, r, http.StatusOK)
	u, err := url.Parse(res.Path)
	if err != nil || u.Path != web.AccountOpenPath || u.Host != "" {
		t.Fatalf("path = %q", res.Path)
	}
	token := u.Query().Get("t")
	if !web.WellFormedAccountLink(token) || strings.Contains(token, e.player) || strings.Contains(token, e.device) {
		t.Fatalf("token %q", token)
	}
	expires, err := time.Parse(time.RFC3339, res.ExpiresAt)
	if err != nil || expires.Before(before.Add(store.AccountLinkTTL)) || expires.After(time.Now().Add(store.AccountLinkTTL+time.Second)) {
		t.Errorf("expires_at = %q", res.ExpiresAt)
	}
	digest := web.HashToken(token)
	var player string
	if err := e.pool.QueryRow(context.Background(), `SELECT player_id::text FROM account_links WHERE link_sha256 = $1`, digest[:]).Scan(&player); err != nil || player != e.player {
		t.Errorf("link recorded for %q (%v)", player, err)
	}
	problem(t, e.do(http.MethodPost, "/v1/account-links", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
}

// E07-REQ-71 to E07-REQ-74: a linked Device attaches a key, written with
// spaces, dashes and lower case; again it is already attached; from another
// account it is refused with a stable code; an invented key is unknown.
func TestLicenceKeyFromALinkedDevice(t *testing.T) {
	e := newEnv(t, 0)
	e.sellKey("ord_1", billing.ProductLicence, "SYNC-KEY-0001")
	r := serveJSON(t, e, http.MethodPost, "/v1/licence/key", e.token, protocol.LicenceKeyRequest{LicenceKey: " sync key-0001 "})
	if res := decode[protocol.LicenceKeyResponse](t, r, http.StatusOK); res != (protocol.LicenceKeyResponse{Outcome: protocol.KeyAttached, LicenceState: protocol.LicenceActive}) {
		t.Errorf("attach = %+v", res)
	}
	r = serveJSON(t, e, http.MethodPost, "/v1/licence/key", e.token, protocol.LicenceKeyRequest{LicenceKey: "SYNCKEY0001"})
	if res := decode[protocol.LicenceKeyResponse](t, r, http.StatusOK); res.Outcome != protocol.KeyAlreadyAttached {
		t.Errorf("again = %+v", res)
	}
	other, _, _ := e.enroll("")
	problem(t, serveJSON(t, e, http.MethodPost, "/v1/licence/key", other, protocol.LicenceKeyRequest{LicenceKey: "SYNCKEY0001"}), http.StatusConflict, protocol.CodeLicenceKeyOtherAccount)
	p := problem(t, serveJSON(t, e, http.MethodPost, "/v1/licence/key", other, protocol.LicenceKeyRequest{LicenceKey: "INVENTED"}), http.StatusNotFound, protocol.CodeLicenceKeyInvalid)
	if strings.Contains(p.Detail, "INVENTED") {
		t.Errorf("the detail echoes the key: %q", p.Detail)
	}
	problem(t, serveJSON(t, e, http.MethodPost, "/v1/licence/key", "", protocol.LicenceKeyRequest{LicenceKey: "SYNCKEY0001"}), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
}

// E07-REQ-69, E07-REQ-70: a Device without an account joins the account of
// an attached key, and creates an active account without a trial with the
// key of a preorder; its token works on /v1.
func TestRecoveryByKey(t *testing.T) {
	e := newEnv(t, 0)
	e.sellKey("ord_l", billing.ProductLicence, "LIC-1")
	serveJSON(t, e, http.MethodPost, "/v1/licence/key", e.token, protocol.LicenceKeyRequest{LicenceKey: "LIC-1"})
	r := serveJSON(t, e, http.MethodPost, "/v1/accounts/recovery", "", protocol.KeyRecoveryRequest{LicenceKey: "lic1", DeviceName: "Deck", DeviceType: "steam_deck"})
	joined := decode[protocol.KeyRecoveryResponse](t, r, http.StatusOK)
	if joined.Outcome != protocol.KeyJoined || joined.PlayerID != e.player || joined.DeviceName != "Deck" || joined.DeviceType != "steam_deck" {
		t.Errorf("joined = %+v", joined)
	}
	if r := e.do(http.MethodGet, "/v1/device", joined.DeviceToken, nil); r.status != http.StatusOK {
		t.Errorf("the token of the recovered device: %d", r.status)
	}

	e.sellKey("ord_p", billing.ProductPreorder, "PRE-1")
	r = serveJSON(t, e, http.MethodPost, "/v1/accounts/recovery", "", protocol.KeyRecoveryRequest{LicenceKey: "PRE-1", DeviceName: "New PC"})
	created := decode[protocol.KeyRecoveryResponse](t, r, http.StatusOK)
	if created.Outcome != protocol.KeyCreated || created.PlayerID == e.player || created.LicenceState != protocol.LicenceActive || created.DeviceType != "pc" {
		t.Errorf("created = %+v", created)
	}
	var trial *time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT trial_started_at FROM players WHERE id = $1`, created.PlayerID).Scan(&trial); err != nil || trial != nil {
		t.Errorf("trial_started_at = %v, %v; want none", trial, err)
	}
	problem(t, serveJSON(t, e, http.MethodPost, "/v1/accounts/recovery", "", protocol.KeyRecoveryRequest{LicenceKey: "NOPE", DeviceName: "X"}), http.StatusNotFound, protocol.CodeLicenceKeyInvalid)
	problem(t, serveJSON(t, e, http.MethodPost, "/v1/accounts/recovery", "", protocol.KeyRecoveryRequest{LicenceKey: "PRE-1", DeviceName: "Web", DeviceType: "web"}), http.StatusBadRequest, protocol.CodeInvalidRequest)
}

// E07-REQ-75: 10 unknown keys from one address in an hour, mixing the
// linked and the public routes, then an 11th, even known, is refused with
// 429 and Retry-After; it is accepted an hour later. A known key does not
// count.
func TestUnknownKeysAreLimited(t *testing.T) {
	e := newEnv(t, 0)
	e.sellKey("ord_k", billing.ProductLicence, "GOOD-KEY")
	clock := newLimitClock()
	h, _ := e.limitedAPI(clock)
	const from = "198.51.100.7:1234"
	for i := 0; i < 10; i++ {
		var r response
		if i%2 == 0 {
			r = serveFrom(t, h, http.MethodPost, "/v1/licence/key", e.token, from, "", protocol.LicenceKeyRequest{LicenceKey: "WRONG"})
		} else {
			r = serveFrom(t, h, http.MethodPost, "/v1/accounts/recovery", "", from, "", protocol.KeyRecoveryRequest{LicenceKey: "WRONG", DeviceName: "X"})
		}
		problem(t, r, http.StatusNotFound, protocol.CodeLicenceKeyInvalid)
		clock.Add(time.Minute)
	}
	tooMany(t, serveFrom(t, h, http.MethodPost, "/v1/licence/key", e.token, from, "", protocol.LicenceKeyRequest{LicenceKey: "GOOD-KEY"}), protocol.CodeTooManyKeyAttempts, "3540")
	if r := serveFrom(t, h, http.MethodPost, "/v1/licence/key", e.token, "203.0.113.9:1", "", protocol.LicenceKeyRequest{LicenceKey: "GOOD-KEY"}); r.status != http.StatusOK {
		t.Errorf("another address: %d %s", r.status, r.body)
	}
	clock.Add(time.Hour)
	if r := serveFrom(t, h, http.MethodPost, "/v1/licence/key", e.token, from, "", protocol.LicenceKeyRequest{LicenceKey: "GOOD-KEY"}); r.status != http.StatusOK {
		t.Errorf("an hour later: %d %s", r.status, r.body)
	}
}

// E07-REQ-12, E07-REQ-69: an address at the limit of account creations
// still joins an account by an attached key; only a creation is refused,
// and nothing is created.
func TestRecoveryJoinsAtTheCreationLimit(t *testing.T) {
	e := newEnv(t, 0)
	e.sellKey("ord_l", billing.ProductLicence, "LIC-JOIN")
	serveJSON(t, e, http.MethodPost, "/v1/licence/key", e.token, protocol.LicenceKeyRequest{LicenceKey: "LIC-JOIN"})
	e.sellKey("ord_p", billing.ProductPreorder, "PRE-LIMIT")
	clock := newLimitClock()
	h, _ := e.limitedAPI(clock)
	const from = "203.0.113.40:5000"
	for i := 1; i <= 5; i++ {
		decode[protocol.AccountResponse](t, serveFrom(t, h, http.MethodPost, "/v1/accounts", "", from, "", protocol.AccountRequest{DeviceName: fmt.Sprintf("Device %d", i)}), http.StatusCreated)
	}
	r := serveFrom(t, h, http.MethodPost, "/v1/accounts/recovery", "", from, "", protocol.KeyRecoveryRequest{LicenceKey: "LIC-JOIN", DeviceName: "Deck"})
	if joined := decode[protocol.KeyRecoveryResponse](t, r, http.StatusOK); joined.Outcome != protocol.KeyJoined || joined.PlayerID != e.player {
		t.Errorf("join at the limit = %+v", joined)
	}
	players := e.countRows(`SELECT count(*) FROM players`)
	tooMany(t, serveFrom(t, h, http.MethodPost, "/v1/accounts/recovery", "", from, "", protocol.KeyRecoveryRequest{LicenceKey: "PRE-LIMIT", DeviceName: "New"}), protocol.CodeTooManyAccounts, "3600")
	if n := e.countRows(`SELECT count(*) FROM players`); n != players {
		t.Errorf("%d players after a refused creation, want %d", n, players)
	}
}

// The web account space and /v1 share one limiter of the keys.
func TestKeyLimiterIsShared(t *testing.T) {
	e := newEnv(t, 0)
	clock := newLimitClock()
	shared := web.NewAttemptLimiter(0, clock.Now)
	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, Now: clock.Now, KeyAttempts: shared})
	if err != nil {
		t.Fatal(err)
	}
	key := web.ClientKey(web.ClientIP(&http.Request{RemoteAddr: "198.51.100.8:1"}, nil))
	for i := 0; i < 10; i++ {
		if ok, _ := shared.Admit(key); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
		shared.Done(key, true)
	}
	tooMany(t, serveFrom(t, h, http.MethodPost, "/v1/licence/key", e.token, "198.51.100.8:1", "", protocol.LicenceKeyRequest{LicenceKey: "X"}), protocol.CodeTooManyKeyAttempts, "3600")
}

func serveJSON(t *testing.T, e *env, method, path, token string, v any) response {
	t.Helper()
	return serveFrom(t, e.srv.Config.Handler, method, path, token, "192.0.2.1:1", "", v)
}
