package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Made-up licence keys: no seller ever issued them.
const (
	keyFree     = "FAKE-FREE-KEY0-0001"
	keyMine     = "FAKE-MINE-KEY0-0002"
	keyOther    = "FAKE-OTHR-KEY0-0003"
	keyRefunded = "FAKE-RFND-KEY0-0004"
	keyUnknown  = "FAKE-NONE-KEY0-0005"
	otherPlayer = "0190a1b2-c3d4-7e5f-8a9b-399999999999"
)

// Story 7.3: the access link to the account space is the address of the
// Service the Device is linked to joined with the path the Service gives,
// with the expiry of the Service clock; a Device not linked gets
// not_enrolled without a request.
func TestAccountLink(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.ops.AccountLink(ctx); codeOf(err) != daemon.CodeNotEnrolled {
		t.Errorf("account link before enrolment: %v, want not_enrolled", err)
	}
	if n := svc.Calls(http.MethodPost, "/v1/account-links"); n != 0 {
		t.Errorf("%d account link requests before enrolment", n)
	}

	f.enroll(svc)
	link, err := f.ops.AccountLink(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tokens := svc.AccountLinks()
	if len(tokens) != 1 || len(tokens[0]) != len("sal_")+43 {
		t.Fatalf("tokens issued: %q", tokens)
	}
	wantExpiry := svc.Now().UTC().Truncate(time.Second).Add(servicetest.AccountLinkValidity).Format(time.RFC3339)
	if want := svc.URL + "/account/open?t=" + tokens[0]; link.URL != want || link.ExpiresAt != wantExpiry {
		t.Errorf("account link = %+v; want %s expiring at %s", link, want, wantExpiry)
	}
	again, err := f.ops.AccountLink(ctx)
	if err != nil || again.URL == link.URL || len(svc.AccountLinks()) != 2 {
		t.Errorf("second account link = %+v, %v; tokens %q", again, err, svc.AccountLinks())
	}

	svc.Down()
	if _, err := f.ops.AccountLink(ctx); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("Service down: %v, want service_unreachable", err)
	}
	svc.Up()
}

// E07-REQ-71 to E07-REQ-74: a linked Device attaches a key to its account,
// read without spaces, dashes nor case; a key already attached to it
// changes nothing; a key of another account, an unknown key and a key
// refunded before it was attached are refused with their code, and no
// message quotes the key. A key empty or too long is refused here.
func TestEnterLicenceKeyLinked(t *testing.T) {
	svc := servicetest.New(t)
	svc.AddLicenceKey(keyFree, "", false)
	svc.AddLicenceKey(keyOther, otherPlayer, false)
	svc.AddLicenceKey(keyRefunded, "", true)
	f := newFixture(t)
	f.enroll(svc)
	ctx := context.Background()

	res, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: "  fake free key0 0001 \n"})
	if err != nil {
		t.Fatal(err)
	}
	want := daemon.LicenceKeyResult{
		Outcome: protocol.KeyAttached, LicenceState: protocol.LicenceActive,
		ServerURL: svc.URL, PlayerID: servicetest.PlayerID, DeviceID: servicetest.DeviceID,
	}
	if res != want {
		t.Errorf("attached = %+v, want %+v", res, want)
	}
	if p, _ := svc.LicenceKeyPlayer(keyFree); p != servicetest.PlayerID {
		t.Errorf("the key is attached to %q, want the fake Player", p)
	}
	res, err = f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: keyFree})
	if err != nil || res.Outcome != protocol.KeyAlreadyAttached || res.LicenceState != protocol.LicenceActive {
		t.Errorf("again = %+v, %v; want already_attached", res, err)
	}

	for _, c := range []struct {
		key, code, says string
	}{
		{keyOther, daemon.CodeLicenceKeyOtherAccount, "belongs to another account"},
		{keyUnknown, daemon.CodeLicenceKeyInvalid, "isn't recognized"},
		{keyRefunded, daemon.CodeLicenceKeyInvalid, "isn't recognized"},
	} {
		_, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: c.key})
		if codeOf(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("key %s: %v, want %s", c.key, err, c.code)
		}
		if err != nil && strings.Contains(err.Error(), c.key) {
			t.Errorf("the message quotes the key: %v", err)
		}
	}
	if p, _ := svc.LicenceKeyPlayer(keyOther); p != otherPlayer {
		t.Errorf("the key of another account moved to %q", p)
	}

	before := svc.Calls(http.MethodPost, "/v1/licence/key")
	for _, key := range []string{"", "  \t\n", strings.Repeat("K", protocol.MaxLicenceKeyLength+1)} {
		if _, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: key}); codeOf(err) != daemon.CodeInvalidRequest {
			t.Errorf("key of %d bytes: %v, want invalid_request", len(key), err)
		}
	}
	if n := svc.Calls(http.MethodPost, "/v1/licence/key"); n != before {
		t.Errorf("refused keys reached the Service: %d calls", n-before)
	}

	svc.Down()
	if _, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: keyFree}); codeOf(err) != daemon.CodeServiceUnreachable {
		t.Errorf("Service down: %v, want service_unreachable", err)
	}
	svc.Up()
}

