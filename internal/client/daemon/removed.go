package daemon

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/protocol"
)

// A save the player deleted from this device. It is no failure: nothing is
// written in its place, nothing is deleted elsewhere, and its base stays, so
// that a save put back goes on from where it was (INV-3).

// absent is the cause and the message of b, whose save detection did not find:
// a folder the system does not let this program read says nothing of what it
// holds, before absentFailure.
func (o *Ops) absent(found detect.Result, b *state.Binding) (string, string) {
	switch {
	case o.hidden(b):
		return CauseFolderDenied, "the system does not let SyncSave read the folder of this save; nothing is sent nor written for it"
	case !o.driven() && o.unread[b.Adapter]:
		return CauseReadError, "the folders of this emulator cannot be read; nothing is sent nor written for it"
	}
	return absentFailure(found, b.Adapter)
}

// hidden reports whether the system refuses to show the emulator of b, or the
// folder that held its save.
func (o *Ops) hidden(b *state.Binding) bool {
	if o.driven() {
		return false
	}
	if o.barred[b.Adapter] {
		return true
	}
	if b.At == nil || b.At.Dir == "" {
		return false
	}
	_, err := o.detectFS().ReadDir(b.At.Dir)
	return errors.Is(err, fs.ErrPermission)
}

// readCause is the cause of a save folder that cannot be read.
func (o *Ops) readCause(err error) string {
	if !o.driven() && errors.Is(err, fs.ErrPermission) {
		return CauseFolderDenied
	}
	return CauseReadError
}

// deniedEmulators are the names of the programs whose folders the system does
// not show, as the last detection found them.
func (o *Ops) deniedEmulators() []string {
	var out []string
	for i := range o.cat.Adapters {
		if a := &o.cat.Adapters[i]; o.barred[a.ID] && !slices.Contains(out, a.Program()) {
			out = append(out, a.Program())
		}
	}
	return out
}

// deleted reports whether the save of b, that detection did not find, was
// deleted by the player: the disk that held it is there. A folder of Android
// that cannot be read says nothing of its saves.
func (o *Ops) deleted(found detect.Result, b *state.Binding) bool {
	if cause, _ := o.absent(found, b); b.At == nil || cause != CauseSaveAbsent {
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
	cause, _ := o.absent(found, b)
	return !o.driven() && b.BaseVersionID == nil && b.At != nil && b.At.Volume == "" &&
		cause == CauseSaveAbsent && o.cfg.Volume(b.At.Dir) != ""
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
