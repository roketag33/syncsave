package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

// The account, pairing and Device routes (E07). Tokens, pairing codes and
// wait tokens travel in bodies only, never in a path or a query, and are
// never logged nor echoed in a detail; the Service keeps only their SHA-256
// digests (E07-REQ-13). No route asks for a password or an email address
// (INV-20).

// handleCreateAccount answers POST /v1/accounts, without a token: the first
// Device creates the account of a new Player, in trial from now by the
// Service clock, and receives its device token once (E07-REQ-01 to
// E07-REQ-03). At most maxAccountsPerHour successful creations per client
// address (E07-REQ-12).
func (s *server) handleCreateAccount(w http.ResponseWriter, r *http.Request, _ store.Device) {
	key := s.clientKey(r)
	if ok, retry := s.accounts.admit(key, s.now()); !ok {
		s.tooMany(w, r, retry, protocol.CodeTooManyAccounts, "too many accounts were created from this address; retry later")
		return
	}
	created := false
	defer func() { s.accounts.done(key, s.now(), created) }()
	var req protocol.AccountRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON account request") {
		return
	}
	name, typ, ok := s.deviceIdentity(w, r, req.DeviceName, req.DeviceType)
	if !ok {
		return
	}
	token, digest := NewDeviceToken()
	acc, err := s.store.CreateAccount(r.Context(), store.NewAccount{Name: name, Type: typ, TokenSHA256: digest[:]})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	created = true
	writeJSON(w, http.StatusCreated, protocol.AccountResponse{
		PlayerID:       acc.Device.PlayerID,
		DeviceID:       acc.Device.ID,
		DeviceName:     acc.Device.Name,
		DeviceType:     acc.Device.Type,
		DeviceToken:    token,
		TrialStartedAt: acc.TrialStartedAt,
		TrialEndsAt:    acc.TrialStartedAt.Add(store.TrialDays * 24 * time.Hour),
	})
}

// handleCreatePairing answers POST /v1/pairings, without a token: the
// Device that wants to join an account receives a pairing code to show and
// a wait token to keep (E07-REQ-04). At most maxPairingsPerHour codes per
// client address.
func (s *server) handleCreatePairing(w http.ResponseWriter, r *http.Request, _ store.Device) {
	key := s.clientKey(r)
	if ok, retry := s.pairings.admit(key, s.now()); !ok {
		s.tooMany(w, r, retry, protocol.CodeTooManyPairings, "too many pairing codes were asked from this address; retry later")
		return
	}
	issued := false
	defer func() { s.pairings.done(key, s.now(), issued) }()
	var req protocol.PairingRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON pairing request") {
		return
	}
	name, typ, ok := s.deviceIdentity(w, r, req.DeviceName, req.DeviceType)
	if !ok {
		return
	}
	wait, waitDigest := NewWaitToken()
	var code string
	var pairing store.Pairing
	err := store.ErrPairingCodeTaken
	for i := 0; i < maxCodeDraws && errors.Is(err, store.ErrPairingCodeTaken); i++ {
		var codeDigest [32]byte
		code, codeDigest = NewPairingCode()
		pairing, err = s.store.CreatePairing(r.Context(), store.NewPairing{
			CodeSHA256: codeDigest[:], WaitSHA256: waitDigest[:], Name: name, Type: typ, TTL: PairingTTL,
		})
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	issued = true
	writeJSON(w, http.StatusCreated, protocol.PairingResponse{
		PairingCode: code,
		WaitToken:   wait,
		ExpiresAt:   pairing.ExpiresAt,
		ExpiresInMS: PairingTTL.Milliseconds(),
		IntervalMS:  PairingInterval.Milliseconds(),
	})
}

