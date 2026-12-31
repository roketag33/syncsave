package e2e

import (
	"context"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// AD-25 with the real Service: a second playthrough starts from nothing on
// both Devices, each playthrough keeps its own progress, a Conflict may keep
// both sides, and a second Profile has the games of its own.
func TestE2EPlaythroughsAndProfiles(t *testing.T) {
	ctx := context.Background()
	p := newPair(t, nil)
	dirA, dirB := p.a.folderA("eden"), p.b.folderA("eden")
	sync := func(ops *daemon.Ops) daemon.SyncResult {
		t.Helper()
		res, err := ops.Sync(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	open := func(ops *daemon.Ops, req daemon.PlaythroughRequest) string {
		t.Helper()
		req.Adapter, req.TitleID, req.Use = "eden", synthtest.TitleA, true
		res, err := ops.PutPlaythrough(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range res.Games {
			for _, pt := range g.Playthroughs {
				if g.TitleID == synthtest.TitleA && pt.Active {
					return pt.ID
				}
			}
		}
		t.Fatalf("no active playthrough: %+v", res)
		return ""
	}
	holds := func(dir string) string { id, _ := content(t, dir); return id }
	playA := func(text string) string {
		synthtest.SwitchSave(t, p.a.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": text})
		return holds(dirA)
	}
	playB := func(text string) string {
		synthtest.SwitchSave(t, p.b.appdata, "eden", synthtest.ProfileB, synthtest.TitleA, map[string]string{"save.bin": text})
		return holds(dirB)
	}
	sync(p.b.ops)
	first := p.head
	if holds(dirA) != first || holds(dirB) != first {
		t.Fatal("the pair does not start from the same save")
	}
	second := open(p.a.ops, daemon.PlaythroughRequest{Name: "Deuxième"})
	sync(p.b.ops)
	if holds(dirA) == first || holds(dirB) == first || holds(dirA) != holds(dirB) {
		t.Fatalf("a new playthrough: A %v, B %v", tree(t, dirA), tree(t, dirB))
	}
	onB := playB("second playthrough, on B")
	sync(p.b.ops)
	sync(p.a.ops)
	if holds(dirA) != onB {
		t.Error("the second playthrough does not follow")
	}
	open(p.a.ops, daemon.PlaythroughRequest{ID: protocol.MainID})
	sync(p.b.ops)
	if holds(dirA) != first || holds(dirB) != first {
		t.Error("the first playthrough did not come back as it was")
	}

	// Both play apart: keeping both sides.
	left := playA("the side of A")
	sync(p.a.ops)
	right := playB("the side of B")
	if it := itemA(t, sync(p.b.ops), "eden"); it.State != daemon.StateConflict {
		t.Fatalf("no conflict: %+v", it)
	}
	if _, err := p.b.ops.ResolveKeepBoth(ctx, right); err != nil {
		t.Fatal(err)
	}
	if open := p.svc.openConflicts(t); len(open) != 0 {
		t.Errorf("open conflicts %+v", open)
	}
	sync(p.a.ops)
	if holds(dirA) != right || holds(dirB) != right {
		t.Error("the chosen side is not on both devices")
	}
	lib, err := p.a.ops.Library(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := ""
	for _, g := range lib.Games {
		for _, pt := range g.Playthroughs {
			if g.TitleID == synthtest.TitleA && pt.ID != protocol.MainID && pt.ID != second {
				other = pt.ID
			}
		}
	}
	if other == "" {
		t.Fatalf("the other side has no playthrough: %+v", lib)
	}
	open(p.a.ops, daemon.PlaythroughRequest{ID: other})
	if holds(dirA) != left {
		t.Error("the other side is lost")
	}
	open(p.a.ops, daemon.PlaythroughRequest{ID: protocol.MainID})
	sync(p.b.ops)

	// Another person on A only.
	lib, err = p.a.ops.PutProfile(ctx, protocol.Profile{Name: "Zoé"})
	if err != nil || len(lib.Profiles) != 2 {
		t.Fatalf("PutProfile = %+v, %v", lib, err)
	}
	if _, err := p.a.ops.UseProfile(ctx, lib.Profiles[1].ID); err != nil {
		t.Fatal(err)
	}
	hers := playA("Zoé plays")
	sync(p.a.ops)
	sync(p.b.ops)
	if holds(dirB) != right {
		t.Error("the save of a profile reached the device of another one")
	}
	if _, err := p.a.ops.UseProfile(ctx, protocol.MainID); err != nil {
		t.Fatal(err)
	}
	if holds(dirA) != right {
		t.Error("the save of the first profile did not come back")
	}
	if _, err := p.a.ops.UseProfile(ctx, lib.Profiles[1].ID); err != nil {
		t.Fatal(err)
	}
	if holds(dirA) != hers {
		t.Error("the save of the second profile did not come back")
	}
}
