package daemon

import (
	"fmt"
	"hash/fnv"
	"io"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// What the player saves in a game leaves before the emulator closes: a long
// session, or an emulator left open, would otherwise keep it on this device
// alone. Nothing is ever written there while the emulator runs (INV-3).

const (
	// playLook is the period of the look at the saves of a running game. It
	// reads names, sizes and dates only, to know when to measure: what is sent
	// is decided on the content, as always (INV-6, INV-16).
	playLook = 15 * time.Second
	// playStill is how long a save stands still before it leaves. Assumption,
	// to be confirmed by the user, as the next one.
	playStill = time.Minute
	// playSpacing is the least time between two of these sends of an emulator:
	// each one is a Version that the Service keeps 30 days.
	playSpacing = 10 * time.Minute
	// playFiles bounds the files looked at in one save.
	playFiles = 4096
)

// playedSave is a save of a running game, as the last looks found it.
type playedSave struct {
	sum   uint64
	since time.Duration // since when it is as sum says
	told  uint64        // the sum already sent, or the one at the start
}

// savedInGame lists the running emulators with a save the player made since
// they started, that stands still and may leave now. Called with mu held.
func (o *Ops) savedInGame(st *state.State, now time.Duration) []string {
	if o.driven() || o.updateKind() == releasesign.KindMuOS || now-o.playLooked < playLook {
		return nil
	}
	o.playLooked = now
	var ids []string
	seen := map[bindingKey]bool{}
	saved := false
	for i := range st.Bindings {
		b := &st.Bindings[i]
		if !o.running[b.Adapter] || b.At == nil {
			continue
		}
		key := keyOf(*b)
		seen[key] = true
		sum := o.glance(b.At)
		p := o.played[key]
		switch {
		case p == nil:
			if o.played == nil {
				o.played = map[bindingKey]*playedSave{}
			}
			// The first save of a game this device did not know.
			saved = saved || !b.Awaited && o.play != nil && o.play.looked[b.Adapter]
			o.played[key] = &playedSave{sum: sum, since: now, told: sum}
		case sum != p.sum:
			p.sum, p.since, saved = sum, now, true
		case sum != p.told && now-p.since >= playStill:
			if last, ok := o.playSent[b.Adapter]; ok && now-last < playSpacing {
				continue
			}
			p.told = sum
			if !slices.Contains(ids, b.Adapter) {
				ids = append(ids, b.Adapter)
			}
		}
	}
	for key := range o.played {
		if !seen[key] {
			delete(o.played, key)
		}
	}
	o.playLookedAt(now, saved, len(seen) > 0)
	for _, id := range ids {
		if o.playSent == nil {
			o.playSent = map[string]time.Duration{}
		}
		o.playSent[id] = now
	}
	return ids
}

// glance sums up the save at p without reading it: the names, sizes and dates
// of its files. A save that is not there, or that cannot be listed, is as any
// other one: it changes when it comes.
func (o *Ops) glance(p *state.Place) uint64 {
	h := fnv.New64a()
	fsys := o.saveFS()
	if p.File != "" {
		if fi, err := fsys.Stat(filepath.Join(p.Dir, p.File)); err == nil {
			fmt.Fprintln(h, fi.Size(), fi.ModTime().UnixNano())
		}
		return h.Sum64()
	}
	left := playFiles
	var walk func(dir, rel string)
	walk = func(dir, rel string) {
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if left--; left < 0 {
				return
			}
			name := path.Join(rel, e.Name())
			if e.IsDir() {
				walk(filepath.Join(dir, e.Name()), name)
				continue
			}
			if fi, err := e.Info(); err == nil {
				fmt.Fprintln(h, name, fi.Size(), fi.ModTime().UnixNano())
			} else {
				_, _ = io.WriteString(h, name)
			}
		}
	}
	walk(p.Dir, "")
	return h.Sum64()
}
