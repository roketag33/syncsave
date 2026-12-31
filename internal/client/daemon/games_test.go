package daemon_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// titleC is a third invented TitleID.
const titleC = "0400000000EF3000"

// withNames adds game_names to a decoded catalogue: Switch TitleID to name.
func withNames(names map[string]string) func(map[string]any) {
	return func(m map[string]any) {
		ids := map[string]any{}
		for id, name := range names {
			ids[id] = name
		}
		m["game_names"] = map[string]any{adapters.KeyFamilySwitchTitleID: ids}
	}
}

// namedCatalog is the embedded catalogue with names of Games.
func namedCatalog(t *testing.T, names map[string]string) *adapters.Catalog {
	t.Helper()
	c, err := adapters.Parse(catalogtest.Catalog(t, 1, withNames(names)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func keyB() protocol.SaveKey {
	return protocol.SaveKey{System: "switch", TitleID: synthtest.TitleB, FormatFamily: "switch-save-fs", Slot: "account"}
}

// games lists the Games by ref.
func (f *fixture) games() map[string]daemon.GameResult {
	f.t.Helper()
	res, err := f.ops.Games(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	if res.Games == nil {
		f.t.Fatal("games is null")
	}
	out := map[string]daemon.GameResult{}
	for _, g := range res.Games {
		out[g.Ref] = g
	}
	return out
}

func (f *fixture) confirmGame(req daemon.GameRequest) daemon.GameResult {
	f.t.Helper()
	res, err := f.ops.ConfirmGame(context.Background(), req)
	if err != nil {
		f.t.Fatalf("ConfirmGame(%+v): %v", req, err)
	}
	return res
}

func (f *fixture) gamesTick() {
	f.t.Helper()
	if err := f.ops.GamesTick(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

// hasBinding reports whether a Binding of the adapter holds the title.
func hasBinding(st *state.State, adapter, title string) bool {
	for _, b := range st.Bindings {
		if b.Adapter == adapter && b.TitleID == title {
			return true
		}
	}
	return false
}

func keptBase(st *state.State, adapter, title string) *string {
	for _, b := range st.KeptBases {
		if b.Adapter == adapter && b.TitleID == title {
			return b.BaseVersionID
		}
	}
	return nil
}

func unknownTitle(title string) *daemon.Message {
	return &daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": title}}
}

// E03-REQ-29, E03-REQ-30: the catalogue in use names TitleA; TitleB, absent
// from its names, is to confirm with the question and its TitleID; both
// keep their key. Listing asks nothing of the Service.
func TestGamesNamesFromTheCatalogue(t *testing.T) {
	f := newFixtureWith(t, namedCatalog(t, map[string]string{synthtest.TitleA: "Invented Quest"}))
	synthtest.EdenAndLichii(t, f.appdata)
	svc := servicetest.New(t)
	f.enroll(svc)

	res, err := f.ops.Games(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Games) != 2 || res.Games[0].Ref != synthtest.TitleA || res.Games[1].Ref != synthtest.TitleB {
		t.Fatalf("games = %+v, want TitleA then TitleB", res.Games)
	}
	a := res.Games[0]
	ka := keyA()
	wantA := daemon.GameResult{
		System: "switch", Ref: synthtest.TitleA, GameID: synthtest.TitleA, Level: "internal_id",
		Name: "Invented Quest", NameSource: "catalog", Status: daemon.GameIdentified,
		Key: &ka, Adapters: []string{"eden", "lichii"},
	}
	if !reflect.DeepEqual(a, wantA) {
		t.Errorf("TitleA = %+v, want %+v", a, wantA)
	}
	b := res.Games[1]
	kb := keyB()
	wantB := daemon.GameResult{
		System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "internal_id",
		Status: daemon.GameToConfirm, Key: &kb, Adapters: []string{"eden", "lichii"},
		Message: unknownTitle(synthtest.TitleB),
	}
	if !reflect.DeepEqual(b, wantB) {
		t.Errorf("TitleB = %+v, want %+v", b, wantB)
	}
	if n := svc.Calls(http.MethodGet, "/v1/game-bindings"); n != 0 {
		t.Errorf("Games called the Service %d times", n)
	}
}

// A game that an emulator of this device names is identified, without a
// question; its name stays once the log that gave it is gone, and goes behind
// the one of the catalogue and of the player.
func TestGamesNamesFromTheDevice(t *testing.T) {
	f := newFixtureWith(t, namedCatalog(t, map[string]string{synthtest.TitleA: "Invented Quest"}))
	synthtest.EdenAndLichii(t, f.appdata)
	log := filepath.Join(f.appdata, "eden", "log", "eden_log.txt")
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		t.Fatal(err)
	}
	lines := "BootGame: Booting game: " + synthtest.TitleA + " | Logged Quest | 1.0\nBootGame: Booting game: " + synthtest.TitleB + " | Logged Kart | 1.0\n"
	if err := os.WriteFile(log, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	f.enroll(servicetest.New(t))
	f.scan()
	f.sync()
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	g := f.games()
	if a := g[synthtest.TitleA]; a.Name != "Invented Quest" || a.NameSource != "catalog" {
		t.Errorf("TitleA = %+v", a)
	}
	if b := g[synthtest.TitleB]; b.Name != "Logged Kart" || b.NameSource != "device" || b.Status != daemon.GameIdentified || b.Message != nil || b.Held {
		t.Errorf("TitleB = %+v", b)
	}
	if b := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"}); b.Name != "Synthetic Kart" || b.NameSource != "player" {
		t.Errorf("named TitleB = %+v", b)
	}
}

// E03-REQ-30, INV-1: a Switch Save of an unknown TitleID is to confirm but
// not held: it is bound and its Version is sent.
func TestUnknownTitleIsToConfirmAndStillSynced(t *testing.T) {
	f, svc := synced(t)
	if !hasBinding(f.state(), "eden", synthtest.TitleB) {
		t.Fatal("no Binding of TitleB")
	}
	if _, ok := svc.Head(keyB()); !ok {
		t.Error("the Version of TitleB was not sent")
	}
	g := f.games()[synthtest.TitleB]
	if g.Status != daemon.GameToConfirm || g.Held || g.Message == nil || g.Key == nil {
		t.Errorf("TitleB = %+v", g)
	}
}

// E03-REQ-32: a Save whose identity is only proposed is held: no Binding,
// no archive sent, to confirm with the level proposed. Once confirmed, it
// is bound and sent by the next sync.
func TestProposedIdentityIsHeld(t *testing.T) {
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	svc := servicetest.New(t)
	f.enroll(svc)
	daemon.SetProposeOnly(f.ops, func(_, ref string) bool { return ref == synthtest.TitleB })

	items := f.sync()
	if !sent(items["eden/"+synthtest.TitleA]) {
		t.Fatalf("TitleA was not sent: %+v", items)
	}
	for k := range items {
		if strings.HasSuffix(k, "/"+synthtest.TitleB) {
			t.Errorf("held TitleB has an item: %s", k)
		}
	}
	if _, ok := svc.Head(keyB()); ok {
		t.Error("held TitleB reached the Service")
	}
	if n := svc.Puts(); n != 1 {
		t.Errorf("%d archives received, want 1 (TitleA only)", n)
	}
	st := f.state()
	if hasBinding(st, "eden", synthtest.TitleB) || hasBinding(st, "lichii", synthtest.TitleB) {
		t.Errorf("held TitleB is bound: %+v", st.Bindings)
	}
	g := f.games()[synthtest.TitleB]
	want := daemon.GameResult{
		System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "proposed",
		Status: daemon.GameToConfirm, Held: true, Adapters: []string{"eden", "lichii"},
		Message: unknownTitle(synthtest.TitleB),
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("held TitleB = %+v, want %+v", g, want)
	}

	got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB})
	if got.Status != daemon.GameIdentified || got.Level != "confirmed" || got.Held || got.Key == nil || got.ConfirmationPending {
		t.Errorf("confirmed TitleB = %+v", got)
	}
	if !hasBinding(f.state(), "eden", synthtest.TitleB) {
		t.Error("confirmed TitleB is not bound")
	}
	items = f.sync()
	if !sent(items["eden/"+synthtest.TitleB]) {
		t.Errorf("confirmed TitleB was not sent: %+v", items["eden/"+synthtest.TitleB])
	}
	if _, ok := svc.Head(keyB()); !ok {
		t.Error("confirmed TitleB did not reach the Service")
	}
}

// E03-REQ-33: confirming sends PUT /v1/game-bindings; naming sends it again
// and replaces the binding at the Service.
func TestConfirmThenRenameSendsBinding(t *testing.T) {
	f, svc := synced(t)

	got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB})
	if got.Status != daemon.GameIdentified || got.Name != "" || got.NameSource != "" || got.Level != "internal_id" || got.Message != nil || got.ConfirmationPending {
		t.Errorf("confirmed TitleB = %+v", got)
	}
	bindings := svc.GameBindings(servicetest.PlayerID)
	if len(bindings) != 1 || bindings[0].GameBinding != (protocol.GameBinding{System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB}) {
		t.Fatalf("bindings at the Service = %+v", bindings)
	}

	got = f.confirmGame(daemon.GameRequest{Ref: strings.ToLower(synthtest.TitleB), Name: "  Synthetic Kart "})
	if got.Status != daemon.GameIdentified || got.Name != "Synthetic Kart" || got.NameSource != "player" || got.ConfirmationPending {
		t.Errorf("named TitleB = %+v", got)
	}
	bindings = svc.GameBindings(servicetest.PlayerID)
	if len(bindings) != 1 || bindings[0].Name != "Synthetic Kart" {
		t.Errorf("bindings at the Service = %+v", bindings)
	}
	if n := svc.Calls(http.MethodPut, "/v1/game-bindings"); n != 2 {
		t.Errorf("%d PUT /v1/game-bindings, want 2", n)
	}
	st := f.state()
	want := []state.GameBinding{{System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Name: "Synthetic Kart"}}
	if !reflect.DeepEqual(st.GameBindings, want) {
		t.Errorf("game bindings = %+v, want %+v", st.GameBindings, want)
	}
	// The binding of the Save itself did not change.
	if !hasBinding(st, "eden", synthtest.TitleB) || !hasBinding(st, "lichii", synthtest.TitleB) {
		t.Errorf("Bindings of TitleB: %+v", st.Bindings)
	}
}

// Offline: the confirmation applies at once and waits; GamesTick sends it
// once the Service is back, 30 s after the last try.
func TestConfirmOfflineIsSentLater(t *testing.T) {
	f, svc := synced(t)
	svc.Down()
	got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
	if got.Status != daemon.GameIdentified || got.Name != "Synthetic Kart" || !got.ConfirmationPending {
		t.Fatalf("offline confirmation = %+v", got)
	}
	if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || !b.Pending {
		t.Fatalf("stored binding = %+v", b)
	}

	f.gamesTick() // first call of the process: tries, the Service is down
	if len(svc.GameBindings(servicetest.PlayerID)) != 0 {
		t.Fatal("the binding reached a stopped Service")
	}
	svc.Up()
	f.clock.advance(29 * time.Second)
	f.gamesTick() // not due yet
	if len(svc.GameBindings(servicetest.PlayerID)) != 0 {
		t.Fatal("the binding was sent before 30 s")
	}
	f.clock.advance(time.Second)
	f.gamesTick()
	bindings := svc.GameBindings(servicetest.PlayerID)
	if len(bindings) != 1 || bindings[0].Name != "Synthetic Kart" {
		t.Fatalf("bindings at the Service = %+v", bindings)
	}
	if g := f.games()[synthtest.TitleB]; g.ConfirmationPending || g.Name != "Synthetic Kart" {
		t.Errorf("TitleB after the retry = %+v", g)
	}
}

// E03-REQ-35: a second Device of the Player applies the bindings of the
// Service at its GamesTick, without a question: TitleB gets the name given
// on the first Device, and its held TitleA becomes bound.
func TestSecondDeviceAppliesBinding(t *testing.T) {
	svc := servicetest.New(t)
	first := newFixture(t)
	synthtest.EdenAndLichii(t, first.appdata)
	first.enroll(svc)

	second := newFixture(t)
	synthtest.SwitchSave(t, second.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A"})
	synthtest.SwitchSave(t, second.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	second.enrollToken(svc, servicetest.Token2)
	daemon.SetProposeOnly(second.ops, func(_, ref string) bool { return ref == synthtest.TitleA })
	second.scan()
	if g := second.games(); g[synthtest.TitleB].Status != daemon.GameToConfirm || !g[synthtest.TitleA].Held {
		t.Fatalf("second Device before the bindings: %+v", g)
	}
	if hasBinding(second.state(), "eden", synthtest.TitleA) {
		t.Fatal("held TitleA is bound")
	}

	first.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
	first.confirmGame(daemon.GameRequest{Ref: synthtest.TitleA, Name: "Invented Quest"})

	second.gamesTick()
	g := second.games()
	if b := g[synthtest.TitleB]; b.Status != daemon.GameIdentified || b.Name != "Synthetic Kart" || b.NameSource != "player" || b.Message != nil {
		t.Errorf("TitleB on the second Device = %+v", b)
	}
	if a := g[synthtest.TitleA]; a.Status != daemon.GameIdentified || a.Held || a.Level != "confirmed" || a.Name != "Invented Quest" || a.Key == nil {
		t.Errorf("TitleA on the second Device = %+v", a)
	}
	st := second.state()
	if !hasBinding(st, "eden", synthtest.TitleA) {
		t.Error("TitleA was not bound on the second Device")
	}
	if len(st.GameBindings) != 2 {
		t.Errorf("game bindings of the second Device = %+v", st.GameBindings)
	}
	for _, b := range st.GameBindings {
		if b.Pending {
			t.Errorf("a binding of the Service is pending: %+v", b)
		}
	}
	// The second Device never sent a binding of its own.
	if n := svc.Calls(http.MethodPut, "/v1/game-bindings"); n != 2 {
		t.Errorf("%d PUT /v1/game-bindings, want the 2 of the first Device", n)
	}
}

// E03-REQ-36, INV-1: an ignored Game leaves its Bindings (their bases are
// kept), sends nothing, and nothing is written into its folders when the
// other Device moves its Head. Ignoring an identified Game is refused, and
// ignoring is never sent to the Service.
func TestIgnoredGameIsNeitherSentNorWritten(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixtureWith(t, namedCatalog(t, map[string]string{synthtest.TitleA: "Invented Quest"}))
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	f.sync()
	headB, ok := svc.Head(keyB())
	if !ok {
		t.Fatal("TitleB was not sent")
	}

	_, err := f.ops.IgnoreGame(context.Background(), daemon.GameRef{Ref: synthtest.TitleA})
	if codeOf(err) != daemon.CodeGameNotToConfirm {
		t.Errorf("ignoring identified TitleA: %v, want %s", err, daemon.CodeGameNotToConfirm)
	}
	got, err := f.ops.IgnoreGame(context.Background(), daemon.GameRef{Ref: synthtest.TitleB})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != daemon.GameIgnored || got.Key != nil || got.Held {
		t.Errorf("ignored TitleB = %+v", got)
	}
	if again, err := f.ops.IgnoreGame(context.Background(), daemon.GameRef{System: "switch", Ref: synthtest.TitleB}); err != nil || again.Status != daemon.GameIgnored {
		t.Errorf("ignoring again = %+v, %v", again, err)
	}
	st := f.state()
	for _, emu := range []string{"eden", "lichii"} {
		if hasBinding(st, emu, synthtest.TitleB) {
			t.Errorf("%s/TitleB is still bound", emu)
		}
	}
	if base := keptBase(st, "eden", synthtest.TitleB); base == nil || *base != headB {
		t.Errorf("kept base of eden/TitleB = %v, want %s", base, headB)
	}
	if len(st.IgnoredGames) != 1 || st.IgnoredGames[0] != (state.GameRef{System: "switch", Ref: synthtest.TitleB}) {
		t.Errorf("ignored games = %+v", st.IgnoredGames)
	}

	// Played on this device: nothing is sent.
	f.play("eden", synthtest.TitleB, "progress of game B, ignored")
	items := f.sync()
	if _, ok := items["eden/"+synthtest.TitleB]; ok {
		t.Errorf("ignored TitleB has an item: %+v", items)
	}
	if h, _ := svc.Head(keyB()); h != headB {
		t.Errorf("Head of TitleB moved to %s", h)
	}

	// The other Device moves the Head: nothing is written here.
	other := newFixture(t)
	synthtest.SwitchSave(t, other.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	other.enrollToken(svc, servicetest.Token2)
	other.sync()
	other.play("eden", synthtest.TitleB, "progress of game B on the other device")
	if it := other.sync()["eden/"+synthtest.TitleB]; !sent(it) {
		t.Fatalf("the other Device did not send TitleB: %+v", it)
	}
	edenB := snapshot(t, f.dir("eden", synthtest.TitleB))
	lichiiB := snapshot(t, f.dir("lichii", synthtest.TitleB))
	f.sync()
	sameTree(t, edenB, snapshot(t, f.dir("eden", synthtest.TitleB)))
	sameTree(t, lichiiB, snapshot(t, f.dir("lichii", synthtest.TitleB)))
	if got := readFile(t, filepath.Join(f.dir("eden", synthtest.TitleB), "save.bin")); got != "progress of game B, ignored" {
		t.Errorf("save.bin of the ignored TitleB = %q", got)
	}
	if g := f.games()[synthtest.TitleB]; g.Status != daemon.GameIgnored {
		t.Errorf("TitleB = %+v, want ignored", g)
	}
	if n := svc.Calls(http.MethodPut, "/v1/game-bindings"); n != 0 {
		t.Errorf("ignoring sent %d bindings to the Service", n)
	}
}

// E03-REQ-36: unignoring binds the Save again with its kept base: the next
// sync finds it up to date, without a false Conflict.
func TestUnignoreRestoresTheBase(t *testing.T) {
	f, _ := synced(t)
	base := f.binding("eden", synthtest.TitleB).BaseVersionID
	if base == nil {
		t.Fatal("no base for TitleB")
	}
	if _, err := f.ops.IgnoreGame(context.Background(), daemon.GameRef{Ref: synthtest.TitleB}); err != nil {
		t.Fatal(err)
	}
	if hasBinding(f.state(), "eden", synthtest.TitleB) {
		t.Fatal("ignored TitleB is still bound")
	}

	res, err := f.ops.UnignoreGame(context.Background(), daemon.GameRef{Ref: strings.ToLower(synthtest.TitleB)})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, g := range res.Games {
		if g.Ref == synthtest.TitleB {
			found = true
			if g.Status != daemon.GameToConfirm || g.Key == nil {
				t.Errorf("unignored TitleB = %+v", g)
			}
		}
	}
	if !found {
		t.Errorf("games after unignore = %+v", res.Games)
	}
	st := f.state()
	if b := f.binding("eden", synthtest.TitleB); b.BaseVersionID == nil || *b.BaseVersionID != *base {
		t.Errorf("base of eden/TitleB = %v, want %s", b.BaseVersionID, *base)
	}
	if keptBase(st, "eden", synthtest.TitleB) != nil {
		t.Error("the base of a bound TitleB is still kept aside")
	}
	if len(st.IgnoredGames) != 0 {
		t.Errorf("ignored games = %+v", st.IgnoredGames)
	}
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate {
			t.Errorf("%s after unignore: %+v", k, it)
		}
	}
	// Idempotent, also for a Save that is not there.
	for _, ref := range []string{synthtest.TitleB, titleC} {
		if _, err := f.ops.UnignoreGame(context.Background(), daemon.GameRef{Ref: ref}); err != nil {
			t.Errorf("unignore %s again: %v", ref, err)
		}
	}
}

// Wrong requests are refused with their code and write nothing.
func TestConfirmValidation(t *testing.T) {
	raw := catalogtest.Catalog(t, 1, catalogtest.AddSampleFork,
		catalogtest.Edit(catalogtest.SampleFork, func(a map[string]any) { a["system"] = "othersys" }))
	cat, err := adapters.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixtureWith(t, cat)
	synthtest.EdenAndLichii(t, f.appdata)
	synthtest.SwitchSave(t, f.appdata, catalogtest.SampleFork, synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "fork progress"})
	ctx := context.Background()

	cases := []struct {
		name string
		req  daemon.GameRequest
		code string
	}{
		{"no ref", daemon.GameRequest{Ref: "  "}, daemon.CodeInvalidRequest},
		{"spaces only", daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, Name: "   "}, daemon.CodeInvalidRequest},
		{"too long", daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, Name: strings.Repeat("é", 129)}, daemon.CodeInvalidRequest},
		{"control", daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, Name: "Synthetic\x07Kart"}, daemon.CodeInvalidRequest},
		{"not a title", daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, GameID: "not-a-title"}, daemon.CodeInvalidRequest},
		{"other title", daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, GameID: titleC}, daemon.CodeGameIdentityFixed},
		{"unknown ref", daemon.GameRequest{Ref: titleC}, daemon.CodeGameNotFound},
		{"two systems", daemon.GameRequest{Ref: synthtest.TitleB}, daemon.CodeAmbiguousGame},
	}
	for _, c := range cases {
		if _, err := f.ops.ConfirmGame(ctx, c.req); codeOf(err) != c.code {
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
	if _, err := f.ops.IgnoreGame(ctx, daemon.GameRef{Ref: titleC}); codeOf(err) != daemon.CodeGameNotFound {
		t.Errorf("ignore an unknown ref: %v", err)
	}
	if _, err := f.ops.IgnoreGame(ctx, daemon.GameRef{Ref: synthtest.TitleB}); codeOf(err) != daemon.CodeAmbiguousGame {
		t.Errorf("ignore a ref of two systems: %v", err)
	}
	if st := f.state(); len(st.GameBindings) != 0 || len(st.IgnoredGames) != 0 {
		t.Fatalf("a refused request wrote: %+v, %+v", st.GameBindings, st.IgnoredGames)
	}

	// The same TitleID in lower case and the system: accepted, and pending
	// since the device is not enrolled.
	got := f.confirmGame(daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, GameID: strings.ToLower(synthtest.TitleB), Name: "Synthetic Kart"})
	if got.GameID != synthtest.TitleB || got.Status != daemon.GameIdentified || !got.ConfirmationPending {
		t.Errorf("confirmed TitleB = %+v", got)
	}
	if _, err := f.ops.IgnoreGame(ctx, daemon.GameRef{System: "switch", Ref: synthtest.TitleB}); codeOf(err) != daemon.CodeGameNotToConfirm {
		t.Errorf("ignore a confirmed Game: %v", err)
	}
}

