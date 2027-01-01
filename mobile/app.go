package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rsc.io/qr"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/protocol"
)

// callLimit bounds every operation that calls the Service, so that a
// Service that never answers leaves the screen usable within 10 s.
const callLimit = 9 * time.Second

// gateLimit bounds the wait for the Service before a game: the game opens
// within 10 s (E10-REQ-36). The folders are read before and after that wait,
// which takes about 2 s on a slow device, and the emulator then opens.
const gateLimit = 6 * time.Second

// Problems shown to the player: keys of the message catalogue.
const (
	ProblemOffline   = "android.error.offline"
	ProblemNoService = "android.error.no_service"
	ProblemTooMany   = "android.error.too_many"
	ProblemName      = "android.error.name"
	ProblemGeneric   = "android.error.generic"
)

// AppConfig is what the operations need from Android.
type AppConfig struct {
	// StateDir is the state folder, in the private storage of the
	// application and out of the backups of Android: it holds the device
	// token.
	StateDir string
	// ServiceURL is the address of the Service this build talks to.
	ServiceURL string
	// DeviceName is the name proposed for this Device: its model.
	DeviceName string
	// BootID changes at each start of the device.
	BootID string
	// clock replaces the monotonic clock of the process, for tests.
	clock daemon.Clock
	// covers replaces the network for the covers of the games, for tests.
	covers http.RoundTripper
	// NoCovers keeps the test build from asking any site for a cover.
	NoCovers bool
	// LicenceKeys replaces the trusted licence keys, for the test build
	// only; "" means the embedded ones.
	LicenceKeys string
	// Updates is true for a build that updates itself (story 10.7): the
	// published application and the test build, never the trial one.
	Updates bool
	// Version is the version X.Y.Z of the application, compared with the one
	// the Service publishes; read with Updates only.
	Version string
	// ReleaseKeys replaces the trusted distribution keys, for the test build
	// only; "" means the embedded ones.
	ReleaseKeys string
}

// App runs the operations of the Daemon in the process of the application
// (E10-REQ-01): no local API listens. Its operations run one at a time;
// only Interrupt, Shown, Turn and those of updates.go may be called meanwhile. Nothing is logged: neither the
// device token nor a pairing code leaves this package but on the screen.
type App struct {
	ops     *daemon.Ops
	service string
	folders *folders
	roms    *romHashes
	watch   *watch

	// applying is held by the update that uses installer.
	applying  sync.Mutex
	installer *installer

	mu           sync.Mutex
	cancel       context.CancelFunc
	cancelUpdate context.CancelFunc
	// openings are the games the emulators can open, as last read.
	openings map[string]Opening
	// turn counts what ended the work of the shelf, and idle ends it (shelf.go).
	turn int64
	idle context.CancelFunc

	shown atomic.Bool
}

// NewApp returns the operations of c.
func NewApp(c *AppConfig) (*App, error) {
	fsys, closed := newFolders(), &watch{}
	roms := newROMHashes(fsys, c.StateDir)
	keys, err := updateKeys(c)
	if err != nil {
		return nil, err
	}
	inst := &installer{}
	a := &App{folders: fsys, roms: roms, watch: closed, installer: inst, service: strings.TrimRight(strings.TrimSpace(c.ServiceURL), "/")}
	cfg := daemon.Config{
		StateDir: c.StateDir, GOOS: runtime.GOOS, DefaultServerURL: c.ServiceURL,
		ServiceTimeout: callLimit,
		Hostname:       func() (string, error) { return c.DeviceName, nil },
		BootID:         func() string { return c.BootID },
		FS:             fsys, HashROM: roms.hash, FileID: fsys.identify,
		Clock: c.clock, SaveFS: saveFiles{fsys}, Emulator: closed.state, GateTimeout: gateLimit,
		ReleaseKeys: keys, Packaging: daemon.PackagingAndroid, Installer: inst,
		// The application is published for this processor alone; the test
		// build, on the x86_64 emulators, reads the same file.
		Target:  releasesign.TargetAndroidARM64,
		Playing: func() bool { return !a.shown.Load() }, CoversTransport: c.covers,
	}
	if c.NoCovers {
		cfg.CoversTransport = noSite{}
	}
	if c.Updates {
		cfg.DaemonVersion = c.Version
	}
	if c.LicenceKeys != "" {
		keys, err := licence.ParseKeys([]byte(c.LicenceKeys))
		if err != nil {
			return nil, err
		}
		cfg.LicenceKeys = keys
	}
	if err := state.Protect(c.StateDir, ""); err != nil {
		return nil, err
	}
	forgetUpdate(c.StateDir)
	if a.ops, err = daemon.New(cfg); err != nil {
		return nil, err
	}
	return a, nil
}

