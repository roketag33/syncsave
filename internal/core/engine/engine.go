// Package engine decides what to do with a Binding from three Version ids
// (AD-08): its base (the last Version it committed or met as the Head), its
// local content and the known Head of its Save. The decision compares
// content ids only: no date, no clock enters it (INV-6, INV-16).
package engine

// Action is what the Daemon does with a Binding.
type Action int

// Actions.
const (
	// Nothing: the Binding is where it should be (when local equals the
	// Head, the caller moves the base to it).
	Nothing Action = iota
	// Upload: the Binding holds a new Version, based on the Head.
	Upload
	// Fetch: the Head moved and the Binding has not changed since its
	// base; the Head may be written into it.
	Fetch
	// Conflict: both the Binding and the Head changed since the base, to
	// different Versions; both are kept and the Player chooses (INV-4).
	Conflict
)

// String returns the name of the action in the local API and the CLI.
func (a Action) String() string {
	switch a {
	case Nothing:
		return "nothing"
	case Upload:
		return "upload"
	case Fetch:
		return "fetch"
	case Conflict:
		return "conflict"
	default:
		return "unknown"
	}
}

// Decide returns the action for a Binding. nil means none: no base yet, no
// file in scope locally, no Head. When the Head is unknown (offline, never
// committed), the caller passes the base as head.
//
// An absent local Version is never sent (a deletion is never propagated):
// it only lets a Head that moved be written. Otherwise, a local Version
// equal to the Head needs nothing, one equal to the base lets the Head be
// written, a Head equal to the base lets the local Version be sent, and a
// third Version on each side is a Conflict. A local change is never
// overwritten (INV-3): Fetch only comes when local is the base or nil.
func Decide(base, local, head *string) Action {
	if local == nil {
		if head != nil && !same(head, base) {
			return Fetch
		}
		return Nothing
	}
	switch {
	case same(local, head):
		return Nothing
	case same(local, base):
		return Fetch
	case same(head, base):
		return Upload
	default:
		return Conflict
	}
}

func same(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
