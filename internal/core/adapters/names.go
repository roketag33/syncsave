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

// gameIDPatterns gives the canonical form of a Game id per key family.
var gameIDPatterns = map[string]*regexp.Regexp{
	KeyFamilySwitchTitleID: regexp.MustCompile(`^[0-9A-F]{16}$`),
	KeyFamilyROMHash:       regexp.MustCompile(`^[0-9a-f]{32}$`),
}

// Name returns the name the catalogue gives to the Game of a canonical id in
// a key family, without the spaces at both ends. A nil catalogue names
// nothing.
func (c *Catalog) Name(keyFamily, gameID string) (string, bool) {
	if c == nil {
		return "", false
	}
	name, ok := c.GameNames[keyFamily][gameID]
	if !ok {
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
				return fmt.Errorf("game_names: the name of %s %q must be 1 to %d characters without a control character", family, id, MaxGameNameRunes)
			}
		}
	}
	return nil
}

// ValidGameName reports whether a name, without the spaces at both ends, is
// valid UTF-8 of 1 to MaxGameNameRunes characters without a control
// character.
func ValidGameName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxGameNameRunes {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}
