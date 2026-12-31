package daemon

import (
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/fsx"
)

// The first save of a game this device has and never played: detection gives
// its place (detect.Save.Vacant) and the synchronisation creates it there.

// wanted lists, for each Adapter, the Saves of the account this device may
// receive: not the ones it already had, sent or not, whose deletion here is
// not undone, nor the ones ignored here.
func (o *Ops) wanted(st *state.State) map[string]map[string]bool {
	had := map[bindingKey]bool{}
	for _, b := range append(slices.Clone(st.Bindings), st.KeptBases...) {
		if b.BaseVersionID != nil || !b.Awaited {
			had[bindingKey{adapter: b.Adapter, title: b.TitleID}] = true
		}
	}
	out := map[string]map[string]bool{}
	for i := range o.cat.Adapters {
		a := &o.cat.Adapters[i]
		for _, key := range st.AccountSaves {
			if key.System != a.System || key.Slot != a.Slot || key.FormatFamily != o.cat.SaveFamily(a.FormatFamily) ||
				had[bindingKey{adapter: a.ID, title: key.TitleID}] || st.Ignored(key.System, key.TitleID) {
				continue
			}
			if out[a.ID] == nil {
				out[a.ID] = map[string]bool{}
			}
			out[a.ID][key.TitleID] = true
		}
	}
	return out
}

// writeFirst writes the Version head as the first save of w. Whatever took
// its place since the detection stays there (fsx.ErrLocalChanged): the next
// synchronisation finds it and opens a Conflict (INV-3, INV-4).
func (o *Ops) writeFirst(w *work, archive, head string) (fsx.Result, error) {
	var res fsx.Result
	var err error
	if w.a.SavesInFiles() {
		res, err = fsx.ApplyFirstFile(fsx.FileParams{
			FS: o.saveFS(), Dir: w.dir, File: w.file, Name: w.a.VersionFile(), ArchivePath: archive, TargetID: head,
			MaxSize: maxVersionBytes, IsRunning: o.isRunning(w.a),
		})
	} else {
		res, err = fsx.ApplyFirst(fsx.Params{
			FS: o.saveFS(), Dir: w.dir, ArchivePath: archive, TargetID: head, Patterns: w.a.SavePatterns,
			MaxSize: maxVersionBytes, IsRunning: o.isRunning(w.a),
		})
	}
	if res.Written {
		w.vacant = false
	}
	return res, err
}
