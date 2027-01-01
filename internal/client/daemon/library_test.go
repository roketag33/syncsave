package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// slotKey is key for the Playthrough, or the Profile, id.
func slotKey(key protocol.SaveKey, id string) protocol.SaveKey {
	key.Slot += "_" + id
	return key
}

func (f *fixture) playthrough(req daemon.PlaythroughRequest) daemon.LibraryResult {
	f.t.Helper()
	res, err := f.ops.PutPlaythrough(context.Background(), req)
	if err != nil {
		f.t.Fatalf("PutPlaythrough(%+v): %v", req, err)
	}
	return res
}

func (f *fixture) library() daemon.LibraryResult {
	f.t.Helper()
	res, err := f.ops.Library(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// gameOf returns the game of a library.
func gameOf(t *testing.T, res daemon.LibraryResult, title string) daemon.LibraryGame {
	t.Helper()
	for _, g := range res.Games {
		if g.TitleID == title {
			return g
		}
	}
	t.Fatalf("no game %s in %+v", title, res)
	return daemon.LibraryGame{}
}

func activeID(t *testing.T, res daemon.LibraryResult, title string) string {
	t.Helper()
	for _, p := range gameOf(t, res, title).Playthroughs {
		if p.Active {
			return p.ID
		}
	}
	t.Fatalf("no active playthrough in %+v", res)
	return ""
}

func wantHead(t *testing.T, svc *servicetest.Service, key protocol.SaveKey, content []byte) {
	t.Helper()
	if head, _ := svc.Head(key); head != fileVersion(t, content) {
		t.Errorf("Head of %s is %q, want the one of its last progress", key.Slot, head)
	}
}

func wantFile(t *testing.T, p string, content []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	switch {
	case content == nil && !errors.Is(err, os.ErrNotExist):
		t.Errorf("a save is there (%d bytes, %v), want none", len(got), err)
	case content != nil && !bytes.Equal(got, content):
		t.Errorf("the save is not the expected one (%d bytes, %v)", len(got), err)
	}
}

var (
	progress1 = synthtest.NDSSave("first playthrough")
	progress2 = synthtest.NDSSave("second playthrough")
	newOne    = daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, Name: "Deuxième", Use: true}
)

// melonAlone is one Device whose DS game is at the Service.
func melonAlone(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	svc := servicetest.New(t)
	f := newFixture(t)
	f.melon()
	retroWrite(t, f.melonFile(), progress1)
	f.enroll(svc)
	f.sync()
	wantHead(t, svc, ndsKey, progress1)
	return f, svc
}

// AD-25: a new playthrough starts the game from nothing; each one keeps its
// own progress, and coming back brings it back byte for byte.
func TestPlaythroughsKeepTheirOwnProgress(t *testing.T) {
	f, svc := melonAlone(t)
	res := f.playthrough(newOne)
	id := activeID(t, res, ndsHash)
	if !protocol.ValidLibraryID(id) || svc.ActivePlaythrough(servicetest.PlayerID, protocol.MainID, ndsKey) != id {
		t.Fatalf("active playthrough %q", id)
	}
	wantFile(t, f.melonFile(), nil)
	f.vaulted("melonds", ndsHash, fileVersion(t, progress1))
	// The game keeps its name while its playthrough has no save yet.
	if games, err := f.ops.Games(context.Background()); err != nil || !slices.ContainsFunc(games.Games, func(g daemon.GameResult) bool {
		return g.Ref == ndsHash && g.Name != "" && !g.Held
	}) {
		t.Errorf("games %+v, %v", games, err)
	}
	if it := f.sync()[melonItem]; it.State != daemon.StateUpToDate || it.Error != "" {
		t.Errorf("before the first save of the new playthrough: %+v", it)
	}
	if g := gameOf(t, f.library(), ndsHash); len(g.Playthroughs) != 2 || !g.Playthroughs[0].Started || g.Playthroughs[0].Here ||
		g.Playthroughs[1].Name != "Deuxième" || g.Playthroughs[1].Started || !g.Playthroughs[1].Here {
		t.Errorf("library %+v", g)
	}

	retroWrite(t, f.melonFile(), progress2)
	if it := f.sync()[melonItem]; !sent(it) || it.Key != slotKey(ndsKey, id) {
		t.Fatalf("second playthrough: %+v", it)
	}
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
	wantHead(t, svc, ndsKey, progress1)

	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	wantFile(t, f.melonFile(), progress1)
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: id, Use: true})
	wantFile(t, f.melonFile(), progress2)
	if n := len(svc.Versions(ndsKey)) + len(svc.Versions(slotKey(ndsKey, id))); n != 2 {
		t.Errorf("%d Versions, want one per playthrough: a switch sends nothing", n)
	}
	noFileLeftovers(t, filepath.Dir(f.melonFile()))
}

