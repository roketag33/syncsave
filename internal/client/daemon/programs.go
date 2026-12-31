package daemon

import (
	"path/filepath"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// A portable emulator keeps its data beside its own executable, wherever the
// player put it: no list of usual places holds it. The device learns that place
// when it sees the emulator run, so that the player has nothing to show.

// learnPrograms records in st the folder of the executable of each running
// emulator that may be portable, and reports whether one is new. Each start of
// an emulator is asked once.
func (o *Ops) learnPrograms(st *state.State, running map[string]bool) bool {
	changed := false
	for id := range running {
		if o.running[id] {
			continue
		}
		a, ok := o.cat.Lookup(id)
		if !ok || len(a.Portable) == 0 || st.ManualRoots[id] != "" {
			continue
		}
		dir := ""
		for _, name := range a.Processes[o.cfg.GOOS] {
			if dir = o.cfg.ProgramFolder(name); dir != "" {
				break
			}
		}
		if dir == "" || dir == st.Programs[id] {
			continue
		}
		o.moveRoot(st, a, func() {
			if st.Programs == nil {
				st.Programs = map[string]string{}
			}
			st.Programs[id] = dir
		})
		changed = true
	}
	return changed
}

// moveRoot applies a change of where the data of an Adapter is. In another
// folder than before, its saves are those of a folder never synchronised: they
// are compared with the account, never taken for a change of the ones the other
// folder held (INV-3, INV-4).
func (o *Ops) moveRoot(st *state.State, a *adapters.Adapter, change func()) {
	before, had := detect.RootOf(a, o.detectEnv(st))
	change()
	if after, has := detect.RootOf(a, o.detectEnv(st)); had && has && after != before {
		forgetBases(st, a.ID)
	}
}

// linkByHand records the folder the player showed for the program of a: its
// data, or the folder of the emulator, which may hold them.
func (o *Ops) linkByHand(st *state.State, a *adapters.Adapter, dir string) {
	for i := range o.cat.Adapters {
		same := &o.cat.Adapters[i]
		if same.Program() != a.Program() {
			continue
		}
		o.moveRoot(st, same, func() {
			st.ManualRoots[same.ID] = detect.RootIn(savefs.Or(o.cfg.FS), same, filepath.Clean(dir))
		})
	}
}
