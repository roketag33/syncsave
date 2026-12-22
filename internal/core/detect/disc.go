package detect

import (
	"errors"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// gciName is the name Dolphin gives a GCI file: the maker code, the game
// code, then a free name (01-GALE-pokemon.gci); the extension is read
// without letter case.
var gciName = regexp.MustCompile(`^([0-9A-Za-z]{2})-([0-9A-Za-z]{4})-.+\.(?i:gci)$`)

// gciCards are the folders of the memory cards of Dolphin in a region
// folder, when a card is a folder of GCI files.
var gciCards = []string{"Card A", "Card B"}

// gciTitle returns the game id of a GCI file name, the game code then the
// maker code in upper case (01-GALE-x.gci gives GALE01); false when the name
// is not one Dolphin gives.
func gciTitle(name string) (string, bool) {
	m := gciName.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	return strings.ToUpper(m[2] + m[1]), true
}

// deviceKey returns the key of a Save of an Adapter of story 3.6.
func deviceKey(a *adapters.Adapter, title string) protocol.SaveKey {
	return protocol.SaveKey{System: a.System, TitleID: title, FormatFamily: a.FormatFamily, Slot: a.Slot}
}

// warnDenied logs, with the Adapter and never a path, how many folders or
// files were skipped because they reach the deny list.
func warnDenied(log *slog.Logger, a *adapters.Adapter, denied int) {
	if denied > 0 {
		log.Warn("folders or files skipped: they reach the deny list of the Core", "adapter", a.ID, "entries", denied)
	}
}

// scanTitleFolder finds the save folders of a title_folder Adapter: one
// folder per id under a fixed path (PPSSPP, Wii, a PCSX2 card in a folder).
// The walk is the one of the save folders of Eden, without a profile
// folder; every Save and Parent takes the profile adapters.DeviceProfile. A
// folder whose id is not a valid id of the protocol is left out. No folder
// is created (AD-08).
func scanTitleFolder(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu, err := scanEmulator(fsys, a, a.SaveLayout, sameProfile, root, rootEnd, method, log)
	if err != nil {
		return Emulator{}, err
	}
	saves := emu.Saves[:0]
	for _, s := range emu.Saves {
		if s.Key.Validate() != nil {
			continue
		}
		s.ProfileID = adapters.DeviceProfile
		saves = append(saves, s)
	}
	emu.Saves = saves
	if len(emu.Saves) == 0 {
		emu.Saves = nil
	}
	for i := range emu.Parents {
		emu.Parents[i].ProfileID = adapters.DeviceProfile
	}
	emu.Profiles = []string{adapters.DeviceProfile}
	return emu, nil
}

// scanCardFiles finds the memory card files of a memory_card_file Adapter:
// the regular, not hidden files of the folder of its layout (followed when
// it is a link) that match its save pattern, its title pattern and the
// pattern of a game id of the protocol, off the deny list. Each one is a
// Save of one file, named after its file as it is: a card holds the saves of
// several Games, it is written whole (AD-10). No file is created.
func scanCardFiles(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu := Emulator{Adapter: a, Root: root, Method: method, Profiles: []string{adapters.DeviceProfile}}
	denied := 0
	defer func() { warnDenied(log, a, denied) }()
	rel := a.SaveLayout
	if scope.Denied(path.Join(rootEnd, rel)) {
		denied++
		return emu, nil
	}
	dir := filepath.Join(root, filepath.FromSlash(rel))
	if !isDir(fsys, dir) {
		return emu, nil
	}
	names, err := regularFiles(fsys, dir)
	if err != nil {
		return Emulator{}, err
	}
	emu.FileDirs = []string{dir}
	for _, name := range names {
		if ok, _ := path.Match(a.SavePatterns[0], name); !ok || !a.MatchTitle(name) {
			continue
		}
		title := a.CanonicalTitle(name)
		key := deviceKey(a, title)
		if key.Validate() != nil {
			continue
		}
		if scope.Denied(path.Join(rootEnd, rel, name)) {
			denied++
			continue
		}
		emu.Saves = append(emu.Saves, Save{ProfileID: adapters.DeviceProfile, TitleID: title, Dir: dir, File: name, Key: key})
	}
	sortFileSaves(emu.Saves)
	return emu, nil
}

// scanGCI finds the GCI files of a dolphin_gci Adapter: under the folder of
// its layout, each region folder (not hidden, off the deny list), then its
// Card A and Card B folders when they exist (links followed); each regular,
// not hidden GCI file whose name Dolphin gives is a Save of one file of the
// Game of its game and maker codes. Two files of one Game are both kept:
// the Daemon holds them. Every card folder read is in FileDirs. No folder
// is created.
func scanGCI(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu := Emulator{Adapter: a, Root: root, Method: method, Profiles: []string{adapters.DeviceProfile}}
	denied := 0
	defer func() { warnDenied(log, a, denied) }()
	rel := a.SaveLayout
	if scope.Denied(path.Join(rootEnd, rel)) {
		denied++
		return emu, nil
	}
	dir := filepath.Join(root, filepath.FromSlash(rel))
	if !isDir(fsys, dir) {
		return emu, nil
	}
	regions, err := folders(fsys, dir)
	if err != nil {
		return Emulator{}, err
	}
	for _, region := range regions {
		if scope.Denied(path.Join(rootEnd, rel, region)) {
			denied++
			continue
		}
		for _, card := range gciCards {
			cardDir := filepath.Join(dir, region, card)
			if !isDir(fsys, cardDir) {
				continue
			}
			cardRel := path.Join(rootEnd, rel, region, card)
			if scope.Denied(cardRel) {
				denied++
				continue
			}
			names, err := regularFiles(fsys, cardDir)
			if err != nil {
				return Emulator{}, err
			}
			emu.FileDirs = append(emu.FileDirs, cardDir)
			for _, name := range names {
				title, ok := gciTitle(name)
				if !ok || !a.MatchTitle(title) {
					// A GCI name Dolphin does not give is not read.
					continue
				}
				key := deviceKey(a, title)
				if key.Validate() != nil {
					continue
				}
				if scope.Denied(path.Join(cardRel, name)) {
					denied++
					continue
				}
				emu.Saves = append(emu.Saves, Save{ProfileID: adapters.DeviceProfile, TitleID: title, Dir: cardDir, File: name, Key: key})
			}
		}
	}
	sortFileSaves(emu.Saves)
	return emu, nil
}

// regularFiles lists the regular, not hidden files of dir, sorted; a link
// is not one. A missing folder holds none.
func regularFiles(fsys savefs.FS, dir string) ([]string, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if name := e.Name(); e.Type().IsRegular() && !strings.HasPrefix(name, ".") {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// folders lists the not hidden sub-folders of dir, a link to a folder
// included, sorted. A missing folder holds none.
func folders(fsys savefs.FS, dir string) ([]string, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() || (e.Type()&fs.ModeSymlink != 0 && isDir(fsys, filepath.Join(dir, name))) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// sortFileSaves sorts saves of one file by game, then folder, then file.
func sortFileSaves(saves []Save) {
	sort.SliceStable(saves, func(i, j int) bool {
		x, y := saves[i], saves[j]
		if x.TitleID != y.TitleID {
			return x.TitleID < y.TitleID
		}
		if x.Dir != y.Dir {
			return x.Dir < y.Dir
		}
		return x.File < y.File
	})
}
