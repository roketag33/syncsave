// Package state keeps the local state of the Daemon in state.json, inside
// the state folder: enrolment, chosen profiles, linked roots, Bindings and
// how each emulator was found.
//
// Assumption, to be confirmed by the user: JSON instead of SQLite (AD-02)
// while the state stays small (a few Bindings, one queue entry per Binding
// at most, the archives in their own folder); state.json is rewritten
// through a temporary file and a rename, so every update is atomic.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// FileName is the name of the state file in the state folder.
const FileName = "state.json"

// EnvStateDir overrides the default state folder.
const EnvStateDir = "SYNCSAVE_STATE_DIR"

// Binding ties a save folder of an emulator to a Save (a Liaison). Its base
// is the last Version this Binding committed or met as the Head; nil means
// none yet. The fields after the base come with story 2.2; all are optional
// so that a state.json of story 2.1 reads as it is.
type Binding struct {
	Adapter       string  `json:"adapter"`
	ProfileID     string  `json:"profile_id"`
	TitleID       string  `json:"title_id"`
	BaseVersionID *string `json:"base_version_id"`

	// State is one of the seven states of the last synchronisation
	// (INV-9); Cause explains it, always set for "failed".
	State string `json:"state,omitempty"`
	Cause string `json:"cause,omitempty"`
	// Awaited marks a Binding whose save was never on this device: the game is
	// here, and its first save comes from the account.
	Awaited bool `json:"awaited,omitempty"`
	// SlotID is what follows the slot of the Adapter in the key of the Save
	// this folder holds (AD-25, protocol.PlaythroughSlot): the Playthrough its
	// content belongs to, "" for the main one. It follows the content of the
	// folder, not the choice of the player: only a switch changes it.
	SlotID string `json:"slot_id,omitempty"`
	// Switch is the write of a switch begun: after a crash, the content tells
	// whether it was done.
	Switch *Switch `json:"switch,omitempty"`
	// Place is where the save goes when a switch emptied it: detection finds
	// nothing there until the game is played.
	Place *Place `json:"place,omitempty"`
	// At is where the save was at the last synchronisation. Elsewhere, the save
	// is another one: its content is compared with the account from the start,
	// never taken for what became of the base.
	At *Place `json:"at,omitempty"`
	// Found: the save was found where it is, or its folder moved: no switch put
	// it there, and its content alone tells its Playthrough.
	Found bool `json:"found,omitempty"`
	// Blind: a switch opened the Playthrough without seeing the save it
	// replaced, which was not there any more. Until the game runs, a content
	// that comes next may be that save, back.
	Blind bool `json:"blind,omitempty"`
	// LocalVersionID is the id of the content found by the last
	// synchronisation; nil when no file was in scope.
	LocalVersionID *string `json:"local_version_id,omitempty"`
	// BaseSizeBytes is the size of the base, to notice a save that shrinks.
	BaseSizeBytes *int64 `json:"base_size_bytes,omitempty"`
	// PendingWrite is a Version waiting for the emulator to close before it
	// is written into this folder.
	PendingWrite *string `json:"pending_write,omitempty"`
	// ShrinkConfirmed is the Version the player confirmed with syncsave
	// confirm although it is much smaller than the base.
	ShrinkConfirmed *string `json:"shrink_confirmed,omitempty"`
	// ConflictID is the open Conflict of the Service that holds the Version
	// ConflictVersionID of this Binding; a later Version of this Binding is
	// committed attached to it.
	ConflictID        string  `json:"conflict_id,omitempty"`
	ConflictVersionID *string `json:"conflict_version_id,omitempty"`
	// Vault lists the archives of the local Versions replaced in this
	// folder, oldest first, relative to the state folder (INV-7).
	Vault []string `json:"vault,omitempty"`
}

// Switch is a change of Playthrough whose write began: SlotID and VersionID
// are those of the Save written, VersionID nil for one that starts empty.
type Switch struct {
	SlotID    string  `json:"slot_id"`
	VersionID *string `json:"version_id"`
	SizeBytes *int64  `json:"size_bytes,omitempty"`
	// Held: the vault cannot tell afterwards whether this write was done: it
	// had the content to replace already, or that content was not there.
	Held bool `json:"held,omitempty"`
}

