package e2e

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	servercatalog "github.com/roketag33/syncsave/internal/server/catalog"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// namingGames adds game_names to a decoded catalogue: Switch TitleID to
// name (invented names only).
func namingGames(names map[string]string) func(map[string]any) {
	return func(m map[string]any) {
		ids := map[string]any{}
		for id, name := range names {
			ids[id] = name
		}
		m["game_names"] = map[string]any{adapters.KeyFamilySwitchTitleID: ids}
	}
}

// newGamesDaemon returns the operations of a Windows device whose APPDATA
// is appdata, with a catalogue, a simulated clock and no emulator running.
func newGamesDaemon(t *testing.T, appdata string, cat *adapters.Catalog, keys *catalogsign.KeySet) (*daemon.Ops, string, *fakeClock) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "SyncSave")
	clock := &fakeClock{}
	ops, err := daemon.New(daemon.Config{
		StateDir: dir, GOOS: "windows", Getenv: synthtest.Env(appdata), Clock: clock, CatalogClock: clock,
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil },
		Catalog:   cat, TrustedKeys: keys,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ops, dir, clock
}

// gamesByRef lists the Games of a device by reference.
func gamesByRef(t *testing.T, ops *daemon.Ops) map[string]daemon.GameResult {
	t.Helper()
	res, err := ops.Games(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]daemon.GameResult{}
	for _, g := range res.Games {
		out[g.Ref] = g
	}
	return out
}

// isUnknownTitle reports whether a Game is the question of the catalogue
// for title: to confirm, no name, catalog.unknown_title with its TitleID.
func isUnknownTitle(g daemon.GameResult, title string) bool {
	return g.Status == daemon.GameToConfirm && g.Name == "" && !g.Held && g.Message != nil &&
		g.Message.Key == daemon.MessageUnknownTitle && g.Message.Args["titleid"] == title
}

