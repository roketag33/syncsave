package synthtest

import (
	"encoding/binary"
	"path/filepath"
	"strconv"
	"strings"
)

// NDSROM returns an invented Nintendo DS ROM: a header that places an ARM9
// block, an ARM7 block and an icon block, each filled from label, then pad
// zero bytes, as a dump that was not trimmed has. No byte comes from a game.
func NDSROM(label string, pad int) []byte {
	const arm9, arm7, icon, size = 0x4000, 0x5000, 0x6000, 0x6A00
	rom := make([]byte, size+pad)
	copy(rom, "SYNTHETIC")
	for off, v := range map[int]uint32{0x20: arm9, 0x2C: 0x800, 0x30: arm7, 0x3C: 0x400, 0x68: icon} {
		binary.LittleEndian.PutUint32(rom[off:], v)
	}
	copy(rom[arm9:], "arm9 of "+label)
	copy(rom[arm7:], "arm7 of "+label)
	copy(rom[icon:], "icon of "+label)
	return rom
}

// NDSSave returns an invented save of 8 KiB, a size of the cartridges of the
// DS: text, then the 0xFF of a memory never written.
func NDSSave(text string) []byte {
	b := make([]byte, 8<<10)
	for i := range b {
		b[i] = 0xFF
	}
	copy(b, text)
	return b
}

// MelonDS returns a melonDS.toml: saves is the folder of the saves ("" for
// beside the ROMs), roms the last folder a ROM was opened from, recent the
// last ROMs. The paths are written with '/', as melonDS does, and the tables
// of the BIOS and firmware are there, as in a real file.
func MelonDS(saves, roms string, recent ...string) []byte {
	quoted := make([]string, len(recent))
	for i, r := range recent {
		quoted[i] = strconv.Quote(filepath.ToSlash(r))
	}
	return []byte("LastROMFolder = " + strconv.Quote(filepath.ToSlash(roms)) + "\n" +
		"RecentROM = [" + strings.Join(quoted, ", ") + "]\n" +
		"[Instance0]\nSavestatePath = \"\"\nSaveFilePath = " + strconv.Quote(filepath.ToSlash(saves)) + "\n" +
		"[Instance0.Audio]\nVolume = 256\n[DS]\nFirmwarePath = \"firmware.bin\"\nBIOS7Path = \"bios7.bin\"\n")
}
