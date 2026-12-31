package detect

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// Files of the settings of melonDS: the current one, then the one of the
// versions before 1.0, which melonDS still reads when the first is absent.
// Both may be in the folder portablePath of the folder of the executable.
const (
	melonConfig       = "melonDS.toml"
	melonLegacyConfig = "melonDS.ini"
	melonPortable     = "portable"
	// melonArchiveSep separates the archive and its entry in a recent ROM.
	melonArchiveSep = "|"
	// zstdExtension follows the extension of a compressed ROM
	// (game.nds.zst): melonDS drops it, its content is not read here.
	zstdExtension = ".zst"
)

// otherCartridges are the ROMs of other systems whose emulators also keep a
// .sav file; melonDS itself does for the GBA cartridge of its second slot.
var otherCartridges = []string{".gba", ".gb", ".gbc", ".nes", ".sfc", ".smc", ".n64", ".z64", ".v64"}

// melonSettings is what detection reads of the settings of melonDS.
type melonSettings struct {
	// savePath is the folder of the saves, "" when each save is beside its
	// ROM.
	savePath string
	// romFolder is the last folder a ROM was opened from; recent are the
	// last ROMs, "archive|entry" for a ROM in an archive.
	romFolder string
	recent    []string
}

// melonGame is a ROM found for a save name: the folder of the ROM, or of its
// archive, and the name melonDS gives the save, without its extension.
type melonGame struct {
	dir, base string
}

// melonScan is what one scan of a root of melonDS knows.
type melonScan struct {
	a   *adapters.Adapter
	env Env
	// index maps a base name to the files of the folders of ROMs.
	index map[string][]string
	// games maps each save name to its candidate ROMs; order keeps the
	// order they were found in.
	games map[melonGame][]romRef
	order []melonGame
	// real caches the folder behind each path, to see that two paths are
	// one folder.
	real map[string]string
	// taken holds the saves already found, by the folder behind their path.
	taken map[string]bool
	// root, when set, bounds the saves taken beside their ROMs: the ROMs of
	// another folder only give their hash.
	root   string
	denied int
	emu    Emulator
}

// scanMelonDS finds the save files of melonDS. Its settings (melonDS.toml,
// else melonDS.ini, in the root or in its folder "portable") tell where they
// are:
//
//   - a folder chosen in the settings: every .sav file of it;
//   - no folder: the .sav file beside each ROM, in the folder of the last ROM
//     opened and in those of the recent ROMs. A .sav file with no DS ROM of
//     its name beside it is left out: it may be of another emulator, and the
//     folder holds ROMs, of which nothing is ever sent (INV-2).
//
// A root linked by hand that holds no settings is taken as the folder of the
// saves or of the ROMs itself: that is all an authorised folder of Android
// gives (story 10.4). Every .sav file of it is taken, and, in its folders,
// those that a DS ROM of the same name identifies, beside them or in the
// folders of ROMs of the player (Env.ContentRoots). The Game of a save is the hash of its ROM; else the
// hash the Daemon recorded for it; else a reference read from its name, and
// the save stays held until the player confirms it (E03-REQ-32).
func scanMelonDS(a *adapters.Adapter, fr foundRoot, env Env) (Emulator, error) {
	s := &melonScan{
		a: a, env: env, index: map[string][]string{}, games: map[melonGame][]romRef{},
		real: map[string]string{}, taken: map[string]bool{},
		emu: Emulator{Adapter: a, Root: fr.root, Method: fr.method, Profiles: []string{adapters.DeviceProfile}},
	}
	defer func() { warnDenied(env.Logger, a, s.denied) }()
	if scope.Denied(fr.end) {
		s.denied++
		return s.emu, nil
	}
	set, found, err := readMelonSettings(env.FS, fr.root)
	switch {
	case err != nil:
		env.Logger.Warn("the settings of the emulator cannot be read: its saves are not looked for", "adapter", a.ID)
		return s.emu, nil
	case !found && fr.method == MethodManual:
		s.root = fr.root
		s.addROMFolder(fr.root)
		for _, dir := range fr.content {
			s.addROMFolder(dir)
		}
		if err := s.scanFolder(fr.root); err != nil {
			return Emulator{}, err
		}
		s.scanBesideROMs()
		s.scanSubfolders()
		// The saves are beside the ROMs, unless the player showed the folder of
		// the saves, then the ones of the ROMs.
		if len(fr.content) > 0 {
			s.addVacant(fr.root)
		} else if !s.savesApart() {
			s.addVacant("")
		}
	case !found:
		return s.emu, nil
	default:
		s.addSettings(set)
		if set.savePath == "" {
			s.scanBesideROMs()
			s.addVacant("")
			break
		}
		dir := hostFolder(env.FS, set.savePath)
		if dir == "" {
			env.Logger.Warn("the folder of the saves in the settings of the emulator is not a folder of this device", "adapter", a.ID)
			break
		}
		if err := s.scanFolder(dir); err != nil {
			return Emulator{}, err
		}
		s.addVacant(dir)
	}
	sortFileSaves(s.emu.Saves)
	return s.emu, nil
}