// E07-REQ-69, E07-REQ-70: a Device without an account joins the account a
// key is attached to, or gets an account of its own, licence active, for a
// key attached to no one; its device token is kept as by account start. No
// log holds the key nor a token.
func TestEnterLicenceKeyRecovers(t *testing.T) {
	svc := servicetest.New(t)
	svc.AddLicenceKey(keyMine, servicetest.PlayerID, false)
	svc.AddLicenceKey(keyFree, "", false)
	ctx := context.Background()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	f := newFixture(t)
	f.logger = logger
	f.hostname = hostname("Deck")
	f.reopen()
	res, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: svc.URL + "/", DeviceType: "steam_deck", LicenceKey: keyMine})
	if err != nil {
		t.Fatal(err)
	}
	dev := lastDevice(t, svc)
	want := daemon.LicenceKeyResult{
		Outcome: protocol.KeyJoined, LicenceState: protocol.LicenceActive, ServerURL: svc.URL,
		PlayerID: servicetest.PlayerID, DeviceID: dev.ID, DeviceName: "Deck", DeviceType: protocol.DeviceTypeSteamDeck,
	}
	if res != want {
		t.Errorf("joined = %+v, want %+v", res, want)
	}
	st := f.state()
	if st.DeviceToken != dev.Token || st.DeviceID != dev.ID || st.PlayerID != servicetest.PlayerID || st.ServerURL != svc.URL {
		t.Errorf("state %s %s %s, want the new Device of the fake Player", st.ServerURL, st.DeviceID, st.PlayerID)
	}
	list, err := f.ops.Devices(ctx)
	if err != nil || len(list.Devices) != 3 {
		t.Errorf("devices after joining: %+v, %v", list, err)
	}
	if setup, err := f.ops.Setup(ctx); err != nil || !setup.SetupPending || setup.StorageNeeded {
		t.Errorf("setup after joining by key: %+v, %v, want pending without storage", setup, err)
	}

	g := newFixture(t)
	g.logger = logger
	g.reopen()
	res, err = g.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: svc.URL, DeviceName: "Laptop", LicenceKey: keyFree})
	if err != nil {
		t.Fatal(err)
	}
	dev = lastDevice(t, svc)
	if res.Outcome != protocol.KeyCreated || res.LicenceState != protocol.LicenceActive || res.PlayerID == servicetest.PlayerID ||
		res.PlayerID != dev.PlayerID || res.DeviceID != dev.ID || res.DeviceName != "Laptop" || res.DeviceType != protocol.DeviceTypePC {
		t.Errorf("created = %+v, want a new Player and %+v", res, dev)
	}
	if p, _ := svc.LicenceKeyPlayer(keyFree); p != res.PlayerID {
		t.Errorf("the key is attached to %q, want the new Player %q", p, res.PlayerID)
	}
	if st := g.state(); st.DeviceToken != dev.Token || st.PlayerID != res.PlayerID {
		t.Errorf("state %s %s, want the new account", st.DeviceID, st.PlayerID)
	}
	if setup, err := g.ops.Setup(ctx); err != nil || !setup.SetupPending || !setup.StorageNeeded {
		t.Errorf("setup after a new account by key: %+v, %v, want pending with storage", setup, err)
	}

	// Without a Service address, nor one known: invalid_server_url, before
	// any call; an unknown key links nothing.
	h := newFixture(t)
	h.logger = logger
	h.reopen()
	before := svc.Calls(http.MethodPost, "/v1/accounts/recovery")
	if _, err := h.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: keyMine}); codeOf(err) != daemon.CodeInvalidServerURL {
		t.Errorf("without a Service address: %v, want invalid_server_url", err)
	}
	if n := svc.Calls(http.MethodPost, "/v1/accounts/recovery"); n != before {
		t.Errorf("a key without a Service address reached the Service: %d calls", n-before)
	}
	if _, err := h.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: svc.URL, LicenceKey: keyUnknown}); codeOf(err) != daemon.CodeLicenceKeyInvalid {
		t.Errorf("unknown key: %v, want licence_key_invalid", err)
	}
	if h.state().Enrolled() {
		t.Error("an unknown key linked the device")
	}

	out := logs.String()
	if strings.Count(out, "account recovered by a licence key") != 2 {
		t.Errorf("the recoveries are not logged:\n%s", out)
	}
	secrets := []string{"ssd_", keyMine, keyFree, keyUnknown, strings.ReplaceAll(keyMine, "-", ""), strings.ReplaceAll(keyFree, "-", "")}
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Errorf("the logs hold %q:\n%s", s, out)
		}
	}
}

