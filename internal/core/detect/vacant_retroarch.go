package detect

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// vacantBudget bounds the time one detection spends hashing the ROMs of games
// without a save. The hashes are cached: a detection cut short finds none, and
// the next one goes on from there.
var vacantBudget = 3 * time.Second

// vacantSaves returns the place of the save of each game the account has a
// save of (Env.Wanted) and RetroArch none on this device, when what RetroArch
// will do is known: the core that will run the game, the folder it saves in,
// and the name of the file, which is the one of the ROM. Any doubt gives
// nothing: a file RetroArch does not read would pass for a save received.
func (r *retroRoot) vacantSaves(c *adapters.Catalog, a *adapters.Adapter, saves []Save, env Env) []Save {
	wanted := map[string]bool{}
	for id := range env.Wanted[a.ID] {
		wanted[id] = !slices.ContainsFunc(saves, func(s Save) bool { return s.TitleID == id })
	}
	if len(wanted) == 0 || len(a.ROMExtensions) == 0 || len(a.CoreNames) == 0 {
		return nil
	}
	sorted, known := r.savePlace(c, a)
	if !known {
		return nil
	}
	// The first name of an Adapter is the one RetroArch gives to the core, and
	// to its folder.
	dir, rel := r.saves, r.savesRel
	if sorted {
		dir, rel = filepath.Join(dir, a.CoreNames[0]), path.Join(rel, a.CoreNames[0])
		if fi, err := env.FS.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			if !env.FS.Native() {
				return nil // no folder is created through a provider
			}
		} else if err != nil || !fi.IsDir() {
			return nil
		}
	}
	bases := map[string]bool{}
	for base := range r.entries {
		bases[base] = true
	}
	for base := range r.contentFiles() {
		bases[base] = true
	}
	ordered := make([]string, 0, len(bases))
	for base := range bases {
		ordered = append(ordered, base)
	}
	slices.Sort(ordered)
	start := time.Now()
	places := map[string][]string{} // hash of a ROM -> names of its save
	for _, base := range ordered {
		roms := r.vacantROMs(c, a, base, sorted, env)
		if len(roms) == 0 {
			continue
		}
		if time.Since(start) > vacantBudget {
			// A second copy of a game found may be among the rest.
			env.Logger.Info("the search of the games without a save goes on at the next detection", "adapter", a.ID)
			return nil
		}
		if hash, _ := hashROMs(roms, a, env); wanted[hash] {
			places[hash] = append(places[hash], base)
		}
	}
	var out []Save
	for hash, names := range places {
		if len(names) != 1 {
			env.Logger.Info("several copies of a game without a save: nothing tells which one will be played", "adapter", a.ID, "title_id", hash)
			continue
		}
		file := names[0] + strings.TrimPrefix(a.SavePatterns[0], "*")
		if !savedBy(a, file) || scope.Denied(path.Join(rel, file)) {
			continue
		}
		if _, err := env.FS.Lstat(filepath.Join(dir, file)); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		out = append(out, Save{
			ProfileID: adapters.RetroArchProfile, TitleID: hash, Dir: dir, File: file, ROMHash: hash, Ref: refOf(names[0]), Vacant: true,
			Key: protocol.SaveKey{System: a.System, TitleID: hash, FormatFamily: a.FormatFamily, Slot: a.Slot},
		})
	}
	return out
}

// savePlace reports whether RetroArch writes the saves of the core of a in a
// folder per core, or directly in the saves folder; known is false when its
// settings do not tell, or send them where detection reads no save (beside
// the ROMs, in a folder per content).
func (r *retroRoot) savePlace(c *adapters.Catalog, a *adapters.Adapter) (sorted, known bool) {
	if v, set := r.cfg[cfgSaves]; set && v != "default" && r.configDir(cfgSaves) == "" {
		return false, false
	}
	for _, key := range []string{cfgInContentDir, cfgSortByContent} {
		if v, set := r.cfg[key]; set && !strings.EqualFold(v, "false") {
			return false, false
		}
	}
	if r.overridden(a) {
		return false, false
	}
	if sorted, known := r.sortsByCore(); known {
		return sorted, true
	}
	// The settings are out of reach (Android) or do not say: the saves here
	// tell, when they are all of one kind.
	if len(r.flat) > 0 || len(r.folders) == 0 {
		return false, len(r.flat) > 0 && len(r.folders) == 0
	}
	for folder := range r.folders {
		if knownCore(c, folder) {
			return true, true
		}
	}
	return false, false
}

// overridden reports whether settings of the player for the core of a, one of
// its games or folders, may change where the saves go.
func (r *retroRoot) overridden(a *adapters.Adapter) bool {
	dir, ok := r.folderOf(cfgOverrides, "config")
	if !ok {
		return true
	}
	dir = filepath.Join(dir, a.CoreNames[0])
	files, err := regularFiles(r.fsys, dir)
	if err != nil {
		return true
	}
	for _, f := range files {
		if !strings.EqualFold(filepath.Ext(f), ".cfg") {
			continue
		}
		raw, err := readBounded(r.fsys, filepath.Join(dir, f), maxConfigBytes)
		if err != nil {
			return true
		}
		for _, key := range []string{cfgSaves, cfgSortSaves, cfgSortByContent, cfgInContentDir} {
			if strings.Contains(string(raw), key) {
				return true
			}
		}
	}
	return false
}