// E03-REQ-35, INV-16: GamesTick reads the bindings at its first call, then
// every 15 monotonic minutes; a pending confirmation is sent again every
// 30 s. Nothing is asked before enrolment.
func TestGamesTickRhythm(t *testing.T) {
	svc := servicetest.New(t)
	lone := newFixture(t)
	lone.gamesTick()

	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	f.enroll(svc)
	gets := func() int { return svc.Calls(http.MethodGet, "/v1/game-bindings") }
	puts := func() int { return svc.Calls(http.MethodPut, "/v1/game-bindings") }

	f.gamesTick()
	if gets() != 1 {
		t.Fatalf("%d reads at the first tick, want 1", gets())
	}
	f.clock.advance(14 * time.Minute)
	f.gamesTick()
	if gets() != 1 {
		t.Errorf("%d reads before 15 min, want 1", gets())
	}
	f.clock.advance(time.Minute)
	f.gamesTick()
	if gets() != 2 {
		t.Errorf("%d reads after 15 min, want 2", gets())
	}

	svc.Down()
	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB})
	if puts() != 1 {
		t.Fatalf("%d sends at the confirmation, want 1", puts())
	}
	f.clock.advance(29 * time.Second)
	f.gamesTick()
	if puts() != 1 {
		t.Errorf("%d sends before 30 s, want 1", puts())
	}
	f.clock.advance(time.Second)
	f.gamesTick() // 30 s after the last read: due, the Service is down
	if puts() != 2 || gets() != 2 {
		t.Errorf("after 30 s offline: %d sends, %d reads; want 2, 2", puts(), gets())
	}
	svc.Up()
	f.clock.advance(30 * time.Second)
	f.gamesTick()
	if puts() != 3 || gets() != 3 {
		t.Errorf("once back: %d sends, %d reads; want 3, 3", puts(), gets())
	}
	if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || b.Pending {
		t.Errorf("binding after the retry = %+v", b)
	}
	// Nothing pending: back to 15 min.
	f.clock.advance(time.Minute)
	f.gamesTick()
	if gets() != 3 {
		t.Errorf("%d reads one minute later, want 3", gets())
	}
	if lone.state().GameBindings != nil {
		t.Error("the Device without an account got bindings")
	}
}

