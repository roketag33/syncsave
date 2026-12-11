package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v3"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
)

var (
	deviceTokenFormat = regexp.MustCompile(`^ssd_[A-Za-z0-9_-]{43}$`)
	waitTokenFormat   = regexp.MustCompile(`^ssw_[A-Za-z0-9_-]{43}$`)
	pairingCodeFormat = regexp.MustCompile(`^[2-9A-HJKMNP-Z]{4}-[2-9A-HJKMNP-Z]{4}$`)
)

// send sends v as the JSON body of a request.
func (e *env) send(method, path, token string, v any) response {
	e.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(method, path, token, bytes.NewReader(b))
}

// isUUID reports whether s is a UUID in its 36-character form.
func isUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil && len(s) == 36
}

// noSecret fails when the body of r holds one of the secrets.
func noSecret(t *testing.T, r response, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if s != "" && bytes.Contains(r.body, []byte(s)) {
			t.Errorf("the answer %d holds a secret: %s", r.status, r.body)
		}
	}
}

// E07-REQ-01, E07-REQ-02, E07-REQ-03, E07-REQ-14: an account is created
// without a token nor any question but a Device name; the Player is in
// trial for 14 days from the Service time; the token is shown once and only
// its digest is stored.
func TestAPICreateAccount(t *testing.T) {
	e := newEnv(t, 0)
	before := time.Now().Add(-time.Second)
	acc := decode[protocol.AccountResponse](t, e.send(http.MethodPost, "/v1/accounts", "", protocol.AccountRequest{DeviceName: "  Desk  "}), http.StatusCreated)
	after := time.Now().Add(time.Second)
	if !deviceTokenFormat.MatchString(acc.DeviceToken) {
		t.Errorf("device token %q is not ssd_ and 43 base64url characters", acc.DeviceToken)
	}
	if !isUUID(acc.PlayerID) || !isUUID(acc.DeviceID) || acc.PlayerID == e.player {
		t.Errorf("ids = %s, %s; want a new Player", acc.PlayerID, acc.DeviceID)
	}
	if acc.DeviceName != "Desk" || acc.DeviceType != protocol.DeviceTypePC {
		t.Errorf("device = %q, %q; want Desk, pc", acc.DeviceName, acc.DeviceType)
	}
	if acc.TrialStartedAt.Before(before) || acc.TrialStartedAt.After(after) {
		t.Errorf("trial started at %v, not the Service time", acc.TrialStartedAt)
	}
	if got := acc.TrialEndsAt.Sub(acc.TrialStartedAt); got != 14*24*time.Hour {
		t.Errorf("trial lasts %v, want 14 days", got)
	}

	info := decode[protocol.DeviceInfo](t, e.do(http.MethodGet, "/v1/device", acc.DeviceToken, nil), http.StatusOK)
	if info.DeviceID != acc.DeviceID || info.PlayerID != acc.PlayerID || info.Name != "Desk" {
		t.Errorf("GET /v1/device with the new token = %+v", info)
	}
	digest := sha256.Sum256([]byte(acc.DeviceToken))
	if n := e.countRows(`SELECT count(*) FROM devices WHERE id = $1 AND token_sha256 = $2 AND type = 'pc'`, acc.DeviceID, digest[:]); n != 1 {
		t.Error("the device row does not hold the digest of the token")
	}
	if n := e.countRows(`SELECT count(*) FROM players WHERE id = $1 AND trial_started_at = $2`, acc.PlayerID, acc.TrialStartedAt); n != 1 {
		t.Error("players.trial_started_at is not the answered trial start")
	}

	deck := decode[protocol.AccountResponse](t, e.send(http.MethodPost, "/v1/accounts", "", protocol.AccountRequest{DeviceName: "Deck", DeviceType: "steam_deck"}), http.StatusCreated)
	if deck.DeviceType != protocol.DeviceTypeSteamDeck || deck.PlayerID == acc.PlayerID {
		t.Errorf("second account = %+v", deck)
	}

	players := e.countRows(`SELECT count(*) FROM players`)
	for name, body := range map[string]string{
		"empty name":    `{"device_name":""}`,
		"blank name":    `{"device_name":"   "}`,
		"long name":     `{"device_name":"` + strings.Repeat("x", 65) + `"}`,
		"control":       `{"device_name":"a\u0007b"}`,
		"format":        `{"device_name":"Deck` + string(rune(0x202E)) + `gnp.exe"}`,
		"invisible":     `{"device_name":"` + string([]rune{0x200B, 0x3164, 0x2800}) + `"}`,
		"web type":      `{"device_name":"Browser","device_type":"web"}`,
		"unknown type":  `{"device_name":"Box","device_type":"console"}`,
		"malformed":     `{`,
		"not an object": `[]`,
	} {
		r := e.do(http.MethodPost, "/v1/accounts", "", strings.NewReader(body))
		t.Run(name, func(t *testing.T) { problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest) })
	}
	if n := e.countRows(`SELECT count(*) FROM players`); n != players {
		t.Errorf("%d players after refused creations, want %d", n, players)
	}

	r := e.do(http.MethodGet, "/v1/accounts", "", nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "POST" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}

	// Without a blob folder, the public routes answer 503 like the others.
	h, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/accounts", "/v1/pairings", "/v1/pairings/token"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"device_name":"x"}`)))
		problem(t, response{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}, http.StatusServiceUnavailable, protocol.CodeSyncDisabled)
	}
}

