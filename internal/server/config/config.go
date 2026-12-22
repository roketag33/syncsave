// Package config reads the Service configuration from SYNCSAVE_* environment
// variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// Environment variable names.
const (
	EnvDatabaseURL     = "SYNCSAVE_DATABASE_URL"
	EnvDatabaseURLFile = "SYNCSAVE_DATABASE_URL_FILE"
	EnvHTTPAddr        = "SYNCSAVE_HTTP_ADDR"
	EnvPublicURL       = "SYNCSAVE_PUBLIC_URL"
	EnvContactEmail    = "SYNCSAVE_CONTACT_EMAIL"
	EnvBlobDir         = "SYNCSAVE_BLOB_DIR"
	EnvMaxVersionBytes = "SYNCSAVE_MAX_VERSION_BYTES"
	// Legal notice (E01-REQ-59): empty values show a "to be provided"
	// placeholder on the page.
	EnvPublisherName   = "SYNCSAVE_PUBLISHER_NAME"
	EnvHostingProvider = "SYNCSAVE_HOSTING_PROVIDER"
	// Waitlist protection (E01-REQ-54).
	EnvSignupLimitPerHour = "SYNCSAVE_SIGNUP_LIMIT_PER_HOUR"
	EnvTrustedProxies     = "SYNCSAVE_TRUSTED_PROXIES"
	// Licence signing key (AD-15): the path of a Docker secret, never the
	// key itself.
	EnvLicenceKeyFile = "SYNCSAVE_LICENCE_KEY_FILE"

	// File of the key that seals the storage credentials of the Players
	// (E08-REQ-06, E08-REQ-07): standard base64 of 32 bytes, a Docker
	// secret.
	EnvStorageKeyFile = "SYNCSAVE_STORAGE_KEY_FILE"
	// The OAuth application of the publisher at Google (story 8.2): without
	// both, or without the storage key, Google Drive is hidden (E08-REQ-47).
	// The secret comes from a file only, never from the environment.
	EnvGoogleClientID         = "SYNCSAVE_GOOGLE_CLIENT_ID"
	EnvGoogleClientSecretFile = "SYNCSAVE_GOOGLE_CLIENT_SECRET_FILE"
	// Signed client binaries (story 4.1, AD-24).
	EnvReleasesDir = "SYNCSAVE_RELEASES_DIR"
	// Announcement of the download page (story 4.7): true, false or empty.
	EnvDownloadPublic = "SYNCSAVE_DOWNLOAD_PUBLIC"

	// Payment provider (story 7.4, AD-15): paddle, polar or empty (no
	// purchase). Its API key and webhook secret are Docker secrets, given by
	// their path; the ids of the products are the price ids at Paddle and
	// the product ids at Polar.
	EnvBillingProvider          = "SYNCSAVE_BILLING_PROVIDER"
	EnvBillingAPIKeyFile        = "SYNCSAVE_BILLING_API_KEY_FILE"
	EnvBillingWebhookSecretFile = "SYNCSAVE_BILLING_WEBHOOK_SECRET_FILE"
	EnvBillingPriceLicence      = "SYNCSAVE_BILLING_PRICE_LICENCE"
	EnvBillingPricePreorder     = "SYNCSAVE_BILLING_PRICE_PREORDER"
	EnvBillingPriceHosting      = "SYNCSAVE_BILLING_PRICE_HOSTING"
	EnvBillingSandbox           = "SYNCSAVE_BILLING_SANDBOX"
	// Id of the preorder of the licence with one year of the hosted option
	// (story 1.2); the preorders open only when it and
	// SYNCSAVE_BILLING_PRICE_PREORDER are both set.
	EnvBillingPricePreorderHosted = "SYNCSAVE_BILLING_PRICE_PREORDER_HOSTED"

	// Amounts shown by the page, in whole euros (E01-REQ-18), each optional:
	// unset keeps the amount decided on 2026-12-07. They must match the
	// prices of the products at the provider, by hand.
	EnvPriceLicencePreorder = "SYNCSAVE_PRICE_LICENCE_PREORDER"
	EnvPriceLicenceLaunch   = "SYNCSAVE_PRICE_LICENCE_LAUNCH"
	EnvPriceHostedPreorder  = "SYNCSAVE_PRICE_HOSTED_PREORDER"
	EnvPriceHostedLaunch    = "SYNCSAVE_PRICE_HOSTED_LAUNCH"
	EnvPriceHostedYearly    = "SYNCSAVE_PRICE_HOSTED_YEARLY"

	// DSNs of the two GlitchTip projects (story 2.4, AD-21, OQ-28): the
	// errors of the Service go to syncsave-server, the errors the clients
	// send to the relay go to syncsave-clients. Each one is optional: empty,
	// nothing is sent to its project. No client ever receives a DSN.
	EnvGlitchTipServerDSN  = "SYNCSAVE_GLITCHTIP_SERVER_DSN"
	EnvGlitchTipClientsDSN = "SYNCSAVE_GLITCHTIP_CLIENTS_DSN"
)

