// Package licence signs and checks the licence tokens of the Devices (AD-15,
// E07). The Service signs one token per Device with its Ed25519 key; the
// Daemon checks it offline, with the public keys embedded in its binary,
// and judges its end of validity on the bounded wall clock of AD-16.
//
// A token is "sslt1." followed by the base64url (no padding) of the JSON
// payload, a dot, and the base64url (no padding) of the 64-byte signature.
// The signed message is "syncsave-licence-token-v1\n" followed by the exact
// bytes of the payload: the prefix separates it from every other use of an
// Ed25519 key. The contract is contracts/licence/licence-token.md.
//
// The bounded time of this package judges the end of validity of a token
// and the end of its right to upload, and nothing else: no decision, order
// or measure of a Save or a Version reads it (INV-16). A licence never
// removes nor overwrites a Save (INV-3, INV-15).
package licence

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// TokenPrefix starts every licence token of format v1.
const TokenPrefix = "sslt1."

// MaxTokenBytes bounds a token.
const MaxTokenBytes = 4096

// Validity is the offline validity of a token: 30 days after its issue
// (OQ-30).
const Validity = 30 * 24 * time.Hour

// messagePrefix starts every signed message (domain separation).
const messagePrefix = protocol.LicenceTokenFormat + "\n"

// pemType is the PEM block type of a private key (PKCS#8).
const pemType = "PRIVATE KEY"

// Error is a refusal of a token; Code is protocol.CodeLicenceInvalid.
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

func invalid(format string, args ...any) *Error {
	return &Error{Code: protocol.CodeLicenceInvalid, Detail: fmt.Sprintf(format, args...)}
}

// CodeOf returns the code of a refusal, "" when err is not one.
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// KeyID names a public key: the first 16 lower-case hex digits of the
// SHA-256 of its 32 raw bytes (the rule of the catalogue keys).
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

// FormatTime writes a time as a token holds it: RFC 3339 in UTC, to the
// second.
func FormatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ParseTime reads a time of a token. Only the form FormatTime writes is
// accepted: RFC 3339, UTC ("Z"), to the second.
func ParseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	if FormatTime(t) != s {
		return time.Time{}, fmt.Errorf("%q is not RFC 3339 in UTC to the second", s)
	}
	return t.UTC(), nil
}

func message(payload []byte) []byte {
	return append([]byte(messagePrefix), payload...)
}

var b64 = base64.RawURLEncoding.Strict()

// SignBytes signs the exact bytes of a payload and returns the token. It
// does not judge the payload: Sign is the way to issue a token; SignBytes
// serves the vectors of the contract.
func SignBytes(payload []byte, priv ed25519.PrivateKey) (string, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", errors.New("licence: the private key is not an Ed25519 key")
	}
	sig := ed25519.Sign(priv, message(payload))
	token := TokenPrefix + b64.EncodeToString(payload) + "." + b64.EncodeToString(sig)
	if len(token) > MaxTokenBytes {
		return "", fmt.Errorf("licence: the token would be larger than %d bytes", MaxTokenBytes)
	}
	return token, nil
}

// Sign issues the token of claims: it sets their format and the key id of
// priv, checks them as Verify would, and returns the token with the claims
// it signs.
func Sign(claims protocol.LicenceClaims, priv ed25519.PrivateKey) (string, protocol.LicenceClaims, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", claims, errors.New("licence: the private key is not an Ed25519 key")
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return "", claims, errors.New("licence: the private key has no Ed25519 public key")
	}
	claims.Format = protocol.LicenceTokenFormat
	claims.KeyID = KeyID(pub)
	if err := checkClaims(claims); err != nil {
		return "", claims, fmt.Errorf("licence: %w", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", claims, err
	}
	token, err := SignBytes(payload, priv)
	return token, claims, err
}

// Verify checks a token without any network: size, form, strict base64url,
// a signature by a trusted key, then the strict JSON of the claims, their
// format, the key id of the key that signed, readable times and an end of
// validity after the issue. Nothing of the payload is read before a trusted
// key verified it. Every refusal is an *Error with code licence_invalid.
// The end of validity is not compared to any clock here: see Decide.
func Verify(token string, keys *KeySet) (protocol.LicenceClaims, error) {
	var none protocol.LicenceClaims
	if len(token) > MaxTokenBytes {
		return none, invalid("the token is larger than %d bytes", MaxTokenBytes)
	}
	rest, ok := strings.CutPrefix(token, TokenPrefix)
	if !ok {
		return none, invalid("the token does not start with %q", TokenPrefix)
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return none, invalid("the token holds a character outside base64url")
		}
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 2 {
		return none, invalid("the token has %d parts after its prefix, want 2", len(parts))
	}
	payload, err := b64.DecodeString(parts[0])
	if err != nil || len(payload) == 0 {
		return none, invalid("the payload is not non-empty strict base64url")
	}
	sig, err := b64.DecodeString(parts[1])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return none, invalid("the signature is not %d bytes of strict base64url", ed25519.SignatureSize)
	}
	if keys.Len() == 0 {
		return none, invalid("this binary trusts no licence key")
	}
	signer := ""
	msg := message(payload)
	for _, id := range keys.IDs() {
		pub, _ := keys.lookup(id)
		if ed25519.Verify(pub, msg, sig) {
			signer = id
			break
		}
	}
	if signer == "" {
		return none, invalid("the signature matches no trusted key")
	}
	var c protocol.LicenceClaims
	if err := decodeStrict(payload, &c); err != nil {
		return none, invalid("claims: %v", err)
	}
	if c.KeyID != signer {
		return none, invalid("the claims name key %q, key %q signed them", c.KeyID, signer)
	}
	if err := checkClaims(c); err != nil {
		return none, invalid("%v", err)
	}
	return c, nil
}