// Verify of the story 3.3 ticket: two Daemons of the same Player with the
// real Service. TitleA is named by the catalogue, TitleB is to confirm on
// both; the player names TitleB on the first, the Service keeps the
// binding, and the second shows TitleB named without a question, then
// follows a new name. The second never sends a binding, and the key of
// TitleB does not change (one Save on the Service).
func TestE2EGameConfirmedOnOneDeviceIsNamedOnTheOther(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Deck")
	cat, err := adapters.Parse(catalogtest.Catalog(t, 1, namingGames(map[string]string{synthtest.TitleA: "Synthetic Kart"})))
	if err != nil {
		t.Fatal(err)
	}

	appA, appB := t.TempDir(), t.TempDir()
	synthtest.EdenAndLichii(t, appA)
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "progress of game A"})
	synthtest.SwitchSave(t, appB, "eden", synthtest.ProfileA, synthtest.TitleB, map[string]string{"save.bin": "progress of game B"})
	first, dirA, _ := newGamesDaemon(t, appA, cat, nil)
	second, dirB, clockB := newGamesDaemon(t, appB, cat, nil)
	for _, d := range []struct {
		ops   *daemon.Ops
		token string
	}{{first, tokenA}, {second, tokenB}} {
		if _, err := d.ops.Enroll(ctx, svc.url, d.token); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ops.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := first.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	for name, ops := range map[string]*daemon.Ops{"first": first, "second": second} {
		g := gamesByRef(t, ops)
		if a := g[synthtest.TitleA]; a.Status != daemon.GameIdentified || a.Name != "Synthetic Kart" || a.NameSource != "catalog" || a.Message != nil {
			t.Errorf("%s device, TitleA = %+v", name, a)
		}
		if b := g[synthtest.TitleB]; !isUnknownTitle(b, synthtest.TitleB) || b.Key == nil {
			t.Errorf("%s device, TitleB = %+v", name, b)
		}
	}
	// The first GamesTick of the second Device: nothing is confirmed yet.
	if err := second.GamesTick(ctx); err != nil {
		t.Fatal(err)
	}
	if b := gamesByRef(t, second)[synthtest.TitleB]; !isUnknownTitle(b, synthtest.TitleB) {
		t.Fatalf("second device, TitleB before the confirmation = %+v", b)
	}

	// The player names TitleB on the first Device.
	got, err := first.ConfirmGame(ctx, daemon.GameRequest{Ref: strings.ToLower(synthtest.TitleB), Name: "Invented Quest"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != daemon.GameIdentified || got.Name != "Invented Quest" || got.NameSource != "player" || got.ConfirmationPending ||
		got.Key == nil || got.Key.TitleID != synthtest.TitleB {
		t.Fatalf("confirmed TitleB = %+v", got)
	}
	kept, err := svc.st.GameBindings(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0].System != "switch" || kept[0].Ref != synthtest.TitleB || kept[0].GameID != synthtest.TitleB ||
		kept[0].Name != "Invented Quest" || kept[0].UpdatedAt.IsZero() {
		t.Fatalf("bindings on the Service = %+v", kept)
	}
	if st, err := state.Load(dirA); err != nil || len(st.GameBindings) != 1 || st.GameBindings[0].Pending {
		t.Errorf("bindings of the first device = %+v, %v", st.GameBindings, err)
	}

	// The second Device reads it at its next turn (15 min later on its
	// monotonic clock) and shows TitleB named, without a question.
	clockB.advance(daemon.DefaultPollEvery)
	if err := second.GamesTick(ctx); err != nil {
		t.Fatal(err)
	}
	b := gamesByRef(t, second)[synthtest.TitleB]
	if b.Status != daemon.GameIdentified || b.Name != "Invented Quest" || b.NameSource != "player" || b.Message != nil || b.Held ||
		b.ConfirmationPending || b.Key == nil || *b.Key != switchKey(synthtest.TitleB) {
		t.Errorf("second device, TitleB after the confirmation = %+v", b)
	}
	if st, err := state.Load(dirB); err != nil || len(st.GameBindings) != 1 || st.GameBindings[0].Name != "Invented Quest" || st.GameBindings[0].Pending {
		t.Errorf("bindings of the second device = %+v, %v", st.GameBindings, err)
	}

	// A new name on the first Device follows on the second.
	if _, err := first.ConfirmGame(ctx, daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, Name: "Invented Quest II"}); err != nil {
		t.Fatal(err)
	}
	clockB.advance(daemon.DefaultPollEvery)
	if err := second.GamesTick(ctx); err != nil {
		t.Fatal(err)
	}
	if b := gamesByRef(t, second)[synthtest.TitleB]; b.Name != "Invented Quest II" {
		t.Errorf("second device, TitleB after the new name = %+v", b)
	}

	// The binding changes no key: the second Device synchronises the same
	// two Saves as the first.
	if _, err := second.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	saves, err := second.Saves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(saves.Saves) != 2 {
		t.Errorf("%d Saves on the Service, want 2: %+v", len(saves.Saves), saves.Saves)
	}
	if n := len(svc.requests.of(tokenB, http.MethodPut, "/v1/game-bindings")); n != 0 {
		t.Errorf("the second device sent %d bindings", n)
	}
	if n := len(svc.requests.of(tokenA, http.MethodPut, "/v1/game-bindings")); n != 2 {
		t.Errorf("the first device sent %d bindings, want 2", n)
	}
	if n := len(svc.requests.of(tokenB, http.MethodGet, "/v1/game-bindings")); n != 3 {
		t.Errorf("the second device read the bindings %d times, want 3", n)
	}
}

// E03-REQ-31: a signed catalogue published to the real Service with names
// of Games names a Game of a running Daemon after its next check; a
// catalogue whose names break the rules is refused at publication.
func TestE2ESignedCatalogueNamesAGame(t *testing.T) {
	svc := startService(t)
	ctx := context.Background()
	token, _ := svc.enroll(t, "", "PC")
	pub, priv := catalogtest.NewKey(t)
	keys := catalogsign.NewKeySet(pub)

	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	dev, _, clock := newGamesDaemon(t, appdata, nil, keys)
	if _, err := dev.Enroll(ctx, svc.url, token); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if a := gamesByRef(t, dev)[synthtest.TitleA]; !isUnknownTitle(a, synthtest.TitleA) {
		t.Fatalf("TitleA with the embedded catalogue = %+v", a)
	}
	// Nothing published yet: the first check finds no catalogue.
	if err := dev.CatalogTick(ctx); err != nil {
		t.Fatal(err)
	}

	bad := catalogtest.Sign(t, catalogtest.Catalog(t, 2, namingGames(map[string]string{strings.ToLower(synthtest.TitleA): "Synthetic Kart"})), priv)
	_, err := servercatalog.Publish(ctx, svc.st, keys, bad)
	var refusal *servercatalog.Refusal
	if !errors.As(err, &refusal) || refusal.Code != catalogsign.CodeInvalidCatalog || refusal.Status != http.StatusUnprocessableEntity {
		t.Fatalf("publish of invalid names: %v", err)
	}

	env := catalogtest.Sign(t, catalogtest.Catalog(t, 2, namingGames(map[string]string{synthtest.TitleA: "Synthetic Kart"})), priv)
	pubd, err := servercatalog.Publish(ctx, svc.st, keys, env)
	if err != nil || !pubd.Stored || pubd.Version != 2 {
		t.Fatalf("publish v2 = %+v, %v", pubd, err)
	}
	clock.advance(daemon.DefaultCatalogEvery)
	if err := dev.CatalogTick(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := dev.Catalog(ctx)
	if err != nil || res.Version != 2 || res.Origin != daemon.OriginReceived {
		t.Fatalf("catalogue in use = %+v, %v", res, err)
	}
	g := gamesByRef(t, dev)
	if a := g[synthtest.TitleA]; a.Status != daemon.GameIdentified || a.Name != "Synthetic Kart" || a.NameSource != "catalog" || a.Message != nil {
		t.Errorf("TitleA with the received catalogue = %+v", a)
	}
	if b := g[synthtest.TitleB]; !isUnknownTitle(b, synthtest.TitleB) {
		t.Errorf("TitleB with the received catalogue = %+v", b)
	}
}
