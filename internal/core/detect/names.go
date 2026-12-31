package detect

import (
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// The names of the games, read on the device itself so that the player is
// never asked to name a game from its id. They come from what the emulator
// already wrote: the save (Dolphin), the list of games or the log (Eden and
// its forks), a file of the save (foldernames.go), the name of the save file, which is the one of the ROM
// (RetroArch, melonDS). They only name a Game: they never identify it, bind
// it or hold it (AD-08), so a file that is absent, unreadable or of another
// format simply gives no name. Nothing read here is ever sent (INV-1, INV-2).
const (
	// switchGameList is the list of games kept by Lichii, under its root.
	switchGameList = "cache/game_list/scan.v1"
	// switchLogs is the folder of the logs of Eden and its forks.
	switchLogs = "log"
	// maxGameList and maxLog bound what is read of each file; the log names a
	// game when it starts, so its beginning is enough.
	maxGameList = 32 << 20
	maxLog      = 1 << 20
	// maxQtString bounds a string of the list of games, in bytes.
	maxQtString = 2048
	// gciHeader is the size of the header of a GCI file, gciComment the place
	// in it of the offset of the comment, whose first gciTitleLen bytes are
	// the name of the game.
	gciHeader   = 0x40
	gciComment  = 0x3c
	gciTitleLen = 32
)

var (
	// bootLine is the line Eden and its forks log when a game starts.
	bootLine = regexp.MustCompile(`(?m)Booting game: ([0-9A-Fa-f]{16}) \| ([^\r\n]+) \| [^|\r\n]*\r?$`)
	// bitness is what that line adds to the name.
	bitness = regexp.MustCompile(`\s*\((?:32|64)-bit\)$`)
	// bracketID is a title id in the name of a dumped game.
	bracketID = regexp.MustCompile(`\[([0-9A-Fa-f]{16})\]`)
	// fileKind is the kind of file that follows a name in the list of games
	// (NSP, XCI, NUP...).
	fileKind = regexp.MustCompile(`^[A-Z0-9]{2,5}$`)
	// dumpTags are the tags after the name of a ROM, and what tools add behind
	// them: "Quest (Europe) (Rev 1)_patched".
	dumpTags = regexp.MustCompile(`\s*[(\[][^()\[\]]*[)\]].*$`)
)

// NameCache keeps the names read in the files of an emulator while they do
// not change, so that a detection does not read a log again. Its size and
// date only tell whether to read a file again to name games: no decision on
// a save ever depends on them (INV-6). The zero value is ready to use.
type NameCache struct {
	mu    sync.Mutex
	files map[string]namedFile
	// zips are the ROMs found in archives (vacant_retroarch.go).
	zips map[string]zippedROM
}

type namedFile struct {
	size  int64
	mod   time.Time
	names map[string]string
}

// read returns what parse finds in the first limit bytes of a regular file,
// nil when it cannot be read.
func (c *NameCache) read(fsys savefs.FS, file string, limit int64, parse func([]byte) map[string]string) map[string]string {
	info, err := fsys.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if kept, ok := c.files[file]; ok && kept.size == info.Size() && kept.mod.Equal(info.ModTime()) {
		return kept.names
	}
	r, err := fsys.Open(file)
	if err != nil {
		return nil
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return nil
	}
	if c.files == nil {
		c.files = map[string]namedFile{}
	}
	names := parse(data)
	c.files[file] = namedFile{size: info.Size(), mod: info.ModTime(), names: names}
	return names
}

// nameSaves gives each Save the name its emulator, or another emulator of the
// same game on this device, keeps of it.
func nameSaves(emus []Emulator, env Env) {
	type game struct{ system, title string }
	known := map[game]string{}
	for i := range emus {
		emu := &emus[i]
		a := emu.Adapter
		var listed map[string]string
		// The folders authorised on Android are read through a provider, one
		// call per file: the logs are left there.
		if a.KeyFamily == adapters.KeyFamilySwitchTitleID && len(emu.Saves) > 0 && env.FS.Native() {
			listed = switchNames(emu.Root, env)
		}
		if a.System == systemN3DS && len(emu.Saves) > 0 && env.FS.Native() {
			listed = n3dsNames(emu.Root, env)
		}
		for j := range emu.Saves {
			s := &emu.Saves[j]
			var name string
			switch {
			case a.KeyFamily == adapters.KeyFamilySwitchTitleID, a.System == systemN3DS:
				name = listed[s.TitleID]
			case a.TranslationStrategy == adapters.StrategyDolphinGCI:
				name = gciGameName(env, filepath.Join(s.Dir, s.File))
			case a.KeyFamily == adapters.KeyFamilyROMHash && s.File != "":
				name = fileGameName(s.File)
			case a.TranslationStrategy == adapters.StrategyTitleFolder && a.KeyFamily == adapters.KeyFamilyDiscSerial && !s.Vacant:
				name = folderGameName(env, s.Dir)
			}
			if name = strings.TrimSpace(name); !adapters.ValidGameName(name) {
				continue
			}
			s.Name = name
			if k := (game{a.System, s.TitleID}); known[k] == "" {
				known[k] = name
			}
		}
	}
	for i := range emus {
		for j := range emus[i].Saves {
			if s := &emus[i].Saves[j]; s.Name == "" {
				s.Name = known[game{emus[i].Adapter.System, s.TitleID}]
			}
		}
	}
}

// switchNames reads the names Eden or one of its forks keeps under its root,
// by TitleID in upper case. The list of games wins over the logs.
func switchNames(root string, env Env) map[string]string {
	out := map[string]string{}
	add := func(names map[string]string) {
		for id, name := range names {
			if out[id] == "" {
				out[id] = name
			}
		}
	}
	add(env.Names.read(env.FS, filepath.Join(root, filepath.FromSlash(switchGameList)), maxGameList, gameListNames))
	logs := filepath.Join(root, switchLogs)
	files, err := regularFiles(env.FS, logs)
	if err != nil {
		return out
	}
	for _, f := range files {
		if strings.EqualFold(path.Ext(f), ".txt") {
			add(env.Names.read(env.FS, filepath.Join(logs, f), maxLog, logNames))
		}
	}
	return out
}

// logNames reads the games a log saw start.
func logNames(data []byte) map[string]string {
	out := map[string]string{}
	for _, m := range bootLine.FindAllSubmatch(data, -1) {
		if id := titleOf(string(m[1])); id != "" {
			out[id] = bitness.ReplaceAllString(strings.TrimSpace(string(m[2])), "")
		}
	}
	return out
}

// gameListNames reads the games of a list written by Qt. Its format is
// private to the emulator and changes with it, so nothing of it is assumed
// but the run that names a game: the path of its file, its name, the kind of
// its file, three strings in a row. The TitleID is just before, or, when it
// is not known there, in the name of the file.
func gameListNames(data []byte) map[string]string {
	out := map[string]string{}
	const before = 12 // the TitleID, 8 bytes, then a 4-byte mark
	for i := before; i+4 <= len(data); i++ {
		file, end, ok := qtString(data, i)
		if !ok || !strings.Contains(file, "/") {
			continue
		}
		name, end, ok := qtString(data, end)
		if !ok {
			continue
		}
		kind, end, ok := qtString(data, end)
		if !ok || !fileKind.MatchString(kind) {
			continue
		}
		id := titleOf(fmt.Sprintf("%016X", binary.BigEndian.Uint64(data[i-before:])))
		if id == "" {
			if m := bracketID.FindStringSubmatch(path.Base(file)); m != nil {
				id = titleOf(m[1])
			}
		}
		if id != "" && out[id] == "" {
			out[id] = name
		}
		i = end - 1
	}
	return out
}

// qtString reads a string of Qt at i, its length in bytes then UTF-16, both
// big endian, and returns where it ends; false when there is none.
func qtString(data []byte, i int) (string, int, bool) {
	if i+4 > len(data) {
		return "", 0, false
	}
	n := int(binary.BigEndian.Uint32(data[i:]))
	if n < 2 || n > maxQtString || n%2 != 0 || i+4+n > len(data) {
		return "", 0, false
	}
	units := make([]uint16, n/2)
	for k := range units {
		units[k] = binary.BigEndian.Uint16(data[i+4+2*k:])
	}
	runes := utf16.Decode(units)
	for _, r := range runes {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return "", 0, false
		}
	}
	return string(runes), i + 4 + n, true
}

