package config

import "testing"

// E08-REQ-47: the OAuth application at Google is optional and trimmed; Load
// never reads its secret.
func TestLoadGoogle(t *testing.T) {
	cfg, err := Load(env(map[string]string{EnvDatabaseURL: "postgres://db"}), noFile)
	if err != nil || cfg.GoogleClientID != "" || cfg.GoogleClientSecretFile != "" {
		t.Errorf("unset: %q %q, %v", cfg.GoogleClientID, cfg.GoogleClientSecretFile, err)
	}
	read := func(string) ([]byte, error) {
		t.Error("Load read a file")
		return nil, nil
	}
	cfg, err = Load(env(map[string]string{EnvDatabaseURL: "postgres://db",
		"SYNCSAVE_GOOGLE_CLIENT_ID": " id ", "SYNCSAVE_GOOGLE_CLIENT_SECRET_FILE": " /run/secrets/google_client_secret\n"}), read)
	if err != nil || cfg.GoogleClientID != "id" || cfg.GoogleClientSecretFile != "/run/secrets/google_client_secret" {
		t.Errorf("set: %q %q, %v", cfg.GoogleClientID, cfg.GoogleClientSecretFile, err)
	}
}
