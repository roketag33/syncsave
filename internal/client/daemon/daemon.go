// Package daemon holds the operations of the Daemon: scan the device, choose
// a profile, link a root by hand, enrol with a Service, synchronise the
// saves, report their states and list the Saves. The CLI and the local API
// both call Ops (E02-REQ-20).
//
// Only the synchronisations (Sync, Finish, Prepare, and the one that ends
// Resolve and Restore) write a received Version into an emulator folder,
// through package fsx: it replaces a folder that still holds its base,
// while the emulator is closed, after the local Version went to the vault
// (INV-3, INV-7). Before they read the save folders, Sync, Finish, Status
// and the scans only undo what a crash during such a write left (fsx.Recover:
// a folder moved aside goes back in place, nothing else of the player is
// removed). Every other operation reads save folders and writes only in the
// state folder.
package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/client/macapp"
	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/core/savefs"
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
	// Codes of story 2.3.
	CodeServiceUnreachable = "service_unreachable"
	CodeConflictClosed     = "conflict_closed"
	CodeConflictOpen       = "conflict_open"
	CodeUnknownVersion     = "unknown_version"
	CodeAmbiguousVersion   = "ambiguous_version"
	CodeVersionGone        = "version_gone"
	CodeUnsentVersion      = "unsent_version"

	// Codes of story 7.2.
	CodeExportTargetNotEmpty = "export_target_not_empty"

	// Code of story 8.3: the archive of a Version the Service keeps is
	// missing from the storage of the Player (E08-REQ-32, INV-9).
	CodeStorageBlobMissing = "storage_blob_missing"

	// Code of story 4.5: the storage chosen during the setup is not one this
	// Daemon offers (setup.go).
	CodeStorageNotOffered = "storage_not_offered"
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
	// Prepare fetches the Heads before a game, under a bounded gate
	// (E02-REQ-43, E02-REQ-44); adapter "" prepares every emulator.
	Prepare(ctx context.Context, adapter string) (SyncResult, error)
	// Conflicts lists the open Conflicts without marking any Version
	// (E02-REQ-49, INV-5).
	Conflicts(ctx context.Context) (ConflictsResult, error)
	// Resolve closes the Conflict that holds the Version ref with that
	// Version as the Head (E02-REQ-50).
	Resolve(ctx context.Context, ref string) (ResolveResult, error)
	// ResolveKeepBoth is Resolve that gives each other Version a Playthrough
	// of its own (AD-25, library.go).
	ResolveKeepBoth(ctx context.Context, ref string) (ResolveResult, error)
	// Later postpones the Conflict named by ref (a Version or a Conflict
	// id), or every Conflict when ref is "" (E02-REQ-51, INV-18).
	Later(ctx context.Context, ref string) (LaterResult, error)
	// History lists the Versions the Service keeps for a Save (E02-REQ-53).
	History(ctx context.Context, adapter, titleID string) (HistoryResult, error)
	// Restore makes an older Version of a Save the Head again (E02-REQ-54).
	Restore(ctx context.Context, adapter, titleID, ref string) (RestoreResult, error)

	// Operations of story 7.1 (account.go).

	// CreateAccount creates the account of a new Player with this Device as
	// its first one, without any question (E07-REQ-01, INV-20).
	CreateAccount(ctx context.Context, req AccountRequest) (AccountResult, error)
	// StartJoin asks for a pairing code to join an account (E07-REQ-04).
	StartJoin(ctx context.Context, req AccountRequest) (JoinStatus, error)
	// JoinStatus asks once whether the code was approved, and renews an
	// expired code (E07-REQ-10).
	JoinStatus(ctx context.Context) (JoinStatus, error)
	// CancelJoin forgets the pairing in progress.
	CancelJoin(ctx context.Context) (JoinStatus, error)
	// Pair approves, from this linked Device, the code another Device shows
	// (E07-REQ-06).
	Pair(ctx context.Context, code string) (PairResult, error)
	// Devices lists the Devices of the Player (E07-REQ-15).
	Devices(ctx context.Context) (DevicesResult, error)
	// RenameDevice names a Device of the Player (E07-REQ-16).
	RenameDevice(ctx context.Context, ref, name string) (DeviceResult, error)
	// RemoveDevice removes a Device of the Player (E07-REQ-17).
	RemoveDevice(ctx context.Context, ref string) (DeviceResult, error)
	// Unpair removes this Device at the Service, then forgets its token,
	// without touching any save of the emulator folders (story 6.3,
	// E06-REQ-59).
	Unpair(ctx context.Context) (UnpairResult, error)
	// Catalog describes the catalogue of Adapters in use, the emulators the
	// last accepted catalogue made the Daemon find and the last check
	// (E03-REQ-16, E03-REQ-17).
	Catalog(ctx context.Context) (CatalogResult, error)

	// Operations of AD-25 (library.go).

	// Library lists the Profiles of the account and the Playthroughs of the
	// games of this device, without asking the Service.
	Library(ctx context.Context) (LibraryResult, error)
	// PutProfile creates a Profile, without an id, else names or archives it.
	PutProfile(ctx context.Context, p protocol.Profile) (LibraryResult, error)
	// UseProfile chooses the Profile of this device.
	UseProfile(ctx context.Context, id string) (LibraryResult, error)
	// PutPlaythrough creates, names, archives or opens a Playthrough.
	PutPlaythrough(ctx context.Context, req PlaythroughRequest) (LibraryResult, error)

	// Operations of story 3.3 (games.go).

	// Games lists the Games of the Saves of this device, with their names
	// and what the player should confirm (E03-REQ-29, E03-REQ-30).
	Games(ctx context.Context) (GamesResult, error)
	// ConfirmGame confirms, and may name, the Game of a Save; the binding
	// is shared with the other Devices of the Player (E03-REQ-33).
	ConfirmGame(ctx context.Context, req GameRequest) (GameResult, error)
	// IgnoreGame ignores a Game to confirm on this device (E03-REQ-36).
	IgnoreGame(ctx context.Context, ref GameRef) (GameResult, error)
	// UnignoreGame undoes IgnoreGame.
	UnignoreGame(ctx context.Context, ref GameRef) (GamesResult, error)

	// Operations of story 7.2 (export.go).

	// Export writes the Head of every Save of the Player into the folder
	// out, absent or empty, whatever the licence (E07-REQ-39, INV-15).
	Export(ctx context.Context, out string) (ExportResult, error)

	// Operations of story 7.4 (purchase.go).

	// PurchaseLink asks the Service for a single-use purchase link of this
	// Device, to open in a browser.
	PurchaseLink(ctx context.Context) (PurchaseLink, error)

	// Operations of story 7.3 (accountweb.go).

	// AccountLink asks the Service for a single-use access link to the web
	// account space, to open in a browser.
	AccountLink(ctx context.Context) (AccountLink, error)
	// EnterLicenceKey attaches a licence key to the account of this Device,
	// or links a Device without an account by it (E07-REQ-69 to
	// E07-REQ-75).
	EnterLicenceKey(ctx context.Context, req LicenceKeyRequest) (LicenceKeyResult, error)

	// Operations of story 4.1 (update.go).

	// UpdateCheck checks the signed manifest of the client binaries on the
	// Service and tells whether a newer version is available (E04-REQ-31 to
	// E04-REQ-34).
	UpdateCheck(ctx context.Context) (UpdateResult, error)
	// UpdateApply checks again, downloads and verifies the binary of a
	// newer version, then installs it once no upload nor write of a Save
	// runs (E04-REQ-31, E04-REQ-32, E04-REQ-36).
	UpdateApply(ctx context.Context) (UpdateResult, error)
	// UpdateApplyWith is UpdateApply with the options of the desktop
	// application (update_offer.go).
	UpdateApplyWith(ctx context.Context, opts UpdateOptions) (UpdateResult, error)
	// SetAutoUpdate records whether the desktop application installs its new
	// versions by itself.
	SetAutoUpdate(ctx context.Context, on bool) (UpdateState, error)
}

