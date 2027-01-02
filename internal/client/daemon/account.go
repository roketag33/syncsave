package daemon

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Codes of story 7.1. The refusals of the Service keep their code
// (pairing_code_invalid, too_many_accounts, current_device…).
const (
	// CodeAlreadyLinked: this Device is linked to an account whose Service
	// still accepts its token; it neither creates nor joins another one.
	CodeAlreadyLinked = "already_linked"
	// CodeUnknownDevice: no Device of the Player matches the reference.
	CodeUnknownDevice = "unknown_device"
	// CodeAmbiguousDevice: several Devices of the Player match the reference.
	CodeAmbiguousDevice = "ambiguous_device"

	CodePairingCodeInvalid  = protocol.CodePairingCodeInvalid
	CodePairingCodeExpired  = protocol.CodePairingCodeExpired
	CodePairingCodeUsed     = protocol.CodePairingCodeUsed
	CodeTooManyCodeAttempts = protocol.CodeTooManyCodeAttempts
	CodeTooManyAccounts     = protocol.CodeTooManyAccounts
	CodeTooManyPairings     = protocol.CodeTooManyPairings
	CodeCurrentDevice       = protocol.CodeCurrentDevice
	CodeDeviceNotFound      = protocol.CodeDeviceNotFound
)

// passedCodes are the refusals of the Service that the operations of the
// account pass on with their own code.
var passedCodes = map[string]bool{
	CodePairingCodeInvalid: true, CodePairingCodeExpired: true, CodePairingCodeUsed: true,
	CodeTooManyCodeAttempts: true, CodeTooManyAccounts: true, CodeTooManyPairings: true,
	CodeCurrentDevice: true, CodeDeviceNotFound: true,
	// Codes of story 7.3 (accountweb.go).
	CodeLicenceKeyInvalid: true, CodeLicenceKeyOtherAccount: true, CodeTooManyKeyAttempts: true,
}

// DefaultDeviceName names a Device whose host name is empty or unreadable.
const DefaultDeviceName = "SyncSave device"

// minDeviceRef is the shortest prefix of a Device id accepted as a
// reference.
const minDeviceRef = 8

// States of JoinStatus.
const (
	JoinNone    = "none"
	JoinWaiting = "waiting"
	JoinLinked  = "linked"
)

