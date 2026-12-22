package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// ExportResult lists the Saves an export wrote (E07-REQ-39), and those it
// could not (E08-REQ-35).
type ExportResult struct {
	// Out is the folder of the export, absolute.
	Out   string         `json:"out"`
	Saves []ExportedSave `json:"saves"`
	// Offline is true when the Service could not be reached: the export
	// wrote the last Heads this Device knows, read from the storage of the
	// Player; the account may hold newer ones (E08-REQ-34).
	Offline bool `json:"offline"`
	// Missing lists the Heads that could not be read; never nil. An export
	// with a missing Head is partial (INV-9).
	Missing []ExportMissing `json:"missing"`
}

// ExportedSave is a Save of the Player whose Head an export wrote.
type ExportedSave struct {
	Key       protocol.SaveKey `json:"key"`
	VersionID string           `json:"version_id"`
	// Folder holds the files of the Head:
	// <out>/<system>/<format_family>/<title_id>[--<slot>].
	Folder string `json:"folder"`
}

// ExportMissing is a Save whose Head an export could not read: Code is the
// stable code of the failure (storage_blob_missing, storage_unavailable,
// storage_auth_failed, service_unreachable…), Message explains it without
// a path, an address nor a credential.
type ExportMissing struct {
	Key       protocol.SaveKey `json:"key"`
	VersionID string           `json:"version_id"`
	Code      string           `json:"code"`
	Message   string           `json:"message"`
}

// exportHeadOf is a Head an export writes.
type exportHeadOf struct {
	key protocol.SaveKey
	id  string
}

// Export writes the Head of every Save of the Player into out, a folder
// that is absent or empty (E07-REQ-39): each Head is downloaded, verified
// against its id and extracted into <out>/<system>/<format_family>/
// <title_id>, with --<slot> when the key has a slot. A Head whose archive
// is kept in the storage of the Player is read there (E08-REQ-33). A Head
// that cannot be read is listed in Missing and the export goes on with the
// others (E08-REQ-35); a local write error or the end of ctx stops it.
//
// When the Service does not answer (serviceDown: out of reach, or a 5xx
// answer, or the 404 of an intermediary) and this Device keeps the credential
// of the storage of the Player, the export writes the last Head this
// Device knows of every Save (the one of SaveState, then the one the
// changes feed gave), read from that storage without any call to the
// Service, and reports Offline (E08-REQ-34, INV-15); only the Service ever
// chose those Heads, never a date of this Device (INV-16). Without that
// credential, the export is refused as before (service_unreachable) and
// creates nothing.
//
// It needs the Device to be linked, and nothing of the licence: the player
// always gets his saves back (INV-15). It writes nothing into the emulator
// folders nor the state folder.
func (o *Ops) Export(ctx context.Context, out string) (ExportResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ExportResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return ExportResult{}, err
	}
	if out == "" || !filepath.IsAbs(out) {
		return ExportResult{}, opErr(CodeInvalidPath, "the export folder must be an absolute path")
	}
	// The messages never hold a path (the local API passes them on).
	out = filepath.Clean(out)
	// Stat first: on Windows, reading a file as a folder reports "not
	// found", which would let the export go on and fail later.
	switch info, err := os.Stat(out); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return ExportResult{}, opErr(CodeInvalidPath, "the export folder cannot be read")
	case !info.IsDir():
		return ExportResult{}, opErr(CodeExportTargetNotEmpty, "the export target is a file: choose an empty or new folder")
	default:
		entries, err := os.ReadDir(out)
		if err != nil {
			return ExportResult{}, opErr(CodeInvalidPath, "the export folder cannot be read")
		}
		if len(entries) > 0 {
			return ExportResult{}, opErr(CodeExportTargetNotEmpty, "the export folder is not empty: choose an empty or new folder")
		}
	}
	offline := false
	var heads []exportHeadOf
	list, err := c.Saves(ctx)
	if err != nil {
		e := serviceError(err, "list the Saves")
		if !serviceDown(err) || st.Storage == nil || ctx.Err() != nil {
			return ExportResult{}, e
		}
		offline = true
		heads = knownHeads(st)
	} else {
		for _, sv := range list.Saves {
			if sv.Head != nil {
				heads = append(heads, exportHeadOf{key: sv.Key, id: *sv.Head})
			}
		}
	}
	slices.SortFunc(heads, func(a, b exportHeadOf) int {
		return cmp.Or(cmp.Compare(a.key.System, b.key.System), cmp.Compare(a.key.FormatFamily, b.key.FormatFamily),
			cmp.Compare(a.key.TitleID, b.key.TitleID), cmp.Compare(a.key.Slot, b.key.Slot))
	})
	if err := os.MkdirAll(out, 0o755); err != nil {
		return ExportResult{}, opErr(CodeInvalidPath, "the export folder cannot be created")
	}
	res := ExportResult{Out: out, Saves: []ExportedSave{}, Offline: offline, Missing: []ExportMissing{}}
	if offline {
		o.cfg.Logger.Info("the Service cannot be reached: exporting the last known Heads from the storage of the player", "saves", len(heads))
	}
	for _, h := range heads {
		folder, err := exportFolder(out, h.key)
		if err != nil {
			return res, opErr(CodeServiceError, "the Service gave a Save key that cannot name a folder: %v", err)
		}
		if offline {
			err = o.exportOfflineHead(ctx, st, h.id, folder)
		} else {
			err = o.exportHead(ctx, c, st, h.id, folder)
		}
		if err == nil {
			res.Saves = append(res.Saves, ExportedSave{Key: h.key, VersionID: h.id, Folder: folder})
			continue
		}
		oe := (*OpError)(nil)
		if errors.As(err, &oe) && oe.Code != CodeInvalidPath && ctx.Err() == nil {
			// This Head cannot be read: the others are still exported
			// (E08-REQ-35).
			res.Missing = append(res.Missing, ExportMissing{Key: h.key, VersionID: h.id, Code: oe.Code, Message: oe.Message})
			o.cfg.Logger.Warn("a Head could not be exported", "version_id", h.id, "code", oe.Code)
			continue
		}
		if oe != nil {
			oe.Message = "save " + h.key.TitleID + ": " + oe.Message
			// The folder is no longer empty: a new export needs another
			// one (export_target_not_empty otherwise).
			if n := len(res.Saves); n > 0 {
				oe.Message += fmt.Sprintf("; %d save(s) were already written to the export folder: to export again, choose an empty or new folder", n)
			}
		}
		return res, err
	}
	return res, nil
}