// MaxPriceEUR is the highest amount accepted by a SYNCSAVE_PRICE_*
// variable: the bound of the price seen that a webhook may carry back.
const MaxPriceEUR = 10000

// DefaultHTTPAddr is the listen address used when SYNCSAVE_HTTP_ADDR is unset.
const DefaultHTTPAddr = ":8080"

// DefaultMaxVersionBytes caps a Version when SYNCSAVE_MAX_VERSION_BYTES is
// unset: 512 MiB (AD-11).
const DefaultMaxVersionBytes int64 = 512 << 20

// DefaultSignupLimitPerHour caps the waitlist signups of one client address
// per hour when SYNCSAVE_SIGNUP_LIMIT_PER_HOUR is unset: high enough for a
// shared connection (E01-REQ-54).
const DefaultSignupLimitPerHour = 20

// MaxSignupLimitPerHour is the highest accepted SYNCSAVE_SIGNUP_LIMIT_PER_HOUR.
const MaxSignupLimitPerHour = 1_000_000

// Config is the Service configuration.
type Config struct {
	// DatabaseURL is the Postgres connection string.
	DatabaseURL string
	// HTTPAddr is the address the HTTP server listens on.
	HTTPAddr string
	// PublicURL is the public base URL of the page, without trailing slash.
	// Optional: it is the base of the share link.
	PublicURL string
	// ContactEmail is shown on the contact page. Optional.
	ContactEmail string
	// BlobDir is the folder of the Version archives (file driver of the
	// BlobStore). Optional: empty disables the /v1 API (503 sync_disabled).
	BlobDir string
	// MaxVersionBytes caps a Version: compressed archive and sum of the file
	// sizes.
	MaxVersionBytes int64
	// PublisherName and HostingProvider fill the legal notice. Optional: the
	// page shows a "to be provided" placeholder for each missing value.
	PublisherName   string
	HostingProvider string
	// SignupLimitPerHour caps the waitlist signups of one client address per
	// hour.
	SignupLimitPerHour int
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed. Empty: the client address is always the TCP peer.
	TrustedProxies []netip.Prefix
	// LicenceKeyFile is the path of the licence signing key, a PKCS#8 PEM
	// Ed25519 key mounted as a Docker secret. Optional here: "serve"
	// requires it, the admin commands do not.
	LicenceKeyFile string

	// StorageKeyFile is the path of the key file that seals the storage
	// credentials of the Players, trimmed. Optional: empty disables the
	// storage of the Players (GET and PUT /v1/storage answer 503). Load
	// does not read the file: an unreadable key must not stop the Service.
	StorageKeyFile string
	// GoogleClientID and GoogleClientSecretFile are the OAuth application at
	// Google; either empty hides Google Drive.
	GoogleClientID         string
	GoogleClientSecretFile string
	// ReleasesDir is the folder of the signed client binaries, written by
	// release-tool sign and mounted read-only (story 4.1). Optional: empty
	// publishes nothing (404 release_not_found on /v1/releases).
	ReleasesDir string
	// DownloadPublic announces the download page: the home page links to it
	// and search engines may index it. False: the page exists at its address
	// only (E04-REQ-117 to E04-REQ-120).
	DownloadPublic bool

	// Billing configures the payment provider (story 7.4). Its Provider
	// empty: nothing is sold, and everything else works (E07-REQ-46).
	Billing Billing

	// Prices are the amounts the page shows (E01-REQ-18); a zero amount
	// keeps the default of the page.
	Prices Prices

	// GlitchTipServerDSN and GlitchTipClientsDSN are the DSNs of the
	// GlitchTip projects syncsave-server and syncsave-clients, trimmed.
	// Optional: empty sends nothing to the project (E02-REQ-65). Load does
	// not check them: an invalid DSN only turns its reporting off.
	GlitchTipServerDSN  string
	GlitchTipClientsDSN string
}

// Prices are the amounts of the page in whole euros, each from 1 to
// MaxPriceEUR, or 0 when its variable is unset.
type Prices struct {
	LicencePreorder int
	LicenceLaunch   int
	HostedPreorder  int
	HostedLaunch    int
	HostedYearly    int
}

