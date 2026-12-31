package adapters

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/core/version"
)

// Key families and translation strategies of the emulators of disc systems
// (story 3.6): Dolphin, PCSX2 and PPSSPP. None of them has a profile folder.
const (
	// KeyFamilyDiscSerial names a Game by the internal id read in the path
	// of its save: a PSP serial and its suffix, a GameCube game code and
	// maker, a Wii title id. Upper case.
	KeyFamilyDiscSerial = "disc-serial"
	// KeyFamilyMemoryCard names a memory card shared by several Games (a
	// PCSX2 or GameCube card), by its name: a container, one Save written
	// whole, never "to confirm" (AD-10: no extraction per game).
	KeyFamilyMemoryCard = "memory-card"
	// StrategyTitleFolder finds one save folder per id under a fixed path:
	// the layout holds {title_id} once and no other placeholder.
	StrategyTitleFolder = "title_folder"
	// StrategyMemoryCardFile finds the memory card files of one folder, the
	// layout; each file is a Save of one file.
	StrategyMemoryCardFile = "memory_card_file"
	// StrategyDolphinGCI finds the GCI files of Dolphin, one per game, in
	// the folders of its memory cards (layout/<region>/Card A|B).
	StrategyDolphinGCI = "dolphin_gci"
)

// DeviceProfile is the only profile of the strategies of story 3.6: their
// emulators have no profile folder, the profile_pattern must accept it.
const DeviceProfile = "device"

// GCITitlePattern and GCISavePattern are the title_pattern and the only
// save pattern of a dolphin_gci Adapter: a game code and its maker, upper
// case, read from the name of a GCI file.
const (
	GCITitlePattern = `^[0-9A-Z]{6}$`
	GCISavePattern  = "*.gci"
	// GCIVersionFile is the path of a GCI file in a Version.
	GCIVersionFile = "save.gci"
	// cardVersionBase is the name of a memory card file in a Version,
	// before the extension of its save pattern (card.ps2, card.raw).
	cardVersionBase = "card"
)

var cardExtensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// discStrategy reports whether a strategy is one of story 3.6.
func discStrategy(s string) bool {
	return s == StrategyTitleFolder || s == StrategyMemoryCardFile || s == StrategyDolphinGCI
}

// SavesInFiles reports whether each Save of the Adapter is one file
// (retroarch_rom, melonds_sav, rom_sav, memory_card_file, dolphin_gci) rather than a folder.
func (a *Adapter) SavesInFiles() bool {
	return a.VersionFile() != ""
}

// VersionFile returns the path, in a Version, of the only file of a Save of
// one file: save.srm for retroarch_rom, melonds_sav and rom_sav, card and the extension of its save
// pattern for memory_card_file (card.ps2, card.raw), save.gci for
// dolphin_gci; "" for an Adapter of save folders. Each Device writes the
// file back under its own name.
func (a *Adapter) VersionFile() string {
	switch a.TranslationStrategy {
	case StrategyRetroArchROM, StrategyMelonDS, StrategyROMSave:
		return version.FileName
	case StrategyMemoryCardFile:
		if len(a.SavePatterns) == 1 {
			return cardVersionBase + path.Ext(a.SavePatterns[0])
		}
		return ""
	case StrategyDolphinGCI:
		return GCIVersionFile
	default:
		return ""
	}
}

