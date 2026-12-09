package detect

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Bounds of the search of a ROM in the content folder of RetroArch: three
// levels of folders under it, 20000 entries read at most. Detection never
// walks the whole disk.
const (
	contentDepth      = 3
	contentMaxEntries = 20000
)

// detectCore is the core_path and core_name of a playlist entry whose core
// RetroArch chooses at launch: it names no core.
const detectCore = "DETECT"

// Assumption, from the ticket, to be confirmed by the user: a ROM is
// searched in the playlists and in the content folder of retroarch.cfg only;
// the core of a save is read in the folder its saves are sorted into, else
// in the playlist. A ROM in an archive (.zip, .7z, path with '#') or of a
// disc system is treated as not found.

// retroRoot is what detection reads once in a root of RetroArch, for all
// its Adapters.
type retroRoot struct {
	// saves is the folder of the save files, as found (under a link);
	// savesRel is its '/' path after the root end, for the deny list.
	saves, savesRel string
	ok              bool
	// flat are the save files directly in saves; folders maps each
	// sub-folder (name on disk) to its save files.
	flat    []string
	folders map[string][]string
	// entries maps the base name of a content to its playlist entries, in
	// playlist order.
	entries map[string][]playlistEntry
	// content is the content folder of retroarch.cfg, "" when unknown;
	// index maps a base name to the files of the content folder, built at
	// the first need.
	content string
	index   map[string][]string
	indexed bool
	// denied counts the save files and folders skipped by the deny list.
	denied int
}

type playlistEntry struct {
	// name is the name of the content, file the file on disk (the archive
	// of a content in an archive); core is the core of the entry, "" when
	// it names none.
	name, file, core string
	// hashable is false for a content in an archive.
	hashable bool
}

// scanRetroArch finds the save files of a retroarch_rom Adapter under root:
// one file per ROM in the saves folder (followed when it is a link), or in
// a folder per core when saves are sorted by core. A file belongs to the
// Adapter whose core names its folder, or the core of its playlist entry;
// the generic Adapter takes the files of the cores no Adapter names. The
// Game of a file is the hash of its ROM, found in a playlist or in the
// content folder; without a ROM, a reference read from its name.
func scanRetroArch(c *adapters.Catalog, a *adapters.Adapter, root, rootEnd string, method Method, env Env, roots map[string]*retroRoot) (Emulator, error) {
	emu := Emulator{Adapter: a, Root: root, Method: method, Profiles: []string{adapters.RetroArchProfile}}
	key := root + "\x00" + rootEnd + "\x00" + a.SaveLayout
	r := roots[key]
	if r == nil {
		var err error
		if r, err = readRetroRoot(root, rootEnd, a.SaveLayout, env); err != nil {
			return Emulator{}, err
		}
		roots[key] = r
	}
	if !r.ok {
		return emu, nil
	}
	type candidate struct{ dir, file, core string }
	var cands []candidate
	folders := make([]string, 0, len(r.folders))
	for f := range r.folders {
		folders = append(folders, f)
	}
	sort.Strings(folders)
	// Files sorted by core come first: when the same game also has a file
	// directly in saves, the sorted one wins (dedup below).
	for _, f := range folders {
		mine := a.HasCore(f) || (a.UnknownCores() && !knownCore(c, f))
		if !mine {
			continue
		}
		for _, name := range r.folders[f] {
			cands = append(cands, candidate{dir: filepath.Join(r.saves, f), file: name, core: f})
		}
	}
	for _, name := range r.flat {
		core := r.coreOf(baseOf(name))
		mine := (core != "" && a.HasCore(core)) || (a.UnknownCores() && (core == "" || !knownCore(c, core)))
		if mine {
			cands = append(cands, candidate{dir: r.saves, file: name, core: core})
		}
	}
	seen := map[string]bool{}
	for _, cd := range cands {
		base := baseOf(cd.file)
		hash := ""
		if rom := r.romOf(base, a.ROMExtensions); rom != "" {
			h, err := env.HashROM(a.ROMHash, rom)
			if err != nil {
				env.Logger.Warn("a ROM cannot be read: its save is identified by its name", "adapter", a.ID)
			} else {
				hash = h
			}
		}
		title := hash
		if title == "" {
			title = refOf(base)
		}
		if seen[title] {
			env.Logger.Warn("a second save of the same game is skipped", "adapter", a.ID, "title_id", title)
			continue
		}
		seen[title] = true
		emu.Saves = append(emu.Saves, Save{
			ProfileID: adapters.RetroArchProfile,
			TitleID:   title,
			Dir:       cd.dir,
			File:      cd.file,
			ROMHash:   hash,
			Key: protocol.SaveKey{
				System:       a.System,
				TitleID:      title,
				FormatFamily: a.FormatFamily,
				Slot:         a.Slot,
			},
		})
	}
	sort.SliceStable(emu.Saves, func(i, j int) bool { return emu.Saves[i].TitleID < emu.Saves[j].TitleID })
	if r.denied > 0 {
		env.Logger.Warn("files skipped: they reach the deny list of the Core", "adapter", a.ID, "files", r.denied)
	}
	return emu, nil
}