// handleCollectPairing answers POST /v1/pairings/token, without a token:
// the joining Device collects its device token with its wait token, once,
// after a linked Device approved the code (E07-REQ-07). Its Device is
// created only now.
func (s *server) handleCollectPairing(w http.ResponseWriter, r *http.Request, _ store.Device) {
	var req protocol.PairingTokenRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON pairing token request") {
		return
	}
	if !wellFormedWaitToken(req.WaitToken) {
		s.problem(w, r, http.StatusNotFound, protocol.CodePairingNotFound, "no such pairing")
		return
	}
	waitDigest := HashWaitToken(req.WaitToken)
	token, digest := NewDeviceToken()
	res, err := s.store.CollectPairing(r.Context(), waitDigest[:], digest[:])
	switch {
	case errors.Is(err, store.ErrPairingNotFound):
		s.problem(w, r, http.StatusNotFound, protocol.CodePairingNotFound, "no such pairing")
		return
	case errors.Is(err, store.ErrPairingUsed):
		s.problem(w, r, http.StatusConflict, protocol.CodePairingCodeUsed, "the device token of this pairing was already collected")
		return
	case errors.Is(err, store.ErrPairingExpired):
		s.problem(w, r, http.StatusGone, protocol.CodePairingCodeExpired, "the pairing code expired; ask for a new one")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	if !res.Approved {
		// The drawn token is dropped: its digest was not stored.
		writeJSON(w, http.StatusOK, protocol.PairingTokenResponse{Status: protocol.PairingPending})
		return
	}
	writeJSON(w, http.StatusOK, protocol.PairingTokenResponse{
		Status:      protocol.PairingApproved,
		PlayerID:    res.Device.PlayerID,
		DeviceID:    res.Device.ID,
		DeviceName:  res.Device.Name,
		DeviceType:  res.Device.Type,
		DeviceToken: token,
	})
}

// handleApprovePairing answers POST /v1/pairings/approval: a linked Device
// approves the code the joining Device shows, for its own Player
// (E07-REQ-06). A code with less than MinApprovalLeft of validity left is
// refused as expired: the joining Device could not collect its token in
// time. Every approval refused with 404, 409 or 410 counts as a wrong code
// for the client address; after maxWrongCodesPerHour, the address is
// refused for an hour (E07-REQ-11).
func (s *server) handleApprovePairing(w http.ResponseWriter, r *http.Request, dev store.Device) {
	key := s.clientKey(r)
	if ok, retry := s.codes.admit(key, s.now()); !ok {
		s.tooMany(w, r, retry, protocol.CodeTooManyCodeAttempts, "too many wrong pairing codes from this address; retry later")
		return
	}
	counted := false
	defer func() { s.codes.done(key, s.now(), counted) }()
	var req protocol.ApprovalRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON approval request") {
		return
	}
	wrong := func(status int, code, detail string) {
		counted = true
		s.problem(w, r, status, code, detail)
	}
	codeDigest, ok := HashPairingCode(req.PairingCode)
	if !ok {
		wrong(http.StatusNotFound, protocol.CodePairingCodeInvalid, "no such pairing code")
		return
	}
	info, err := s.store.ApprovePairing(r.Context(), codeDigest[:], dev, MinApprovalLeft)
	switch {
	case errors.Is(err, store.ErrPairingNotFound):
		wrong(http.StatusNotFound, protocol.CodePairingCodeInvalid, "no such pairing code")
		return
	case errors.Is(err, store.ErrPairingUsed):
		wrong(http.StatusConflict, protocol.CodePairingCodeUsed, "this pairing code was already used")
		return
	case errors.Is(err, store.ErrPairingExpired):
		wrong(http.StatusGone, protocol.CodePairingCodeExpired, "this pairing code expired or expires in a few seconds; approve the new code the other device shows")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.ApprovalResponse{DeviceName: info.DeviceName, DeviceType: info.DeviceType})
}