// checkClaims checks the format, the identifiers and the times of claims.
func checkClaims(c protocol.LicenceClaims) error {
	if c.Format != protocol.LicenceTokenFormat {
		return fmt.Errorf("format %q, want %q", c.Format, protocol.LicenceTokenFormat)
	}
	if c.PlayerID == "" || c.DeviceID == "" {
		return errors.New("the claims name no Player or no Device")
	}
	if !protocol.ValidLicenceState(c.LicenceState) {
		return fmt.Errorf("unknown licence state %q", c.LicenceState)
	}
	issued, err := ParseTime(c.IssuedAt)
	if err != nil {
		return fmt.Errorf("issued_at: %v", err)
	}
	expires, err := ParseTime(c.ExpiresAt)
	if err != nil {
		return fmt.Errorf("expires_at: %v", err)
	}
	if !expires.After(issued) {
		return errors.New("expires_at is not after issued_at")
	}
	for name, v := range map[string]*string{"upload_until": c.Rights.UploadUntil, "hosting_until": c.Rights.HostingUntil} {
		if v != nil {
			if _, err := ParseTime(*v); err != nil {
				return fmt.Errorf("%s: %v", name, err)
			}
		}
	}
	return nil
}

// BoundedNow returns the bounded wall clock of AD-16: the latest of the
// system time, the build time of the binary and the last Service time seen.
// It serves the end of validity of a token only (INV-16); the end of the
// right to upload is judged by the Service.
func BoundedNow(system, build, lastService time.Time) time.Time {
	now := system
	for _, t := range []time.Time{build, lastService} {
		if t.After(now) {
			now = t
		}
	}
	return now
}

// TrialDaysLeft is the number of days of trial left at now, in days of 24
// hours rounded up, never negative. now is a time of the Service (INV-16):
// the web account space and the Daemon count the same days (story 6.3,
// E06-REQ-66).
func TrialDaysLeft(ends, now time.Time) int {
	left := ends.Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + 24*time.Hour - 1) / (24 * time.Hour))
}

// Decide judges the right to upload of verified claims for the Device
// deviceID of the Player playerID, at the bounded time now. It returns ""
// when the Device may upload, else the cause, a stable code:
// licence_invalid (another Device or Player, unreadable times),
// licence_expired (now at or after expires_at), licence_trial_ended or
// licence_refunded for a licence in that state, licence_device_limit (no
// seat), then, when upload_until is null, licence_trial_ended for a trial
// and licence_no_upload otherwise. now judges expires_at only: a past
// upload_until is left to the Service.
func Decide(c protocol.LicenceClaims, deviceID, playerID string, now time.Time) string {
	if c.DeviceID != deviceID || c.PlayerID != playerID {
		return protocol.CodeLicenceInvalid
	}
	expires, err := ParseTime(c.ExpiresAt)
	if err != nil {
		return protocol.CodeLicenceInvalid
	}
	if !now.Before(expires) {
		return protocol.CodeLicenceExpired
	}
	// The state comes before the seat, as in the refusal of the Service
	// (store.Entitlement.Denial): one situation, one cause.
	switch c.LicenceState {
	case protocol.LicenceTrialEnded:
		return protocol.CodeLicenceTrialEnded
	case protocol.LicenceRefunded:
		return protocol.CodeLicenceRefunded
	}
	if !c.Rights.DeviceSeat {
		return protocol.CodeLicenceDeviceLimit
	}
	// The end of the right to upload is left to the Service (follow-up
	// review of story 7.2): the only exception to INV-16 the ticket names is
	// the end of validity of the token, judged above. A token that grants a
	// right to upload (upload_until set) lets the upload go until expires_at;
	// past upload_until, the Service refuses it (403) and its refusal
	// suspends the upload the same way. A null upload_until is a statement
	// of the token, not a clock reading: no right to upload.
	if c.Rights.UploadUntil != nil {
		if _, err := ParseTime(*c.Rights.UploadUntil); err != nil {
			return protocol.CodeLicenceInvalid
		}
		return ""
	}
	switch c.LicenceState {
	case protocol.LicenceTrial, protocol.LicenceTrialEnded:
		return protocol.CodeLicenceTrialEnded
	case protocol.LicenceRefunded:
		return protocol.CodeLicenceRefunded
	}
	return protocol.CodeLicenceNoUpload
}

// MarshalPrivateKey writes a private key in PKCS#8 PEM.
func MarshalPrivateKey(priv ed25519.PrivateKey) ([]byte, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("licence: the private key is not an Ed25519 key")
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}), nil
}

// LoadPrivateKey reads a PKCS#8 PEM Ed25519 private key; any other content,
// key type or trailing block is refused. Its errors never quote the key.
func LoadPrivateKey(data []byte) (ed25519.PrivateKey, error) {
	block, rest := pem.Decode(data)
	if block == nil || block.Type != pemType {
		return nil, errors.New("not a PEM private key")
	}
	if len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("unexpected data after the PEM private key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("not a PKCS#8 private key")
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("not an Ed25519 private key")
	}
	return priv, nil
}

// decodeStrict decodes one JSON object without unknown fields nor trailing
// data.
func decodeStrict(data []byte, v any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("not a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after the JSON object")
	}
	return nil
}

// sortedKeys is used by KeySet.IDs.
func sortedKeys(m map[string]ed25519.PublicKey) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
