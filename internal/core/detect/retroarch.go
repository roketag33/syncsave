package detect

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Bounds of the search of a ROM in the content folder of RetroArch: three
// levels of folders under it, 20000 entries read at most. Detection never
// walks the whole disk. A playlist larger than maxPlaylistBytes is skipped,
// and retroarch.cfg is read up to maxConfigBytes.
const (
	contentDepth      = 3
	contentMaxEntries = 20000
	maxPlaylistBytes  = 8 << 20
	maxConfigBytes    = 8 << 20
)

// detectCore is the core_path and core_name of a playlist entry whose core
// RetroArch chooses at launch: it names no core.
const detectCore = "DETECT"

// Keys of retroarch.cfg that detection reads.
const (
	cfgContent   = "rgui_browser_directory"
	cfgPlaylists = "playlist_directory"
	cfgSaves     = "savefile_directory"
	cfgSortSaves = "sort_savefiles_enable"
	// Read for the place of a save that does not exist yet
	// (vacant_retroarch.go).
	cfgSortByContent = "sort_savefiles_by_content_enable"
	cfgInContentDir  = "savefiles_in_content_dir"
	cfgCores         = "libretro_directory"
	cfgCoreInfo      = "libretro_info_path"
	cfgOverrides     = "rgui_config_directory"
)

// Assumption, from the ticket, to be confirmed by the user: a ROM is
// searched in the playlists (playlists/*.lpl, their builtin/ folder, and the
// playlist_directory of retroarch.cfg) and in the content folder of
// retroarch.cfg only; the core of a save is read in the folder its saves are
// sorted into, else in the playlists. A ROM in a .7z archive, or of a disc
// system, is treated as not found; a ROM in a .zip archive is hashed when
// the archive holds exactly one ROM of the Adapter (follow-up review).

// errSealed: the ROM is in an archive that is not read (.7z, or an entry
// of an archive that is not a .zip).
var errSealed = errors.New("detect: ROM in an archive that is not read")

// retroRoot is what detection reads once in a root of RetroArch, for all
// its Adapters.
type retroRoot struct {
	fsys savefs.FS
	// root is the root folder; goos the system of the device; getenv
	// expands "~/".
	root   string
	goos   string
	getenv func(string) string
	// settings is the folder of its settings, cores and core information: the
	// root, but on macOS (settingsRoot).
	settings string
	// cfg holds the keys of retroarch.cfg that detection reads.
	cfg map[string]string
	// saves is the folder of the save files, as found (under a link);
	// savesRel is its '/' path for the deny list.
	saves, savesRel string
	ok              bool
	// flat are the save files directly in saves, of every extension a core
	// may use; folders maps each sub-folder (name on disk) to its save files.
	flat    []string
	folders map[string][]string
	// entries maps the base name of a content to its playlist entries, in
	// playlist order.
	entries map[string][]playlistEntry
	// content are the content folders: the one of retroarch.cfg first, then
	// those of the firmware root (story 6.1); index maps a base name to the
	// files of the content folders, built at the first need.
	content []string
	index   map[string][]string
	indexed bool
	// cores are the cores installed, read at the first need.
	cores     []installedCore
	coresRead bool
	// searched and spent are the ROMs that the search of the games without a
	// save took so far, and the time it spent on them, for every Adapter.
	searched int
	spent    time.Duration
	// denied counts the save files and folders skipped by the deny list.
	denied int
}

type playlistEntry struct {
	// name is the name of the content; file the file on disk (the archive
	// of a content in an archive), "" when its path is not absolute; entry
	// the name of the content in its archive, "" for a file; core is the
	// core of the entry, "" when it names none.
	name, file, entry, core string
	// fallback is the core its playlist gives to the entries that name none;
	// it only tells where a save that does not exist yet will go.
	fallback string
}

// candidate is a save file an Adapter may hold.
type candidate struct {
	dir, file, core string
	// sorted: the file is in a folder per core.
	sorted bool
}

