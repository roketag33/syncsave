package config

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func noFile(string) ([]byte, error) { return nil, errors.New("no file") }

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: " postgres://u:p@db/syncsave "}), noFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://u:p@db/syncsave" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, DefaultHTTPAddr)
	}
	if cfg.PublicURL != "" || cfg.ContactEmail != "" || cfg.PublisherName != "" || cfg.HostingProvider != "" {
		t.Errorf("optional values should be empty: %+v", cfg)
	}
	if cfg.SignupLimitPerHour != DefaultSignupLimitPerHour || DefaultSignupLimitPerHour != 20 {
		t.Errorf("SignupLimitPerHour = %d, want 20", cfg.SignupLimitPerHour)
	}
	if cfg.TrustedProxies != nil {
		t.Errorf("TrustedProxies = %v, want none", cfg.TrustedProxies)
	}
}

// E01-REQ-59: the legal notice values are optional and trimmed.
func TestLoadLegalValues(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		EnvDatabaseURL:     "postgres://db",
		EnvPublisherName:   "  Jane Doe ",
		EnvHostingProvider: " Home server, 1 example street ",
	}), noFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PublisherName != "Jane Doe" || cfg.HostingProvider != "Home server, 1 example street" {
		t.Errorf("PublisherName %q, HostingProvider %q", cfg.PublisherName, cfg.HostingProvider)
	}
}

// E01-REQ-54: the signup limit is a whole number from 1 to 1,000,000.
func TestLoadSignupLimit(t *testing.T) {
	for raw, want := range map[string]int{"1": 1, " 50 ": 50, "1000000": 1_000_000} {
		cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvSignupLimitPerHour: raw}), noFile)
		if err != nil || cfg.SignupLimitPerHour != want {
			t.Errorf("%q: limit %d, err %v; want %d", raw, cfg.SignupLimitPerHour, err, want)
		}
	}
	for _, raw := range []string{"0", "-1", "1000001", "lots", "2.5"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvSignupLimitPerHour: raw}), noFile)
		if err == nil || !strings.Contains(err.Error(), EnvSignupLimitPerHour) {
			t.Errorf("%q: expected an error naming %s, got %v", raw, EnvSignupLimitPerHour, err)
		}
	}
}

// E01-REQ-54: trusted proxies are IP addresses or CIDR prefixes; a single
// address becomes a /32 or /128 prefix; any invalid entry is an error.
func TestLoadTrustedProxies(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		EnvDatabaseURL:    "postgres://db",
		EnvTrustedProxies: " 10.0.0.0/8, 192.168.1.10 ,2001:db8::/32,::1,172.18.0.9/16,::ffff:10.1.2.3",
	}), noFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.10/32"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("172.18.0.0/16"),
		netip.MustParsePrefix("10.1.2.3/32"),
	}
	if !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
	for _, raw := range []string{"proxy", "10.0.0.0/33", "10.0.0.1,,10.0.0.2", "10.0.0.1,", "fe80::1%eth0", "10.0.0.1:80"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvTrustedProxies: raw}), noFile)
		if err == nil || !strings.Contains(err.Error(), EnvTrustedProxies) {
			t.Errorf("%q: expected an error naming %s, got %v", raw, EnvTrustedProxies, err)
		}
	}
}

func TestLoadDatabaseURLRequired(t *testing.T) {
	_, err := Load(env(nil), noFile)
	if err == nil || !strings.Contains(err.Error(), EnvDatabaseURL) {
		t.Fatalf("expected an error naming %s, got %v", EnvDatabaseURL, err)
	}
}