// knownCore reports whether a retroarch_rom Adapter of c names the core.
func knownCore(c *adapters.Catalog, core string) bool {
	for i := range c.Adapters {
		if a := &c.Adapters[i]; a.TranslationStrategy == adapters.StrategyRetroArchROM && a.HasCore(core) {
			return true
		}
	}
	return false
}

// readRetroRoot lists the save files of a root of RetroArch, its playlists
// and its content folder. A missing saves folder holds no save.
func readRetroRoot(root, rootEnd, layout string, env Env) (*retroRoot, error) {
	r := &retroRoot{
		saves:    filepath.Join(root, filepath.FromSlash(layout)),
		savesRel: path.Join(rootEnd, layout),
		folders:  map[string][]string{},
		entries:  map[string][]playlistEntry{},
	}
	if scope.Denied(r.savesRel) || !isDir(r.saves) {
		return r, nil
	}
	entries, err := os.ReadDir(r.saves)
	if err != nil {
		if os.IsNotExist(err) {
			return r, nil
		}
		return nil, err
	}
	r.ok = true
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
		case e.IsDir() || (e.Type()&fs.ModeSymlink != 0 && isDir(filepath.Join(r.saves, name))):
			// A folder per core; a link to a folder is followed.
			if scope.Denied(path.Join(r.savesRel, name)) {
				r.denied++
				continue
			}
			files, err := saveFiles(filepath.Join(r.saves, name))
			if err != nil {
				return nil, err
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
	sort.Strings(r.flat)
	r.readPlaylists(root, env)
	r.content = contentFolder(root, env.Getenv)
	return r, nil
}

// saveFile reports whether a file directly in saves is a save file: it
// matches the save pattern of RetroArch and is not denied.
func (r *retroRoot) saveFile(name string) bool {
	if !scope.Match(adapters.RetroArchSavePattern, name) {
		return false
	}
	if scope.Denied(path.Join(r.savesRel, name)) {
		r.denied++
		return false
	}
	return true
}

// saveFiles lists the regular save files of a folder, sorted.
func saveFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if name := e.Name(); e.Type().IsRegular() && !strings.HasPrefix(name, ".") && scope.Match(adapters.RetroArchSavePattern, name) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// readPlaylists reads root/playlists/*.lpl, JSON playlists of RetroArch: the
// path, core_path and core_name of each item. A playlist that cannot be read
// is skipped and logged without its path.
func (r *retroRoot) readPlaylists(root string, env Env) {
	dir := filepath.Join(root, "playlists")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	skipped := 0
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".lpl") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			skipped++
			continue
		}
		var pl struct {
			Items []struct {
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
			name, file, hashable := contentOf(it.Path)
			base := baseOf(name)
			if base == "" {
				continue
			}
			r.entries[base] = append(r.entries[base], playlistEntry{
				name: name, file: file, core: entryCore(it.CorePath, it.CoreName), hashable: hashable,
			})
		}
	}
	if skipped > 0 {
		env.Logger.Warn("RetroArch playlists skipped: they cannot be read", "playlists", skipped)
	}
}

