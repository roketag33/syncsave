package servicetest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Now returns the clock of the fake Service for the accounts and the
// pairing codes (INV-16: the Service decides on its own clock).
func (s *Service) Now() time.Time {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	return s.clock
}

// Advance moves the clock of the fake Service forward, to expire a code.
func (s *Service) Advance(d time.Duration) {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	s.clock = s.clock.Add(d)
}

// PairingCodes returns the pairing codes issued so far, as XXXX-XXXX, oldest
// first.
func (s *Service) PairingCodes() []string {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	out := make([]string, 0, len(s.pairings))
	for _, p := range s.pairings {
		out = append(out, protocol.FormatPairingCode(p.code))
	}
	return out
}

// Devices returns every Device the fake Service knows, removed ones
// included, in creation order.
func (s *Service) Devices() []Device {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	out := make([]Device, 0, len(s.devs))
	for _, d := range s.devs {
		out = append(out, Device{ID: d.id, PlayerID: d.player, Name: d.name, Type: d.typ, Token: d.token, Removed: d.removed})
	}
	return out
}

// AllCalls returns the number of requests received by "METHOD /path".
func (s *Service) AllCalls() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.calls))
	for k, v := range s.calls {
		out[k] = v
	}
	return out
}

// nextID returns a new UUID-shaped id; kind tells Players (3) from Devices
// (2) apart. Call it with devMu held.
func (s *Service) nextID(kind int) string {
	s.idSeq++
	return fmt.Sprintf("0190a1b2-c3d4-7e5f-8a9b-%d%011d", kind, s.idSeq)
}

// newDevice registers a Device of player and returns it with its token.
// Call it with devMu held.
func (s *Service) newDevice(player, name, typ string) *device {
	id := s.nextID(2)
	d := &device{
		id: id, player: player, name: name, typ: typ, created: s.clock,
		token: fmt.Sprintf("ssd_fakeDevice12%031d", s.idSeq),
	}
	now := s.clock
	d.lastSeen = &now
	s.devs = append(s.devs, d)
	return d
}

// decodeDevice reads the name and the type of an account or pairing
// request with the rules of the API.
func decodeDevice(w http.ResponseWriter, r *http.Request) (name, typ string, ok bool) {
	var req protocol.AccountRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return "", "", false
	}
	name, okName := protocol.CleanDeviceName(req.DeviceName)
	typ, okType := protocol.ValidDeviceType(req.DeviceType)
	if !okName || !okType {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return "", "", false
	}
	return name, typ, true
}

// createAccount answers POST /v1/accounts: a new Player in trial since the
// fake clock, its first Device and its token.
func (s *Service) createAccount(w http.ResponseWriter, r *http.Request) {
	name, typ, ok := decodeDevice(w, r)
	if !ok {
		return
	}
	s.devMu.Lock()
	player := s.nextID(3)
	d := s.newDevice(player, name, typ)
	started := s.clock
	s.devMu.Unlock()
	writeJSON(w, http.StatusCreated, protocol.AccountResponse{
		PlayerID: player, DeviceID: d.id, DeviceName: d.name, DeviceType: d.typ, DeviceToken: d.token,
		TrialStartedAt: started, TrialEndsAt: started.AddDate(0, 0, trialDays),
	})
}

// codeOf writes n in the alphabet of the pairing codes, on 8 signs: the
// codes of the fake Service differ and are predictable.
func codeOf(n int) string {
	const a = protocol.PairingAlphabet
	b := make([]byte, protocol.PairingCodeLength)
	for i := len(b) - 1; i >= 0; i-- {
		b[i] = a[n%len(a)]
		n /= len(a)
	}
	return string(b)
}

// createPairing answers POST /v1/pairings: a code valid 10 minutes on the
// fake clock and its wait token.
func (s *Service) createPairing(w http.ResponseWriter, r *http.Request) {
	name, typ, ok := decodeDevice(w, r)
	if !ok {
		return
	}
	s.devMu.Lock()
	n := len(s.pairings) + 1
	p := &pairing{
		code: codeOf(1000 + 7919*n), wait: fmt.Sprintf("ssw_fakeWait10%033d", n),
		name: name, typ: typ, expires: s.clock.Add(pairingTTL),
	}
	s.pairings = append(s.pairings, p)
	s.devMu.Unlock()
	writeJSON(w, http.StatusCreated, protocol.PairingResponse{
		PairingCode: protocol.FormatPairingCode(p.code), WaitToken: p.wait, ExpiresAt: p.expires,
		ExpiresInMS: pairingTTL.Milliseconds(), IntervalMS: pairingInterval.Milliseconds(),
	})
}

// collectPairing answers POST /v1/pairings/token with the rules of
// store.CollectPairing: unknown 404, collected 409, expired 410 (even when
// approved: no Device is created), pending, or the new Device once.
func (s *Service) collectPairing(w http.ResponseWriter, r *http.Request) {
	var req protocol.PairingTokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	var p *pairing
	for _, c := range s.pairings {
		if req.WaitToken != "" && c.wait == req.WaitToken {
			p = c
		}
	}
	switch {
	case p == nil:
		problem(w, http.StatusNotFound, protocol.CodePairingNotFound)
	case p.delivered:
		problem(w, http.StatusConflict, protocol.CodePairingCodeUsed)
	case s.clock.After(p.expires):
		problem(w, http.StatusGone, protocol.CodePairingCodeExpired)
	case !p.approved:
		writeJSON(w, http.StatusOK, protocol.PairingTokenResponse{Status: protocol.PairingPending})
	default:
		d := s.newDevice(p.player, p.name, p.typ)
		p.delivered = true
		writeJSON(w, http.StatusOK, protocol.PairingTokenResponse{
			Status: protocol.PairingApproved, PlayerID: d.player, DeviceID: d.id, DeviceName: d.name, DeviceType: d.typ, DeviceToken: d.token,
		})
	}
}