// E03-REQ-31: a signed catalogue received from the Service names a Game in
// the running Daemon, without a restart; a refused catalogue keeps the
// names in use, also when its game_names are invalid (INV-2).
func TestReceivedCatalogueNamesAGame(t *testing.T) {
	f := newCatalogFixture(t)
	if g := f.games()[synthtest.TitleB]; g.Status != daemon.GameToConfirm || g.Name != "" {
		t.Fatalf("TitleB with the embedded catalogue: %+v", g)
	}
	f.serve(2, withNames(map[string]string{synthtest.TitleB: "Synthetic Kart"}))
	f.catalogTick()
	f.wantCheck(state.CatalogAccepted, "", 2)
	g := f.games()[synthtest.TitleB]
	if g.Status != daemon.GameIdentified || g.Name != "Synthetic Kart" || g.NameSource != "catalog" || g.Message != nil {
		t.Errorf("TitleB with the received catalogue: %+v", g)
	}

	f.svc.SetCatalog(catalogtest.Tamper(f.sign(3, withNames(map[string]string{synthtest.TitleB: "Other Name"}))), 3)
	f.check()
	f.wantCheck(state.CatalogRefused, catalogsign.CodeInvalidSignature, 0)
	f.serve(4, func(m map[string]any) {
		m["game_names"] = map[string]any{adapters.KeyFamilySwitchTitleID: map[string]any{strings.ToLower(synthtest.TitleB): "Other Name"}}
	})
	f.check()
	if c := f.lastCheck(); c.Outcome != state.CatalogRefused || c.Code != catalogsign.CodeInvalidCatalog {
		t.Errorf("catalogue with invalid names: %+v", c)
	}
	if g := f.games()[synthtest.TitleB]; g.Name != "Synthetic Kart" {
		t.Errorf("TitleB after the refused catalogues: %+v", g)
	}
	f.wantInUse(2, daemon.OriginReceived)
}

