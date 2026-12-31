package adapters

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// StrategyROMSave finds the save files of an emulator that keeps one per ROM,
// under the name of the ROM: in the folder of save_layout under a root, or in
// a folder linked by hand, of saves or of ROMs. It is melonds_sav for the
// emulators whose settings SyncSave does not read: the save pattern gives what
// follows the name of the ROM ("*.sav", "*_1.mcd").
const StrategyROMSave = "rom_sav"

// romSavePattern is the only save pattern of a rom_sav Adapter: any name, then
// what the emulator adds to the one of the ROM.
var romSavePattern = regexp.MustCompile(`^\*[0-9A-Za-z_-]{0,8}\.[a-z0-9]{1,8}$`)

// validateROMSaveLayout checks the save layout of a rom_sav Adapter: a folder
// under the root, or "." for an emulator without a folder of its own, whose
// saves are beside the ROMs.
func validateROMSaveLayout(layout string) error {
	if layout == MelonDSSaveLayout {
		return nil
	}
	return validateFolder(layout)
}

// settingPattern is a place of a setting: a file under the root, then a section
// and a key of an INI file in lower case.
var settingPattern = regexp.MustCompile(`^[0-9A-Za-z._-]+(/[0-9A-Za-z._-]+)*:[^/:A-Z]+/[^:A-Z]+$`)

// SaveSuffix is what a save file of a melonds_sav or rom_sav Adapter has
// behind the name of its ROM.
func (a *Adapter) SaveSuffix() string {
	return strings.TrimPrefix(a.SavePatterns[0], "*")
}

// validateROMSaveFields checks the fields of a rom_sav Adapter, as those of
// melonds_sav (validateMelonDSFields): the key family is rom-hash, the profile
// pattern accepts DeviceProfile, the title pattern is the one of ROM hashes,
// the hash rule is known, and at least one ROM extension is declared, on the
// deny list of the Core (INV-2).
func (a *Adapter) validateROMSaveFields() error {
	if a.TranslationStrategy != StrategyROMSave {
		return nil
	}
	switch {
	case a.KeyFamily != KeyFamilyROMHash:
		return fmt.Errorf("translation_strategy %q needs key_family %q", StrategyROMSave, KeyFamilyROMHash)
	case !romhash.Valid(a.ROMHash):
		return fmt.Errorf("rom_hash %q is unknown to this Daemon", a.ROMHash)
	case len(a.CoreNames) > 0:
		return fmt.Errorf("core_names need translation_strategy %q", StrategyRetroArchROM)
	case !a.MatchProfile(DeviceProfile):
		return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, DeviceProfile)
	case a.TitlePattern != RetroArchTitlePattern:
		return fmt.Errorf("title_pattern of %s must be %q", StrategyROMSave, RetroArchTitlePattern)
	case len(a.SavePatterns) != 1 || !romSavePattern.MatchString(a.SavePatterns[0]):
		return fmt.Errorf(`save_patterns of %s must hold one pattern, "*" then the end of the name of a save`, StrategyROMSave)
	case scope.Denied("game" + a.SaveSuffix()):
		return fmt.Errorf("save_patterns of %s: %q is on the deny list of the Core", StrategyROMSave, a.SavePatterns[0])
	case len(a.ROMExtensions) == 0:
		return fmt.Errorf("translation_strategy %q needs rom_extensions", StrategyROMSave)
	}
	for _, s := range slices.Concat(a.SaveFolderSettings, a.ROMFolderSettings) {
		file, _, _ := strings.Cut(s, ":")
		if !settingPattern.MatchString(s) || slices.Contains(strings.Split(file, "/"), "..") || scope.Denied(file) {
			return fmt.Errorf(`%q is not a setting: "file:section/key", in lower case after the file`, s)
		}
	}
	return validateROMExtensions(a.ROMExtensions)
}
