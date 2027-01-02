package detect

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// The place of the save of a game never played on this device, for the
// emulators whose saves are folders: the account has the save (Env.Wanted),
// the folder that will hold it exists, and the id of the game gives its name.
// Nothing is created here, and never a profile (AD-08).

// maxSettings bounds what is read of a settings file.
const maxSettings = 4 << 20

// addVacantFolders adds to emu the vacant save folders of its Adapter.
func addVacantFolders(c *adapters.Catalog, emu *Emulator, rootEnd string, env Env) {
	a := emu.Adapter
	eden := a.TranslationStrategy == adapters.StrategyEdenProfileUUID
	// A folder is renamed into place in one step: only on a file system.
	native := env.FS.Native()
	if len(env.Wanted[a.ID]) == 0 || (!native && !eden) {
		return
	}
	wanted := make([]string, 0, len(env.Wanted[a.ID]))
	for title := range env.Wanted[a.ID] {
		wanted = append(wanted, title)
	}
	slices.Sort(wanted)
	var known map[string]bool
	if eden {
		if !switchNandHere(emu.Root, env) {
			return
		}
		known = switchGames(emu.Root, env)
	}
	for _, title := range wanted {
		switch {
		case eden:
			// The emulator would create this folder itself when the game
			// starts, in the profile that plays: it must know the game, and the
			// profile must have its folder.
			if !known[title] {
				continue
			}
			if native {
				for _, p := range emu.Profiles {
					addVacantFolder(emu, rootEnd, p, title, title, env)
				}
			}
			if !slices.ContainsFunc(emu.Saves, func(s Save) bool { return s.TitleID == title }) {
				emu.Unplaced = append(emu.Unplaced, title)
			}
		case a.TranslationStrategy == adapters.StrategyPortFolder:
			if title == a.CanonicalTitle(a.GameID) {
				addVacantFolder(emu, rootEnd, adapters.DeviceProfile, title, "", env)
			}
		case a.KeyFamily == adapters.KeyFamilyMemoryCard:
			if cardInSlot(c, a, emu.Root, title, env) {
				addVacantFolder(emu, rootEnd, adapters.DeviceProfile, title, title, env)
			}
		case a.TranslationStrategy == adapters.StrategyTitleFolder:
			// Ids are in upper case, the folders of the Wii in lower case.
			name := title
			if !a.MatchTitle(name) {
				name = strings.ToLower(title)
			}
			addVacantFolder(emu, rootEnd, adapters.DeviceProfile, title, name, env)
		}
	}
	sortSaves(emu.Saves)
}

// addVacantFolder adds the save folder of a game, named name where the layout
// holds the game id, when it does not exist and the folder above does.
func addVacantFolder(emu *Emulator, rootEnd, profile, title, name string, env Env) {
	a := emu.Adapter
	if slices.ContainsFunc(emu.Saves, func(s Save) bool { return s.ProfileID == profile && s.TitleID == title }) {
		return
	}
	key := deviceKey(a, title)
	if (name != "" && (!a.MatchTitle(name) || a.CanonicalTitle(name) != title)) || key.Validate() != nil {
		return
	}
	rel := strings.NewReplacer(adapters.ProfileSegment, profile, adapters.TitleSegment, name).Replace(a.SaveLayout)
	if !vacantAt(env.FS, emu.Root, a, rel) || scope.Denied(path.Join(rootEnd, rel)) {
		return
	}
	if a.AltSaveLayout != "" {
		// The emulator prefers the second layout as soon as the folder of the
		// game is there, even empty.
		alt, _, _ := strings.Cut(a.AltSaveLayout, "/"+adapters.TitleSegment)
		other := filepath.Join(emu.Root, filepath.FromSlash(strings.ReplaceAll(alt, adapters.ProfileSegment, strings.ToLower(rawProfile(profile)))), name)
		if _, err := env.FS.Lstat(other); !errors.Is(err, fs.ErrNotExist) {
			return
		}
	}
	emu.Saves = append(emu.Saves, Save{
		ProfileID: profile, TitleID: title, Dir: filepath.Join(emu.Root, filepath.FromSlash(rel)), Vacant: true, Key: key,
	})
}

// vacantAt reports whether nothing is at rel under root and the folder above
// is there. The folders of a layout that a placeholder names are never links,
// as when detection lists them.
//
// The emulators of the Nintendo 3DS create the folder of a title with the first
// save of a game that is not installed (a cartridge), and list no title from it
// alone: only the folder of the titles must be there.
func vacantAt(fsys savefs.FS, root string, a *adapters.Adapter, rel string) bool {
	names, segs := strings.Split(rel, "/"), strings.Split(a.SaveLayout, "/")
	dir := root
	for i, name := range names[:len(names)-1] {
		dir = filepath.Join(dir, name)
		stat := fsys.Stat
		if segs[i] == adapters.ProfileSegment || segs[i] == adapters.TitleSegment {
			stat = fsys.Lstat
		}
		fi, err := stat(dir)
		if errors.Is(err, fs.ErrNotExist) && a.System == systemN3DS && segs[i] == adapters.TitleSegment && i == len(names)-2 {
			return true
		}
		if err != nil || !fi.IsDir() {
			return false
		}
	}
	_, err := fsys.Lstat(filepath.Join(dir, names[len(names)-1]))
	return errors.Is(err, fs.ErrNotExist)
}