// readMelonSettings reads the settings of melonDS under root; found is false
// when there are none.
func readMelonSettings(fsys savefs.FS, root string) (set melonSettings, found bool, err error) {
	for _, dir := range []string{filepath.Join(root, melonPortable), root} {
		for _, name := range []string{melonConfig, melonLegacyConfig} {
			raw, err := readBounded(fsys, filepath.Join(dir, name), maxConfigBytes)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return melonSettings{}, true, err
			}
			if name == melonConfig {
				set, err = parseMelonTOML(raw)
			} else {
				set = parseMelonINI(raw)
			}
			return set, true, err
		}
	}
	return melonSettings{}, false, nil
}

// parseMelonTOML reads melonDS.toml: SaveFilePath is a setting of the first
// instance of the emulator, the only one whose saves end in .sav.
func parseMelonTOML(raw []byte) (melonSettings, error) {
	var f struct {
		LastROMFolder string
		RecentROM     []string
		Instance0     struct{ SaveFilePath string }
	}
	if _, err := toml.Decode(string(raw), &f); err != nil {
		return melonSettings{}, err
	}
	return melonSettings{savePath: f.Instance0.SaveFilePath, romFolder: f.LastROMFolder, recent: f.RecentROM}, nil
}

// parseMelonINI reads the key=value lines of melonDS.ini.
func parseMelonINI(raw []byte) melonSettings {
	var set melonSettings
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimRight(sc.Text(), "\r"), "=")
		switch {
		case !ok || v == "":
		case k == "SaveFilePath":
			set.savePath = v
		case k == "LastROMFolder":
			set.romFolder = v
		case strings.HasPrefix(k, "RecentROM_"):
			set.recent = append(set.recent, v)
		}
	}
	return set
}

// hostFolder returns the folder a setting names, "" when it is not an
// absolute path of this host or not a folder: melonDS reads a relative one
// from its working folder, which the Daemon does not know.
func hostFolder(fsys savefs.FS, p string) string {
	if p == "" || !filepath.IsAbs(p) {
		return ""
	}
	if p = filepath.Clean(p); !isDir(fsys, p) {
		return ""
	}
	return p
}

// addSettings notes the ROMs the settings lead to.
func (s *melonScan) addSettings(set melonSettings) {
	var folders []string
	add := func(dir string) {
		if dir = hostFolder(s.env.FS, dir); dir != "" && !slices.Contains(folders, dir) {
			folders = append(folders, dir)
		}
	}
	add(set.romFolder)
	for _, r := range set.recent {
		file, entry, archived := strings.Cut(r, melonArchiveSep)
		if !filepath.IsAbs(file) {
			continue
		}
		file = filepath.Clean(file)
		dir := filepath.Dir(file)
		add(dir)
		if !isRegular(s.env.FS, file) {
			continue
		}
		switch {
		case archived && romhash.IsZip(file):
			s.addGame(dir, baseOf(lastSegment(entry)), romRef{file: file, entry: entry, archive: true})
		case archived:
			s.addGame(dir, baseOf(lastSegment(entry)), romRef{file: file, sealed: true})
		case strings.EqualFold(filepath.Ext(file), zstdExtension):
			s.addGame(dir, baseOf(baseOf(filepath.Base(file))), romRef{file: file, sealed: true})
		default:
			s.addGame(dir, baseOf(filepath.Base(file)), romRef{file: file})
		}
	}
	for _, dir := range folders {
		s.addROMFolder(dir)
	}
}