func TestLoadDatabaseURLFromFile(t *testing.T) {
	read := func(name string) ([]byte, error) {
		if name != "/run/secrets/db" {
			t.Fatalf("unexpected file %q", name)
		}
		return []byte("postgres://from-file/syncsave\n"), nil
	}
	cfg, err := Load(env(map[string]string{EnvDatabaseURLFile: "/run/secrets/db"}), read)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DatabaseURL != "postgres://from-file/syncsave" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

func TestLoadDatabaseURLFileErrors(t *testing.T) {
	if _, err := Load(env(map[string]string{EnvDatabaseURLFile: "/missing"}), noFile); err == nil {
		t.Error("missing file: expected an error")
	}
	empty := func(string) ([]byte, error) { return []byte("  \n"), nil }
	if _, err := Load(env(map[string]string{EnvDatabaseURLFile: "/empty"}), empty); err == nil {
		t.Error("empty file: expected an error")
	}
	both := map[string]string{EnvDatabaseURL: "postgres://a", EnvDatabaseURLFile: "/b"}
	if _, err := Load(env(both), noFile); err == nil {
		t.Error("both set: expected an error")
	}
}

func TestLoadOptionalValues(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		EnvDatabaseURL:  "postgres://db",
		EnvHTTPAddr:     "127.0.0.1:9000",
		EnvPublicURL:    "https://syncsave.example/",
		EnvContactEmail: " hello@syncsave.example ",
	}), noFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != "127.0.0.1:9000" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.PublicURL != "https://syncsave.example" {
		t.Errorf("PublicURL = %q", cfg.PublicURL)
	}
	if cfg.ContactEmail != "hello@syncsave.example" {
		t.Errorf("ContactEmail = %q", cfg.ContactEmail)
	}
}

func TestLoadSyncSettings(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BlobDir != "" || cfg.MaxVersionBytes != DefaultMaxVersionBytes {
		t.Errorf("defaults: BlobDir %q, MaxVersionBytes %d", cfg.BlobDir, cfg.MaxVersionBytes)
	}
	cfg, err = Load(env(map[string]string{
		EnvDatabaseURL:     "postgres://db",
		EnvBlobDir:         "/var/lib/syncsave/blobs/",
		EnvMaxVersionBytes: "1048576",
	}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BlobDir != "/var/lib/syncsave/blobs" || cfg.MaxVersionBytes != 1<<20 {
		t.Errorf("BlobDir %q, MaxVersionBytes %d", cfg.BlobDir, cfg.MaxVersionBytes)
	}
	for _, bad := range []map[string]string{
		{EnvDatabaseURL: "postgres://db", EnvBlobDir: "relative/blobs"},
		{EnvDatabaseURL: "postgres://db", EnvMaxVersionBytes: "0"},
		{EnvDatabaseURL: "postgres://db", EnvMaxVersionBytes: "lots"},
	} {
		if _, err := Load(env(bad), noFile); err == nil {
			t.Errorf("%v: expected an error", bad)
		}
	}
}

// Story 4.1: the folder of the signed client binaries is optional, absolute
// and cleaned.
func TestLoadReleasesDir(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ReleasesDir != "" {
		t.Errorf("default: ReleasesDir %q, want empty", cfg.ReleasesDir)
	}
	cfg, err = Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvReleasesDir: " /var/lib/syncsave/releases/ "}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ReleasesDir != "/var/lib/syncsave/releases" {
		t.Errorf("ReleasesDir %q", cfg.ReleasesDir)
	}
	for _, raw := range []string{"relative/releases", "./releases", "releases"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvReleasesDir: raw}), noFile)
		if err == nil || !strings.Contains(err.Error(), EnvReleasesDir) {
			t.Errorf("%q: expected an error naming %s, got %v", raw, EnvReleasesDir, err)
		}
	}
}

func TestLoadRejectsBadPublicURL(t *testing.T) {
	for _, raw := range []string{"ftp://x.example", "syncsave.example", "https://", "https://x.example/?a=b", "javascript:alert(1)"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvPublicURL: raw}), noFile)
		if err == nil {
			t.Errorf("%q: expected an error", raw)
		}
	}
}

// E07-REQ-43: the path of the licence signing key is optional for Load
// ("serve" requires it), trimmed, and the file is not read here.
func TestLoadLicenceKeyFile(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil || cfg.LicenceKeyFile != "" {
		t.Errorf("unset: LicenceKeyFile %q, err %v; want empty", cfg.LicenceKeyFile, err)
	}
	read := false
	cfg, err = Load(env(map[string]string{
		EnvDatabaseURL:    "postgres://db",
		EnvLicenceKeyFile: " /run/secrets/licence_signing_key ",
	}), func(string) ([]byte, error) { read = true; return nil, errors.New("no file") })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LicenceKeyFile != "/run/secrets/licence_signing_key" || read {
		t.Errorf("LicenceKeyFile %q, file read %v; want the trimmed path, unread", cfg.LicenceKeyFile, read)
	}
	if EnvLicenceKeyFile != "SYNCSAVE_LICENCE_KEY_FILE" {
		t.Errorf("EnvLicenceKeyFile = %q", EnvLicenceKeyFile)
	}
}

