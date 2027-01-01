package daemon

import (
	"errors"
	"io/fs"
	"os"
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
// an emulator is asked once. A folder the player showed stands for the program
// as long as it is there: moved, the program is followed where it runs.
func (o *Ops) learnPrograms(st *state.State, running map[string]bool) bool {
	changed := false
	for id := range running {
		if o.running[id] {
			continue
		}
		a, ok := o.cat.Lookup(id)
		if !ok {
			continue
		}
		changed = o.learnLauncher(st, a) || changed
		if len(a.Portable) == 0 {
			continue
		}
		shown := st.ManualRoots[id]
		if shown != "" {
			if _, err := os.Stat(shown); !errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		dir := ""
		for _, name := range a.Processes[o.cfg.GOOS] {
			if dir = o.cfg.ProgramFolder(name); dir != "" {
				break
			}
		}
		if dir == "" || dir == st.Programs[id] && shown == "" {
			continue
		}
		for i := range o.cat.Adapters {
			if same := &o.cat.Adapters[i]; shown != "" && same.Program() == a.Program() {
				delete(st.ManualRoots, same.ID)
			}
		}
		if st.Programs == nil {
			st.Programs = map[string]string{}
		}
		st.Programs[id] = dir
		changed = true
	}
	return changed
}

// linkByHand records the folder the player showed for the program of a: its
// data, or the folder of the emulator, which may hold them.
func (o *Ops) linkByHand(st *state.State, a *adapters.Adapter, dir string) {
	for i := range o.cat.Adapters {
		same := &o.cat.Adapters[i]
		if same.Program() == a.Program() {
			st.ManualRoots[same.ID] = detect.RootIn(savefs.Or(o.cfg.FS), same, filepath.Clean(dir))
		}
	}
}
