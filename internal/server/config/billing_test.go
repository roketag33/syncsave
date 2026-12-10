package config

import "testing"

const testDB = "postgres://u:p@db/syncsave"

// E07-REQ-46: without SYNCSAVE_BILLING_PROVIDER nothing is sold.
func TestLoadBillingDefault(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: testDB}), noFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Billing != (Billing{}) {
		t.Errorf("Billing = %+v, want empty", cfg.Billing)
	}
}

// E07-REQ-45: paddle or polar is chosen by the configuration; secrets are
// paths, never values; the files are not read by Load.
func TestLoadBilling(t *testing.T) {
	for _, provider := range []string{"paddle", " Polar "} {
		cfg, err := Load(env(map[string]string{
			EnvDatabaseURL:              testDB,
			EnvBillingProvider:          provider,
			EnvBillingAPIKeyFile:        " /run/secrets/billing_api_key ",
			EnvBillingWebhookSecretFile: "/run/secrets/billing_webhook_secret",
			EnvBillingPriceLicence:      " pri_l ",
			EnvBillingPricePreorder:     "pri_p",
			EnvBillingPriceHosting:      "pri_h",
			EnvBillingSandbox:           "true",
		}), noFile)
		if err != nil {
			t.Fatalf("Load(%q): %v", provider, err)
		}
		want := Billing{
			APIKeyFile: "/run/secrets/billing_api_key", WebhookSecretFile: "/run/secrets/billing_webhook_secret",
			PriceLicence: "pri_l", PricePreorder: "pri_p", PriceHosting: "pri_h", Sandbox: true,
		}
		if provider == "paddle" {
			want.Provider = BillingPaddle
		} else {
			want.Provider = BillingPolar
		}
		if cfg.Billing != want {
			t.Errorf("Billing = %+v, want %+v", cfg.Billing, want)
		}
	}
}

// The test provider, or any other value, cannot be configured.
func TestLoadBillingRefusesUnknownProvider(t *testing.T) {
	for _, provider := range []string{"fake", "stripe", "paddle2"} {
		if _, err := Load(env(map[string]string{EnvDatabaseURL: testDB, EnvBillingProvider: provider}), noFile); err == nil {
			t.Errorf("Load accepted provider %q", provider)
		}
	}
	if _, err := Load(env(map[string]string{EnvDatabaseURL: testDB, EnvBillingSandbox: "maybe"}), noFile); err == nil {
		t.Error("Load accepted SYNCSAVE_BILLING_SANDBOX=maybe")
	}
}