// cachedGame is a file Eden and its forks keep of a game of their list: its
// icon, its name or what it holds.
// [HYPOTHÈSE : names of yuzu, kept by its forks; a fork that keeps none only
// waits for the first launch of the game.]
var cachedGame = regexp.MustCompile(`^([0-9A-Fa-f]{16})\.(jpeg|appname\.txt|pv\.txt)$`)

// switchGames returns the TitleIDs of the games that Eden or one of its forks
// shows on this device: its list of games, or a game its log saw start.
func switchGames(root string, env Env) map[string]bool {
	out := map[string]bool{}
	for id := range switchNames(root, env) {
		out[id] = true
	}
	files, err := regularFiles(env.FS, filepath.Join(root, filepath.FromSlash(path.Dir(switchGameList))))
	if err != nil {
		return out
	}
	for _, f := range files {
		if m := cachedGame.FindStringSubmatch(f); m != nil {
			if id := titleOf(m[1]); id != "" {
				out[id] = true
			}
		}
	}
	return out
}

// switchNandHere reports whether the settings of Eden or of a fork, when they
// are found, keep the saves under root: a folder left behind by a NAND moved
// elsewhere is not one the emulator reads.
func switchNandHere(root string, env Env) bool {
	base := filepath.Base(root)
	raw, ok := readSettings(env, filepath.Join(root, "config", "qt-config.ini"))
	for _, dir := range configHomes(root, env) {
		if ok {
			break
		}
		raw, ok = readSettings(env, filepath.Join(dir, base, "qt-config.ini"))
	}
	if !ok {
		return true
	}
	values := iniValues(raw)
	for _, key := range []string{"nand_directory", "save_directory"} {
		v := strings.ReplaceAll(values["data%20storage/"+key], `\\`, `\`)
		if v == "" || values["data%20storage/"+key+`\default`] == "true" {
			continue
		}
		if !samePath(env.FS, v, filepath.Join(root, "nand")) {
			return false
		}
	}
	return true
}

// configHomes are the folders where an emulator of Linux, or one that follows
// its rules on macOS (Eden and its forks), keeps its settings
// when they are not under root: next to its data in a Flatpak, else those of
// the player.
func configHomes(root string, env Env) []string {
	if filepath.Base(filepath.Dir(root)) == "data" {
		return []string{filepath.Join(filepath.Dir(filepath.Dir(root)), "config")}
	}
	if env.OS != "linux" && env.OS != "darwin" {
		return nil
	}
	var out []string
	if d := env.Getenv("XDG_CONFIG_HOME"); d != "" {
		out = append(out, d)
	}
	if d := env.Getenv("HOME"); d != "" {
		out = append(out, filepath.Join(d, ".config"))
	}
	return out
}

// samePath reports whether two paths name one folder.
func samePath(fsys savefs.FS, a, b string) bool {
	return strings.EqualFold(realPath(fsys, filepath.FromSlash(a)), realPath(fsys, b))
}

func readSettings(env Env, file string) ([]byte, bool) {
	raw, err := readBounded(env.FS, file, maxSettings)
	if env.refused != nil && errors.Is(err, fs.ErrPermission) {
		*env.refused = err
	}
	return raw, err == nil
}

// iniValues reads the values of an INI file, by "section/key" in lower case.
func iniValues(raw []byte) map[string]string {
	out := map[string]string{}
	section := ""
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, maxSettings+1)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), string(rune(0xFEFF))))
		if s, ok := strings.CutPrefix(line, "["); ok {
			section, _, _ = strings.Cut(s, "]")
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.ToLower(section+"/"+strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return out
}

// cardInSlot reports whether PCSX2 plays with the card title of its own
// folder: a card in no slot would never be read. An account that also has this
// card as a file does not tell which one is meant.
func cardInSlot(c *adapters.Catalog, a *adapters.Adapter, root, title string, env Env) bool {
	for i := range c.Adapters {
		if o := &c.Adapters[i]; o.ID != a.ID && o.System == a.System && env.Wanted[o.ID][title] {
			return false
		}
	}
	raw, ok := readSettings(env, filepath.Join(root, "inis", "PCSX2.ini"))
	if !ok {
		return false
	}
	values := iniValues(raw)
	if d := values["folders/memorycards"]; d != "" && d != "memcards" && !samePath(env.FS, d, filepath.Join(root, "memcards")) {
		return false
	}
	for _, slot := range []string{"slot1", "slot2"} {
		if values["memorycards/"+slot+"_enable"] == "true" && values["memorycards/"+slot+"_filename"] == title {
			return true
		}
	}
	return false
}

// gciRegions gives, by the country in the code of a game, the folder where
// Dolphin keeps the cards of its region. A country absent here has no certain
// region.
var gciRegions = map[byte]string{
	'E': "USA", 'J': "JAP",
	'P': "EUR", 'D': "EUR", 'F': "EUR", 'S': "EUR", 'I': "EUR", 'H': "EUR", 'U': "EUR", 'X': "EUR", 'Y': "EUR",
}

// addVacantGCI adds the place of the GCI file of each game wanted: the card of
// its region that Dolphin keeps as a folder. The file names itself, in its
// header: until the Version is there, File is a name that no emulator gives
// and that detection never reads.
func addVacantGCI(emu *Emulator, rootEnd string, env Env) {
	a := emu.Adapter
	if len(env.Wanted[a.ID]) == 0 || !env.FS.Native() {
		return
	}
	card := gciCard(emu.Root, a.SaveLayout, env)
	if card == "" {
		return
	}
	for title := range env.Wanted[a.ID] {
		if !a.MatchTitle(title) || slices.ContainsFunc(emu.Saves, func(s Save) bool { return s.TitleID == title }) {
			continue
		}
		region := gciRegions[title[3]]
		dir := filepath.Join(emu.Root, filepath.FromSlash(a.SaveLayout), region)
		if region == "" || !isDir(env.FS, dir) || scope.Denied(path.Join(rootEnd, a.SaveLayout, region, card)) {
			continue
		}
		dir = filepath.Join(dir, card)
		if _, err := env.FS.Lstat(dir); !errors.Is(err, fs.ErrNotExist) && !isDir(env.FS, dir) {
			continue // a file, or a link that leads nowhere
		}
		emu.Saves = append(emu.Saves, Save{
			ProfileID: adapters.DeviceProfile, TitleID: title, Dir: dir, File: ".syncsave-" + title, Vacant: true, Key: deviceKey(a, title),
		})
	}
	sortFileSaves(emu.Saves)
}

// Devices of a card slot in Dolphin.ini. A slot A that is not set is a folder
// of GCI files, the default of Dolphin.
const (
	slotGCIFolder = "8"
	slotADefault  = slotGCIFolder
)

// gciCard returns the folder of the card Dolphin keeps as GCI files, "" when
// its settings are not found, or name a card in one file or another folder.
func gciCard(root, layout string, env Env) string {
	raw, ok := readSettings(env, filepath.Join(root, "Config", "Dolphin.ini"))
	for _, dir := range configHomes(root, env) {
		if ok {
			break
		}
		raw, ok = readSettings(env, filepath.Join(dir, "dolphin-emu", "Dolphin.ini"))
	}
	if !ok {
		return ""
	}
	values := iniValues(raw)
	a, set := values["core/slota"]
	if !set {
		a = slotADefault
		// An old Dolphin kept its cards in one file unless told otherwise.
		if files, err := regularFiles(env.FS, filepath.Join(root, filepath.FromSlash(layout))); err != nil ||
			slices.ContainsFunc(files, func(f string) bool { return strings.EqualFold(filepath.Ext(f), ".raw") }) {
			return ""
		}
	}
	for i, slot := range []string{a, values["core/slotb"]} {
		if slot != slotGCIFolder {
			continue
		}
		if values["core/"+[]string{"gcifolderapath", "gcifolderbpath"}[i]] != "" {
			return ""
		}
		return gciCards[i]
	}
	return ""
}

// ErrNotGCI: the bytes are not one save of a GameCube game, or its name is not
// one that every system writes the same.
var ErrNotGCI = errors.New("detect: not a GCI file that can be named")

// gciPlainName is the part of the names inside GCI files that Dolphin copies
// as it is in the name of the file: it escapes the other characters, and "__".
var gciPlainName = regexp.MustCompile(`^[ !#$&'()+,\-.0-9;=@A-Z\[\]^_` + "`" + `a-z{}~]{1,32}$`)

// GCIFile returns the game of a GCI file and the name Dolphin gives to the
// file, both read in its header: game code, maker code and internal name. size
// is the size of the whole file, header its beginning.
func GCIFile(header []byte, size int64) (title, name string, err error) {
	if len(header) < gciHeader {
		return "", "", ErrNotGCI
	}
	blocks := int64(header[0x38])<<8 | int64(header[0x39])
	internal, _, _ := bytes.Cut(header[0x08:0x28], []byte{0})
	if blocks == 0 || size != gciHeader+blocks*0x2000 || !gciPlainName.Match(internal) || bytes.Contains(internal, []byte("__")) {
		return "", "", ErrNotGCI
	}
	name = string(header[4:6]) + "-" + string(header[:4]) + "-" + string(internal) + ".gci"
	title, ok := gciTitle(name)
	if !ok {
		return "", "", ErrNotGCI
	}
	return title, name, nil
}

// GCIPresent reports whether a card of the region folder that holds cardDir
// has a file of the game title.
func GCIPresent(fsys savefs.FS, cardDir, title string) (bool, error) {
	fsys = savefs.Or(fsys)
	for _, card := range gciCards {
		names, err := regularFiles(fsys, filepath.Join(filepath.Dir(cardDir), card))
		if err != nil {
			return false, err
		}
		for _, name := range names {
			if t, ok := gciTitle(name); ok && t == title {
				return true, nil
			}
		}
	}
	return false, nil
}
