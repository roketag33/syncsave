package adapters

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Key family and translation strategy of the PC ports and recompilations
// (story 3.4): Ship of Harkinian, 2 Ship 2 Harkinian, Zelda64Recomp. A port
// plays one game: the Adapter names it.
const (
	// KeyFamilyPort names the one Game of a port by the id its Adapter
	// declares (game_id), upper case. Two ports of one original game have
	// two ids: their saves do not share a format (AD-10).
	KeyFamilyPort = "port"
	// StrategyPortFolder finds the save folder of a port, the layout under
	// its root, and makes it one Save of the Game of the Adapter, of the
	// profile DeviceProfile. The layout holds no placeholder; the save
	// patterns keep the settings, logs, mods, asset archives and the ROM the
	// port copies out of the Version (INV-1, INV-2).
	StrategyPortFolder = "port_folder"
)

// portGameIDPattern is the form of the game_id of a port_folder Adapter:
// upper case, a valid game id of the protocol.
var portGameIDPattern = regexp.MustCompile(`^[0-9A-Z][0-9A-Z._-]{0,63}$`)

// portExtensionPattern is the form of the final extension of each save
// pattern of a port_folder Adapter: literal, lower case.
var portExtensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

// validatePortLayout checks the save layout of a port_folder Adapter: the
// relative '/' path of its save folder, without a placeholder, without a
// system or key folder and off the deny list.
func validatePortLayout(layout string) error {
	if strings.ContainsAny(layout, "{}") {
		return fmt.Errorf("save_layout %q of %s takes no placeholder", layout, StrategyPortFolder)
	}
	return validateFolder(layout)
}

// validatePortFields checks the pairing of the key family port and the
// strategy port_folder, which go together, and the fields of the strategy:
// game_id and game_name appear with it only; with it, game_id is upper case,
// accepted by the title_pattern and a valid game id of the protocol,
// game_name is a valid name of a Game, the profile_pattern accepts
// DeviceProfile and each save pattern ends in a literal lower-case
// extension, without "**", that is not on the deny list. It runs once the
// patterns are compiled.
func (a *Adapter) validatePortFields() error {
	if a.TranslationStrategy != StrategyPortFolder {
		switch {
		case a.KeyFamily == KeyFamilyPort:
			return fmt.Errorf("key_family %q needs translation_strategy %q", KeyFamilyPort, StrategyPortFolder)
		case a.GameID != "" || a.GameName != "":
			return fmt.Errorf("game_id and game_name need translation_strategy %q", StrategyPortFolder)
		}
		return nil
	}
	switch {
	case a.KeyFamily != KeyFamilyPort:
		return fmt.Errorf("translation_strategy %q needs key_family %q", StrategyPortFolder, KeyFamilyPort)
	case !portGameIDPattern.MatchString(a.GameID):
		return fmt.Errorf("game_id %q of %s must be 1 to 64 upper-case letters, digits, '.', '_' or '-', starting with a letter or a digit", a.GameID, StrategyPortFolder)
	case !a.MatchTitle(a.GameID):
		return fmt.Errorf("title_pattern %q must accept the game_id %q", a.TitlePattern, a.GameID)
	case protocol.SaveKey{System: a.System, TitleID: a.CanonicalTitle(a.GameID), FormatFamily: a.FormatFamily, Slot: a.Slot}.Validate() != nil:
		return fmt.Errorf("game_id %q does not give a valid Save key", a.GameID)
	case !ValidGameName(a.GameName):
		return fmt.Errorf("game_name of %s must be 1 to %d characters with a visible one, without a control, format, line separator or paragraph separator character", StrategyPortFolder, MaxGameNameRunes)
	case !a.MatchProfile(DeviceProfile):
		return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, DeviceProfile)
	}
	for _, p := range a.SavePatterns {
		if strings.Contains(p, "**") {
			return fmt.Errorf("save_patterns of %s: %q must not hold \"**\"", StrategyPortFolder, p)
		}
		// The saves of a port lie in its save folder itself: a pattern with
		// a folder could reach its logs, mods or a backup of its settings
		// (follow-up review of story 3.4).
		// [HYPOTHÈSE : the save files of a port are not in sub-folders of
		// its save folder.]
		if strings.ContainsAny(p, "/\\") {
			return fmt.Errorf("save_patterns of %s: %q must name files of the save folder itself, without a folder", StrategyPortFolder, p)
		}
		ext := path.Ext(p)
		if !portExtensionPattern.MatchString(ext) {
			return fmt.Errorf("save_patterns of %s: %q must end in a literal lower-case extension", StrategyPortFolder, p)
		}
		if scope.Denied("save" + ext) {
			return fmt.Errorf("save_patterns of %s: the extension %q is on the deny list of the Core", StrategyPortFolder, ext)
		}
	}
	return nil
}

