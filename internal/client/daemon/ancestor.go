package daemon

import (
	"context"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// adoptAncestors gives its base to each Binding never synchronised whose
// content is an earlier Version of the Save: a copy of the save that the player
// put there before SyncSave, or that another tool brought. The account has gone
// on from it, so there is nothing to decide: the Head comes (INV-3 holds, the
// Service has that content already). The lineage is the one the Service
// recorded, no date enters it (INV-16). A content the Head does not come from
// stays without a base, and a Conflict opens (INV-4).
func (o *Ops) adoptAncestors(ctx context.Context, c *service.Client, st *state.State, ws []*work) {
	if !o.fresh {
		return
	}
	read := map[string]map[string]*string{} // save id -> Version -> parent
	for _, w := range ws {
		if w.failed || w.unstable || w.switching || w.local == nil || w.b.BaseVersionID != nil || inConflict(saveState(st, w.key)) {
			continue
		}
		head, ok := st.KnownHeadOf(w.key)
		sv := saveState(st, w.key)
		if !ok || head == *w.local || sv == nil || sv.SaveID == "" {
			continue
		}
		parents, done := read[sv.SaveID]
		if !done {
			// Without the history, the player decides, as before.
			if h, err := c.History(ctx, sv.SaveID); err == nil {
				parents = parentsOf(h)
			}
			read[sv.SaveID] = parents
		}
		if descends(parents, head, *w.local) {
			w.b.BaseVersionID, w.b.BaseSizeBytes = copyID(w.local), ptrInt(w.size)
		}
	}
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
