package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// Tokens of the web account space (story 7.3). Each is a prefix and 32
// random bytes in unpadded base64url, as a device token; it names no Player
// and holds no personal data. The Service keeps only its SHA-256 digest.
const (
	// AccountLinkPrefix starts every access link token (10 minutes, single
	// use).
	AccountLinkPrefix = "sal_"
	// SessionPrefix starts every web session token (24 hours). It differs
	// from the device token prefix: a session token never opens /v1.
	SessionPrefix = "sws_"
	// AccountOpenPath is the path of the access link on the Service; the
	// token goes in its query, t=.
	AccountOpenPath = "/account/open"
)

var randomTokenLength = base64.RawURLEncoding.EncodedLen(32)

func newToken(prefix string) (string, [32]byte) {
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	token := prefix + base64.RawURLEncoding.EncodeToString(b[:])
	return token, sha256.Sum256([]byte(token))
}

func wellFormed(token, prefix string) bool {
	if len(token) != len(prefix)+randomTokenLength || !strings.HasPrefix(token, prefix) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(token[len(prefix):])
	return err == nil
}

// NewAccountLinkToken returns a new access link token and its digest.
func NewAccountLinkToken() (token string, digest [32]byte) { return newToken(AccountLinkPrefix) }

// WellFormedAccountLink reports whether token has the shape of an access
// link token.
func WellFormedAccountLink(token string) bool { return wellFormed(token, AccountLinkPrefix) }

// HashToken returns the SHA-256 digest of an access link or session token.
func HashToken(token string) [32]byte { return sha256.Sum256([]byte(token)) }

// newSessionToken returns a new web session token and its digest.
func newSessionToken() (string, [32]byte) { return newToken(SessionPrefix) }

// wellFormedSession reports whether token has the shape of a session token.
func wellFormedSession(token string) bool { return wellFormed(token, SessionPrefix) }