// INV-1, INV-3: a Version queued offline waits in the queue, unsent, while
// the identity of its Save becomes only proposed; once the player confirms
// the Game, it leaves at the next sync.
func TestQueuedVersionOfAHeldSaveWaits(t *testing.T) {
	f, svc := synced(t)
	headB, _ := svc.Head(keyB())
	svc.Down()
	newB := f.play("eden", synthtest.TitleB, "offline progress of game B")
	f.finish("eden")
	if q := f.state().Queue; len(q) != 1 || q[0].VersionID != newB {
		t.Fatalf("queue after the offline session = %+v", q)
	}

	daemon.SetProposeOnly(f.ops, func(_, ref string) bool { return ref == synthtest.TitleB })
	svc.Up()
	f.sync()
	if h, _ := svc.Head(keyB()); h != headB {
		t.Fatalf("the Version of the held TitleB reached the Service: Head %s, want %s", h, headB)
	}
	if q := f.state().Queue; len(q) != 1 || q[0].VersionID != newB {
		t.Fatalf("the held Version left the queue: %+v", q)
	}

	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB})
	f.sync()
	if h, _ := svc.Head(keyB()); h != newB {
		t.Errorf("Head of TitleB after the confirmation = %s, want %s", h, newB)
	}
	if q := f.state().Queue; len(q) != 0 {
		t.Errorf("queue after the confirmation = %+v", q)
	}
}

