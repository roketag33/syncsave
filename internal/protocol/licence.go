package protocol

// States of the licence of a Player (E07, PRD « États d'une licence »).
// The Service alone moves a licence from one state to another, by its own
// clock (INV-16).
const (
	LicenceTrial      = "trial"
	LicenceTrialEnded = "trial_ended"
	LicencePreordered = "preordered"
	LicenceActive     = "active"
	LicenceRefunded   = "refunded"
)

// LicenceTokenFormat names the format of a licence token and starts the
// message it signs (contracts/licence/licence-token.md).
const LicenceTokenFormat = "syncsave-licence-token-v1"

// Stable codes of the licence (E07). The first six are causes of a
// suspended upload: the Service answers 403 with one of the first four, the
// Daemon finds the others with its token (INV-15). A suspended upload never
// removes nor overwrites a local Version (INV-3).
const (
	// CodeLicenceTrialEnded: the trial of the Player has ended.
	CodeLicenceTrialEnded = "licence_trial_ended"
	// CodeLicenceRefunded: the licence of the Player was refunded.
	CodeLicenceRefunded = "licence_refunded"
	// CodeLicenceDeviceLimit: the Device holds none of the three seats of
	// the licence.
	CodeLicenceDeviceLimit = "licence_device_limit"
	// CodeLicenceNoUpload: the licence gives no right to upload.
	CodeLicenceNoUpload = "licence_no_upload"
	// CodeLicenceExpired: the licence token of the Device is past its end of
	// validity (30 days offline, OQ-30).
	CodeLicenceExpired = "licence_expired"
	// CodeLicenceInvalid: the licence token cannot be verified, or names
	// another Device or Player.
	CodeLicenceInvalid = "licence_invalid"
	// CodeLicenceUnavailable: the Service holds no licence signing key.
	CodeLicenceUnavailable = "licence_unavailable"
)

// ValidLicenceState reports whether s is one of the five states of a
// licence.
func ValidLicenceState(s string) bool {
	switch s {
	case LicenceTrial, LicenceTrialEnded, LicencePreordered, LicenceActive, LicenceRefunded:
		return true
	}
	return false
}

// IsLicenceRefusal reports whether code suspends the upload for a licence
// reason: the Daemon then keeps the Version in its queue and its files where
// they are (INV-3, INV-15).
func IsLicenceRefusal(code string) bool {
	switch code {
	case CodeLicenceTrialEnded, CodeLicenceRefunded, CodeLicenceDeviceLimit,
		CodeLicenceNoUpload, CodeLicenceExpired, CodeLicenceInvalid:
		return true
	}
	return false
}

// LicenceRights are the rights a licence token gives its Device. Times are
// RFC 3339 in UTC, to the second, by the Service clock (INV-16).
// UploadUntil is nil when the Device may not upload; HostingUntil is nil
// without a hosted option.
type LicenceRights struct {
	UploadUntil  *string `json:"upload_until"`
	DeviceSeat   bool    `json:"device_seat"`
	HostingUntil *string `json:"hosting_until"`
}

// LicenceClaims is the signed payload of a licence token, in this order of
// fields. IssuedAt and ExpiresAt are RFC 3339 in UTC, to the second, by the
// Service clock; ExpiresAt is 30 days after IssuedAt.
type LicenceClaims struct {
	Format       string        `json:"format"`
	KeyID        string        `json:"key_id"`
	PlayerID     string        `json:"player_id"`
	DeviceID     string        `json:"device_id"`
	LicenceState string        `json:"licence_state"`
	IssuedAt     string        `json:"issued_at"`
	ExpiresAt    string        `json:"expires_at"`
	Rights       LicenceRights `json:"rights"`
}

// LicenceResponse answers GET /v1/licence: the token, to keep as it is, and
// its claims in clear for display. The Daemon trusts the claims only once
// it has verified the token.
type LicenceResponse struct {
	Token   string        `json:"token"`
	Licence LicenceClaims `json:"licence"`
}
