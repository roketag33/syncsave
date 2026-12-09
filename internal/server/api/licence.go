package api

import (
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// handleLicence answers GET /v1/licence (AD-15): the licence token of the
// Device, signed by the licence key and valid licence.Validity from the
// Service time (INV-16). The token travels in the body only, never in a log.
// Without a key: 503 licence_unavailable.
func (s *server) handleLicence(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.licenceKey == nil {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeLicenceUnavailable, "the service has no licence signing key")
		return
	}
	ent, err := s.store.Entitlement(r.Context(), dev.PlayerID, dev.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	issued := ent.Now.UTC().Truncate(time.Second)
	expires := issued.Add(licence.Validity)
	claims := protocol.LicenceClaims{
		PlayerID:     dev.PlayerID,
		DeviceID:     dev.ID,
		LicenceState: ent.State,
		IssuedAt:     licence.FormatTime(issued),
		ExpiresAt:    licence.FormatTime(expires),
		Rights: protocol.LicenceRights{
			UploadUntil:  formatTimePtr(ent.UploadUntil(expires)),
			DeviceSeat:   ent.Seated,
			HostingUntil: formatTimePtr(ent.HostingEndsAt),
		},
	}
	token, signed, err := licence.Sign(claims, s.licenceKey)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.LicenceResponse{Token: token, Licence: signed})
}

// uploadDenial reads the licence of the Device and returns the stable code
// of the refusal of a new Version, "" when it is allowed (INV-15). On a
// failure to read it answers 500 itself and returns ok false.
func (s *server) uploadDenial(w http.ResponseWriter, r *http.Request, dev store.Device) (code string, ok bool) {
	ent, err := s.store.Entitlement(r.Context(), dev.PlayerID, dev.ID)
	if err != nil {
		s.internalError(w, r, err)
		return "", false
	}
	return ent.Denial(), true
}

// licenceRefusal answers 403 with the stable code of a refusal of a new
// Version. Nothing was stored; the archives, the Saves, the history, the
// resolution of a Conflict and the restoration of a kept Version still work.
func (s *server) licenceRefusal(w http.ResponseWriter, r *http.Request, code string) {
	s.problem(w, r, http.StatusForbidden, code, licenceRefusalDetail(code))
}

func licenceRefusalDetail(code string) string {
	const recovery = "; new versions are refused, recovery still works"
	switch code {
	case protocol.CodeLicenceTrialEnded:
		return "the trial has ended" + recovery
	case protocol.CodeLicenceRefunded:
		return "the licence was refunded" + recovery
	case protocol.CodeLicenceDeviceLimit:
		return "this device holds none of the licence's device seats" + recovery
	}
	return "the licence does not allow new versions" + recovery
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := licence.FormatTime(*t)
	return &v
}