// serviceDown reports whether the error of a call to the Service tells that
// the Service does not answer, so that an export falls back on the storage
// of the Player (E08-REQ-34): out of reach, or an answer 5xx (an
// intermediary such as Traefik answers 502 or 504 for a Service that
// stopped, and a Service whose database is down answers 500), or a 404
// whose body is not a problem of the Service (Traefik answers it once the
// container of the Service is gone). Any other answer comes from the
// Service itself and keeps its error (follow-up review of story 8.3).
// [HYPOTHÈSE : an answer 5xx counts as a Service that does not answer.]
func serviceDown(err error) bool {
	var pe *service.ProblemError
	if !errors.As(err, &pe) {
		return true
	}
	return pe.Status >= 500 ||
		(pe.Status == http.StatusNotFound && strings.HasPrefix(pe.Problem.Code, "http_"))
}

// knownHeads are the last Heads this Device knows of the Saves of the
// account: the Head of each Save it follows (SaveState.ServiceHead), then
// those the changes feed gave for the others (KnownHeads). All come from
// the Service (INV-16).
func knownHeads(st *state.State) []exportHeadOf {
	var heads []exportHeadOf
	seen := map[protocol.SaveKey]bool{}
	for _, sv := range st.Saves {
		if sv.ServiceHead != nil && !seen[sv.Key] {
			seen[sv.Key] = true
			heads = append(heads, exportHeadOf{key: sv.Key, id: *sv.ServiceHead})
		}
	}
	for _, h := range st.KnownHeads {
		if !seen[h.Key] {
			seen[h.Key] = true
			heads = append(heads, exportHeadOf{key: h.Key, id: h.VersionID})
		}
	}
	return heads
}

// exportFolder is the folder of the Head of key under out. The key comes
// from the Service: it must be valid and name a folder inside out.
func exportFolder(out string, key protocol.SaveKey) (string, error) {
	if err := key.Validate(); err != nil {
		return "", err
	}
	name := key.TitleID
	if key.Slot != "" {
		name += "--" + key.Slot
	}
	rel := filepath.Join(key.System, key.FormatFamily, name)
	if name == "." || name == ".." || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%s/%s/%s is not a folder name", key.System, key.FormatFamily, name)
	}
	return filepath.Join(out, rel), nil
}

