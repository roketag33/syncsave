package servicetest

import (
	"crypto/ed25519"
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
)

// licenceState is the licence of the fake Player (story 7.2): the key that
// signs its tokens (nil: GET /v1/licence answers 503 licence_unavailable),
// its state, whether its Devices hold a seat, and the code of the 403 that
// refuses an upload ("" accepts every upload).
type licenceState struct {
	key    ed25519.PrivateKey
	state  string
	seated bool
	denied string
}

// licenceOf returns the licence of the fake Player; a Service that was
// never told otherwise is in trial, every Device seated, uploads accepted.
// Call it with s.mu held.
func (s *Service) licenceOf() licenceState {
	l := s.lic
	if l.state == "" {
		l.state, l.seated = protocol.LicenceTrial, true
	}
	return l
}

// SetLicenceKey makes GET /v1/licence sign its tokens with priv.
func (s *Service) SetLicenceKey(priv ed25519.PrivateKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.licenceOf()
	l.key = priv
	s.lic = l
}

// SetLicence sets the licence the next tokens carry, whether the Devices
// hold a seat, and the code of the 403 that refuses PUT /v1/blobs and the
// commit of a Version new to its Save, as the Service does without a right
// to upload; an empty uploadDenied accepts them.
func (s *Service) SetLicence(state string, seated bool, uploadDenied string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.licenceOf()
	l.state, l.seated, l.denied = state, seated, uploadDenied
	s.lic = l
}

// LicenceCalls returns the number of GET /v1/licence received.
func (s *Service) LicenceCalls() int { return s.Calls(http.MethodGet, "/v1/licence") }

// getLicence answers GET /v1/licence with a token signed for the Device,
// issued at the clock of the fake Service (Now, Advance) and valid 30 days.
// The trial of the fake Player ends 14 days after receivedBase: a token
// issued later says trial_ended, without a right to upload.
func (s *Service) getLicence(w http.ResponseWriter, _ *http.Request, d device) {
	s.mu.Lock()
	l := s.licenceOf()
	s.mu.Unlock()
	if l.key == nil {
		problem(w, http.StatusServiceUnavailable, protocol.CodeLicenceUnavailable)
		return
	}
	issued := s.Now().UTC().Truncate(time.Second)
	expires := issued.Add(licence.Validity)
	// The trial ends lazily on the clock of the Service, as in the store.
	state, trialEnd := l.state, receivedBase.AddDate(0, 0, trialDays)
	if state == protocol.LicenceTrial && !issued.Before(trialEnd) {
		state = protocol.LicenceTrialEnded
	}
	var until *string
	if l.seated {
		switch state {
		case protocol.LicenceActive, protocol.LicencePreordered:
			v := licence.FormatTime(expires)
			until = &v
		case protocol.LicenceTrial:
			end := trialEnd
			if expires.Before(end) {
				end = expires
			}
			v := licence.FormatTime(end)
			until = &v
		}
	}
	token, claims, err := licence.Sign(protocol.LicenceClaims{
		PlayerID: d.player, DeviceID: d.id, LicenceState: state,
		IssuedAt: licence.FormatTime(issued), ExpiresAt: licence.FormatTime(expires),
		Rights: protocol.LicenceRights{UploadUntil: until, DeviceSeat: l.seated},
	}, l.key)
	if err != nil {
		problem(w, http.StatusInternalServerError, protocol.CodeInternalError)
		return
	}
	writeJSON(w, http.StatusOK, protocol.LicenceResponse{Token: token, Licence: claims})
}

// uploadDenied answers 403 with the refusal code of the licence, if any,
// and reports whether it did.
func (s *Service) uploadDenied(w http.ResponseWriter) bool {
	s.mu.Lock()
	code := s.licenceOf().denied
	s.mu.Unlock()
	if code == "" {
		return false
	}
	problem(w, http.StatusForbidden, code)
	return true
}

// deniesNew answers 403 with the refusal code of the licence when req
// commits a Version its Save does not keep yet, and reports whether it did:
// a restoration of a kept Version stays accepted (INV-15). Call it with
// s.mu held.
func (s *Service) deniesNew(w http.ResponseWriter, req protocol.CommitRequest) bool {
	code := s.licenceOf().denied
	if code == "" {
		return false
	}
	if sv, ok := s.saves[req.Key]; ok {
		for _, v := range sv.versions {
			if v.id == req.VersionID {
				return false
			}
		}
	}
	problem(w, http.StatusForbidden, code)
	return true
}
