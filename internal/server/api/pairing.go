package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

const (
	// PairingTTL is the validity of a pairing code, by the Service clock
	// (E07-REQ-09).
	PairingTTL = 10 * time.Minute
	// PairingInterval is the delay the joining Device leaves between two
	// collections of its device token.
	PairingInterval = 2 * time.Second
	// approvalMargin is the time, beyond one PairingInterval, that a code
	// must have left to be approved: the joining Device must still collect
	// its device token before the code expires, despite a slow network.
	approvalMargin = 10 * time.Second
	// MinApprovalLeft is the validity a code must have left, by the Service
	// clock, to be approved; a later approval answers 410
	// pairing_code_expired, as an expired code does.
	MinApprovalLeft = PairingInterval + approvalMargin
	// maxCodeDraws bounds the codes drawn for one pairing when the code
	// drawn is already held by another pairing.
	maxCodeDraws = 5
)

// WaitTokenPrefix starts every wait token, so that a leaked one is easy to
// recognise.
const WaitTokenPrefix = "ssw_"

// waitTokenLength is the length of a wait token: the prefix and 32 random
// bytes in unpadded base64url, the shape of a device token.
var waitTokenLength = len(WaitTokenPrefix) + base64.RawURLEncoding.EncodedLen(32)

// NewWaitToken returns a new wait token and its SHA-256 digest. Only the
// digest is stored (E07-REQ-13); the joining Device keeps the token in
// memory to collect its device token.
func NewWaitToken() (token string, digest [32]byte) {
	var b [32]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	token = WaitTokenPrefix + base64.RawURLEncoding.EncodeToString(b[:])
	return token, HashWaitToken(token)
}

// HashWaitToken returns the SHA-256 digest of a wait token.
func HashWaitToken(token string) [32]byte { return sha256.Sum256([]byte(token)) }

// wellFormedWaitToken reports whether token has the shape of a wait token.
func wellFormedWaitToken(token string) bool {
	if len(token) != waitTokenLength || !strings.HasPrefix(token, WaitTokenPrefix) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(token[len(WaitTokenPrefix):])
	return err == nil
}

// NewPairingCode draws a pairing code (E07-REQ-04, E07-REQ-05): 8 signs of
// protocol.PairingAlphabet from crypto/rand, by rejection so that every
// sign is equally likely. code is formatted XXXX-XXXX, as shown to the
// player; digest is the SHA-256 of its 8 signs, the only form stored.
func NewPairingCode() (code string, digest [32]byte) {
	n := len(protocol.PairingAlphabet)
	// Bytes at or above limit would favour the first signs: they are drawn
	// again.
	limit := 256 - 256%n
	signs := make([]byte, 0, protocol.PairingCodeLength)
	var buf [16]byte
	for len(signs) < protocol.PairingCodeLength {
		_, _ = rand.Read(buf[:]) // crypto/rand.Read never fails.
		for _, b := range buf {
			if int(b) >= limit {
				continue
			}
			signs = append(signs, protocol.PairingAlphabet[int(b)%n])
			if len(signs) == protocol.PairingCodeLength {
				break
			}
		}
	}
	return protocol.FormatPairingCode(string(signs)), sha256.Sum256(signs)
}

// HashPairingCode reads a code as typed (protocol.NormalizePairingCode) and
// returns the SHA-256 digest of its 8 signs; false when it is malformed.
func HashPairingCode(typed string) ([32]byte, bool) {
	code, ok := protocol.NormalizePairingCode(typed)
	if !ok {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(code)), true
}
