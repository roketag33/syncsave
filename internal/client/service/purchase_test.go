package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Story 7.4: the purchase link comes from POST /v1/purchases, sent without
// a body and with the device token in the Authorization header only; a 503
// is a problem with its code, and no error quotes the token.
func TestPurchase(t *testing.T) {
	const path = "/buy?ref=spr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	unavailable := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/purchases" || r.URL.RawQuery != "" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		if body, _ := io.ReadAll(r.Body); len(body) != 0 || r.ContentLength > 0 {
			t.Errorf("the request carries a body: %q", body)
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if unavailable {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(protocol.Problem{Status: 503, Code: protocol.CodePurchaseUnavailable, Title: "Service Unavailable"})
			return
		}
		_ = json.NewEncoder(w).Encode(protocol.PurchaseResponse{Path: path, ExpiresAt: "2026-12-02T12:00:00Z"})
	}))
	defer srv.Close()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Purchase(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != path || got.ExpiresAt != "2026-12-02T12:00:00Z" {
		t.Errorf("purchase = %+v", got)
	}
	unavailable = true
	_, err = c.Purchase(context.Background())
	if !IsCode(err, protocol.CodePurchaseUnavailable) {
		t.Errorf("err = %v, want purchase_unavailable", err)
	}
	if strings.Contains(err.Error(), testToken) {
		t.Errorf("the error quotes the token: %v", err)
	}
}