// A Device removed from its account has no account any more: its key links
// it again on the Service it knows, as a new Device.
func TestEnterLicenceKeyRemovedDevice(t *testing.T) {
	svc := servicetest.New(t)
	svc.AddLicenceKey(keyMine, servicetest.PlayerID, false)
	ctx := context.Background()
	a := newFixture(t)
	a.enroll(svc)
	b := newFixture(t)
	b.enrollToken(svc, servicetest.Token2)
	if _, err := a.ops.RemoveDevice(ctx, servicetest.DeviceID2); err != nil {
		t.Fatal(err)
	}

	res, err := b.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{LicenceKey: keyMine})
	if err != nil {
		t.Fatal(err)
	}
	dev := lastDevice(t, svc)
	if res.Outcome != protocol.KeyJoined || res.DeviceID != dev.ID || dev.ID == servicetest.DeviceID2 || res.ServerURL != svc.URL {
		t.Errorf("removed device = %+v, want a new Device %+v", res, dev)
	}
	if st := b.state(); st.DeviceToken != dev.Token || st.DeviceID != dev.ID {
		t.Errorf("state %s, want the new Device", st.DeviceID)
	}
}

// A Service that refuses too many unknown keys gives too_many_key_attempts
// with its wait; an answer without a valid device token is a service_error
// and links nothing.
func TestEnterLicenceKeyRefusals(t *testing.T) {
	answer := "limit"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/accounts/recovery" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if answer == "limit" {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.Header().Set("Retry-After", "1800")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 429, Code: protocol.CodeTooManyKeyAttempts})
			return
		}
		_ = json.NewEncoder(w).Encode(protocol.KeyRecoveryResponse{Outcome: protocol.KeyJoined, PlayerID: "p", DeviceID: "d", DeviceToken: "not-a-token"})
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t)
	ctx := context.Background()
	_, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: srv.URL, LicenceKey: keyUnknown})
	if codeOf(err) != daemon.CodeTooManyKeyAttempts || !strings.Contains(err.Error(), "try again in 30 minutes") {
		t.Errorf("too many keys: %v", err)
	}
	answer = "bad"
	if _, err := f.ops.EnterLicenceKey(ctx, daemon.LicenceKeyRequest{ServerURL: srv.URL, LicenceKey: keyUnknown}); codeOf(err) != daemon.CodeServiceError {
		t.Errorf("answer without a token: %v, want service_error", err)
	}
	if f.state().Enrolled() {
		t.Error("a refused key linked the device")
	}
}
