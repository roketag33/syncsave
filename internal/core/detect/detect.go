// Package detect finds the emulators of the catalogue on a device and the
// save folders they hold (E02-REQ-01, E02-REQ-02, E02-REQ-05, INV-14).
//
// Detection only reads: it calls os.Stat and os.ReadDir, and opens the
// imkvdb index of a Ryujinx fork read only (ryujinx.go, E03-REQ-21); it
// never creates a folder (AD-08: the Daemon enumerates profile folders, it
// never builds them).
//
// It never lists a folder that reaches the deny list of the Core (INV-2):
// the end of the root that the catalogue names, joined to the real path of
// a folder under it, profile and game ids included, must not be refused by
// scope.Denied. adapters.Parse already refuses a catalogue whose templates
// reach it; this second net judges the real names that the patterns
// accepted, and the roots linked by hand.
package detect

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Method tells how an emulator was found (OKR-6, E02-REQ-22).
type Method string

// Detection methods.
const (
	// MethodAuto: found at a default location of the catalogue.
	MethodAuto Method = "auto"
	// MethodManual: found at a root the player linked by hand.
	MethodManual Method = "manual"
)

// Env is what detection reads from the device. Tests inject it.
type Env struct {
	// FS holds the roots and everything under them; nil means the file
	// system. On Android each authorised folder is one (story 10.1): its root
	// is then given in ManualRoots.
	FS savefs.FS
	// OS is a GOOS value: it selects the root templates.
	OS string
	// Firmware is the id of the firmware of the device (Firmware), "" for
	// none: its roots are tried before those of OS (story 6.1).
	Firmware string
	// Getenv expands the {VAR} of root templates.
	Getenv func(string) string
	// ManualRoots maps an adapter id to a root folder linked by hand. A
	// manual root takes precedence over the default locations.
	ManualRoots map[string]string
	// Programs maps an adapter id to the folder of its executable, once the
	// device saw it run: a portable emulator keeps its data there
	// (adapters.Adapter.Portable).
	Programs map[string]string
	// Kept tells whether the device already follows the save of a game in an
	// emulator: one no longer made keeps it then. Nil: it follows none.
	Kept func(adapter, title string) bool
	// ContentRoots maps an adapter id to the folders of its ROMs, when they
	// are not where its saves are: read for the hash of a ROM only, never for
	// a save (story 10.4).
	ContentRoots map[string][]string
	// FileID names the file behind a path when several paths may lead to it
	// (two authorised folders of Android, one inside the other): a save file
	// is then taken once, by the first Adapter that finds it. nil: no such
	// check.
	FileID func(path string) (string, error)
	// Failed receives the Adapter whose folders cannot be read, which is then
	// left out as an emulator that is not found, and the others go on; nil:
	// the detection fails.
	Failed func(adapter string, err error)
	// Logger receives a warning, with the Adapter and never a path, when
	// folders are skipped because they reach the deny list; nil discards it.
	Logger *slog.Logger
	// HashROM returns the hash of a ROM by a rule of package romhash (story
	// 3.5); nil means romhash.FileOn. The Daemon passes a cache.
	HashROM func(rule, path string) (string, error)
	// Pinned returns what the Daemon recorded of a RetroArch save file, by
	// its path as detection found it (filepath.Join(Save.Dir, Save.File)):
	// the Adapter that held it and the hash of its ROM ("" when unknown).
	// A file whose core is no longer known keeps that Adapter, and a file
	// whose ROM is no longer found or read keeps that hash (follow-up review
	// of story 3.5); nil records nothing.
	Pinned func(path string) (adapter, romHash string, ok bool)
	// Wanted holds, by Adapter id, the title ids of the Saves of the account
	// this device may receive: one of them that has no save here is returned
	// with the place its save will take (Save.Vacant), when that place is
	// certain. nil looks for none.
	Wanted map[string]map[string]bool
	// Names keeps the names read in the files of the emulators from one
	// detection to the next; nil reads them each time.
	Names *NameCache
	// refused is the refusal of the system to open the settings of the Adapter
	// being scanned (readSettings).
	refused *error
}

// Result lists the emulators found, in catalogue order.
type Result struct {
	Emulators []Emulator
}

