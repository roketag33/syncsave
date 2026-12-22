package detect

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/imkvdb"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Failures of the imkvdb index of a Ryujinx fork (Emulator.IndexFailure);
// the Daemon reports them as the causes of the same names (E03-REQ-25).
const (
	// IndexUnreadable: the index cannot be read, is truncated or too large.
	IndexUnreadable = "save_index_unreadable"
	// IndexUnknownFormat: the index is not of the known format, or names one
	// game of one profile twice.
	IndexUnknownFormat = "save_index_unknown_format"
)

// scanIndex finds the save folders of a ryujinx_imkvdb Adapter under root
// (E03-REQ-20): it reads the imkvdb index, never lists nor opens it for
// writing (E03-REQ-21), keeps its primary account saves whose profile and
// TitleID the patterns of the Adapter accept, and gives each one the folder
// of its SaveDataId in the layout, when that folder exists. An absent index
// means no save yet; an index that cannot be used gives no profile, no Save
// and no Parent, and its failure (E03-REQ-25). No folder is created
// (AD-08).
func scanIndex(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) Emulator {
	emu := Emulator{Adapter: a, Root: root, Method: method}
	denied := 0
	defer func() {
		if denied > 0 {
			log.Warn("folders skipped: they reach the deny list of the Core", "adapter", a.ID, "folders", denied)
		}
	}()
	if scope.Denied(rootEnd) {
		denied++
		return emu
	}
	data, err := readIndex(fsys, filepath.Join(root, filepath.FromSlash(imkvdb.IndexPath)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return emu
	case err != nil:
		emu.IndexFailure = IndexUnreadable
		return emu
	}
	entries, err := imkvdb.Parse(data)
	switch {
	case errors.Is(err, imkvdb.ErrUnknownFormat):
		emu.IndexFailure = IndexUnknownFormat
		return emu
	case err != nil:
		emu.IndexFailure = IndexUnreadable
		return emu
	}
	type game struct{ profile, title string }
	seen := map[game]bool{}
	profiles := map[string]bool{}
	var saves []Save
	var parents []Parent
	for _, e := range entries {
		if !e.AccountSave() {
			continue
		}
		profile, title := imkvdb.Profile(e.UserHigh, e.UserLow), imkvdb.Title(e.ProgramID)
		if !a.MatchProfile(profile) || isZeroProfile(profile) || !a.MatchTitle(title) {
			continue
		}
		g := game{profile, title}
		if seen[g] {
			// Two save folders for one game of one profile: the index is not
			// one this Daemon understands.
			emu.IndexFailure = IndexUnknownFormat
			return emu
		}
		seen[g] = true
		profiles[profile] = true
		rel := strings.ReplaceAll(a.SaveLayout, adapters.SaveDataSegment, imkvdb.SaveDataDir(e.SaveDataID))
		if scope.Denied(path.Join(rootEnd, rel)) {
			denied++
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if parent := filepath.Dir(dir); isDir(fsys, parent) {
			// The folder that holds the save folder: package fsx leaves there
			// what a write interrupted by a crash left, the save folder then
			// possibly absent.
			parents = append(parents, Parent{ProfileID: profile, TitleID: title, Name: filepath.Base(dir), Dir: parent})
		}
		if !isDir(fsys, dir) {
			continue
		}
		saves = append(saves, Save{
			ProfileID: profile,
			TitleID:   title,
			Dir:       dir,
			Key: protocol.SaveKey{
				System:       a.System,
				TitleID:      title,
				FormatFamily: a.FormatFamily,
				Slot:         a.Slot,
			},
		})
	}
	for p := range profiles {
		emu.Profiles = append(emu.Profiles, p)
	}
	sort.Strings(emu.Profiles)
	sortSaves(saves)
	emu.Saves, emu.Parents = saves, parents
	return emu
}

// readIndex reads the index at p, read only, up to imkvdb.MaxIndexBytes:
// a larger file is an error.
func readIndex(fsys savefs.FS, p string) ([]byte, error) {
	info, err := fsys.Stat(p)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("the save index is not a file")
	}
	if info.Size() > imkvdb.MaxIndexBytes {
		return nil, errors.New("the save index is too large")
	}
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, imkvdb.MaxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > imkvdb.MaxIndexBytes {
		return nil, errors.New("the save index is too large")
	}
	return data, nil
}
