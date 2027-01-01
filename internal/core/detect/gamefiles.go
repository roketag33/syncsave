package detect

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// The file of each game the player has, for the shelf: what an emulator is told
// to open, and where the picture of the game is. It is looked for where the
// settings and the lists of the emulator say, by what the file itself tells
// (the code of a disc, a title id that is never encrypted), or by the title id
// that its name or the list of the emulator gives. Two files for one game give
// none: nothing tells which one the player opens.
//
// A game file is never read whole: a few hundred bytes at fixed places. Its
// path never leaves the device and is never logged (INV-1, INV-2).

const (
	// maxCemuList bounds the list of games of Cemu.
	maxCemuList = 8 << 20
	// gameFilesMax bounds the game files looked into in one pass, and
	// gameFilesTime its time: the next one goes on from there.
	gameFilesMax  = 4000
	gameFilesTime = 3 * time.Second
)

// ErrGameFilesUnfinished: the pass was cut short. What it found is left out,
// since another copy of a game may be among the rest.
var ErrGameFilesUnfinished = errors.New("detect: the game files are not all read yet")

// GameFile is what an emulator opens to play a game.
type GameFile struct {
	// File is the path of the game: a file, or the folder of a disc.
	File string
	// Core is, for RetroArch, the file of the core that makes its save.
	Core string
}

// GameFiles finds the game files, and keeps what it read of each while the file
// does not change. The zero value is ready to use.
type GameFiles struct {
	mu    sync.Mutex
	ids   map[string]fileID
	lists map[string]listedGames
	// read counts the files looked into in the pass in progress, and until is
	// when it ends.
	read  int
	until time.Time
}

type fileID struct {
	size int64
	mod  time.Time
	id   string
}

type listedGames struct {
	size  int64
	mod   time.Time
	games map[string]listedGame
}

// listedGame is a game of the list of Lichii: its file ("" when several are),
// and where its picture is in the list.
type listedGame struct {
	file      string
	icon, len int64
}

// Find returns the game files of the saves of emu, by title id.
func (c *GameFiles) Find(emu Emulator, env Env) (map[string]GameFile, error) {
	env.FS = savefs.Or(env.FS)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read, c.until = 0, time.Now().Add(gameFilesTime)
	a := emu.Adapter
	out := map[string]GameFile{}
	if a.KeyFamily == adapters.KeyFamilyROMHash {
		for _, s := range emu.Saves {
			// How the name of a save goes with a ROM in an archive depends on how
			// the archive is opened.
			if s.ROM == "" || s.ROMArchived || a.InRetroArch() && s.Core == "" {
				continue
			}
			if _, twice := out[s.TitleID]; twice {
				out[s.TitleID] = GameFile{}
				continue
			}
			out[s.TitleID] = GameFile{File: s.ROM, Core: s.Core}
		}
		maps.DeleteFunc(out, func(_ string, g GameFile) bool { return g.File == "" })
		return out, nil
	}
	if a.InRetroArch() {
		return out, nil
	}
	var byID map[string]string
	var err error
	idOf := func(title string) string { return title }
	switch a.ID {
	case "dolphin-gc", "dolphin-wii":
		byID, err = c.discs(emu.Root, a.System == "wii", env)
	case "ppsspp":
		byID, err = c.pspDiscs(emu.Root, env)
		idOf = func(title string) string { return title[:min(len(title), 9)] }
	case "azahar":
		byID, err = c.n3dsFiles(emu.Root, env)
	case "cemu":
		byID = c.cemuGames(emu.Root, env)
		idOf = strings.ToLower
	case "rpcs3":
		byID = rpcs3Games(emu.Root, env)
		idOf = func(title string) string { return title[:min(len(title), 9)] }
	case "eden", "lichii", "ryujinx":
		byID = c.switchFiles(emu.Root, a, env)
	}
	if err != nil {
		return nil, err
	}
	for _, s := range emu.Saves {
		if file := byID[idOf(s.TitleID)]; file != "" {
			out[s.TitleID] = GameFile{File: file}
		}
	}
	return out, nil
}