// Invented TitleIDs of the follow-up review of story 3.3.
const titleD = "0400000000AA4000"

func keyOf(title string) protocol.SaveKey {
	return protocol.SaveKey{System: "switch", TitleID: title, FormatFamily: "switch-save-fs", Slot: "account"}
}

// enrolledEdenAndLichii is a device with the Saves of TitleA and TitleB in
// Eden and Lichii, enrolled, never synchronised.
func enrolledEdenAndLichii(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	f := newFixture(t)
	synthtest.EdenAndLichii(t, f.appdata)
	svc := servicetest.New(t)
	f.enroll(svc)
	return f, svc
}

// edenOnly is an enrolled device whose only emulator is Eden, with the
// Saves of TitleA and TitleB, synchronised once.
func edenOnly(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	f := newFixture(t)
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A"})
	synthtest.SwitchSave(t, f.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	svc := servicetest.New(t)
	f.enroll(svc)
	for k, it := range f.sync() {
		if !sent(it) {
			t.Fatalf("test setup: %s was not sent: %+v", k, it)
		}
	}
	return f, svc
}

// A confirmation the Service refuses for good (400, 409
// too_many_game_bindings, 413, 422) is no longer pending: it applies on
// this device only, says why, and GamesTick does not send it again.
// Confirming again sends it, and the refusal goes away.
func TestRefusedConfirmationStaysOnThisDevice(t *testing.T) {
	refused := func(code string) *daemon.Message {
		return &daemon.Message{Key: daemon.MessageConfirmationRefused, Args: map[string]string{"code": code}}
	}
	cases := []struct {
		status    int
		code      string
		wantCode  string
		wantShown *daemon.Message
	}{
		{http.StatusConflict, protocol.CodeTooManyGameBindings, protocol.CodeTooManyGameBindings, &daemon.Message{Key: daemon.MessageConfirmationRefusedLimit}},
		{http.StatusBadRequest, protocol.CodeInvalidRequest, protocol.CodeInvalidRequest, refused(protocol.CodeInvalidRequest)},
		{http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, protocol.CodeRequestTooLarge, refused(protocol.CodeRequestTooLarge)},
		{http.StatusUnprocessableEntity, "", "http_422", refused("http_422")},
	}
	for _, c := range cases {
		t.Run(strconv.Itoa(c.status), func(t *testing.T) {
			f, svc := enrolledEdenAndLichii(t)
			puts := func() int { return svc.Calls(http.MethodPut, "/v1/game-bindings") }
			svc.FailNextGameBinding(c.status, c.code)
			got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
			if got.ConfirmationPending || !reflect.DeepEqual(got.ConfirmationRefused, c.wantShown) ||
				got.Status != daemon.GameIdentified || got.Name != "Synthetic Kart" {
				t.Fatalf("refused confirmation = %+v, refusal %+v; want %+v", got, got.ConfirmationRefused, c.wantShown)
			}
			if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || b.Pending || b.Refused != c.wantCode {
				t.Fatalf("stored binding = %+v, want refused with %s", b, c.wantCode)
			}
			if n := len(svc.GameBindings(servicetest.PlayerID)); n != 0 {
				t.Fatalf("%d bindings kept by the Service", n)
			}

			f.gamesTick()
			if n := puts(); n != 1 {
				t.Errorf("%d PUT /v1/game-bindings after a refusal, want 1", n)
			}
			if g := f.games()[synthtest.TitleB]; !reflect.DeepEqual(g.ConfirmationRefused, c.wantShown) || g.ConfirmationPending || g.Name != "Synthetic Kart" {
				t.Errorf("TitleB after GamesTick = %+v", g)
			}

			again := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
			if again.ConfirmationRefused != nil || again.ConfirmationPending {
				t.Errorf("confirmed again = %+v", again)
			}
			if kept := svc.GameBindings(servicetest.PlayerID); len(kept) != 1 || kept[0].Name != "Synthetic Kart" {
				t.Errorf("bindings at the Service = %+v", kept)
			}
			if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || b.Pending || b.Refused != "" {
				t.Errorf("stored binding once kept = %+v", b)
			}
		})
	}
}

// A Service older than the game bindings answers 404, 405 or 501: the
// confirmation stays pending, never shown as refused, and is sent again at
// the PollEvery rhythm instead of every 30 s; once the Service knows the
// route, it is kept.
func TestOldServiceKeepsTheConfirmationPending(t *testing.T) {
	for _, c := range []struct {
		status int
		code   string
	}{
		{http.StatusNotFound, protocol.CodeNotFound},
		{http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed},
		{http.StatusNotImplemented, "not_implemented"},
	} {
		t.Run(strconv.Itoa(c.status), func(t *testing.T) {
			f, svc := enrolledEdenAndLichii(t)
			puts := func() int { return svc.Calls(http.MethodPut, "/v1/game-bindings") }
			pending := func() {
				t.Helper()
				if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || !b.Pending || b.Refused != "" {
					t.Fatalf("stored binding = %+v, want pending", b)
				}
			}
			svc.RefuseGameBindings(c.status, c.code)
			got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
			if !got.ConfirmationPending || got.ConfirmationRefused != nil {
				t.Fatalf("confirmation to an older Service = %+v", got)
			}
			pending()

			f.gamesTick() // first call of the process: due
			if n := puts(); n != 2 {
				t.Fatalf("%d PUT after the first tick, want 2", n)
			}
			f.clock.advance(time.Minute)
			f.gamesTick()
			if n := puts(); n != 2 {
				t.Errorf("%d PUT one minute later, want 2: an older Service is not asked every 30 s", n)
			}
			f.clock.advance(14 * time.Minute)
			f.gamesTick()
			if n := puts(); n != 3 {
				t.Errorf("%d PUT 15 min after the last try, want 3", n)
			}
			pending()

			svc.RefuseGameBindings(0, "")
			f.clock.advance(15 * time.Minute)
			f.gamesTick()
			if n := puts(); n != 4 {
				t.Errorf("%d PUT once the Service knows the route, want 4", n)
			}
			if kept := svc.GameBindings(servicetest.PlayerID); len(kept) != 1 || kept[0].Name != "Synthetic Kart" {
				t.Errorf("bindings at the Service = %+v", kept)
			}
			if g := f.games()[synthtest.TitleB]; g.ConfirmationPending || g.ConfirmationRefused != nil {
				t.Errorf("TitleB once kept = %+v", g)
			}
		})
	}
}

// GamesTick calls the Service without the lock of the operations: while
// the Service is slow, a prepare of the launcher and the list of the Games
// run at once; the answer applies afterwards.
func TestSlowGameBindingsDoNotDelayOperations(t *testing.T) {
	f, svc := synced(t)
	svc.Down()
	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Synthetic Kart"})
	svc.Up()
	arrived, release := svc.HoldNextGameBindings()
	defer release()
	done := make(chan error, 1)
	go func() { done <- f.ops.GamesTick(context.Background()) }()
	<-arrived
	// The confirmation waits on the Service.
	if !daemon.Unlocked(f.ops) {
		release()
		<-done
		t.Fatal("the operations stay locked while the game bindings are sent")
	}
	f.prepare("eden")
	if g := f.games()[synthtest.TitleB]; !g.ConfirmationPending {
		t.Errorf("TitleB during the request = %+v, want pending", g)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || b.Pending {
		t.Errorf("binding after the slow answer = %+v", b)
	}
	if kept := svc.GameBindings(servicetest.PlayerID); len(kept) != 1 || kept[0].Name != "Synthetic Kart" {
		t.Errorf("bindings at the Service = %+v", kept)
	}
}

// The player names the Game again while GamesTick sends the former name: the
// former name may reach the Service last, so the last choice is sent again
// at once and wins.
func TestConfirmationDuringASlowTickWins(t *testing.T) {
	f, svc := synced(t)
	svc.Down()
	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "First Name"})
	svc.Up()
	arrived, release := svc.HoldNextGameBindings()
	defer release()
	done := make(chan error, 1)
	go func() { done <- f.ops.GamesTick(context.Background()) }()
	<-arrived
	if got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Second Name"}); got.ConfirmationPending {
		release()
		<-done
		t.Fatalf("the second name was not sent at once: %+v", got)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if kept := svc.GameBindings(servicetest.PlayerID); len(kept) != 1 || kept[0].Name != "First Name" {
		t.Fatalf("test setup: bindings at the Service = %+v, want the first name received last", kept)
	}
	if b := f.state().GameBindingOf("switch", synthtest.TitleB); b == nil || b.Name != "Second Name" || !b.Pending {
		t.Fatalf("binding after the slow answer = %+v, want the second name pending", b)
	}
	f.gamesTick() // due at once: the list was not merged
	if kept := svc.GameBindings(servicetest.PlayerID); len(kept) != 1 || kept[0].Name != "Second Name" {
		t.Errorf("bindings at the Service = %+v, want the second name", kept)
	}
	if g := f.games()[synthtest.TitleB]; g.Name != "Second Name" || g.ConfirmationPending {
		t.Errorf("TitleB = %+v", g)
	}
}

