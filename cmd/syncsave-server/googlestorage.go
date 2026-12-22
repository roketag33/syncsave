package main

import (
	"log/slog"

	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
)

// googleStorage builds the OAuth client of Google Drive (story 8.2), or nil:
// Google Drive is then hidden everywhere and WebDAV stays (E08-REQ-47). It
// needs the client id, the client secret, the public address of the Service
// (the return address given to Google) and the storage key. The log names
// what is missing, never the content of the secret.
func googleStorage(cfg config.Config, sealer *credentials.Sealer, readFile func(string) ([]byte, error), log *slog.Logger) *storageoauth.Google {
	switch {
	case cfg.GoogleClientID == "":
		log.Info("Google Drive hidden: " + config.EnvGoogleClientID + " is not set")
		return nil
	case sealer == nil:
		log.Warn("Google Drive hidden: no key seals the storage credentials", "hint", "set "+config.EnvStorageKeyFile)
		return nil
	case cfg.PublicURL == "":
		log.Warn("Google Drive hidden: " + config.EnvPublicURL + " is not set")
		return nil
	}
	secret, err := readSecret(config.EnvGoogleClientSecretFile, cfg.GoogleClientSecretFile, readFile)
	if err != nil {
		log.Warn("Google Drive hidden: no client secret", "error", err.Error())
		return nil
	}
	g, err := storageoauth.NewGoogle(storageoauth.GoogleConfig{ClientID: cfg.GoogleClientID, ClientSecret: secret, PublicURL: cfg.PublicURL})
	if err != nil {
		log.Warn("Google Drive hidden: incomplete configuration", "error", err.Error())
		return nil
	}
	log.Info("Google Drive offered as a storage of the players")
	return g
}
