package romhash

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/synthtest"
)

// E03-REQ-60: the hash of a DS ROM is the MD5 of its header, its ARM9 code,
// its ARM7 code and its icon, as rcheevos computes it; the padding of a dump
// and the header of a SuperCard do not count.
func TestNDSRule(t *testing.T) {
	rom := synthtest.NDSROM("game", 0)
	var hashed []byte
	hashed = append(hashed, rom[:0x160]...)
	hashed = append(hashed, rom[0x4000:0x4800]...)
	hashed = append(hashed, rom[0x5000:0x5400]...)
	hashed = append(hashed, rom[0x6000:0x6A00]...)
	want := md5Hex(hashed)
	superCardROM := make([]byte, 512, 512+len(rom))
	copy(superCardROM, []byte{0x2E, 0, 0, 0xEA})
	copy(superCardROM[0xB0:], []byte{0x44, 0x46, 0x96, 0})
	for name, data := range map[string][]byte{
		"trimmed":   rom,
		"padded":    synthtest.NDSROM("game", 1<<20),
		"SuperCard": append(superCardROM, rom...),
	} {
		if got := Sum(RuleNDS, data); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if Sum(RuleNDS, synthtest.NDSROM("other game", 0)) == want {
		t.Error("two games have one hash")
	}
	// Blocks in another order in the file are hashed in the same order.
	swapped := bytes.Clone(rom)
	copy(swapped[0x5000:], rom[0x4000:0x4800])
	copy(swapped[0x4000:], rom[0x5000:0x5400])
	copy(swapped[0x4400:0x4800], make([]byte, 0x400))
	binary.LittleEndian.PutUint32(swapped[0x20:], 0x5000)
	binary.LittleEndian.PutUint32(swapped[0x30:], 0x4000)
	wantSwapped := md5Hex(append(append(append(bytes.Clone(swapped[:0x160]), rom[0x4000:0x4800]...), rom[0x5000:0x5400]...), rom[0x6000:0x6A00]...))
	if got := Sum(RuleNDS, swapped); got != wantSwapped {
		t.Errorf("ARM7 before ARM9: %s, want %s", got, wantSwapped)
	}
	// A homebrew that ends inside its icon: zeros fill it.
	short := rom[:0x6100]
	wantShort := md5Hex(append(append(append(append(bytes.Clone(rom[:0x160]), rom[0x4000:0x4800]...), rom[0x5000:0x5400]...), rom[0x6000:0x6100]...), make([]byte, 0x900)...))
	if got := Sum(RuleNDS, short); got != wantShort {
		t.Errorf("short icon: %s, want %s", got, wantShort)
	}
}

// E03-REQ-60: a file and its entry in a .zip archive have one hash; a copy
// in progress, or what is not a DS ROM, has none.
func TestNDSFile(t *testing.T) {
	dir := t.TempDir()
	rom := synthtest.NDSROM("game", 4096)
	plain, archive := filepath.Join(dir, "game.nds"), filepath.Join(dir, "game.zip")
	if err := os.WriteFile(plain, rom, 0o644); err != nil {
		t.Fatal(err)
	}
	writeZip(t, archive, [][2]string{{"game.nds", string(rom)}})
	want := Sum(RuleNDS, rom)
	for _, p := range []string{plain, ArchivePath(archive, "game.nds")} {
		if got, err := File(RuleNDS, p); err != nil || got != want {
			t.Errorf("%s: %s, %v, want %s", filepath.Base(p), got, err, want)
		}
	}
	huge := bytes.Clone(rom)
	binary.LittleEndian.PutUint32(huge[0x2C:], 0xFFFFFFFF)
	for name, data := range map[string][]byte{
		"empty": nil, "half a header": rom[:0x100], "half the code": rom[:0x4100],
		"header alone": rom[:0x200], "absurd size": huge,
	} {
		p := filepath.Join(dir, "bad.nds")
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := File(RuleNDS, p); !errors.Is(err, ErrNotNDS) {
			t.Errorf("%s: %q, %v, want ErrNotNDS", name, got, err)
		}
	}
}
