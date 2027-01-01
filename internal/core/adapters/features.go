package adapters

import (
	"fmt"

	"github.com/roketag33/syncsave/internal/core/romhash"
)

// feature is a function of the catalogue that a Daemon reads only from some
// version on: an older Daemon refuses a catalogue that uses it as a whole,
// with invalid_catalog (an unknown strategy, key family or field), not with
// daemon_too_old. Such a catalogue must ask at least that version in
// min_daemon_version (CheckFeaturesDaemon).
type feature struct {
	name       string
	minDaemon  string
	usedByAdpt func(a *Adapter) bool
}

// featuresMinDaemon lists the features in a stable order. Assumption, to be
// confirmed by the user: no Daemon was published before 0.1.0, as for
// GameNamesMinDaemon, so each one of that time asks 0.1.0; those of story
// 3.7 (Nintendo DS) come after the published 0.1.0 and ask 0.2.0.
var featuresMinDaemon = []feature{
	{"translation_strategy " + StrategyRetroArchROM, "0.1.0", strategyIs(StrategyRetroArchROM)},
	{"translation_strategy " + StrategyRyujinxIMKVDB, "0.1.0", strategyIs(StrategyRyujinxIMKVDB)},
	{"translation_strategy " + StrategyTitleFolder, "0.1.0", strategyIs(StrategyTitleFolder)},
	{"translation_strategy " + StrategyMemoryCardFile, "0.1.0", strategyIs(StrategyMemoryCardFile)},
	{"translation_strategy " + StrategyDolphinGCI, "0.1.0", strategyIs(StrategyDolphinGCI)},
	{"key_family " + KeyFamilyROMHash, "0.1.0", familyIs(KeyFamilyROMHash)},
	{"key_family " + KeyFamilyDiscSerial, "0.1.0", familyIs(KeyFamilyDiscSerial)},
	{"key_family " + KeyFamilyMemoryCard, "0.1.0", familyIs(KeyFamilyMemoryCard)},
	{"alt_save_layout", "0.1.0", func(a *Adapter) bool { return a.AltSaveLayout != "" }},
	{"firmware_roots", "0.1.0", func(a *Adapter) bool { return len(a.FirmwareRoots) > 0 }},
	{"translation_strategy " + StrategyPortFolder, "0.1.0", strategyIs(StrategyPortFolder)},
	{"key_family " + KeyFamilyPort, "0.1.0", familyIs(KeyFamilyPort)},
	{"translation_strategy " + StrategyMelonDS, "0.2.0", strategyIs(StrategyMelonDS)},
	{"translation_strategy " + StrategyROMSave, "0.2.0", strategyIs(StrategyROMSave)},
	{"portable", "0.2.0", func(a *Adapter) bool { return len(a.Portable) > 0 }},
	{"retired", "0.2.0", func(a *Adapter) bool { return a.Retired }},
	{"rom_hash " + romhash.RuleNDS, "0.2.0", func(a *Adapter) bool { return a.ROMHash == romhash.RuleNDS }},
	{"rom_hash " + romhash.RuleN64, "0.2.0", func(a *Adapter) bool { return a.ROMHash == romhash.RuleN64 }},
	{"rom_hash " + romhash.RuleName, "0.2.0", func(a *Adapter) bool { return a.ROMHash == romhash.RuleName }},
	{"save_patterns " + RetroArchSavPattern + " of " + StrategyRetroArchROM, "0.2.0", func(a *Adapter) bool {
		return a.TranslationStrategy == StrategyRetroArchROM && a.SavePatterns[0] == RetroArchSavPattern
	}},
}

// firmwaresMinDaemon is the version from which a Daemon reads the firmwares
// of the catalogue (story 6.1), a field of the catalogue rather than of an
// Adapter. Assumption, to be confirmed by the user: 0.1.0, as for the
// features above.
const firmwaresMinDaemon = "0.1.0"

// coverSourcesMinDaemon is the version from which a Daemon reads cover_sources:
// the published 0.3.0 and 0.4.0 refuse a catalogue with a field they do not
// know. A catalogue without it is for all of them, and cuts every source.
const coverSourcesMinDaemon = "0.5.0"

func strategyIs(s string) func(*Adapter) bool {
	return func(a *Adapter) bool { return a.TranslationStrategy == s }
}

func familyIs(f string) func(*Adapter) bool {
	return func(a *Adapter) bool { return a.KeyFamily == f }
}

// CheckFeaturesDaemon refuses a catalogue that uses a strategy, a key family
// or a field that a Daemon reads only from a version newer than its
// min_daemon_version: the Daemons between both would refuse it as invalid
// instead of too old. It names the first such feature, in a stable order,
// and the version it needs. catalog-tool sign and verify apply it; the
// Daemon does not need to.
func (c *Catalog) CheckFeaturesDaemon() error {
	for _, f := range featuresMinDaemon {
		if SupportsDaemon(f.minDaemon, c.MinDaemonVersion) {
			continue
		}
		for i := range c.Adapters {
			if f.usedByAdpt(&c.Adapters[i]) {
				return fmt.Errorf("%s (adapter %q) needs min_daemon_version %s or newer, this catalogue asks %s: an older Daemon refuses the whole catalogue as invalid",
					f.name, c.Adapters[i].ID, f.minDaemon, c.MinDaemonVersion)
			}
		}
	}
	if len(c.Firmwares) > 0 && !SupportsDaemon(firmwaresMinDaemon, c.MinDaemonVersion) {
		return fmt.Errorf("firmwares needs min_daemon_version %s or newer, this catalogue asks %s: an older Daemon refuses the whole catalogue as invalid",
			firmwaresMinDaemon, c.MinDaemonVersion)
	}
	if len(c.AndroidApps) > 0 && !SupportsDaemon(androidAppsMinDaemon, c.MinDaemonVersion) {
		return fmt.Errorf("android_apps needs min_daemon_version %s or newer, this catalogue asks %s: an older Daemon refuses the whole catalogue as invalid",
			androidAppsMinDaemon, c.MinDaemonVersion)
	}
	if len(c.CoverSources) > 0 && !SupportsDaemon(coverSourcesMinDaemon, c.MinDaemonVersion) {
		return fmt.Errorf("cover_sources needs min_daemon_version %s or newer, this catalogue asks %s: an older Daemon refuses the whole catalogue as invalid",
			coverSourcesMinDaemon, c.MinDaemonVersion)
	}
	return nil
}
