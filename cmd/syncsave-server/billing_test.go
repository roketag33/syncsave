package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/pgtest"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

const (
	testAPIKey = "test-api-key-value"
	testSecret = "test-webhook-secret-value"
)

func secretFiles(files map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		v, ok := files[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(v), nil
	}
}

// E07-REQ-45, E07-REQ-46: the configuration chooses paddle or polar; no
// provider, an unreadable or empty secret or a missing product id turns the
// purchase off without stopping the Service, and the log never quotes a
// secret.
func TestBillingProvider(t *testing.T) {
	files := secretFiles(map[string]string{"/run/secrets/key": testAPIKey + "\n", "/run/secrets/hook": " " + testSecret, "/run/secrets/empty": "  \n"})
	full := config.Billing{APIKeyFile: "/run/secrets/key", WebhookSecretFile: "/run/secrets/hook", PriceLicence: "pri_l", PriceHosting: "pri_h"}
	for _, name := range []string{config.BillingPaddle, config.BillingPolar} {
		var logs bytes.Buffer
		cfg := full
		cfg.Provider = name
		p := billingProvider(cfg, files, slog.New(slog.NewJSONHandler(&logs, nil)))
		if p == nil || p.Name() != name {
			t.Fatalf("%s: provider = %v; logs %s", name, p, logs.String())
		}
	}
	for _, c := range []struct {
		name string
		edit func(*config.Billing)
	}{
		{"no provider", func(b *config.Billing) { b.Provider = "" }},
		{"no key file", func(b *config.Billing) { b.APIKeyFile = "" }},
		{"unreadable key", func(b *config.Billing) { b.APIKeyFile = "/run/secrets/missing" }},
		{"empty secret", func(b *config.Billing) { b.WebhookSecretFile = "/run/secrets/empty" }},
		{"no licence price", func(b *config.Billing) { b.PriceLicence = "" }},
		{"no hosting price", func(b *config.Billing) { b.PriceHosting = "" }},
	} {
		t.Run(c.name, func(t *testing.T) {
			var logs bytes.Buffer
			cfg := full
			cfg.Provider = config.BillingPaddle
			c.edit(&cfg)
			if p := billingProvider(cfg, files, slog.New(slog.NewJSONHandler(&logs, nil))); p != nil {
				t.Errorf("provider %s built", p.Name())
			}
			if !strings.Contains(logs.String(), "purchase disabled") {
				t.Errorf("logs lack the cause: %s", logs.String())
			}
			if strings.Contains(logs.String(), testAPIKey) || strings.Contains(logs.String(), testSecret) {
				t.Error("a secret reached the logs")
			}
		})
	}
}

// The webhooks are served outside /v1, without the body limit nor the
// cross-origin protection of the page; without a provider they do not
// exist.
func TestRootHandlerRoutesTheWebhooks(t *testing.T) {
	sync, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "page")
	})
	hook := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "webhook") })

	req := httptest.NewRequest(http.MethodPost, billing.WebhookPath, strings.NewReader("{}"))
	req.Header.Set("Origin", "https://provider.example.test")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	rootHandler(sync, page, hook).ServeHTTP(rec, req)
	if rec.Body.String() != "webhook" {
		t.Errorf("with a provider: %q", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	rootHandler(sync, page, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, billing.WebhookPath, nil))
	if rec.Body.String() != "page" {
		t.Errorf("without a provider: %q", rec.Body.String())
	}
}

