package detect

import (
	"encoding/binary"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/roketag33/syncsave/internal/core/savefs"
)

// sfo writes a PARAM.SFO.
func sfo(entries ...[2]string) []byte {
	var index, keys, values []byte
	for _, e := range entries {
		var b [16]byte
		value := append([]byte(e[1]), 0)
		binary.LittleEndian.PutUint16(b[0:], uint16(len(keys)))
		binary.LittleEndian.PutUint16(b[2:], 0x0204)
		binary.LittleEndian.PutUint32(b[4:], uint32(len(value)))
		binary.LittleEndian.PutUint32(b[8:], uint32(len(value)))
		binary.LittleEndian.PutUint32(b[12:], uint32(len(values)))
		index, keys, values = append(index, b[:]...), append(append(keys, e[0]...), 0), append(values, value...)
	}
	head := make([]byte, 20)
	copy(head, "\x00PSF\x01\x01\x00\x00")
	binary.LittleEndian.PutUint32(head[8:], uint32(20+len(index)))
	binary.LittleEndian.PutUint32(head[12:], uint32(20+len(index)+len(keys)))
	binary.LittleEndian.PutUint32(head[16:], uint32(len(entries)))
	return append(append(append(head, index...), keys...), values...)
}

func wiiBanner(title string) []byte {
	b := make([]byte, 0xa0)
	copy(b, "WIBN")
	for i, u := range utf16.Encode([]rune(title)) {
		binary.BigEndian.PutUint16(b[0x20+2*i:], u)
	}
	return b
}

// The save of a console game names it: the player never reads its serial.
func TestFolderGameNames(t *testing.T) {
	good := sfo([2]string{"CATEGORY", "MS"}, [2]string{"SAVEDATA_TITLE", "Slot 1"}, [2]string{"TITLE", "Invented Quest™\nPortable"})
	const meta = "<?xml version=\"1.0\"?><menu><longname_ja>x</longname_ja><longname_en type=\"string\" length=\"512\">Invented Quest\nBreath &amp; Blade</longname_en></menu>"
	cases := []struct {
		name, file string
		data       []byte
		want       string
	}{
		{"PSP", "PARAM.SFO", good, "Invented Quest™ Portable"},
		{"Vita", "sce_sys/param.sfo", good, "Invented Quest™ Portable"},
		{"Wii", "banner.bin", wiiBanner("Quête inventée"), "Quête inventée"},
		{"Wii U", "meta/meta.xml", []byte(meta), "Invented Quest Breath & Blade"},
		{"no title", "PARAM.SFO", sfo([2]string{"CATEGORY", "MS"}), ""},
		{"cut short", "banner.bin", wiiBanner("x")[:40], ""},
		{"another file", "PARAM.SFO", []byte("not a table of values, only words"), ""},
	}
	for _, c := range cases {
		dir := t.TempDir()
		writeAll(t, dir, map[string][]byte{c.file: c.data})
		env := envOf("linux", nil)
		env.FS, env.Names = savefs.Host{}, &NameCache{}
		if got := folderGameName(env, dir); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// Whatever a file holds, nothing is read out of it.
	for n := range good {
		_ = sfoTitle(good[:n])
	}
	for i := range good {
		bad := append([]byte{}, good...)
		bad[i] = 0xff
		_ = sfoTitle(bad)
	}

	dir := t.TempDir()
	writeAll(t, filepath.Join(dir, "Documents", "PPSSPP", "PSP", "SAVEDATA", "ULUS12345SLOT1"), map[string][]byte{"PARAM.SFO": good, "DATA.BIN": []byte("progress")})
	e := emulator(t, detectWith(t, envOf("windows", map[string]string{"USERPROFILE": dir, "APPDATA": dir})), "ppsspp")
	if len(e.Saves) != 1 || e.Saves[0].Name != "Invented Quest™ Portable" {
		t.Errorf("%+v", e.Saves)
	}
}
