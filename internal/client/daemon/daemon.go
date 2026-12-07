// Package daemon holds the operations of the Daemon: scan the device, choose
// a profile, link a root by hand, enrol with a Service, synchronise the
// saves, report their states and list the Saves. The CLI and the local API
// both call Ops (E02-REQ-20).
//
// Only Sync and Finish write into an emulator folder, through package fsx:
// a received Version replaces a folder that still holds its base, while the
// emulator is closed, after the local Version went to the vault (INV-3,
// INV-7). Every other operation reads save folders and writes only in the
// state folder.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Stable error codes of the operations, shared with the local API.
const (
	CodeInvalidRequest     = "invalid_request"
	CodeNotEnrolled        = "not_enrolled"
	CodeUnknownAdapter     = "unknown_adapter"
	CodeEmulatorNotFound   = "emulator_not_found"
	CodeUnknownProfile     = "unknown_profile"
	CodeInvalidPath        = "invalid_path"
	CodeInvalidServerURL   = "invalid_server_url"
	CodeInvalidDeviceToken = "invalid_device_token"
	CodeServiceError       = "service_error"
)

// OpError is an error the player can act on. Its message is meant for the
// player; it never holds a token.
type OpError struct {
	Code    string
	Message string
}

func (e *OpError) Error() string { return e.Message }