// validatePortGames checks that the game_id of a port names one Game
// (follow-up review of story 3.4): two port_folder Adapters of one game_id
// share their system and the family that names their Save (SaveFamily),
// else two Games of two formats would share a reference and a name; and no
// other Adapter of the system of a port gives its game_id as a game id
// (accepted by its title_pattern, unchanged by CanonicalTitle: a ROM hash or
// a RetroArch reference is lower case), else a save of that emulator and
// the port would be one Game. It runs once every Adapter is valid.
// [HYPOTHÈSE : a port is its own Game, never the Game of a disc or a ROM of
// its system; two Adapters of one port share its game_id and its saves.]
func (c *Catalog) validatePortGames() error {
	first := map[string]*Adapter{}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if a.TranslationStrategy != StrategyPortFolder {
			continue
		}
		if f, ok := first[a.GameID]; ok {
			if f.System != a.System || c.SaveFamily(f.FormatFamily) != c.SaveFamily(a.FormatFamily) {
				return fmt.Errorf("adapters %q and %q declare the game_id %q with another system or another family of Save", f.ID, a.ID, a.GameID)
			}
		} else {
			first[a.GameID] = a
		}
		for j := range c.Adapters {
			o := &c.Adapters[j]
			if o.TranslationStrategy != StrategyPortFolder && o.System == a.System && o.MatchTitle(a.GameID) && o.CanonicalTitle(a.GameID) == a.GameID {
				return fmt.Errorf("adapter %q: the game_id %q is a game id of adapter %q of the same system", a.ID, a.GameID, o.ID)
			}
		}
	}
	return nil
}

// keepsPortGamesOf checks that c names the Saves of each family of a port
// of prev by the game_id prev gives them, whatever the Adapter: a port
// Adapter removed and another one of its family added must not rename its
// Saves (AD-09, follow-up review of story 3.4).
func (c *Catalog) keepsPortGamesOf(prev *Catalog) error {
	games := map[string]string{}
	for i := range prev.Adapters {
		p := &prev.Adapters[i]
		if p.TranslationStrategy == StrategyPortFolder {
			games[prev.SaveFamily(p.FormatFamily)] = p.GameID
		}
	}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if a.TranslationStrategy != StrategyPortFolder {
			continue
		}
		if g, ok := games[c.SaveFamily(a.FormatFamily)]; ok && g != a.GameID {
			return fmt.Errorf("adapter %q names the Saves of the family %q by the game_id %q, the catalogue in use by %q", a.ID, c.SaveFamily(a.FormatFamily), a.GameID, g)
		}
	}
	return nil
}

// portName returns the game_name of the first port_folder Adapter whose
// game_id is gameID, without the spaces at both ends.
func (c *Catalog) portName(gameID string) (string, bool) {
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if a.TranslationStrategy == StrategyPortFolder && a.GameID == gameID {
			return strings.TrimSpace(a.GameName), true
		}
	}
	return "", false
}