// ScanResult describes what a scan found and what it bound.
type ScanResult struct {
	Emulators []EmulatorResult `json:"emulators"`
	// Saves are the Saves bound in this scan, each with its Bindings.
	Saves []SaveResult `json:"saves"`
	// ProfileChoices lists the emulators with several profiles and no
	// choice: their saves are not bound.
	ProfileChoices []ProfileChoice `json:"profile_choices"`
	// Firmware is the id of the firmware of the device the scan recognised
	// (story 6.1, E06-REQ-07), absent for none.
	Firmware string `json:"firmware,omitempty"`
	// DeniedEmulators are the names of the emulators whose folders the system
	// (macOS) does not let the Daemon read, until the player allows it.
	DeniedEmulators []string `json:"denied_emulators,omitempty"`
	// FolderAccess is FolderAccessWaiting while the system (macOS) waits for
	// the player to say whether a folder may be read: nothing was scanned, the
	// Daemon scans by itself after the answer.
	FolderAccess string `json:"folder_access,omitempty"`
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
	// LeftOut is the number of saves of an emulator no longer made that another
	// emulator of this device replaces; linking its folder takes them back.
	LeftOut int `json:"left_out,omitempty"`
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
	// Catalog defaults to the embedded catalogue. A signed catalogue of a
	// higher version, received from the Service and kept in the state
	// folder, replaces it while it stays valid (AD-09).
	Catalog *adapters.Catalog
	// TrustedKeys are the public keys that may sign a received catalogue;
	// nil means the keys embedded in the binary (catalog/keys.json). An empty
	// set refuses every received catalogue.
	TrustedKeys *catalogsign.KeySet
	// DaemonVersion is compared with the min_daemon_version of a received
	// catalogue; empty means buildinfo.Version.
	DaemonVersion string
	// CatalogEvery is the period of the catalogue check on CatalogClock
	// (E03-REQ-07); 0 means 24 h. After a failure the check runs again
	// after min(1 h, CatalogEvery).
	CatalogEvery time.Duration
	// CatalogClock measures the rhythm of the catalogue check, and nothing
	// else. It defaults to a monotonic clock that keeps counting while the
	// device sleeps: CLOCK_BOOTTIME on Linux, falling back to the clock of
	// the process when the kernel does not give it; the clock of the
	// process elsewhere (INV-16). Tests pass their simulated clock.
	CatalogClock Clock
	// FS reads the folders of the emulators; nil means the file system of the
	// device. On Android it holds the folders the player authorised (story
	// 10.4), and a driver that is not Native (driven.go).
	FS savefs.FS
	// SaveFS measures and writes the saves themselves; nil means FS. On
	// Android, FS keeps the listings of one operation, which a write must
	// never rely on (story 10.2).
	SaveFS savefs.FS
	// Emulator tells whether the emulator of an Adapter is closed, when the
	// save folders are reached through a driver: Processes then says nothing.
	// nil, or an error, counts as open: nothing is written (E10-REQ-37).
	Emulator func(adapter string) (EmulatorState, error)
	// Playing reports whether a game may be on the screen, where Processes says
	// nothing (driven.go): the pictures are then neither read nor asked for. nil
	// means that such a device has no shelf.
	Playing func() bool
	// HashROM and FileID are those of detect.Env; nil means the cache of
	// ROM hashes of the process, and no FileID.
	HashROM func(rule, path string) (string, error)
	FileID  func(path string) (string, error)
	// HTTPClient defaults to service.NewHTTPClient(), which bounds the
	// connection, the TLS handshake and the wait for an answer.
	HTTPClient *http.Client
	// ServiceTimeout bounds each metadata call to the Service (Heads,
	// commit, device); 0 means service.DefaultCallTimeout. Tests shorten it.
	ServiceTimeout time.Duration
	// Clock measures the stability window and the upload delays on a
	// monotonic clock (INV-16); it defaults to the clock of the process.
	Clock Clock
	// SleepClock (story 5.1) is a monotonic clock that keeps counting while
	// the device sleeps (CLOCK_BOOTTIME on Linux). Its gap with Clock tells
	// a sleep: an upload delay measured across one is marked interrupted
	// (OKR-4, INV-16), and the loop catches up at once after it. It defaults
	// to the boot clock when Clock is the clock of the process; nil (no
	// detection of a sleep) when a test injects Clock without it. It is
	// never a date.
	SleepClock Clock
	// Processes lists the running executables in lower case; it defaults
	// to procs.Running. An error counts as "an emulator may run".
	Processes func() (map[string]bool, error)
	// ProgramFolder is the folder of the executable of a running process, ""
	// when unknown; it defaults to procs.Folder.
	ProgramFolder func(name string) string
	// Program is what starts again the program of a running process, ""
	// when unknown; it defaults to procs.Program. Start starts it; it defaults to
	// procs.Start.
	Program func(name string) string
	Start   func(program string, args []string) (ended <-chan struct{}, err error)
	// Volume names the disk of a folder; it defaults to fsx.Volume.
	Volume func(dir string) string
	// GateTimeout bounds every call to the Service of a prepare (the gate,
	// E02-REQ-44); 0 means 10 s.
	GateTimeout time.Duration
	// FetchTimeout bounds the download of one archive outside a prepare;
	// 0 means 5 min.
	FetchTimeout time.Duration
	// FolderPatience is how long a read of a Mac may take before it counts as
	// waiting for the player to answer the system (access.go); 0 means 1 s.
	FolderPatience time.Duration
	// PollEvery is the period of the poll of the changes feed by the loop
	// (AD-17); 0 means 15 min.
	PollEvery time.Duration
	// PeekEvery is how often the Daemon of the desktop application asks the
	// changes feed whether there is news, while no emulator runs; it
	// synchronises only then. 0 means DefaultPeekEvery.
	PeekEvery time.Duration
	// Logger receives the events the player may need to know of later (a
	// save folder kept aside after a crash); nil discards them. Its records
	// never hold a path nor a token.
	Logger *slog.Logger
	// Hostname gives the default name of this Device when an account is
	// created or joined (story 7.1); it defaults to the name of this computer.
	Hostname func() (string, error)
	// LicenceKeys are the public keys that may sign a licence token (story
	// 7.2); nil means the keys embedded in the binary (licence/keys.json).
	// Without any key the Daemon does not check the licence: it never asks
	// for a token and leaves the decision to the Service.
	LicenceKeys *licence.KeySet
	// WallClock gives the system time. It is read only to judge the end of
	// validity and of the right to upload of a licence token, through the
	// bounded time (licence.BoundedNow), never to decide on, sort or measure
	// a save (INV-16, E07-REQ-28); it defaults to time.Now.
	WallClock func() time.Time
	// BuildTime is the date of the build, a floor of the bounded time of
	// the licence; zero means buildinfo.BuildTime().
	BuildTime time.Time

	// BootTime and BootID measure the first synchronisation of a device
	// (story 6.1, OKR-5) on the monotonic clock of the system, never on a
	// date: the time since the system started, and an id of the current
	// boot. nil means CLOCK_BOOTTIME and /proc/sys/kernel/random/boot_id on
	// Linux; elsewhere the clock of the process and an id drawn when the
	// process starts.
	BootTime func() (time.Duration, error)
	BootID   func() string

	// NetworkUp reports whether the network link of this device is up
	// (story 6.2: the Wi-Fi of a handheld, read from the kernel, never by
	// probing the storage nor the Service, AD-17). When it goes from down to
	// up between two Ticks, the catch-up of the queue runs at once, without
	// waiting for the retry period (E06-REQ-38). nil: no such trigger.
	NetworkUp func() bool

	// StorageHTTPClient reaches the storage of the Player and the Nextcloud
	// Login Flow (story 8.1); nil means the default client of the WebDAV
	// package. Tests give the client of their test server.
	StorageHTTPClient *http.Client
	// GoogleDrive replaces the addresses of the Google Drive API, for tests
	// only: nothing the Service answers changes them.
	GoogleDrive gdrive.Endpoints

	// CoversTransport carries the requests to the sources of covers; nil means
	// the network. Only tests set it: HTTPClient is never used for them.
	CoversTransport http.RoundTripper

	// Fields of story 4.1 (update.go).

	// ReleaseKeys are the public keys that may sign the manifest of the
	// client binaries; nil means the keys embedded in the binary
	// (packaging/keys/distribution.json). An empty set disables every remote
	// update: no request is made (E04-REQ-34).
	ReleaseKeys *releasesign.KeySet
	// Packaging is "desktop" for the Daemon shipped with the desktop
	// application, which updates through the installer of the application;
	// "" means buildinfo.Packaging.
	Packaging string
	// Target is the target of the binaries this Daemon installs, such as
	// linux-amd64; "" means the target of this binary.
	Target string
	// Installer installs a verified file; nil means the installer of the
	// system (SystemInstaller).
	Installer Installer
	// Restart is called once an update is installed, after the lock is
	// released; the Daemon stops cleanly there and systemd or the
	// application starts it again. nil does nothing (the CLI).
	Restart func()

	// DefaultServerURL is the address of the Service an account is created
	// or joined on when the request gives none (story 4.5): the desktop
	// application never asks for it. "" means none: such a request answers
	// invalid_server_url.
	DefaultServerURL string

	// Fields of story 6.4 (update.go).

	// AppDir is the application folder of a muOS package
	// (SYNCSAVE_APP_DIR), "" elsewhere. Set, this Daemon updates with the
	// file of kind muos, installed in this folder by the system installer.
	AppDir string
	// UpdateEvery is the period of the automatic update check of a console
	// and of the desktop application on CatalogClock; 0 means
	// DefaultUpdateEvery.
	UpdateEvery time.Duration
	// UpdateRetry replaces it on the desktop after a Service out of reach; 0
	// means DefaultUpdateRetry.
	UpdateRetry time.Duration
}