// Emulator is an emulator found on the device.
type Emulator struct {
	Adapter *adapters.Adapter
	// Root is the root folder, with OS separators.
	Root   string
	Method Method
	// Profiles are the profile folders found, sorted. The all-zero profile
	// (device space) is not one of them.
	Profiles []string
	// Saves are the save folders of every profile, sorted by profile then
	// game.
	Saves []Save
	// Parents are the folders that hold the save folders of every profile,
	// found or not: package fsx leaves there the siblings of a write that a
	// crash interrupted, next to a save folder that may then be absent.
	Parents []Parent
	// SavesDir is, for RetroArch, the folder of its save files (the saves
	// folder of its root, or savefile_directory of retroarch.cfg), as found;
	// "" for any other emulator.
	SavesDir string
	// FileDirs are, for a memory_card_file or dolphin_gci Adapter (story
	// 3.6) or a melonds_sav one (story 3.7), the folders of its save files that detection read, as found
	// (under a link): the Daemon undoes there what an interrupted write of a
	// Save of one file left. Empty for any other emulator.
	FileDirs []string
	// IndexFailure is, for a Ryujinx fork whose imkvdb index cannot be used,
	// why (IndexUnreadable or IndexUnknownFormat): the emulator then has no
	// profile, no Save and no Parent (E03-REQ-25). "" otherwise, an absent
	// index included.
	IndexFailure string
	// LeftOut is, for an emulator no longer made (adapters.Adapter.Retired), the
	// number of its saves that are not in Saves: another emulator of this device
	// has these games, and nothing shows that the player still uses this one.
	LeftOut int
	// Unplaced are, for Eden and its forks, the games that the account has a
	// save of (Env.Wanted) and the emulator shows, sorted, while the place of
	// their save is not certain: the emulator creates it at the first launch.
	Unplaced []string
}

// Parent is a folder of an emulator that holds save folders.
type Parent struct {
	ProfileID string
	// TitleID is the game of the only save folder of Dir, when the game id
	// is not the last segment of the layout; Name is then the name of that
	// save folder. Both are "" when the game id is the last segment: Dir
	// holds one save folder per game, named after it.
	TitleID string
	Name    string
	// Dir is the folder, with OS separators.
	Dir string
}

// Save is a save folder found under a profile, or a save file of one file
// (RetroArch, story 3.5).
type Save struct {
	ProfileID string
	// TitleID is the canonical game id (upper case for Switch; for RetroArch
	// the ROM hash, or the reference read from the name of the save when its
	// ROM is not found).
	TitleID string
	// Dir is the save folder, with OS separators; for a save of one file, the
	// folder that holds it, as found (under a link).
	Dir string
	// File is the name of the save file in Dir for a save of one file; ""
	// for a save folder (Switch).
	File string
	// ROMHash is the hash of the ROM of a save of one file (package romhash);
	// "" when its ROM is not found or cannot be read.
	ROMHash string
	// Ref is, for a save of one file, the reference read from its name
	// (the TitleID it would have without a ROM); "" for a save folder.
	Ref string
	// Compressed: RetroArch compressed the file of a Save that another
	// emulator reads too (story 3.7). That emulator would take the compressed
	// bytes for a save: the Daemon holds it.
	Compressed bool
	Key        protocol.SaveKey
	// Vacant: the save was never on this device, which has its place: Dir for a
	// save folder, else Dir and File, the name the emulator will give (for a
	// GCI file, a stand-in: GCIFile gives the name). It does not exist yet, nor
	// does perhaps the folder of a file.
	Vacant bool
	// Name is the name this device keeps of the game (names.go); "" when it
	// keeps none. It never identifies the game.
	Name string
	// ROM is, for a save of one file, the file of its ROM, or of the archive
	// that holds it when ROMArchived: the one the emulator opens to read this
	// save. "" when it is not found, or when several files may be it. Nothing
	// of it leaves the device.
	ROM         string
	ROMArchived bool
	// Core is, for a Save of RetroArch on a computer, the file of the only core
	// installed that writes it, when the one it writes for ROM is this file;
	// "" when that is not certain.
	Core string
}

// SavesOf returns the saves of one profile.
func (e Emulator) SavesOf(profile string) []Save {
	var out []Save
	for _, s := range e.Saves {
		if s.ProfileID == profile {
			out = append(out, s)
		}
	}
	return out
}

