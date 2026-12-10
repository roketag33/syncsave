package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// fakeLicenceKey is a made-up licence key: no seller ever issued it.
const fakeLicenceKey = "FAKE-KEY0-TEST-0001"

// Story 7.3: the access link comes from POST /v1/account-links without a
// body and with the device token in the Authorization header only; the
// licence key travels in the JSON body of POST /v1/licence/key (with the
// token) and of POST /v1/accounts/recovery (without one), never in a path
// nor a query; the refusals keep their code and the wait of Retry-After.
func TestAccountWebCalls(t *testing.T) {
	const linkPath = "/account/open?t=sal_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	refuse := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), fakeLicenceKey) || r.URL.RawQuery != "" {
			t.Errorf("the key or a query in the URL %s", r.URL)
		}
		auth := r.Header.Get("Authorization")
		public := r.URL.Path == "/v1/accounts/recovery"
		switch {
		case public && auth != "":
			t.Errorf("%s %s: Authorization %q on a public route", r.Method, r.URL.Path, auth)
		case !public && auth != "Bearer "+testToken:
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if refuse != "" {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			status := http.StatusNotFound
			switch refuse {
			case protocol.CodeTooManyKeyAttempts:
				status = http.StatusTooManyRequests
				w.Header().Set("Retry-After", "1800")
			case protocol.CodeLicenceKeyOtherAccount:
				status = http.StatusConflict
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: status, Code: refuse})
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/account-links":
			if len(body) != 0 || r.ContentLength > 0 {
				t.Errorf("the account link request carries a body: %q", body)
			}
			_ = json.NewEncoder(w).Encode(protocol.AccountLinkResponse{Path: linkPath, ExpiresAt: "2026-12-10T12:10:00Z"})
		case "POST /v1/licence/key":
			var req protocol.LicenceKeyRequest
			if err := json.Unmarshal(body, &req); err != nil || req.LicenceKey != fakeLicenceKey {
				t.Errorf("licence key body %q: %v", body, err)
			}
			_ = json.NewEncoder(w).Encode(protocol.LicenceKeyResponse{Outcome: protocol.KeyAttached, LicenceState: protocol.LicenceActive})
		case "POST /v1/accounts/recovery":
			var req protocol.KeyRecoveryRequest
			if err := json.Unmarshal(body, &req); err != nil || req.LicenceKey != fakeLicenceKey || req.DeviceName != "Deck" || req.DeviceType != "steam_deck" {
				t.Errorf("recovery body %q: %v", body, err)
			}
			_ = json.NewEncoder(w).Encode(protocol.KeyRecoveryResponse{
				Outcome: protocol.KeyJoined, PlayerID: "p", DeviceID: "d", DeviceName: "Deck", DeviceType: "steam_deck",
				DeviceToken: testToken, LicenceState: protocol.LicenceActive,
			})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	anon, err := NewAnonymous(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	link, err := c.AccountLink(ctx)
	if err != nil || link.Path != linkPath || link.ExpiresAt != "2026-12-10T12:10:00Z" {
		t.Errorf("account link = %+v, %v", link, err)
	}
	key, err := c.EnterLicenceKey(ctx, fakeLicenceKey)
	if err != nil || key.Outcome != protocol.KeyAttached || key.LicenceState != protocol.LicenceActive {
		t.Errorf("licence key = %+v, %v", key, err)
	}
	rec, err := anon.RecoverByKey(ctx, protocol.KeyRecoveryRequest{LicenceKey: fakeLicenceKey, DeviceName: "Deck", DeviceType: "steam_deck"})
	if err != nil || rec.Outcome != protocol.KeyJoined || rec.DeviceToken != testToken || rec.PlayerID != "p" || rec.DeviceID != "d" {
		t.Errorf("recovery = %+v, %v", rec, err)
	}

	for _, code := range []string{protocol.CodeLicenceKeyInvalid, protocol.CodeLicenceKeyOtherAccount, protocol.CodeTooManyKeyAttempts} {
		refuse = code
		_, err := c.EnterLicenceKey(ctx, fakeLicenceKey)
		if !IsCode(err, code) {
			t.Errorf("licence key refused with %s: %v", code, err)
		}
		if err != nil && (strings.Contains(err.Error(), fakeLicenceKey) || strings.Contains(err.Error(), testToken)) {
			t.Errorf("the error quotes a secret: %v", err)
		}
		_, err = anon.RecoverByKey(ctx, protocol.KeyRecoveryRequest{LicenceKey: fakeLicenceKey, DeviceName: "Deck", DeviceType: "steam_deck"})
		if !IsCode(err, code) {
			t.Errorf("recovery refused with %s: %v", code, err)
		}
		var pe *ProblemError
		if code == protocol.CodeTooManyKeyAttempts && (!errors.As(err, &pe) || pe.RetryAfter != 30*time.Minute) {
			t.Errorf("too_many_key_attempts: Retry-After not read: %v", err)
		}
	}
	refuse = protocol.CodeLicenceKeyInvalid
	if _, err := c.AccountLink(ctx); !IsCode(err, protocol.CodeLicenceKeyInvalid) {
		t.Errorf("account link refused: %v", err)
	}
}
