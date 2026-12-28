package adapters

import (
	"fmt"

	"github.com/roketag33/syncsave/internal/core/romhash"
)

// StrategyMelonDS finds the save files of melonDS (story 3.7): one .sav file
// per ROM, in the folder its settings name, else beside each ROM; the root
// is the folder of these settings, or, when linked by hand, a folder of
// saves or of ROMs. A Save is named by the hash of its ROM.
const StrategyMelonDS = "melonds_sav"

// Fixed fields of a melonds_sav Adapter: the settings of the emulator, not
// the catalogue, tell where the saves are, so its save_layout is the root
// itself.
const (
	MelonDSSaveLayout    = "."
	MelonDSSaveExtension = ".sav"
	MelonDSSavePattern   = "*" + MelonDSSaveExtension
)

// validateMelonDSLayout checks the save layout of a melonds_sav Adapter.
func validateMelonDSLayout(layout string) error {
	if layout != MelonDSSaveLayout {
		return fmt.Errorf("save_layout of %s must be %q", StrategyMelonDS, MelonDSSaveLayout)
	}
	return nil
}

// validateMelonDSFields checks the fields of the melonds_sav strategy: the
// key family is rom-hash, the profile pattern accepts DeviceProfile, the
// title and save patterns are those of the strategy, the hash rule is known,
// no RetroArch field is set, and at least one ROM extension is declared, on
// the deny list of the Core (INV-2): a save beside a ROM is only taken for
// the ROM it belongs to.
func (a *Adapter) validateMelonDSFields() error {
	if a.TranslationStrategy != StrategyMelonDS {
		return nil
	}
	switch {
	case a.KeyFamily != KeyFamilyROMHash:
		return fmt.Errorf("translation_strategy %q needs key_family %q", StrategyMelonDS, KeyFamilyROMHash)
	case !romhash.Valid(a.ROMHash):
		return fmt.Errorf("rom_hash %q is unknown to this Daemon", a.ROMHash)
	case len(a.CoreNames) > 0:
		return fmt.Errorf("core_names need translation_strategy %q", StrategyRetroArchROM)
	case !a.MatchProfile(DeviceProfile):
		return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, DeviceProfile)
	case a.TitlePattern != RetroArchTitlePattern:
		return fmt.Errorf("title_pattern of %s must be %q", StrategyMelonDS, RetroArchTitlePattern)
	case len(a.SavePatterns) != 1 || a.SavePatterns[0] != MelonDSSavePattern:
		return fmt.Errorf("save_patterns of %s must be [%q]", StrategyMelonDS, MelonDSSavePattern)
	case len(a.ROMExtensions) == 0:
		return fmt.Errorf("translation_strategy %q needs rom_extensions", StrategyMelonDS)
	}
	return validateROMExtensions(a.ROMExtensions)
}
