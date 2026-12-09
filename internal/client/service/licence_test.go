package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// AD-15: the licence token comes in the body of GET /v1/licence, with the
// device token in the Authorization header only; a 503 is a problem with
// its code, and no error quotes a token.
func TestLicence(t *testing.T) {
	const token = "sslt1.cGF5bG9hZA.c2ln"
	unavailable := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/licence" || r.URL.RawQuery != "" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if unavailable {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 503, Code: protocol.CodeLicenceUnavailable, Title: "Service Unavailable"})
			return
		}
		_ = json.NewEncoder(w).Encode(protocol.LicenceResponse{Token: token, Licence: protocol.LicenceClaims{
			Format: protocol.LicenceTokenFormat, PlayerID: "p", DeviceID: "d", LicenceState: protocol.LicenceTrial,
			IssuedAt: "2026-12-01T10:00:00Z", ExpiresAt: "2026-12-31T10:00:00Z",
		}})
	}))
	defer srv.Close()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Licence(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != token || got.Licence.DeviceID != "d" || got.Licence.LicenceState != protocol.LicenceTrial {
		t.Errorf("licence = %+v", got)
	}
	unavailable = true
	_, err = c.Licence(context.Background())
	if !IsCode(err, protocol.CodeLicenceUnavailable) {
		t.Errorf("err = %v, want licence_unavailable", err)
	}
	if strings.Contains(err.Error(), testToken) || strings.Contains(err.Error(), "sslt1.") {
		t.Errorf("the error quotes a token: %v", err)
	}
}
