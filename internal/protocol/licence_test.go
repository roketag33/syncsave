package protocol_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

func TestValidLicenceState(t *testing.T) {
	for _, s := range []string{"trial", "trial_ended", "preordered", "active", "refunded"} {
		if !protocol.ValidLicenceState(s) {
			t.Errorf("ValidLicenceState(%q) = false", s)
		}
	}
	for _, s := range []string{"", "Active", "expired", "licensed", "trial-ended"} {
		if protocol.ValidLicenceState(s) {
			t.Errorf("ValidLicenceState(%q) = true", s)
		}
	}
}

// INV-15: the causes of a suspended upload are licence refusals; the
// missing signing key of the Service is not one.
func TestIsLicenceRefusal(t *testing.T) {
	for _, c := range []string{
		protocol.CodeLicenceTrialEnded, protocol.CodeLicenceRefunded, protocol.CodeLicenceDeviceLimit,
		protocol.CodeLicenceNoUpload, protocol.CodeLicenceExpired, protocol.CodeLicenceInvalid,
	} {
		if !protocol.IsLicenceRefusal(c) {
			t.Errorf("IsLicenceRefusal(%q) = false", c)
		}
		if !strings.HasPrefix(c, "licence_") {
			t.Errorf("code %q does not start with licence_", c)
		}
	}
	for _, c := range []string{protocol.CodeLicenceUnavailable, protocol.CodeInvalidDeviceToken, protocol.CodeTooManyUploads, ""} {
		if protocol.IsLicenceRefusal(c) {
			t.Errorf("IsLicenceRefusal(%q) = true", c)
		}
	}
}

// The claims keep the order of fields of the contract, and null rights.
func TestLicenceClaimsJSON(t *testing.T) {
	c := protocol.LicenceClaims{
		Format:       protocol.LicenceTokenFormat,
		KeyID:        "0011223344556677",
		PlayerID:     "p",
		DeviceID:     "d",
		LicenceState: protocol.LicenceActive,
		IssuedAt:     "2026-12-01T10:00:00Z",
		ExpiresAt:    "2026-12-31T10:00:00Z",
		Rights:       protocol.LicenceRights{DeviceSeat: true},
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"format":"syncsave-licence-token-v1","key_id":"0011223344556677","player_id":"p","device_id":"d",` +
		`"licence_state":"active","issued_at":"2026-12-01T10:00:00Z","expires_at":"2026-12-31T10:00:00Z",` +
		`"rights":{"upload_until":null,"device_seat":true,"hosting_until":null}}`
	if string(b) != want {
		t.Errorf("claims = %s\nwant     %s", b, want)
	}
}