// scanRetroArch finds the save files of a retroarch_rom Adapter under root:
// one file per ROM in the saves folder (followed when it is a link), or in
// a folder per core when saves are sorted by core. A file belongs to the
// Adapter whose core names its folder, or the core of its playlist entries;
// the generic Adapter takes the files of the cores no Adapter names. A
// file whose core is no longer known keeps the Adapter the Daemon recorded
// for it (Env.Pinned). The Game of a file is the hash of its ROM, found in a
// playlist or in the content folder; else the hash the Daemon recorded for
// it; else a reference read from its name.
func scanRetroArch(c *adapters.Catalog, a *adapters.Adapter, fr foundRoot, env Env, roots map[string]*retroRoot) (Emulator, error) {
	root, rootEnd, method := fr.root, fr.end, fr.method
	emu := Emulator{Adapter: a, Root: root, Method: method, Profiles: []string{adapters.RetroArchProfile}}
	key := root + "\x00" + rootEnd + "\x00" + fr.layout + "\x00" + strings.Join(fr.content, "\x00")
	r := roots[key]
	if r == nil {
		var err error
		if r, err = readRetroRoot(root, rootEnd, fr.layout, fr.content, env); err != nil {
			return Emulator{}, err
		}
		roots[key] = r
	}
	emu.SavesDir = r.saves
	if !r.ok {
		return emu, nil
	}
	pinned := func(p string) (string, string) {
		if env.Pinned == nil {
			return "", ""
		}
		adapter, hash, ok := env.Pinned(p)
		if !ok {
			return "", ""
		}
		return adapter, hash
	}
	var cands []candidate
	folders := make([]string, 0, len(r.folders))
	for f := range r.folders {
		folders = append(folders, f)
	}
	sort.Strings(folders)
	for _, f := range folders {
		mine := a.HasCore(f) || (a.UnknownCores() && !knownCore(c, f))
		if !mine {
			continue
		}
		for _, name := range r.folders[f] {
			if !savedBy(a, name) {
				continue
			}
			cands = append(cands, candidate{dir: filepath.Join(r.saves, f), file: name, core: f, sorted: true})
		}
	}
	for _, name := range r.flat {
		if !savedBy(a, name) {
			// Another core writes this extension: not a save of this one.
			continue
		}
		core := r.coreOf(c, name)
		var mine bool
		switch {
		case core != "":
			mine = a.HasCore(core) || (a.UnknownCores() && !knownCore(c, core))
		default:
			// No core is known now: the file keeps the Adapter that held it
			// (a playlist entry gone, a history cleared), else it goes to
			// the generic Adapter.
			if p, _ := pinned(filepath.Join(r.saves, name)); pinnable(c, p) {
				mine = p == a.ID
			} else {
				mine = a.UnknownCores()
			}
		}
		if mine {
			cands = append(cands, candidate{dir: r.saves, file: name, core: core})
		}
	}
	type kept struct {
		cand        candidate
		title, hash string
	}
	var all []kept
	byTitle := map[string][]int{}
	for _, cd := range cands {
		base := baseOf(cd.file)
		hash := r.romHash(base, a, env)
		if hash == "" && len(a.ROMExtensions) > 0 {
			// The ROM is not found, cannot be read, or is ambiguous: a file
			// the Daemon knew by the hash of its ROM keeps it (a memory card
			// removed never moves a Save to another key).
			if p, h := pinned(filepath.Join(cd.dir, cd.file)); p == a.ID && h != "" {
				hash = h
			}
		}
		title := hash
		if title == "" {
			title = refOf(base)
		}
		byTitle[title] = append(byTitle[title], len(all))
		all = append(all, kept{cand: cd, title: title, hash: hash})
	}
	skip := map[int]bool{}
	for title, idx := range byTitle {
		if len(idx) < 2 {
			continue
		}
		// The same game twice: when retroarch.cfg tells where RetroArch
		// writes its saves (sorted by core or not), a file of the other
		// place is a stale copy and is left out. The files left are all
		// kept: the Daemon holds them and shows them (two files of one
		// game, INV-4).
		if sorted, known := r.sortsByCore(); known {
			var here []int
			for _, i := range idx {
				if all[i].cand.sorted == sorted {
					here = append(here, i)
				}
			}
			if len(here) > 0 && len(here) < len(idx) {
				for _, i := range idx {
					if all[i].cand.sorted != sorted {
						skip[i] = true
					}
				}
				env.Logger.Warn("a stale save file is skipped: RetroArch writes the saves of this game in another folder", "adapter", a.ID, "title_id", title)
				idx = here
			}
		}
		if len(idx) > 1 {
			env.Logger.Warn("several save files of one game: they stay held until one is left", "adapter", a.ID, "title_id", title, "files", len(idx))
		}
	}
	shared := sharedOutsideRetroArch(c, a)
	for i, k := range all {
		if skip[i] {
			continue
		}
		rom, archived := r.romOf(baseOf(k.cand.file), a, env, k.hash)
		emu.Saves = append(emu.Saves, Save{
			ProfileID:   adapters.RetroArchProfile,
			TitleID:     k.title,
			Dir:         k.cand.dir,
			File:        k.cand.file,
			ROMHash:     k.hash,
			ROM:         rom,
			ROMArchived: archived,
			Core:        r.coreFile(c, a, k.cand.dir, k.cand.file, rom, env),
			Ref:         refOf(baseOf(k.cand.file)),
			Compressed:  shared && compressedSave(env.FS, filepath.Join(k.cand.dir, k.cand.file)),
			Key: protocol.SaveKey{
				System:       a.System,
				TitleID:      k.title,
				FormatFamily: a.FormatFamily,
				Slot:         a.Slot,
			},
		})
	}
	emu.Saves = append(emu.Saves, r.vacantSaves(c, a, emu.Saves, env)...)
	sort.SliceStable(emu.Saves, func(i, j int) bool {
		x, y := emu.Saves[i], emu.Saves[j]
		if x.TitleID != y.TitleID {
			return x.TitleID < y.TitleID
		}
		if x.Dir != y.Dir {
			return x.Dir < y.Dir
		}
		return x.File < y.File
	})
	if r.denied > 0 {
		env.Logger.Warn("files skipped: they reach the deny list of the Core", "adapter", a.ID, "files", r.denied)
	}
	return emu, nil
}

