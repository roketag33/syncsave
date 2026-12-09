package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// Limits of a storage credential (E08-REQ-06), in characters.
const (
	maxStorageURLChars      = 2048
	maxStorageUsernameChars = 256
	maxStoragePasswordChars = 1024
)

// StorageStore is the part of the database that keeps the storage of the
// Players (E08). The store sees the application password only sealed.
type StorageStore interface {
	PutStorageConnection(ctx context.Context, c store.StorageConnection) (store.StorageConnection, error)
	StorageConnection(ctx context.Context, playerID string) (store.StorageConnection, error)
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
// (E08-REQ-01, E08-REQ-06). The password is sealed with AES-256-GCM, the
// Player id, the kind, the address and the user name as additional data
// (storageAAD), and never written anywhere in clear: not in a log, not in
// an answer (INV-20). The address must be https here. Another address or
// user name, while archives of the Player are kept in the current storage,
// answers 409 storage_change_unsupported. The answer describes the storage
// without its secret.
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
	storageURL, err := protocol.ValidateStorageURL(req.URL)
	switch {
	case errors.Is(err, protocol.ErrStorageURLInsecure):
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure, err.Error())
		return
	case err != nil:
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInvalid, protocol.ErrStorageURLInvalid.Error())
		return
	case utf8.RuneCountInString(storageURL) > maxStorageURLChars:
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInvalid, "the storage address is longer than 2048 characters")
		return
	case strings.HasPrefix(storageURL, "http:"):
		// A loopback address names another computer on each Device: the
		// credential the Service keeps for all of them must be https
		// (follow-up review of story 8.1). The Daemon alone may test a
		// storage on its own computer in plain http.
		s.problem(w, r, http.StatusUnprocessableEntity, protocol.CodeStorageURLInsecure,
			"the Service keeps a storage for every device of the player: use its https address")
		return
	}
	if !validStorageUsername(req.Username) {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "username must be 1 to 256 characters without a control character")
		return
	}
	if n := utf8.RuneCountInString(req.Password); n < 1 || n > maxStoragePasswordChars {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "password must be 1 to 1024 characters")
		return
	}
	plain := []byte(req.Password)
	sealed, err := s.sealer.Seal(plain, storageAAD(dev.PlayerID, req.Kind, storageURL, req.Username))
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

// storageAAD is the additional data that binds a sealed password to its
// Player and to the storage it opens: player_id|kind|url|username, so that
// a sealed value copied to another Player or another storage row does not
// open (follow-up review of story 8.1). The URL is the normalised one. The
// uuid and the kind hold no '|'; the URL and the user name come from the
// same row.
func storageAAD(playerID, kind, url, username string) []byte {
	return []byte(playerID + "|" + kind + "|" + url + "|" + username)
}

// validStorageUsername reports whether name is 1 to 256 characters without
// a control character (Postgres text holds no NUL; a Basic header no line
// end).
func validStorageUsername(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= maxStorageUsernameChars && strings.IndexFunc(name, unicode.IsControl) < 0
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
	plain, err := s.sealer.Open(conn.PasswordSealed, storageAAD(dev.PlayerID, conn.Kind, conn.URL, conn.Username))
	if err != nil {
		s.log.LogAttrs(r.Context(), slog.LevelError, "storage credential cannot be unsealed",
			slog.String("request_id", web.RequestID(r.Context())),
		)
		s.encryptionUnavailable(w, r)
		return
	}
	cred := protocol.StorageCredential{Kind: conn.Kind, URL: conn.URL, Username: conn.Username, Password: string(plain)}
	clear(plain)
	// writeJSON sets Cache-Control: no-store; the answer holds a secret.
	writeJSON(w, http.StatusOK, cred)
}

// playerStorage reports whether the Player keeps their archives in a storage
// of their own. Without a storage store, no Player has one.
func (s *server) playerStorage(ctx context.Context, playerID string) (bool, error) {
	if s.storage == nil {
		return false, nil
	}
	_, err := s.storage.StorageConnection(ctx, playerID)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, store.ErrStorageNotConnected):
		return false, nil
	default:
		return false, err
	}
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
	if _, err := s.store.RecordBlob(r.Context(), dev.PlayerID, store.BlobRecord{
		VersionID: versionID, CompressedBytes: b.CompressedBytes, SizeBytes: b.SizeBytes, FileCount: b.FileCount,
		Location: protocol.BlobLocationPlayer,
	}); err != nil {
		s.internalError(w, r, err)
		return false
	}
	return true
}