// approvePairing answers POST /v1/pairings/approval with the rules of
// store.ApprovePairing: malformed or unknown 404, approved 409, expired or
// with less than minApprovalLeft left 410.
func (s *Service) approvePairing(w http.ResponseWriter, r *http.Request, d device) {
	var req protocol.ApprovalRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	code, ok := protocol.NormalizePairingCode(req.PairingCode)
	s.devMu.Lock()
	defer s.devMu.Unlock()
	var p *pairing
	for _, c := range s.pairings {
		if ok && c.code == code {
			p = c
		}
	}
	switch {
	case p == nil:
		problem(w, http.StatusNotFound, protocol.CodePairingCodeInvalid)
	case p.approved:
		problem(w, http.StatusConflict, protocol.CodePairingCodeUsed)
	case p.expires.Sub(s.clock) < minApprovalLeft:
		problem(w, http.StatusGone, protocol.CodePairingCodeExpired)
	default:
		p.approved, p.player = true, d.player
		writeJSON(w, http.StatusOK, protocol.ApprovalResponse{DeviceName: p.name, DeviceType: p.typ})
	}
}

// record describes d for the Device of the token, current.
func record(d *device, current string) protocol.DeviceRecord {
	rec := protocol.DeviceRecord{
		DeviceID: d.id, Name: d.name, Type: d.typ, State: protocol.DeviceStateActive,
		CreatedAt: protocol.FormatTime(d.created), Current: d.id == current,
	}
	if d.removed {
		rec.State = protocol.DeviceStateRemoved
	}
	if d.lastSeen != nil {
		seen := protocol.FormatTime(*d.lastSeen)
		rec.LastSeenAt = &seen
	}
	return rec
}

// listDevices answers GET /v1/devices: the Devices of the Player of the
// token, removed ones included, by creation then id.
func (s *Service) listDevices(w http.ResponseWriter, _ *http.Request, d device) {
	s.devMu.Lock()
	var mine []*device
	for _, dv := range s.devs {
		if dv.player == d.player {
			mine = append(mine, dv)
		}
	}
	sort.SliceStable(mine, func(i, j int) bool {
		if !mine[i].created.Equal(mine[j].created) {
			return mine[i].created.Before(mine[j].created)
		}
		return mine[i].id < mine[j].id
	})
	out := protocol.DevicesResponse{Devices: []protocol.DeviceRecord{}}
	for _, dv := range mine {
		out.Devices = append(out.Devices, record(dv, d.id))
	}
	s.devMu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

// deviceOf returns the Device of the path when it belongs to player. Call
// it with devMu held.
func (s *Service) deviceOf(r *http.Request, player string) *device {
	id := r.PathValue("device_id")
	for _, dv := range s.devs {
		if dv.id == id && dv.player == player {
			return dv
		}
	}
	return nil
}

// renameDevice answers PATCH /v1/devices/{device_id}.
func (s *Service) renameDevice(w http.ResponseWriter, r *http.Request, d device) {
	var req protocol.RenameDeviceRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	dv := s.deviceOf(r, d.player)
	if dv == nil {
		problem(w, http.StatusNotFound, protocol.CodeDeviceNotFound)
		return
	}
	name, ok := protocol.CleanDeviceName(req.Name)
	if !ok {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	dv.name = name
	writeJSON(w, http.StatusOK, record(dv, d.id))
}

// removeDevice answers DELETE /v1/devices/{device_id}: the token of the
// Device stops working; its Versions keep naming it.
func (s *Service) removeDevice(w http.ResponseWriter, r *http.Request, d device) {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	dv := s.deviceOf(r, d.player)
	switch {
	case dv == nil:
		problem(w, http.StatusNotFound, protocol.CodeDeviceNotFound)
	case dv.id == d.id:
		problem(w, http.StatusConflict, protocol.CodeCurrentDevice)
	default:
		dv.removed = true
		writeJSON(w, http.StatusOK, record(dv, d.id))
	}
}

// removeCurrentDevice answers DELETE /v1/devices/current (story 6.3): the
// Device of the token removes itself; its token stops working.
func (s *Service) removeCurrentDevice(w http.ResponseWriter, _ *http.Request, d device) {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	for _, dv := range s.devs {
		if dv.id == d.id {
			dv.removed = true
			writeJSON(w, http.StatusOK, record(dv, d.id))
			return
		}
	}
	problem(w, http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
}

// Removed reports whether the Device of id was removed.
func (s *Service) Removed(id string) bool {
	s.devMu.Lock()
	defer s.devMu.Unlock()
	for _, dv := range s.devs {
		if dv.id == id {
			return dv.removed
		}
	}
	return false
}