// call returns the context of one operation.
func (a *App) call() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), callLimit)
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	return ctx, cancel
}

// Interrupt gives up the operation in progress, if any: a call to the
// Service, or the reading of the folders and of the pictures.
func (a *App) Interrupt() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.endIdle()
	if a.cancel != nil {
		a.cancel()
	}
}

// problem is the message for a failed operation, "" for nil.
func problem(err error) string {
	if err == nil {
		return ""
	}
	var oe *daemon.OpError
	if !errors.As(err, &oe) {
		return ProblemGeneric
	}
	switch oe.Code {
	case daemon.CodeServiceUnreachable:
		return ProblemOffline
	case daemon.CodeInvalidServerURL:
		return ProblemNoService
	case daemon.CodeTooManyAccounts, daemon.CodeTooManyPairings:
		return ProblemTooMany
	case daemon.CodeInvalidRequest:
		return ProblemName
	case protocol.CodeTooManyProfiles:
		return ProblemTooManyProfiles
	case protocol.CodeTooManyPlaythroughs:
		return ProblemTooManyPlaythroughs
	case daemon.CodeNotPlayed:
		return ProblemNothingToCopy
	case daemon.CodeEmulatorOpen, daemon.CodeNotSent:
		return ProblemCopyLater
	case daemon.CodeConflictClosed, daemon.CodeUnknownVersion:
		return ProblemConflictClosed
	case daemon.CodeUnsentVersion:
		return ProblemUnsent
	}
	return ProblemGeneric
}

// Account is what the application shows of the account of this Device.
type Account struct {
	Linked bool
	// Removed is true when the Device was removed from its account.
	Removed bool
	// DeviceName is "" when the Service was not asked.
	DeviceName string
	// Licence is the message key of the licence line, and LicenceDays the
	// number of days its argument n takes.
	Licence     string
	LicenceDays int
	// LicencePaused is true when the licence suspends the upload (INV-15).
	LicencePaused bool
	// Problem is the message key of a failure, "" when none.
	Problem string
}

func account(st daemon.AccountState, err error) *Account {
	out := &Account{Linked: st.Linked, Removed: st.Removed, DeviceName: st.DeviceName, Problem: problem(err)}
	out.Licence, out.LicenceDays = licenceLine(st.Licence)
	out.LicencePaused = st.Licence.UploadSuspended
	return out
}

// licenceLine is the message of the state of the licence, as the Core
// judges it (E10-REQ-14).
func licenceLine(l daemon.LicenceStatus) (string, int) {
	switch l.Cause {
	case "":
	case protocol.CodeLicenceTrialEnded:
		return "android.licence.trial_ended", 0
	case protocol.CodeLicenceRefunded:
		return "android.licence.refunded", 0
	case protocol.CodeLicenceDeviceLimit:
		return "android.licence.device_limit", 0
	case protocol.CodeLicenceExpired, protocol.CodeLicenceInvalid:
		return "android.licence.reconnect", 0
	default:
		return "android.licence.paused", 0
	}
	switch {
	case l.LicenceState == protocol.LicenceTrial && l.TrialDaysLeft != nil && *l.TrialDaysLeft == 1:
		return "android.licence.trial_one", 1
	case l.LicenceState == protocol.LicenceTrial && l.TrialDaysLeft != nil:
		return "android.licence.trial_other", *l.TrialDaysLeft
	case l.LicenceState == protocol.LicenceActive:
		return "android.licence.active", 0
	}
	return "android.licence.unknown", 0
}

// FirstLaunch starts the measure of the first synchronisation, once, on the
// monotonic clock of the system (E10-REQ-18, OKR-5).
func (a *App) FirstLaunch() error { return a.ops.MarkFirstLaunch(context.Background()) }

// Account reads the account kept on this device, without the network.
func (a *App) Account() *Account { return account(a.ops.AccountState(context.Background())) }

// Refresh asks the Service for this Device and its licence.
func (a *App) Refresh() *Account {
	ctx, done := a.call()
	defer done()
	st, err := a.ops.RefreshAccount(ctx)
	if err != nil {
		// What this device knows stays shown, with the failure.
		out := a.Account()
		out.Problem = problem(err)
		return out
	}
	return account(st, nil)
}

// request asks for a Device of type android, named after its model.
func request() daemon.AccountRequest {
	return daemon.AccountRequest{DeviceType: protocol.DeviceTypeAndroid}
}

