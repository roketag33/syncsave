// Package protocol holds the JSON types shared by the Daemon and the Service
// on the /v1 API (AD-23), and the error envelope of both the /v1 API and the
// local API of the Daemon: RFC 9457 problem details with a stable code.
//
// Dates are RFC 3339 in UTC and set by the Service only (INV-6, INV-16).
// Durations are whole milliseconds measured on a monotonic clock (AD-16).
package protocol

import (
	"fmt"
	"regexp"
	"time"
)

// MediaTypeProblem is the media type of error responses (RFC 9457).
const MediaTypeProblem = "application/problem+json"

// HeaderClient carries the client name and version on every request:
// "syncsave/<version> (<goos>/<goarch>)".
const HeaderClient = "SyncSave-Client"

// Stable error codes of the /v1 API.
const (
	CodeInvalidDeviceToken = "invalid_device_token"
	CodeNotFound           = "not_found"
	CodeMethodNotAllowed   = "method_not_allowed"
	CodeInvalidRequest     = "invalid_request"
	CodeInvalidVersionID   = "invalid_version_id"
	CodeVersionMismatch    = "version_mismatch"
	CodeNonPortablePath    = "non_portable_path"
	CodeForbiddenFile      = "forbidden_file"
	CodeEmptyVersion       = "empty_version"
	CodeVersionTooLarge    = "version_too_large"
	CodeRequestTooLarge    = "request_too_large"
	CodeBlobMissing        = "blob_missing"
	CodeHeadChanged        = "head_changed"
	CodeSyncDisabled       = "sync_disabled"
	CodeTooManyUploads     = "too_many_uploads"
	CodeInternalError      = "internal_error"
	// CodeConflictNotFound: no Conflict of this id for the Player.
	CodeConflictNotFound = "conflict_not_found"
	// CodeConflictClosed: the Conflict was already resolved.
	CodeConflictClosed = "conflict_closed"
	// CodeInvalidChoice: the chosen Version is not one of the Conflict.
	CodeInvalidChoice = "invalid_choice"
	// CodeCatalogNotFound: no signed catalogue of Adapters was published.
	CodeCatalogNotFound = "catalog_not_found"
	// CodeCatalogNotNewer: the catalogue is not newer than the one already
	// published, or in use on the Daemon (E03-REQ-12).
	CodeCatalogNotNewer = "catalog_not_newer"
	// CodeReleaseNotFound: no manifest of the client binaries is published,
	// or the manifest names no file of that name (story 4.1).
	CodeReleaseNotFound = "release_not_found"
)

// Problem is an RFC 9457 problem detail. Code is stable and never
// translated (AD-22). Head, SaveID, ConflictID and ConflictVersions are
// extensions of the 409 head_changed answer.
type Problem struct {
	Type       string  `json:"type"`
	Title      string  `json:"title"`
	Status     int     `json:"status"`
	Code       string  `json:"code"`
	Detail     string  `json:"detail,omitempty"`
	Head       *string `json:"head,omitempty"`
	SaveID     string  `json:"save_id,omitempty"`
	ConflictID string  `json:"conflict_id,omitempty"`
	// ConflictVersions names the two Versions the Conflict of ConflictID
	// opposes: its Head side, then its incoming side. A committed Version
	// that is not one of them was kept in the history without joining the
	// Conflict (a commit attached to a Conflict whose incoming side moved).
	ConflictVersions []string `json:"conflict_versions,omitempty"`
}

// SaveKey is the canonical key of a Save (AD-08): system, game id, format
// family and slot.
type SaveKey struct {
	System       string `json:"system"`
	TitleID      string `json:"title_id"`
	FormatFamily string `json:"format_family"`
	Slot         string `json:"slot"`
}