// addROMFolder notes the DS ROMs of a folder, within the bounds of
// indexContent. An archive counts when it holds one DS ROM: its save has the
// name of the archive on Android, and usually on a PC.
func (s *melonScan) addROMFolder(dir string) {
	index := indexContent(s.env.FS, dir)
	bases := make([]string, 0, len(index))
	for base := range index {
		bases = append(bases, base)
	}
	slices.Sort(bases)
	for _, base := range bases {
		for _, p := range index[base] {
			if !slices.Contains(s.index[base], p) {
				s.index[base] = append(s.index[base], p)
			}
			ext := strings.ToLower(filepath.Ext(p))
			switch {
			case slices.Contains(s.a.ROMExtensions, ext):
				s.addGame(filepath.Dir(p), base, romRef{file: p})
			case ext == zstdExtension && slices.Contains(s.a.ROMExtensions, strings.ToLower(filepath.Ext(base))):
				s.addGame(filepath.Dir(p), baseOf(base), romRef{file: p, sealed: true})
			case romhash.IsZip(p):
				s.addGame(filepath.Dir(p), base, romRef{file: p, archive: true})
			}
		}
	}
}

func (s *melonScan) addGame(dir, base string, rom romRef) {
	g := melonGame{dir: dir, base: base}
	roms, known := s.games[g]
	if !known {
		s.order = append(s.order, g)
	}
	if !slices.Contains(roms, rom) {
		s.games[g] = append(roms, rom)
	}
}

// scanFolder takes every save file directly in dir, a folder of saves. Its
// ROM is the one beside it, else the ones of its name in the folders of
// ROMs. A save whose only ROMs are of another system is left out.
func (s *melonScan) scanFolder(dir string) error {
	names, err := regularFiles(s.env.FS, dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if ok, _ := path.Match(s.a.SavePatterns[0], name); !ok {
			continue
		}
		base := baseOf(name)
		roms := s.games[melonGame{dir: dir, base: base}]
		if len(roms) == 0 {
			for _, g := range s.order {
				if g.base == base {
					roms = append(roms, s.games[g]...)
				}
			}
		}
		hash, isDS := hashROMs(roms, s.a, s.env)
		if !isDS && slices.ContainsFunc(s.index[base], func(p string) bool {
			return slices.Contains(otherCartridges, strings.ToLower(filepath.Ext(p)))
		}) {
			continue
		}
		s.addSave(dir, name, hash)
	}
	s.addFileDir(dir)
	return nil
}

// scanBesideROMs takes the save file beside each DS ROM.
func (s *melonScan) scanBesideROMs() {
	for _, g := range s.order {
		if s.root != "" && !within(g.dir, s.root) {
			continue
		}
		name := g.base + adapters.MelonDSSaveExtension
		p := filepath.Join(g.dir, name)
		// Also without a save: the one an interrupted write moved aside is
		// put back from there.
		s.addFileDir(g.dir)
		if !slices.Contains(s.index[g.base], p) {
			// The save of a ROM in an archive may be known by the settings only.
			if info, err := s.env.FS.Lstat(p); err != nil || !info.Mode().IsRegular() {
				continue
			}
		}
		hash, isDS := hashROMs(s.games[g], s.a, s.env)
		if isDS {
			s.addSave(g.dir, name, hash)
		}
	}
}