func opErr(code, format string, args ...any) *OpError {
	return &OpError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Executor runs the operations, in process (Ops) or through the local API
// of a running Daemon (localapi.Client).
type Executor interface {
	Scan(ctx context.Context) (ScanResult, error)
	SetProfile(ctx context.Context, adapter, profile string) (ScanResult, error)
	Link(ctx context.Context, adapter, path string) (ScanResult, error)
	Enroll(ctx context.Context, serverURL, token string) (EnrollResult, error)
	// Push is an alias of Sync, kept from story 2.1.
	Push(ctx context.Context) (PushResult, error)
	Sync(ctx context.Context) (SyncResult, error)
	Finish(ctx context.Context, adapter string) (SyncResult, error)
	Status(ctx context.Context) (StatusResult, error)
	ConfirmShrink(ctx context.Context, adapter, titleID string) (ConfirmResult, error)
	Saves(ctx context.Context) (protocol.SavesResponse, error)
}

// ScanResult describes what a scan found and what it bound.
type ScanResult struct {
	Emulators []EmulatorResult `json:"emulators"`
	// Saves are the Saves bound in this scan, each with its Bindings.
	Saves []SaveResult `json:"saves"`
	// ProfileChoices lists the emulators with several profiles and no
	// choice: their saves are not bound.
	ProfileChoices []ProfileChoice `json:"profile_choices"`
}

// EmulatorResult is an emulator found on the device.
type EmulatorResult struct {
	Adapter     string `json:"adapter"`
	DisplayName string `json:"display_name"`
	// Method is "auto" or "manual".
	Method   string   `json:"method"`
	Root     string   `json:"root"`
	Profiles []string `json:"profiles"`
	// Profile is the chosen profile, empty when none is chosen.
	Profile string `json:"profile"`
}

// SaveResult is a Save and its Bindings on this device.
type SaveResult struct {
	Key      protocol.SaveKey `json:"key"`
	Bindings []BindingResult  `json:"bindings"`
}

// BindingResult is a Binding of a Save.
type BindingResult struct {
	Adapter       string  `json:"adapter"`
	ProfileID     string  `json:"profile_id"`
	BaseVersionID *string `json:"base_version_id"`
}

// ProfileChoice asks the player to choose a profile.
type ProfileChoice struct {
	Adapter     string   `json:"adapter"`
	DisplayName string   `json:"display_name"`
	Profiles    []string `json:"profiles"`
}

// EnrollResult describes the Device after enrolment.
type EnrollResult struct {
	ServerURL  string `json:"server_url"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	PlayerID   string `json:"player_id"`
}

// Config is what Ops needs from the device. Tests inject it.
type Config struct {
	// StateDir is the state folder (absolute).
	StateDir string
	// GOOS selects the root templates of the catalogue.
	GOOS string
	// Getenv expands the root templates ({APPDATA}).
	Getenv func(string) string
	// Catalog defaults to the embedded catalogue.
	Catalog *adapters.Catalog
	// HTTPClient defaults to http.DefaultClient.
	HTTPClient *http.Client
	// Clock measures the stability window and the upload delays on a
	// monotonic clock (INV-16); it defaults to the clock of the process.
	Clock Clock
	// Processes lists the running executables in lower case; it defaults
	// to procs.Running. An error counts as "an emulator may run".
	Processes func() (map[string]bool, error)
}

// Ops runs the operations on one state folder, one at a time.
type Ops struct {
	cfg Config
	mu  sync.Mutex

	// marks holds, by Version id, the monotonic time at which the emulator
	// closed, for the Versions that Finish queued in this process (OKR-4).
	marks map[string]time.Duration
	// lastRun is when Sync or Finish last ran; ran is false before.
	lastRun time.Duration
	ran     bool
	// running holds the adapters whose emulator ran at the previous Tick;
	// nil before the first one.
	running map[string]bool
}

var _ Executor = (*Ops)(nil)

// New returns the operations of cfg.
func New(cfg Config) (*Ops, error) {
	if cfg.StateDir == "" {
		return nil, errors.New("daemon: no state folder")
	}
	if cfg.Getenv == nil {
		cfg.Getenv = func(string) string { return "" }
	}
	if cfg.Catalog == nil {
		c, err := adapters.Embedded()
		if err != nil {
			return nil, err
		}
		cfg.Catalog = c
	}
	if cfg.Clock == nil {
		cfg.Clock = newProcessClock()
	}
	if cfg.Processes == nil {
		cfg.Processes = procs.Running
	}
	return &Ops{cfg: cfg, marks: map[string]time.Duration{}}, nil
}

func (o *Ops) detect(st *state.State) (detect.Result, error) {
	return detect.Detect(o.cfg.Catalog, detect.Env{OS: o.cfg.GOOS, Getenv: o.cfg.Getenv, ManualRoots: st.ManualRoots})
}

func (o *Ops) save(st *state.State) error { return state.Save(o.cfg.StateDir, st) }

// Scan finds the emulators, keeps the chosen profiles and binds the save
// folders of each chosen profile (E02-REQ-01 to E02-REQ-05).
func (o *Ops) Scan(_ context.Context) (ScanResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ScanResult{}, err
	}
	return o.scanAndSave(st)
}

func (o *Ops) scanAndSave(st *state.State) (ScanResult, error) {
	res, err := o.scan(st)
	if err != nil {
		return ScanResult{}, err
	}
	if err := o.save(st); err != nil {
		return ScanResult{}, err
	}
	return res, nil
}

type bindingKey struct{ adapter, profile, title string }

func keyOf(b state.Binding) bindingKey { return bindingKey{b.Adapter, b.ProfileID, b.TitleID} }

// scan updates st (detections, profiles, Bindings) and describes it.
func (o *Ops) scan(st *state.State) (ScanResult, error) {
	found, err := o.detect(st)
	if err != nil {
		return ScanResult{}, err
	}
	return o.bind(st, found), nil
}

// bind updates st from what detection found (detections, profiles,
// Bindings, each Binding keeping what the state knew of it) and describes
// it.
func (o *Ops) bind(st *state.State, found detect.Result) ScanResult {
	res := ScanResult{Emulators: []EmulatorResult{}, Saves: []SaveResult{}, ProfileChoices: []ProfileChoice{}}
	detected := map[string]detect.Emulator{}
	selected := map[string]string{}
	for _, emu := range found.Emulators {
		id := emu.Adapter.ID
		detected[id] = emu
		st.Detections[id] = string(emu.Method)
		profile := chooseProfile(st, emu)
		selected[id] = profile
		if profile == "" && len(emu.Profiles) > 1 {
			res.ProfileChoices = append(res.ProfileChoices, ProfileChoice{
				Adapter: id, DisplayName: emu.Adapter.DisplayName, Profiles: slices.Clone(emu.Profiles),
			})
		}
		res.Emulators = append(res.Emulators, EmulatorResult{
			Adapter: id, DisplayName: emu.Adapter.DisplayName, Method: string(emu.Method),
			Root: emu.Root, Profiles: append([]string{}, emu.Profiles...), Profile: profile,
		})
	}

	saveIndex := map[protocol.SaveKey]int{}
	addSave := func(key protocol.SaveKey, b state.Binding) {
		// Compatible families name one Save (E02-REQ-32).
		key.FormatFamily = o.cfg.Catalog.SaveFamily(key.FormatFamily)
		i, ok := saveIndex[key]
		if !ok {
			i = len(res.Saves)
			saveIndex[key] = i
			res.Saves = append(res.Saves, SaveResult{Key: key})
		}
		res.Saves[i].Bindings = append(res.Saves[i].Bindings, BindingResult{
			Adapter: b.Adapter, ProfileID: b.ProfileID, BaseVersionID: b.BaseVersionID,
		})
	}

	// previous holds every known base by (adapter, profile, title): the
	// bases kept from a profile chosen before, then the current Bindings.
	previous := map[bindingKey]state.Binding{}
	for _, b := range st.KeptBases {
		previous[keyOf(b)] = b
	}
	var next []state.Binding
	for _, b := range st.Bindings {
		previous[keyOf(b)] = b
		emu, ok := detected[b.Adapter]
		chosen := selected[b.Adapter]
		switch {
		case !ok:
			// Emulator not found this time: keep the Binding and its base;
			// push reports it absent.
			next = append(next, b)
		case chosen == "":
			// No profile is chosen now (a second profile folder appeared):
			// keep the Binding and its base until the player chooses
			// (E02-REQ-03); dropping it would lose the base and make the next
			// commit a false Conflict.
			next = append(next, b)
			if s, found := findSave(emu, b.ProfileID, b.TitleID); found {
				addSave(s.Key, b)
			}
		case b.ProfileID != chosen:
			// Another profile is chosen: drop the Binding; its base is kept
			// in KeptBases below.
		default:
			if _, found := findSave(emu, b.ProfileID, b.TitleID); !found {
				// Save folder gone: keep the Binding; push reports it absent.
				next = append(next, b)
			}
			// Otherwise the loop below binds it again with its base.
		}
	}
	for _, emu := range found.Emulators {
		id := emu.Adapter.ID
		profile := selected[id]
		if profile == "" {
			continue
		}
		for _, s := range emu.SavesOf(profile) {
			b := state.Binding{Adapter: id, ProfileID: profile, TitleID: s.TitleID}
			if prev, ok := previous[keyOf(b)]; ok {
				b = prev // its base and what story 2.2 keeps of it
			}
			next = append(next, b)
			addSave(s.Key, b)
		}
	}
	slices.SortStableFunc(res.Saves, func(a, b SaveResult) int { return strings.Compare(a.Key.TitleID, b.Key.TitleID) })

	// Keep the base of every Binding that is no longer bound, so that
	// choosing its profile again finds it (P -> Q -> P).
	bound := make(map[bindingKey]bool, len(next))
	for _, b := range next {
		bound[keyOf(b)] = true
	}
	kept := []state.Binding{}
	for k, b := range previous {
		if !bound[k] && b.BaseVersionID != nil {
			kept = append(kept, b)
		}
	}
	st.Bindings = next
	st.KeptBases = kept
	return res
}

// chooseProfile returns the profile of an emulator: the stored choice while
// its folder exists, else the only profile, else none.
func chooseProfile(st *state.State, emu detect.Emulator) string {
	id := emu.Adapter.ID
	if p, ok := st.Profiles[id]; ok {
		if slices.Contains(emu.Profiles, p) || len(emu.Profiles) == 0 {
			return p
		}
		delete(st.Profiles, id)
	}
	// A single profile is used without being stored as a choice: if a second
	// profile appears later, the player is asked (E02-REQ-03).
	if len(emu.Profiles) == 1 {
		return emu.Profiles[0]
	}
	return ""
}

func findSave(emu detect.Emulator, profile, title string) (detect.Save, bool) {
	for _, s := range emu.Saves {
		if s.ProfileID == profile && s.TitleID == title {
			return s, true
		}
	}
	return detect.Save{}, false
}

func saveDir(found detect.Result, b state.Binding) (string, bool) {
	for _, emu := range found.Emulators {
		if emu.Adapter.ID != b.Adapter {
			continue
		}
		for _, s := range emu.Saves {
			if s.ProfileID == b.ProfileID && s.TitleID == b.TitleID {
				return s.Dir, true
			}
		}
	}
	return "", false
}

// SetProfile stores the profile of an emulator found on the device, then
// scans again.
func (o *Ops) SetProfile(_ context.Context, adapter, profile string) (ScanResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	a, ok := o.cfg.Catalog.Lookup(adapter)
	if !ok {
		return ScanResult{}, o.unknownAdapter(adapter)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ScanResult{}, err
	}
	found, err := o.detect(st)
	if err != nil {
		return ScanResult{}, err
	}
	var emu *detect.Emulator
	for i := range found.Emulators {
		if found.Emulators[i].Adapter.ID == a.ID {
			emu = &found.Emulators[i]
		}
	}
	if emu == nil {
		return ScanResult{}, opErr(CodeEmulatorNotFound, "%s is not found on this device; link its folder with: syncsave link %s <folder>", a.DisplayName, a.ID)
	}
	match := ""
	for _, p := range emu.Profiles {
		if strings.EqualFold(p, profile) {
			match = p
		}
	}
	if match == "" {
		return ScanResult{}, opErr(CodeUnknownProfile, "%s has no profile %q; profiles found: %s", a.DisplayName, profile, strings.Join(emu.Profiles, ", "))
	}
	st.Profiles[a.ID] = match
	return o.scanAndSave(st)
}

// Link stores a root folder found by hand for an emulator, then scans
// again (OKR-6: the emulator then counts as found manually).
func (o *Ops) Link(_ context.Context, adapter, path string) (ScanResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	a, ok := o.cfg.Catalog.Lookup(adapter)
	if !ok {
		return ScanResult{}, o.unknownAdapter(adapter)
	}
	if !filepath.IsAbs(path) {
		return ScanResult{}, opErr(CodeInvalidPath, "give the folder of %s as an absolute path", a.DisplayName)
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		return ScanResult{}, opErr(CodeInvalidPath, "%s is not a folder", path)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ScanResult{}, err
	}
	st.ManualRoots[a.ID] = filepath.Clean(path)
	return o.scanAndSave(st)
}

func (o *Ops) unknownAdapter(adapter string) *OpError {
	ids := make([]string, 0, len(o.cfg.Catalog.Adapters))
	for _, a := range o.cfg.Catalog.Adapters {
		ids = append(ids, a.ID)
	}
	return opErr(CodeUnknownAdapter, "unknown emulator %q; known: %s", adapter, strings.Join(ids, ", "))
}

// Enroll checks the device token with the Service (GET /v1/device) and
// stores it. Moving to another Player clears the bases of the Bindings:
// they named Versions of the former Player.
func (o *Ops) Enroll(ctx context.Context, serverURL, token string) (EnrollResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	base, err := service.ValidateServerURL(serverURL)
	if err != nil {
		return EnrollResult{}, opErr(CodeInvalidServerURL, "invalid Service address: %v", err)
	}
	token = strings.TrimSpace(token)
	if !service.ValidToken(token) {
		return EnrollResult{}, opErr(CodeInvalidDeviceToken, "the device token does not have the form ssd_<43 characters>")
	}
	c, err := service.New(base, token, o.cfg.HTTPClient)
	if err != nil {
		return EnrollResult{}, err
	}
	dev, err := c.Device(ctx)
	switch {
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return EnrollResult{}, opErr(CodeInvalidDeviceToken, "the Service does not know this device token")
	case err != nil:
		return EnrollResult{}, opErr(CodeServiceError, "cannot reach the Service: %v", err)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return EnrollResult{}, err
	}
	if st.PlayerID != "" && st.PlayerID != dev.PlayerID {
		for i := range st.Bindings {
			b := &st.Bindings[i]
			*b = state.Binding{Adapter: b.Adapter, ProfileID: b.ProfileID, TitleID: b.TitleID, Vault: b.Vault}
		}
		st.KeptBases = nil
		// The queue and the Saves named Versions of the former Player.
		st.Saves, st.Queue = nil, nil
	}
	st.ServerURL, st.DeviceToken, st.DeviceID, st.PlayerID = base, token, dev.DeviceID, dev.PlayerID
	if err := o.save(st); err != nil {
		return EnrollResult{}, err
	}
	return EnrollResult{ServerURL: base, DeviceID: dev.DeviceID, DeviceName: dev.Name, PlayerID: dev.PlayerID}, nil
}

func (o *Ops) client(st *state.State) (*service.Client, error) {
	if !st.Enrolled() {
		return nil, opErr(CodeNotEnrolled, "this device is not enrolled: run syncsave enroll --server <url> --token-file <file>")
	}
	return service.New(st.ServerURL, st.DeviceToken, o.cfg.HTTPClient)
}

// Saves lists the Saves of the Player on the Service.
func (o *Ops) Saves(ctx context.Context) (protocol.SavesResponse, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return protocol.SavesResponse{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return protocol.SavesResponse{}, err
	}
	out, err := c.Saves(ctx)
	if err != nil {
		if service.IsCode(err, protocol.CodeInvalidDeviceToken) {
			return out, opErr(CodeInvalidDeviceToken, "the Service no longer knows the device token: enrol again")
		}
		return out, opErr(CodeServiceError, "cannot list the Saves: %v", err)
	}
	return out, nil
}