// Billing providers accepted by SYNCSAVE_BILLING_PROVIDER. No other value,
// a test provider included, can be configured.
const (
	BillingPaddle = "paddle"
	BillingPolar  = "polar"
)

// Billing is the configuration of the payment provider. Load reads no
// secret file: an unreadable secret must only turn the purchase off.
type Billing struct {
	// Provider is paddle, polar or empty.
	Provider string
	// APIKeyFile and WebhookSecretFile are the paths of the Docker secrets
	// of the provider.
	APIKeyFile        string
	WebhookSecretFile string
	// PriceLicence, PricePreorder and PriceHosting are the ids of the
	// products at the provider; PricePreorder may be empty.
	PriceLicence  string
	PricePreorder string
	PriceHosting  string
	// PricePreorderHosted is the id of the preorder of the licence with one
	// year of the hosted option; it may be empty.
	PricePreorderHosted string
	// Sandbox uses the sandbox of the provider.
	Sandbox bool
}

// Load reads the configuration. getenv and readFile are usually os.Getenv and
// os.ReadFile.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	cfg := Config{
		HTTPAddr:        HTTPAddr(getenv),
		ContactEmail:    strings.TrimSpace(getenv(EnvContactEmail)),
		PublisherName:   strings.TrimSpace(getenv(EnvPublisherName)),
		HostingProvider: strings.TrimSpace(getenv(EnvHostingProvider)),
	}

	dbURL := strings.TrimSpace(getenv(EnvDatabaseURL))
	dbFile := strings.TrimSpace(getenv(EnvDatabaseURLFile))
	switch {
	case dbURL != "" && dbFile != "":
		return Config{}, fmt.Errorf("set only one of %s and %s", EnvDatabaseURL, EnvDatabaseURLFile)
	case dbFile != "":
		b, err := readFile(dbFile)
		if err != nil {
			return Config{}, fmt.Errorf("read %s: %w", EnvDatabaseURLFile, err)
		}
		dbURL = strings.TrimSpace(string(b))
		if dbURL == "" {
			return Config{}, fmt.Errorf("%s points to an empty file", EnvDatabaseURLFile)
		}
	case dbURL == "":
		return Config{}, fmt.Errorf("%s or %s is required", EnvDatabaseURL, EnvDatabaseURLFile)
	}
	cfg.DatabaseURL = dbURL

	if raw := strings.TrimSpace(getenv(EnvPublicURL)); raw != "" {
		public, err := parsePublicURL(raw)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvPublicURL, err)
		}
		cfg.PublicURL = public
	}

	if dir := strings.TrimSpace(getenv(EnvBlobDir)); dir != "" {
		if !filepath.IsAbs(dir) {
			return Config{}, fmt.Errorf("%s must be an absolute path", EnvBlobDir)
		}
		cfg.BlobDir = filepath.Clean(dir)
	}

	cfg.MaxVersionBytes = DefaultMaxVersionBytes
	if raw := strings.TrimSpace(getenv(EnvMaxVersionBytes)); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("%s must be a positive number of bytes", EnvMaxVersionBytes)
		}
		cfg.MaxVersionBytes = n
	}

	cfg.SignupLimitPerHour = DefaultSignupLimitPerHour
	if raw := strings.TrimSpace(getenv(EnvSignupLimitPerHour)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxSignupLimitPerHour {
			return Config{}, fmt.Errorf("%s must be a whole number from 1 to %d", EnvSignupLimitPerHour, MaxSignupLimitPerHour)
		}
		cfg.SignupLimitPerHour = n
	}

	if raw := strings.TrimSpace(getenv(EnvTrustedProxies)); raw != "" {
		proxies, err := parseTrustedProxies(raw)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvTrustedProxies, err)
		}
		cfg.TrustedProxies = proxies
	}

	cfg.LicenceKeyFile = strings.TrimSpace(getenv(EnvLicenceKeyFile))
	cfg.StorageKeyFile = strings.TrimSpace(getenv(EnvStorageKeyFile))
	cfg.GoogleClientID = strings.TrimSpace(getenv(EnvGoogleClientID))
	cfg.GoogleClientSecretFile = strings.TrimSpace(getenv(EnvGoogleClientSecretFile))
	if dir := strings.TrimSpace(getenv(EnvReleasesDir)); dir != "" {
		if !filepath.IsAbs(dir) {
			return Config{}, fmt.Errorf("%s must be an absolute path", EnvReleasesDir)
		}
		cfg.ReleasesDir = filepath.Clean(dir)
	}
	// Strict: a typing mistake must neither announce the page nor keep it
	// hidden without a word.
	switch strings.TrimSpace(getenv(EnvDownloadPublic)) {
	case "", "false":
	case "true":
		cfg.DownloadPublic = true
	default:
		return Config{}, fmt.Errorf("%s must be true, false or empty", EnvDownloadPublic)
	}

	billing, err := loadBilling(getenv)
	if err != nil {
		return Config{}, err
	}
	cfg.Billing = billing

	prices, err := loadPrices(getenv)
	if err != nil {
		return Config{}, err
	}
	cfg.Prices = prices
	cfg.GlitchTipServerDSN = strings.TrimSpace(getenv(EnvGlitchTipServerDSN))
	cfg.GlitchTipClientsDSN = strings.TrimSpace(getenv(EnvGlitchTipClientsDSN))

	return cfg, nil
}

