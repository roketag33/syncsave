package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// ExportResult lists the Saves an export wrote (E07-REQ-39).
type ExportResult struct {
	// Out is the folder of the export, absolute.
	Out   string         `json:"out"`
	Saves []ExportedSave `json:"saves"`
}

// ExportedSave is a Save of the Player whose Head an export wrote.
type ExportedSave struct {
	Key       protocol.SaveKey `json:"key"`
	VersionID string           `json:"version_id"`
	// Folder holds the files of the Head:
	// <out>/<system>/<format_family>/<title_id>[--<slot>].
	Folder string `json:"folder"`
}

// Export writes the Head of every Save of the Player into out, a folder
// that is absent or empty (E07-REQ-39): each Head is downloaded, verified
// against its id and extracted into <out>/<system>/<format_family>/
// <title_id>, with --<slot> when the key has a slot. It needs the Device
// to be linked, and nothing of the licence: the player always gets his
// saves back (INV-15). It writes nothing into the emulator folders nor the
// state folder.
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
	list, err := c.Saves(ctx)
	if err != nil {
		return ExportResult{}, serviceError(err, "list the Saves")
	}
	saves := slices.Clone(list.Saves)
	slices.SortFunc(saves, func(a, b protocol.SaveInfo) int {
		return cmp.Or(cmp.Compare(a.Key.System, b.Key.System), cmp.Compare(a.Key.FormatFamily, b.Key.FormatFamily),
			cmp.Compare(a.Key.TitleID, b.Key.TitleID), cmp.Compare(a.Key.Slot, b.Key.Slot))
	})
	if err := os.MkdirAll(out, 0o755); err != nil {
		return ExportResult{}, opErr(CodeInvalidPath, "the export folder cannot be created")
	}
	res := ExportResult{Out: out, Saves: []ExportedSave{}}
	for _, sv := range saves {
		if sv.Head == nil {
			continue
		}
		folder, err := exportFolder(out, sv.Key)
		if err != nil {
			return res, opErr(CodeServiceError, "the Service gave a Save key that cannot name a folder: %v", err)
		}
		if err := o.exportHead(ctx, c, st, *sv.Head, folder); err != nil {
			if oe := (*OpError)(nil); errors.As(err, &oe) {
				oe.Message = "save " + sv.Key.TitleID + ": " + oe.Message
				// The folder is no longer empty: a new export needs another
				// one (export_target_not_empty otherwise).
				if n := len(res.Saves); n > 0 {
					oe.Message += fmt.Sprintf("; %d save(s) were already written to the export folder: to export again, choose an empty or new folder", n)
				}
			}
			return res, err
		}
		res.Saves = append(res.Saves, ExportedSave{Key: sv.Key, VersionID: *sv.Head, Folder: folder})
	}
	return res, nil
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
		return opErr(CodeServiceError, "the archive of the Head %s is missing from the storage of the player", shortVersion(id))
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