// Place is the folder of a save of one file, the name of the file, and the
// name of its game.
type Place struct {
	Dir  string `json:"dir"`
	File string `json:"file"`
	Name string `json:"name,omitempty"`
	// Volume is the disk that held the save (fsx.Volume), "" when unknown.
	Volume string `json:"volume,omitempty"`
}

// SaveState is what the Daemon knows of a Save.
type SaveState struct {
	Key protocol.SaveKey `json:"key"`
	// ServiceHead is the last Head seen at the Service: answer of a commit,
	// of a 409, or of GET /v1/saves.
	ServiceHead *string `json:"service_head,omitempty"`
	// ServiceConflictID is the open Conflict of the Save at the Service.
	ServiceConflictID string `json:"service_conflict_id,omitempty"`
	// LocalConflict holds the Versions in conflict found on this device.
	LocalConflict *LocalConflict `json:"local_conflict,omitempty"`
	// SaveID is the id of the Save at the Service, once known (story 2.3).
	SaveID string `json:"save_id,omitempty"`
	// Postponed marks a Conflict the player chose to decide later (syncsave
	// resolve --later): the version of this device stays in place and the
	// Conflict stays open (INV-18).
	Postponed bool `json:"postponed,omitempty"`
}

// LocalConflict lists Versions of a Save in conflict and the Adapter of
// this device that holds each one ("" for a Version of another Device).
type LocalConflict struct {
	Versions []ConflictVersion `json:"versions"`
}

// ConflictVersion is a Version in a Conflict and where it comes from.
type ConflictVersion struct {
	VersionID string `json:"version_id"`
	Adapter   string `json:"adapter"`
}

// QueueEntry is a Version waiting to be sent; its archive is
// <state>/versions/<64 hex>.tar.zst. There is one entry per Binding at most.
type QueueEntry struct {
	Key           protocol.SaveKey `json:"key"`
	Adapter       string           `json:"adapter"`
	ProfileID     string           `json:"profile_id"`
	TitleID       string           `json:"title_id"`
	VersionID     string           `json:"version_id"`
	BaseVersionID *string          `json:"base_version_id"`
	// BaseSizeBytes is the size of the base, given back with the base to
	// the Bindings after a 409 or a refusal; absent in a state.json written
	// before it existed.
	BaseSizeBytes *int64 `json:"base_size_bytes,omitempty"`
	ConflictID    string `json:"conflict_id,omitempty"`
	SizeBytes     int64  `json:"size_bytes"`
	// FromFinish marks a Version found when an emulator closed: its upload
	// delay is measured (OKR-4).
	FromFinish bool `json:"from_finish,omitempty"`
	// SessionDurationMS is the time between syncsave prepare and syncsave
	// finish of the session that made this Version, on a monotonic clock
	// (OKR-3); nil when unknown. It goes with the commit.
	SessionDurationMS *int64 `json:"session_duration_ms,omitempty"`
	// Ref is the reference of the Save whose folder made the Version (for
	// Switch, the TitleID of its folder): it differs from TitleID when the
	// player bound the Save to another Game (story 3.3). Empty in a
	// state.json written before it existed.
	Ref string `json:"ref,omitempty"`
	// Detached marks a Version of a folder the player replaced by another one
	// (story 10.2): it still leaves, but its Binding, which now names the
	// save of the new folder, does not hold it.
	Detached bool `json:"detached,omitempty"`
}

// UploadDelay is the time between an emulator closing and the Service
// accepting the Version, on a monotonic clock (OKR-4, INV-16).
// Interrupted means the Daemon restarted in between: no delay is known.
type UploadDelay struct {
	VersionID   string `json:"version_id"`
	DelayMS     int64  `json:"delay_ms"`
	Interrupted bool   `json:"interrupted,omitempty"`
}

// MaxUploadDelays bounds the delays kept in the state.
const MaxUploadDelays = 100

