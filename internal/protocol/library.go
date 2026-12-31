package protocol

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The library of an account (AD-25): its Profiles (persons), the Playthroughs
// of each Game in a Profile, and the one that is active. A Playthrough is a
// Save of its own: only the slot of its key differs.

// MainID is the id of the Profile and of the Playthrough every account and
// every Game have without creating them: their keys are the ones of before
// AD-25.
const MainID = "main"

// Bounds of a library, archived entries left out.
const (
	MaxProfiles     = 8
	MaxPlaythroughs = 20
	// MaxLibraryNameRunes caps the name of a Profile or of a Playthrough.
	MaxLibraryNameRunes = 64
)

// Problem codes of the library.
const (
	CodeTooManyProfiles     = "too_many_profiles"
	CodeTooManyPlaythroughs = "too_many_playthroughs"
	// CodeLibraryIDTaken: the id already names another entry of the account.
	CodeLibraryIDTaken     = "library_id_taken"
	CodeUnknownProfile     = "unknown_profile"
	CodeUnknownPlaythrough = "unknown_playthrough"
	// CodeMainProfile: the main Profile cannot be archived.
	CodeMainProfile = "main_profile"
)

// Library answers GET /v1/library and every write to it. A list holds no main
// entry the player never named nor chose again: it is implied.
type Library struct {
	// Revision grows at each change; GET /v1/library?revision=N answers 204
	// when it is still N.
	Revision     int64               `json:"revision"`
	Profiles     []Profile           `json:"profiles"`
	Playthroughs []Playthrough       `json:"playthroughs"`
	Active       []ActivePlaythrough `json:"active"`
}

// Profile is a person of the account; body of PUT /v1/library/profiles.
type Profile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// Playthrough is a progress of a Game in a Profile; body of
// PUT /v1/library/playthroughs.
type Playthrough struct {
	ID        string `json:"id"`
	ProfileID string `json:"profile_id"`
	// Key is the key of the Save of the main Profile and Playthrough: its
	// slot is the one of the Adapter.
	Key      SaveKey `json:"key"`
	Name     string  `json:"name"`
	Archived bool    `json:"archived"`
}

// ActivePlaythrough is the Playthrough of a Game that every Device on a
// Profile opens; body of PUT /v1/library/active. Without one, it is MainID.
type ActivePlaythrough struct {
	ProfileID     string  `json:"profile_id"`
	Key           SaveKey `json:"key"`
	PlaythroughID string  `json:"playthrough_id"`
}

const slotSeparator = "_"

// MaxBaseSlot is the longest slot of an Adapter: the separator and an id
// follow it in the key of a Playthrough.
const MaxBaseSlot = 32 - len(slotSeparator) - 8

var libraryIDPattern = regexp.MustCompile(`^[a-z2-7]{8}$`)

// ValidLibraryID reports whether id names a Profile or a Playthrough a client
// created: 8 characters of base 32, never MainID.
func ValidLibraryID(id string) bool { return libraryIDPattern.MatchString(id) }

// validEntryID also accepts MainID.
func validEntryID(id string) bool { return id == MainID || ValidLibraryID(id) }

// ValidBaseSlot reports whether slot may be the one of an Adapter.
func ValidBaseSlot(slot string) bool {
	return slotPattern.MatchString(slot) && len(slot) <= MaxBaseSlot && !strings.Contains(slot, slotSeparator)
}

// PlaythroughSlot is the slot of the Save of a Playthrough in a Profile, from
// the slot of the Adapter.
func PlaythroughSlot(base, profileID, playthroughID string) string {
	switch {
	case playthroughID != MainID && playthroughID != "":
		return base + slotSeparator + playthroughID
	case profileID != MainID && profileID != "":
		return base + slotSeparator + profileID
	default:
		return base
	}
}

// SplitSlot returns the slot of the Adapter and the id behind it, "" for the
// main Profile and Playthrough.
func SplitSlot(slot string) (base, id string) {
	base, id, _ = strings.Cut(slot, slotSeparator)
	return base, id
}

// Validate checks a Profile as a client writes it.
func (p Profile) Validate() error {
	if !validEntryID(p.ID) {
		return fmt.Errorf("invalid profile id %q", p.ID)
	}
	return validEntryName(p.Name)
}

// Validate checks a Playthrough as a client writes it.
func (p Playthrough) Validate() error {
	if !validEntryID(p.ID) || !validEntryID(p.ProfileID) {
		return fmt.Errorf("invalid playthrough id %q or profile id %q", p.ID, p.ProfileID)
	}
	if err := validGameKey(p.Key); err != nil {
		return err
	}
	return validEntryName(p.Name)
}

// Validate checks the choice of a Playthrough as a client writes it.
func (a ActivePlaythrough) Validate() error {
	if !validEntryID(a.PlaythroughID) || !validEntryID(a.ProfileID) {
		return fmt.Errorf("invalid playthrough id %q or profile id %q", a.PlaythroughID, a.ProfileID)
	}
	return validGameKey(a.Key)
}

func validGameKey(k SaveKey) error {
	if err := k.Validate(); err != nil {
		return err
	}
	if !ValidBaseSlot(k.Slot) {
		return fmt.Errorf("slot %q is the one of a playthrough", k.Slot)
	}
	return nil
}

// validEntryName checks a name given by the player, already cleaned by
// CleanGameName.
func validEntryName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > MaxLibraryNameRunes {
		return fmt.Errorf("name must be 1 to %d characters", MaxLibraryNameRunes)
	}
	return validateGameName(name)
}