// only collects the files by id, "" for an id that several files have.
type only map[string]string

func (o only) add(id, file string) {
	if id == "" {
		return
	}
	if had, ok := o[id]; ok && had != file {
		file = ""
	}
	o[id] = file
}

// idOf returns what parse reads in a game file, "" when it is none.
func (c *GameFiles) idOf(env Env, file string, parse func(io.ReaderAt) string) (string, error) {
	info, err := env.FS.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil
	}
	if kept, ok := c.ids[file]; ok && kept.size == info.Size() && kept.mod.Equal(info.ModTime()) {
		return kept.id, nil
	}
	if c.read++; c.read > gameFilesMax || time.Now().After(c.until) {
		return "", ErrGameFilesUnfinished
	}
	r, err := env.FS.Open(file)
	if err != nil {
		return "", nil
	}
	defer r.Close()
	at, ok := r.(io.ReaderAt)
	if !ok {
		return "", nil
	}
	id := parse(at)
	if c.ids == nil {
		c.ids = map[string]fileID{}
	}
	c.ids[file] = fileID{size: info.Size(), mod: info.ModTime(), id: id}
	return id, nil
}

// inFolders reads the id of each file of the folders with one of the
// extensions.
func (c *GameFiles) inFolders(env Env, folders, exts []string, parse func(io.ReaderAt) string) (only, error) {
	out, seen := only{}, map[string]bool{}
	for _, dir := range folders {
		if dir = hostFolder(env.FS, dir); dir == "" {
			continue
		}
		for _, files := range indexContent(env.FS, dir) {
			for _, file := range files {
				if real := realPath(env.FS, file); seen[real] || !hasExt(file, exts) {
					continue
				} else {
					seen[real] = true
				}
				id, err := c.idOf(env, file, parse)
				if err != nil {
					return nil, err
				}
				out.add(id, file)
			}
		}
	}
	return out, nil
}

// settingsOf reads the settings of an emulator, under its root or, on a system
// that keeps them apart, in the folder name of configHomes.
func settingsOf(root, inRoot, name, file string, env Env) map[string]string {
	raw, ok := readSettings(env, filepath.Join(root, filepath.FromSlash(inRoot), file))
	for _, dir := range configHomes(root, env) {
		if ok {
			break
		}
		raw, ok = readSettings(env, filepath.Join(dir, name, file))
	}
	if !ok {
		return nil
	}
	return iniValues(raw)
}

// discs are the discs of Dolphin in the folders of its list, by the six
// characters of their code, or, for the Wii, by the four first ones in hex. A
// game of two discs starts by the first.
func (c *GameFiles) discs(root string, wii bool, env Env) (only, error) {
	values := settingsOf(root, "Config", "dolphin-emu", "Dolphin.ini", env)
	var folders []string
	for i := range 64 {
		if v := values["general/isopath"+strconv.Itoa(i)]; v != "" {
			folders = append(folders, v)
		}
	}
	found, err := c.inFolders(env, folders, []string{".iso", ".gcm", ".rvz", ".wia", ".wbfs", ".ciso"}, discID)
	if err != nil {
		return nil, err
	}
	out := only{}
	for id, file := range found {
		code, isWii := strings.CutPrefix(id, "wii:")
		if isWii == wii {
			if wii {
				code = hex.EncodeToString([]byte(code[:4]))
			}
			if file == "" {
				out[code] = ""
			} else {
				out.add(code, file)
			}
		}
	}
	return out, nil
}

var discCode = regexp.MustCompile(`^[0-9A-Z]{6}$`)

