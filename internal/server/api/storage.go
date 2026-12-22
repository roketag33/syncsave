package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// StorageStore is the part of the database that keeps the storage of the
// Players (E08). The store sees the application password only sealed.
type StorageStore interface {
	PutStorageConnection(ctx context.Context, c store.StorageConnection) (store.StorageConnection, error)
	StorageConnection(ctx context.Context, playerID string) (store.StorageConnection, error)
	MarkStorageError(ctx context.Context, playerID, code string, sealed []byte) (bool, error)
}

// storageReady reports whether the Service can keep storage credentials:
// a storage store and a sealing key.
func (s *server) storageReady() bool { return s.storage != nil && s.sealer != nil }

func (s *server) encryptionUnavailable(w http.ResponseWriter, r *http.Request) {
	s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeStorageEncryptionUnavailable,
		"this Service has no key to seal storage credentials")
}

// handlePutStorage answers PUT /v1/storage: a Device hands over the
// credential of the storage of its Player, which it has just tested
// (E08-REQ-01, E08-REQ-06). The credential follows the rule of the Service
// (credentials.CheckStorageCredential): an https address, bounded fields.
// The password is sealed with AES-256-GCM, the Player id, the kind, the
// address and the user name as additional data (credentials.StorageAAD),
// and never written anywhere in clear: not in a log, not in an answer
// (INV-20). Another address or user name, while archives of the Player are
// kept in the current storage, answers 409 storage_change_unsupported. The
// answer describes the storage without its secret.
func (s *server) handlePutStorage(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if !s.storageReady() {
		s.encryptionUnavailable(w, r)
		return
	}
	var req protocol.StorageConnectRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON storage connection request") {
		return
	}
	if req.Kind != protocol.StorageKindWebDAV {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "kind must be webdav")
		return
	}
	storageURL, err := credentials.CheckStorageCredential(req.URL, req.Username, req.Password)
	switch {
	case errors.Is(err, protocol.ErrStorageURLInsecure):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure, protocol.ErrStorageURLInsecure.Error())
		return
	case errors.Is(err, credentials.ErrStorageNotHTTPS):
		// A loopback address names another computer on each Device: the
		// credential the Service keeps for all of them must be https
		// (follow-up review of story 8.1). The Daemon alone may test a
		// storage on its own computer in plain http.
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure, credentials.ErrStorageNotHTTPS.Error())
		return
	case errors.Is(err, credentials.ErrStorageURLTooLong):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInvalid, "the storage address is longer than 2048 characters")
		return
	case errors.Is(err, credentials.ErrStorageURLInvalid):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInvalid, protocol.ErrStorageURLInvalid.Error())
		return
	case errors.Is(err, credentials.ErrStorageUsernameInvalid):
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "username must be 1 to 256 characters without a control character")
		return
	case err != nil:
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "password must be 1 to 1024 characters")
		return
	}
	plain := []byte(req.Password)
	sealed, err := s.sealer.Seal(plain, credentials.StorageAAD(dev.PlayerID, req.Kind, storageURL, req.Username))
	clear(plain)
	if err != nil {
		s.internalError(w, r, err) // the error of Seal never holds the plaintext
		return
	}
	conn, err := s.storage.PutStorageConnection(r.Context(), store.StorageConnection{
		PlayerID: dev.PlayerID, Kind: req.Kind, URL: storageURL, Username: req.Username, PasswordSealed: sealed,
	})
	if errors.Is(err, store.ErrStorageChangeUnsupported) {
		s.problem(w, r, http.StatusConflict, protocol.CodeStorageChangeUnsupported,
			"archives of the player are kept in the storage already connected: only its password may change")
		return
	}
	if err != nil {
		s.internalError(w, r, err) // the store sees the sealed password only
		return
	}
	writeJSON(w, http.StatusOK, protocol.StorageInfo{Kind: conn.Kind, URL: conn.URL, Username: conn.Username, ConnectedAt: conn.ConnectedAt})
}

