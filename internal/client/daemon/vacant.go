package daemon

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/version"
)

// The first save of a game this device has and never played: detection gives
// its place (detect.Save.Vacant) and the synchronisation creates it there.

// wanted lists, for each Adapter, the Saves of the account this device may
// receive: not the ones it already had, sent or not, whose deletion here is
// not undone, nor the ones ignored here.
func (o *Ops) wanted(st *state.State) map[string]map[string]bool {
	type game struct{ system, title string }
	had := map[bindingKey]bool{}
	played := map[game][]string{} // the families of the saves the player has here
	for _, b := range append(slices.Clone(st.Bindings), st.KeptBases...) {
		if b.BaseVersionID == nil && b.Awaited {
			continue
		}
		had[bindingKey{adapter: b.Adapter, title: b.TitleID}] = true
		if a, ok := o.cat.Lookup(b.Adapter); ok {
			g := game{a.System, b.TitleID}
			played[g] = append(played[g], o.cat.SaveFamily(a.FormatFamily))
		}
	}
	out := map[string]map[string]bool{}
	for i := range o.cat.Adapters {
		a := &o.cat.Adapters[i]
		for _, key := range st.AccountSaves {
			if key != o.keyWith(a, key.TitleID, o.chosenSlotID(st, a, key.TitleID)) ||
				had[bindingKey{adapter: a.ID, title: key.TitleID}] || st.Ignored(key.System, key.TitleID) {
				continue
			}
			// The player has this game in an emulator that keeps its saves another
			// way: a save put in this one would only be a second progress to
			// follow.
			if fams := played[game{key.System, key.TitleID}]; len(fams) > 0 && !slices.Contains(fams, key.FormatFamily) {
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

// wantedNow is wanted for the state on disk, nil when it cannot be read.
func (o *Ops) wantedNow() map[string]map[string]bool {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil
	}
	return o.wanted(st)
}

// wantsMore reports whether now holds a Save that before does not.
func wantsMore(before, now map[string]map[string]bool) bool {
	for adapter, titles := range now {
		for title := range titles {
			if !before[adapter][title] {
				return true
			}
		}
	}
	return false
}

// writeFirst writes the Version head as the first save of w. Whatever took
// its place since the detection stays there (fsx.ErrLocalChanged): the next
// synchronisation finds it and opens a Conflict (INV-3, INV-4).
func (o *Ops) writeFirst(w *work, archive, head string) (fsx.Result, error) {
	var res fsx.Result
	var err error
	running := o.isRunning(w.a)
	if w.a.TranslationStrategy == adapters.StrategyDolphinGCI {
		file, err := o.gciFile(w, archive, head)
		if err != nil {
			return res, err
		}
		w.file = file
		running = o.gciTaken(running, w.dir, w.b.TitleID)
	}
	if w.a.SavesInFiles() {
		res, err = fsx.ApplyFirstFile(fsx.FileParams{
			FS: o.saveFS(), Dir: w.dir, File: w.file, Name: w.a.VersionFile(), ArchivePath: archive, TargetID: head,
			MaxSize: maxVersionBytes, IsRunning: running,
		})
	} else {
		res, err = fsx.ApplyFirst(fsx.Params{
			FS: o.saveFS(), Dir: w.dir, ArchivePath: archive, TargetID: head, Patterns: w.a.SavePatterns,
			MaxSize: maxVersionBytes, IsRunning: running,
		})
	}
	if res.Written {
		w.vacant = false
	}
	return res, err
}

// gciFile returns the name of the GCI file of the Version head, read in the
// file itself, which must be a save of the game of w.
func (o *Ops) gciFile(w *work, archive, head string) (string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var data gciHead
	if _, err := version.Walk(f, head, maxVersionBytes, func(vf version.File) (io.WriteCloser, error) {
		if vf.Path != w.a.VersionFile() {
			return nil, fsx.ErrNotFileVersion
		}
		return &data, nil
	}); err != nil {
		return "", err
	}
	title, name, err := detect.GCIFile(data.start.Bytes(), data.size)
	if err != nil || title != w.b.TitleID {
		return "", fmt.Errorf("%w: the save does not name its file", version.ErrNotPortable)
	}
	return name, nil
}

// gciTaken adds to the check of the emulator, done again just before the file
// is put in place, that no card got a file of the game since the detection:
// under another name, Dolphin would find two. The write then waits, and the
// next synchronisation finds that file.
func (o *Ops) gciTaken(running func() (bool, error), dir, title string) func() (bool, error) {
	return func() (bool, error) {
		if running != nil {
			if on, err := running(); on || err != nil {
				return on, err
			}
		}
		return detect.GCIPresent(o.saveFS(), dir, title)
	}
}

// gciHead keeps the beginning of a file and counts its bytes.
type gciHead struct {
	start bytes.Buffer
	size  int64
}

func (h *gciHead) Write(b []byte) (int, error) {
	if n := 64 - h.start.Len(); n > 0 {
		h.start.Write(b[:min(n, len(b))])
	}
	h.size += int64(len(b))
	return len(b), nil
}

func (*gciHead) Close() error { return nil }
