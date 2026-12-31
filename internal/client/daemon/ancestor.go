package daemon

import (
	"context"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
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
	*b = state.Binding{Adapter: b.Adapter, ProfileID: b.ProfileID, TitleID: b.TitleID, SlotID: b.SlotID, Awaited: b.Awaited, Place: b.Place, At: b.At, Vault: b.Vault}
}

// recognise finds, for each save without a base, the Playthrough and the
// Version of the account that its content is: the Head of one, or an earlier
// Version from which it goes on. The save then has its base, and there is
// nothing to decide: the player had put it there before SyncSave, or moved it.
// The Service has that content already, so nothing is lost when the Head
// replaces it (INV-3); the lineage is the one the Service recorded, no date
// enters it (INV-16). A content the account does not know stays without a base,
// and meets the Head in a Conflict (INV-4).
func (o *Ops) recognise(ctx context.Context, c *service.Client, st *state.State, ws []*work) {
	if !o.fresh {
		return
	}
	var ids map[protocol.SaveKey]string // the id of each Save, read once
	histories := map[string]map[string]*string{}
	parents := func(key protocol.SaveKey) map[string]*string {
		if ids == nil {
			ids = map[protocol.SaveKey]string{}
			if out, err := c.Saves(ctx); err == nil {
				for _, si := range out.Saves {
					ids[si.Key] = si.SaveID
				}
			}
		}
		id := ids[key]
		if id == "" {
			return nil
		}
		if _, read := histories[id]; !read {
			// Without the history, the player decides.
			histories[id] = nil
			if h, err := c.History(ctx, id); err == nil {
				histories[id] = parentsOf(h)
			}
		}
		return histories[id]
	}
	for _, w := range ws {
		if w.failed || w.local == nil || w.b.BaseVersionID != nil || w.b.Switch != nil || inConflict(saveState(st, w.key)) {
			continue
		}
		slots := o.slotsOf(st, w.a, w.b)
		slot, found := "", false
		for _, s := range slots {
			if head, ok := st.KnownHeadOf(o.keyWith(w.a, w.b.TitleID, s)); ok && head == *w.local {
				slot, found = s, true
				break
			}
		}
		for _, s := range slots {
			if found {
				break
			}
			key := o.keyWith(w.a, w.b.TitleID, s)
			if head, ok := st.KnownHeadOf(key); ok && descends(parents(key), head, *w.local) {
				slot, found = s, true
			}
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
