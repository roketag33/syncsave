package protocol

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// CodeTooManyGameBindings: the Player already has MaxGameBindings confirmed
// game bindings and the request adds a new one (story 3.3).
const CodeTooManyGameBindings = "too_many_game_bindings"

// MaxGameNameRunes caps the name a player gives to a Game.
const MaxGameNameRunes = 128

var (
	gameSystemPattern = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	gameRefPattern    = regexp.MustCompile(`^[0-9A-Za-z._-]{1,64}$`)
)

// GameBinding is a Game a player confirmed for a Save reference, shared by
// the Devices of the Player (story 3.3, AD-08). Ref names the Save the same
// way on every Device (for Switch, the canonical TitleID); GameID is the
// confirmed Game; Name is the name the player gave it, empty when none. It
// is the body of PUT /v1/game-bindings.
type GameBinding struct {
	System string `json:"system"`
	Ref    string `json:"ref"`
	GameID string `json:"game_id"`
	Name   string `json:"name"`
}

// Validate checks a binding: a lower-case system code, a ref and a game id
// of 1 to 64 characters among letters, digits, '.', '_' and '-', and a name
// already cleaned: valid UTF-8 of at most MaxGameNameRunes characters,
// without an invisible character (InvisibleInGameName) nor spaces at both
// ends, holding a visible character when it is not empty.
func (b GameBinding) Validate() error {
	switch {
	case !gameSystemPattern.MatchString(b.System):
		return errors.New("system must be 1 to 32 lower-case letters or digits")
	case !gameRefPattern.MatchString(b.Ref):
		return errors.New("ref must be 1 to 64 letters, digits, '.', '_' or '-'")
	case !gameRefPattern.MatchString(b.GameID):
		return errors.New("game_id must be 1 to 64 letters, digits, '.', '_' or '-'")
	}
	return validateGameName(b.Name)
}

func validateGameName(name string) error {
	switch {
	case !utf8.ValidString(name):
		return errors.New("name is not valid UTF-8")
	case utf8.RuneCountInString(name) > MaxGameNameRunes:
		return fmt.Errorf("name must be at most %d characters", MaxGameNameRunes)
	case strings.TrimSpace(name) != name:
		return errors.New("name must not start or end with a space")
	case strings.ContainsFunc(name, InvisibleInGameName):
		return errors.New("name must not hold a control, format, line separator or paragraph separator character")
	case name != "" && !strings.ContainsFunc(name, VisibleInGameName):
		return errors.New("name must hold a visible character")
	}
	return nil
}

// InvisibleInGameName reports a character that the name of a Game must not
// hold: a control (Cc), a format character (Cf: zero width characters,
// bidirectional controls, the byte order mark) or a line or paragraph
// separator (Zl, Zp). Such a name would show differently from what it holds.
func InvisibleInGameName(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// VisibleInGameName reports a character that shows: graphic and not a
// space. A name that is not empty holds at least one.
func VisibleInGameName(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }

// CleanGameName drops the spaces at both ends of a name a player gave to a
// Game and checks it: empty is allowed (no name), otherwise valid UTF-8 of
// 1 to MaxGameNameRunes characters without an invisible character
// (InvisibleInGameName), holding a visible one.
func CleanGameName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if err := validateGameName(name); err != nil {
		return "", err
	}
	return name, nil
}

// GameBindingRecord is a binding kept by the Service. UpdatedAt is the
// Service clock at the last write (INV-16); it is informative only.
type GameBindingRecord struct {
	GameBinding
	UpdatedAt time.Time `json:"updated_at"`
}

// GameBindingsResponse answers GET /v1/game-bindings: every binding of the
// Player of the token, ordered by system then ref; never null.
type GameBindingsResponse struct {
	Bindings []GameBindingRecord `json:"bindings"`
}