// Outcomes of the fetch of a session (prepare), and of its upload (finish).
const (
	FetchOK         = "ok"
	FetchUnverified = "unverified"
	FetchConflict   = "conflict"
	FetchFailed     = "failed"
	FetchNone       = "none"

	UploadSent     = "sent"
	UploadNothing  = "nothing"
	UploadPending  = "pending"
	UploadConflict = "conflict"
	UploadFailed   = "failed"
)

// Session is one game session of an emulator, from syncsave prepare to
// syncsave finish (OKR-3). DurationMS is measured on a monotonic clock, nil
// when the session did not start in this process. Unattended means the
// session needed nothing from the player: the fetch was ok and the upload
// was sent or had nothing to send. Interrupted (story 4.3) marks a session
// that a restart of the Daemon cut: its start is not in the memory of the
// process that found it, its length and outcome are unknown, and it is
// left out of the count of sessions without intervention (AD-16); it is
// never Unattended.
type Session struct {
	Adapter     string `json:"adapter"`
	Fetch       string `json:"fetch"`
	Upload      string `json:"upload"`
	DurationMS  *int64 `json:"duration_ms"`
	Unattended  bool   `json:"unattended"`
	Interrupted bool   `json:"interrupted,omitempty"`
}

// MaxSessions bounds the sessions kept in the state.
const MaxSessions = 100

