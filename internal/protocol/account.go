package protocol

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Stable error codes of the account, pairing and Device routes of /v1
// (E07). Validation errors keep CodeInvalidRequest.
const (
	// CodePairingCodeInvalid: the pairing code is malformed or unknown.
	CodePairingCodeInvalid = "pairing_code_invalid"
	// CodePairingCodeExpired: the pairing code is older than its 10 minutes.
	CodePairingCodeExpired = "pairing_code_expired"
	// CodePairingCodeUsed: the pairing code was already approved, or its
	// device token was already collected.
	CodePairingCodeUsed = "pairing_code_used"
	// CodePairingNotFound: the wait token is malformed or unknown.
	CodePairingNotFound = "pairing_not_found"
	// CodeTooManyCodeAttempts: too many wrong pairing codes from one address.
	CodeTooManyCodeAttempts = "too_many_code_attempts"
	// CodeTooManyAccounts: too many accounts created from one address.
	CodeTooManyAccounts = "too_many_accounts"
	// CodeTooManyPairings: too many pairing codes asked from one address.
	CodeTooManyPairings = "too_many_pairings"
	// CodeDeviceNotFound: no Device of this id for the Player.
	CodeDeviceNotFound = "device_not_found"
	// CodeCurrentDevice: the Device of the token cannot remove itself.
	CodeCurrentDevice = "current_device"
)

// Types of Device a client may declare. "web", reserved for the web
// session of story 7.3, is refused by the API.
const (
	DeviceTypePC        = "pc"
	DeviceTypeSteamDeck = "steam_deck"
	DeviceTypeHandheld  = "handheld"
	DeviceTypeAndroid   = "android"
)

// States of a Device in DeviceRecord.
const (
	DeviceStateActive  = "active"
	DeviceStateRemoved = "removed"
)

// Statuses of PairingTokenResponse.
const (
	PairingPending  = "pending"
	PairingApproved = "approved"
)

// MaxDeviceNameRunes caps a Device name.
const MaxDeviceNameRunes = 64

