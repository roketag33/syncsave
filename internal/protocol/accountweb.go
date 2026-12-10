package protocol

// Stable codes of the licence key and of the web account space (story 7.3).
const (
	// CodeLicenceKeyInvalid: no licence nor preorder has this key, or its
	// purchase was refunded before it was attached to an account
	// (E07-REQ-74).
	CodeLicenceKeyInvalid = "licence_key_invalid"
	// CodeLicenceKeyOtherAccount: the key belongs to a licence attached to
	// another account; nothing was changed (E07-REQ-72).
	CodeLicenceKeyOtherAccount = "licence_key_other_account"
	// CodeTooManyKeyAttempts: too many unknown keys from this address in an
	// hour; the address is refused for an hour (E07-REQ-75).
	CodeTooManyKeyAttempts = "too_many_key_attempts"
)

// DeviceTypeWeb is the type of the Device row of a web session (AD-14).
// No client may declare it (ValidDeviceType refuses it); a web session holds
// no seat and is not listed among the Devices.
const DeviceTypeWeb = "web"

// Outcomes of a licence key.
const (
	// KeyJoined: the key belongs to a licence attached to an account; the
	// Device without an account joined it (E07-REQ-69).
	KeyJoined = "joined"
	// KeyCreated: the key belonged to no account; an account was created
	// for the Device, its licence active, without a trial (E07-REQ-70).
	KeyCreated = "created"
	// KeyAttached: the key was attached to the account of the caller, whose
	// licence is now active (E07-REQ-71).
	KeyAttached = "attached"
	// KeyAlreadyAttached: the key was already attached to the account of
	// the caller; nothing changed.
	KeyAlreadyAttached = "already_attached"
)

// MaxLicenceKeyLength bounds a licence key as typed, in bytes: a longer one
// is unknown without a query.
const MaxLicenceKeyLength = 256

// LicenceKeyRequest is the body of POST /v1/licence/key: a linked Device
// gives a licence key for its account. The key is read without spaces,
// dashes nor case (E07-REQ-73).
type LicenceKeyRequest struct {
	LicenceKey string `json:"licence_key"`
}

// LicenceKeyResponse answers POST /v1/licence/key: the outcome (attached or
// already_attached) and the licence state of the account after it.
type LicenceKeyResponse struct {
	Outcome      string `json:"outcome"`
	LicenceState string `json:"licence_state"`
}

// KeyRecoveryRequest is the body of POST /v1/accounts/recovery, without a
// token: a Device without an account gives a licence key, with its name and
// type as for POST /v1/accounts.
type KeyRecoveryRequest struct {
	LicenceKey string `json:"licence_key"`
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// KeyRecoveryResponse answers POST /v1/accounts/recovery: the outcome
// (joined or created), the new Device and its token, given once, and the
// licence state of the account.
type KeyRecoveryResponse struct {
	Outcome      string `json:"outcome"`
	PlayerID     string `json:"player_id"`
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	DeviceType   string `json:"device_type"`
	DeviceToken  string `json:"device_token"`
	LicenceState string `json:"licence_state"`
}

// AccountLinkResponse answers POST /v1/account-links: the path of a
// single-use access link to the web account space ("/account/open?t=sal_…"),
// which the Daemon joins to the address of the Service it knows, and its
// expiry, RFC 3339 in UTC by the Service clock (INV-16). The link names no
// Player and holds no personal data.
type AccountLinkResponse struct {
	Path      string `json:"path"`
	ExpiresAt string `json:"expires_at"`
}