// State is the content of state.json.
type State struct {
	// Format is the least Format a Daemon must know to use this file.
	Format int `json:"format,omitempty"`

	ServerURL   string `json:"server_url,omitempty"`
	DeviceToken string `json:"device_token,omitempty"`
	DeviceID    string `json:"device_id,omitempty"`
	PlayerID    string `json:"player_id,omitempty"`
	// Profiles maps an adapter id to the chosen profile folder.
	Profiles map[string]string `json:"profiles"`
	// ManualRoots maps an adapter id to a root linked by hand.
	ManualRoots map[string]string `json:"manual_roots"`
	// ContentRoots maps an adapter id to the folders of its ROMs that the
	// player authorised apart from its saves (story 10.4): read for the hash
	// of a ROM only.
	ContentRoots map[string][]string `json:"content_roots,omitempty"`
	Bindings     []Binding           `json:"bindings"`
	// KeptBases holds the bases of Bindings dropped because another profile
	// of their emulator was chosen, by (adapter, profile, title): when the
	// player chooses that profile again, its Bindings get their base back
	// instead of committing with none (which would open a false Conflict).
	KeptBases []Binding `json:"kept_bases"`
	// Detections maps an adapter id to "auto" or "manual" (OKR-6).
	Detections map[string]string `json:"detections"`
	// Saves, Queue and UploadDelays come with story 2.2.
	Saves        []SaveState   `json:"saves,omitempty"`
	Queue        []QueueEntry  `json:"queue,omitempty"`
	UploadDelays []UploadDelay `json:"upload_delays,omitempty"`
	// ChangesCursor, OpenSessions and Sessions come with story 2.3.
	// ChangesCursor is the cursor of the changes feed of the Service (AD-17).
	ChangesCursor string `json:"changes_cursor,omitempty"`
	// OpenSessions maps an adapter id to the fetch outcome of its prepare,
	// until its finish.
	OpenSessions map[string]string `json:"open_sessions,omitempty"`
	// ClosedSessions marks the adapter ids whose session the Daemon loop
	// closed when it saw the emulator close, before an explicit finish: that
	// finish records no second session for the same game.
	ClosedSessions map[string]bool `json:"closed_sessions,omitempty"`
	// ManualSessions comes with story 6.2 (OKR-3): the open sessions
	// during which the player asked for a synchronisation by hand ("Sync
	// now"). Such a session is never counted as unattended. The mark is
	// cleared when the session opens and when it closes.
	ManualSessions map[string]bool `json:"manual_sessions,omitempty"`
	Sessions       []Session       `json:"sessions,omitempty"`
	// PairingDurationMS comes with story 7.1: the time between the first
	// pairing code shown on this device and its link to the account, on a
	// monotonic clock (OKR-5, INV-16); absent when the device did not join
	// an account by a code. It is never sent anywhere (INV-19).
	PairingDurationMS *int64 `json:"pairing_duration_ms,omitempty"`
	// DetectionCatalogs and Catalog come with story 3.1.
	// DetectionCatalogs maps an adapter id to the catalog_version of the
	// catalogue in use when its emulator was detected or linked (OKR-6,
	// E03-REQ-18), next to its method in Detections.
	DetectionCatalogs map[string]int `json:"detection_catalogs,omitempty"`
	// Catalog records the last check of the signed catalogue and the
	// emulators the last accepted catalogue made the Daemon find. The
	// catalogue itself is kept apart, in catalog.signed.json.
	Catalog *CatalogState `json:"catalog,omitempty"`
	// GameBindings and IgnoredGames come with story 3.3.
	// GameBindings are the Games the player confirmed, on this Device or on
	// another Device of the Player (AD-08); a pending one is not yet kept
	// by the Service.
	GameBindings []GameBinding `json:"game_bindings,omitempty"`
	// IgnoredGames are the Saves the player ignored on this Device: neither
	// sent nor written (INV-1). Ignoring is never sent to the Service.
	IgnoredGames []GameRef `json:"ignored_games,omitempty"`
	// Programs maps an adapter id to the folder of the executable of its
	// emulator, once this device saw it run: a portable one keeps its data there.
	// It is never sent.
	Programs map[string]string `json:"programs,omitempty"`
	// Launchers maps an adapter id to what starts its emulator again, once this
	// device saw it run (procs.Program). It is never sent.
	Launchers map[string]string `json:"launchers,omitempty"`
	// DeviceNames maps a system, then the id of a Game, to the name this
	// device last read for it in the files of an emulator: a log that names
	// it is replaced after a few games. It is never sent.
	DeviceNames map[string]map[string]string `json:"device_names,omitempty"`

	// LicenceToken, LastServiceTime and LicenceRefusal come with story 7.2.
	// LicenceToken is the last licence token of this Device that verified
	// (AD-15); like the device token, it is never logged. LastServiceTime is
	// the latest Service time seen, the issued_at of a verified token, RFC
	// 3339 in UTC: it never goes back and is one of the floors of the
	// bounded wall clock, which serves the licence alone (AD-16, INV-16).
	// LicenceRefusal is the licence code of the last upload the Service
	// refused (403), until it accepts one.
	LicenceToken    string `json:"licence_token,omitempty"`
	LastServiceTime string `json:"last_service_time,omitempty"`
	LicenceRefusal  string `json:"licence_refusal,omitempty"`

	// Storage is the storage of the Player (story 8.1), nil while the
	// archives go to the Service. Its credential is kept here, next to the
	// device token, in the protected state folder (E08-REQ-11).
	Storage *StorageState `json:"storage,omitempty"`

	// RetroArchFiles comes with the follow-up review of story 3.5: what the
	// Daemon last knew of each RetroArch save file, by its path, so that a
	// file whose core or ROM is no longer found keeps its Adapter and the
	// hash of its ROM. It holds no date (INV-6).
	RetroArchFiles []RetroArchFile `json:"retroarch_files,omitempty"`

	// FirstLaunch, FirstSyncDurationMS and FirstSyncInterrupted come with
	// story 6.1 (OKR-5): the first launch of the application on this device
	// without an account, then the time until its first synchronisation
	// that reached the Service, on the monotonic clock of the system, or
	// interrupted when the device restarted in between. Sent once, without
	// a token, a path, a name or a date, and only when the player agreed to
	// the anonymous reports (story 4.5, INV-19).
	FirstLaunch          *FirstLaunch `json:"first_launch,omitempty"`
	FirstSyncDurationMS  *int64       `json:"first_sync_duration_ms,omitempty"`
	FirstSyncInterrupted bool         `json:"first_sync_interrupted,omitempty"`

	// ManualUpdates: the player turned off the versions that the desktop
	// application installs by itself.
	ManualUpdates bool `json:"manual_updates,omitempty"`

	// ReportsConsent, SetupPending, StorageChosen and FirstSyncReported come
	// with story 4.5. ReportsConsent is the agreement of the player to the
	// anonymous reports, false by default: without it no request goes to the
	// telemetry relay of the Service (INV-19). SetupPending is true from the
	// account created or joined by this Daemon until the player ends the
	// setup of the desktop application. StorageChosen tells that the storage
	// of the account was chosen and tested, or taken over by a Device linked
	// by a code. FirstSyncReported tells that the relay accepted the event
	// of the first synchronisation: it is never sent again.
	ReportsConsent    bool `json:"reports_consent,omitempty"`
	SetupPending      bool `json:"setup_pending,omitempty"`
	StorageChosen     bool `json:"storage_chosen,omitempty"`
	FirstSyncReported bool `json:"first_sync_reported,omitempty"`

	// Library is the one of the account as last read (AD-25), nil before; and
	// LibraryProfile the Profile of this device, "" for the main one.
	Library        *protocol.Library `json:"library,omitempty"`
	LibraryProfile string            `json:"library_profile,omitempty"`
	// AccountSaves comes with story 3.2: the keys of the Saves the Service
	// holds for the Player, as the changes feed last gave them (a full list
	// replaces them, a partial one adds to them), sorted. A Ryujinx fork
	// without an entry of its index for one of them asks the player to
	// launch that game once (E03-REQ-23).
	AccountSaves []protocol.SaveKey `json:"account_saves,omitempty"`
	// AccountSavesListed reports that a full list of the changes feed filled
	// AccountSaves; until then a synchronisation asks for the full list.
	AccountSavesListed bool `json:"account_saves_listed,omitempty"`
	// KnownHeads comes with story 8.3: the last Head the changes feed of the
	// Service gave for every Save of the account, those this Device does not
	// follow included, so that an export without the Service writes them
	// from the storage of the Player (E08-REQ-34). Only the Service chooses
	// a Head: no date of this Device is kept nor used (INV-16).
	KnownHeads []KnownHead `json:"known_heads,omitempty"`
	// KnownHeadsComplete is true once a full answer of the changes feed was
	// applied: KnownHeads then lists every Save of the account. A state
	// written before story 8.3 keeps its cursor; the next refresh asks for
	// the full list.
	KnownHeadsComplete bool `json:"known_heads_complete,omitempty"`
}

