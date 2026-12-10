package adapters

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxGameNameRunes is the longest name of a Game, in characters.
const MaxGameNameRunes = 128

// GameNamesMinDaemon is the oldest Daemon that reads game_names. An older
// Daemon refuses a catalogue that carries them as a whole, with
// invalid_catalog (Parse refuses an unknown field), not with
// daemon_too_old: such a catalogue must ask at least this version in
// min_daemon_version (CheckGameNamesDaemon). Assumption, to be confirmed
// by the user: no Daemon was published before story 3.3, so the first
// published version, 0.1.0, reads them.
const GameNamesMinDaemon = "0.1.0"

// CheckGameNamesDaemon refuses a catalogue that carries game_names while
// its min_daemon_version is older than GameNamesMinDaemon: the Daemons
// between both would refuse it as invalid instead of too old.
// catalog-tool sign and verify apply it; the Daemon does not need to.
func (c *Catalog) CheckGameNamesDaemon() error {
	if len(c.GameNames) == 0 || SupportsDaemon(GameNamesMinDaemon, c.MinDaemonVersion) {
		return nil
	}
	return fmt.Errorf("game_names needs min_daemon_version %s or newer, this catalogue asks %s: an older Daemon refuses the whole catalogue as invalid", GameNamesMinDaemon, c.MinDaemonVersion)
}

// gameIDPatterns gives the canonical form of a Game id per key family.
var gameIDPatterns = map[string]*regexp.Regexp{
	KeyFamilySwitchTitleID: regexp.MustCompile(`^[0-9A-F]{16}$`),
	KeyFamilyROMHash:       regexp.MustCompile(`^[0-9a-f]{32}$`),
	// Story 3.6: a serial read in a path, upper case. A memory card has no
	// pattern: it names no Game, game_names refuses it.
	KeyFamilyDiscSerial: regexp.MustCompile(`^[0-9A-Z._-]{1,64}$`),
	// Story 3.4: the game_id of a port, upper case.
	KeyFamilyPort: portGameIDPattern,
}

// Name returns the name the catalogue gives to the Game of a canonical id in
// a key family, without the spaces at both ends: from game_names, else, for
// a port, the game_name of the first port_folder Adapter of that game_id
// (story 3.4). A nil catalogue names nothing.
func (c *Catalog) Name(keyFamily, gameID string) (string, bool) {
	if c == nil {
		return "", false
	}
	name, ok := c.GameNames[keyFamily][gameID]
	if !ok {
		if keyFamily == KeyFamilyPort {
			return c.portName(gameID)
		}
		return "", false
	}
	return strings.TrimSpace(name), true
}

func validateGameNames(names map[string]map[string]string) error {
	for family, ids := range names {
		if !knownKeyFamilies[family] {
			return fmt.Errorf("game_names: key family %q is not compiled into this Core", family)
		}
		pattern := gameIDPatterns[family]
		for id, name := range ids {
			if pattern == nil || !pattern.MatchString(id) {
				return fmt.Errorf("game_names: id %q is not a canonical id of %s", id, family)
			}
			if !ValidGameName(name) {
				return fmt.Errorf("game_names: the name of %s %q must be 1 to %d characters with a visible one, without a control, format, line separator or paragraph separator character", family, id, MaxGameNameRunes)
			}
		}
	}
	return nil
}

// ValidGameName reports whether a name, without the spaces at both ends, is
// valid UTF-8 of 1 to MaxGameNameRunes characters, without a control (Cc),
// a format character (Cf: zero width characters, bidirectional controls,
// the byte order mark) nor a line or paragraph separator (Zl, Zp), and
// holds a visible character (graphic, not a space). The rules are those of
// the names a player gives (protocol.CleanGameName).
func ValidGameName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxGameNameRunes {
		return false
	}
	if strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) {
		return false
	}
	return strings.ContainsFunc(name, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) })
}