// INV-3: a progress not sent yet goes to its own playthrough before the folder
// changes; without the Service, nothing changes at all.
func TestSwitchSendsFirst(t *testing.T) {
	f, svc := melonAlone(t)
	unsent := synthtest.NDSSave("played, not sent")
	retroWrite(t, f.melonFile(), unsent)

	svc.Down()
	if _, err := f.ops.PutPlaythrough(context.Background(), newOne); err == nil {
		t.Error("a playthrough was created without the Service")
	}
	wantFile(t, f.melonFile(), unsent)

	svc.Up()
	id := activeID(t, f.playthrough(newOne), ndsHash)
	wantHead(t, svc, ndsKey, unsent)
	wantFile(t, f.melonFile(), nil)
	if _, ok := svc.Head(slotKey(ndsKey, id)); ok {
		t.Error("the new playthrough has a save already")
	}

	// The choice made elsewhere, seen while the Service refuses the upload: the
	// folder waits with its progress.
	again := synthtest.NDSSave("again")
	retroWrite(t, f.melonFile(), again)
	svc.FailNextCommit(http.StatusServiceUnavailable, protocol.CodeTooManyUploads)
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	wantFile(t, f.melonFile(), again)
	f.sync()
	wantHead(t, svc, slotKey(ndsKey, id), again)
	wantFile(t, f.melonFile(), unsent)
}

// AD-07: nothing changes under a running emulator; what it saves meanwhile
// goes to the playthrough that was open.
func TestSwitchWaitsForTheEmulator(t *testing.T) {
	f, svc := melonAlone(t)
	f.procs.set("melonds.exe")
	id := activeID(t, f.playthrough(newOne), ndsHash)
	wantFile(t, f.melonFile(), progress1)
	if it := f.sync()[melonItem]; it.State != daemon.StateBehind || it.Cause != daemon.CauseEmulatorRunning {
		t.Errorf("while melonDS runs: %+v", it)
	}
	late := synthtest.NDSSave("saved in the open game")
	retroWrite(t, f.melonFile(), late)
	f.procs.set()
	f.sync()
	wantHead(t, svc, ndsKey, late)
	if _, ok := svc.Head(slotKey(ndsKey, id)); ok {
		t.Error("the progress of the first playthrough went to the second")
	}
	wantFile(t, f.melonFile(), nil)
}

// The choice follows the account: another Device opens the same playthrough,
// once its own progress is safe in the one it played.
func TestSwitchFollowsTheAccount(t *testing.T) {
	a, svc := melonAlone(t)
	b := newFixture(t)
	b.melon()
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	wantFile(t, b.melonFile(), progress1)

	id := activeID(t, a.playthrough(newOne), ndsHash)
	retroWrite(t, a.melonFile(), progress2)
	a.sync()

	mine := synthtest.NDSSave("played on b before it knew")
	retroWrite(t, b.melonFile(), mine)
	b.sync()
	wantHead(t, svc, ndsKey, mine)
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
	wantFile(t, b.melonFile(), progress2)

	// A new Device takes the active playthrough at once.
	c := newFixture(t)
	c.melon()
	c.enrollToken(svc, servicetest.Token2)
	c.sync()
	c.sync()
	wantFile(t, c.melonFile(), progress2)
}

// AD-25: "keep both" gives the other side its own playthrough, and the same
// choice made again after a failure keeps it once.
func TestResolveKeepBoth(t *testing.T) {
	a, svc := melonAlone(t)
	b := newFixture(t)
	b.melon()
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	onA, onB := synthtest.NDSSave("one side"), synthtest.NDSSave("the other side")
	retroWrite(t, a.melonFile(), onA)
	a.sync()
	retroWrite(t, b.melonFile(), onB)
	if it := b.sync()[melonItem]; it.State != daemon.StateConflict {
		t.Fatalf("no conflict: %+v", it)
	}

	// The choice fails once the other side is kept, then is made again.
	svc.LoseNextLibraryWrite()
	svc.FailNextCommit(http.StatusServiceUnavailable, protocol.CodeTooManyUploads)
	if _, err := b.ops.ResolveKeepBoth(context.Background(), fileVersion(t, onB)); err == nil {
		t.Fatal("the other side could not be kept, yet the conflict closed")
	}
	if len(svc.Conflicts(ndsKey)) != 1 {
		t.Fatal("the conflict closed before the other side was kept")
	}
	if _, err := b.ops.ResolveKeepBoth(context.Background(), fileVersion(t, onB)); err != nil {
		t.Fatal(err)
	}
	if cs := svc.Conflicts(ndsKey); len(cs) != 0 {
		t.Errorf("conflicts still open: %+v", cs)
	}
	wantHead(t, svc, ndsKey, onB)
	wantFile(t, b.melonFile(), onB)
	lib := svc.Library(servicetest.PlayerID)
	if len(lib.Playthroughs) != 1 || lib.Playthroughs[0].Name == "" || len(lib.Active) != 0 {
		t.Fatalf("library %+v", lib)
	}
	other := lib.Playthroughs[0].ID
	wantHead(t, svc, slotKey(ndsKey, other), onA)
	a.sync()
	wantFile(t, a.melonFile(), onB)
	a.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: other, Use: true})
	wantFile(t, a.melonFile(), onA)
	b.sync()
	wantFile(t, b.melonFile(), onA)
}