// discID reads the code of the first disc of a game, with "wii:" before it for
// the Wii: the header of a disc, at the start of an image, or where each
// container keeps it (docs/WiaAndRvz.md, DiscIO/WbfsBlob.cpp and
// DiscIO/CISOBlob.h of Dolphin).
func discID(r io.ReaderAt) string {
	head := make([]byte, 16)
	if _, err := r.ReadAt(head, 0); err != nil {
		return ""
	}
	off := int64(0)
	switch string(head[:4]) {
	case "WIA\x01", "RVZ\x01":
		off = 0x58
	case "WBFS":
		if head[8] < 9 || head[8] > 16 {
			return ""
		}
		off = 1 << head[8]
	case "CISO":
		off = 0x8000
	}
	h := make([]byte, 0x20)
	if _, err := r.ReadAt(h, off); err != nil || !discCode.Match(h[:6]) || h[6] != 0 {
		return ""
	}
	switch {
	case binary.BigEndian.Uint32(h[0x18:]) == 0x5D1C9EA3:
		return "wii:" + string(h[:6])
	case binary.BigEndian.Uint32(h[0x1C:]) == 0xC2339F3D:
		return string(h[:6])
	}
	return ""
}

// pspDiscs are the discs of the folder PPSSPP opened last and of its recent
// games, by their code.
func (c *GameFiles) pspDiscs(root string, env Env) (only, error) {
	raw, ok := readSettings(env, filepath.Join(root, "PSP", "SYSTEM", "ppsspp.ini"))
	if !ok {
		return nil, nil
	}
	values := iniValues(raw)
	folders := []string{values["general/currentdirectory"]}
	for i := range 64 {
		if v := values["recent/filename"+strconv.Itoa(i)]; v != "" {
			folders = append(folders, filepath.Dir(filepath.FromSlash(v)))
		}
	}
	return c.inFolders(env, folders, []string{".iso"}, pspDiscID)
}

var pspCode = regexp.MustCompile(`^([A-Z]{4})-([0-9]{5})\|`)

// pspDiscID reads the code of a PSP disc in UMD_DATA.BIN, a file of the first
// folder of the disc (ECMA-119, 8.4 and 9.1): "ULUS-10336|...".
func pspDiscID(r io.ReaderAt) string {
	const sector = 2048
	at := func(n uint32) []byte {
		b := make([]byte, sector)
		if _, err := r.ReadAt(b, int64(n)*sector); err != nil {
			return nil
		}
		return b
	}
	volume := at(16)
	if volume == nil || string(volume[:6]) != "\x01CD001" {
		return ""
	}
	first, size := binary.LittleEndian.Uint32(volume[156+2:]), binary.LittleEndian.Uint32(volume[156+10:])
	for i := range min(size/sector, 8) {
		dir := at(first + i)
		for len(dir) > 33 {
			n, name := int(dir[0]), int(dir[32])
			if n < 33+name || n > len(dir) {
				break
			}
			if bytes.HasPrefix(dir[33:33+name], []byte("UMD_DATA.BIN")) {
				if m := pspCode.FindSubmatch(at(binary.LittleEndian.Uint32(dir[2:]))); m != nil {
					return string(m[1]) + string(m[2])
				}
				return ""
			}
			dir = dir[n:]
		}
	}
	return ""
}

// n3dsFiles are the game files of the folders of Azahar, by the low half of
// their title id.
func (c *GameFiles) n3dsFiles(root string, env Env) (only, error) {
	values := settingsOf(root, "config", "azahar-emu", "qt-config.ini", env)
	return c.inFolders(env, gameDirs(values), []string{".3ds", ".cci", ".cxi"}, func(r io.ReaderAt) string {
		id, err := gameicon.N3DSTitle(r)
		if err != nil || id>>32 != 0x00040000 {
			return ""
		}
		return fmt.Sprintf("%08x", uint32(id))
	})
}

