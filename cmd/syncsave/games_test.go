package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// gamesFake answers the operations of story 3.3 and syncsave saves with
// canned results and records what the CLI passed.
type gamesFake struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string

	games    daemon.GamesResult
	gamesErr error
	game     daemon.GameResult
	err      error
	saves    protocol.SavesResponse
}

func (f *gamesFake) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *gamesFake) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *gamesFake) Games(context.Context) (daemon.GamesResult, error) {
	f.record("games")
	return f.games, f.gamesErr
}

func (f *gamesFake) ConfirmGame(_ context.Context, req daemon.GameRequest) (daemon.GameResult, error) {
	f.record("confirm system=" + req.System + " ref=" + req.Ref + " game_id=" + req.GameID + " name=" + req.Name)
	return f.game, f.err
}

func (f *gamesFake) IgnoreGame(_ context.Context, ref daemon.GameRef) (daemon.GameResult, error) {
	f.record("ignore system=" + ref.System + " ref=" + ref.Ref)
	return f.game, f.err
}

func (f *gamesFake) UnignoreGame(_ context.Context, ref daemon.GameRef) (daemon.GamesResult, error) {
	f.record("unignore system=" + ref.System + " ref=" + ref.Ref)
	return f.games, f.err
}

func (f *gamesFake) Saves(context.Context) (protocol.SavesResponse, error) {
	f.record("saves")
	return f.saves, nil
}

var (
	keyB       = protocol.SaveKey{System: "switch", TitleID: synthtest.TitleB, FormatFamily: "switch-save-fs", Slot: "account"}
	describedB = synthtest.TitleB + " (switch, switch-save-fs, account)"
	// unknownB is catalog.unknown_title in English for TitleB.
	unknownB = "Unrecognized game (ID " + synthtest.TitleB + "). Which game is this?"
)