// A Device that moves to another Player reads the bindings of that Player
// at its next GamesTick, without waiting for the 15 min of the former one.
func TestAnotherPlayerReadsItsGameBindingsAtOnce(t *testing.T) {
	f, svc := enrolledEdenAndLichii(t)
	gets := func() int { return svc.Calls(http.MethodGet, "/v1/game-bindings") }
	f.gamesTick()
	if gets() != 1 {
		t.Fatalf("%d reads at the first tick, want 1", gets())
	}

	// A Device of another Player, whose account names TitleB.
	other := newFixture(t)
	synthtest.SwitchSave(t, other.appdata, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	if _, err := other.ops.CreateAccount(context.Background(), daemon.AccountRequest{ServerURL: svc.URL}); err != nil {
		t.Fatal(err)
	}
	other.confirmGame(daemon.GameRequest{Ref: synthtest.TitleB, Name: "Kart of the other Player"})
	otherPlayer := other.state().PlayerID
	if otherPlayer == "" || otherPlayer == servicetest.PlayerID {
		t.Fatalf("test setup: Player of the other account %q", otherPlayer)
	}

	f.enrollToken(svc, other.state().DeviceToken)
	f.gamesTick() // same instant of the monotonic clock
	if gets() != 2 {
		t.Fatalf("%d reads after the move to another Player, want 2", gets())
	}
	if g := f.games()[synthtest.TitleB]; g.Name != "Kart of the other Player" || g.Status != daemon.GameIdentified {
		t.Errorf("TitleB after the move = %+v", g)
	}
	// The former Player got nothing of this Device.
	if n := len(svc.GameBindings(servicetest.PlayerID)); n != 0 {
		t.Errorf("%d bindings sent to the former Player", n)
	}
}

// A choice refused while a Version waits because its Game is ignored on
// this device names syncsave games unignore, not syncsave sync, which would
// never send it (INV-1, INV-3).
func TestResolveWithAnIgnoredQueuedVersionNamesUnignore(t *testing.T) {
	_, b, svc, vA, _, _ := twoDeviceConflict(t)
	b.later("")
	svc.Down()
	b.play("eden", synthtest.TitleA, "the VM plays on offline, the conflict postponed")
	b.finish("eden")
	if len(b.state().Queue) != 1 {
		t.Fatalf("test setup: queue %+v", b.state().Queue)
	}
	svc.Up()
	_, err := b.ops.Resolve(context.Background(), vA)
	if codeOf(err) != daemon.CodeUnsentVersion || !strings.Contains(err.Error(), "run syncsave sync") {
		t.Fatalf("resolve with a queued Version: %v", err)
	}

	if _, err := b.ops.IgnoreGame(context.Background(), daemon.GameRef{Ref: synthtest.TitleA}); err != nil {
		t.Fatal(err)
	}
	_, err = b.ops.Resolve(context.Background(), vA)
	if codeOf(err) != daemon.CodeUnsentVersion || !strings.Contains(err.Error(), "syncsave games unignore "+synthtest.TitleA) ||
		strings.Contains(err.Error(), "run syncsave sync,") {
		t.Errorf("resolve with an ignored queued Version: %v", err)
	}
	if len(b.state().Queue) != 1 {
		t.Errorf("the ignored Version left the queue: %+v", b.state().Queue)
	}
}

// A name with an invisible character is refused by the Daemon and nothing
// is written.
func TestConfirmRefusesAnInvisibleName(t *testing.T) {
	f, svc := enrolledEdenAndLichii(t)
	for label, name := range map[string]string{
		"zero width space": "Synthetic" + string(rune(0x200B)) + "Kart",
		"right-to-left":    "Synthetic " + string(rune(0x202E)) + "traK",
		"byte order mark":  string(rune(0xFEFF)) + "Synthetic Kart",
		"line separator":   "Synthetic" + string(rune(0x2028)) + "Kart",
		"only invisible":   string(rune(0x200B)),
	} {
		if _, err := f.ops.ConfirmGame(context.Background(), daemon.GameRequest{Ref: synthtest.TitleB, Name: name}); codeOf(err) != daemon.CodeInvalidRequest {
			t.Errorf("%s: %v, want %s", label, err, daemon.CodeInvalidRequest)
		}
	}
	if st := f.state(); len(st.GameBindings) != 0 {
		t.Errorf("a refused name was kept: %+v", st.GameBindings)
	}
	if n := svc.Calls(http.MethodPut, "/v1/game-bindings"); n != 0 {
		t.Errorf("%d PUT /v1/game-bindings for refused names", n)
	}
}

// A Save whose Game is its own reference keeps its key while it is held: a
// Save confirmed as that Game is in collision and stays held, so that two
// folders never share a key (INV-1).
func TestConfirmedGameDoesNotTakeTheKeyOfAHeldSave(t *testing.T) {
	f, svc := enrolledEdenAndLichii(t)
	daemon.SetProposeOnly(f.ops, func(_, ref string) bool { return ref == synthtest.TitleA || ref == synthtest.TitleB })
	got := f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleA, GameID: synthtest.TitleB})
	if !got.Held || got.Status != daemon.GameToConfirm || got.Key != nil {
		t.Errorf("TitleA confirmed as the Game of the held TitleB = %+v", got)
	}
	st := f.state()
	for _, b := range st.Bindings {
		if b.TitleID == synthtest.TitleB || b.TitleID == synthtest.TitleA {
			t.Errorf("a held Save is bound: %+v", b)
		}
	}
	f.sync()
	if _, ok := svc.Head(keyB()); ok {
		t.Error("a Version reached the key of the held TitleB")
	}
}

