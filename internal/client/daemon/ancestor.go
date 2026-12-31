package daemon

import (
	"context"
	"slices"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/protocol"
)

// startAgain makes b the Binding of a save never synchronised, at another place
// than before: its base would make an old copy pass for what the player did
// since (INV-3). Its vault stays, and its Playthrough until the content tells.
// What waits to be sent goes on by itself.
func startAgain(st *state.State, b *state.Binding) {
	for i := range st.Queue {
		if e := &st.Queue[i]; e.Adapter == b.Adapter && e.ProfileID == b.ProfileID && e.TitleID == b.TitleID {
			e.Detached = true
		}
	}
	*b = state.Binding{Adapter: b.Adapter, ProfileID: b.ProfileID, TitleID: b.TitleID, SlotID: b.SlotID, Awaited: b.Awaited, Place: b.Place, At: b.At, Found: true, Vault: b.Vault}
}

// sameDisk reports whether the disk that held the save at p is still there: a
// save that is missing was then deleted, not taken away with its disk. A folder
// of Android that went away cannot be read at all.
func (o *Ops) sameDisk(p *state.Place) bool {
	return o.driven() || p != nil && p.Volume != "" && o.cfg.Volume(p.Dir) == p.Volume
}

// elsewhere reports whether sp is not the place at: another path, or the same
// one on another disk.
func (o *Ops) elsewhere(at *state.Place, sp spot) bool {
	if at.Dir != sp.dir || at.File != sp.file {
		return true
	}
	return !sp.vacant && !o.driven() && fsx.OtherVolume(at.Volume, o.cfg.Volume(sp.dir))
}

// ours reports whether the Playthrough of b is one of the Profile of this
// device: what somebody played before the Profile changed stays theirs.
func (o *Ops) ours(st *state.State, a *adapters.Adapter, b *state.Binding) bool {
	profile := profileOf(st)
	if b.SlotID == slotID(profile, protocol.MainID) {
		return true
	}
	base := o.keyWith(a, b.TitleID, "")
	return st.Library != nil && slices.ContainsFunc(st.Library.Playthroughs, func(p protocol.Playthrough) bool {
		return p.ID == b.SlotID && p.ProfileID == profile && p.Key == base
	})
}

// ofMain gives a content found, whose Playthrough has no save yet, to the main
// one: it was not played in the one the player just opened.
func (o *Ops) ofMain(st *state.State, w *work) {
	main := slotID(profileOf(st), protocol.MainID)
	if !w.b.Found || w.local == nil || w.b.BaseVersionID != nil || w.b.SlotID == main || !o.ours(st, w.a, w.b) || waitsUnsent(st, w.key) {
		return
	}
	if sv := saveState(st, w.key); sv != nil && sv.ServiceHead != nil {
		return
	}
	if _, ok := st.KnownHeadOf(w.key); ok {
		return
	}
	w.b.SlotID = main
	w.key = o.keyWith(w.a, w.b.TitleID, main)
	w.item.Key = w.key
}

// recognise finds, for each save without a base, the Playthrough and the
// Version of the account that its content is: the Head of one, or an earlier
// Version from which it goes on. The save then has its base, and there is
// nothing to decide: the player had put it there before SyncSave, or moved it.
// The Service has that content already, so nothing is lost when the Head
// replaces it (INV-3); the lineage is the one the Service recorded, no date
// enters it (INV-16). A content the account does not know stays without a base,
// and meets the Head in a Conflict (INV-4). Another Playthrough than the one of
// the folder is looked for once, where the save was found: in a folder the
// player opened one in, a content seen before is the game that starts again.
// There, only the last progress of another one is told, after a switch that did
// not see the save it replaced: it is that save, back.
func (o *Ops) recognise(ctx context.Context, c *service.Client, st *state.State, ws []*work) {
	if !o.fresh {
		return
	}
	var ids map[protocol.SaveKey]string // the id of each Save, read once
	histories := map[string]map[string]*string{}
	unread := false // something of the account could not be read
	parents := func(key protocol.SaveKey) map[string]*string {
		if ids == nil {
			ids = map[protocol.SaveKey]string{}
			out, err := c.Saves(ctx)
			unread = unread || err != nil
			for _, si := range out.Saves {
				ids[si.Key] = si.SaveID
			}
		}
		id := ids[key]
		if id == "" {
			return nil
		}
		if _, read := histories[id]; !read {
			// Without the history, the player decides.
			histories[id] = nil
			h, err := c.History(ctx, id)
			unread = unread || err != nil
			if err == nil {
				histories[id] = parentsOf(h)
			}
		}
		return histories[id]
	}
	for _, w := range ws {
		if w.failed || w.local == nil || w.b.BaseVersionID != nil || w.b.Switch != nil || inConflict(saveState(st, w.key)) {
			continue
		}
		own := []string{w.b.SlotID}
		current, earlier := own, own
		if (w.b.Found || w.b.Blind) && o.ours(st, w.a, w.b) {
			current = o.slotsOf(st, w.a, w.b)
		}
		if w.b.Found {
			earlier = current
		}
		slot, found := "", false
		for _, s := range current {
			if head, ok := st.KnownHeadOf(o.keyWith(w.a, w.b.TitleID, s)); ok && head == *w.local {
				slot, found = s, true
				break
			}
		}
		for _, s := range earlier {
			if found {
				break
			}
			key := o.keyWith(w.a, w.b.TitleID, s)
			if head, ok := st.KnownHeadOf(key); ok && descends(parents(key), head, *w.local) {
				slot, found = s, true
			}
		}
		if found || !unread {
			w.b.Found, w.b.Blind = false, false // its Playthrough is known from now on
		}
		if !found {
			continue
		}
		w.b.SlotID, w.b.BaseVersionID, w.b.BaseSizeBytes = slot, copyID(w.local), ptrInt(w.size)
		w.key = o.keyWith(w.a, w.b.TitleID, slot)
		w.item.Key = w.key
		if sv := st.SaveOf(w.key); sv.ServiceHead == nil {
			if head, ok := st.KnownHeadOf(w.key); ok {
				sv.ServiceHead = &head
			}
		}
	}
}

// slotsOf lists the SlotIDs of the Playthroughs of the game of b in the Profile
// of this device, the one of b first.
func (o *Ops) slotsOf(st *state.State, a *adapters.Adapter, b *state.Binding) []string {
	profile := profileOf(st)
	out := []string{b.SlotID}
	add := func(id string) {
		if s := slotID(profile, id); s != b.SlotID {
			out = append(out, s)
		}
	}
	add(protocol.MainID)
	if st.Library != nil {
		base := o.keyWith(a, b.TitleID, "")
		for _, p := range st.Library.Playthroughs {
			if p.ProfileID == profile && p.Key == base && p.ID != protocol.MainID {
				add(p.ID)
			}
		}
	}
	return out
}

func parentsOf(h protocol.HistoryResponse) map[string]*string {
	out := make(map[string]*string, len(h.Versions))
	for _, v := range h.Versions {
		out[v.VersionID] = v.ParentVersionID
	}
	return out
}

// descends reports whether id comes from the Version ancestor.
func descends(parents map[string]*string, id, ancestor string) bool {
	for range len(parents) + 1 {
		parent := parents[id]
		if parent == nil {
			return false
		}
		if id = *parent; id == ancestor {
			return true
		}
	}
	return false
}
