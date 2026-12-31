package daemon

import (
	"cmp"
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Causes of the Ryujinx forks (story 3.2), with the state failed. The
// Daemon never writes the imkvdb index (E03-REQ-21): a game without an
// entry is launched once by the player, who then gets a first Binding
// (E03-REQ-23, E03-REQ-24).
// Assumption, to be confirmed by the user: the names of these causes, and
// the state failed for "launch the game once"; the desktop shows its
// generic text while it does not know them.
const (
	// CauseGameNotLaunched: a game of the account has no save in the fork on
	// this device; launching it once in the fork creates one.
	CauseGameNotLaunched = "game_not_launched"
	// CauseSaveIndexUnreadable: the imkvdb index of the fork cannot be read
	// or is truncated; nothing is sent nor written for this emulator.
	CauseSaveIndexUnreadable = detect.IndexUnreadable
	// CauseSaveIndexUnknownFormat: the imkvdb index of the fork is not of a
	// format this Daemon knows; nothing is sent nor written for it.
	CauseSaveIndexUnknownFormat = detect.IndexUnknownFormat
)

// noteAccountSaves records the keys of the Saves of the Player that the
// changes feed gave (st.AccountSaves): a full list replaces them, a partial
// one adds to them; sorted, without a double.
func noteAccountSaves(st *state.State, out protocol.ChangesResponse) {
	var keys []protocol.SaveKey
	if !out.Full {
		keys = slices.Clone(st.AccountSaves)
	}
	for _, si := range out.Saves {
		keys = append(keys, si.Key)
	}
	slices.SortFunc(keys, compareKeys)
	keys = slices.Compact(keys)
	if len(keys) == 0 {
		keys = nil
	}
	st.AccountSaves = keys
	if out.Full {
		st.AccountSavesListed = true
	}
}

// compareKeys orders Save keys by system, game, format family and slot.
func compareKeys(a, b protocol.SaveKey) int {
	return cmp.Or(
		cmp.Compare(a.System, b.System),
		cmp.Compare(a.TitleID, b.TitleID),
		cmp.Compare(a.FormatFamily, b.FormatFamily),
		cmp.Compare(a.Slot, b.Slot),
	)
}

// indexFailure is the failure of the imkvdb index of the emulator of the
// Adapter id, as detection found it; "" when it has none or is not found.
func indexFailure(found detect.Result, id string) string {
	for _, emu := range found.Emulators {
		if emu.Adapter.ID == id {
			return emu.IndexFailure
		}
	}
	return ""
}

// absentFailure is the cause and the message of a Binding whose Save
// detection did not find: the failure of the index of its emulator when it
// has one (E03-REQ-25, INV-9), else save_absent.
func absentFailure(found detect.Result, id string) (string, string) {
	switch cause := indexFailure(found, id); cause {
	case CauseSaveIndexUnreadable:
		return cause, "the save index of this emulator cannot be read; nothing is sent nor written for it"
	case CauseSaveIndexUnknownFormat:
		return cause, "the save index of this emulator is of an unknown format; nothing is sent nor written for it"
	}
	return CauseSaveAbsent, "the save folder is not on this device; nothing is sent nor written for it"
}

// absentCause is the cause of absentFailure.
func absentCause(found detect.Result, id string) string {
	cause, _ := absentFailure(found, id)
	return cause
}

// launchNeeded adds to saves, for each Ryujinx fork detected whose profile
// is chosen or that has none, and for each Save of the account (st.
// AccountSaves) of its system, slot and Save family that it has no Binding
// for, a Binding of the fork that waits, game_not_launched, or failed with
// its index (E03-REQ-23, E03-REQ-25). Nothing is written for it: the Daemon
// never adds an entry to the index (E03-REQ-21). A fork of several profiles
// without a choice adds nothing: the choice is asked already.
//
// Eden and its forks have the same wait for a game they show when the place of
// its save is not certain (detect.Emulator.Unplaced), and no emulator of this
// device holds the Save: with one, the player has it already. A game they do
// not show is not said to be missing: this device may not have it.
func (o *Ops) launchNeeded(st *state.State, found detect.Result, saves []StatusSave) []StatusSave {
	held := slices.Clone(saves)
	for _, emu := range found.Emulators {
		a := emu.Adapter
		eden := a.TranslationStrategy == adapters.StrategyEdenProfileUUID
		if !eden && a.TranslationStrategy != adapters.StrategyRyujinxIMKVDB {
			continue
		}
		profile, ok := forkProfile(st, emu)
		if !ok {
			continue
		}
		cause := emu.IndexFailure
		if cause == "" {
			cause = CauseGameNotLaunched
		}
		for _, key := range st.AccountSaves {
			if key != o.keyWith(a, key.TitleID, o.chosenSlotID(st, a, key.TitleID)) || !a.MatchTitle(key.TitleID) {
				continue
			}
			if slices.ContainsFunc(st.Bindings, func(b state.Binding) bool { return b.Adapter == a.ID && b.TitleID == key.TitleID }) {
				continue
			}
			if eden && (!slices.Contains(emu.Unplaced, key.TitleID) || slices.ContainsFunc(held, func(s StatusSave) bool { return s.Key == key })) {
				continue
			}
			if _, launched := findSave(emu, profile, key.TitleID); launched {
				// Launched since the last binding: the next sync binds it.
				continue
			}
			// Nothing failed: the save of the account waits for the player.
			sb := StatusBinding{Adapter: a.ID, DisplayName: a.DisplayName, ProfileID: profile, State: StateBehind, Cause: cause}
			if cause != CauseGameNotLaunched {
				sb.State = StateFailed
			}
			i := slices.IndexFunc(saves, func(s StatusSave) bool { return s.Key == key })
			if i < 0 {
				i = len(saves)
				saves = append(saves, StatusSave{Key: key, Bindings: []StatusBinding{}})
			}
			saves[i].Bindings = append(saves[i].Bindings, sb)
		}
	}
	return saves
}

// forkProfile is the profile of a detected fork, as chooseProfile gives it
// but without changing st: the stored choice while its folder exists or the
// fork has no profile, else its only profile, else "" when it has none. It
// reports false for a fork of several profiles without a choice.
func forkProfile(st *state.State, emu detect.Emulator) (string, bool) {
	if p, ok := st.Profiles[emu.Adapter.ID]; ok && (len(emu.Profiles) == 0 || slices.Contains(emu.Profiles, p)) {
		return p, true
	}
	switch len(emu.Profiles) {
	case 0:
		return "", true
	case 1:
		return emu.Profiles[0], true
	}
	return "", false
}