// Profiles: each person has every game of their own, on the same folders.
func TestProfilesHaveTheirOwnGames(t *testing.T) {
	f, svc := synced(t)
	eden := func() string { return f.idOf("eden", synthtest.TitleA) }
	before := eden()
	res, err := f.ops.PutProfile(context.Background(), protocol.Profile{Name: "Zoé"})
	if err != nil || len(res.Profiles) != 2 || res.Profile != protocol.MainID {
		t.Fatalf("PutProfile = %+v, %v", res, err)
	}
	if eden() != before {
		t.Fatal("creating a profile changed a save")
	}
	zoe := res.Profiles[1].ID
	if _, err := f.ops.UseProfile(context.Background(), zoe); err != nil {
		t.Fatal(err)
	}
	for _, emu := range []string{"eden", "lichii"} {
		for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
			if m, err := version.Build(f.dir(emu, title), []string{"**"}); err != nil || len(m.Files) != 0 {
				t.Errorf("%s/%s still holds the save of the other profile: %v, %v", emu, title, m.Files, err)
			}
		}
	}
	hers := f.play("eden", synthtest.TitleA, "Zoé plays")
	f.sync()
	if head, _ := svc.Head(slotKey(keyA(), zoe)); head != hers {
		t.Errorf("Head of the profile %q, want %q", head, hers)
	}
	if got := f.idOf("lichii", synthtest.TitleA); got != hers {
		t.Errorf("Lichii holds %s, want what Eden saved", got)
	}
	if head, _ := svc.Head(keyA()); head != before {
		t.Errorf("the save of the first profile moved to %s", head)
	}
	if _, err := f.ops.UseProfile(context.Background(), protocol.MainID); err != nil {
		t.Fatal(err)
	}
	if eden() != before || f.idOf("lichii", synthtest.TitleA) != before {
		t.Error("the save of the first profile did not come back")
	}
	if _, err := f.ops.UseProfile(context.Background(), "aaaaaaaa"); err == nil {
		t.Error("an unknown profile was accepted")
	}
	if _, err := f.ops.PutProfile(context.Background(), protocol.Profile{ID: protocol.MainID, Name: "Moi", Archived: true}); err == nil {
		t.Error("the main profile was archived")
	}
}

// A copy starts from the progress of the active playthrough.
func TestPlaythroughCopy(t *testing.T) {
	f, svc := melonAlone(t)
	req := newOne
	req.Copy = true
	id := activeID(t, f.playthrough(req), ndsHash)
	wantFile(t, f.melonFile(), progress1)
	wantHead(t, svc, slotKey(ndsKey, id), progress1)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	wantHead(t, svc, slotKey(ndsKey, id), progress2)
	wantHead(t, svc, ndsKey, progress1)
}

// A power cut between the write of a switch and its record: the folder holds
// the other playthrough while the state names the first. Nothing is sent to
// the wrong one.
func TestSwitchInterrupted(t *testing.T) {
	f, svc := melonAlone(t)
	id := activeID(t, f.playthrough(newOne), ndsHash)
	retroWrite(t, f.melonFile(), progress2)
	f.sync()
	st := f.state()
	first, second := fileVersion(t, progress1), fileVersion(t, progress2)
	for i := range st.Bindings {
		if st.Bindings[i].Adapter == "melonds" {
			st.Bindings[i].SlotID, st.Bindings[i].BaseVersionID, st.Bindings[i].LocalVersionID = "", &first, &first
			st.Bindings[i].Switch = &state.Switch{SlotID: id, VersionID: &second}
		}
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	f.sync()
	wantFile(t, f.melonFile(), progress2)
	wantHead(t, svc, ndsKey, progress1)
	if n := len(svc.Versions(ndsKey)); n != 1 {
		t.Errorf("%d Versions of the first playthrough, want 1", n)
	}
	// The write never happened: the first playthrough is still there.
	f.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})
	st = f.state()
	for i := range st.Bindings {
		if st.Bindings[i].Adapter == "melonds" {
			st.Bindings[i].Switch = &state.Switch{SlotID: id, VersionID: &second}
		}
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	f.sync()
	wantFile(t, f.melonFile(), progress1)
	if b := f.state().Bindings; len(b) != 1 || b[0].SlotID != "" || b[0].Switch != nil {
		t.Errorf("binding %+v", b)
	}
}