// Create creates an account with this Device, without any question
// (E10-REQ-07, INV-20).
func (a *App) Create() *Account {
	ctx, done := a.call()
	defer done()
	res, err := a.ops.CreateAccount(ctx, request())
	out := a.Account()
	out.DeviceName, out.Problem = res.DeviceName, problem(err)
	return out
}

// Pairing is the pairing of this Device in progress.
type Pairing struct {
	// Linked is true once the code was approved.
	Linked     bool
	DeviceName string
	// Code is the code to show, "" when none is valid.
	Code        string
	ExpiresInMS int64
	Problem     string
}

func pairing(st daemon.JoinStatus, err error) *Pairing {
	return &Pairing{
		Linked: st.State == daemon.JoinLinked, DeviceName: st.DeviceName,
		Code: st.PairingCode, ExpiresInMS: st.ExpiresInMS, Problem: problem(err),
	}
}

// Join asks for a pairing code, or gives back the one in progress
// (E10-REQ-08).
func (a *App) Join() *Pairing {
	ctx, done := a.call()
	defer done()
	return pairing(a.ops.StartJoin(ctx, request()))
}

// PollJoin asks once whether the code was approved; an expired code gives a
// new one (E10-REQ-09). With a Problem, the code already shown still holds.
func (a *App) PollJoin() *Pairing {
	ctx, done := a.call()
	defer done()
	return pairing(a.ops.JoinStatus(ctx))
}

// CancelJoin forgets the pairing in progress.
func (a *App) CancelJoin() { _, _ = a.ops.CancelJoin(context.Background()) }

// PairURL is the address where the player types the code: the web account
// space, "" without a Service.
func (a *App) PairURL() string {
	if a.service == "" {
		return ""
	}
	return a.service + "/account"
}

// PairPlace is PairURL as the player reads and types it.
func (a *App) PairPlace() string {
	u, err := url.Parse(a.PairURL())
	if err != nil {
		return a.PairURL()
	}
	return u.Host + u.Path
}

// Rename names this Device (E07-REQ-16).
func (a *App) Rename(name string) *Account {
	ctx, done := a.call()
	defer done()
	devices, err := a.ops.Devices(ctx)
	var res daemon.DeviceResult
	if err == nil {
		err = errors.New("mobile: this device is not in its account")
		for _, d := range devices.Devices {
			if d.Current {
				res, err = a.ops.RenameDevice(ctx, d.DeviceID, name)
				break
			}
		}
	}
	out := a.Account()
	out.DeviceName, out.Problem = res.Device.Name, problem(err)
	return out
}

// Unpair removes this Device from its account; no save is touched
// (E10-REQ-15). A Service out of reach keeps the Device linked.
func (a *App) Unpair() *Account {
	ctx, done := a.call()
	defer done()
	_, err := a.ops.Unpair(ctx)
	out := a.Account()
	out.Problem = problem(err)
	return out
}

// Link is a single-use link to the web account space.
type Link struct {
	URL     string
	Problem string
}

// AccountLink asks for a link to the web account space, where the licence
// and its key are.
func (a *App) AccountLink() *Link {
	ctx, done := a.call()
	defer done()
	res, err := a.ops.AccountLink(ctx)
	return &Link{URL: res.URL, Problem: problem(err)}
}

// Version is the version of the Core.
func Version() string { return buildinfo.Version }

// QR is a QR code.
type QR struct{ code *qr.Code }

// NewQR returns the QR code of text.
func NewQR(text string) (*QR, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	return &QR{c}, nil
}

// Size is the number of modules of a side.
func (q *QR) Size() int { return q.code.Size }

// Dark reports a dark module.
func (q *QR) Dark(x, y int) bool { return q.code.Black(x, y) }

// Languages are the languages of the messages, separated by commas; the
// first one is the default.
func Languages() string { return strings.Join(i18n.Languages, ",") }

// Messages returns the messages of lang as a JSON object, {product}
// resolved; the other arguments stay.
func Messages(lang string) (string, error) {
	cat, err := i18n.Load()
	if err != nil {
		return "", err
	}
	out := map[string]string{}
	for _, key := range cat.Keys() {
		for _, prefix := range []string{"account.", "android.", "catalog.", "console.", "gate.offline", "language.", "legal.no_affiliation", "pairing.", "product."} {
			if strings.HasPrefix(key, prefix) {
				out[key] = cat.T(lang, key)
			}
		}
	}
	data, err := json.Marshal(out)
	return string(data), err
}