// Detect finds the emulators of the catalogue. An emulator absent from the
// device is not listed and is not an error.
func Detect(c *adapters.Catalog, env Env) (Result, error) {
	if env.Getenv == nil {
		env.Getenv = func(string) string { return "" }
	}
	if env.Logger == nil {
		env.Logger = slog.New(slog.DiscardHandler)
	}
	env.FS = savefs.Or(env.FS)
	if env.HashROM == nil {
		env.HashROM = func(rule, p string) (string, error) { return romhash.FileOn(env.FS, rule, p) }
	}
	if env.Names == nil {
		env.Names = &NameCache{}
	}
	env.refused = new(error)
	var res Result
	// The Adapters of RetroArch share their root: it is read once.
	roots := map[string]*retroRoot{}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		*env.refused = nil
		fr, ok := findRoot(a, env)
		if !ok {
			continue
		}
		var emu Emulator
		var err error
		switch a.TranslationStrategy {
		case adapters.StrategyRetroArchROM:
			emu, err = scanRetroArch(c, a, fr, env, roots)
		case adapters.StrategyRyujinxIMKVDB:
			emu = scanIndex(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		case adapters.StrategyTitleFolder:
			emu, err = scanTitleFolder(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		case adapters.StrategyMemoryCardFile:
			emu, err = scanCardFiles(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		case adapters.StrategyDolphinGCI:
			emu, err = scanGCI(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		case adapters.StrategyMelonDS:
			emu, err = scanMelonDS(a, fr, env)
		case adapters.StrategyROMSave:
			emu, err = scanROMFiles(a, fr, env)
		case adapters.StrategyPortFolder:
			emu, err = scanPortFolder(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		default:
			emu, err = scanLayouts(env.FS, a, fr.root, fr.end, fr.method, env.Logger)
		}
		if err == nil {
			switch a.TranslationStrategy {
			case adapters.StrategyEdenProfileUUID, adapters.StrategyTitleFolder, adapters.StrategyPortFolder:
				addVacantFolders(c, &emu, fr.end, env)
			case adapters.StrategyDolphinGCI:
				addVacantGCI(&emu, fr.end, env)
			}
		}
		if err == nil && env.Failed != nil {
			// Without its settings, its saves would be looked for elsewhere and
			// pass for deleted ones.
			err = *env.refused
		}
		if err != nil {
			if env.Failed != nil {
				env.Failed(a.ID, err)
				continue
			}
			return Result{}, fmt.Errorf("detect %s: %w", a.ID, err)
		}
		res.Emulators = append(res.Emulators, emu)
	}
	leaveRetired(c, res.Emulators, env)
	isolatePortSaves(env.FS, res.Emulators, env.Logger)
	dropSharedFiles(res.Emulators, env)
	nameSaves(res.Emulators, env)
	return res, nil
}

// leaveRetired leaves out, from the emulators no longer made, the saves of the
// games that another emulator of this device has: what most players left behind,
// which would ask for a choice per game. They stay as soon as anything shows
// that the emulator is in use: the player linked it by hand, the device saw it
// run, or it follows that save already.
func leaveRetired(c *adapters.Catalog, emus []Emulator, env Env) {
	for i := range emus {
		old := &emus[i]
		if !old.Adapter.Retired || old.Method == MethodManual || env.Programs[old.Adapter.ID] != "" {
			continue
		}
		all := len(old.Saves)
		old.Saves = slices.DeleteFunc(slices.Clone(old.Saves), func(s Save) bool {
			if env.Kept != nil && env.Kept(old.Adapter.ID, s.TitleID) {
				return false
			}
			return slices.ContainsFunc(emus, func(e Emulator) bool {
				return !e.Adapter.Retired && e.Adapter.System == old.Adapter.System &&
					c.SaveFamily(e.Adapter.FormatFamily) == c.SaveFamily(old.Adapter.FormatFamily) &&
					slices.ContainsFunc(e.Saves, func(x Save) bool { return !x.Vacant && x.TitleID == s.TitleID })
			})
		})
		old.LeftOut = all - len(old.Saves)
	}
}

// dropSharedFiles leaves each save file to the first Adapter that found it.
func dropSharedFiles(emus []Emulator, env Env) {
	if env.FileID == nil {
		return
	}
	taken := map[string]bool{}
	for i := range emus {
		emus[i].Saves = slices.DeleteFunc(emus[i].Saves, func(s Save) bool {
			id, err := env.FileID(filepath.Join(s.Dir, s.File))
			if err != nil || id == "" {
				return false
			}
			again := taken[id]
			taken[id] = true
			return again
		})
	}
}

// macLayouts are the save folders that an emulator names otherwise on macOS,
// by Adapter id: a second Adapter for the same program would pass for another
// emulator in the versions already installed, and the catalogue has no layout
// per system.
var macLayouts = map[string]string{
	"snes9x": "SRAMs", // macosx/mac-file.mm of Snes9x
}

// saveLayout is the save layout of a on the system goos.
func saveLayout(a *adapters.Adapter, goos string) string {
	if l, ok := macLayouts[a.ID]; ok && goos == "darwin" {
		return l
	}
	return a.SaveLayout
}

// foundRoot is the root of an Adapter on the device: the folder, its end
// ('/'-separated: the folders of the template after {VAR}, or the name of a
// root linked by hand; the folders above it are the player's, outside the
// catalogue), how it was found, the save layout under it and, for a root of
// a firmware, the folders of its ROMs.
type foundRoot struct {
	root, end string
	method    Method
	layout    string
	content   []string
}

// Firmware returns the id of the firmware of the device: the first firmware
// of the catalogue for env.OS one of whose markers exists; "" when none
// does (E06-REQ-07). It only calls os.Stat.
func Firmware(c *adapters.Catalog, env Env) string {
	if env.Getenv == nil {
		return ""
	}
	env.FS = savefs.Or(env.FS)
	for _, f := range c.Firmwares {
		if f.OS != env.OS {
			continue
		}
		for _, m := range f.Markers {
			expanded, ok := adapters.ExpandRoot(m, env.Getenv)
			if !ok {
				continue
			}
			if _, err := env.FS.Stat(filepath.Clean(filepath.FromSlash(expanded))); err == nil {
				return f.ID
			}
		}
	}
	return ""
}

// portableRoot returns the folder of the data that an emulator keeps beside its
// executable, in dir; false when none is there.
func portableRoot(fsys savefs.FS, a *adapters.Adapter, dir string) (string, bool) {
	for _, sub := range a.Portable {
		if root := filepath.Join(dir, filepath.FromSlash(sub)); holdsData(fsys, a, root) {
			return root, true
		}
	}
	return "", false
}

// holdsData reports whether root is a folder of data of the emulator: the first
// folder of its layout is there, or its settings.
func holdsData(fsys savefs.FS, a *adapters.Adapter, root string) bool {
	if first, _, _ := strings.Cut(a.SaveLayout, "/"); first != "." {
		return isDir(fsys, filepath.Join(root, first))
	}
	if a.TranslationStrategy == adapters.StrategyMelonDS {
		_, found, _ := readMelonSettings(fsys, root)
		return found
	}
	return slices.ContainsFunc(slices.Concat(a.SaveFolderSettings, a.ROMFolderSettings), func(s string) bool {
		file, _, _ := strings.Cut(s, ":")
		return isRegular(fsys, filepath.Join(root, filepath.FromSlash(file)))
	})
}

// RootIn returns the root of an emulator in a folder the player showed on a
// computer: its data, those it keeps beside its executable there, or the only
// ones under it; else the folder itself.
func RootIn(fsys savefs.FS, a *adapters.Adapter, dir string) string {
	fsys = savefs.Or(fsys)
	if holdsData(fsys, a, dir) {
		return dir
	}
	if root, ok := portableRoot(fsys, a, dir); ok {
		return root
	}
	if a.SaveLayout != "." && a.TranslationStrategy != adapters.StrategyROMSave {
		if root, err := Locate(fsys, a, dir); err == nil {
			return root
		}
	}
	return dir
}

// findRoot returns the root of an Adapter: a root linked by hand, else the one
// beside the executable the device saw run, else the
// first existing root of the firmware of the device (E06-REQ-08), else the
// first existing root of its OS.
func findRoot(a *adapters.Adapter, env Env) (foundRoot, bool) {
	if manual := env.ManualRoots[a.ID]; manual != "" {
		if barred(a, manual, env) {
			return foundRoot{}, false
		}
		if isDir(env.FS, manual) {
			root := filepath.Clean(manual)
			return foundRoot{root: root, end: filepath.ToSlash(filepath.Base(root)), method: MethodManual, layout: saveLayout(a, env.OS),
				content: env.ContentRoots[a.ID]}, true
		}
		// A manual root that no longer exists never hides the default
		// locations (INV-14).
	}
	if dir := env.Programs[a.ID]; dir != "" {
		if root, ok := portableRoot(env.FS, a, dir); ok {
			return foundRoot{root: root, end: filepath.ToSlash(filepath.Base(root)), method: MethodAuto, layout: saveLayout(a, env.OS), content: env.ContentRoots[a.ID]}, true
		}
	}
	for _, fr := range a.FirmwareRootsOf(env.Firmware) {
		expanded, ok := adapters.ExpandRoot(fr.Root, env.Getenv)
		if !ok {
			continue
		}
		root := filepath.Clean(filepath.FromSlash(expanded))
		if !isDir(env.FS, root) {
			continue
		}
		var content []string
		for _, tpl := range fr.Content {
			if d, ok := adapters.ExpandRoot(tpl, env.Getenv); ok {
				content = append(content, filepath.Clean(filepath.FromSlash(d)))
			}
		}
		_, end, _ := strings.Cut(fr.Root, "}/")
		return foundRoot{root: root, end: end, method: MethodAuto, layout: fr.SaveLayout, content: content}, true
	}
	templates := a.RootTemplates(env.OS)
	for i, tpl := range templates {
		expanded, ok := adapters.ExpandRoot(tpl, env.Getenv)
		if !ok {
			continue
		}
		root := filepath.Clean(filepath.FromSlash(expanded))
		if barred(a, root, env) {
			return foundRoot{}, false
		}
		if isDir(env.FS, root) {
			if slices.ContainsFunc(templates[i+1:], func(t string) bool { return strings.HasPrefix(t, tpl+"/") }) && !holdsData(env.FS, a, root) {
				// The data of this emulator moved into a folder of this one
				// (Vita3K on macOS): without data here, they are there.
				continue
			}
			_, end, _ := strings.Cut(tpl, "}/")
			return foundRoot{root: root, end: end, method: MethodAuto, layout: saveLayout(a, env.OS), content: env.ContentRoots[a.ID]}, true
		}
	}
	return foundRoot{}, false
}

// barred reports whether the system refuses to show root to this program, as
// macOS does until the player allows it, and tells Env.Failed: another root
// would pass for the one of the emulator, and its saves for deleted ones.
func barred(a *adapters.Adapter, root string, env Env) bool {
	if env.Failed == nil || !env.FS.Native() {
		return false
	}
	_, err := env.FS.Stat(root)
	if !errors.Is(err, fs.ErrPermission) {
		return false
	}
	env.Failed(a.ID, err)
	return true
}

func isDir(fsys savefs.FS, p string) bool {
	fi, err := fsys.Stat(p)
	return err == nil && fi.IsDir()
}

// scanLayouts walks the save layout of an Adapter under root, then its
// second layout (alt_save_layout) when it has one, and merges them
// (E03-REQ-27): the profiles of both, in the form of the main layout; for a
// game of a profile found in both, the save folder of the second layout, as
// Eden uses it; the parents of both. Each folder is read where it exists;
// none is created (AD-08).
func scanLayouts(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu, err := scanEmulator(fsys, a, a.SaveLayout, sameProfile, root, rootEnd, method, log)
	if err != nil || a.AltSaveLayout == "" {
		return emu, err
	}
	alt, err := scanEmulator(fsys, a, a.AltSaveLayout, rawProfile, root, rootEnd, method, log)
	if err != nil {
		return Emulator{}, err
	}
	return mergeLayouts(emu, alt), nil
}

// sameProfile is the form of a profile folder of the main layout: its name.
func sameProfile(name string) string { return name }

// rawProfile turns the profile folder of the second layout of Eden, the 16
// bytes of the UUID in memory order (uuid.RawString), into the form of the
// main layout, the same bytes in reverse order in upper case
// ({U1:016X}{U0:016X}). A name that is not 32 hex digits stays as it is.
// Assumption, to be confirmed by the user: deduced from the memory copy of a
// little-endian u128 (spike of story 3.2).
func rawProfile(name string) string {
	b, err := hex.DecodeString(name)
	if err != nil || len(b) != 16 {
		return name
	}
	slices.Reverse(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

// mergeLayouts merges what the second layout found into what the main
// layout found.
func mergeLayouts(main, alt Emulator) Emulator {
	out := main
	profiles := map[string]bool{}
	for _, p := range append(slices.Clone(main.Profiles), alt.Profiles...) {
		profiles[p] = true
	}
	out.Profiles = nil
	for p := range profiles {
		out.Profiles = append(out.Profiles, p)
	}
	sort.Strings(out.Profiles)
	type game struct{ profile, title string }
	second := map[game]bool{}
	for _, s := range alt.Saves {
		second[game{s.ProfileID, s.TitleID}] = true
	}
	out.Saves = nil
	for _, s := range main.Saves {
		if !second[game{s.ProfileID, s.TitleID}] {
			out.Saves = append(out.Saves, s)
		}
	}
	out.Saves = append(out.Saves, alt.Saves...)
	sortSaves(out.Saves)
	out.Parents = append(slices.Clone(main.Parents), alt.Parents...)
	return out
}

// sortSaves sorts saves by profile then game.
func sortSaves(saves []Save) {
	sort.SliceStable(saves, func(i, j int) bool {
		if saves[i].ProfileID != saves[j].ProfileID {
			return saves[i].ProfileID < saves[j].ProfileID
		}
		return saves[i].TitleID < saves[j].TitleID
	})
}

// scanEmulator walks one save layout of an Adapter under root; canon gives
// the profile of a profile folder name (sameProfile, or rawProfile for the
// second layout of Eden). A folder whose path, rootEnd joined to its real
// path under root, is on the deny list is skipped with everything under
// it: it is neither a profile, nor a save folder, nor a folder that holds
// save folders (INV-2). The skips are logged once, with the Adapter and
// their number, never a path.
func scanEmulator(fsys savefs.FS, a *adapters.Adapter, layout string, canon func(string) string, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu := Emulator{Adapter: a, Root: root, Method: method}
	segments := strings.Split(layout, "/")
	profiles := map[string]bool{}
	denied := 0
	refused := func(rel string) bool { return scope.Denied(path.Join(rootEnd, rel)) }
	reachable := func(rel string) bool {
		if refused(rel) {
			denied++
			return false
		}
		return true
	}
	defer func() {
		if denied > 0 {
			log.Warn("folders skipped: they reach the deny list of the Core", "adapter", a.ID, "folders", denied)
		}
	}()
	if !reachable("") {
		return emu, nil
	}
	// rel is the path of dir under root, '/'-separated.
	var walk func(dir, rel string, segs []string, profile, title string) error
	walk = func(dir, rel string, segs []string, profile, title string) error {
		if len(segs) == 0 {
			emu.Saves = append(emu.Saves, Save{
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
			return nil
		}
		seg, rest := segs[0], segs[1:]
		// Each folder reached was judged before the walk entered it.
		if len(rest) == 0 {
			p := Parent{ProfileID: profile, Dir: dir}
			keep := true
			if seg != adapters.TitleSegment {
				p.TitleID, p.Name = title, seg
				// Its only save folder is judged (and counted) below.
				keep = !refused(path.Join(rel, seg))
			}
			if keep {
				emu.Parents = append(emu.Parents, p)
			}
		}
		switch seg {
		case adapters.ProfileSegment, adapters.TitleSegment:
			names, err := subdirs(fsys, dir)
			if err != nil {
				return err
			}
			for _, name := range names {
				sub := path.Join(rel, name)
				if seg == adapters.ProfileSegment {
					if !a.MatchProfile(name) || isZeroProfile(name) || !reachable(sub) {
						continue
					}
					profiles[canon(name)] = true
					if err := walk(filepath.Join(dir, name), sub, rest, canon(name), title); err != nil {
						return err
					}
					continue
				}
				if !a.MatchTitle(name) || !reachable(sub) {
					continue
				}
				if err := walk(filepath.Join(dir, name), sub, rest, profile, a.CanonicalTitle(name)); err != nil {
					return err
				}
			}
			return nil
		default:
			next := filepath.Join(dir, seg)
			if !isDir(fsys, next) {
				return nil
			}
			sub := path.Join(rel, seg)
			if !reachable(sub) {
				return nil
			}
			return walk(next, sub, rest, profile, title)
		}
	}
	if err := walk(root, "", segments, "", ""); err != nil {
		return Emulator{}, err
	}
	for p := range profiles {
		emu.Profiles = append(emu.Profiles, p)
	}
	sort.Strings(emu.Profiles)
	sortSaves(emu.Saves)
	return emu, nil
}

// subdirs lists the real sub-folders of dir, sorted. Symbolic links are
// skipped. A missing folder has no sub-folder.
func subdirs(fsys savefs.FS, dir string) ([]string, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// isZeroProfile reports the all-zero UUID, the device save space.
// Assumption, to be confirmed by the user: "device" saves are out of the MVP.
func isZeroProfile(name string) bool {
	return strings.Trim(name, "0") == ""
}