// AccountRequest is the body of POST /v1/accounts: the first Device creates
// the account of a new Player, without any question (INV-20). An empty
// device_type means "pc".
type AccountRequest struct {
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// AccountResponse answers POST /v1/accounts. DeviceToken is shown once; the
// Service keeps only its SHA-256 digest. TrialStartedAt is the Service
// clock (INV-16); TrialEndsAt is 14 days later.
type AccountResponse struct {
	PlayerID       string    `json:"player_id"`
	DeviceID       string    `json:"device_id"`
	DeviceName     string    `json:"device_name"`
	DeviceType     string    `json:"device_type"`
	DeviceToken    string    `json:"device_token"`
	TrialStartedAt time.Time `json:"trial_started_at"`
	TrialEndsAt    time.Time `json:"trial_ends_at"`
}

// PairingRequest is the body of POST /v1/pairings: the Device that wants to
// join an account asks for a pairing code (RFC 8628 style).
type PairingRequest struct {
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// PairingResponse answers POST /v1/pairings. PairingCode is shown to the
// player as XXXX-XXXX and typed on a linked Device; WaitToken stays on the
// joining Device, which collects its device token with it every IntervalMS.
// ExpiresAt is the Service clock; ExpiresInMS is the validity left when the
// Service answered.
type PairingResponse struct {
	PairingCode string    `json:"pairing_code"`
	WaitToken   string    `json:"wait_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	ExpiresInMS int64     `json:"expires_in_ms"`
	IntervalMS  int64     `json:"interval_ms"`
}

// PairingTokenRequest is the body of POST /v1/pairings/token.
type PairingTokenRequest struct {
	WaitToken string `json:"wait_token"`
}

// PairingTokenResponse answers POST /v1/pairings/token: "pending" until a
// linked Device approves the code, then "approved" once, with the new
// Device and its token; the fields of the Device are absent while pending.
type PairingTokenResponse struct {
	Status      string `json:"status"`
	PlayerID    string `json:"player_id,omitempty"`
	DeviceID    string `json:"device_id,omitempty"`
	DeviceName  string `json:"device_name,omitempty"`
	DeviceType  string `json:"device_type,omitempty"`
	DeviceToken string `json:"device_token,omitempty"`
}

// ApprovalRequest is the body of POST /v1/pairings/approval: a linked
// Device approves the code the joining Device shows.
type ApprovalRequest struct {
	PairingCode string `json:"pairing_code"`
}

// ApprovalResponse answers an approval with the Device that will join.
type ApprovalResponse struct {
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// DeviceRecord is a Device of the Player. LastSeenAt and CreatedAt are RFC
// 3339 in UTC, by the Service clock (INV-16); LastSeenAt is nil when the
// Device never called the Service. Current marks the Device of the token.
type DeviceRecord struct {
	DeviceID   string  `json:"device_id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	State      string  `json:"state"`
	LastSeenAt *string `json:"last_seen_at"`
	CreatedAt  string  `json:"created_at"`
	Current    bool    `json:"current"`
}

// DevicesResponse answers GET /v1/devices: every Device of the Player,
// removed ones included, ordered by created_at then device_id.
type DevicesResponse struct {
	Devices []DeviceRecord `json:"devices"`
}

// RenameDeviceRequest is the body of PATCH /v1/devices/{device_id}.
type RenameDeviceRequest struct {
	Name string `json:"name"`
}

// FormatTime writes a Service time as in DeviceRecord: RFC 3339 in UTC,
// to the second.
func FormatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// PairingAlphabet holds the 31 signs of a pairing code: digits and capital
// letters without 0, O, 1, I and L, which read alike.
const PairingAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// PairingCodeLength is the number of signs of a pairing code.
const PairingCodeLength = 8

// FormatPairingCode writes the 8 signs of a code as two groups of four,
// XXXX-XXXX. A code of another length is returned as it is.
func FormatPairingCode(code string) string {
	if len(code) != PairingCodeLength {
		return code
	}
	return code[:4] + "-" + code[4:]
}

// NormalizePairingCode reads a code as typed: spaces and dashes are
// dropped and letters put in upper case. It returns the 8 signs and true
// only when each one is in PairingAlphabet.
func NormalizePairingCode(typed string) (string, bool) {
	var b strings.Builder
	for _, r := range typed {
		switch {
		case r == '-' || unicode.IsSpace(r):
			continue
		case r >= 'a' && r <= 'z':
			r -= 'a' - 'A'
		}
		if r > unicode.MaxASCII || !strings.ContainsRune(PairingAlphabet, r) {
			return "", false
		}
		b.WriteRune(r)
		if b.Len() > PairingCodeLength {
			return "", false
		}
	}
	if b.Len() != PairingCodeLength {
		return "", false
	}
	return b.String(), true
}

// CleanDeviceName checks a Device name: spaces at both ends are dropped;
// the rest must be valid UTF-8 of 1 to 64 runes, without a control
// character (Cc), an invisible format character (Cf: U+200B, U+202E…) or a
// line or paragraph separator, and with at least one visible character, so
// that no name shows empty or reorders the text around it.
func CleanDeviceName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxDeviceNameRunes ||
		strings.IndexFunc(name, forbiddenInName) >= 0 || strings.IndexFunc(name, visibleInName) < 0 {
		return "", false
	}
	return name, true
}

// forbiddenInName reports a rune a Device name never holds: a control or
// format character, or a line or paragraph separator.
func forbiddenInName(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

// blankLetters are runes that Unicode files as letters or symbols but that
// show nothing: the Hangul fillers (U+115F, U+1160, U+3164, U+FFA0) and
// the blank Braille pattern (U+2800).
var blankLetters = map[rune]bool{0x115F: true, 0x1160: true, 0x3164: true, 0xFFA0: true, 0x2800: true}

// visibleInName reports a rune that shows: a letter, a number, a
// punctuation sign or a symbol, apart from blankLetters. Spaces and marks
// alone show nothing.
func visibleInName(r rune) bool {
	return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) && !blankLetters[r]
}

// ValidDeviceType checks the type a client declares and returns the type
// to record: an empty type is "pc"; "web" and unknown types are refused.
func ValidDeviceType(t string) (string, bool) {
	switch t {
	case "":
		return DeviceTypePC, true
	case DeviceTypePC, DeviceTypeSteamDeck, DeviceTypeHandheld, DeviceTypeAndroid:
		return t, true
	}
	return "", false
}
