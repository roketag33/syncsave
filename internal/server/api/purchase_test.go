package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/store"
)

// servePurchases points the env at an API whose purchases are recorded in
// its store.
func (e *env) servePurchases() {
	e.t.Helper()
	h, err := api.New(api.Options{Store: e.st, Blobs: e.blobs, Purchases: e.st})
	if err != nil {
		e.t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	e.t.Cleanup(srv.Close)
	e.srv = srv
}

// E07-REQ-47: a linked Device gets the path of the purchase page with a new
// opaque reference, valid 24 h by the Service clock; only its digest is
// kept, attached to the Player of the Device.
func TestPurchaseLink(t *testing.T) {
	e := newEnv(t, 0)
	e.servePurchases()

	before := time.Now().Add(-time.Second)
	r := e.do(http.MethodPost, "/v1/purchases", e.token, nil)
	res := decode[protocol.PurchaseResponse](t, r, http.StatusOK)
	if r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", r.header.Get("Cache-Control"))
	}
	u, err := url.Parse(res.Path)
	if err != nil || u.Path != api.BuyPath || u.Host != "" || u.Scheme != "" {
		t.Fatalf("path = %q", res.Path)
	}
	ref := u.Query().Get("ref")
	if !billing.WellFormedReference(ref) {
		t.Fatalf("reference %q is not well formed", ref)
	}
	if strings.Contains(ref, e.player) || strings.Contains(ref, e.device) {
		t.Error("the reference names the Player or the Device")
	}
	expires, err := time.Parse(time.RFC3339, res.ExpiresAt)
	if err != nil || expires.Location() != time.UTC || expires.Before(before.Add(store.PurchaseRefTTL)) || expires.After(time.Now().Add(store.PurchaseRefTTL+time.Second)) {
		t.Errorf("expires_at = %q, want 24 h from now in UTC", res.ExpiresAt)
	}
	ok, err := e.st.PurchaseRefUsable(context.Background(), billing.HashReference(ref))
	if err != nil || !ok {
		t.Errorf("PurchaseRefUsable = %v, %v", ok, err)
	}
	var player string
	digest := billing.HashReference(ref)
	if err := e.pool.QueryRow(context.Background(), `SELECT player_id::text FROM purchase_refs WHERE ref_sha256 = $1`, digest[:]).Scan(&player); err != nil || player != e.player {
		t.Errorf("reference recorded for %q (%v), want %q", player, err, e.player)
	}

	again := decode[protocol.PurchaseResponse](t, e.do(http.MethodPost, "/v1/purchases", e.token, nil), http.StatusOK)
	if again.Path == res.Path {
		t.Error("two calls gave the same reference")
	}

	problem(t, e.do(http.MethodPost, "/v1/purchases", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, e.do(http.MethodGet, "/v1/purchases", e.token, nil), http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
}

// E07-REQ-46: without a payment provider, POST /v1/purchases answers 503
// purchase_unavailable and the rest of /v1 works.
func TestPurchaseUnavailableWithoutProvider(t *testing.T) {
	e := newEnv(t, 0)
	problem(t, e.do(http.MethodPost, "/v1/purchases", e.token, nil), http.StatusServiceUnavailable, protocol.CodePurchaseUnavailable)
	if r := e.do(http.MethodGet, "/v1/saves", e.token, nil); r.status != http.StatusOK {
		t.Errorf("GET /v1/saves = %d", r.status)
	}
	if r := e.do(http.MethodGet, "/v1/device", e.token, nil); r.status != http.StatusOK {
		t.Errorf("GET /v1/device = %d", r.status)
	}
}

// E07-REQ-50: no property nor parameter of the contract names a card
// number or another means of payment.
func TestContractHasNoPaymentMeans(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/openapi/syncsave-v1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	banned := []string{"card", "iban", "bic", "cvc", "cvv", "pan", "payment_method", "account_number"}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if props, ok := x["properties"].(map[string]any); ok {
				for name := range props {
					lower := strings.ToLower(name)
					for _, b := range banned {
						if lower == b || strings.Contains(lower, b+"_") || strings.Contains(lower, "_"+b) {
							t.Errorf("property %q looks like a means of payment", name)
						}
					}
				}
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(doc)
}
