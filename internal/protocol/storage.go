package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

// Stable error codes of the player storage (E08).
const (
	// CodeStorageNotConnected: the Player has no storage of their own.
	CodeStorageNotConnected = "storage_not_connected"
	// CodeStorageURLInsecure: the storage address is plain http towards a
	// host that is not a loopback address.
	CodeStorageURLInsecure = "storage_url_insecure"
	// CodeStorageURLInvalid: the storage address is not a usable URL.
	CodeStorageURLInvalid = "storage_url_invalid"
	// CodeStorageEncryptionUnavailable: the Service has no key to seal the
	// storage credential.
	CodeStorageEncryptionUnavailable = "storage_encryption_unavailable"
	// CodePlayerStorageConnected: the Player keeps their archives in their
	// own storage; the Service takes no archive for them.
	CodePlayerStorageConnected = "player_storage_connected"
	// CodeBlobInPlayerStorage: the archive of this Version is in the
	// storage of the Player, not at the Service.
	CodeBlobInPlayerStorage = "blob_in_player_storage"
	// CodeStorageChangeUnsupported: the Player asks for another address or
	// user name of their storage while archives of their Versions are kept
	// in the current one; only the password may change (follow-up review
	// of story 8.1; a migration between storages waits for story 8.3).
	CodeStorageChangeUnsupported = "storage_change_unsupported"
	// CodeStorageChanged: a commit declares an archive written to another
	// storage address or user name than the one the Service keeps now; the
	// Device asks the Service for the credential again (story 8.4).
	CodeStorageChanged = "storage_changed"
	// CodeStorageAuthFailed: the storage refused the credential. For a
	// storage reached by OAuth the Service answers it itself, once the
	// provider told that the player withdrew the access (story 8.2); the
	// player reconnects the storage in the web account space.
	CodeStorageAuthFailed = "storage_auth_failed"
	// CodeStorageUnavailable: the storage, or the provider that gives its
	// access tokens, does not answer for now; trying again later may work.
	CodeStorageUnavailable = "storage_unavailable"
)

// Kinds of storage of a Player.
const (
	// StorageKindWebDAV is a WebDAV server, Nextcloud included.
	StorageKindWebDAV = "webdav"
	// StorageKindGoogleDrive is the Google Drive of the Player (story 8.2),
	// connected in the web account space only: the Service keeps the refresh
	// token and gives the Devices short access tokens (AD-13).
	StorageKindGoogleDrive = "google_drive"
)

// GoogleDriveStorageURL is the address of every storage of kind
// StorageKindGoogleDrive, already normalised: the storage is told apart by
// its user name, the stable identifier of the Google account. It only names
// the storage; no request goes there.
const GoogleDriveStorageURL = "https://drive.google.com/"

// OAuthStorageKind reports whether a storage of kind is reached with the
// short access tokens the Service gives, instead of a password.
func OAuthStorageKind(kind string) bool { return kind == StorageKindGoogleDrive }

// Where the archive of a Version is kept.
const (
	BlobLocationService = "service"
	BlobLocationPlayer  = "player"
)

// StorageConnectRequest is the body of PUT /v1/storage: the credential that
// a Device has just tested against the storage of the Player.
type StorageConnectRequest struct {
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// StorageInfo describes the storage of a Player without its secret.
type StorageInfo struct {
	Kind        string    `json:"kind"`
	URL         string    `json:"url"`
	Username    string    `json:"username"`
	ConnectedAt time.Time `json:"connected_at"`
}

// StorageCredential is the answer of GET /v1/storage: the credential that
// every Device of the Player uses to reach the storage. Password is set for
// WebDAV only; AccessToken and ExpiresInSeconds for a storage reached by
// OAuth only (story 8.2), never with the refresh token.
type StorageCredential struct {
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	// AccessToken is a short access token, valid for ExpiresInSeconds from
	// the answer: a duration, never a date (INV-16).
	AccessToken      string `json:"access_token,omitempty"`
	ExpiresInSeconds int64  `json:"expires_in_seconds,omitempty"`
	// AccountLabel names the account for display only (an email address);
	// it never identifies the storage.
	AccountLabel string `json:"account_label,omitempty"`
}

// StorageKindsResponse is the answer of GET /v1/storage/kinds: the kinds of
// storage a Player can connect on this Service.
type StorageKindsResponse struct {
	Kinds []string `json:"kinds"`
}

// CommitBlob declares, on a commit, the archive the Device wrote to the
// storage of the Player and read back before committing.
type CommitBlob struct {
	CompressedBytes int64 `json:"compressed_bytes"`
	SizeBytes       int64 `json:"size_bytes"`
	FileCount       int   `json:"file_count"`
	// StorageURL and StorageUsername name the storage the archive was
	// written to (story 8.4): another storage than the one the Service
	// keeps answers 409 storage_changed. An older Daemon leaves them out.
	StorageURL      string `json:"storage_url,omitempty"`
	StorageUsername string `json:"storage_username,omitempty"`
}

// StorageRefusalRequest is the body of POST /v1/storage/refusal: a Device
// reports that the storage refused the credential whose digest is
// CredentialDigest (StorageCredentialDigest), so that the web account space
// shows the storage in error (story 8.4).
type StorageRefusalRequest struct {
	CredentialDigest string `json:"credential_digest"`
}

// StorageCredentialDigest names a storage credential without revealing it:
// the lowercase hexadecimal SHA-256 of kind|url|username|password. The
// Daemon reports a refused credential by it, and the Service compares it
// with the credential it keeps.
func StorageCredentialDigest(kind, url, username, password string) string {
	sum := sha256.Sum256([]byte(kind + "|" + url + "|" + username + "|" + password))
	return hex.EncodeToString(sum[:])
}

// Errors of ValidateStorageURL; their text never holds the URL.
var (
	ErrStorageURLInsecure = errors.New("plain http is accepted only towards a loopback address; use https")
	ErrStorageURLInvalid  = errors.New("not an http(s) URL with a host, without credentials, query or fragment")
)

// ValidateStorageURL checks the base address of a storage, the folder that
// holds syncsave/: https, or http towards a loopback address; no
// credentials, query or fragment. It returns the URL with a single trailing
// slash. The Daemon and the Service apply the same rule (E08-REQ-05).
func ValidateStorageURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Hostname() == "" || u.Opaque != "" {
		return "", ErrStorageURLInvalid
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", ErrStorageURLInvalid
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !loopbackHost(u.Hostname()) {
			return "", ErrStorageURLInsecure
		}
	default:
		return "", ErrStorageURLInvalid
	}
	u.Scheme = strings.ToLower(u.Scheme)
	return strings.TrimRight(u.String(), "/") + "/", nil
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