// handleDevices answers GET /v1/devices: every Device of the Player,
// removed ones included, the Device of the token marked current
// (E07-REQ-15).
func (s *server) handleDevices(w http.ResponseWriter, r *http.Request, dev store.Device) {
	devices, err := s.store.Devices(r.Context(), dev.PlayerID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := protocol.DevicesResponse{Devices: make([]protocol.DeviceRecord, 0, len(devices))}
	for _, d := range devices {
		out.Devices = append(out.Devices, deviceRecord(d, dev.ID))
	}
	writeJSON(w, http.StatusOK, out)
}

// handleRenameDevice answers PATCH /v1/devices/{device_id}: a new name for
// a Device of the Player, removed or not (E07-REQ-16).
func (s *server) handleRenameDevice(w http.ResponseWriter, r *http.Request, dev store.Device) {
	id := r.PathValue("device_id")
	if !validUUID(id) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeDeviceNotFound, "no such device")
		return
	}
	var req protocol.RenameDeviceRequest
	if !s.decodeJSON(w, r, &req, "the body must be a JSON rename request") {
		return
	}
	name, ok := protocol.CleanDeviceName(req.Name)
	if !ok {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "name must be 1 to 64 characters, at least one visible, without control or invisible format characters")
		return
	}
	d, err := s.store.RenameDevice(r.Context(), dev.PlayerID, id, name)
	if errors.Is(err, store.ErrDeviceNotFound) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeDeviceNotFound, "no such device")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deviceRecord(d, dev.ID))
}

// handleRemoveDevice answers DELETE /v1/devices/{device_id}: the Device's
// token is refused from now on; its Saves and Versions stay with their
// origin (E07-REQ-17, E07-REQ-18). Removing a removed Device answers it
// again; the Device of the token cannot remove itself.
func (s *server) handleRemoveDevice(w http.ResponseWriter, r *http.Request, dev store.Device) {
	id := r.PathValue("device_id")
	if !validUUID(id) {
		s.problem(w, r, http.StatusNotFound, protocol.CodeDeviceNotFound, "no such device")
		return
	}
	d, err := s.store.RemoveDevice(r.Context(), dev.PlayerID, id, dev.ID)
	switch {
	case errors.Is(err, store.ErrCurrentDevice):
		s.problem(w, r, http.StatusConflict, protocol.CodeCurrentDevice, "a device cannot remove itself; remove it from another device")
		return
	case errors.Is(err, store.ErrDeviceNotFound):
		s.problem(w, r, http.StatusNotFound, protocol.CodeDeviceNotFound, "no such device")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deviceRecord(d, dev.ID))
}

// handleRemoveCurrentDevice answers DELETE /v1/devices/current: the Device
// of the token removes itself (story 6.3, E06-REQ-59: a console unpaired
// from its own settings). Its token is refused from now on, the web
// sessions its access links opened close with it, and its Saves and
// Versions stay with their origin, as for a removal from another Device.
func (s *server) handleRemoveCurrentDevice(w http.ResponseWriter, r *http.Request, dev store.Device) {
	// No current Device is given: the store then neither refuses the
	// removal of the Device of the token nor spares one of its sessions.
	d, err := s.store.RemoveDevice(r.Context(), dev.PlayerID, dev.ID, "")
	switch {
	case errors.Is(err, store.ErrDeviceNotFound):
		s.unauthorized(w, r)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, deviceRecord(d, dev.ID))
}

// deviceIdentity checks the name and type a joining Device declares and
// returns the values to record; on failure it answers 400 invalid_request.
func (s *server) deviceIdentity(w http.ResponseWriter, r *http.Request, name, typ string) (string, string, bool) {
	clean, ok := protocol.CleanDeviceName(name)
	if !ok {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "device_name must be 1 to 64 characters, at least one visible, without control or invisible format characters")
		return "", "", false
	}
	recorded, ok := protocol.ValidDeviceType(typ)
	if !ok {
		s.problem(w, r, http.StatusBadRequest, protocol.CodeInvalidRequest, "device_type must be pc, steam_deck, handheld or android")
		return "", "", false
	}
	return clean, recorded, true
}

// deviceRecord writes a Device as the API shows it; current is the Device
// of the token.
func deviceRecord(d store.DeviceDetails, current string) protocol.DeviceRecord {
	rec := protocol.DeviceRecord{
		DeviceID:  d.ID,
		Name:      d.Name,
		Type:      d.Type,
		State:     protocol.DeviceStateActive,
		CreatedAt: protocol.FormatTime(d.CreatedAt),
		Current:   d.ID == current,
	}
	if d.RemovedAt != nil {
		rec.State = protocol.DeviceStateRemoved
	}
	if d.LastSeenAt != nil {
		seen := protocol.FormatTime(*d.LastSeenAt)
		rec.LastSeenAt = &seen
	}
	return rec
}