// E08-REQ-07: the key file of the storage credentials is optional and
// trimmed; Load never reads it, so a missing or unreadable key never stops
// the Service.
func TestLoadStorageKeyFile(t *testing.T) {
	if EnvStorageKeyFile != "SYNCSAVE_STORAGE_KEY_FILE" {
		t.Errorf("EnvStorageKeyFile = %q", EnvStorageKeyFile)
	}
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.StorageKeyFile != "" {
		t.Errorf("unset: StorageKeyFile = %q, want empty", cfg.StorageKeyFile)
	}
	for raw, want := range map[string]string{
		"/run/secrets/syncsave_storage_key":       "/run/secrets/syncsave_storage_key",
		"  /run/secrets/syncsave_storage_key \n":  "/run/secrets/syncsave_storage_key",
		"\t/var/lib/syncsave/storage key.txt\r\n": "/var/lib/syncsave/storage key.txt",
		"   ": "",
		"C:/ProgramData/SyncSave/storage-key.txt   ": "C:/ProgramData/SyncSave/storage-key.txt",
	} {
		read := func(string) ([]byte, error) {
			t.Errorf("%q: Load read a file", raw)
			return nil, errors.New("no file")
		}
		cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvStorageKeyFile: raw}), read)
		if err != nil {
			t.Fatalf("%q: Load: %v", raw, err)
		}
		if cfg.StorageKeyFile != want {
			t.Errorf("%q: StorageKeyFile = %q, want %q", raw, cfg.StorageKeyFile, want)
		}
	}
}

// E02-REQ-65, AD-21: both DSNs of GlitchTip are optional and trimmed; Load
// reads no file for them and accepts any value, an invalid DSN only turning
// its reporting off when the Service starts.
func TestLoadGlitchTipDSNs(t *testing.T) {
	if EnvGlitchTipServerDSN != "SYNCSAVE_GLITCHTIP_SERVER_DSN" || EnvGlitchTipClientsDSN != "SYNCSAVE_GLITCHTIP_CLIENTS_DSN" {
		t.Errorf("names %q, %q", EnvGlitchTipServerDSN, EnvGlitchTipClientsDSN)
	}
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GlitchTipServerDSN != "" || cfg.GlitchTipClientsDSN != "" {
		t.Errorf("unset: %q, %q, want empty", cfg.GlitchTipServerDSN, cfg.GlitchTipClientsDSN)
	}
	cfg, err = Load(env(map[string]string{
		EnvDatabaseURL:         "postgres://db",
		EnvGlitchTipServerDSN:  "  https://key@glitchtip.example.test/1 \n",
		EnvGlitchTipClientsDSN: "not a dsn",
	}), noFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GlitchTipServerDSN != "https://key@glitchtip.example.test/1" || cfg.GlitchTipClientsDSN != "not a dsn" {
		t.Errorf("set: %q, %q", cfg.GlitchTipServerDSN, cfg.GlitchTipClientsDSN)
	}
}

// Story 4.7: the download page is announced by "true" alone; a typing
// mistake stops the start.
func TestLoadDownloadPublic(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "  ": false, "false": false, "true": true, " true ": true} {
		cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvDownloadPublic: raw}), noFile)
		if err != nil || cfg.DownloadPublic != want {
			t.Errorf("%q: %v, %v; want %v", raw, cfg.DownloadPublic, err, want)
		}
	}
	for _, raw := range []string{"yes", "1", "True", "TRUE", "vrai", "0"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvDownloadPublic: raw}), noFile)
		if err == nil || !strings.Contains(err.Error(), EnvDownloadPublic) {
			t.Errorf("%q: error %v, want one that names %s", raw, err, EnvDownloadPublic)
		}
	}
}