// scanSubfolders takes the save files of the folders under the root that a
// DS ROM of the folders of ROMs identifies: the player chose the folder above
// the one of the saves.
func (s *melonScan) scanSubfolders() {
	bases := make([]string, 0, len(s.index))
	for base := range s.index {
		bases = append(bases, base)
	}
	slices.Sort(bases)
	for _, base := range bases {
		var roms []romRef
		for _, g := range s.order {
			if g.base == base {
				roms = append(roms, s.games[g]...)
			}
		}
		if len(roms) == 0 {
			continue
		}
		for _, p := range s.index[base] {
			dir, name := filepath.Dir(p), filepath.Base(p)
			if ok, _ := path.Match(s.a.SavePatterns[0], name); !ok || !within(p, s.root) || s.isTaken(dir, name) {
				continue
			}
			if hash, isDS := hashROMs(roms, s.a, s.env); isDS {
				s.addSave(dir, name, hash)
				s.addFileDir(dir)
			}
		}
	}
}

// savesApart reports whether a save found is not beside its ROM: nothing then
// tells in which folder the emulator will look for a new one.
func (s *melonScan) savesApart() bool {
	return slices.ContainsFunc(s.emu.Saves, func(v Save) bool {
		_, beside := s.games[melonGame{dir: v.Dir, base: baseOf(v.File)}]
		return !beside
	})
}

// addVacant adds the place of the save of each game the account has a save of
// (Env.Wanted) and this device has none of: in dir, or beside the ROM when dir
// is "". Only a ROM that is a file of its own counts: the name melonDS gives to
// the save of a ROM in an archive depends on how it is opened. A game with two
// ROMs takes the first.
func (s *melonScan) addVacant(dir string) {
	wanted := maps.Clone(s.env.Wanted[s.a.ID])
	for _, v := range s.emu.Saves {
		delete(wanted, v.TitleID)
	}
	for _, g := range s.order {
		if len(wanted) == 0 {
			return
		}
		roms := s.games[g]
		if slices.ContainsFunc(roms, func(r romRef) bool { return r.archive || r.sealed }) {
			continue
		}
		at := dir
		if at == "" {
			at = g.dir
			if s.root != "" && !within(at, s.root) {
				continue
			}
		}
		name := g.base + adapters.MelonDSSaveExtension
		if _, err := s.env.FS.Lstat(filepath.Join(at, name)); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		hash, isDS := hashROMs(roms, s.a, s.env)
		if !isDS || !wanted[hash] {
			continue
		}
		before := len(s.emu.Saves)
		s.addSave(at, name, hash)
		if len(s.emu.Saves) > before {
			s.emu.Saves[before].Vacant = true
			s.addFileDir(at)
			delete(wanted, hash)
		}
	}
}

func (s *melonScan) isTaken(dir, name string) bool {
	return s.taken[filepath.Join(s.realDir(dir), name)]
}

// addSave adds the save dir/name once, even when two paths lead to its
// folder (a link, or the letter case of a drive).
func (s *melonScan) addSave(dir, name, hash string) {
	key := filepath.Join(s.realDir(dir), name)
	if s.taken[key] || strings.HasPrefix(name, ".") {
		return
	}
	s.taken[key] = true
	if scope.Denied(path.Join(filepath.ToSlash(filepath.Base(dir)), name)) {
		s.denied++
		return
	}
	if hash == "" && s.env.Pinned != nil {
		if id, h, ok := s.env.Pinned(filepath.Join(dir, name)); ok && id == s.a.ID {
			hash = h
		}
	}
	ref := refOf(baseOf(name))
	title := hash
	if title == "" {
		title = ref
	}
	s.emu.Saves = append(s.emu.Saves, Save{
		ProfileID: adapters.DeviceProfile, TitleID: title, Dir: dir, File: name,
		ROMHash: hash, Ref: ref, Key: deviceKey(s.a, title),
	})
}

// addFileDir notes a folder of saves, where the Daemon undoes what an
// interrupted write left.
func (s *melonScan) addFileDir(dir string) {
	if !slices.Contains(s.emu.FileDirs, dir) {
		s.emu.FileDirs = append(s.emu.FileDirs, dir)
	}
}

func (s *melonScan) realDir(dir string) string {
	if r, ok := s.real[dir]; ok {
		return r
	}
	r, err := s.env.FS.EvalSymlinks(dir)
	if err != nil {
		r = dir
	}
	s.real[dir] = r
	return r
}
