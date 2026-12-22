package credentials

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Limits of a storage credential (E08-REQ-06), in characters.
const (
	MaxStorageURLChars      = 2048
	MaxStorageUsernameChars = 256
	MaxStoragePasswordChars = 1024
)

// Errors of CheckStorageCredential; their text holds neither the address,
// the user name nor the password.
var (
	// ErrStorageNotHTTPS: the address is plain http. Towards a host that is
	// not a loopback address the error also wraps
	// protocol.ErrStorageURLInsecure. A loopback address names another
	// computer on each Device: the credential the Service keeps for all of
	// them must be https (follow-up review of story 8.1).
	ErrStorageNotHTTPS = errors.New("the Service keeps a storage for every device of the player: use its https address")
	// ErrStorageURLInvalid: the address is not a usable URL, or is longer
	// than MaxStorageURLChars (then wrapped by ErrStorageURLTooLong).
	ErrStorageURLInvalid = errors.New("the storage address is not a valid https address")
	// ErrStorageURLTooLong wraps ErrStorageURLInvalid.
	ErrStorageURLTooLong = fmt.Errorf("the storage address is longer than %d characters: %w", MaxStorageURLChars, ErrStorageURLInvalid)
	// ErrStorageFieldsInvalid: the user name or the password is out of its
	// bounds; ErrStorageUsernameInvalid and ErrStoragePasswordInvalid wrap
	// it.
	ErrStorageFieldsInvalid   = errors.New("the storage credential is out of its bounds")
	ErrStorageUsernameInvalid = fmt.Errorf("username must be 1 to %d characters without a control character: %w", MaxStorageUsernameChars, ErrStorageFieldsInvalid)
	ErrStoragePasswordInvalid = fmt.Errorf("password must be 1 to %d characters: %w", MaxStoragePasswordChars, ErrStorageFieldsInvalid)
)

// CheckStorageCredential is the rule of the Service for a credential of the
// storage of a Player, the same for /v1 and the web account space: an https
// address (protocol.ValidateStorageURL, then no plain http at all) of at
// most MaxStorageURLChars, a user name of 1 to MaxStorageUsernameChars
// without a control character, a password of 1 to MaxStoragePasswordChars.
// It returns the normalised address. The address is checked first, then
// the user name, then the password.
func CheckStorageCredential(rawURL, username, password string) (string, error) {
	storageURL, err := CheckStorageURL(rawURL)
	if err != nil {
		return "", err
	}
	if !ValidStorageUsername(username) {
		return "", ErrStorageUsernameInvalid
	}
	if n := utf8.RuneCountInString(password); n < 1 || n > MaxStoragePasswordChars {
		return "", ErrStoragePasswordInvalid
	}
	return storageURL, nil
}

// CheckStorageURL is the address part of CheckStorageCredential, also the
// rule of the address of a Nextcloud server the Service reaches for the
// Login Flow: protocol.ValidateStorageURL, https only, at most
// MaxStorageURLChars. It returns the normalised address.
func CheckStorageURL(rawURL string) (string, error) {
	storageURL, err := protocol.ValidateStorageURL(rawURL)
	switch {
	case errors.Is(err, protocol.ErrStorageURLInsecure):
		return "", fmt.Errorf("%w: %w", ErrStorageNotHTTPS, protocol.ErrStorageURLInsecure)
	case err != nil:
		return "", ErrStorageURLInvalid
	case utf8.RuneCountInString(storageURL) > MaxStorageURLChars:
		return "", ErrStorageURLTooLong
	case strings.HasPrefix(storageURL, "http:"):
		return "", ErrStorageNotHTTPS
	}
	return storageURL, nil
}

// ValidStorageUsername reports whether name is 1 to MaxStorageUsernameChars
// characters without a control character (Postgres text holds no NUL; a
// Basic header no line end).
func ValidStorageUsername(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= MaxStorageUsernameChars && strings.IndexFunc(name, unicode.IsControl) < 0
}

// StorageAAD is the additional data that binds a sealed password to its
// Player and to the storage it opens: player_id|kind|url|username, so that
// a sealed value copied to another Player or another storage row does not
// open (follow-up review of story 8.1). The URL is the normalised one. The
// uuid and the kind hold no '|'; the URL and the user name come from the
// same row.
func StorageAAD(playerID, kind, url, username string) []byte {
	return []byte(playerID + "|" + kind + "|" + url + "|" + username)
}

// OAuthStorageAAD is the additional data that binds a sealed refresh token
// to its Player, to the kind of its storage and to the account it opens
// (story 8.2). Its prefix sets it apart from StorageAAD: the code that opens
// passwords to give them to the Devices, an older image of the Service
// included, never opens a refresh token (E08-REQ-45).
func OAuthStorageAAD(playerID, kind, accountID string) []byte {
	return []byte("oauth-refresh-token|" + playerID + "|" + kind + "|" + accountID)
}