// validateDiscLayout checks the save layout of the strategies of story 3.6:
// for title_folder, a relative '/' path that holds {title_id} once as a
// whole segment and no other placeholder; for memory_card_file and
// dolphin_gci, the folder of the files (the rules of validateFolder).
func (a *Adapter) validateDiscLayout() error {
	if a.TranslationStrategy != StrategyTitleFolder {
		if strings.ContainsAny(a.SaveLayout, "{}") {
			return fmt.Errorf("save_layout %q of %s takes no placeholder", a.SaveLayout, a.TranslationStrategy)
		}
		return validateFolder(a.SaveLayout)
	}
	layout := a.SaveLayout
	if layout == "" || strings.HasPrefix(layout, "/") || strings.Contains(layout, "\\") {
		return fmt.Errorf("save_layout %q must be a relative '/' path", layout)
	}
	titles := 0
	for _, seg := range strings.Split(layout, "/") {
		switch {
		case seg == "" || seg == "." || seg == "..":
			return fmt.Errorf("save_layout %q has an invalid segment %q", layout, seg)
		case strings.EqualFold(seg, "keys"):
			return fmt.Errorf("save_layout %q must not contain a keys folder", layout)
		case seg == TitleSegment:
			titles++
		case strings.ContainsAny(seg, "{}"):
			return fmt.Errorf("save_layout %q of %s: only %s is a placeholder, in %q", layout, StrategyTitleFolder, TitleSegment, seg)
		}
	}
	if titles != 1 {
		return fmt.Errorf("save_layout %q of %s must hold %s once", layout, StrategyTitleFolder, TitleSegment)
	}
	if scope.Denied(layoutProbe.Replace(layout)) {
		return fmt.Errorf("save_layout %q reaches a folder of the deny list", layout)
	}
	return nil
}

// validateDiscFields checks the pairing of the key families and strategies
// of story 3.6, then the fields of each strategy: a new family needs one of
// the three strategies and the reverse (title_folder takes disc-serial or
// memory-card, memory_card_file memory-card, dolphin_gci disc-serial); the
// profile_pattern accepts DeviceProfile; a memory_card_file Adapter has one
// save pattern of one segment whose extension is not on the deny list; a
// dolphin_gci Adapter has the save pattern and the title pattern of its
// strategy. It runs once the patterns are compiled.
func (a *Adapter) validateDiscFields() error {
	family, strategy := a.KeyFamily, a.TranslationStrategy
	newFamily := family == KeyFamilyDiscSerial || family == KeyFamilyMemoryCard
	if !discStrategy(strategy) {
		if newFamily {
			return fmt.Errorf("key_family %q needs translation_strategy %q, %q or %q", family, StrategyTitleFolder, StrategyMemoryCardFile, StrategyDolphinGCI)
		}
		return nil
	}
	switch {
	case strategy == StrategyTitleFolder && !newFamily:
		return fmt.Errorf("translation_strategy %q needs key_family %q or %q", strategy, KeyFamilyDiscSerial, KeyFamilyMemoryCard)
	case strategy == StrategyMemoryCardFile && family != KeyFamilyMemoryCard:
		return fmt.Errorf("translation_strategy %q needs key_family %q", strategy, KeyFamilyMemoryCard)
	case strategy == StrategyDolphinGCI && family != KeyFamilyDiscSerial:
		return fmt.Errorf("translation_strategy %q needs key_family %q", strategy, KeyFamilyDiscSerial)
	case !a.MatchProfile(DeviceProfile):
		return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, DeviceProfile)
	}
	switch strategy {
	case StrategyMemoryCardFile:
		if len(a.SavePatterns) != 1 {
			return fmt.Errorf("save_patterns of %s must hold one pattern", strategy)
		}
		p := a.SavePatterns[0]
		if strings.Contains(p, "/") || strings.Contains(p, "**") {
			return fmt.Errorf("save_patterns of %s: %q must be one segment, without \"**\"", strategy, p)
		}
		ext := path.Ext(p)
		if !cardExtensionPattern.MatchString(ext) || strings.ContainsAny(ext, "*?[") {
			return fmt.Errorf("save_patterns of %s: %q must end in a lower-case extension", strategy, p)
		}
		if scope.Denied(cardVersionBase + ext) {
			return fmt.Errorf("save_patterns of %s: the extension %q is on the deny list of the Core", strategy, ext)
		}
	case StrategyDolphinGCI:
		switch {
		case len(a.SavePatterns) != 1 || a.SavePatterns[0] != GCISavePattern:
			return fmt.Errorf("save_patterns of %s must be [%q]", strategy, GCISavePattern)
		case a.TitlePattern != GCITitlePattern:
			return fmt.Errorf("title_pattern of %s must be %q", strategy, GCITitlePattern)
		}
	}
	return nil
}