// AccountRequest asks to create or join an account on the Service at
// ServerURL; an empty ServerURL is the address of the Service by default of
// the Daemon (Config.DefaultServerURL, story 4.5). An empty DeviceName is the host name of the device; an empty
// DeviceType is "pc".
type AccountRequest struct {
	ServerURL  string `json:"server_url"`
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// AccountResult describes the account this Device created. The trial
// dates come from the Service clock (INV-16).
type AccountResult struct {
	ServerURL      string    `json:"server_url"`
	PlayerID       string    `json:"player_id"`
	DeviceID       string    `json:"device_id"`
	DeviceName     string    `json:"device_name"`
	DeviceType     string    `json:"device_type"`
	TrialStartedAt time.Time `json:"trial_started_at"`
	TrialEndsAt    time.Time `json:"trial_ends_at"`
}

// JoinStatus is the pairing of this Device: none, waiting with the code to
// show and the validity it has left (monotonic countdown), or linked with
// the account it joined and the pairing duration (OKR-5), measured from the
// first code shown.
type JoinStatus struct {
	State             string `json:"state"`
	PairingCode       string `json:"pairing_code,omitempty"`
	ExpiresInMS       int64  `json:"expires_in_ms"`
	ServerURL         string `json:"server_url,omitempty"`
	PlayerID          string `json:"player_id,omitempty"`
	DeviceID          string `json:"device_id,omitempty"`
	DeviceName        string `json:"device_name,omitempty"`
	PairingDurationMS *int64 `json:"pairing_duration_ms,omitempty"`
}

// PairResult names the Device that the approved code lets join.
type PairResult struct {
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
}

// DeviceItem is a Device of the Player. LastSeenAt is the Service clock in
// RFC 3339 UTC, nil when it never called the Service (INV-16). Current
// marks this Device.
type DeviceItem struct {
	DeviceID   string  `json:"device_id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	State      string  `json:"state"`
	LastSeenAt *string `json:"last_seen_at"`
	Current    bool    `json:"current"`
}

// DevicesResult lists the Devices of the Player, removed ones included.
type DevicesResult struct {
	Devices []DeviceItem `json:"devices"`
}

// DeviceResult is a Device after a rename or a removal. StorageNotice,
// after a removal while the Player has a storage of their own, tells to
// revoke the app password the removed Device still holds.
type DeviceResult struct {
	Device        DeviceItem `json:"device"`
	StorageNotice string     `json:"storage_notice,omitempty"`
}

// joining is the pairing in progress. Its wait token and code stay in
// memory, never on disk nor in a log. received is the monotonic time the
// current code arrived; shown is the one of the first code of this pairing,
// kept across renewals (E07-REQ-10).
type joining struct {
	server, name, typ string
	wait, code        string
	expiresIn         time.Duration
	received, shown   time.Duration
	linked            *JoinStatus
}

// deviceDefaults checks the address of the Service and picks the name and
// the type of this Device.
func (o *Ops) deviceDefaults(req AccountRequest) (base, name, typ string, err error) {
	server := req.ServerURL
	if strings.TrimSpace(server) == "" {
		// Story 4.5: the desktop application never asks for the address.
		server = o.cfg.DefaultServerURL
		if strings.TrimSpace(server) == "" {
			return "", "", "", opErr(CodeInvalidServerURL, "no Service address was given and this daemon has none by default; give one (--server)")
		}
	}
	base, err = service.ValidateServerURL(server)
	if err != nil {
		return "", "", "", opErr(CodeInvalidServerURL, "invalid Service address: %v", err)
	}
	name = req.DeviceName
	if strings.TrimSpace(name) == "" {
		host, _ := o.cfg.Hostname()
		name = cleanHostname(host)
	}
	name, ok := protocol.CleanDeviceName(name)
	if !ok {
		return "", "", "", opErr(CodeInvalidRequest, "a device name is 1 to %d characters, at least one visible, without control or invisible format characters", protocol.MaxDeviceNameRunes)
	}
	typ, ok = protocol.ValidDeviceType(req.DeviceType)
	if !ok {
		return "", "", "", opErr(CodeInvalidRequest, "unknown device type %q; known: pc, steam_deck, handheld, android", req.DeviceType)
	}
	return base, name, typ, nil
}

// cleanHostname turns a host name into a Device name: control and format
// characters and line separators dropped, without the ".local" a host has on
// its network, 64 runes at most, DefaultDeviceName when nothing visible is left.
func cleanHostname(host string) string {
	host = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) || r == utf8.RuneError {
			return -1
		}
		return r
	}, host)
	host = strings.TrimSuffix(strings.TrimSpace(host), ".local")
	if utf8.RuneCountInString(host) > protocol.MaxDeviceNameRunes {
		host = strings.TrimSpace(string([]rune(host)[:protocol.MaxDeviceNameRunes]))
	}
	if _, ok := protocol.CleanDeviceName(host); !ok {
		return DefaultDeviceName
	}
	return host
}

// checkUnlinked refuses to create or join an account while the Service of
// this Device still accepts its token. A removed Device (401) may.
func (o *Ops) checkUnlinked(ctx context.Context, st *state.State) error {
	if !st.Enrolled() {
		return nil
	}
	c, err := o.newClient(st.ServerURL, st.DeviceToken)
	if err != nil {
		// A token stored by hand that is not even well formed links nothing.
		return nil
	}
	_, err = c.Device(ctx)
	var pe *service.ProblemError
	switch {
	case err == nil:
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return nil
	case !errors.As(err, &pe) || pe.Status >= http.StatusInternalServerError:
		// Out of reach, or a proxy or a Service that cannot answer now.
		return opErr(CodeServiceUnreachable, "the Service of this device cannot be reached, so it cannot tell whether this device is still linked; try again when it is reachable")
	}
	return opErr(CodeAlreadyLinked, "this device is already linked to an account; to add another device, run syncsave account join on that device and syncsave pair <code> here")
}

// anonymous returns a client of the public routes of base.
func (o *Ops) anonymous(base string) (*service.Client, error) {
	c, err := service.NewAnonymous(base, o.cfg.HTTPClient)
	if err != nil {
		return nil, opErr(CodeInvalidServerURL, "invalid Service address: %v", err)
	}
	c.CallTimeout = o.cfg.ServiceTimeout
	c.OnServiceTime = o.noteServiceTime
	return c, nil
}

// accountError turns a failed call of the account into an error for the
// player: the refusals of the Service keep their code; the message never
// holds a token nor a code.
func accountError(err error, what string) error {
	var pe *service.ProblemError
	switch {
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return opErr(CodeInvalidDeviceToken, "the Service no longer knows the device token of this device: create an account or join one again")
	case errors.As(err, &pe) && passedCodes[pe.Problem.Code]:
		return opErr(pe.Problem.Code, "the Service refused to %s: %s", what, describeRefusal(pe.Problem.Code, pe.RetryAfter))
	case errors.As(err, &pe) && pe.Problem.Code == protocol.CodeInvalidRequest:
		return opErr(CodeInvalidRequest, "the Service refused to %s: invalid request", what)
	case errors.As(err, &pe) && pe.Status >= http.StatusInternalServerError:
		// A proxy or a Service that cannot answer now, as for checkUnlinked:
		// a wait for an approval goes on.
		return opErr(CodeServiceUnreachable, "the Service cannot answer now, so it cannot %s; try again when it is reachable", what)
	case errors.As(err, &pe) && pe.Status >= http.StatusMultipleChoices && pe.Status < http.StatusBadRequest:
		// The client follows no redirect: a body holds a wait token or a
		// pairing code.
		return opErr(CodeServiceError, "the Service answered with a redirect, which is not followed, so it cannot %s; give the final address of the Service", what)
	case errors.As(err, &pe):
		return opErr(CodeServiceError, "the Service refused to %s (%s)", what, pe.Problem.Code)
	default:
		return opErr(CodeServiceUnreachable, "the Service cannot be reached, so it cannot %s now; try again when it is reachable", what)
	}
}

// describeRefusal explains a code of the Service to the player; retry is
// the wait of the Retry-After header of a 429, 0 when it gave none.
func describeRefusal(code string, retry time.Duration) string {
	switch code {
	case CodePairingCodeInvalid:
		return "no pairing code matches; check the code shown on the other device"
	case CodePairingCodeExpired:
		// Also the answer to a code approved in its last seconds, which the
		// other device could not collect in time.
		return "the pairing code expired or expires in a few seconds; wait until the other device shows a new code (run syncsave account join there again if it stopped), then approve the new code"
	case CodePairingCodeUsed:
		return "the pairing code was already used; the other device shows a new one"
	case CodeTooManyCodeAttempts:
		return "too many wrong pairing codes; " + tryAgain(retry)
	case CodeTooManyAccounts:
		return "too many accounts created from this network; " + tryAgain(retry)
	case CodeTooManyPairings:
		return "too many pairing codes asked from this network; " + tryAgain(retry)
	case CodeCurrentDevice:
		return "this device cannot remove itself; remove it from another device"
	case CodeDeviceNotFound:
		return "no such device in this account"
	case CodeLicenceKeyInvalid:
		return "this key isn't recognized; check the seller's email"
	case CodeLicenceKeyOtherAccount:
		return "this licence key belongs to another account"
	case CodeTooManyKeyAttempts:
		return "too many unknown licence keys from this network; " + tryAgain(retry)
	}
	return code
}

// tryAgain tells when to try again: after the wait the Service gave, or
// later when it gave none.
func tryAgain(retry time.Duration) string {
	if retry <= 0 {
		return "try again later"
	}
	return "try again in " + waitText(retry)
}

// waitText writes a wait: whole seconds under a minute, else minutes
// rounded up, with the hours apart from an hour on.
func waitText(d time.Duration) string {
	if d < time.Minute {
		return plural(int64((d+time.Second-1)/time.Second), "second")
	}
	m := int64((d + time.Minute - 1) / time.Minute)
	if m < 60 {
		return plural(m, "minute")
	}
	if m%60 == 0 {
		return plural(m/60, "hour")
	}
	return plural(m/60, "hour") + " " + plural(m%60, "minute")
}

// plural writes n and the unit, with an s when n is not 1.
func plural(n int64, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.FormatInt(n, 10) + " " + unit + "s"
}

// CreateAccount creates the account of a new Player on the Service, with
// this Device as its first one, and keeps the device token in state.json
// (E07-REQ-01 to E07-REQ-03). No question is asked (INV-20). A Device still
// linked is refused (already_linked); a removed one may.
func (o *Ops) CreateAccount(ctx context.Context, req AccountRequest) (AccountResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	base, name, typ, err := o.deviceDefaults(req)
	if err != nil {
		return AccountResult{}, err
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return AccountResult{}, err
	}
	if err := o.checkUnlinked(ctx, st); err != nil {
		return AccountResult{}, err
	}
	c, err := o.anonymous(base)
	if err != nil {
		return AccountResult{}, err
	}
	acc, err := c.CreateAccount(ctx, protocol.AccountRequest{DeviceName: name, DeviceType: typ})
	if err != nil {
		return AccountResult{}, accountError(err, "create the account")
	}
	if !service.ValidToken(acc.DeviceToken) {
		return AccountResult{}, opErr(CodeServiceError, "the Service answered without a valid device token")
	}
	adopt(st, base, acc.DeviceToken, acc.DeviceID, acc.PlayerID)
	// Story 4.5: the setup of the desktop application goes on with the
	// choice of the storage of this new account.
	st.SetupPending, st.StorageChosen = true, false
	if err := o.save(st); err != nil {
		return AccountResult{}, err
	}
	o.join = nil
	o.forgetStorageLogin()
	o.cfg.Logger.Info("account created", "device_type", acc.DeviceType)
	return AccountResult{
		ServerURL: base, PlayerID: acc.PlayerID, DeviceID: acc.DeviceID, DeviceName: acc.DeviceName, DeviceType: acc.DeviceType,
		TrialStartedAt: acc.TrialStartedAt.UTC(), TrialEndsAt: acc.TrialEndsAt.UTC(),
	}, nil
}

// waiting describes the pairing in progress: its code and the validity it
// has left, counted on the monotonic clock from its reception (INV-16).
func (o *Ops) waiting(j *joining) JoinStatus {
	left := j.expiresIn - (o.cfg.Clock.Now() - j.received)
	if left < 0 {
		left = 0
	}
	return JoinStatus{State: JoinWaiting, PairingCode: j.code, ExpiresInMS: left.Milliseconds(), ServerURL: j.server, DeviceName: j.name}
}

// requestCode asks the Service for a pairing code for j and keeps it in j.
func (o *Ops) requestCode(ctx context.Context, j *joining) error {
	c, err := o.anonymous(j.server)
	if err != nil {
		return err
	}
	pr, err := c.CreatePairing(ctx, protocol.PairingRequest{DeviceName: j.name, DeviceType: j.typ})
	if err != nil {
		return accountError(err, "give a pairing code")
	}
	code, ok := protocol.NormalizePairingCode(pr.PairingCode)
	if !ok || pr.WaitToken == "" || pr.ExpiresInMS <= 0 {
		return opErr(CodeServiceError, "the Service answered with an invalid pairing code")
	}
	j.code, j.wait = protocol.FormatPairingCode(code), pr.WaitToken
	j.expiresIn = time.Duration(pr.ExpiresInMS) * time.Millisecond
	j.received = o.cfg.Clock.Now()
	o.cfg.Logger.Info("pairing code received", "expires_in_ms", pr.ExpiresInMS)
	return nil
}

// StartJoin asks the Service for a pairing code that a linked Device
// approves (E07-REQ-04), and keeps the wait in memory. A StartJoin towards
// the same Service, with the same name and type, while a wait is in
// progress and its code still valid gives that wait back. Any other wait
// is dropped and a new code asked: a wait whose code expired, left by a
// join that stopped without cancelling, so that its time does not count in
// the pairing duration (E07-REQ-80); a wait for another name or type,
// which the approving Device would otherwise see under the old one. A
// Device still linked is refused (already_linked).
func (o *Ops) StartJoin(ctx context.Context, req AccountRequest) (JoinStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	base, name, typ, err := o.deviceDefaults(req)
	if err != nil {
		return JoinStatus{}, err
	}
	if j := o.join; j != nil && j.linked == nil && j.server == base && j.name == name && j.typ == typ {
		if w := o.waiting(j); w.ExpiresInMS > 0 {
			return w, nil
		}
	}
	o.join = nil
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return JoinStatus{}, err
	}
	if err := o.checkUnlinked(ctx, st); err != nil {
		return JoinStatus{}, err
	}
	j := &joining{server: base, name: name, typ: typ}
	if err := o.requestCode(ctx, j); err != nil {
		return JoinStatus{}, err
	}
	j.shown = j.received
	o.join = j
	return o.waiting(j), nil
}

// JoinStatus asks the Service once whether the code was approved. Pending:
// the code and its countdown. Approved: the device token is kept as by
// Enroll, the pairing duration since the first code shown goes to
// state.json (OKR-5), and the state stays linked until the next StartJoin
// or CancelJoin. A code expired, used or unknown at the Service: a new code
// is asked and shown, the time of the first one kept (E07-REQ-10). The
// Service out of reach: service_unreachable, the wait kept.
func (o *Ops) JoinStatus(ctx context.Context) (JoinStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	j := o.join
	switch {
	case j == nil:
		return JoinStatus{State: JoinNone}, nil
	case j.linked != nil:
		return *j.linked, nil
	}
	c, err := o.anonymous(j.server)
	if err != nil {
		return JoinStatus{}, err
	}
	res, err := c.CollectPairing(ctx, j.wait)
	var pe *service.ProblemError
	switch {
	case errors.As(err, &pe) && (pe.Problem.Code == protocol.CodePairingCodeExpired ||
		pe.Problem.Code == protocol.CodePairingCodeUsed || pe.Problem.Code == protocol.CodePairingNotFound):
		if err := o.requestCode(ctx, j); err != nil {
			return JoinStatus{}, err
		}
		o.cfg.Logger.Info("pairing code renewed", "cause", pe.Problem.Code)
		return o.waiting(j), nil
	case err != nil:
		return JoinStatus{}, accountError(err, "tell whether the pairing code was approved")
	case res.Status == protocol.PairingPending:
		return o.waiting(j), nil
	case res.Status != protocol.PairingApproved || !service.ValidToken(res.DeviceToken) || res.DeviceID == "" || res.PlayerID == "":
		return JoinStatus{}, opErr(CodeServiceError, "the Service answered the pairing with an invalid device token")
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return JoinStatus{}, err
	}
	adopt(st, j.server, res.DeviceToken, res.DeviceID, res.PlayerID)
	d := (o.cfg.Clock.Now() - j.shown).Milliseconds()
	if d < 0 {
		d = 0
	}
	st.PairingDurationMS = &d
	// Story 4.5: the setup goes on with the detection; the storage of the
	// account is taken over, never chosen again (E04-REQ-66).
	st.SetupPending, st.StorageChosen = true, true
	if err := o.save(st); err != nil {
		return JoinStatus{}, err
	}
	o.forgetStorageLogin()
	o.cfg.Logger.Info("device linked by a pairing code", "pairing_duration_ms", d)
	linked := JoinStatus{
		State: JoinLinked, ServerURL: j.server, PlayerID: res.PlayerID, DeviceID: res.DeviceID, DeviceName: res.DeviceName,
		PairingDurationMS: &d,
	}
	j.linked, j.wait = &linked, ""
	return linked, nil
}

// CancelJoin forgets the pairing in progress; the code expires at the
// Service on its own.
func (o *Ops) CancelJoin(_ context.Context) (JoinStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.join = nil
	return JoinStatus{State: JoinNone}, nil
}

// Pair approves, from this linked Device, the pairing code that a joining
// Device shows (E07-REQ-06). A code that cannot be one is refused here,
// without asking the Service.
func (o *Ops) Pair(ctx context.Context, code string) (PairResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	normal, ok := protocol.NormalizePairingCode(code)
	if !ok {
		return PairResult{}, opErr(CodePairingCodeInvalid, "a pairing code is 8 letters and digits, as XXXX-XXXX")
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return PairResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return PairResult{}, err
	}
	res, err := c.ApprovePairing(ctx, protocol.FormatPairingCode(normal))
	if err != nil {
		return PairResult{}, accountError(err, "approve the pairing code")
	}
	o.cfg.Logger.Info("pairing code approved", "device_type", res.DeviceType)
	return PairResult(res), nil
}

func deviceItem(r protocol.DeviceRecord) DeviceItem {
	return DeviceItem{DeviceID: r.DeviceID, Name: r.Name, Type: r.Type, State: r.State, LastSeenAt: r.LastSeenAt, Current: r.Current}
}

// listDevices returns the Devices of the Player from the Service.
func (o *Ops) listDevices(ctx context.Context) (*service.Client, []DeviceItem, error) {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil, nil, err
	}
	c, err := o.client(st)
	if err != nil {
		return nil, nil, err
	}
	res, err := c.Devices(ctx)
	if err != nil {
		return nil, nil, accountError(err, "list the devices")
	}
	items := make([]DeviceItem, 0, len(res.Devices))
	for _, r := range res.Devices {
		items = append(items, deviceItem(r))
	}
	return c, items, nil
}

// Devices lists the Devices of the Player: name, type, last activity by the
// Service clock, state, and this Device marked (E07-REQ-15).
func (o *Ops) Devices(ctx context.Context) (DevicesResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, items, err := o.listDevices(ctx)
	if err != nil {
		return DevicesResult{}, err
	}
	return DevicesResult{Devices: items}, nil
}

// resolveDevice finds the Device of ref: its full id or a prefix of 8
// characters or more, letter case ignored.
func resolveDevice(items []DeviceItem, ref string) (DeviceItem, error) {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if len(ref) < minDeviceRef {
		return DeviceItem{}, opErr(CodeInvalidRequest, "give a device id, or its first %d characters or more, as syncsave devices prints it", minDeviceRef)
	}
	var found []DeviceItem
	for _, it := range items {
		id := strings.ToLower(it.DeviceID)
		if id == ref {
			return it, nil
		}
		if strings.HasPrefix(id, ref) {
			found = append(found, it)
		}
	}
	switch len(found) {
	case 0:
		return DeviceItem{}, opErr(CodeUnknownDevice, "no device of this account starts with %s", ref)
	case 1:
		return found[0], nil
	default:
		return DeviceItem{}, opErr(CodeAmbiguousDevice, "%d devices of this account start with %s: give more characters", len(found), ref)
	}
}

// RenameDevice gives a new name to a Device of the Player: its Versions
// then show that name as their origin (E07-REQ-16).
func (o *Ops) RenameDevice(ctx context.Context, ref, name string) (DeviceResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	clean, ok := protocol.CleanDeviceName(name)
	if !ok {
		return DeviceResult{}, opErr(CodeInvalidRequest, "a device name is 1 to %d characters, at least one visible, without control or invisible format characters", protocol.MaxDeviceNameRunes)
	}
	c, items, err := o.listDevices(ctx)
	if err != nil {
		return DeviceResult{}, err
	}
	it, err := resolveDevice(items, ref)
	if err != nil {
		return DeviceResult{}, err
	}
	rec, err := c.RenameDevice(ctx, it.DeviceID, clean)
	if err != nil {
		return DeviceResult{}, accountError(err, "rename the device")
	}
	return DeviceResult{Device: deviceItem(rec)}, nil
}

// RemoveDevice removes a Device of the Player: its token stops working, its
// Saves and Versions stay with their origin (E07-REQ-17, E07-REQ-18). This
// Device cannot remove itself (current_device).
func (o *Ops) RemoveDevice(ctx context.Context, ref string) (DeviceResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	c, items, err := o.listDevices(ctx)
	if err != nil {
		return DeviceResult{}, err
	}
	it, err := resolveDevice(items, ref)
	if err != nil {
		return DeviceResult{}, err
	}
	rec, err := c.RemoveDevice(ctx, it.DeviceID)
	if err != nil {
		return DeviceResult{}, accountError(err, "remove the device")
	}
	o.cfg.Logger.Info("device removed", "device_type", rec.Type)
	res := DeviceResult{Device: deviceItem(rec)}
	if o.storageConnected(ctx, c) {
		res.StorageNotice = RemovedDeviceStorageNotice
	}
	return res, nil
}

// UnpairResult is this Device after it unpaired itself (story 6.3,
// E06-REQ-59). QueueLength counts the Versions of this device still waiting
// in the queue: they stay in their emulator folders and go once the device
// joins the same account again.
type UnpairResult struct {
	Unpaired    bool `json:"unpaired"`
	QueueLength int  `json:"queue_length"`
}

// Unpair asks the Service to remove this Device, then forgets its device
// token, its id, its licence token and the access to the storage of the
// Player (E06-REQ-59). No file outside the state is touched: the saves stay
// in the emulator folders, the vault and the queue stay, and so do the
// address of the Service and the Player (joining the same account again
// keeps the queue; joining another one empties it, see adopt). A Service
// that no longer knows the token forgets it all the same; a Service out of
// reach forgets nothing (service_unreachable).
func (o *Ops) Unpair(ctx context.Context) (UnpairResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return UnpairResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return UnpairResult{}, err
	}
	if _, err := c.RemoveCurrentDevice(ctx); err != nil && !service.IsCode(err, protocol.CodeInvalidDeviceToken) {
		return UnpairResult{}, accountError(err, "remove this device")
	}
	forgetDevice(st)
	o.forgetStorageLogin()
	if err := o.save(st); err != nil {
		return UnpairResult{}, err
	}
	o.cfg.Logger.Info("device unpaired", "queue_length", len(st.Queue))
	return UnpairResult{Unpaired: true, QueueLength: len(st.Queue)}, nil
}

// forgetDevice drops what links this Device to the Service: its token, its
// id, its licence token and the last licence refusal, and the storage
// credential of the Player.
func forgetDevice(st *state.State) {
	st.DeviceToken, st.DeviceID = "", ""
	st.LicenceToken, st.LicenceRefusal = "", ""
	st.Storage = nil
}

// RemovedDeviceStorageNotice tells the player, after the removal of a
// Device, that it still holds the app password of the storage of the
// Player: SyncSave does not revoke it in Nextcloud by itself (follow-up
// review of story 8.1).
const RemovedDeviceStorageNotice = "the removed device still knows the app password of your storage: revoke that app password in the security settings of your Nextcloud, then run syncsave storage reconnect --nextcloud <server> on this device (or --user <name> with a new app password on standard input); your other devices take the new one from the Service"

// storageConnected reports whether the Player has a storage with a password:
// kept on this Device, or else known to the Service. A Service out of reach
// says no.
//
// A storage reached by OAuth has no app password: the removed Device keeps a
// short access token only, which ends within the hour (story 8.2).
func (o *Ops) storageConnected(ctx context.Context, c *service.Client) bool {
	if st, err := state.Load(o.cfg.StateDir); err == nil && st.Storage != nil {
		return !protocol.OAuthStorageKind(st.Storage.Kind)
	}
	cred, err := c.GetStorage(ctx)
	return err == nil && !protocol.OAuthStorageKind(cred.Kind)
}