// E07-REQ-04, E07-REQ-06, E07-REQ-07, E07-REQ-13: the joining Device gets
// a XXXX-XXXX code and a wait token; a linked Device approves the code; the
// joining Device collects its token once and sees the Saves of the account.
func TestAPIPairingFlow(t *testing.T) {
	e := newEnv(t, 0)
	first := decode[protocol.AccountResponse](t, e.send(http.MethodPost, "/v1/accounts", "", protocol.AccountRequest{DeviceName: "Desk"}), http.StatusCreated)
	head := e.pushVersion(first.DeviceToken, "progress on the desk", nil)

	p := decode[protocol.PairingResponse](t, e.send(http.MethodPost, "/v1/pairings", "", protocol.PairingRequest{DeviceName: "Deck", DeviceType: "steam_deck"}), http.StatusCreated)
	if !pairingCodeFormat.MatchString(p.PairingCode) {
		t.Errorf("pairing code %q is not XXXX-XXXX", p.PairingCode)
	}
	if !waitTokenFormat.MatchString(p.WaitToken) {
		t.Errorf("wait token %q is not ssw_ and 43 base64url characters", p.WaitToken)
	}
	if p.ExpiresInMS != 600000 || p.IntervalMS != 2000 {
		t.Errorf("expires_in_ms %d, interval_ms %d; want 600000 and 2000", p.ExpiresInMS, p.IntervalMS)
	}
	if left := time.Until(p.ExpiresAt); left < 9*time.Minute || left > 11*time.Minute {
		t.Errorf("expires_at %v is not 10 minutes from now", p.ExpiresAt)
	}
	codeDigest := sha256.Sum256([]byte(strings.ReplaceAll(p.PairingCode, "-", "")))
	waitDigest := sha256.Sum256([]byte(p.WaitToken))
	if n := e.countRows(`
		SELECT count(*) FROM pairing_codes
		WHERE code_sha256 = $1 AND wait_sha256 = $2 AND device_name = 'Deck' AND device_type = 'steam_deck'`,
		codeDigest[:], waitDigest[:]); n != 1 {
		t.Error("the pairing row does not hold the digests of the code and of the wait token")
	}

	collect := func() response {
		return e.send(http.MethodPost, "/v1/pairings/token", "", protocol.PairingTokenRequest{WaitToken: p.WaitToken})
	}
	r := collect()
	if pending := decode[protocol.PairingTokenResponse](t, r, http.StatusOK); pending != (protocol.PairingTokenResponse{Status: protocol.PairingPending}) {
		t.Errorf("before approval = %+v, want pending only", pending)
	}
	if bytes.Contains(r.body, []byte("device_token")) {
		t.Errorf("a pending answer holds a device token field: %s", r.body)
	}

	// The approval needs the token of a linked Device.
	problem(t, e.send(http.MethodPost, "/v1/pairings/approval", "", protocol.ApprovalRequest{PairingCode: p.PairingCode}), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	// The code may be typed in lower case, without its dash.
	typed := strings.ToLower(strings.ReplaceAll(p.PairingCode, "-", ""))
	approval := decode[protocol.ApprovalResponse](t, e.send(http.MethodPost, "/v1/pairings/approval", first.DeviceToken, protocol.ApprovalRequest{PairingCode: typed}), http.StatusOK)
	if approval != (protocol.ApprovalResponse{DeviceName: "Deck", DeviceType: "steam_deck"}) {
		t.Errorf("approval = %+v", approval)
	}
	if n := e.countRows(`SELECT count(*) FROM devices WHERE player_id = $1`, first.PlayerID); n != 1 {
		t.Errorf("%d devices after the approval, want 1: the Device is created at the collection", n)
	}

	got := decode[protocol.PairingTokenResponse](t, collect(), http.StatusOK)
	if got.Status != protocol.PairingApproved || got.PlayerID != first.PlayerID || !isUUID(got.DeviceID) || got.DeviceID == first.DeviceID ||
		got.DeviceName != "Deck" || got.DeviceType != "steam_deck" || !deviceTokenFormat.MatchString(got.DeviceToken) {
		t.Fatalf("collection = %+v", got)
	}
	problem(t, collect(), http.StatusConflict, protocol.CodePairingCodeUsed)
	tokenDigest := sha256.Sum256([]byte(got.DeviceToken))
	if n := e.countRows(`SELECT count(*) FROM devices WHERE id = $1 AND token_sha256 = $2`, got.DeviceID, tokenDigest[:]); n != 1 {
		t.Error("the new device row does not hold the digest of its token")
	}

	info := decode[protocol.DeviceInfo](t, e.do(http.MethodGet, "/v1/device", got.DeviceToken, nil), http.StatusOK)
	if info.PlayerID != first.PlayerID || info.DeviceID != got.DeviceID || info.Name != "Deck" {
		t.Errorf("GET /v1/device of the second Device = %+v", info)
	}
	saves := e.saves(got.DeviceToken)
	if len(saves.Saves) != 1 || saves.Saves[0].Head == nil || *saves.Saves[0].Head != head {
		t.Errorf("the second Device sees %+v, want the Save of the first one", saves)
	}
	list := decode[protocol.DevicesResponse](t, e.do(http.MethodGet, "/v1/devices", got.DeviceToken, nil), http.StatusOK)
	if len(list.Devices) != 2 || list.Devices[0].DeviceID != first.DeviceID || list.Devices[0].Current ||
		list.Devices[1].DeviceID != got.DeviceID || !list.Devices[1].Current || list.Devices[1].Type != "steam_deck" {
		t.Errorf("devices = %+v", list.Devices)
	}
}

// E07-REQ-08, E07-REQ-09: a code approves once; an expired code is refused
// at the approval and at the collection, and an expired approved code
// creates no Device; unknown or malformed codes and wait tokens are
// refused; no answer echoes a code or a token.
func TestAPIPairingRefusals(t *testing.T) {
	e := newEnv(t, 0)
	ctx := context.Background()
	approve := func(code string) response {
		return e.send(http.MethodPost, "/v1/pairings/approval", e.token, protocol.ApprovalRequest{PairingCode: code})
	}
	collect := func(wait string) response {
		return e.send(http.MethodPost, "/v1/pairings/token", "", protocol.PairingTokenRequest{WaitToken: wait})
	}
	newCode := func(name string) protocol.PairingResponse {
		return decode[protocol.PairingResponse](t, e.send(http.MethodPost, "/v1/pairings", "", protocol.PairingRequest{DeviceName: name}), http.StatusCreated)
	}
	expireIn := func(wait string, left time.Duration) {
		digest := sha256.Sum256([]byte(wait))
		tag, err := e.pool.Exec(ctx, `UPDATE pairing_codes SET expires_at = $2 WHERE wait_sha256 = $1`, digest[:], time.Now().Add(left))
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("age pairing: %v (%d rows)", err, tag.RowsAffected())
		}
	}
	age := func(wait string) { expireIn(wait, -time.Second) }

	// Follow-up review: an approval needs the collection interval and a
	// margin of 10 s left on the code, so that the joining Device collects
	// its token before the expiry; later, the code is refused as expired.
	if api.MinApprovalLeft != api.PairingInterval+10*time.Second {
		t.Errorf("MinApprovalLeft = %v, want the interval of %v and 10 s", api.MinApprovalLeft, api.PairingInterval)
	}
	closing := newCode("Closing")
	expireIn(closing.WaitToken, api.MinApprovalLeft-time.Second)
	r := approve(closing.PairingCode)
	problem(t, r, http.StatusGone, protocol.CodePairingCodeExpired)
	if !bytes.Contains(r.body, []byte("new code")) {
		t.Errorf("the refusal of a closing code does not ask for the new code: %s", r.body)
	}
	noSecret(t, r, closing.PairingCode)
	if res := decode[protocol.PairingTokenResponse](t, collect(closing.WaitToken), http.StatusOK); res.Status != protocol.PairingPending {
		t.Errorf("collection of the closing code = %+v, want pending", res)
	}
	inTime := newCode("In time")
	expireIn(inTime.WaitToken, api.MinApprovalLeft+5*time.Second)
	decode[protocol.ApprovalResponse](t, approve(inTime.PairingCode), http.StatusOK)
	if res := decode[protocol.PairingTokenResponse](t, collect(inTime.WaitToken), http.StatusOK); res.Status != protocol.PairingApproved {
		t.Errorf("collection of the code approved in time = %+v", res)
	}

	used := newCode("Reused")
	decode[protocol.ApprovalResponse](t, approve(used.PairingCode), http.StatusOK)
	r = approve(used.PairingCode)
	problem(t, r, http.StatusConflict, protocol.CodePairingCodeUsed)
	noSecret(t, r, used.PairingCode, used.WaitToken, e.token)

	expired := newCode("Late")
	age(expired.WaitToken)
	r = approve(expired.PairingCode)
	problem(t, r, http.StatusGone, protocol.CodePairingCodeExpired)
	noSecret(t, r, expired.PairingCode)
	problem(t, collect(expired.WaitToken), http.StatusGone, protocol.CodePairingCodeExpired)

	approvedLate := newCode("Approved, then late")
	decode[protocol.ApprovalResponse](t, approve(approvedLate.PairingCode), http.StatusOK)
	devices := e.countRows(`SELECT count(*) FROM devices`)
	age(approvedLate.WaitToken)
	r = collect(approvedLate.WaitToken)
	problem(t, r, http.StatusGone, protocol.CodePairingCodeExpired)
	noSecret(t, r, approvedLate.WaitToken)
	if n := e.countRows(`SELECT count(*) FROM devices`); n != devices {
		t.Errorf("%d devices after the late collection of an approved code, want %d", n, devices)
	}

	unknown, _ := api.NewPairingCode()
	problem(t, approve(unknown), http.StatusNotFound, protocol.CodePairingCodeInvalid)
	for _, code := range []string{"", "0000-0000", "ABCD-EFG"} {
		problem(t, approve(code), http.StatusNotFound, protocol.CodePairingCodeInvalid)
	}

	other, _ := api.NewWaitToken()
	problem(t, collect(other), http.StatusNotFound, protocol.CodePairingNotFound)
	for _, wait := range []string{"", "ssw_short", "ssd_" + strings.TrimPrefix(other, "ssw_"), e.token} {
		problem(t, collect(wait), http.StatusNotFound, protocol.CodePairingNotFound)
	}

	problem(t, e.do(http.MethodPost, "/v1/pairings/token", "", strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	problem(t, e.do(http.MethodPost, "/v1/pairings/approval", e.token, strings.NewReader("{")), http.StatusBadRequest, protocol.CodeInvalidRequest)
	for _, body := range []string{`{"device_name":""}`, `{"device_name":"Web","device_type":"web"}`, `{`} {
		problem(t, e.do(http.MethodPost, "/v1/pairings", "", strings.NewReader(body)), http.StatusBadRequest, protocol.CodeInvalidRequest)
	}
	r = e.do(http.MethodGet, "/v1/pairings", "", nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "POST" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}
}

// E07-REQ-15 to E07-REQ-18, E02-REQ-17: the Devices of the Player are
// listed with the current one marked, renamed and removed; a removed
// Device's token answers 401; another Player's Device answers 404; the
// current Device cannot remove itself; bad names answer 400.
func TestAPIDevicesListRenameRemove(t *testing.T) {
	e := newEnv(t, 0)
	token2, _, device2 := e.enroll(e.player)
	tokenB, _, deviceB := e.enroll("")
	list := func(token string) []protocol.DeviceRecord {
		t.Helper()
		return decode[protocol.DevicesResponse](t, e.do(http.MethodGet, "/v1/devices", token, nil), http.StatusOK).Devices
	}
	rename := func(token, id string, name string) response {
		return e.send(http.MethodPatch, "/v1/devices/"+id, token, protocol.RenameDeviceRequest{Name: name})
	}
	remove := func(token, id string) response {
		return e.do(http.MethodDelete, "/v1/devices/"+id, token, nil)
	}

	devices := list(e.token)
	if len(devices) != 2 {
		t.Fatalf("devices = %+v, want 2", devices)
	}
	d0, d1 := devices[0], devices[1]
	if d0.DeviceID != e.device || !d0.Current || d0.Name != "PC" || d0.Type != "pc" || d0.State != protocol.DeviceStateActive || d0.LastSeenAt == nil {
		t.Errorf("current device = %+v", d0)
	}
	if d1.DeviceID != device2 || d1.Current || d1.State != protocol.DeviceStateActive || d1.LastSeenAt != nil {
		t.Errorf("second device = %+v, want active and never seen", d1)
	}
	dates := []string{d0.CreatedAt, d1.CreatedAt}
	if d0.LastSeenAt != nil {
		dates = append(dates, *d0.LastSeenAt)
	}
	for _, at := range dates {
		if _, err := time.Parse(time.RFC3339, at); err != nil || !strings.HasSuffix(at, "Z") {
			t.Errorf("date %q is not RFC 3339 in UTC: %v", at, err)
		}
	}
	if b := list(tokenB); len(b) != 1 || b[0].DeviceID != deviceB || !b[0].Current {
		t.Errorf("devices of B = %+v", b)
	}

	renamed := decode[protocol.DeviceRecord](t, rename(e.token, device2, " Portable "), http.StatusOK)
	if renamed.DeviceID != device2 || renamed.Name != "Portable" || renamed.Current || renamed.State != protocol.DeviceStateActive {
		t.Errorf("renamed = %+v", renamed)
	}
	decode[protocol.DeviceRecord](t, rename(e.token, device2, strings.Repeat("é", 64)), http.StatusOK)
	for name, body := range map[string]string{
		"empty":     `{"name":""}`,
		"blank":     `{"name":"   "}`,
		"long":      `{"name":"` + strings.Repeat("é", 65) + `"}`,
		"control":   `{"name":"a\tb"}`,
		"format":    `{"name":"P` + string(rune(0x200B)) + `C"}`,
		"invisible": `{"name":"` + string(rune(0x3164)) + `"}`,
		"malformed": `{`,
	} {
		r := e.do(http.MethodPatch, "/v1/devices/"+device2, e.token, strings.NewReader(body))
		t.Run(name, func(t *testing.T) { problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest) })
	}
	decode[protocol.DeviceRecord](t, rename(e.token, device2, "Portable"), http.StatusOK)

	for _, id := range []string{unknownUUID, "not-a-uuid", deviceB} {
		problem(t, rename(e.token, id, "Mine"), http.StatusNotFound, protocol.CodeDeviceNotFound)
		problem(t, remove(e.token, id), http.StatusNotFound, protocol.CodeDeviceNotFound)
	}
	problem(t, rename(tokenB, device2, "Mine"), http.StatusNotFound, protocol.CodeDeviceNotFound)
	problem(t, remove(tokenB, device2), http.StatusNotFound, protocol.CodeDeviceNotFound)
	problem(t, remove(e.token, e.device), http.StatusConflict, protocol.CodeCurrentDevice)

	removed := decode[protocol.DeviceRecord](t, remove(e.token, device2), http.StatusOK)
	if removed.DeviceID != device2 || removed.State != protocol.DeviceStateRemoved || removed.Name != "Portable" {
		t.Errorf("removed = %+v", removed)
	}
	if again := decode[protocol.DeviceRecord](t, remove(e.token, device2), http.StatusOK); again.State != protocol.DeviceStateRemoved {
		t.Errorf("second removal = %+v", again)
	}
	problem(t, e.do(http.MethodGet, "/v1/device", token2, nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, e.do(http.MethodGet, "/v1/devices", token2, nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	devices = list(e.token)
	if len(devices) != 2 || devices[1].DeviceID != device2 || devices[1].State != protocol.DeviceStateRemoved {
		t.Errorf("devices after removal = %+v, want the removed one listed", devices)
	}
	if r := decode[protocol.DeviceRecord](t, rename(e.token, device2, "Old"), http.StatusOK); r.Name != "Old" || r.State != protocol.DeviceStateRemoved {
		t.Errorf("renaming a removed Device = %+v", r)
	}
	if b := list(tokenB); len(b) != 1 || b[0].Name != "PC" || b[0].State != protocol.DeviceStateActive {
		t.Errorf("B's Device changed: %+v", b)
	}

	r := e.do(http.MethodPut, "/v1/devices/"+device2, e.token, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "DELETE, PATCH" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}
	r = e.do(http.MethodPost, "/v1/devices", e.token, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "GET" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}
}

// E06-REQ-59: a Device removes itself by DELETE /v1/devices/current; its
// token answers 401 from then on, the other Device of the Player keeps its
// own and lists it removed; without a token the route answers 401.
func TestAPIRemoveCurrentDevice(t *testing.T) {
	e := newEnv(t, 0)
	token2, _, device2 := e.enroll(e.player)

	problem(t, e.do(http.MethodDelete, "/v1/devices/current", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	r := e.do(http.MethodPatch, "/v1/devices/current", token2, nil)
	problem(t, r, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	if r.header.Get("Allow") != "DELETE" {
		t.Errorf("Allow = %q", r.header.Get("Allow"))
	}

	removed := decode[protocol.DeviceRecord](t, e.do(http.MethodDelete, "/v1/devices/current", token2, nil), http.StatusOK)
	if removed.DeviceID != device2 || removed.State != protocol.DeviceStateRemoved || !removed.Current {
		t.Errorf("removed = %+v, want the Device of the token, removed", removed)
	}
	problem(t, e.do(http.MethodGet, "/v1/device", token2, nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	problem(t, e.do(http.MethodDelete, "/v1/devices/current", token2, nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)

	devices := decode[protocol.DevicesResponse](t, e.do(http.MethodGet, "/v1/devices", e.token, nil), http.StatusOK).Devices
	if len(devices) != 2 || devices[0].DeviceID != e.device || devices[0].State != protocol.DeviceStateActive ||
		devices[1].DeviceID != device2 || devices[1].State != protocol.DeviceStateRemoved {
		t.Errorf("devices after the removal = %+v", devices)
	}
}

// E07-REQ-14, INV-20: no property of the account, pairing and Device
// schemas, nor any parameter of their routes, names a password or an email
// address.
func TestAPIAccountRoutesHaveNoPasswordNorEmail(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/openapi/syncsave-v1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths      map[string]any `yaml:"paths"`
		Components struct {
			Schemas    map[string]any `yaml:"schemas"`
			Parameters map[string]any `yaml:"parameters"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if props, ok := x["properties"].(map[string]any); ok {
				for name := range props {
					names = append(names, name)
				}
			}
			if name, ok := x["name"].(string); ok {
				if _, isParameter := x["in"]; isParameter {
					names = append(names, name)
				}
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	for _, schema := range []string{
		"AccountRequest", "AccountResponse", "PairingRequest", "PairingResponse", "PairingTokenRequest",
		"PairingTokenResponse", "ApprovalRequest", "ApprovalResponse", "DeviceRecord", "DevicesResponse", "RenameDeviceRequest",
	} {
		v, ok := doc.Components.Schemas[schema]
		if !ok {
			t.Errorf("schema %s is not described", schema)
			continue
		}
		walk(v)
	}
	for _, path := range []string{"/v1/accounts", "/v1/pairings", "/v1/pairings/token", "/v1/pairings/approval", "/v1/devices", "/v1/devices/{device_id}", "/v1/devices/current"} {
		v, ok := doc.Paths[path]
		if !ok {
			t.Errorf("path %s is not described", path)
			continue
		}
		walk(v)
	}
	walk(doc.Components.Parameters["DeviceIdPath"])
	if len(names) < 20 {
		t.Fatalf("only %d property names found: %v", len(names), names)
	}
	for _, name := range names {
		lower := strings.ToLower(name)
		for _, word := range []string{"password", "passwd", "email", "mail"} {
			if strings.Contains(lower, word) {
				t.Errorf("property %q names a %s", name, word)
			}
		}
	}
}

// E07-REQ-04, E07-REQ-05: 1 000 codes drawn are all XXXX-XXXX over the 31
// signs, without 0, O, 1, I nor L, and every sign shows up; the digest is
// the SHA-256 of the 8 signs, whatever the case and the dash typed.
func TestPairingCodeAlphabet(t *testing.T) {
	seen := map[rune]int{}
	for i := 0; i < 1000; i++ {
		code, digest := api.NewPairingCode()
		if !pairingCodeFormat.MatchString(code) {
			t.Fatalf("code %q is not XXXX-XXXX over the alphabet", code)
		}
		if strings.ContainsAny(code, "0O1IL") {
			t.Fatalf("code %q holds a sign that reads like another", code)
		}
		signs := strings.ReplaceAll(code, "-", "")
		if want := sha256.Sum256([]byte(signs)); digest != want {
			t.Fatalf("digest of %q is not the SHA-256 of its 8 signs", code)
		}
		if typed, ok := api.HashPairingCode(" " + strings.ToLower(signs[:4]) + " " + signs[4:]); !ok || typed != digest {
			t.Fatalf("the code %q typed in lower case, with spaces, does not give its digest", code)
		}
		for _, r := range signs {
			seen[r]++
		}
	}
	// 8 000 signs: a sign of the 31 missing has a probability below 1e-100.
	for _, r := range protocol.PairingAlphabet {
		if seen[r] == 0 {
			t.Errorf("sign %c never drawn", r)
		}
	}
	if len(seen) != len(protocol.PairingAlphabet) {
		t.Errorf("%d signs drawn, want %d", len(seen), len(protocol.PairingAlphabet))
	}
	if _, ok := api.HashPairingCode("ABCD-EFG0"); ok {
		t.Error("a code with 0 must be refused")
	}
}