// exportHead downloads the archive of the Version id and extracts it into
// folder, verified against its id (version.Extract leaves nothing on an
// error). An archive kept in the storage of the Player (409
// blob_in_player_storage) is read there, as a download does (follow-up
// review of story 8.1); st may then take the credential of the Service in
// memory, but the export saves nothing into the state folder. One download
// is bounded by FetchTimeout.
func (o *Ops) exportHead(ctx context.Context, c *service.Client, st *state.State, id, folder string) error {
	ctx, cancel := context.WithTimeout(ctx, o.cfg.FetchTimeout)
	defer cancel()
	body, err := c.GetBlob(ctx, id, maxVersionBytes)
	if service.IsCode(err, protocol.CodeBlobInPlayerStorage) {
		body, err = o.playerBlob(ctx, c, st, id)
		if err != nil {
			return playerBlobError(err, id)
		}
	}
	if err != nil {
		return serviceError(err, "send the archive of a Head")
	}
	return extractHead(body, id, folder)
}

// exportOfflineHead reads the archive of the Version id in the storage of
// the Player with the credential of st, without the Service, and extracts
// it into folder (E08-REQ-34). A credential the storage refused earlier is
// not tried again: the Head is missing with storage_auth_failed, without a
// request. One read is bounded by FetchTimeout.
func (o *Ops) exportOfflineHead(ctx context.Context, st *state.State, id, folder string) error {
	ctx, cancel := context.WithTimeout(ctx, o.cfg.FetchTimeout)
	defer cancel()
	if st.Storage.Error == CauseStorageAuthFailed {
		if protocol.OAuthStorageKind(st.Storage.Kind) {
			return accessExpiredError(st.PlayerID, id)
		}
		return playerBlobError(errStorageBlocked, id)
	}
	key, err := version.BlobKey(st.PlayerID, id)
	if err != nil {
		return opErr(CodeServiceError, "the Head %s cannot name an archive of this account", shortVersion(id))
	}
	rc, err := o.readPlayerBlob(ctx, nil, st.Storage, key)
	if errors.Is(err, errAccessExpired) {
		return accessExpiredError(st.PlayerID, id)
	}
	if errors.Is(err, blob.ErrNotFound) {
		return opErr(CodeStorageBlobMissing, "the archive of the Head %s is missing from the storage of the player; it may be kept at the Service, which cannot be reached now", shortVersion(id))
	}
	if err != nil {
		return playerBlobError(err, id)
	}
	return extractHead(&cappedBody{rc: rc, left: maxArchiveBytes}, id, folder)
}

// extractHead extracts the archive body of the Version id into folder,
// verified against its id, and closes body.
func extractHead(body io.ReadCloser, id, folder string) error {
	defer body.Close()
	if err := os.MkdirAll(filepath.Dir(folder), 0o755); err != nil {
		return opErr(CodeInvalidPath, "a folder of the export cannot be created")
	}
	var pathErr *fs.PathError
	switch _, err := version.Extract(body, id, maxVersionBytes, folder); {
	case err == nil:
		return nil
	case errors.Is(err, version.ErrNotPortable):
		return opErr(CodeServiceError, "a file name of the Head %s cannot be written on this system; nothing of it was kept", shortVersion(id))
	case errors.As(err, &pathErr):
		return opErr(CodeInvalidPath, "the Head %s could not be written into the export folder (a local error, such as a full disk); nothing of it was kept", shortVersion(id))
	default:
		return opErr(CodeServiceError, "the archive of the Head %s received from the Service or the storage is not valid; nothing of it was kept", shortVersion(id))
	}
}

// playerBlobError tells why the archive of Version id could not be read in
// the storage of the Player; the text never holds the address, the user
// name nor the password.
func playerBlobError(err error, id string) error {
	switch {
	case errors.Is(err, errStorageCredential):
		return opErr(CodeServiceUnreachable, "the archive of the Head %s is in the storage of the player, whose credential the Service could not give now; try again when it is reachable", shortVersion(id))
	case errors.Is(err, errStorageBlocked):
		return opErr(CodeStorageAuthFailed, "the archive of the Head %s is in the storage of the player, which refused its credential: run syncsave storage reconnect", shortVersion(id))
	case errors.Is(err, blob.ErrNotFound):
		return opErr(CodeStorageBlobMissing, "the archive of the Head %s is missing from the storage of the player", shortVersion(id))
	}
	if oe := storageError(err).(*OpError); oe.Code != CodeStorageTestFailed {
		oe.Message = "the archive of the Head " + shortVersion(id) + " is in the storage of the player: " + oe.Message
		return oe
	}
	return opErr(CodeStorageUnavailable, "the archive of the Head %s could not be read in the storage of the player; try again", shortVersion(id))
}

// shortVersion shortens a Version id for a message: its first 12 hex
// digits.
func shortVersion(id string) string {
	if n := len("sha256:") + 12; len(id) > n {
		return id[:n]
	}
	return id
}
