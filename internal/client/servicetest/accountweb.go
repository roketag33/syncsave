package servicetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// AccountLinkValidity is how long an access link to the web account space
// of the fake Service stays valid, on its clock (Now, Advance), as on the
// real Service.
const AccountLinkValidity = 10 * time.Minute

// licenceKey is a licence key the fake Service knows (story 7.3): the
// Player it is attached to ("" for none) and whether its purchase was
// refunded.
type licenceKey struct {
	player   string
	refunded bool
}

// normalKey reads a licence key without spaces, dashes nor case, as the
// Service does.
func normalKey(key string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, key))
}

// AddLicenceKey makes the fake Service know a licence key: attached to
// player, or to no account when player is ""; a refunded key that is not
// attached is unknown. The key is read without spaces, dashes nor case.
func (s *Service) AddLicenceKey(key, player string, refunded bool) {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	if s.keys == nil {
		s.keys = map[string]*licenceKey{}
	}
	s.keys[normalKey(key)] = &licenceKey{player: player, refunded: refunded}
}

// LicenceKeyPlayer returns the Player a licence key is attached to, "" for
// none, and whether the fake Service knows the key.
func (s *Service) LicenceKeyPlayer(key string) (string, bool) {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	k, ok := s.keys[normalKey(key)]
	if !ok {
		return "", false
	}
	return k.player, true
}

// AccountLinks returns the tokens of the access links issued so far,
// oldest first: sal_ and 43 base64url characters.
func (s *Service) AccountLinks() []string {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	return slices.Clone(s.accountLinks)
}

// createAccountLink answers POST /v1/account-links with a new single-use
// token in the path of the account space, valid AccountLinkValidity from
// the clock of the fake Service (INV-16: never the clock of a Device).
func (s *Service) createAccountLink(w http.ResponseWriter, _ *http.Request, _ device) {
	s.devMu.Lock()
	now := s.clock.UTC().Truncate(time.Second)
	token := fmt.Sprintf("sal_fakeAccountLink%028d", len(s.accountLinks)+1)
	s.accountLinks = append(s.accountLinks, token)
	s.devMu.Unlock()
	writeJSON(w, http.StatusOK, protocol.AccountLinkResponse{
		Path: "/account/open?t=" + token, ExpiresAt: now.Add(AccountLinkValidity).Format(time.RFC3339),
	})
}

// knownKey returns the licence key of a request, nil when it is unknown:
// absent, too long, or refunded before it was attached. Call it with devMu
// held.
func (s *Service) knownKey(raw string) *licenceKey {
	if len(raw) > protocol.MaxLicenceKeyLength {
		return nil
	}
	k, ok := s.keys[normalKey(raw)]
	if !ok || (k.player == "" && k.refunded) {
		return nil
	}
	return k
}

// activateLicence makes the licence of the fake Player active once a key
// was attached to it; the fake Service models the licence of that Player
// only (licence.go).
func (s *Service) activateLicence(player string) {
	if player != PlayerID {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.licenceOf()
	l.state = protocol.LicenceActive
	s.lic = l
}

// enterLicenceKey answers POST /v1/licence/key: unknown 404, attached to
// another Player 409, already attached to the Player of the token, or
// attached to it now; its licence is then active.
func (s *Service) enterLicenceKey(w http.ResponseWriter, r *http.Request, d device) {
	var req protocol.LicenceKeyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.devMu.Lock()
	k := s.knownKey(req.LicenceKey)
	outcome := ""
	switch {
	case k == nil:
	case k.player == d.player:
		outcome = protocol.KeyAlreadyAttached
	case k.player != "":
		s.devMu.Unlock()
		problem(w, http.StatusConflict, protocol.CodeLicenceKeyOtherAccount)
		return
	default:
		k.player = d.player
		outcome = protocol.KeyAttached
	}
	s.devMu.Unlock()
	if k == nil {
		problem(w, http.StatusNotFound, protocol.CodeLicenceKeyInvalid)
		return
	}
	s.activateLicence(d.player)
	writeJSON(w, http.StatusOK, protocol.LicenceKeyResponse{Outcome: outcome, LicenceState: protocol.LicenceActive})
}

// recoverByKey answers POST /v1/accounts/recovery: unknown 404; a key
// attached to a Player gives it a new Device (joined); a key attached to no
// one gives a new Player, its licence active without a trial, and its first
// Device (created).
func (s *Service) recoverByKey(w http.ResponseWriter, r *http.Request) {
	var req protocol.KeyRecoveryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	name, okName := protocol.CleanDeviceName(req.DeviceName)
	typ, okType := protocol.ValidDeviceType(req.DeviceType)
	if !okName || !okType {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.devMu.Lock()
	k := s.knownKey(req.LicenceKey)
	if k == nil {
		s.devMu.Unlock()
		problem(w, http.StatusNotFound, protocol.CodeLicenceKeyInvalid)
		return
	}
	outcome := protocol.KeyJoined
	if k.player == "" {
		k.player = s.nextID(3)
		outcome = protocol.KeyCreated
	}
	dv := s.newDevice(k.player, name, typ)
	s.devMu.Unlock()
	s.activateLicence(dv.player)
	writeJSON(w, http.StatusOK, protocol.KeyRecoveryResponse{
		Outcome: outcome, PlayerID: dv.player, DeviceID: dv.id, DeviceName: dv.name, DeviceType: dv.typ,
		DeviceToken: dv.token, LicenceState: protocol.LicenceActive,
	})
}