// gameDirs are the folders of games in the settings of an emulator born from
// Citra or yuzu (UI, Paths\gamedirs\1\path).
func gameDirs(values map[string]string) []string {
	var out []string
	for k, v := range values {
		if strings.Contains(k, `gamedirs\`) && strings.HasSuffix(k, `\path`) && v != "" {
			out = append(out, strings.ReplaceAll(v, `\\`, `\`))
		}
	}
	slices.Sort(out)
	return out
}

// cemuGames are the games of the list Cemu keeps (title_list_cache.xml,
// Cafe/TitleList/TitleList.cpp), by the low half of their title id. A title
// inside an archive of several is left out.
func (c *GameFiles) cemuGames(root string, env Env) only {
	raw, err := readBounded(env.FS, filepath.Join(root, "title_list_cache.xml"), maxCemuList)
	if err != nil {
		return nil
	}
	var list struct {
		Titles []struct {
			ID   string `xml:"titleId,attr"`
			Path string `xml:"path"`
			Sub  string `xml:"sub_path"`
		} `xml:"title"`
	}
	if xml.Unmarshal(raw, &list) != nil {
		return nil
	}
	out := only{}
	for _, t := range list.Titles {
		id, game := strings.CutPrefix(strings.ToLower(t.ID), "00050000")
		if !game || len(id) != 8 {
			continue
		}
		file := filepath.Clean(filepath.FromSlash(t.Path))
		if t.Sub != "" || !filepath.IsAbs(file) || !exists(env.FS, file) {
			file = ""
		}
		out.add(id, file)
	}
	return out
}

var rpcs3Game = regexp.MustCompile(`^"?([A-Z]{4}[0-9]{5})"?:\s*(.+?)\s*$`)

// rpcs3Games are the discs RPCS3 knows, by their code (games.yml,
// Emu/games_config.cpp): one "code: path" a line.
func rpcs3Games(root string, env Env) only {
	out := only{}
	for _, file := range []string{filepath.Join(root, "config", "games.yml"), filepath.Join(root, "games.yml")} {
		raw, ok := readSettings(env, file)
		if !ok {
			continue
		}
		for line := range strings.Lines(string(raw)) {
			m := rpcs3Game.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil {
				continue
			}
			p := m[2]
			if strings.HasPrefix(p, `"`) {
				var err error
				if p, err = strconv.Unquote(p); err != nil {
					continue
				}
			} else {
				p = strings.Trim(p, "'")
			}
			if p = filepath.Clean(filepath.FromSlash(p)); filepath.IsAbs(p) && exists(env.FS, p) {
				out.add(m[1], p)
			}
		}
		break
	}
	return out
}

// switchFiles are the games of the list of Lichii, and the files of the folders
// of Eden, of Lichii and of Ryujinx that have the title id of the game in their
// name, as dumps do. The content itself is encrypted: it is not looked into.
func (c *GameFiles) switchFiles(root string, a *adapters.Adapter, env Env) only {
	out := only{}
	var folders []string
	if a.ID == "ryujinx" {
		raw, _ := readSettings(env, filepath.Join(root, "Config.json"))
		var conf struct {
			Dirs []string `json:"game_dirs"`
		}
		_ = json.Unmarshal(raw, &conf)
		folders = conf.Dirs
	} else {
		folders = gameDirs(settingsOf(root, "config", a.ID, "qt-config.ini", env))
	}
	for id, g := range c.listed(root, env) {
		if g.file == "" || isRegular(env.FS, g.file) {
			out[id] = g.file
		}
	}
	for _, dir := range folders {
		if dir = hostFolder(env.FS, dir); dir == "" {
			continue
		}
		for _, files := range indexContent(env.FS, dir) {
			for _, file := range files {
				if m := bracketID.FindStringSubmatch(filepath.Base(file)); m != nil && hasExt(file, []string{".nsp", ".xci"}) {
					// The id of an update or of an addition is another one.
					out.add(titleOf(m[1]), file)
				}
			}
		}
	}
	return out
}