// handleGetStorage answers GET /v1/storage: the credential of the storage
// of the Player, for each of their Devices (E08-REQ-08, E08-REQ-09). A
// Player without a storage, a Device of another account included, gets 404
// storage_not_connected. A sealed password that no longer opens (the key
// changed) answers 503 storage_encryption_unavailable; the log says so
// without any content.
func (s *server) handleGetStorage(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if !s.storageReady() {
		s.encryptionUnavailable(w, r)
		return
	}
	conn, err := s.storage.StorageConnection(r.Context(), dev.PlayerID)
	if errors.Is(err, store.ErrStorageNotConnected) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeStorageNotConnected, "the player has no storage of their own")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if protocol.OAuthStorageKind(conn.Kind) {
		s.answerAccessToken(w, r, conn)
		return
	}
	plain, err := s.sealer.Open(conn.PasswordSealed, credentials.StorageAAD(dev.PlayerID, conn.Kind, conn.URL, conn.Username))
	if err != nil {
		s.unsealFailed(w, r)
		return
	}
	cred := protocol.StorageCredential{Kind: conn.Kind, URL: conn.URL, Username: conn.Username, Password: string(plain)}
	clear(plain)
	// writeJSON sets Cache-Control: no-store; the answer holds a secret.
	writeJSON(w, http.StatusOK, cred)
}

// answerAccessToken gives a Device a short access token of an OAuth storage
// (E08-REQ-45), never the refresh token. A storage whose access the player
// withdrew answers 409 storage_auth_failed until it is connected again in
// the account space, the provider being asked once only (E08-REQ-52); a
// token server that fails, or that refuses the configuration of the Service,
// answers 503 storage_unavailable and marks nothing (E08-REQ-53).
func (s *server) answerAccessToken(w http.ResponseWriter, r *http.Request, conn store.StorageConnection) {
	withdrawn := func() {
		s.problem(w, r, http.StatusConflict, protocol.CodeStorageAuthFailed,
			"the access to the storage was withdrawn: the player connects it again in the web account space")
	}
	if conn.ErrorCode == store.StorageErrorAuthFailed {
		withdrawn()
		return
	}
	unavailable := func() {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeStorageUnavailable,
			"the provider of the storage gives no access token now; try again later")
	}
	if s.google == nil {
		s.log.LogAttrs(r.Context(), slog.LevelError, "a player keeps their archives in Google Drive, which is not configured",
			slog.String("request_id", web.RequestID(r.Context())))
		unavailable()
		return
	}
	plain, err := s.sealer.Open(conn.PasswordSealed, credentials.OAuthStorageAAD(conn.PlayerID, conn.Kind, conn.Username))
	if err != nil {
		s.unsealFailed(w, r)
		return
	}
	access, err := s.google.Refresh(r.Context(), string(plain))
	clear(plain)
	switch {
	case errors.Is(err, storageoauth.ErrInvalidGrant):
		if _, err := s.storage.MarkStorageError(r.Context(), conn.PlayerID, store.StorageErrorAuthFailed, conn.PasswordSealed); err != nil {
			s.internalError(w, r, err)
			return
		}
		withdrawn()
		return
	case err != nil:
		level := slog.LevelWarn
		if errors.Is(err, storageoauth.ErrClient) {
			level = slog.LevelError // for the operator: no player can fix it
		}
		s.log.LogAttrs(r.Context(), level, "no access token of the storage",
			slog.String("request_id", web.RequestID(r.Context())),
			slog.String("error", err.Error()), // never a token nor an answer of the provider
		)
		unavailable()
		return
	}
	writeJSON(w, http.StatusOK, protocol.StorageCredential{
		Kind: conn.Kind, URL: conn.URL, Username: conn.Username, AccountLabel: conn.AccountLabel,
		AccessToken: access.Token, ExpiresInSeconds: access.ExpiresInSeconds,
	})
}

