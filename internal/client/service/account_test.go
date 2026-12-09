package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// INV-20: the anonymous client sends no Authorization header, and every
// secret (wait token, pairing code, device token) travels in a JSON body,
// never in a path nor a query.
func TestAccountCalls(t *testing.T) {
	const waitToken = "ssw_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	const deviceID = "0190a1b2-c3d4-7e5f-8a9b-000000000002"
	started := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), "ssw_") || strings.Contains(r.URL.String(), "ssd_") || r.URL.RawQuery != "" {
			t.Errorf("a secret or a query in the URL %s", r.URL)
		}
		auth := r.Header.Get("Authorization")
		public := r.URL.Path == "/v1/accounts" || strings.HasPrefix(r.URL.Path, "/v1/pairings") && r.URL.Path != "/v1/pairings/approval"
		switch {
		case public && auth != "":
			t.Errorf("%s %s: Authorization %q on a public route", r.Method, r.URL.Path, auth)
		case !public && auth != "Bearer "+testToken:
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]string
		if r.Body != nil && r.ContentLength > 0 {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("%s %s: body: %v", r.Method, r.URL.Path, err)
			}
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/accounts":
			if body["device_name"] != "PC" || body["device_type"] != "pc" {
				t.Errorf("account body %v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(protocol.AccountResponse{PlayerID: "p", DeviceID: deviceID, DeviceName: "PC", DeviceType: "pc",
				DeviceToken: testToken, TrialStartedAt: started, TrialEndsAt: started.Add(14 * 24 * time.Hour)})
		case "POST /v1/pairings":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(protocol.PairingResponse{PairingCode: "ABCD-2345", WaitToken: waitToken, ExpiresAt: started.Add(10 * time.Minute),
				ExpiresInMS: 600000, IntervalMS: 2000})
		case "POST /v1/pairings/token":
			if body["wait_token"] != waitToken {
				t.Errorf("collect body %v", body)
			}
			_ = json.NewEncoder(w).Encode(protocol.PairingTokenResponse{Status: protocol.PairingPending})
		case "POST /v1/pairings/approval":
			if body["pairing_code"] != "ABCD-2345" {
				t.Errorf("approval body %v", body)
			}
			_ = json.NewEncoder(w).Encode(protocol.ApprovalResponse{DeviceName: "Deck", DeviceType: "steam_deck"})
		case "GET /v1/devices":
			_ = json.NewEncoder(w).Encode(protocol.DevicesResponse{Devices: []protocol.DeviceRecord{{DeviceID: deviceID, Name: "PC", Type: "pc", State: "active", CreatedAt: "2026-12-08T10:00:00Z", Current: true}}})
		case "PATCH /v1/devices/" + deviceID:
			_ = json.NewEncoder(w).Encode(protocol.DeviceRecord{DeviceID: deviceID, Name: body["name"], Type: "pc", State: "active"})
		case "DELETE /v1/devices/" + deviceID:
			_ = json.NewEncoder(w).Encode(protocol.DeviceRecord{DeviceID: deviceID, Name: "PC", Type: "pc", State: "removed"})
		default:
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 404, Code: protocol.CodeDeviceNotFound})
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	anon, err := NewAnonymous(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	acc, err := anon.CreateAccount(ctx, protocol.AccountRequest{DeviceName: "PC", DeviceType: "pc"})
	if err != nil || acc.DeviceToken != testToken || !acc.TrialStartedAt.Equal(started) {
		t.Fatalf("CreateAccount = %+v, %v", acc, err)
	}
	pr, err := anon.CreatePairing(ctx, protocol.PairingRequest{DeviceName: "Deck", DeviceType: "steam_deck"})
	if err != nil || pr.PairingCode != "ABCD-2345" || pr.WaitToken != waitToken || pr.ExpiresInMS != 600000 {
		t.Fatalf("CreatePairing = %+v, %v", pr, err)
	}
	col, err := anon.CollectPairing(ctx, waitToken)
	if err != nil || col.Status != protocol.PairingPending || col.DeviceToken != "" {
		t.Fatalf("CollectPairing = %+v, %v", col, err)
	}
	if _, err := anon.CollectPairing(ctx, ""); err == nil {
		t.Error("CollectPairing with no wait token: expected an error")
	}
	if _, err := anon.Devices(ctx); !IsCode(err, "http_401") {
		t.Errorf("Devices without a token: %v, want a 401", err)
	}

	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ap, err := c.ApprovePairing(ctx, "ABCD-2345")
	if err != nil || ap.DeviceName != "Deck" || ap.DeviceType != "steam_deck" {
		t.Fatalf("ApprovePairing = %+v, %v", ap, err)
	}
	devs, err := c.Devices(ctx)
	if err != nil || len(devs.Devices) != 1 || !devs.Devices[0].Current || devs.Devices[0].LastSeenAt != nil {
		t.Fatalf("Devices = %+v, %v", devs, err)
	}
	rec, err := c.RenameDevice(ctx, deviceID, "Portable")
	if err != nil || rec.Name != "Portable" {
		t.Fatalf("RenameDevice = %+v, %v", rec, err)
	}
	rec, err = c.RemoveDevice(ctx, deviceID)
	if err != nil || rec.State != protocol.DeviceStateRemoved {
		t.Fatalf("RemoveDevice = %+v, %v", rec, err)
	}
	if _, err := c.RemoveDevice(ctx, "0190a1b2-c3d4-7e5f-8a9b-0000000000ff"); !IsCode(err, protocol.CodeDeviceNotFound) {
		t.Errorf("RemoveDevice of an unknown id: %v", err)
	}
	if _, err := c.RenameDevice(ctx, "", "x"); err == nil {
		t.Error("RenameDevice with no id: expected an error")
	}
}

func TestNewAnonymousChecksTheURL(t *testing.T) {
	if _, err := NewAnonymous("http://sync.example", nil); err == nil {
		t.Error("plain http towards a remote host: expected an error")
	}
}