// FirstLaunch is the first launch of the application: the id of the boot
// and the time since that boot, never a date (INV-16).
type FirstLaunch struct {
	BootID      string `json:"boot_id"`
	SinceBootMS int64  `json:"since_boot_ms"`
}

// KnownHead is the last Head the Service gave for the Save of Key.
type KnownHead struct {
	Key       protocol.SaveKey `json:"key"`
	VersionID string           `json:"version_id"`
	// Info is when and where that Version was made, as the Service told it:
	// for the player to read, never to decide (INV-16). Nil when unknown.
	Info *protocol.HeadInfo `json:"info,omitempty"`
}

// SetKnownHead records head and its origin as the last known Head of the Save
// of key; nil forgets the Save. Without info, the same Head keeps the one it
// had.
func (s *State) SetKnownHead(key protocol.SaveKey, head *string, info *protocol.HeadInfo) {
	for i := range s.KnownHeads {
		if s.KnownHeads[i].Key == key {
			if head == nil {
				s.KnownHeads = slices.Delete(s.KnownHeads, i, i+1)
			} else {
				if info != nil || s.KnownHeads[i].VersionID != *head {
					s.KnownHeads[i].Info = info
				}
				s.KnownHeads[i].VersionID = *head
			}
			return
		}
	}
	if head != nil {
		s.KnownHeads = append(s.KnownHeads, KnownHead{Key: key, VersionID: *head, Info: info})
	}
}

// HeadInfoOf returns when and where the last known Head of the Save of key
// was made, or nil when the Service did not tell.
func (s *State) HeadInfoOf(key protocol.SaveKey) *protocol.HeadInfo {
	for _, h := range s.KnownHeads {
		if h.Key == key {
			return h.Info
		}
	}
	return nil
}

// KnownHeadOf returns the last known Head of the Save of key, or "" and
// false.
func (s *State) KnownHeadOf(key protocol.SaveKey) (string, bool) {
	for _, h := range s.KnownHeads {
		if h.Key == key {
			return h.VersionID, true
		}
	}
	return "", false
}

