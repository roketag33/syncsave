package state

import "strings"

// GameRef names a Save the same way on every Device of a Player: its system
// and the reference its Adapter reads (for Switch, the canonical TitleID).
type GameRef struct {
	System string `json:"system"`
	Ref    string `json:"ref"`
}

// GameBinding is a Game the player confirmed for a reference (story 3.3).
// Name is empty when the player gave none. Pending is true until the
// Service kept it. Refused is the problem code with which the Service
// refused it for good: it then applies on this Device only.
type GameBinding struct {
	System  string `json:"system"`
	Ref     string `json:"ref"`
	GameID  string `json:"game_id"`
	Name    string `json:"name,omitempty"`
	Pending bool   `json:"pending,omitempty"`
	Refused string `json:"refused,omitempty"`
}

// GameBindingOf returns the confirmed binding of a reference, or nil. The
// reference is compared without case: a TitleID may be read in either.
func (s *State) GameBindingOf(system, ref string) *GameBinding {
	for i := range s.GameBindings {
		b := &s.GameBindings[i]
		if b.System == system && strings.EqualFold(b.Ref, ref) {
			return b
		}
	}
	return nil
}

// Ignored reports whether the player ignored the Save of a reference on
// this Device.
func (s *State) Ignored(system, ref string) bool {
	for _, g := range s.IgnoredGames {
		if g.System == system && strings.EqualFold(g.Ref, ref) {
			return true
		}
	}
	return false
}