// sampleGames is one Game of each state the CLI tells apart.
func sampleGames() daemon.GamesResult {
	return daemon.GamesResult{Games: []daemon.GameResult{
		{System: "othersys", Ref: "SYNTH-00001", Level: "proposed", Status: daemon.GameToConfirm, Held: true,
			Adapters: []string{"sample-fork"},
			Message:  &daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": "SYNTH-00001"}}},
		{System: "switch", Ref: synthtest.TitleA, GameID: synthtest.TitleA, Level: "internal_id", Name: "Synthetic Kart",
			NameSource: "catalog", Status: daemon.GameIdentified, Key: &keyA, Adapters: []string{"eden", "lichii"}},
		{System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "internal_id", Status: daemon.GameToConfirm,
			Key: &keyB, Adapters: []string{"eden"},
			Message: &daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": synthtest.TitleB}}},
		{System: "switch", Ref: titleC, GameID: titleC, Level: "confirmed", Name: "Racer d'été", NameSource: "player",
			Status: daemon.GameIdentified, Adapters: []string{"lichii"}, ConfirmationPending: true,
			Key: &protocol.SaveKey{System: "switch", TitleID: titleC, FormatFamily: "switch-save-fs", Slot: "account"}},
		{System: "switch", Ref: titleD, GameID: titleD, Level: "internal_id", Status: daemon.GameIgnored, Adapters: []string{"eden"},
			Message: &daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": titleD}}},
	}}
}

const (
	titleC = "0400000000EF3000"
	titleD = "0400000000AA4000"
)

// E03-REQ-30, E03-REQ-33: syncsave games prints one line per Game, its name
// or the question of the catalogue in English, then its state; confirm,
// ignore and unignore pass the reference and their flags, wherever the
// flags are; a refused command line creates no state folder.
func TestGamesCommand(t *testing.T) {
	dv := newDevice(t)
	f := &gamesFake{games: sampleGames()}
	r := dv.runWith(f, "games")
	want := "Unrecognized game (ID SYNTH-00001). Which game is this? - held: not synchronised until you confirm (othersys SYNTH-00001; sample-fork)\n" +
		`"Synthetic Kart" - identified (switch ` + synthtest.TitleA + "; Eden, Lichii)\n" +
		unknownB + " - to confirm (switch " + synthtest.TitleB + "; Eden)\n" +
		`"Racer d'été" - identified, confirmation waiting to be sent (switch ` + titleC + "; Lichii)\n" +
		"Unrecognized game (ID " + titleD + "). Which game is this? - ignored (switch " + titleD + "; Eden)\n" +
		"To confirm a game: syncsave games confirm <title-id> --name <name>; to leave it aside on this device: syncsave games ignore <title-id>\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("games (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, want)
	}

	// Without a Game to confirm, no hint; without a Game, the way to find them.
	var out bytes.Buffer
	printGames(&out, daemon.GamesResult{Games: sampleGames().Games[1:2]})
	if strings.Contains(out.String(), "To confirm") {
		t.Errorf("hint without a Game to confirm:\n%s", out.String())
	}
	out.Reset()
	printGames(&out, daemon.GamesResult{Games: []daemon.GameResult{}})
	if !strings.Contains(out.String(), "syncsave scan") {
		t.Errorf("no Game: %q", out.String())
	}
	// An identified Game without a name shows its id, not the question.
	nameless := daemon.GameResult{System: "switch", Ref: titleC, GameID: titleC, Level: "internal_id",
		Status: daemon.GameIdentified, Adapters: []string{"eden"}}
	if got, want := describeGame(nameless), titleC+" - identified (switch "+titleC+"; Eden)"; got != want {
		t.Errorf("identified Game without a name = %q, want %q", got, want)
	}

	f = &gamesFake{games: sampleGames(), game: daemon.GameResult{
		System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "confirmed", Name: "Synthetic Kart 2",
		NameSource: "player", Status: daemon.GameIdentified, Key: &keyB, Adapters: []string{"eden"},
	}}
	r = dv.runWith(f, "games", "confirm", synthtest.TitleB, "--name", "Synthetic Kart 2", "--system", "switch")
	if r.code != 0 || r.stdout != `Game confirmed: "Synthetic Kart 2" - identified (switch `+synthtest.TitleB+"; Eden)\n" {
		t.Errorf("games confirm (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	f.game.ConfirmationPending = true
	r = dv.runWith(f, "games", "confirm", "--game-id", "0400000000cd2000", synthtest.TitleB)
	if r.code != 0 || !strings.Contains(r.stdout, "confirmation waiting to be sent") || !strings.Contains(r.stdout, "once the Service receives it") {
		t.Errorf("games confirm, pending (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	f.game = daemon.GameResult{System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "internal_id",
		Status: daemon.GameIgnored, Adapters: []string{"eden"}}
	r = dv.runWith(f, "games", "ignore", synthtest.TitleB)
	if r.code != 0 || !strings.Contains(r.stdout, "Game ignored on this device: "+unknownB+" - ignored") ||
		!strings.Contains(r.stdout, "syncsave games unignore "+synthtest.TitleB) {
		t.Errorf("games ignore (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	r = dv.runWith(f, "games", "unignore", synthtest.TitleB, "--system=switch")
	if r.code != 0 || !strings.Contains(r.stdout, `"Synthetic Kart" - identified`) {
		t.Errorf("games unignore (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	wantCalls := []string{
		"confirm system=switch ref=" + synthtest.TitleB + " game_id= name=Synthetic Kart 2",
		"confirm system= ref=" + synthtest.TitleB + " game_id=0400000000cd2000 name=",
		"ignore system= ref=" + synthtest.TitleB,
		"unignore system=switch ref=" + synthtest.TitleB,
	}
	if got := f.recorded(); !slices.Equal(got, wantCalls) {
		t.Errorf("calls:\n%q\nwant:\n%q", got, wantCalls)
	}

	// An error of the operation: exit 1, its message, nothing on stdout.
	f = &gamesFake{err: &daemon.OpError{Code: daemon.CodeGameIdentityFixed, Message: "this save is the game " + synthtest.TitleB + ", read from its folder"}}
	r = dv.runWith(f, "games", "confirm", synthtest.TitleB, "--game-id", synthtest.TitleA)
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "syncsave games confirm: this save is the game") {
		t.Errorf("refused confirmation (code %d): %q %q", r.code, r.stdout, r.stderr)
	}

	fresh := newDevice(t)
	for _, args := range [][]string{
		{"games", "nope"},
		{"games", "confirm"},
		{"games", "confirm", synthtest.TitleA, synthtest.TitleB},
		{"games", "ignore"},
		{"games", "ignore", synthtest.TitleA, "--name", "x"},
		{"games", "unignore", "--game-id", synthtest.TitleA, synthtest.TitleA},
		{"games", "--system", "switch"},
		{"games", "confirm", synthtest.TitleA, "--name"},
	} {
		if r := fresh.runWith(&gamesFake{}, args...); r.code != 2 {
			t.Errorf("%v: exit code %d, want 2 (stderr %q)", args, r.code, r.stderr)
		}
	}
	if _, err := os.Stat(fresh.stateDir()); !os.IsNotExist(err) {
		t.Errorf("a refused command created the state folder: %v", err)
	}
	if help := dv.run("", "help").stdout; !strings.Contains(help, "syncsave games confirm <title-id> [--name N] [--game-id G] [--system S]") ||
		!strings.Contains(help, "syncsave games ignore <title-id> [--system S]") || !strings.Contains(help, "syncsave games unignore <title-id> [--system S]") {
		t.Errorf("help lacks the games commands:\n%s", help)
	}
}

// E03-REQ-45: a RetroArch Save of a core no Adapter names shows why it stays
// held, named or not; confirming it never releases it, so no hint to
// confirm.
func TestGamesUnknownCore(t *testing.T) {
	g := daemon.GameResult{System: "retroarch", Ref: "other", Level: "proposed", Status: daemon.GameToConfirm, Held: true,
		Adapters: []string{"retroarch"},
		Message:  &daemon.Message{Key: daemon.MessageUnknownCore, Args: map[string]string{"ref": "other"}}}
	text := "The save other comes from a core that is not supported yet: it stays on this device. Sort your saves by core, or start the game from a playlist."
	where := " - held: core unknown, not synchronised (retroarch other; RetroArch (unknown core))"
	if got, want := describeGame(g), text+where; got != want {
		t.Errorf("unknown core = %q, want %q", got, want)
	}
	g.Name, g.NameSource, g.Level = "Invented N64 game", "player", "confirmed"
	if got, want := describeGame(g), `"Invented N64 game": `+text+where; got != want {
		t.Errorf("unknown core, named = %q, want %q", got, want)
	}
	var out bytes.Buffer
	printGames(&out, daemon.GamesResult{Games: []daemon.GameResult{g}})
	if strings.Contains(out.String(), "To confirm") {
		t.Errorf("hint to confirm a Save of an unknown core:\n%s", out.String())
	}
}

// E03-REQ-30, E03-REQ-32: on a device, the Games the embedded catalogue
// does not name are to confirm; a confirmation by the player (reference in
// any case, name trimmed) names the Game at once, and waits to be sent
// before enrolment.
func TestGamesCommandOnTheDevice(t *testing.T) {
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	if r := dv.run("", "scan"); r.code != 0 {
		t.Fatalf("scan (code %d): %s", r.code, r.stderr)
	}
	r := dv.run("", "games")
	want := "Unrecognized game (ID " + synthtest.TitleA + "). Which game is this? - to confirm (switch " + synthtest.TitleA + "; Eden, Lichii)\n" +
		unknownB + " - to confirm (switch " + synthtest.TitleB + "; Eden, Lichii)\n"
	if r.code != 0 || !strings.HasPrefix(r.stdout, want) || !strings.Contains(r.stdout, "syncsave games confirm <title-id>") {
		t.Errorf("games (code %d):\n%s%s\nwant first:\n%s", r.code, r.stdout, r.stderr, want)
	}
	r = dv.run("", "games", "confirm", strings.ToLower(synthtest.TitleA), "--name", "  Synthetic Kart ")
	if r.code != 0 || r.stdout != `Game confirmed: "Synthetic Kart" - identified, confirmation waiting to be sent (switch `+synthtest.TitleA+"; Eden, Lichii)\n"+
		"This device uses it already; it goes to your other devices once the Service receives it.\n" {
		t.Errorf("games confirm (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	st := dv.state()
	if len(st.GameBindings) != 1 || st.GameBindings[0].Ref != synthtest.TitleA || st.GameBindings[0].Name != "Synthetic Kart" || !st.GameBindings[0].Pending {
		t.Errorf("kept bindings: %+v", st.GameBindings)
	}
	r = dv.run("", "games", "ignore", synthtest.TitleA)
	if r.code != 1 || !strings.Contains(r.stderr, "only a game to confirm can be ignored") {
		t.Errorf("ignoring an identified game (code %d): %q", r.code, r.stderr)
	}
	r = dv.run("", "games", "confirm", "0400000000FF9000")
	if r.code != 1 || !strings.Contains(r.stderr, "no save of this device is the game") {
		t.Errorf("confirming a game of no save (code %d): %q", r.code, r.stderr)
	}
}

// E03-REQ-29: syncsave saves prints the name of a Game the device knows
// after its TitleID and keeps each line as before; without the Games, the
// lines are the plain ones.
func TestSavesShowsGameName(t *testing.T) {
	dv := newDevice(t)
	head := "sha256:" + strings.Repeat("ab", 32)
	f := &gamesFake{games: sampleGames(), saves: protocol.SavesResponse{Saves: []protocol.SaveInfo{
		{Key: keyA, Head: &head},
		{Key: keyB, Head: &head, OpenConflicts: []protocol.ConflictInfo{}},
	}}}
	r := dv.runWith(f, "saves")
	want := synthtest.TitleA + ` "Synthetic Kart" (switch, switch-save-fs, account): Head ` + head + "\n" +
		describedB + ": Head " + head + "\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("saves (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, want)
	}
	f.gamesErr = errors.New("the Daemon cannot list the games")
	r = dv.runWith(f, "saves")
	if r.code != 0 || r.stdout != describedA+": Head "+head+"\n"+describedB+": Head "+head+"\n" {
		t.Errorf("saves without the games (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	var out bytes.Buffer
	printSavesNamed(&out, protocol.SavesResponse{Saves: []protocol.SaveInfo{}}, gameNames(sampleGames()))
	if out.String() != "No Save on the Service yet.\n" {
		t.Errorf("no Save: %q", out.String())
	}

	// On a device enrolled with the Service: the name the player gives goes
	// to the Service and shows in syncsave saves.
	svc := servicetest.New(t)
	enrolled := newDevice(t)
	synthtest.EdenAndLichii(t, enrolled.appdata)
	enrolled.enroll(svc)
	enrolled.run("", "scan")
	if r := enrolled.run("", "sync"); r.code != 0 {
		t.Fatalf("sync (code %d): %s%s", r.code, r.stdout, r.stderr)
	}
	if r := enrolled.run("", "games", "confirm", synthtest.TitleA, "--name", "Synthetic Kart"); r.code != 0 || strings.Contains(r.stdout, "waiting to be sent") {
		t.Fatalf("games confirm (code %d): %s%s", r.code, r.stdout, r.stderr)
	}
	kept := svc.GameBindings(servicetest.PlayerID)
	if len(kept) != 1 || kept[0].System != "switch" || kept[0].Ref != synthtest.TitleA || kept[0].GameID != synthtest.TitleA || kept[0].Name != "Synthetic Kart" {
		t.Errorf("bindings on the Service: %+v", kept)
	}
	if st := enrolled.state(); len(st.GameBindings) != 1 || st.GameBindings[0].Pending {
		t.Errorf("binding still pending after the Service kept it: %+v", st.GameBindings)
	}
	r = enrolled.run("", "saves")
	if r.code != 0 || !strings.Contains(r.stdout, synthtest.TitleA+` "Synthetic Kart" (switch, switch-save-fs, account): Head sha256:`) ||
		!strings.Contains(r.stdout, describedB+": Head sha256:") {
		t.Errorf("saves (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// E03-REQ-35: the turn of the Daemon loop sends a confirmation made before
// enrolment, then reads the bindings of the Player; its logs hold no path
// nor token.
func TestGamesTickSendsAPendingConfirmation(t *testing.T) {
	svc := servicetest.New(t)
	dv := newDevice(t)
	synthtest.EdenAndLichii(t, dv.appdata)
	dv.run("", "scan")
	if r := dv.run("", "games", "confirm", synthtest.TitleB, "--name", "Synthetic Kart"); r.code != 0 || !strings.Contains(r.stdout, "waiting to be sent") {
		t.Fatalf("games confirm before enrolment (code %d): %s%s", r.code, r.stdout, r.stderr)
	}
	dv.enroll(svc)
	if n := svc.Calls(http.MethodPut, "/v1/game-bindings"); n != 0 {
		t.Fatalf("%d bindings sent before the loop", n)
	}

	var logs bytes.Buffer
	logger := newLogger(&logs)
	d := deps{Getenv: dv.getenv, GOOS: "windows", Clock: &instantClock{}, Processes: noEmulator}
	ops, err := daemon.New(opsConfig(dv.stateDir(), d, logger))
	if err != nil {
		t.Fatal(err)
	}
	gamesTick(context.Background(), ops, logger)
	if put, get := svc.Calls(http.MethodPut, "/v1/game-bindings"), svc.Calls(http.MethodGet, "/v1/game-bindings"); put != 1 || get != 1 {
		t.Errorf("PUT %d, GET %d /v1/game-bindings, want 1 and 1", put, get)
	}
	kept := svc.GameBindings(servicetest.PlayerID)
	if len(kept) != 1 || kept[0].Ref != synthtest.TitleB || kept[0].Name != "Synthetic Kart" {
		t.Errorf("bindings on the Service: %+v", kept)
	}
	if st := dv.state(); len(st.GameBindings) != 1 || st.GameBindings[0].Pending {
		t.Errorf("bindings of the device: %+v", st.GameBindings)
	}
	// Not due again at the same instant of the monotonic clock.
	gamesTick(context.Background(), ops, logger)
	if get := svc.Calls(http.MethodGet, "/v1/game-bindings"); get != 1 {
		t.Errorf("GET /v1/game-bindings %d times, want 1", get)
	}
	if strings.Contains(logs.String(), dv.appdata) || strings.Contains(logs.String(), servicetest.Token) {
		t.Errorf("the logs hold a path or the token:\n%s", logs.String())
	}
}

// A confirmation the Service refused for good is not shown as shared: the
// CLI says it applies on this device only, and why, in English (AD-22).
func TestGamesCommandShowsARefusedConfirmation(t *testing.T) {
	dv := newDevice(t)
	limit := daemon.GameResult{
		System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "internal_id", Name: "Synthetic Kart",
		NameSource: "player", Status: daemon.GameIdentified, Key: &keyB, Adapters: []string{"eden"},
		ConfirmationRefused: &daemon.Message{Key: daemon.MessageConfirmationRefusedLimit},
	}
	f := &gamesFake{game: limit, games: daemon.GamesResult{Games: []daemon.GameResult{limit}}}
	r := dv.runWith(f, "games", "confirm", synthtest.TitleB, "--name", "Synthetic Kart")
	wantConfirm := `Game confirmed on this device only: "Synthetic Kart" - identified, confirmation refused by the Service: on this device only (switch ` +
		synthtest.TitleB + "; Eden)\n" +
		"Your account already keeps the most confirmed games the server allows: this confirmation applies on this device only, your other devices do not get it.\n"
	if r.code != 0 || r.stdout != wantConfirm {
		t.Errorf("games confirm, refused (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, wantConfirm)
	}
	if strings.Contains(r.stdout, "Game confirmed: ") {
		t.Errorf("a refused confirmation is shown as shared:\n%s", r.stdout)
	}

	other := limit
	other.ConfirmationRefused = &daemon.Message{Key: daemon.MessageConfirmationRefused, Args: map[string]string{"code": protocol.CodeInvalidRequest}}
	f = &gamesFake{games: daemon.GamesResult{Games: []daemon.GameResult{other}}}
	r = dv.runWith(f, "games")
	wantList := `"Synthetic Kart" - identified, confirmation refused by the Service: on this device only (switch ` + synthtest.TitleB + "; Eden)\n" +
		"  The server refused this confirmation (code invalid_request): it applies on this device only, your other devices do not get it.\n"
	if r.code != 0 || r.stdout != wantList {
		t.Errorf("games with a refused confirmation (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, wantList)
	}
}
