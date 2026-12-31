package detect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The saves of the Nintendo 3DS hold no name of their game. The emulator knows
// the folders of the games: the header of each one tells its id, and its file
// has its name. Only the header is read, and nothing of it is sent (INV-2).

// systemN3DS is the system of these saves in the catalogue.
const systemN3DS = "n3ds"

// maxTitles bounds the games of which a detection reads the header.
const maxTitles = 500

var (
	// gameDir is a folder of games in the settings of Azahar and of those it
	// comes from, written by Qt as an array: Paths\gamedirs\1\path=D:/Games.
	gameDir = regexp.MustCompile(`(?im)^(?:Paths\\)?gamedirs\\\d+\\path=(.+?)\r?$`)
	n3dsROM = []string{".3ds", ".cci", ".cxi"}
)

// n3dsNames returns the names of the games in the folders that the settings of
// an emulator of the Nintendo 3DS name, by the id of their saves.
func n3dsNames(root string, env Env) map[string]string {
	raw, ok := readSettings(env, filepath.Join(root, "config", "qt-config.ini"))
	for _, dir := range configHomes(root, env) {
		if ok {
			break
		}
		raw, ok = readSettings(env, filepath.Join(dir, filepath.Base(root), "qt-config.ini"))
	}
	if !ok {
		return nil
	}
	out := map[string]string{}
	left := maxTitles
	for _, m := range gameDir.FindAllSubmatch(raw, -1) {
		dir := hostFolder(env.FS, filepath.FromSlash(strings.Trim(strings.ReplaceAll(string(m[1]), `\\`, `\`), `"`)))
		if dir == "" {
			continue // INSTALLED, SYSTEM: no folder of this device
		}
		index := indexContent(env.FS, dir)
		for _, base := range slices.Sorted(maps.Keys(index)) {
			for _, p := range index[base] {
				if left <= 0 || !slices.Contains(n3dsROM, strings.ToLower(path.Ext(p))) {
					continue
				}
				left--
				if id := env.Names.read(env.FS, p, 0x200, n3dsTitle)[""]; id != "" && out[id] == "" {
					out[id] = fileGameName(filepath.Base(p))
				}
			}
		}
	}
	return out
}

// n3dsTitle reads the id of a game in the header of its cartridge (NCSD) or of
// its program (NCCH): the lower half of its title id, which names its saves.
func n3dsTitle(data []byte) map[string]string {
	at := 0
	switch {
	case len(data) < 0x120:
		return nil
	case bytes.Equal(data[0x100:0x104], []byte("NCSD")):
		at = 0x108
	case bytes.Equal(data[0x100:0x104], []byte("NCCH")):
		at = 0x118
	default:
		return nil
	}
	id := binary.LittleEndian.Uint64(data[at:])
	if id>>32 != 0x00040000 {
		return nil // an update, a demo or a program of the system
	}
	return map[string]string{"": fmt.Sprintf("%08X", uint32(id))}
}