// savedBy reports whether a retroarch_rom Adapter saves in files named as
// name: RetroArch writes the .srm of most cores, a core that writes its save
// itself uses .sav.
func savedBy(a *adapters.Adapter, name string) bool {
	return scope.Match(a.SavePatterns[0], name)
}

// sharedOutsideRetroArch reports whether an Adapter that is not of RetroArch
// reads the saves of a: only RetroArch knows its compressed files.
func sharedOutsideRetroArch(c *adapters.Catalog, a *adapters.Adapter) bool {
	f := c.SaveFamily(a.FormatFamily)
	return slices.ContainsFunc(c.Adapters, func(o adapters.Adapter) bool {
		return o.TranslationStrategy != adapters.StrategyRetroArchROM && c.SaveFamily(o.FormatFamily) == f
	})
}

// rzipMagic starts a save file RetroArch compressed (rzip_stream.c of
// libretro-common); the version of the format and '#' follow.
const rzipMagic = "#RZIPv"

// compressedSave reports whether RetroArch compressed the save file p. A
// file that cannot be read is not judged here: its measure fails.
func compressedSave(fsys savefs.FS, p string) bool {
	f, err := fsys.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, len(rzipMagic))
	_, err = io.ReadFull(f, head)
	return err == nil && string(head) == rzipMagic
}

// knownCore reports whether a retroarch_rom Adapter of c names the core.
func knownCore(c *adapters.Catalog, core string) bool {
	return coreOwner(c, core) >= 0
}

// coreOwner returns the index in c of the retroarch_rom Adapter that names
// the core, -1 when none does.
func coreOwner(c *adapters.Catalog, core string) int {
	for i := range c.Adapters {
		if a := &c.Adapters[i]; a.TranslationStrategy == adapters.StrategyRetroArchROM && a.HasCore(core) {
			return i
		}
	}
	return -1
}

// pinnable reports whether id is a retroarch_rom Adapter of c that names
// cores: a file the Daemon recorded under it keeps it. A recorded generic
// Adapter, or one c no longer holds, records nothing.
func pinnable(c *adapters.Catalog, id string) bool {
	if id == "" {
		return false
	}
	a, ok := c.Lookup(id)
	return ok && a.TranslationStrategy == adapters.StrategyRetroArchROM && !a.UnknownCores()
}