// E07-REQ-58, OKR-7: admin stats prints the licences paid, the preorders,
// the years of the hosted option and the refunds, each counted once.
func TestAdminStats(t *testing.T) {
	dbURL := pgtest.NewDatabase(t)
	t.Setenv("SYNCSAVE_DATABASE_URL", dbURL)
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	t.Setenv("SYNCSAVE_BILLING_PROVIDER", "")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "stats"}, &stdout, &stderr); code != 0 {
		t.Fatalf("empty: exit code %d; stderr %s", code, stderr.String())
	}
	if stdout.String() != "licences_paid: 0\npreorders_paid: 0\nhosting_years_paid: 0\nrefunds: 0\npreorders_converted: 0\n" {
		t.Errorf("empty: %q", stdout.String())
	}

	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	events := []billing.Event{
		{ID: "e1", Kind: billing.KindPaid, OrderID: "o1", Products: []billing.Product{billing.ProductLicence}, LicenceKey: "K-1"},
		{ID: "e2", Kind: billing.KindPaid, OrderID: "o2", Products: []billing.Product{billing.ProductLicence}, LicenceKey: "K-2"},
		{ID: "e3", Kind: billing.KindPaid, OrderID: "o3", Products: []billing.Product{billing.ProductPreorder}, LicenceKey: "K-3"},
		{ID: "e4", Kind: billing.KindPaid, OrderID: "o4", SubscriptionID: "s1", Products: []billing.Product{billing.ProductHosting}},
		{ID: "e5", Kind: billing.KindRefund, OrderID: "o2"},
		{ID: "e5", Kind: billing.KindRefund, OrderID: "o2"},
		{ID: "e1", Kind: billing.KindPaid, OrderID: "o1", Products: []billing.Product{billing.ProductLicence}, LicenceKey: "K-1"},
	}
	for _, ev := range events {
		if _, err := st.ApplyBillingEvent(ctx, "paddle", ev); err != nil {
			t.Fatalf("ApplyBillingEvent %s: %v", ev.ID, err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "stats"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	if stdout.String() != "licences_paid: 2\npreorders_paid: 1\nhosting_years_paid: 1\nrefunds: 1\npreorders_converted: 0\n" {
		t.Errorf("stats: %q", stdout.String())
	}

	// E07-REQ-78: two preorders converted by their keys (story 7.3).
	if _, err := st.ApplyBillingEvent(ctx, "paddle", billing.Event{ID: "e6", Kind: billing.KindPaid, OrderID: "o6", Products: []billing.Product{billing.ProductPreorder}, LicenceKey: "K-4"}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"K-3", "K-4"} {
		digest := sha256.Sum256([]byte(fmt.Sprintf("ssd_stats_%d", i)))
		if _, err := st.RecoverByKey(ctx, key, store.NewAccount{Name: "PC", TokenSHA256: digest[:]}); err != nil {
			t.Fatalf("RecoverByKey %s: %v", key, err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "stats"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	if stdout.String() != "licences_paid: 2\npreorders_paid: 2\nhosting_years_paid: 1\nrefunds: 1\npreorders_converted: 2\n" {
		t.Errorf("stats after two conversions: %q", stdout.String())
	}
	if code := run([]string{"admin", "stats", "extra"}, &stdout, &stderr); code != 2 {
		t.Errorf("extra argument: exit code %d, want 2", code)
	}
}

// Story 1.2: the preorders open only with both preorder ids; the provider
// refuses a preorder id shared with another product.
func TestPreordersOpen(t *testing.T) {
	full := config.Billing{PriceLicence: "pri_l", PriceHosting: "pri_h", PricePreorder: "pri_p", PricePreorderHosted: "pri_ph"}
	if !preordersOpen(full) {
		t.Error("both preorder ids: preorders closed")
	}
	for _, edit := range []func(*config.Billing){
		func(b *config.Billing) { b.PricePreorder = "" },
		func(b *config.Billing) { b.PricePreorderHosted = "" },
	} {
		cfg := full
		edit(&cfg)
		if preordersOpen(cfg) {
			t.Errorf("%+v: preorders open with one preorder id", cfg)
		}
	}
	files := secretFiles(map[string]string{"/run/secrets/key": testAPIKey, "/run/secrets/hook": testSecret})
	cfg := full
	cfg.Provider, cfg.APIKeyFile, cfg.WebhookSecretFile = config.BillingPolar, "/run/secrets/key", "/run/secrets/hook"
	if p := billingProvider(cfg, files, slog.New(slog.NewJSONHandler(io.Discard, nil))); p == nil {
		t.Fatal("polar with both preorder ids not built")
	}
	cfg.PricePreorderHosted = cfg.PricePreorder
	if p := billingProvider(cfg, files, slog.New(slog.NewJSONHandler(io.Discard, nil))); p != nil {
		t.Error("two preorders sharing one id accepted")
	}
}

// E01-REQ-18: the amounts of the configuration replace the decided ones,
// one by one.
func TestPagePricing(t *testing.T) {
	if got := pagePricing(config.Prices{}); got != web.DefaultPricing {
		t.Errorf("no amount: %+v, want %+v", got, web.DefaultPricing)
	}
	got := pagePricing(config.Prices{HostedPreorder: 25, HostedYearly: 13})
	want := web.DefaultPricing
	want.HostedPreorder, want.HostedYearly = 25, 13
	if got != want {
		t.Errorf("pricing = %+v, want %+v", got, want)
	}
}