var (
	systemPattern  = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	titlePattern   = regexp.MustCompile(`^[0-9A-Za-z._-]{1,64}$`)
	familyPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	slotPattern    = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	versionPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Validate checks the format of each part of the key.
func (k SaveKey) Validate() error {
	switch {
	case !systemPattern.MatchString(k.System):
		return fmt.Errorf("invalid system %q", k.System)
	case !titlePattern.MatchString(k.TitleID):
		return fmt.Errorf("invalid title_id %q", k.TitleID)
	case !familyPattern.MatchString(k.FormatFamily) || len(k.FormatFamily) > 64:
		return fmt.Errorf("invalid format_family %q", k.FormatFamily)
	case !slotPattern.MatchString(k.Slot):
		return fmt.Errorf("invalid slot %q", k.Slot)
	}
	return nil
}

// ValidVersionID reports whether id is "sha256:" followed by 64 lower-case
// hex digits.
func ValidVersionID(id string) bool { return versionPattern.MatchString(id) }

// DeviceInfo answers GET /v1/device.
type DeviceInfo struct {
	DeviceID string `json:"device_id"`
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
}

// BlobInfo answers PUT /v1/blobs/{version_id}.
type BlobInfo struct {
	VersionID       string `json:"version_id"`
	CompressedBytes int64  `json:"compressed_bytes"`
	SizeBytes       int64  `json:"size_bytes"`
	FileCount       int    `json:"file_count"`
}

// CommitRequest is the body of POST /v1/commits: make VersionID the Head of
// the Save if the Head is still BaseVersionID (AD-06). A nil base means the
// Daemon has never synchronised this Save. A nil duration means unknown.
// ConflictID attaches the commit to an open Conflict of the Save (INV-18):
// when the incoming Version of that Conflict is BaseVersionID, VersionID
// takes its place and the Head does not move.
type CommitRequest struct {
	Key               SaveKey `json:"key"`
	VersionID         string  `json:"version_id"`
	BaseVersionID     *string `json:"base_version_id"`
	SessionDurationMS *int64  `json:"session_duration_ms"`
	ConflictID        *string `json:"conflict_id,omitempty"`
	// Blob declares an archive written to the storage of the Player
	// (E08-REQ-17); nil for an archive sent to the Service.
	Blob *CommitBlob `json:"blob,omitempty"`
}

// CommitResponse answers a successful commit.
type CommitResponse struct {
	SaveID string `json:"save_id"`
	Head   string `json:"head"`
	// HeadInfo tells when and by which Device Head was made; absent from a
	// Service older than it.
	HeadInfo *HeadInfo `json:"head_info,omitempty"`
}

// HeadInfo is the origin of the Head of a Save, for the player to recognise
// it: the Device whose commit first recorded that Version in the Save, and
// when the Service received it, by the clock of the Service (INV-16).
type HeadInfo struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	ReceivedAt time.Time `json:"received_at"`
}

// VersionInfo describes a Version as the Service received it. ReceivedAt is
// the Service clock; it alone orders Versions (INV-16). DeviceName is the
// name of the Device that sent it, for the player to recognise it.
type VersionInfo struct {
	VersionID         string    `json:"version_id"`
	ParentVersionID   *string   `json:"parent_version_id"`
	DeviceID          string    `json:"device_id"`
	DeviceName        string    `json:"device_name"`
	SessionDurationMS *int64    `json:"session_duration_ms"`
	ReceivedAt        time.Time `json:"received_at"`
	SizeBytes         int64     `json:"size_bytes"`
	// BlobLocation tells where the archive is kept: BlobLocationService or
	// BlobLocationPlayer (E08-REQ-18).
	BlobLocation string `json:"blob_location,omitempty"`
}

// ConflictInfo is an open Conflict: the Versions it opposes, ordered by
// reception at the Service.
type ConflictInfo struct {
	ConflictID    string        `json:"conflict_id"`
	BaseVersionID *string       `json:"base_version_id"`
	OpenedAt      time.Time     `json:"opened_at"`
	Versions      []VersionInfo `json:"versions"`
}

// SaveInfo is a Save of the Player.
type SaveInfo struct {
	SaveID string  `json:"save_id"`
	Key    SaveKey `json:"key"`
	Head   *string `json:"head"`
	// HeadInfo is the origin of Head; absent without a Head and from a
	// Service older than it.
	HeadInfo      *HeadInfo      `json:"head_info,omitempty"`
	OpenConflicts []ConflictInfo `json:"open_conflicts"`
}

// SavesResponse answers GET /v1/saves.
type SavesResponse struct {
	Saves []SaveInfo `json:"saves"`
}

// ChangesResponse answers GET /v1/changes?since=<cursor> (AD-17): the Saves
// of the Player that changed after the cursor (Head written, Conflict
// opened, moved on or resolved), with their open Conflicts. Cursor is the
// position to ask from next time, a decimal integer. Full is true when
// Saves lists every Save of the Player: since was 0, or beyond the cursor
// of the Service (a Service restored from a copy).
type ChangesResponse struct {
	Cursor string     `json:"cursor"`
	Full   bool       `json:"full"`
	Saves  []SaveInfo `json:"saves"`
}

// ResolveRequest is the body of POST /v1/conflicts/{conflict_id}/resolution:
// the player chose VersionID, one of the two Versions of the Conflict
// (INV-5). BaseVersionID is the Head the Daemon saw; the Service refuses
// with 409 head_changed when the Head moved since.
type ResolveRequest struct {
	VersionID     string  `json:"version_id"`
	BaseVersionID *string `json:"base_version_id"`
}

// ResolveResponse answers a resolution: the Conflict is closed, both of its
// Versions stay in the history (INV-4, INV-8), and Head is the chosen one.
type ResolveResponse struct {
	SaveID     string `json:"save_id"`
	ConflictID string `json:"conflict_id"`
	Head       string `json:"head"`
}

// HistoryVersion is a Version kept in the history of a Save; Head and
// InOpenConflict say why it may not be pruned.
type HistoryVersion struct {
	VersionInfo
	Head           bool `json:"head"`
	InOpenConflict bool `json:"in_open_conflict"`
}

// HistoryResponse answers GET /v1/saves/{save_id}/versions: every Version
// the Service keeps for the Save (AD-04), newest reception first, then by
// version id.
type HistoryResponse struct {
	SaveID   string           `json:"save_id"`
	Key      SaveKey          `json:"key"`
	Head     *string          `json:"head"`
	Versions []HistoryVersion `json:"versions"`
}
