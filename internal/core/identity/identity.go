// Package identity resolves which Game a Save belongs to (AD-08). A Save is
// identified at one of three levels, from the strongest: an internal id read
// from its path (a Switch TitleID), a hash of the ROM content (story 3.5),
// or a binding the player confirmed. Anything weaker is only a proposal: the
// Save is held, neither sent nor written, until the player confirms it
// (INV-1). No level ever reads a clock or a modification date (INV-6).
package identity

// Levels of an identity, from the strongest.
const (
	LevelInternalID = "internal_id"
	LevelROMHash    = "rom_hash"
	LevelConfirmed  = "confirmed"
	LevelProposed   = "proposed"
)

// Sources of the name of a Game.
const (
	NameSourceCatalog = "catalog"
	NameSourcePlayer  = "player"
	// NameSourceDevice: read on this device, in what the emulator keeps.
	NameSourceDevice = "device"
)

// Ref names a Save the same way on every Device of a Player: its system and
// the reference its Adapter reads (for Switch, the canonical TitleID).
type Ref struct {
	System string `json:"system"`
	Ref    string `json:"ref"`
}

// Evidence is what a Device knows about the Game of a Save. KeyFamily is the
// key family of its Adapter; InternalID, ROMHash and Proposed are empty when
// unknown.
type Evidence struct {
	Ref        Ref
	KeyFamily  string
	InternalID string
	ROMHash    string
	Proposed   string
	// Container is true for a Save that holds the saves of several Games, a
	// shared memory card (story 3.6): it names no Game, so it is never to
	// confirm; its level stays the one of its evidence.
	Container bool
	// DeviceName is the name this device keeps of the Game, "" for none: it
	// names the Game when neither the player nor the catalogue does, and is
	// no evidence of its identity.
	DeviceName string
}

// Binding is a Game the player confirmed for a Ref, with the name the player
// gave it (empty when none).
type Binding struct {
	Ref    Ref
	GameID string
	Name   string
}

// Names gives the name of a Game from its key family and canonical id.
type Names interface {
	Name(keyFamily, gameID string) (string, bool)
}

// Identity is the resolved Game of a Save.
type Identity struct {
	// GameID is the canonical id of the Game; it may be empty when the
	// identity is only proposed.
	GameID string
	// Level is one of the Level constants.
	Level string
	// Name is empty when neither the player, the catalogue nor this device
	// names it.
	Name string
	// NameSource is one of the NameSource constants, or empty.
	NameSource string
	// ToConfirm is true when the player should confirm or name the Game.
	ToConfirm bool
	// Held is true when the Save must be neither sent nor written until the
	// player confirms its Game (INV-1).
	Held bool
}

// Resolve returns the identity of a Save. A confirmed binding never replaces
// a stronger level: it only names the Game. names and confirmed may be nil.
func Resolve(e Evidence, names Names, confirmed *Binding) Identity {
	var id Identity
	switch {
	case e.InternalID != "":
		id.GameID, id.Level = e.InternalID, LevelInternalID
	case e.ROMHash != "":
		id.GameID, id.Level = e.ROMHash, LevelROMHash
	case confirmed != nil && confirmed.GameID != "":
		id.GameID, id.Level = confirmed.GameID, LevelConfirmed
	default:
		id.GameID, id.Level, id.Held = e.Proposed, LevelProposed, true
	}
	switch {
	case confirmed != nil && confirmed.Name != "":
		id.Name, id.NameSource = confirmed.Name, NameSourcePlayer
	case names != nil && id.GameID != "":
		if name, ok := names.Name(e.KeyFamily, id.GameID); ok && name != "" {
			id.Name, id.NameSource = name, NameSourceCatalog
		}
	}
	if id.Name == "" && e.DeviceName != "" {
		id.Name, id.NameSource = e.DeviceName, NameSourceDevice
	}
	id.ToConfirm = !e.Container && (id.Held || (id.Name == "" && confirmed == nil))
	return id
}