// Defaults of Config.
const (
	DefaultGateTimeout  = 10 * time.Second
	DefaultFetchTimeout = 5 * time.Minute
	DefaultPollEvery    = 15 * time.Minute
	// DefaultPeekEvery: a game left on a console is on the PC by the time the
	// player sits there. Assumption, to be confirmed by the user.
	DefaultPeekEvery = time.Minute
	// peekTimeout bounds that small question: the Daemon does nothing else
	// meanwhile.
	peekTimeout = 5 * time.Second
)

// Ops runs the operations on one state folder, one at a time.
type Ops struct {
	cfg Config
	mu  sync.Mutex

	// unread holds the adapters whose folders the last detection could not
	// read (story 10.4).
	unread map[string]bool
	// barred holds, among them, the ones the system refuses to show (macOS,
	// until the player allows it).
	barred map[string]bool
	// access is what the detections of a Mac read through, nil elsewhere;
	// postponed: one was put off until the player answers macOS (access.go).
	access    *folderGate
	postponed bool
	// aside holds the adapters whose folders this run must not read
	// (CatchUpWithout).
	aside map[string]bool
	// gate is the one of the prepare in progress through a driver, else nil;
	// waited is the longest stability window this run waited, in seconds
	// (driven.go).
	gate   *gate
	waited int

	// marks holds, by Version id, the monotonic time at which the emulator
	// closed, for the Versions that Finish queued in this process (OKR-4).
	marks map[string]closeMark
	// lastRun is when Sync or Finish last ran; ran is false before.
	lastRun time.Duration
	// played are the saves of the running games, playLooked when they were last
	// looked at, and playSent when one of an emulator last left (ingame.go).
	played     map[bindingKey]*playedSave
	playLooked time.Duration
	playSent   map[string]time.Duration
	// play is the game in progress, and playNews what the mark over it says
	// (play.go).
	play     *playing
	playNews playNews
	// shelf is what the shelf knows of the games (shelf.go), and opened the last
	// game opened of each program, by its name (opengame.go); both under mu, but
	// for the pictures, which have their own lock. openMu lets one game open at a
	// time; it is taken before mu.
	shelf  shelf
	opened map[string]openedGame
	openMu sync.Mutex
	// covers are the covers downloaded (covers.go), with their own lock.
	covers *covers.Store
	// lastPeek is when the changes feed was last asked for news only.
	lastPeek time.Duration
	ran      bool
	// running holds the adapters whose emulator ran at the previous Tick;
	// nil before the first one. seen holds, by adapter, the monotonic time
	// of the last Tick that saw its emulator run.
	running map[string]bool
	seen    map[string]time.Duration
	// fresh is true during a run once the Heads of the Service were read
	// in that run (see knownHead).
	fresh bool
	// askedDates is true once this process asked for the full list of Saves:
	// what it does not know of the Heads, the Service did not tell.
	askedDates bool
	// offline is true when the last run of this process could not reach
	// the Service; Status reports it (E04-REQ-16).
	offline bool
	// sessionStarts holds, by adapter, the monotonic time of the prepare
	// that opened its session, in this process (OKR-3).
	sessionStarts map[string]time.Duration
	// join is the pairing in progress (story 7.1), in memory only: its wait
	// token never goes to disk, and a restart starts the pairing again.
	join *joining

	// cat is the catalogue in use, read and replaced under mu: embedded, the
	// catalogue of the binary (or of Config), or the signed one received from
	// the Service (origin). catChecked is true once a check asked the Service
	// in this process, catLast is the time of that request on CatalogClock
	// and catFailed tells whether it failed (catalog.go).
	cat        *adapters.Catalog
	embedded   *adapters.Catalog
	origin     string
	catChecked bool
	catLast    time.Duration
	catFailed  bool

	// proposeOnly, set by tests only, makes the identity of a Save only
	// proposed, the only source of one before story 3.5 (games.go).
	// gamesChecked is true once GamesTick asked the Service in this process,
	// gamesLast is the monotonic time of that try.
	proposeOnly  func(adapter, ref string) bool
	gamesChecked bool
	gamesLast    time.Duration
	// held holds the keys of the Bindings whose queued Versions must not
	// leave: a Save held, ignored or bound to another Game since, as the
	// last detection found them (identify, games.go).
	held map[bindingKey]bool
	// names keeps the names read in the files of the emulators.
	names detect.NameCache

	// storageLogin is the Nextcloud login in progress (story 8.1), in
	// memory only, as join.
	storageLogin *storageLogin
	// accessToken is the last access token of an OAuth storage, with the end
	// of its validity (story 8.2), in memory only.
	accessToken *accessToken
	// driveWritten are the files just written to the Google Drive of the
	// Player, in memory only: every operation opens its own client.
	driveWritten gdrive.Written
	// storageRefusedAt is the monotonic time the storage of the Player last
	// refused a write by itself (storage_refused: a full quota, a read-only
	// folder), in memory only: until storageRefusedRetry has passed, the
	// archives are not sent again; a restart tries once more.
	storageRefusedAt *time.Duration

	// gamesPlayer is the Player of the last GamesTick request: another
	// Player (adopt) makes the next GamesTick due at once. gamesOld is true
	// while the Service answers a confirmation as a Service older than the
	// game bindings (404, 405, 501): it stays pending, sent again at the
	// PollEvery rhythm. idents holds, by (adapter, profile, ref), what each
	// Save resolves to, as the last detection found it (games.go).
	gamesPlayer string
	gamesOld    bool
	idents      map[bindingKey]resolved
	// updateMu serialises the update operations (update.go); it is taken
	// before mu, never while mu is held. updateFailure, read and written
	// under mu, is the last refused update check or apply (INV-9).
	updateMu      sync.Mutex
	updateFailure *UpdateFailure
	// notice is what the application compares while its window is closed.
	notice notice
	// updateDownload is the download of an update in progress (story 5.4).
	updateDownload atomic.Pointer[updateDownload]

	// firmware is the firmware the last detection recognised (story 6.1),
	// firmwareKnown false before the first one.
	firmware      string
	firmwareKnown bool
	// svcMu guards svcTime, the latest time a response of the Service gave
	// in its Date header, or the last time of the Service of the state: one
	// floor of the bounded time of TLS and of the licence, never a time to
	// decide on, sort or measure a save (E06-REQ-24 to E06-REQ-26, INV-16).
	svcMu   sync.Mutex
	svcTime time.Time

	// Fields of story 4.3 (launch.go). launchMu guards launches, appSeen and
	// appSeenOK, in memory only; it is taken after mu, never before, and
	// alone by the reads of the application, which must not wait for a
	// synchronisation. launches holds the launches of syncsave run that wait
	// for a choice of the player, by id. appSeen is the monotonic time of the
	// last GET /v1/launches of the application; appSeenOK is false before.
	launchMu  sync.Mutex
	launches  map[string]*launch
	appSeen   time.Duration
	appSeenOK bool

	// Fields of story 5.1. catView is the catalogue in use, stored at each
	// change of cat and read without mu by ResolveShortcut: a link must
	// answer while a synchronisation holds mu. sessionName is the name that
	// a prepare, a launch or a finish of the current run gave when it covers
	// several Adapters (an alias: retroarch, dolphin-emu): the key of its one
	// session (OKR-3); read and written under mu. lastTick and lastTickSleep
	// are the readings of Clock and SleepClock at the previous Tick;
	// tickedOnce is false before it.
	catView       atomic.Pointer[adapters.Catalog]
	sessionName   string
	lastTick      time.Duration
	lastTickSleep time.Duration
	tickedOnce    bool
	// telemetryTried is true once this process tried to send the event of
	// the first synchronisation (story 4.5, telemetry.go), under mu: a
	// refused send is tried again by the next process only.
	telemetryTried bool

	// Fields of story 6.2. netUp is the last reading of Config.NetworkUp,
	// netKnown false before the first one; read and written under mu.
	netUp    bool
	netKnown bool

	// Fields of story 6.4 (update.go), read and written under mu.
	// updatePending is true while an update postponed during a game waits;
	// updateChecked is true once UpdateTick ran in this process and
	// updateLast is the time of that run on CatalogClock.
	updatePending bool
	updateChecked bool
	updateLast    time.Duration
	// updateWait is the wait from updateLast to the next check of the desktop
	// application; offer is the version it found (update_offer.go).
	updateWait time.Duration
	offer      updateOffer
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
	if cfg.GOOS == "linux" {
		// Story 6.1: the roots and markers of a firmware are absolute paths
		// written under {SYNCSAVE_ROOTFS}, which is "/" unless set (tests
		// point it to a simulated tree).
		getenv := cfg.Getenv
		cfg.Getenv = func(k string) string {
			if v := getenv(k); v != "" || k != EnvRootFS {
				return v
			}
			return "/"
		}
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
		// Story 5.1: a sleep shows as the gap between the boot clock and
		// the clock of the process, which stops while the device sleeps.
		if cfg.SleepClock == nil {
			cfg.SleepClock = newCatalogClock()
		}
	}
	if cfg.Processes == nil {
		cfg.Processes = procs.Running
		if cfg.ProgramFolder == nil {
			cfg.ProgramFolder = procs.Folder
		}
		if cfg.Program == nil {
			cfg.Program = procs.Program
		}
	}
	if cfg.ProgramFolder == nil {
		cfg.ProgramFolder = func(string) string { return "" }
	}
	if cfg.Program == nil {
		cfg.Program = func(string) string { return "" }
	}
	if cfg.Start == nil {
		cfg.Start = procs.Start
	}
	if cfg.Volume == nil {
		cfg.Volume = fsx.Volume
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.GateTimeout <= 0 {
		cfg.GateTimeout = DefaultGateTimeout
	}
	if cfg.FetchTimeout <= 0 {
		cfg.FetchTimeout = DefaultFetchTimeout
	}
	if cfg.PollEvery <= 0 {
		cfg.PollEvery = DefaultPollEvery
	}
	if cfg.PeekEvery <= 0 {
		cfg.PeekEvery = DefaultPeekEvery
	}
	if cfg.Hostname == nil {
		cfg.Hostname = defaultHostname
	}
	if cfg.TrustedKeys == nil {
		keys, err := catalogsign.EmbeddedKeys()
		if err != nil {
			return nil, err
		}
		cfg.TrustedKeys = keys
	}
	if cfg.DaemonVersion == "" {
		cfg.DaemonVersion = buildinfo.Version
	}
	if cfg.CatalogEvery <= 0 {
		cfg.CatalogEvery = DefaultCatalogEvery
	}
	if cfg.CatalogClock == nil {
		cfg.CatalogClock = newCatalogClock()
	}
	if cfg.LicenceKeys == nil {
		keys, err := licence.EmbeddedKeys()
		if err != nil {
			return nil, err
		}
		cfg.LicenceKeys = keys
	}
	if cfg.WallClock == nil {
		cfg.WallClock = time.Now
	}
	if cfg.BuildTime.IsZero() {
		cfg.BuildTime = buildinfo.BuildTime()
	}
	if cfg.ReleaseKeys == nil {
		keys, err := releasesign.EmbeddedKeys()
		if err != nil {
			return nil, err
		}
		cfg.ReleaseKeys = keys
	}
	if cfg.Packaging == "" {
		cfg.Packaging = buildinfo.Packaging
	}
	if cfg.Target == "" {
		cfg.Target = defaultTarget()
	}
	if cfg.Installer == nil {
		cfg.Installer = SystemInstaller{GOOS: cfg.GOOS, AppDir: cfg.AppDir, StateDir: cfg.StateDir}
	}
	if cfg.UpdateEvery <= 0 {
		cfg.UpdateEvery = DefaultUpdateEvery
	}
	if cfg.UpdateRetry <= 0 {
		cfg.UpdateRetry = DefaultUpdateRetry
	}
	if cfg.Restart == nil {
		cfg.Restart = func() {}
	}
	if cfg.BootTime == nil {
		cfg.BootTime = defaultBootTime()
	}
	if cfg.BootID == nil {
		cfg.BootID = defaultBootID()
	}
	o := &Ops{
		cfg: cfg, marks: map[string]closeMark{}, seen: map[string]time.Duration{}, sessionStarts: map[string]time.Duration{},
		launches: map[string]*launch{},
	}
	if cfg.GOOS == "darwin" && savefs.Or(cfg.FS).Native() {
		if cfg.FolderPatience <= 0 {
			cfg.FolderPatience = folderPatience
		}
		o.access = &folderGate{FS: savefs.Or(cfg.FS), patience: cfg.FolderPatience}
	}
	o.covers = covers.Open(filepath.Join(cfg.StateDir, coversDir), covers.NewClient(cfg.CoversTransport), cfg.CatalogClock.Now, cfg.Clock.Sleep)
	// E06-REQ-24: the client of the Service checks the certificate at the
	// bounded time, so that a console whose clock starts in 1970 still
	// reaches it. The bounded time serves TLS and the licence only.
	if o.cfg.HTTPClient == nil {
		o.cfg.HTTPClient = service.NewHTTPClient()
	}
	if t, ok := o.cfg.HTTPClient.Transport.(*http.Transport); ok {
		t = t.Clone()
		if t.TLSClientConfig == nil {
			t.TLSClientConfig = &tls.Config{}
		}
		t.TLSClientConfig.Time = o.boundedNow
		hc := *o.cfg.HTTPClient
		hc.Transport = t
		o.cfg.HTTPClient = &hc
	}
	// The last time of the Service kept in the state is the first floor of
	// the bounded time; an unreadable state leaves none.
	if st, err := state.Load(cfg.StateDir); err == nil {
		if last, err := licence.ParseTime(st.LastServiceTime); err == nil {
			o.svcTime = last
		}
	}
	o.loadCatalog()
	if st, err := state.Load(cfg.StateDir); err == nil {
		o.note(st)
		o.offer.setManual(st.ManualUpdates)
	}
	if cfg.GOOS == "darwin" && o.isDesktop() {
		if v := macapp.Failed(cfg.StateDir); v != "" {
			o.offer.setFailed(v, 0)
			if o.newer(v) {
				o.setUpdateFailure(&UpdateFailure{Code: CodeUpdateInstallFailed, Version: v})
			}
		}
	}
	if cfg.GOOS == "windows" && o.isDesktop() {
		if v := o.leftInstalling(); o.newer(v) {
			o.offer.setFailed(v, o.cfg.CatalogClock.Now()+updateAgain)
			o.setUpdateFailure(&UpdateFailure{Code: CodeUpdateInstallFailed, Version: v})
		} else if v != "" {
			o.forgetInstalling()
		}
	}
	return o, nil
}

// EnvRootFS is the variable under which a firmware of the catalogue writes
// its absolute paths ({SYNCSAVE_ROOTFS}/opt/muos); "/" on Linux unless set.
const EnvRootFS = "SYNCSAVE_ROOTFS"

// noteServiceTime keeps t, the time a response of the Service gave, when it
// is later than the latest one known: it never moves back (E06-REQ-26).
func (o *Ops) noteServiceTime(t time.Time) {
	o.svcMu.Lock()
	defer o.svcMu.Unlock()
	if t.After(o.svcTime) {
		o.svcTime = t.UTC().Truncate(time.Second)
	}
}

// serviceTime returns the latest time of the Service known, zero when none.
func (o *Ops) serviceTime() time.Time {
	o.svcMu.Lock()
	defer o.svcMu.Unlock()
	return o.svcTime
}

// boundedNow is the bounded time: the latest of the system time, the build
// date and the latest time of the Service known (licence.BoundedNow). Only
// the TLS check and the licence read it, never a decision, a sort or a
// measure of a save (E06-REQ-25, INV-16).
func (o *Ops) boundedNow() time.Time {
	return licence.BoundedNow(o.cfg.WallClock(), o.cfg.BuildTime, o.serviceTime())
}

func (o *Ops) detect(st *state.State) (detect.Result, error) {
	found, err := o.detectRaw(st)
	if err != nil {
		return found, err
	}
	return o.identify(st, found), nil
}

// detectRaw detects the emulators and their Saves before the identity of
// the Saves applies (games.go): held and ignored Saves included.
func (o *Ops) detectRaw(st *state.State) (detect.Result, error) {
	found, err := o.detectGated(st)
	if err != nil {
		return found, err
	}
	keepNames(st, found)
	return found, nil
}

// detectRecovered detects the emulators after putting back the save folders
// that a crash during a write left aside (recoverLeftovers), so that no
// operation reports such a folder absent.
func (o *Ops) detectRecovered(st *state.State) (detect.Result, error) {
	found, err := o.detect(st)
	if err != nil {
		return found, err
	}
	if o.recoverLeftovers(st, found) {
		return o.detect(st)
	}
	return found, nil
}

// recoverLeftovers runs fsx.Recover for every save folder that has
// leftovers of an interrupted write, in every folder of a detected emulator
// that holds save folders: a folder moved aside without a folder in its
// place is put back, unfinished extractions are removed, and an old folder
// is removed only when the save folder holds the Version the write brought
// (the known Head of its Save); otherwise it is kept as an orphan and
// logged. A pending write stays: the next synchronisation does it again.
// It reports whether a folder was put back.
func (o *Ops) recoverLeftovers(st *state.State, found detect.Result) bool {
	restored := false
	for _, emu := range found.Emulators {
		a := emu.Adapter
		for _, p := range emu.Parents {
			names, err := fsx.LeftoversOn(savefs.Or(o.cfg.FS), p.Dir)
			if err != nil {
				o.cfg.Logger.Warn("the leftovers of an interrupted write cannot be listed", "adapter", a.ID)
				continue
			}
			for _, name := range names {
				title := p.TitleID
				switch {
				case title != "":
					if name != p.Name {
						continue
					}
				case a.MatchTitle(name):
					title = a.CanonicalTitle(name)
				default:
					continue
				}
				key := o.keyHeld(st, a, p.ProfileID, title)
				target := ""
				if h := knownHead(st, key, false); h != nil {
					target = *h
				}
				rec, err := fsx.RecoverOn(o.saveFS(), filepath.Join(p.Dir, name), a.SavePatterns, target)
				o.logRecovered(a.ID, title, rec)
				if err != nil {
					o.cfg.Logger.Warn("an interrupted write could not be undone", "adapter", a.ID, "title_id", title)
				}
				restored = restored || rec.Restored
			}
		}
	}
	return restored
}

// logRecovered logs what fsx.Recover did, without a path.
func (o *Ops) logRecovered(adapter, title string, rec fsx.Recovered) {
	if rec.Restored {
		o.cfg.Logger.Info("save folder put back after an interrupted write", "adapter", adapter, "title_id", title)
	}
	if n := len(rec.Orphans); n > 0 {
		o.cfg.Logger.Warn("save folder of an interrupted write kept aside as .syncsave-orphan: the folder changed since",
			"adapter", adapter, "title_id", title, "orphans", n)
	}
}

// save writes st, with the latest time of the Service seen in this process
// when it is later than the one of st (E06-REQ-26).
func (o *Ops) save(st *state.State) error {
	if t := o.serviceTime(); !t.IsZero() {
		if last, err := licence.ParseTime(st.LastServiceTime); err != nil || t.After(last) {
			st.LastServiceTime = licence.FormatTime(t)
		}
	}
	if err := state.Save(o.cfg.StateDir, st); err != nil {
		return err
	}
	o.note(st)
	return nil
}

// Scan finds the emulators, keeps the chosen profiles and binds the save
// folders of each chosen profile (E02-REQ-01 to E02-REQ-05).
func (o *Ops) Scan(_ context.Context) (ScanResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ScanResult{}, err
	}
	res, err := o.scanAndSave(st)
	if isFolderWaiting(err) {
		return ScanResult{Emulators: []EmulatorResult{}, Saves: []SaveResult{}, ProfileChoices: []ProfileChoice{}, FolderAccess: FolderAccessWaiting}, nil
	}
	return res, err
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
	found, err := o.detectRecovered(st)
	if err != nil {
		return ScanResult{}, err
	}
	res := o.bind(st, found)
	res.Firmware = o.firmware
	res.DeniedEmulators = o.deniedEmulators()
	return res, nil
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
		// The version of the catalogue in use at this detection or link,
		// refreshed at each detection (OKR-6, E03-REQ-18).
		st.DetectionCatalogs[id] = o.cat.CatalogVersion
		profile := chooseProfile(st, emu)
		selected[id] = profile
		if profile == "" && len(emu.Profiles) > 1 {
			res.ProfileChoices = append(res.ProfileChoices, ProfileChoice{
				Adapter: id, DisplayName: emu.Adapter.DisplayName, Profiles: slices.Clone(emu.Profiles),
			})
		}
		res.Emulators = append(res.Emulators, EmulatorResult{
			Adapter: id, DisplayName: emu.Adapter.DisplayName, Method: string(emu.Method),
			Root: emu.Root, Profiles: append([]string{}, emu.Profiles...), Profile: profile, LeftOut: emu.LeftOut,
		})
	}

	saveIndex := map[protocol.SaveKey]int{}
	addSave := func(key protocol.SaveKey, b state.Binding) {
		// Compatible families name one Save (E02-REQ-32).
		key.FormatFamily = o.cat.SaveFamily(key.FormatFamily)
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
				addSave(o.keyWith(emu.Adapter, s.TitleID, b.SlotID), b)
			}
		case b.ProfileID != chosen:
			// Another profile is chosen: drop the Binding; its base is kept
			// in KeptBases below.
		default:
			// An awaited save whose game left this device was never here: there
			// is nothing to report.
			if _, found := findSave(emu, b.ProfileID, b.TitleID); !found && !b.Awaited {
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
			// What a folder found now holds is no Playthrough begun elsewhere: it
			// is of the main one, until its content says otherwise (recognise).
			// A save to receive is the one of the active Playthrough.
			b.SlotID, b.Found = slotID(profileOf(st), protocol.MainID), !s.Vacant
			if s.Vacant {
				b.SlotID = o.chosenSlotID(st, emu.Adapter, s.TitleID)
			}
			if prev, ok := previous[keyOf(b)]; ok {
				b = prev // its base and what story 2.2 keeps of it
			}
			b.Awaited, b.Place = s.Vacant, nil
			next = append(next, b)
			addSave(o.keyWith(emu.Adapter, s.TitleID, b.SlotID), b)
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
	a, ok := o.cat.Lookup(adapter)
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
	a, ok := o.cat.Lookup(adapter)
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
	if o.cfg.GOOS == "darwin" && len(a.Processes[o.cfg.GOOS]) == 0 {
		return ScanResult{}, opErr(CodeUnknownAdapter, "%s has no version for this system", a.DisplayName)
	}
	if o.access != nil {
		o.access.begin()
	}
	o.linkByHand(st, a, path)
	if o.access != nil && o.access.incomplete() {
		return ScanResult{}, folderWaiting()
	}
	return o.scanAndSave(st)
}