// RetroArchFile is what the Daemon knows of a RetroArch save file: its
// path as detection found it, the Adapter of its core ("" when none names
// it) and the hash of its ROM ("" when unknown).
type RetroArchFile struct {
	Path    string `json:"path"`
	Adapter string `json:"adapter,omitempty"`
	ROMHash string `json:"rom_hash,omitempty"`
}

// StorageState is the credential of the storage of the Player and the
// error that stops its use ("" when it is usable): storage_auth_failed
// until a reconnection, storage_unavailable until a write succeeds.
type StorageState struct {
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	Error    string `json:"error,omitempty"`
	// AccessToken is the last short access token of a storage reached by
	// OAuth (story 8.2), protected like Password by the mode of the file; the
	// end of its validity is not kept (INV-16). AccountLabel names the
	// account for display.
	AccessToken  string `json:"access_token,omitempty"`
	AccountLabel string `json:"account_label,omitempty"`
}

// Outcomes of a check of the signed catalogue (CatalogCheck.Outcome).
const (
	// CatalogAccepted: a newer catalogue was verified and is now in use.
	CatalogAccepted = "accepted"
	// CatalogRefused: the catalogue received was refused; Code says why.
	CatalogRefused = "refused"
	// CatalogIgnored: the Service has no newer catalogue (catalog_not_newer).
	CatalogIgnored = "ignored"
	// CatalogNonePublished: the Service has no catalogue.
	CatalogNonePublished = "none_published"
	// CatalogUnreachable: the Service did not answer.
	CatalogUnreachable = "unreachable"
	// CatalogServiceError: the Service answered with an error; Code is its
	// problem code.
	CatalogServiceError = "service_error"
)

// CatalogState is what the Daemon remembers of the signed catalogue, with
// no date (INV-16).
type CatalogState struct {
	LastCheck    *CatalogCheck `json:"last_check,omitempty"`
	NewEmulators []NewEmulator `json:"new_emulators,omitempty"`
}

// CatalogCheck is the outcome of the last check of the signed catalogue.
type CatalogCheck struct {
	Outcome string `json:"outcome"`
	// Code is the stable code of a refusal or of an error.
	Code string `json:"code,omitempty"`
	// CatalogVersion is the version received, when it could be read after
	// the signature was verified.
	CatalogVersion int `json:"catalog_version,omitempty"`
}

// NewEmulator is an emulator that an accepted catalogue made the Daemon
// find, which the catalogue in use before did not (E03-REQ-17).
type NewEmulator struct {
	Adapter        string `json:"adapter"`
	CatalogVersion int    `json:"catalog_version"`
}

// SaveOf returns the entry of the Save of key, added when missing.
func (s *State) SaveOf(key protocol.SaveKey) *SaveState {
	for i := range s.Saves {
		if s.Saves[i].Key == key {
			return &s.Saves[i]
		}
	}
	s.Saves = append(s.Saves, SaveState{Key: key})
	return &s.Saves[len(s.Saves)-1]
}

// Enrolled reports whether the Device has a Service and a token.
func (s *State) Enrolled() bool { return s.ServerURL != "" && s.DeviceToken != "" }

func (s *State) normalize() {
	if s.Profiles == nil {
		s.Profiles = map[string]string{}
	}
	if s.ManualRoots == nil {
		s.ManualRoots = map[string]string{}
	}
	if s.Detections == nil {
		s.Detections = map[string]string{}
	}
	if s.DetectionCatalogs == nil {
		s.DetectionCatalogs = map[string]int{}
	}
	if s.Bindings == nil {
		s.Bindings = []Binding{}
	}
	if s.KeptBases == nil {
		s.KeptBases = []Binding{}
	}
	sortBindings(s.Bindings)
	sortBindings(s.KeptBases)
	if len(s.UploadDelays) > MaxUploadDelays {
		s.UploadDelays = s.UploadDelays[len(s.UploadDelays)-MaxUploadDelays:]
	}
	if len(s.Sessions) > MaxSessions {
		s.Sessions = s.Sessions[len(s.Sessions)-MaxSessions:]
	}
}

