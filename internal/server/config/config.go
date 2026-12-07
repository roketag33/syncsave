// Package config reads the Service configuration from SYNCSAVE_* environment
// variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Environment variable names.
const (
	EnvDatabaseURL     = "SYNCSAVE_DATABASE_URL"
	EnvDatabaseURLFile = "SYNCSAVE_DATABASE_URL_FILE"
	EnvHTTPAddr        = "SYNCSAVE_HTTP_ADDR"
	EnvPublicURL       = "SYNCSAVE_PUBLIC_URL"
	EnvContactEmail    = "SYNCSAVE_CONTACT_EMAIL"
)

// DefaultHTTPAddr is the listen address used when SYNCSAVE_HTTP_ADDR is unset.
const DefaultHTTPAddr = ":8080"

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
}

// Load reads the configuration. getenv and readFile are usually os.Getenv and
// os.ReadFile.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	cfg := Config{
		HTTPAddr:     HTTPAddr(getenv),
		ContactEmail: strings.TrimSpace(getenv(EnvContactEmail)),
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

	return cfg, nil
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