func (o *Ops) unknownAdapter(adapter string) *OpError {
	ids := make([]string, 0, len(o.cat.Adapters))
	for _, a := range o.cat.Adapters {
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
	c, err := o.newClient(base, token)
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
	adopt(st, base, token, dev.DeviceID, dev.PlayerID)
	if err := o.save(st); err != nil {
		return EnrollResult{}, err
	}
	o.forgetStorageLogin()
	// The Device is linked now: a pairing in progress must not adopt
	// another token over this one.
	o.join = nil
	return EnrollResult{ServerURL: base, DeviceID: dev.DeviceID, DeviceName: dev.Name, PlayerID: dev.PlayerID}, nil
}

// adopt stores in st the device token of the Device deviceID of playerID
// on the Service base: by enrolment, account creation or pairing. Moving to
// another Player clears the bases of the Bindings, the queue, the Saves and
// the changes cursor: they named Versions of the former Player.
func adopt(st *state.State, base, token, deviceID, playerID string) {
	if st.PlayerID != "" && st.PlayerID != playerID {
		for i := range st.Bindings {
			b := &st.Bindings[i]
			*b = state.Binding{Adapter: b.Adapter, ProfileID: b.ProfileID, TitleID: b.TitleID, Vault: b.Vault}
		}
		st.KeptBases = nil
		// The queue and the Saves named Versions of the former Player.
		st.Saves, st.Queue = nil, nil
		st.ChangesCursor = ""
		// The Games confirmed for the former Player are not sent to the
		// new one; its own come with the next GamesTick (story 3.3).
		st.GameBindings = nil
		// The storage credential belongs to the former Player.
		st.Storage = nil
		// The Saves of the account were those of the former Player (story 3.2).
		st.AccountSaves = nil
		st.Library, st.LibraryProfile = nil, ""
		st.AccountSavesListed = false
		// The last known Heads were those of the former Player (story 8.3,
		// follow-up review): an export without the Service must not read
		// them under the keys of the new one.
		st.KnownHeads = nil
		st.KnownHeadsComplete = false
	}
	// A licence token names one Device of one Player (story 7.2): another
	// Device or Player asks for its own. The last time of the Service seen
	// stays: it only ever moves forward (INV-16).
	if st.DeviceID != deviceID || st.PlayerID != playerID {
		st.LicenceToken, st.LicenceRefusal = "", ""
	}
	st.ServerURL, st.DeviceToken, st.DeviceID, st.PlayerID = base, token, deviceID, playerID
}

func (o *Ops) client(st *state.State) (*service.Client, error) {
	if !st.Enrolled() {
		return nil, opErr(CodeNotEnrolled, "this device is not linked to an account: run syncsave account start to create one, or syncsave account join to join yours (or syncsave enroll --server <url> --token-file <file> with a token from the administrator)")
	}
	return o.newClient(st.ServerURL, st.DeviceToken)
}

// newClient returns a client of the Service with the time limits of cfg.
func (o *Ops) newClient(serverURL, token string) (*service.Client, error) {
	c, err := service.New(serverURL, token, o.cfg.HTTPClient)
	if err != nil {
		return nil, err
	}
	c.CallTimeout = o.cfg.ServiceTimeout
	c.OnServiceTime = o.noteServiceTime
	return c, nil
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