// A Service without a library, older than AD-25, changes nothing.
func TestNoLibrary(t *testing.T) {
	f, svc := melonAlone(t)
	svc.RefuseLibrary(http.StatusNotFound, protocol.CodeNotFound)
	retroWrite(t, f.melonFile(), progress2)
	if it := f.sync()[melonItem]; !sent(it) || it.Key != ndsKey {
		t.Errorf("%+v", it)
	}
	if g := gameOf(t, f.library(), ndsHash); len(g.Playthroughs) != 1 || !g.Playthroughs[0].Active || !g.Playthroughs[0].Here {
		t.Errorf("library %+v", g)
	}
}

// AD-25, INV-16: each playthrough says when the Service received its last
// progress and which device made it, without a request of its own.
func TestPlaythroughsSayWhenAndWhere(t *testing.T) {
	a, svc := melonAlone(t)
	main := func(f *fixture) daemon.LibraryPlaythrough { return gameOf(t, f.library(), ndsHash).Playthroughs[0] }
	first := main(a)
	if first.LastSavedAt == nil || first.LastDeviceName != servicetest.DeviceName || !first.LastOnThisDevice {
		t.Fatalf("after an upload: %+v, want a date, on this device", first)
	}
	// Nothing is made up for a playthrough that was never played.
	res := a.playthrough(newOne)
	if p := gameOf(t, res, ndsHash).Playthroughs[1]; p.LastSavedAt != nil || p.LastDeviceName != "" || p.LastOnThisDevice {
		t.Errorf("a playthrough without a save: %+v", p)
	}
	a.playthrough(daemon.PlaythroughRequest{Adapter: "melonds", TitleID: ndsHash, ID: protocol.MainID, Use: true})

	// The other device sees who played last, then plays itself.
	b := newFixture(t)
	b.melon()
	retroWrite(t, b.melonFile(), progress1)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()
	if p := main(b); p.LastDeviceName != servicetest.DeviceName || p.LastOnThisDevice || p.LastSavedAt == nil {
		t.Errorf("on the other device: %+v", p)
	}
	retroWrite(t, b.melonFile(), progress2)
	b.sync()
	if p := main(b); !p.LastOnThisDevice || p.LastDeviceName != servicetest.DeviceName2 || !p.LastSavedAt.After(*first.LastSavedAt) {
		t.Errorf("after playing there: %+v", p)
	}
	a.sync()
	if p := main(a); p.LastOnThisDevice || p.LastDeviceName != servicetest.DeviceName2 {
		t.Errorf("back on the first device: %+v", p)
	}
}

// A device that knew the Heads before the Service told their dates learns them
// at its next synchronisation.
func TestDatesLearnedAfterAnUpgrade(t *testing.T) {
	f, _ := melonAlone(t)
	st := f.state()
	for i := range st.KnownHeads {
		st.KnownHeads[i].Info = nil
	}
	if err := state.Save(f.stateDir, st); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	f.sync()
	if p := gameOf(t, f.library(), ndsHash).Playthroughs[0]; p.LastSavedAt == nil {
		t.Errorf("still no date: %+v", p)
	}
}

// The rank of a player, which gives their colour, outlives a new name and the
// archive of another player.
func TestPlayerRankIsStable(t *testing.T) {
	f, _ := melonAlone(t)
	put := func(p protocol.Profile) daemon.LibraryResult {
		t.Helper()
		res, err := f.ops.PutProfile(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	rank := func(name string) int {
		t.Helper()
		for _, p := range f.library().Profiles {
			if p.Name == name {
				return p.Rank
			}
		}
		t.Fatalf("no player %s", name)
		return -1
	}
	put(protocol.Profile{Name: "Zoé"})
	res := put(protocol.Profile{Name: "Léo"})
	zoe, leo := res.Profiles[1], res.Profiles[2]
	if res.Profiles[0].Rank != 0 || zoe.Rank != 1 || leo.Rank != 2 {
		t.Fatalf("ranks %+v", res.Profiles)
	}
	put(protocol.Profile{ID: protocol.MainID, Name: "Papa"}) // named last, still the first
	put(protocol.Profile{ID: leo.ID, Name: "Léonard"})
	put(protocol.Profile{ID: zoe.ID, Name: "Zoé", Archived: true})
	put(protocol.Profile{Name: "Ana"})
	if rank("Papa") != 0 || rank("Léonard") != 2 || rank("Ana") != 3 {
		t.Errorf("ranks moved: %+v", f.library().Profiles)
	}
}