// listed reads the list of games of Lichii under root, by title id; nil when
// there is none.
func (c *GameFiles) listed(root string, env Env) map[string]listedGame {
	file := filepath.Join(root, filepath.FromSlash(switchGameList))
	info, err := env.FS.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if kept, ok := c.lists[file]; ok && kept.size == info.Size() && kept.mod.Equal(info.ModTime()) {
		return kept.games
	}
	raw, err := readBounded(env.FS, file, maxGameList)
	if err != nil {
		return nil
	}
	games := listRows(raw)
	if c.lists == nil {
		c.lists = map[string]listedGames{}
	}
	c.lists[file] = listedGames{size: info.Size(), mod: info.ModTime(), games: games}
	return games
}

// listRows finds the rows of the list of Lichii (qt_common/game_list/
// scan_cache.h): the path of the file, its name, the kind of file, three more
// strings, the picture, the configuration, then the title id. A run of bytes
// that is not such a row is stepped over.
func listRows(data []byte) map[string]listedGame {
	out := map[string]listedGame{}
	// blob skips a string or an array of bytes: its length, all bits set for
	// none, then its bytes.
	blob := func(i, most int) (from, size, end int, ok bool) {
		if i+4 > len(data) {
			return 0, 0, 0, false
		}
		n := binary.BigEndian.Uint32(data[i:])
		if n == 0xFFFFFFFF {
			n = 0
		}
		if n > uint32(most) || int(n) > len(data)-i-4 {
			return 0, 0, 0, false
		}
		return i + 4, int(n), i + 4 + int(n), true
	}
	for i := 0; i+4 <= len(data); i++ {
		file, end, ok := qtString(data, i)
		if !ok || !strings.Contains(file, "/") {
			continue
		}
		if _, end, ok = qtString(data, end); !ok {
			continue
		}
		kind, end, ok := qtString(data, end)
		if !ok || !fileKind.MatchString(kind) {
			continue
		}
		for range 3 {
			if ok {
				_, _, end, ok = blob(end, 1<<16)
			}
		}
		if !ok {
			continue
		}
		icon, size, end, ok := blob(end, gameicon.MaxFile)
		if !ok {
			continue
		}
		if _, _, end, ok = blob(end, 1<<20); !ok || end+8 > len(data) {
			continue
		}
		id := titleOf(fmt.Sprintf("%016X", binary.BigEndian.Uint64(data[end:])))
		if id == "" {
			continue
		}
		g := listedGame{file: filepath.Clean(filepath.FromSlash(file)), icon: int64(icon), len: int64(size)}
		if !filepath.IsAbs(g.file) {
			g.file = ""
		}
		if had, twice := out[id]; twice && had.file != g.file {
			g.file = ""
		}
		out[id] = g
		i = end - 1
	}
	return out
}

func exists(fsys savefs.FS, p string) bool {
	_, err := fsys.Stat(p)
	return err == nil
}

// Picture is a place that may hold the picture of a game: a file, or the part
// of it from Off, of Len bytes when Len is not 0.
type Picture struct {
	Path     string
	Off, Len int64
	// Cover: the front of a box, and not an icon.
	Cover bool
	read  func(io.ReaderAt, []byte) (pic, error)
	whole bool
}

