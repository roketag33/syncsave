package config

import (
	"errors"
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
	if cfg.PublicURL != "" || cfg.ContactEmail != "" {
		t.Errorf("optional values should be empty: %+v", cfg)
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

func TestLoadRejectsBadPublicURL(t *testing.T) {
	for _, raw := range []string{"ftp://x.example", "syncsave.example", "https://", "https://x.example/?a=b", "javascript:alert(1)"} {
		_, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db", EnvPublicURL: raw}), noFile)
		if err == nil {
			t.Errorf("%q: expected an error", raw)
		}
	}
}