// readRetroRoot lists the save files of a root of RetroArch, its playlists
// and its content folder. A missing saves folder holds no save; a folder
// per core that cannot be read is skipped and logged without its path.
func readRetroRoot(root, rootEnd, layout string, content []string, env Env) (*retroRoot, error) {
	r := &retroRoot{
		fsys:     env.FS,
		root:     root,
		goos:     env.OS,
		getenv:   env.Getenv,
		settings: settingsRoot(env, root),
		saves:    filepath.Join(root, filepath.FromSlash(layout)),
		savesRel: path.Join(rootEnd, layout),
		folders:  map[string][]string{},
		entries:  map[string][]playlistEntry{},
	}
	cfg, err := readConfig(env.FS, r.settings)
	if err != nil && env.Failed != nil {
		return nil, err
	}
	r.cfg = cfg
	if v := r.cfg[cfgSaves]; v != "" && v != "default" {
		if d := r.expand(v); d != "" {
			if _, err := env.FS.Stat(d); errors.Is(err, fs.ErrPermission) {
				return nil, err
			}
		}
	}
	if d := r.configDir(cfgSaves); d != "" {
		// RetroArch writes its saves in savefile_directory when it names a
		// folder; the deny list judges its name.
		r.saves, r.savesRel = d, filepath.ToSlash(filepath.Base(d))
	}
	if scope.Denied(r.savesRel) {
		return r, nil
	}
	if _, err := env.FS.Stat(r.saves); errors.Is(err, fs.ErrPermission) {
		return nil, err
	}
	if !isDir(env.FS, r.saves) {
		return r, nil
	}
	entries, err := env.FS.ReadDir(r.saves)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return r, nil
		}
		return nil, err
	}
	r.ok = true
	unreadable := 0
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			// Hidden entries, among them the siblings of a write (fsx).
			continue
		}
		switch {
		case e.Type().IsRegular():
			if r.saveFile(name) {
				r.flat = append(r.flat, name)
			}
		case e.IsDir() || (e.Type()&fs.ModeSymlink != 0 && isDir(env.FS, filepath.Join(r.saves, name))):
			// A folder per core; a link to a folder is followed.
			if scope.Denied(path.Join(r.savesRel, name)) {
				r.denied++
				continue
			}
			files, err := saveFiles(env.FS, filepath.Join(r.saves, name))
			if err != nil {
				unreadable++
				continue
			}
			for _, f := range files {
				if scope.Denied(path.Join(r.savesRel, name, f)) {
					r.denied++
					continue
				}
				r.folders[name] = append(r.folders[name], f)
			}
		}
	}
	if unreadable > 0 && env.Logger != nil {
		env.Logger.Warn("RetroArch save folders skipped: they cannot be read", "folders", unreadable)
	}
	sort.Strings(r.flat)
	r.readPlaylists(env)
	if d := r.configDir(cfgContent); d != "" {
		r.content = append(r.content, d)
	}
	for _, d := range content {
		if isDir(env.FS, d) && !slices.Contains(r.content, d) {
			r.content = append(r.content, d)
		}
	}
	return r, nil
}

// saveFile reports whether a file directly in saves is a save file: it
// matches a save pattern of RetroArch and is not denied.
func (r *retroRoot) saveFile(name string) bool {
	if !retroSave(name) {
		return false
	}
	if scope.Denied(path.Join(r.savesRel, name)) {
		r.denied++
		return false
	}
	return true
}

// retroSave reports whether RetroArch or one of its cores may have written
// a file of this name as a save.
func retroSave(name string) bool {
	return scope.Match(adapters.RetroArchSavePattern, name) || scope.Match(adapters.RetroArchSavPattern, name)
}

