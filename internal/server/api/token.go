package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

// TokenPrefix starts every device token, so that a leaked token is easy to
// recognise.
const TokenPrefix = "ssd_"

// tokenLength is the length of a device token: the prefix and 32 random
// bytes in unpadded base64url.
var tokenLength = len(TokenPrefix) + base64.RawURLEncoding.EncodedLen(32)

// NewDeviceToken returns a new device token and its SHA-256 digest. Only the
// digest is stored (E02-REQ-18); the token is shown once.
func NewDeviceToken() (token string, digest [32]byte) {
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	token = TokenPrefix + base64.RawURLEncoding.EncodeToString(b[:])
	return token, HashDeviceToken(token)
}

// HashDeviceToken returns the SHA-256 digest of a device token.
func HashDeviceToken(token string) [32]byte { return sha256.Sum256([]byte(token)) }

// wellFormedToken reports whether token has the shape of a device token.
func wellFormedToken(token string) bool {
	if len(token) != tokenLength || !strings.HasPrefix(token, TokenPrefix) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(token[len(TokenPrefix):])
	return err == nil
}