// A Save bound to another Game leaves no Binding reported absent under its
// own reference: its base is kept aside. A Version queued under that Game
// leaves only while the Save is still bound to it: once the player binds
// the Save to a third Game, the Version waits in the queue (INV-1, INV-3)
// and the folder goes under the third Game.
func TestRenamedSaveLeavesNoGhostAndItsQueueFollowsIt(t *testing.T) {
	f, svc := edenOnly(t)
	baseA := f.binding("eden", synthtest.TitleA).BaseVersionID
	if baseA == nil {
		t.Fatal("test setup: no base for TitleA")
	}
	daemon.SetProposeOnly(f.ops, func(_, ref string) bool { return ref == synthtest.TitleA })
	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleA, GameID: titleC})
	st := f.state()
	if hasBinding(st, "eden", synthtest.TitleA) {
		t.Errorf("the Binding of TitleA stays after its Save was bound to %s: %+v", titleC, st.Bindings)
	}
	if kept := keptBase(st, "eden", synthtest.TitleA); kept == nil || *kept != *baseA {
		t.Errorf("kept base of eden/TitleA = %v, want %s", kept, *baseA)
	}
	if !hasBinding(st, "eden", titleC) {
		t.Fatalf("no Binding of %s: %+v", titleC, st.Bindings)
	}
	items := f.sync()
	if it, ok := items["eden/"+synthtest.TitleA]; ok {
		t.Errorf("a Binding of TitleA is still reported: %+v", it)
	}
	if !sent(items["eden/"+titleC]) {
		t.Fatalf("the folder of TitleA was not sent as %s: %+v", titleC, items)
	}
	headC, _ := svc.Head(keyOf(titleC))

	svc.Down()
	queued := f.play("eden", synthtest.TitleA, "offline progress of game A")
	f.finish("eden")
	q := f.state().Queue
	if len(q) != 1 || q[0].TitleID != titleC || q[0].Ref != synthtest.TitleA || q[0].VersionID != queued {
		t.Fatalf("queue after the offline session = %+v", q)
	}
	f.confirmGame(daemon.GameRequest{Ref: synthtest.TitleA, GameID: titleD})
	svc.Up()
	f.sync()
	if h, _ := svc.Head(keyOf(titleC)); h != headC {
		t.Errorf("the Version queued as %s left after the Save was bound to %s: Head %s, want %s", titleC, titleD, h, headC)
	}
	waiting := false
	for _, e := range f.state().Queue {
		if e.TitleID == titleC && e.VersionID == queued {
			waiting = true
		}
	}
	if !waiting {
		t.Errorf("the Version queued as %s left the queue: %+v", titleC, f.state().Queue)
	}
	if h, ok := svc.Head(keyOf(titleD)); !ok || h != queued {
		t.Errorf("Head of %s = %s, %v; want %s", titleD, h, ok, queued)
	}
}