// folderOf returns the folder a key of retroarch.cfg names, else the one of
// this name under the root; false when the key names one that is not found.
func (r *retroRoot) folderOf(key, name string) (string, bool) {
	if v := r.cfg[key]; v != "" && v != "default" {
		d := r.configDir(key)
		return d, d != ""
	}
	return filepath.Join(r.root, name), true
}

// vacantROMs returns the ROMs of a base name whose save would be the one of a
// new game of a; none when a save has this name already, wherever it is, when
// another core may run them, or when the name of the save is not certain.
func (r *retroRoot) vacantROMs(c *adapters.Catalog, a *adapters.Adapter, base string, sorted bool, env Env) []romRef {
	roms := r.playlistROMs(base, a.ROMExtensions)
	for _, rr := range r.contentROMs(base, a.ROMExtensions) {
		if !slices.Contains(roms, rr) {
			roms = append(roms, rr)
		}
	}
	if len(roms) == 0 || r.savedAs(base) || !r.runBy(a, base, roms) || (!sorted && r.sharedName(c, a, base)) {
		return nil
	}
	out := roms[:0]
	for _, rr := range roms {
		if rr.sealed {
			return nil
		}
		if rr.archive {
			entry, err := romhash.ZipEntryOn(env.FS, rr.file, a.ROMExtensions, rr.entry)
			if errors.Is(err, romhash.ErrNoEntry) {
				continue // an archive of another system
			}
			// The save takes the name of the archive or of the ROM in it,
			// depending on how the game is started: both must be one.
			if err != nil || baseOf(lastSegment(entry)) != base || baseOf(filepath.Base(rr.file)) != base {
				return nil
			}
		}
		out = append(out, rr)
	}
	return out
}

// savedAs reports whether a save file of any core has this base name.
func (r *retroRoot) savedAs(base string) bool {
	same := func(name string) bool { return strings.EqualFold(baseOf(name), base) }
	if slices.ContainsFunc(r.flat, same) {
		return true
	}
	for _, files := range r.folders {
		if slices.ContainsFunc(files, same) {
			return true
		}
	}
	return false
}

// sharedName reports whether a content of another system has this base name:
// without a folder per core, both games would have one save file.
func (r *retroRoot) sharedName(c *adapters.Catalog, a *adapters.Adapter, base string) bool {
	names := slices.Clone(r.contentFiles()[base])
	for _, e := range r.entries[base] {
		names = append(names, e.name)
	}
	for i := range c.Adapters {
		o := &c.Adapters[i]
		if o.TranslationStrategy == adapters.StrategyRetroArchROM && o.System != a.System &&
			slices.ContainsFunc(names, func(n string) bool { return hasExt(n, o.ROMExtensions) }) {
			return true
		}
	}
	return false
}

// runBy reports whether the core of a will run the content of this base name:
// it is the only core its playlist entries name, or the one their playlists
// give by default, or, when none names one, the only core installed that opens
// each of its ROMs.
func (r *retroRoot) runBy(a *adapters.Adapter, base string, roms []romRef) bool {
	for _, core := range []func(playlistEntry) string{
		func(e playlistEntry) string { return e.core },
		func(e playlistEntry) string { return e.fallback },
	} {
		named := false
		for _, e := range r.entries[base] {
			if n := core(e); n != "" {
				if !a.HasCore(n) {
					return false
				}
				named = true
			}
		}
		if named {
			return true
		}
	}
	for _, rr := range roms {
		exts := a.ROMExtensions
		if !rr.archive {
			exts = []string{strings.ToLower(filepath.Ext(rr.file))}
		}
		for _, ext := range exts {
			if core := r.onlyCore(ext); core == "" || !a.HasCore(core) {
				return false
			}
		}
	}
	return true
}

// installedCore is a core of the cores folder and the extensions its
// information file lists, nil when that file is not found.
type installedCore struct {
	name string
	exts []string
}

// onlyCore returns the only installed core that opens files of an extension;
// "" when there are several or none, or when the extensions of one core are
// not known.
func (r *retroRoot) onlyCore(ext string) string {
	if !r.coresRead {
		r.coresRead = true
		r.cores = r.readCores()
	}
	only := ""
	for _, core := range r.cores {
		switch {
		case core.exts == nil:
			return ""
		case !slices.Contains(core.exts, strings.TrimPrefix(ext, ".")):
		case only != "":
			return ""
		default:
			only = core.name
		}
	}
	return only
}

func (r *retroRoot) readCores() []installedCore {
	dir, ok := r.folderOf(cfgCores, "cores")
	info, infoOK := r.folderOf(cfgCoreInfo, "info")
	if !ok || !infoOK {
		return nil
	}
	files, err := regularFiles(r.fsys, dir)
	if err != nil {
		return nil
	}
	var out []installedCore
	for _, f := range files {
		name, _, found := strings.Cut(f, "_libretro")
		if ext := strings.ToLower(filepath.Ext(f)); !found || (ext != ".dll" && ext != ".so" && ext != ".dylib") {
			continue
		}
		core := installedCore{name: name}
		if raw, err := readBounded(r.fsys, filepath.Join(info, name+"_libretro.info"), 1<<20); err == nil {
			for line := range strings.Lines(string(raw)) {
				k, v, _ := strings.Cut(line, "=")
				if strings.TrimSpace(k) == "supported_extensions" {
					core.exts = strings.Split(strings.ToLower(strings.Trim(strings.TrimSpace(v), `"`)), "|")
				}
			}
		}
		out = append(out, core)
	}
	return out
}