// Pictures are the places of the picture of a game on this device, the best
// one first. Nothing is read but the list of the emulator.
func (c *GameFiles) Pictures(emu Emulator, s Save, g GameFile, env Env) []Picture {
	env.FS = savefs.Or(env.FS)
	var out []Picture
	add := func(p string, read func(io.ReaderAt) (pic, error)) {
		out = append(out, Picture{Path: p, read: func(r io.ReaderAt, _ []byte) (pic, error) { return read(r) }})
	}
	whole := func(p string, read func([]byte) (pic, error)) {
		out = append(out, Picture{Path: p, whole: true, read: func(_ io.ReaderAt, b []byte) (pic, error) { return read(b) }})
	}
	save := filepath.Join(s.Dir, s.File)
	switch emu.Adapter.System {
	case "nds":
		if g.File == "" && s.ROM != "" && !s.ROMArchived {
			g.File = s.ROM
		}
		if g.File != "" {
			add(g.File, gameicon.NDS)
		}
	case systemN3DS:
		if g.File != "" {
			add(g.File, gameicon.N3DS)
		}
	case "gc":
		if !s.Vacant && emu.Adapter.TranslationStrategy == adapters.StrategyDolphinGCI {
			add(save, gameicon.GCI)
		}
	case "psx":
		if !s.Vacant && s.File != "" {
			add(save, gameicon.PS1Card)
		}
	case "wii":
		add(filepath.Join(s.Dir, "banner.bin"), gameicon.WiiBanner)
	case "psp", "ps3":
		whole(filepath.Join(s.Dir, "ICON0.PNG"), gameicon.PNG)
	case "wiiu":
		whole(filepath.Join(s.Dir, "meta", "iconTex.tga"), gameicon.TGA)
	case "switch":
		if emu.Adapter.TranslationStrategy != adapters.StrategyEdenProfileUUID {
			break
		}
		c.mu.Lock()
		if g := c.listed(emu.Root, env)[s.TitleID]; g.len > 0 {
			whole(filepath.Join(emu.Root, filepath.FromSlash(switchGameList)), gameicon.JPEG)
			out[len(out)-1].Off, out[len(out)-1].Len = g.icon, g.len
		}
		c.mu.Unlock()
		cache := filepath.Join(emu.Root, filepath.FromSlash(path.Dir(switchGameList)))
		whole(filepath.Join(cache, s.TitleID+".jpeg"), gameicon.JPEG)
	}
	return out
}

// Load reads a picture as a PNG; gameicon.ErrNone when the place holds none.
func (p Picture) Load(fsys savefs.FS) ([]byte, error) {
	fsys = savefs.Or(fsys)
	info, err := fsys.Stat(p.Path)
	open, most, side := fsys.Open, int64(gameicon.MaxFile), gameicon.MaxSide
	if p.Cover {
		if !plain(fsys, p.Path) {
			return nil, gameicon.ErrNone
		}
		info, err = fsys.Lstat(p.Path)
		open = func(name string) (io.ReadCloser, error) { return fsys.OpenSame(name, info) }
		most, side = gameicon.MaxCoverFile, gameicon.MaxCoverSide
	}
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, gameicon.ErrNone
		}
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, gameicon.ErrNone
	}
	r, err := open(p.Path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	at, ok := r.(io.ReaderAt)
	if !ok {
		return nil, gameicon.ErrNone
	}
	var data []byte
	if p.whole {
		size := p.Len
		if size == 0 {
			size = info.Size()
		}
		if size > most || p.Off < 0 || size < 0 {
			return nil, gameicon.ErrNone
		}
		if data, err = io.ReadAll(io.NewSectionReader(at, p.Off, size)); err != nil {
			return nil, err
		}
	}
	img, err := p.read(at, data)
	if err != nil {
		return nil, err
	}
	return gameicon.Encode(img, side)
}

// RootBeside returns the root that an emulator started from the folder dir
// uses, as far as detection tells: the data beside its executable, else the one
// of its system. "" when there is none.
func RootBeside(a *adapters.Adapter, dir string, env Env) string {
	env.FS, env.ManualRoots, env.Failed = savefs.Or(env.FS), nil, nil
	env.Programs = map[string]string{a.ID: dir}
	fr, _ := findRoot(a, env)
	return fr.root
}

// SameFolder reports whether two paths lead to one folder.
func SameFolder(fsys savefs.FS, a, b string) bool {
	return a != "" && b != "" && samePath(savefs.Or(fsys), a, b)
}

type pic = image.Image
