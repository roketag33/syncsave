package main

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/credentials"
)

// E08-REQ-47, E08-REQ-63: Google Drive needs its client id, its secret, the
// public address and the storage key; the log never holds the secret.
func TestGoogleStorageConfiguration(t *testing.T) {
	const secret = "google-secret-for-tests"
	sealer, err := credentials.NewSealer(bytes.Repeat([]byte{1}, credentials.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	full := config.Config{GoogleClientID: "id", GoogleClientSecretFile: "secret", PublicURL: "https://syncsave.example"}
	without := func(f func(*config.Config)) config.Config {
		c := full
		f(&c)
		return c
	}
	read := func(data string, err error) func(string) ([]byte, error) {
		return func(string) ([]byte, error) { return []byte(data), err }
	}
	for _, tc := range []struct {
		name   string
		cfg    config.Config
		sealer *credentials.Sealer
		read   func(string) ([]byte, error)
		want   bool
	}{
		{"complete", full, sealer, read(secret+"\n", nil), true},
		{"no client id", without(func(c *config.Config) { c.GoogleClientID = "" }), sealer, read(secret, nil), false},
		{"no secret file", without(func(c *config.Config) { c.GoogleClientSecretFile = "" }), sealer, read(secret, nil), false},
		{"empty secret", full, sealer, read("", nil), false},
		{"unreadable secret", full, sealer, read("", errors.New("denied")), false},
		{"no public address", without(func(c *config.Config) { c.PublicURL = "" }), sealer, read(secret, nil), false},
		{"no storage key", full, nil, read(secret, nil), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			g := googleStorage(tc.cfg, tc.sealer, tc.read, slog.New(slog.NewJSONHandler(&logs, nil)))
			if (g != nil) != tc.want {
				t.Errorf("offered = %v, want %v", g != nil, tc.want)
			}
			if strings.Contains(logs.String(), secret) || logs.Len() == 0 {
				t.Errorf("log: %s", logs.String())
			}
		})
	}
}
