package daemon

import (
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/protocol"
)

// A save the player deleted from this device. It is no failure: nothing is
// written in its place, nothing is deleted elsewhere, and its base stays, so
// that a save put back goes on from where it was (INV-3).

// deleted reports whether the save of b, that detection did not find, was
// deleted by the player: the disk that held it is there. A folder of Android
// that cannot be read says nothing of its saves.
func (o *Ops) deleted(found detect.Result, b *state.Binding) bool {
	if b.At == nil || absentCause(found, b.Adapter) != CauseSaveAbsent {
		return false
	}
	if o.driven() && !slices.ContainsFunc(found.Emulators, func(e detect.Emulator) bool { return e.Adapter.ID == b.Adapter }) {
		return false
	}
	return o.sameDisk(b.At)
}

// neverHeld reports whether the folder of b, that detection did not find, was
// only ever seen empty: its disk is noted with its first file. There was
// nothing to lose.
func (o *Ops) neverHeld(found detect.Result, b *state.Binding) bool {
	return !o.driven() && b.BaseVersionID == nil && b.At != nil && b.At.Volume == "" &&
		absentCause(found, b.Adapter) == CauseSaveAbsent && o.cfg.Volume(b.At.Dir) != ""
}

// onlyRemoved reports whether nothing else than its deletion keeps w out of
// the run.
func (w *work) onlyRemoved() bool {
	return w.failed && w.removed && w.cause == CauseSaveAbsent
}

// removedState is the state of b, whose save was deleted. A choice to make and
// a Version that waits in the queue are still told: they do not need the file.
func (o *Ops) removedState(st *state.State, b state.Binding, a *adapters.Adapter, key protocol.SaveKey) (string, string) {
	switch {
	case inConflict(saveState(st, key)):
		return StateConflict, ""
	case slices.ContainsFunc(st.Queue, func(e state.QueueEntry) bool {
		return !e.Detached && e.Adapter == b.Adapter && e.ProfileID == b.ProfileID && e.TitleID == b.TitleID
	}):
		return StateUploadPending, ""
	case b.BaseVersionID == nil && knownHead(st, key, o.fresh) == nil:
		return StateUpToDate, CauseEmpty // neither here nor in the account
	case o.chosenSlotID(st, a, b.TitleID) != b.SlotID:
		return StateBehind, CausePlaythroughWaiting
	}
	return StateBehind, CauseSaveRemoved
}
