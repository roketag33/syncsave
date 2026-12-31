package detect

import (
	"bytes"
	"encoding/binary"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
)

// The names that the consoles whose saves are folders write in the save
// itself, for their own list of saves.

// maxSaveTitle bounds what is read of the file that names a save.
const maxSaveTitle = 1 << 20

// folderTitles are the files that name the game of a save folder, by their
// path in it, and how to read each one.
var folderTitles = []struct {
	file  string
	parse func([]byte) string
}{
	{"PARAM.SFO", sfoTitle},         // PlayStation Portable, PlayStation 3
	{"sce_sys/param.sfo", sfoTitle}, // PlayStation Vita, PlayStation 4
	{"banner.bin", wiiTitle},
	{"meta/meta.xml", wiiUTitle},
}

// folderGameName reads the name of the game in its save folder, "" when it
// holds none.
func folderGameName(env Env, dir string) string {
	for _, f := range folderTitles {
		names := env.Names.read(env.FS, filepath.Join(dir, filepath.FromSlash(f.file)), maxSaveTitle, func(data []byte) map[string]string {
			return map[string]string{"": f.parse(data)}
		})
		if name := strings.TrimSpace(names[""]); name != "" {
			return name
		}
	}
	return ""
}

// sfoTitle reads the TITLE of a PARAM.SFO: a header, the entries, their names,
// then their values, all little endian.
func sfoTitle(data []byte) string {
	const header, entry = 20, 16
	if len(data) < header || !bytes.HasPrefix(data, []byte("\x00PSF")) {
		return ""
	}
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(data[at:])) }
	keys, values, count := u32(8), u32(12), u32(16)
	for i := range min(count, 256) {
		at := header + i*entry
		if at+entry > len(data) {
			return ""
		}
		key := keys + int(binary.LittleEndian.Uint16(data[at:]))
		size, value := u32(at+4), values+u32(at+12)
		if key < 0 || key >= len(data) || size < 0 || value < 0 || value > len(data)-size {
			return ""
		}
		if name, _, _ := bytes.Cut(data[key:], []byte{0}); string(name) == "TITLE" {
			title, _, _ := strings.Cut(string(data[value:value+size]), "\x00")
			return oneLine(title)
		}
	}
	return ""
}

// wiiTitle reads the title of the banner of a Wii save, 32 characters of
// UTF-16 big endian after its header.
func wiiTitle(data []byte) string {
	const at, size = 0x20, 64
	if len(data) < at+size || !bytes.HasPrefix(data, []byte("WIBN")) {
		return ""
	}
	units := make([]uint16, 0, size/2)
	for i := at; i < at+size; i += 2 {
		u := binary.BigEndian.Uint16(data[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return oneLine(string(utf16.Decode(units)))
}

// longName is the English name of a game in the meta.xml of the Wii U.
var longName = regexp.MustCompile(`(?s)<longname_en[^>]*>(.*?)</longname_en>`)

func wiiUTitle(data []byte) string {
	m := longName.FindSubmatch(data)
	if m == nil {
		return ""
	}
	return oneLine(html.UnescapeString(string(m[1])))
}

// oneLine puts a title written on several lines on one.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