func sortBindings(bs []Binding) {
	sort.SliceStable(bs, func(i, j int) bool {
		a, b := bs[i], bs[j]
		if a.TitleID != b.TitleID {
			return a.TitleID < b.TitleID
		}
		if a.Adapter != b.Adapter {
			return a.Adapter < b.Adapter
		}
		return a.ProfileID < b.ProfileID
	})
}

// Format is the format of the file this Daemon writes. An update that does not
// start gives its place back to the version before, which then reads a file
// written by a newer one: a field it does not know is left out, and it goes on.
// Raise Format with a field whose loss could cost a progress, such as a base or
// the playthrough a folder holds: an older Daemon then refuses the file.
const Format = 0

// Load reads the state of dir. A missing file is an empty state.
func Load(dir string) (*State, error) {
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		s := &State{}
		s.normalize()
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Join(dir, FileName), err)
	}
	if s.Format > Format {
		return nil, fmt.Errorf("parse %s: format %d is of a newer version", filepath.Join(dir, FileName), s.Format)
	}
	s.normalize()
	return &s, nil
}

// Save writes the state of dir atomically: temporary file in the same
// folder, fsync, then rename. The file is readable by its owner only: it
// holds the device token.
//
// Save never reorders the slices of s: callers may hold pointers into
// s.Bindings across a save (Ops.run does). The file holds sorted copies.
func Save(dir string, s *State) error {
	out := *s
	out.Bindings = slices.Clone(s.Bindings)
	out.KeptBases = slices.Clone(s.KeptBases)
	out.Format = Format
	out.normalize()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state folder: %w", err)
	}
	raw, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return WriteFileAtomic(filepath.Join(dir, FileName), raw)
}

// replace renames name to path. Windows refuses it while another program reads
// path, an antivirus for instance, which takes a moment: it is tried again.
func replace(name, path string) error {
	err := os.Rename(name, path)
	for try := 0; err != nil && runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission) && try < 20; try++ {
		time.Sleep(25 * time.Millisecond)
		err = os.Rename(name, path)
	}
	return err
}

// WriteFileAtomic writes data to path through a temporary sibling and a
// rename. os.CreateTemp creates the file with mode 0600.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := replace(name, path); err != nil {
		return err
	}
	ok = true
	syncDir(filepath.Dir(path))
	return nil
}

// syncDir flushes the entry of a renamed file to the disk (story 6.2): a
// console whose power is cut right after the rename then finds the new
// file, not the old one nor none. It is best effort: Windows cannot sync a
// folder, and some file systems of a handheld card refuse it; the file
// itself was synced before the rename, so a failure is ignored.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// DefaultDir returns the default state folder: %LOCALAPPDATA%\SyncSave on
// Windows, ~/Library/Application Support/SyncSave on macOS,
// $XDG_STATE_HOME/syncsave or ~/.local/state/syncsave elsewhere.
func DefaultDir(goos string, getenv func(string) string) (string, error) {
	if goos == "windows" {
		local := getenv("LOCALAPPDATA")
		if local == "" {
			return "", errors.New("LOCALAPPDATA is not set: pass --state-dir")
		}
		return filepath.Join(local, "SyncSave"), nil
	}
	if goos == "darwin" {
		if home := getenv("HOME"); home != "" {
			return filepath.Join(home, "Library", "Application Support", "SyncSave"), nil
		}
		return "", errors.New("HOME is not set: pass --state-dir")
	}
	// XDG paths are POSIX paths: judge them by goos, not by the host, so
	// that a Windows host computing a Linux default agrees with Linux.
	if xdg := getenv("XDG_STATE_HOME"); strings.HasPrefix(filepath.ToSlash(xdg), "/") {
		return filepath.Join(xdg, "syncsave"), nil
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state", "syncsave"), nil
	}
	return "", errors.New("HOME is not set: pass --state-dir")
}

// Dir picks the state folder: the flag, then SYNCSAVE_STATE_DIR, then the
// default. The result is absolute.
func Dir(flag, goos string, getenv func(string) string) (string, error) {
	dir := flag
	if dir == "" {
		dir = getenv(EnvStateDir)
	}
	if dir == "" {
		d, err := DefaultDir(goos, getenv)
		if err != nil {
			return "", err
		}
		dir = d
	}
	return filepath.Abs(dir)
}
