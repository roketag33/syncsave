package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

// The access link to the web account space and the licence key (story
// 7.3). The access link token and the licence key travel in bodies and
// answers only, never in a path of /v1, and are never logged nor echoed in
// a detail. No route asks for a password or an email address (INV-20).

// AccountWebStore is the part of the database of the access links and of
// the licence keys.
type AccountWebStore interface {
	CreateAccountLink(ctx context.Context, issuer store.Device, digest [32]byte) (time.Time, error)
	RedeemLicenceKey(ctx context.Context, playerID, key string) (store.KeyResult, error)
	RecoverByKeyLimited(ctx context.Context, key string, in store.NewAccount, allowCreate bool) (store.Recovery, error)
}

// handleAccountLink answers POST /v1/account-links (E07-REQ-61): a new
// single-use access link to the web account space, valid 10 minutes by the
// Service clock, for the account of the Device. Its token names no Player;
// only its digest is kept.
func (s *server) handleAccountLink(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.accountWeb == nil {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "the web account space is not configured on this Service")
		return
	}
	token, digest := web.NewAccountLinkToken()
	expires, err := s.accountWeb.CreateAccountLink(r.Context(), dev, digest)
	if errors.Is(err, store.ErrUnknownToken) {
		s.unauthorized(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.AccountLinkResponse{
		Path:      web.AccountOpenPath + "?t=" + url.QueryEscape(token),
		ExpiresAt: expires.UTC().Format(time.RFC3339),
	})
}

// admitKey admits a licence key from the client of r: a blocked address is
// refused before anything is read (E07-REQ-75). The returned function
// settles the attempt; wrong counts it.
func (s *server) admitKey(w http.ResponseWriter, r *http.Request) (func(wrong bool), bool) {
	key := s.clientKey(r)
	if ok, retry := s.keys.Admit(key); !ok {
		s.tooMany(w, r, retry, protocol.CodeTooManyKeyAttempts, "too many unknown licence keys from this address; retry later")
		return nil, false
	}
	return func(wrong bool) { s.keys.Done(key, wrong) }, true
}

// handleLicenceKey answers POST /v1/licence/key: a linked Device gives a
// licence key for its account (E07-REQ-71 to E07-REQ-74). Only unknown keys
// count in the limit of 10 per hour and per address.
func (s *server) handleLicenceKey(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if s.accountWeb == nil {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "the licence keys are not configured on this Service")
		return
	}
	done, ok := s.admitKey(w, r)
	if !ok {
		return
	}
	wrong := false
	defer func() { done(wrong) }()
	var req protocol.LicenceKeyRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON licence key request") {
		return
	}
	res, err := s.accountWeb.RedeemLicenceKey(r.Context(), dev.PlayerID, req.LicenceKey)
	switch {
	case errors.Is(err, store.ErrLicenceKeyUnknown):
		wrong = true
		s.problem(w, r, http.StatusNotFound, protocol.CodeLicenceKeyInvalid, "this licence key is not recognized")
		return
	case errors.Is(err, store.ErrLicenceKeyOtherAccount):
		s.problem(w, r, http.StatusConflict, protocol.CodeLicenceKeyOtherAccount, "this licence key belongs to another account")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.LicenceKeyResponse{Outcome: res.Outcome, LicenceState: res.LicenceState})
}

// handleRecovery answers POST /v1/accounts/recovery, without a token: a
// Device without an account gives a licence key (E07-REQ-69, E07-REQ-70).
// A key attached to an account adds the Device to it; a key attached to no
// account creates an account whose licence is active, without a trial. The
// device token is given once. Unknown keys count in the limit of the keys;
// only a creation is refused by, and counts in, the limit of the account
// creations: a key attached to an account joins it from any address.
func (s *server) handleRecovery(w http.ResponseWriter, r *http.Request, _ store.Device) {
	if s.accountWeb == nil {
		s.problem(w, r, http.StatusServiceUnavailable, protocol.CodeSyncDisabled, "the licence keys are not configured on this Service")
		return
	}
	done, ok := s.admitKey(w, r)
	if !ok {
		return
	}
	wrong := false
	defer func() { done(wrong) }()
	var req protocol.KeyRecoveryRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON key recovery request") {
		return
	}
	name, typ, ok := s.deviceIdentity(w, r, req.DeviceName, req.DeviceType)
	if !ok {
		return
	}
	// The limit of account creations only refuses and counts a creation: a
	// key attached to an account joins it even from an address at the
	// limit.
	client := s.clientKey(r)
	canCreate, retry := s.accounts.admit(client, s.now())
	created := false
	if canCreate {
		defer func() { s.accounts.done(client, s.now(), created) }()
	}
	token, digest := NewDeviceToken()
	rec, err := s.accountWeb.RecoverByKeyLimited(r.Context(), req.LicenceKey, store.NewAccount{Name: name, Type: typ, TokenSHA256: digest[:]}, canCreate)
	switch {
	case errors.Is(err, store.ErrLicenceKeyUnknown):
		wrong = true
		s.problem(w, r, http.StatusNotFound, protocol.CodeLicenceKeyInvalid, "this licence key is not recognized")
		return
	case errors.Is(err, store.ErrAccountCreationRefused):
		s.tooMany(w, r, retry, protocol.CodeTooManyAccounts, "too many accounts were created from this address; retry later")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	created = rec.Outcome == protocol.KeyCreated
	writeJSON(w, http.StatusOK, protocol.KeyRecoveryResponse{
		Outcome:      rec.Outcome,
		PlayerID:     rec.Device.PlayerID,
		DeviceID:     rec.Device.ID,
		DeviceName:   rec.Device.Name,
		DeviceType:   rec.Device.Type,
		DeviceToken:  token,
		LicenceState: rec.LicenceState,
	})
}