// loadPrices reads the amounts of the page. An amount that is not a whole
// number from 1 to MaxPriceEUR is an error, so that a typing mistake shows
// at start rather than on the page.
func loadPrices(getenv func(string) string) (Prices, error) {
	var p Prices
	for _, v := range []struct {
		env string
		dst *int
	}{
		{EnvPriceLicencePreorder, &p.LicencePreorder},
		{EnvPriceLicenceLaunch, &p.LicenceLaunch},
		{EnvPriceHostedPreorder, &p.HostedPreorder},
		{EnvPriceHostedLaunch, &p.HostedLaunch},
		{EnvPriceHostedYearly, &p.HostedYearly},
	} {
		raw := strings.TrimSpace(getenv(v.env))
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxPriceEUR {
			return Prices{}, fmt.Errorf("%s must be a whole number of euros from 1 to %d", v.env, MaxPriceEUR)
		}
		*v.dst = n
	}
	return p, nil
}

// parseTrustedProxies reads a comma-separated list of IP addresses or CIDR
// prefixes. A single address becomes a /32 or /128 prefix; IPv4-mapped IPv6
// entries become IPv4 prefixes, as client addresses are compared unmapped.
// Any invalid entry, an empty one included, is an error.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		entry := strings.TrimSpace(item)
		var p netip.Prefix
		if strings.Contains(entry, "/") {
			parsed, err := netip.ParsePrefix(entry)
			if err != nil {
				return nil, fmt.Errorf("%q is not an IP address or a CIDR prefix", entry)
			}
			p = parsed
		} else {
			addr, err := netip.ParseAddr(entry)
			if err != nil || addr.Zone() != "" {
				return nil, fmt.Errorf("%q is not an IP address or a CIDR prefix", entry)
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// HTTPAddr returns the HTTP listen address from the environment, or the
// default.
func HTTPAddr(getenv func(string) string) string {
	if addr := strings.TrimSpace(getenv(EnvHTTPAddr)); addr != "" {
		return addr
	}
	return DefaultHTTPAddr
}

func parsePublicURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("scheme must be http or https")
	}
	if u.Host == "" {
		return "", errors.New("host is missing")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", errors.New("must not contain credentials, a query or a fragment")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// loadBilling reads the payment provider. An unknown provider is an error,
// so that a typing mistake shows at start; a missing secret path or product
// id is left to "serve", which turns the purchase off.
func loadBilling(getenv func(string) string) (Billing, error) {
	b := Billing{
		Provider:          strings.ToLower(strings.TrimSpace(getenv(EnvBillingProvider))),
		APIKeyFile:        strings.TrimSpace(getenv(EnvBillingAPIKeyFile)),
		WebhookSecretFile: strings.TrimSpace(getenv(EnvBillingWebhookSecretFile)),
		PriceLicence:      strings.TrimSpace(getenv(EnvBillingPriceLicence)),
		PricePreorder:     strings.TrimSpace(getenv(EnvBillingPricePreorder)),
		PriceHosting:      strings.TrimSpace(getenv(EnvBillingPriceHosting)),

		PricePreorderHosted: strings.TrimSpace(getenv(EnvBillingPricePreorderHosted)),
	}
	switch b.Provider {
	case "", BillingPaddle, BillingPolar:
	default:
		return Billing{}, fmt.Errorf("%s must be %s, %s or empty", EnvBillingProvider, BillingPaddle, BillingPolar)
	}
	if raw := strings.TrimSpace(getenv(EnvBillingSandbox)); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return Billing{}, fmt.Errorf("%s must be true or false", EnvBillingSandbox)
		}
		b.Sandbox = v
	}
	return b, nil
}