// saveFiles lists the regular save files of a folder, sorted.
func saveFiles(fsys savefs.FS, dir string) ([]string, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if name := e.Name(); e.Type().IsRegular() && !strings.HasPrefix(name, ".") && retroSave(name) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// settingsRoot is the folder that holds the settings of the RetroArch whose
// saves are under root. On macOS the saves are in the documents of the player
// and the settings in its application support, unless RetroArch keeps all of
// it in one folder (portable.txt).
func settingsRoot(env Env, root string) string {
	if env.OS != "darwin" || isRegular(env.FS, filepath.Join(root, filepath.FromSlash(macConfig))) {
		return root
	}
	if home := env.Getenv("HOME"); home != "" && filepath.Base(filepath.Dir(root)) == "Documents" {
		if dir := filepath.Join(home, "Library", "Application Support", "RetroArch"); isDir(env.FS, dir) {
			return dir
		}
	}
	return root
}

// macConfig is where RetroArch keeps retroarch.cfg on macOS.
const macConfig = "config/retroarch.cfg"

// readConfig reads the keys of root/retroarch.cfg, else of the one of macOS,
// that detection uses; an absent or unreadable file gives none, and the error
// tells only that the system refuses to open it. A key set twice keeps its last value, as RetroArch does.
func readConfig(fsys savefs.FS, root string) (map[string]string, error) {
	cfg := map[string]string{}
	f, err := fsys.Open(filepath.Join(root, "retroarch.cfg"))
	if errors.Is(err, fs.ErrNotExist) {
		f, err = fsys.Open(filepath.Join(root, filepath.FromSlash(macConfig)))
	}
	if err != nil {
		if !errors.Is(err, fs.ErrPermission) {
			err = nil
		}
		return cfg, err
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, maxConfigBytes))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k = strings.TrimSpace(k); k {
		case cfgContent, cfgPlaylists, cfgSaves, cfgSortSaves, cfgSortByContent, cfgInContentDir, cfgCores, cfgCoreInfo, cfgOverrides:
			cfg[k] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return cfg, nil
}

// sortsByCore returns sort_savefiles_enable of retroarch.cfg: whether
// RetroArch writes the saves in a folder per core; known is false when the
// key is absent or neither true nor false.
func (r *retroRoot) sortsByCore() (sorted, known bool) {
	switch strings.ToLower(r.cfg[cfgSortSaves]) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// configDir returns the folder a key of retroarch.cfg names: "" when the
// key is absent, "default", not a path of this host once expanded, or not
// an existing folder.
func (r *retroRoot) configDir(key string) string {
	v := r.cfg[key]
	if v == "" || v == "default" {
		return ""
	}
	d := r.expand(v)
	if d == "" || !isDir(r.fsys, d) {
		return ""
	}
	return d
}

// expand returns the path of this host of a path of retroarch.cfg or of a
// playlist, in the forms RetroArch abbreviates: "~/" for the home folder
// (HOME, else USERPROFILE) and ":/" for the folder of the executable, with
// '/' or '\'. ":/" is only known for the portable RetroArch of Windows, whose
// root holds retroarch.exe; elsewhere it gives "". The path must then be
// absolute for this host, which opens it: a relative path would be read
// from the working folder of the Daemon. "" otherwise.
func (r *retroRoot) expand(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `"`)
	if len(v) >= 2 && (v[1] == '/' || v[1] == '\\') {
		rest := strings.ReplaceAll(v[2:], `\`, "/")
		switch v[0] {
		case '~':
			home := ""
			if r.getenv != nil {
				if home = r.getenv("HOME"); home == "" {
					home = r.getenv("USERPROFILE")
				}
			}
			if home == "" {
				return ""
			}
			v = filepath.Join(home, filepath.FromSlash(rest))
		case ':':
			if !r.portable() {
				return ""
			}
			v = filepath.Join(r.root, filepath.FromSlash(rest))
		}
	}
	if v == "" || !filepath.IsAbs(v) {
		return ""
	}
	return filepath.Clean(v)
}

// portable reports whether the root is a portable RetroArch of Windows,
// which keeps its executable in its root.
func (r *retroRoot) portable() bool {
	return r.goos == "windows" && isRegular(r.fsys, filepath.Join(r.root, "retroarch.exe"))
}

// readPlaylists reads the JSON playlists of RetroArch: *.lpl in
// root/playlists, in the playlist_directory of retroarch.cfg, and in the
// builtin/ folder of each (history and favourites of recent versions): the
// path, core_path and core_name of each item. A playlist that cannot be
// read, or larger than maxPlaylistBytes, is skipped and logged without its
// path.
func (r *retroRoot) readPlaylists(env Env) {
	dirs := []string{filepath.Join(r.root, "playlists")}
	if r.settings != r.root {
		// Older versions for macOS keep them with the settings.
		dirs = append(dirs, filepath.Join(r.settings, "playlists"))
	}
	if d := r.configDir(cfgPlaylists); d != "" && d != dirs[0] {
		dirs = append(dirs, d)
	}
	skipped := 0
	seen := map[string]bool{}
	for _, d := range dirs {
		for _, dir := range []string{d, filepath.Join(d, "builtin")} {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			skipped += r.readPlaylistDir(dir)
		}
	}
	if skipped > 0 && env.Logger != nil {
		env.Logger.Warn("RetroArch playlists skipped: they cannot be read", "playlists", skipped)
	}
}

// readPlaylistDir reads the *.lpl of dir and returns how many it skipped.
func (r *retroRoot) readPlaylistDir(dir string) int {
	entries, err := r.fsys.ReadDir(dir)
	if err != nil {
		return 0
	}
	skipped := 0
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".lpl") {
			continue
		}
		raw, err := readBounded(r.fsys, filepath.Join(dir, e.Name()), maxPlaylistBytes)
		if err != nil {
			skipped++
			continue
		}
		var pl struct {
			CorePath string `json:"default_core_path"`
			CoreName string `json:"default_core_name"`
			Items    []struct {
				Path     string `json:"path"`
				CorePath string `json:"core_path"`
				CoreName string `json:"core_name"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &pl); err != nil {
			skipped++
			continue
		}
		for _, it := range pl.Items {
			if it.Path == "" {
				continue
			}
			name, file, entry := contentOf(it.Path)
			base := baseOf(name)
			if base == "" {
				continue
			}
			r.entries[base] = append(r.entries[base], playlistEntry{
				name: name, file: r.expand(file), entry: entry, core: entryCore(it.CorePath, it.CoreName),
				fallback: entryCore(pl.CorePath, pl.CoreName),
			})
		}
	}
	return skipped
}

// errTooLarge: a file is larger than its bound.
var errTooLarge = errors.New("detect: file too large")

// readBounded reads a file of max bytes at most.
func readBounded(fsys savefs.FS, p string, max int64) ([]byte, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > max {
		return nil, errTooLarge
	}
	return raw, nil
}

// contentOf returns the name of the content of a playlist path, the file
// that holds it, and the name of the content in that file when it is an
// archive (archive.zip#game.sfc, whose file is archive.zip and entry
// game.sfc).
func contentOf(p string) (name, file, entry string) {
	if i := strings.LastIndexByte(p, '#'); i >= 0 {
		return lastSegment(p[i+1:]), p[:i], p[i+1:]
	}
	return lastSegment(p), p, ""
}

// entryCore returns the core of a playlist entry: the stem of the core file
// of core_path (snes9x for .../cores/snes9x_libretro.dll), else core_name;
// "" when both are empty or DETECT. RetroArch writes in core_name the
// display name of the core, which a sort folder never holds.
func entryCore(corePath, coreName string) string {
	corePath, coreName = strings.TrimSpace(corePath), strings.TrimSpace(coreName)
	if corePath != "" && !strings.EqualFold(corePath, detectCore) {
		stem := baseOf(lastSegment(corePath))
		if i := strings.Index(strings.ToLower(stem), "_libretro"); i >= 0 {
			stem = stem[:i]
		}
		if stem != "" {
			return stem
		}
	}
	if strings.EqualFold(coreName, detectCore) {
		return ""
	}
	return coreName
}

// lastSegment returns what follows the last '/' or '\' of p: a playlist
// names paths of its own system.
func lastSegment(p string) string {
	return p[strings.LastIndexAny(p, `/\`)+1:]
}

// baseOf returns a file name without its extension.
func baseOf(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// coreOf returns the core of the playlist entries of a save file, by its
// base name, compared in the form of adapters.NormalizeCore; entries that
// name no core (DETECT) are left out, as are the cores that save in files of
// another extension when one saves in files of this one. Several cores give the core of the first Adapter, in
// catalogue order, among the Adapters that name them, when they all name
// the same Save (their format families are equal or in one group of
// compatible families: the Save is the same whichever runs the game); ""
// otherwise, or when the entries name no core.
func (r *retroRoot) coreOf(c *adapters.Catalog, file string) string {
	var cores []string
	for _, e := range r.entries[baseOf(file)] {
		if e.core == "" {
			continue
		}
		n := adapters.NormalizeCore(e.core)
		if !slices.ContainsFunc(cores, func(x string) bool { return adapters.NormalizeCore(x) == n }) {
			cores = append(cores, e.core)
		}
	}
	var writers []string
	for _, core := range cores {
		if i := coreOwner(c, core); i < 0 || savedBy(&c.Adapters[i], file) {
			writers = append(writers, core)
		}
	}
	if len(writers) > 0 {
		cores = writers
	}
	switch len(cores) {
	case 0:
		return ""
	case 1:
		return cores[0]
	}
	best, bestCore, family := -1, "", ""
	for _, core := range cores {
		i := coreOwner(c, core)
		if i < 0 {
			return ""
		}
		f := c.SaveFamily(c.Adapters[i].FormatFamily)
		switch {
		case family == "":
			family = f
		case f != family:
			return ""
		}
		if best < 0 || i < best {
			best, bestCore = i, core
		}
	}
	return bestCore
}

// romRef is a candidate ROM of a save: a file, or an entry of a .zip
// archive ("" when the archive must hold one ROM of the Adapter).
type romRef struct {
	file, entry string
	archive     bool
	// sealed: in an archive that is not read.
	sealed bool
}

func (rr romRef) hash(a *adapters.Adapter, env Env) (string, error) {
	switch {
	case rr.sealed:
		return "", errSealed
	case rr.archive:
		entry, err := romhash.ZipEntryOn(env.FS, rr.file, a.ROMExtensions, rr.entry)
		if err != nil {
			return "", err
		}
		return env.HashROM(a.ROMHash, romhash.ArchivePath(rr.file, entry))
	default:
		return env.HashROM(a.ROMHash, rr.file)
	}
}

// romHash returns the hash of the ROM of a base name: from the playlist
// entries whose file exists and holds a content of one of the extensions of
// the Adapter, else from the files of the content folder with that base
// name and one of those extensions (or a .zip archive). Every candidate is
// hashed: "" when they differ (which one is the ROM is unknown), when one
// cannot be read or is in an archive that is not read, when none is found,
// or when the Adapter has no extension (the generic Adapter hashes no ROM:
// its cores may be of disc systems). An archive that holds no ROM of the
// Adapter is not a candidate.
func (r *retroRoot) romHash(base string, a *adapters.Adapter, env Env) string {
	if a.ROMHash == romhash.RuleName {
		// The save has the name of its ROM: no need of the ROM itself.
		return romhash.NameHash(base)
	}
	if len(a.ROMExtensions) == 0 {
		return ""
	}
	hash, _ := hashROMs(r.romCandidates(base, a.ROMExtensions), a, env)
	return hash
}

// romOf returns the file of the ROM of a save whose hash is known (Save.ROM).
// A game known by its name alone had its ROM looked for by nobody: only
// Android, which opens the game from its save, is worth that reading.
func (r *retroRoot) romOf(base string, a *adapters.Adapter, env Env, hash string) (string, bool) {
	if hash == "" || a.ROMHash == romhash.RuleName && env.FS.Native() {
		return "", false
	}
	return onlyROM(r.romCandidates(base, a.ROMExtensions), a, env)
}

// hashROMs returns the hash of the candidate ROMs of a save, "" when they
// differ or when one cannot be read, and whether one of them is a ROM of the
// Adapter.
func hashROMs(roms []romRef, a *adapters.Adapter, env Env) (hash string, isROM bool) {
	for _, rr := range roms {
		h, err := rr.hash(a, env)
		switch {
		case errors.Is(err, romhash.ErrNoEntry):
			// An archive of another system with the same base name.
			continue
		case err != nil:
			env.Logger.Warn("a ROM cannot be read: its save is identified by its name", "adapter", a.ID)
			return "", true
		case hash != "" && h != hash:
			env.Logger.Warn("several ROMs of different content have the name of a save: it is identified by its name", "adapter", a.ID)
			return "", true
		}
		hash, isROM = h, true
	}
	return hash, isROM
}

// onlyROM returns the file of the ROM among the candidates of a save whose game
// is known, and whether it is an archive; "" when there are several, or none:
// nothing then tells which one the player opens.
func onlyROM(roms []romRef, a *adapters.Adapter, env Env) (file string, archived bool) {
	for _, rr := range roms {
		if rr.sealed {
			return "", false
		}
		if rr.archive && len(roms) > 1 {
			if _, err := romhash.ZipEntryOn(env.FS, rr.file, a.ROMExtensions, rr.entry); errors.Is(err, romhash.ErrNoEntry) {
				continue // an archive of another system
			}
		}
		if file != "" {
			return "", false
		}
		file, archived = rr.file, rr.archive
	}
	return file, archived
}

// romCandidates returns the candidate ROMs of a base name: from its
// playlist entries, else from the content folder.
func (r *retroRoot) romCandidates(base string, exts []string) []romRef {
	if out := r.playlistROMs(base, exts); len(out) > 0 {
		return out
	}
	return r.contentROMs(base, exts)
}

// hasExt reports whether the extension of name is one of exts.
func hasExt(name string, exts []string) bool {
	return slices.Contains(exts, strings.ToLower(filepath.Ext(name)))
}

// playlistROMs returns the candidate ROMs of a base name that its playlist
// entries name.
func (r *retroRoot) playlistROMs(base string, exts []string) []romRef {
	accepted := func(name string) bool { return hasExt(name, exts) }
	var out []romRef
	add := func(rr romRef) {
		if !slices.Contains(out, rr) {
			out = append(out, rr)
		}
	}
	for _, e := range r.entries[base] {
		if e.file == "" || !isRegular(r.fsys, e.file) {
			continue
		}
		switch {
		case e.entry != "":
			if !accepted(e.name) {
				// A content of another system with the same base name is
				// not the ROM of this save.
				continue
			}
			if romhash.IsZip(e.file) {
				add(romRef{file: e.file, entry: e.entry, archive: true})
			} else {
				add(romRef{file: e.file, sealed: true})
			}
		case romhash.IsZip(e.file):
			add(romRef{file: e.file, archive: true})
		case accepted(e.name):
			add(romRef{file: e.file})
		}
	}
	return out
}

// contentFiles maps the base names of the files of the content folders to
// their paths; the folders are read at the first need.
func (r *retroRoot) contentFiles() map[string][]string {
	if !r.indexed {
		r.index = map[string][]string{}
		for _, d := range r.content {
			for base, paths := range indexContent(r.fsys, d) {
				r.index[base] = append(r.index[base], paths...)
			}
		}
		r.indexed = true
	}
	return r.index
}

// contentROMs returns the candidate ROMs of a base name in the content
// folders.
func (r *retroRoot) contentROMs(base string, exts []string) []romRef {
	var out []romRef
	for _, p := range r.contentFiles()[base] {
		switch {
		case hasExt(p, exts):
			out = append(out, romRef{file: p})
		case romhash.IsZip(p):
			out = append(out, romRef{file: p, archive: true})
		}
	}
	return out
}

// indexContent maps the base names of the files of the content folder to
// their paths, sorted, three levels of folders deep and 20000 entries read
// at most. Links are not followed; folders of the deny list (keys,
// firmware) are not entered.
func indexContent(fsys savefs.FS, dir string) map[string][]string {
	index := map[string][]string{}
	type level struct {
		dir, rel string
		depth    int
	}
	queue := []level{{dir: dir}}
	read := 0
	for len(queue) > 0 && read < contentMaxEntries {
		cur := queue[0]
		queue = queue[1:]
		entries, err := fsys.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if read >= contentMaxEntries {
				break
			}
			read++
			name := e.Name()
			p := filepath.Join(cur.dir, name)
			switch {
			case e.Type().IsRegular():
				index[baseOf(name)] = append(index[baseOf(name)], p)
			case e.IsDir() && cur.depth < contentDepth:
				rel := path.Join(cur.rel, name)
				if scope.Denied(path.Join(rel, "probe")) {
					continue
				}
				queue = append(queue, level{dir: p, rel: rel, depth: cur.depth + 1})
			}
		}
	}
	for k := range index {
		sort.Strings(index[k])
	}
	return index
}

func isRegular(fsys savefs.FS, p string) bool {
	info, err := fsys.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// refOf returns the reference of a save whose ROM is not found, read from
// its base name: lower case, each run of characters outside [0-9a-z._-]
// replaced by '-', no '-' at either end, 64 characters at most; when
// nothing is left (or only dots), "rom-" and 16 hex digits of the SHA-256
// of the name.
func refOf(base string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(base) {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || c == '.' || c == '_' || c == '-' {
			b.WriteRune(c)
			dash = false
			continue
		}
		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	ref := strings.Trim(b.String(), "-")
	if len(ref) > 64 {
		ref = strings.TrimRight(ref[:64], "-")
	}
	if strings.Trim(ref, ".") == "" {
		sum := sha256.Sum256([]byte(base))
		return "rom-" + hex.EncodeToString(sum[:8])
	}
	return ref
}
