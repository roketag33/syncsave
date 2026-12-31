// Package scope decides which files of a save folder may enter a Version
// (AD-11, INV-1, INV-2). A file is included only if it matches one of the
// save patterns of its Adapter AND is not on the global deny list of the
// Core. The deny list is a second, independent net: it protects even against
// a badly written Adapter, and the Service checks it again on every archive
// it receives.
//
// Paths are relative to the save folder and use '/' as separator.
package scope

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// deniedNames are file names never synchronised: keys.
var deniedNames = map[string]bool{
	"prod.keys":  true,
	"title.keys": true,
	"dev.keys":   true,
	// BIOS and boot images whose name has no "bios" (INV-2).
	"ipl.bin":         true,
	"dc_boot.bin":     true,
	"dc_flash.bin":    true,
	"psxonpsp660.bin": true,
	// Keys, certificates and system files of Dolphin (Wii NAND, GameCube
	// DSP and fonts, story 3.6).
	"keys.bin":          true,
	"otp.bin":           true,
	"seeprom.bin":       true,
	"clientca.pem":      true,
	"clientcakey.pem":   true,
	"rootca.pem":        true,
	"dsp_rom.bin":       true,
	"dsp_coef.bin":      true,
	"font_western.bin":  true,
	"font_japanese.bin": true,
	// Firmware, BIOS and NAND images of the DS and DSi (story 3.7); a
	// bios7.bin is refused by isBIOSImage.
	"firmware.bin":     true,
	"dsi_firmware.bin": true,
	"dsi_bios7.bin":    true,
	"dsi_bios9.bin":    true,
	"dsi_nand.bin":     true,
}

// deniedSegments are folder (or file) names whose content is never
// synchronised: keys, firmware and installed content; BIOS folders; the
// save state folders of Dolphin, PCSX2 and PPSSPP, and the system flash of
// PPSSPP (story 3.6).
var deniedSegments = map[string]bool{
	"keys":         true,
	"firmware":     true,
	"registered":   true,
	"bios":         true,
	"flash0":       true,
	"statesaves":   true,
	"sstates":      true,
	"ppsspp_state": true,
}

// deniedPairs are folders that are denied when they follow a given folder:
// the system partition of a NAND (nand/system for Eden, bis/system for the
// Ryujinx forks), the system titles of a Wii NAND (title/00000001 system
// menu and IOS, title/00010002 channels, title/00010008 hidden titles) and
// its system folders (Wii/sys, Wii/ticket, Wii/shared1...).
var deniedPairs = map[string]map[string]bool{
	"nand":  {"system": true},
	"bis":   {"system": true},
	"title": {"00000001": true, "00010002": true, "00010008": true},
	// The mark of a PS4 save in use (shadPS4), which would lock it elsewhere.
	"sce_sys": {"corrupted": true},
	"wii":     {"sys": true, "ticket": true, "shared1": true, "shared2": true, "import": true, "meta": true},
}

// deniedExtensions are ROM, disc image, executable and key extensions.
var deniedExtensions = map[string]bool{
	".keys": true,
	// Switch tickets: each one carries the key of a title.
	".tik": true,
	// Switch content and executables.
	".nsp": true, ".nsz": true, ".xci": true, ".xcz": true, ".nca": true, ".ncz": true,
	".nro": true, ".nso": true, ".kip": true,
	// Disc images.
	".iso": true, ".cso": true, ".chd": true, ".cue": true, ".gdi": true,
	".rvz": true, ".gcm": true, ".gcz": true, ".wbfs": true, ".wia": true, ".wad": true,
	".ccd": true, ".m3u": true, ".wux": true, ".wud": true, ".wua": true, ".rpx": true, ".pkg": true, ".vpk": true,
	// Cartridge ROMs.
	".cci": true, ".cxi": true, ".3dsx": true,
	".3ds": true, ".cia": true, ".nds": true, ".gba": true, ".gbc": true, ".gb": true,
	".sfc": true, ".smc": true, ".nes": true, ".n64": true, ".z64": true, ".v64": true,
	// Cartridge ROMs of the RetroArch cores (story 3.5): every extension an
	// Adapter declares in rom_extensions must be here (adapters.Parse).
	".md": true, ".gen": true, ".smd": true, ".sms": true, ".gg": true, ".fds": true,
	".pce": true, ".32x": true, ".a26": true, ".a78": true, ".lnx": true, ".ngp": true,
	".ws": true, ".wsc": true, ".vb": true,
	// Save states of PCSX2 and PPSSPP (story 3.6).
	".p2s": true, ".ppst": true,
	// BIOS, NVM and MechaCon images of PCSX2; PSP executables; GameCube
	// executables.
	".rom0": true, ".rom1": true, ".rom2": true, ".erom": true, ".nvm": true, ".mec": true,
	".pbp": true, ".dol": true,
	// Story 3.4: the asset archives that the PC ports build from a ROM
	// (Ship of Harkinian .otr, 2 Ship 2 Harkinian .o2r) and the executables
	// that lie in the folder of a portable port.
	".otr": true, ".o2r": true, ".exe": true, ".dll": true, ".appimage": true,
}