// handleStorageKinds answers GET /v1/storage/kinds: the kinds of storage a
// Player can connect on this Service. A provider without a configured OAuth
// application is left out (E08-REQ-47); without a sealing key nothing can be
// connected.
func (s *server) handleStorageKinds(w http.ResponseWriter, _ *http.Request, _ store.Device) {
	kinds := []string{}
	if s.storageReady() {
		kinds = append(kinds, protocol.StorageKindWebDAV)
		if s.google != nil {
			kinds = append(kinds, protocol.StorageKindGoogleDrive)
		}
	}
	writeJSON(w, http.StatusOK, protocol.StorageKindsResponse{Kinds: kinds})
}

// unsealFailed logs, without any content, a sealed password that no longer
// opens, and answers 503 storage_encryption_unavailable.
func (s *server) unsealFailed(w http.ResponseWriter, r *http.Request) {
	s.log.LogAttrs(r.Context(), slog.LevelError, "storage credential cannot be unsealed",
		slog.String("request_id", web.RequestID(r.Context())),
	)
	s.encryptionUnavailable(w, r)
}

// validCredentialDigest reports whether d is a SHA-256 in lowercase
// hexadecimal (protocol.StorageCredentialDigest).
func validCredentialDigest(d string) bool {
	if len(d) != 64 {
		return false
	}
	for i := 0; i < len(d); i++ {
		c := d[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// handleStorageRefusal answers POST /v1/storage/refusal: a Device reports
// that the storage of its Player refused a credential, named by its digest
// (protocol.StorageCredentialDigest), so that the web account space shows
// the storage in error (story 8.4, E08-REQ-36). The digest is compared in
// constant time with the credential the Service keeps: only that very
// credential is marked, so a refusal reported late, after a reconnection,
// leaves the new one alone. The answer is 204 whether or not it matched: a
// Device learns nothing of the credential kept. A Player without a storage
// gets 404 storage_not_connected.
func (s *server) handleStorageRefusal(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if !s.storageReady() {
		s.encryptionUnavailable(w, r)
		return
	}
	var req protocol.StorageRefusalRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON storage refusal") {
		return
	}
	if !validCredentialDigest(req.CredentialDigest) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "credential_digest must be a SHA-256 in lowercase hexadecimal")
		return
	}
	conn, err := s.storage.StorageConnection(r.Context(), dev.PlayerID)
	if errors.Is(err, store.ErrStorageNotConnected) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeStorageNotConnected, "the player has no storage of their own")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if protocol.OAuthStorageKind(conn.Kind) {
		// The Service learns itself, from the provider, that the access was
		// withdrawn: a Device whose short token is refused asks for another.
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	plain, err := s.sealer.Open(conn.PasswordSealed, credentials.StorageAAD(dev.PlayerID, conn.Kind, conn.URL, conn.Username))
	if err != nil {
		s.unsealFailed(w, r)
		return
	}
	want := protocol.StorageCredentialDigest(conn.Kind, conn.URL, conn.Username, string(plain))
	clear(plain)
	if subtle.ConstantTimeCompare([]byte(want), []byte(req.CredentialDigest)) == 1 {
		if _, err := s.storage.MarkStorageError(r.Context(), dev.PlayerID, store.StorageErrorAuthFailed, conn.PasswordSealed); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// playerConnection returns the storage of the Player, or nil when they keep
// their archives at the Service. Without a storage store, no Player has
// one.
func (s *server) playerConnection(ctx context.Context, playerID string) (*store.StorageConnection, error) {
	if s.storage == nil {
		return nil, nil
	}
	conn, err := s.storage.StorageConnection(ctx, playerID)
	switch {
	case err == nil:
		return &conn, nil
	case errors.Is(err, store.ErrStorageNotConnected):
		return nil, nil
	default:
		return nil, err
	}
}

// playerStorage reports whether the Player keeps their archives in a storage
// of their own.
func (s *server) playerStorage(ctx context.Context, playerID string) (bool, error) {
	conn, err := s.playerConnection(ctx, playerID)
	return conn != nil, err
}

// sameStorage reports whether the storage a commit names in b is the one
// conn keeps. A field left out (an older Daemon) matches.
func sameStorage(conn *store.StorageConnection, b *protocol.CommitBlob) bool {
	if u := declaredStorageURL(b); u != "" && u != conn.URL {
		return false
	}
	return b.StorageUsername == "" || b.StorageUsername == conn.Username
}

// declaredStorageURL is the storage address a commit names in b, normalised
// as the Service keeps it; "" when b names none. An address that does not
// validate is returned as it is: it matches no kept storage.
func declaredStorageURL(b *protocol.CommitBlob) string {
	if b.StorageURL == "" {
		return ""
	}
	u, err := protocol.ValidateStorageURL(b.StorageURL)
	if err != nil {
		return b.StorageURL
	}
	return u
}

// storageChanged answers 409 storage_changed.
func (s *server) storageChanged(w http.ResponseWriter, r *http.Request) {
	s.problem(w, r, http.StatusConflict, protocol.CodeStorageChanged,
		"the storage of the player changed: ask for its credential again and write the archive there")
}

// checkBlobStorage refuses, with 409 storage_changed, a commit whose blob
// was written to another storage than the one the Service keeps now for
// the Player (story 8.4, E08-REQ-40): the other Devices would not find the
// archive there. The Device asks for the credential again and writes the
// archive to the new storage. A blob that names no storage (an older
// Daemon), or a Player without a storage, passes as before. It answers and
// returns false on failure.
func (s *server) checkBlobStorage(w http.ResponseWriter, r *http.Request, dev store.Device, b *protocol.CommitBlob) bool {
	if b.StorageURL == "" && b.StorageUsername == "" {
		return true
	}
	conn, err := s.playerConnection(r.Context(), dev.PlayerID)
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	if conn != nil && !sameStorage(conn, b) {
		s.storageChanged(w, r)
		return false
	}
	return true
}

// recordPlayerBlob handles the blob of a commit (E08-REQ-17, E08-REQ-18).
// When the Player has a storage of their own and no archive of the Version
// is recorded yet, it checks the declared sizes and records the archive as
// kept in the storage of the Player; the commit then follows its usual path
// (AD-06). An archive already recorded (a hosted Version, E08-REQ-25, or a
// repeated commit) is left as it is. Without a storage of the Player the
// blob is ignored: the archive must have been uploaded to the Service. It
// answers and returns false on failure.
func (s *server) recordPlayerBlob(w http.ResponseWriter, r *http.Request, dev store.Device, versionID string, b *protocol.CommitBlob) bool {
	connected, err := s.playerStorage(r.Context(), dev.PlayerID)
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	if !connected {
		return true
	}
	_, err = s.store.Blob(r.Context(), dev.PlayerID, versionID)
	switch {
	case err == nil:
		return true
	case !errors.Is(err, store.ErrBlobMissing):
		s.internalError(w, r, err)
		return false
	}
	if b.CompressedBytes <= 0 || b.SizeBytes < 0 || b.FileCount <= 0 {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest,
			"blob: compressed_bytes and file_count must be positive and size_bytes must not be negative")
		return false
	}
	if b.CompressedBytes > s.max || b.SizeBytes > s.max {
		s.problem(w, r, http.StatusRequestEntityTooLarge, protocol.CodeVersionTooLarge, "the version is larger than the limit")
		return false
	}
	// The storage the commit names is checked again as the archive is
	// recorded, under the lock of the storage row: a change of storage made
	// meanwhile on the web account space cannot slip between the check of
	// checkBlobStorage and this record (follow-up review of story 8.4).
	_, err = s.store.RecordBlob(r.Context(), dev.PlayerID, store.BlobRecord{
		VersionID: versionID, CompressedBytes: b.CompressedBytes, SizeBytes: b.SizeBytes, FileCount: b.FileCount,
		Location: protocol.BlobLocationPlayer, StorageURL: declaredStorageURL(b), StorageUsername: b.StorageUsername,
	})
	switch {
	case errors.Is(err, store.ErrStorageChanged):
		s.storageChanged(w, r)
		return false
	case err != nil:
		s.internalError(w, r, err)
		return false
	}
	return true
}