// contentOf returns the name of the content of a playlist path, the file
// that holds it, and whether that file is a ROM the Daemon may hash: a
// content in an archive (archive.zip#game.sfc, whose file is archive.zip,
// or an archive itself) is not.
func contentOf(p string) (name, file string, hashable bool) {
	if i := strings.LastIndexByte(p, '#'); i >= 0 {
		return lastSegment(p[i+1:]), p[:i], false
	}
	name = lastSegment(p)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".7z":
		return name, p, false
	}
	return name, p, true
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

// coreOf returns the core of the playlist entries of a base name: their only
// core (compared in the form of adapters.NormalizeCore), "" when they name
// none, several, or DETECT.
func (r *retroRoot) coreOf(base string) string {
	core := ""
	for _, e := range r.entries[base] {
		switch {
		case e.core == "":
			return ""
		case core == "":
			core = e.core
		case adapters.NormalizeCore(core) != adapters.NormalizeCore(e.core):
			return ""
		}
	}
	return core
}

// romOf returns the ROM of a base name: the first playlist entry whose
// content has one of exts and whose file exists, else a file of the content
// folder with that base name and one of exts; "" when none is found, the
// ROM is in an archive, or exts is empty (the generic Adapter hashes no
// ROM: its cores may be of disc systems).
func (r *retroRoot) romOf(base string, exts []string) string {
	if len(exts) == 0 {
		return ""
	}
	for _, e := range r.entries[base] {
		if !slices.Contains(exts, strings.ToLower(filepath.Ext(e.name))) || !isRegular(e.file) {
			// A content of another system with the same base name is not
			// the ROM of this save.
			continue
		}
		if !e.hashable {
			return ""
		}
		return e.file
	}
	if r.content == "" {
		return ""
	}
	if !r.indexed {
		r.index, r.indexed = indexContent(r.content), true
	}
	for _, p := range r.index[base] {
		if slices.Contains(exts, strings.ToLower(filepath.Ext(p))) {
			return p
		}
	}
	return ""
}

// indexContent maps the base names of the files of the content folder to
// their paths, sorted, three levels of folders deep and 20000 entries read
// at most. Links are not followed; folders of the deny list (keys,
// firmware) are not entered.
func indexContent(dir string) map[string][]string {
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
		entries, err := os.ReadDir(cur.dir)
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

// contentFolder returns the content folder of root/retroarch.cfg
// (rgui_browser_directory) when it is a path to a folder: absolute, or in
// the forms RetroArch abbreviates, "~/" for the home folder (HOME, else
// USERPROFILE) and ":/" for the RetroArch folder, with '/' or '\'; "" else.
func contentFolder(root string, getenv func(string) string) string {
	f, err := os.Open(filepath.Join(root, "retroarch.cfg"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || strings.TrimSpace(k) != "rgui_browser_directory" {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		if len(v) >= 2 && (v[1] == '/' || v[1] == '\\') {
			rest := strings.ReplaceAll(v[2:], `\`, "/")
			switch v[0] {
			case '~':
				home := getenv("HOME")
				if home == "" {
					home = getenv("USERPROFILE")
				}
				if home == "" {
					return ""
				}
				v = filepath.Join(home, filepath.FromSlash(rest))
			case ':':
				v = filepath.Join(root, filepath.FromSlash(rest))
			}
		}
		if v == "" || v == "default" || !filepath.IsAbs(v) || !isDir(v) {
			return ""
		}
		return filepath.Clean(v)
	}
	return ""
}

func isRegular(p string) bool {
	info, err := os.Stat(p)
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