// titleOf returns the TitleID of a game in upper case, "" when id is not one:
// the ids of games start with 0, the null one names none.
func titleOf(id string) string {
	id = strings.ToUpper(id)
	if !strings.HasPrefix(id, "0") || strings.Trim(id, "0") == "" {
		return ""
	}
	return id
}

// gciGameName reads the name of the game at the start of the comment of a GCI
// file. A name that is not plain ASCII is left out: its encoding depends on
// the region of the game.
func gciGameName(env Env, file string) string {
	return env.Names.read(env.FS, file, gciHeader+1<<16, func(data []byte) map[string]string {
		if len(data) < gciHeader {
			return nil
		}
		at := gciHeader + int64(binary.BigEndian.Uint32(data[gciComment:]))
		if at+gciTitleLen > int64(len(data)) {
			return nil
		}
		title, _, _ := strings.Cut(string(data[at:at+gciTitleLen]), "\x00")
		if strings.ContainsFunc(title, func(r rune) bool { return r < ' ' || r > '~' }) {
			return nil
		}
		return map[string]string{"": title}
	})[""]
}

// fileGameName is the name of a save file, which its emulator takes from the
// ROM, without its extension nor the tags of a dump.
func fileGameName(file string) string {
	base := strings.TrimSuffix(file, path.Ext(file))
	if name := dumpTags.ReplaceAllString(base, ""); strings.TrimSpace(name) != "" {
		return name
	}
	return base
}