// saveStatePattern matches save state extensions: .state, .state1, .ss0 to
// .ss9, .st0 to .st9, .s00 to .s99 (Dolphin) and .ml0 to .ml9 (melonDS)
// (INV-1: save states are not in-game saves).
var saveStatePattern = regexp.MustCompile(`\.(state[0-9]*|ss[0-9]|st[0-9]|s[0-9]{2}|ml[0-9])$`)

// Denied reports whether the relative path rel is on the global deny list.
// The check ignores letter case and the dots and spaces that end a name:
// Windows drops them, so "prod.keys." and "prod.keys " open prod.keys.
// ".bin" and ".dat" stay allowed: many Switch saves use them.
func Denied(rel string) bool {
	lower := strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	segments := strings.Split(lower, "/")
	for i, seg := range segments {
		segments[i] = strings.TrimRight(seg, ". ")
	}
	for i, seg := range segments {
		// The copies shadPS4 and RPCS3 make beside a save while they write it.
		if deniedSegments[seg] || strings.HasPrefix(seg, "sce_bu_") {
			return true
		}
		// The system partition of the NAND: nand/system for Eden, bis/system
		// for the Ryujinx forks (firmware, the imkvdb index, system saves);
		// the system titles and folders of a Wii NAND.
		if i+1 < len(segments) && deniedPairs[seg][segments[i+1]] {
			return true
		}
	}
	name := segments[len(segments)-1]
	if deniedNames[name] {
		return true
	}
	if deniedExtensions[path.Ext(name)] {
		return true
	}
	if isBIOSImage(name, segments[:len(segments)-1]) {
		return true
	}
	if strings.HasPrefix(name, "scph") {
		return true
	}
	if saveStatePattern.MatchString(name) || strings.HasSuffix(name, ".state.auto") {
		return true
	}
	return false
}

// ValidPattern checks a save pattern: a relative '/'-separated glob where
// "**" (a whole segment) matches any number of folders and other segments
// follow path.Match.
func ValidPattern(p string) error {
	if p == "" {
		return errors.New("empty pattern")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return fmt.Errorf("pattern %q must be relative and use '/'", p)
	}
	for _, seg := range strings.Split(p, "/") {
		switch {
		case seg == "":
			return fmt.Errorf("pattern %q has an empty segment", p)
		case seg == "." || seg == "..":
			return fmt.Errorf("pattern %q must not contain %q", p, seg)
		case seg == "**":
		case strings.Contains(seg, "**"):
			return fmt.Errorf("pattern %q: \"**\" must be a whole segment", p)
		default:
			if _, err := path.Match(seg, ""); err != nil {
				return fmt.Errorf("pattern %q: %w", p, err)
			}
		}
	}
	return nil
}

// Match reports whether the relative path rel matches the pattern. An
// invalid pattern matches nothing.
func Match(pattern, rel string) bool {
	if ValidPattern(pattern) != nil || rel == "" {
		return false
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

func matchSegments(pattern, name []string) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			rest := pattern[1:]
			for i := 0; i <= len(name); i++ {
				if matchSegments(rest, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pattern[0], name[0])
		if err != nil || !ok {
			return false
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}

// Included reports whether the file rel may enter a Version: it matches at
// least one of patterns and is not denied.
func Included(patterns []string, rel string) bool {
	if Denied(rel) {
		return false
	}
	for _, p := range patterns {
		if Match(p, rel) {
			return true
		}
	}
	return false
}

// isBIOSImage reports whether a ".bin" or ".rom" file is a BIOS image: its
// name starts with "bios" (bios.bin, BIOS_CD_U.bin) or it lies in a folder
// named "bios". A name that only contains "bios" (symbiosis.bin) is not one.
func isBIOSImage(name string, folders []string) bool {
	if !strings.HasSuffix(name, ".bin") && !strings.HasSuffix(name, ".rom") {
		return false
	}
	return strings.HasPrefix(name, "bios") || slices.Contains(folders, "bios")
}
