package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// gamesTick shares the confirmed games with the Service when it is due
// (story 3.3); its log names no path and no game.
func gamesTick(ctx context.Context, ops *daemon.Ops, logger *slog.Logger) {
	if err := ops.GamesTick(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("confirmed games check failed")
	}
}

// runGames runs the commands of story 3.3: games, games confirm, games
// ignore and games unignore. Every argument is read before the state
// folder is created; flags may follow the reference.
func runGames(args []string, d deps) int {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "", "confirm", "ignore", "unignore":
	default:
		fmt.Fprintf(d.Stderr, "syncsave games: unknown subcommand %q\n\n%s", sub, usage)
		return 2
	}
	label := strings.TrimSpace("games " + sub)
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	var system, name, gameID string
	if sub != "" {
		fs.StringVar(&system, "system", "", "system of the game, when its id names saves of several systems")
	}
	if sub == "confirm" {
		fs.StringVar(&name, "name", "", "name of the game, shown on every device of the account")
		fs.StringVar(&gameID, "game-id", "", "id of the game, when the folder of the save does not tell it")
	}
	want := 0
	if sub != "" {
		want = 1
	}
	pos, code, ok := parseInterleaved(fs, args, want, d)
	if !ok {
		return code
	}

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
		return 1
	}
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
			return 1
		}
	}
	defer release()

	ctx := d.Context
	switch sub {
	case "":
		res, err := exec.Games(ctx)
		if err != nil {
			return fail(d, label, err)
		}
		printGames(d.Stdout, res)
	case "confirm":
		g, err := exec.ConfirmGame(ctx, daemon.GameRequest{System: system, Ref: pos[0], GameID: gameID, Name: name})
		if err != nil {
			return fail(d, label, err)
		}
		if g.ConfirmationRefused != nil {
			// The Service refused it for good: the player learns why, and
			// that the other devices do not get it.
			fmt.Fprintf(d.Stdout, "Game confirmed on this device only: %s\n", describeGame(g))
			fmt.Fprintln(d.Stdout, messageText(*g.ConfirmationRefused))
			break
		}
		fmt.Fprintf(d.Stdout, "Game confirmed: %s\n", describeGame(g))
		if g.ConfirmationPending {
			fmt.Fprintln(d.Stdout, "This device uses it already; it goes to your other devices once the Service receives it.")
		}
	case "ignore":
		g, err := exec.IgnoreGame(ctx, daemon.GameRef{System: system, Ref: pos[0]})
		if err != nil {
			return fail(d, label, err)
		}
		fmt.Fprintf(d.Stdout, "Game ignored on this device: %s\n", describeGame(g))
		fmt.Fprintf(d.Stdout, "Its save is neither sent nor written; to take it back: syncsave games unignore %s\n", g.Ref)
	case "unignore":
		res, err := exec.UnignoreGame(ctx, daemon.GameRef{System: system, Ref: pos[0]})
		if err != nil {
			return fail(d, label, err)
		}
		printGames(d.Stdout, res)
	}
	return 0
}

// parseInterleaved parses the flags of fs wherever they are among args,
// then checks that want arguments remain: syncsave games confirm <ref>
// --name N works as well as syncsave games confirm --name N <ref>.
func parseInterleaved(fs *flag.FlagSet, args []string, want int, d deps) ([]string, int, bool) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0, false
			}
			return nil, 2, false
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) != want {
		fmt.Fprintf(d.Stderr, "%s: wrong number of arguments\n\n%s", fs.Name(), usage)
		return nil, 2, false
	}
	return pos, 0, true
}

// printGames prints one line per Game of this device, then how to answer
// the Games to confirm.
func printGames(w io.Writer, res daemon.GamesResult) {
	if len(res.Games) == 0 {
		fmt.Fprintln(w, "No save found on this device: run syncsave scan first.")
		return
	}
	toConfirm := false
	for _, g := range res.Games {
		fmt.Fprintln(w, describeGame(g))
		if g.ConfirmationRefused != nil {
			fmt.Fprintln(w, "  "+messageText(*g.ConfirmationRefused))
		}
		if g.Message != nil && g.Message.Key == daemon.MessageROMFound {
			fmt.Fprintln(w, "  "+messageText(*g.Message))
		}
		// Confirming never releases a Save of an unknown core, nor several
		// save files of one game.
		if g.Status == daemon.GameToConfirm && !heldMessage(g) {
			toConfirm = true
		}
	}
	if toConfirm {
		fmt.Fprintln(w, "To confirm a game: syncsave games confirm <title-id> --name <name>; to leave it aside on this device: syncsave games ignore <title-id>")
	}
}

// describeGame names a Game (its name; without one, its id when it is
// identified, else the question of the catalogue in English), then its state, its system, its reference and the emulators
// that hold its Save. A Save of an unknown core shows its message, after
// the name when there is one. No path is printed.
func describeGame(g daemon.GameResult) string {
	label := strconv.Quote(g.Name)
	switch {
	case heldMessage(g) && g.Name != "":
		label += ": " + gameMessage(g)
	case heldMessage(g):
		label = gameMessage(g)
	case g.Name != "":
	case g.Status == daemon.GameIdentified:
		// Identified without a name: its id, not the question.
		label = g.GameID
		if label == "" {
			label = g.Ref
		}
	default:
		label = gameMessage(g)
	}
	where := g.System + " " + g.Ref
	if g.GameID != "" && !strings.EqualFold(g.GameID, g.Ref) {
		where += " as " + g.GameID
	}
	if len(g.Adapters) > 0 {
		names := make([]string, 0, len(g.Adapters))
		for _, a := range g.Adapters {
			names = append(names, displayName(a))
		}
		where += "; " + strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s - %s (%s)", label, gameState(g), where)
}

// gameState is the state of a Game for the player.
func gameState(g daemon.GameResult) string {
	var s string
	switch {
	case g.Status == daemon.GameIgnored:
		s = "ignored"
	case unknownCore(g):
		s = "held: core unknown, not synchronised"
	case compressedSave(g):
		s = "held: compressed by RetroArch, not synchronised"
	case duplicateSave(g):
		s = "held: several save files of this game, not synchronised"
	case g.Held:
		s = "held: not synchronised until you confirm"
	case g.Status == daemon.GameToConfirm:
		s = "to confirm"
	default:
		s = "identified"
	}
	if g.ConfirmationPending {
		s += ", confirmation waiting to be sent"
	}
	if g.ConfirmationRefused != nil {
		s += ", confirmation refused by the Service: on this device only"
	}
	return s
}

var (
	messagesOnce sync.Once
	messages     *i18n.Catalog
)

// unknownCore reports whether a Game is a RetroArch Save of a core no
// Adapter names, held even confirmed (story 3.5).
func unknownCore(g daemon.GameResult) bool {
	return g.Message != nil && g.Message.Key == daemon.MessageUnknownCore
}

// duplicateSave reports whether a Game has several save files on this
// device, all held until one is left (follow-up review of story 3.5).
func duplicateSave(g daemon.GameResult) bool {
	return g.Message != nil && g.Message.Key == daemon.MessageDuplicateSave
}

// heldMessage reports whether a Game carries the message of a Save held
// whatever the player confirms: an unknown core, a compressed save, or
// several save files.
func heldMessage(g daemon.GameResult) bool {
	return unknownCore(g) || compressedSave(g) || duplicateSave(g)
}

// compressedSave reports whether RetroArch compressed a save that another
// emulator of this game cannot read so (story 3.7).
func compressedSave(g daemon.GameResult) bool {
	return g.Message != nil && g.Message.Key == daemon.MessageCompressedSave
}

// gameMessage is the English text of the message of a Game (AD-22):
// catalog.unknown_title for a Game without a name, catalog.unknown_core for
// a Save of an unknown core.
func gameMessage(g daemon.GameResult) string {
	m := daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": g.Ref}}
	if g.Message != nil {
		m = *g.Message
	}
	messagesOnce.Do(func() { messages, _ = i18n.Load() })
	if messages == nil {
		if m.Key == daemon.MessageUnknownCore {
			return "The save " + m.Args["ref"] + " comes from a core that is not supported yet: it stays on this device."
		}
		return "Unrecognized game (ID " + m.Args["titleid"] + ")."
	}
	return messageText(m)
}

// messageText is the English text of a message of the Daemon (AD-22); its
// key when the catalogue of messages cannot be read.
func messageText(m daemon.Message) string {
	messagesOnce.Do(func() { messages, _ = i18n.Load() })
	if messages == nil {
		return m.Key
	}
	args := make([]string, 0, 2*len(m.Args))
	for k, v := range m.Args {
		args = append(args, k, v)
	}
	return messages.T(i18n.DefaultLanguage, m.Key, args...)
}

// gameName is the key under which syncsave saves looks up the name of a
// Save.
type gameName struct{ system, titleID string }

// gameNames returns the names of the Games of this device by the key of
// their Save; a Game without a name or without a key is left out.
func gameNames(res daemon.GamesResult) map[gameName]string {
	names := map[gameName]string{}
	for _, g := range res.Games {
		if g.Name == "" || g.Key == nil {
			continue
		}
		names[gameName{g.Key.System, strings.ToUpper(g.Key.TitleID)}] = g.Name
	}
	return names
}

// printSavesNamed prints the Saves as printSaves does, with the name of the
// Game after the TitleID when this device knows it (E03-REQ-29).
func printSavesNamed(w io.Writer, res protocol.SavesResponse, names map[gameName]string) {
	if len(names) == 0 || len(res.Saves) == 0 {
		printSaves(w, res)
		return
	}
	for _, s := range res.Saves {
		var b strings.Builder
		printSaves(&b, protocol.SavesResponse{Saves: []protocol.SaveInfo{s}})
		out := b.String()
		plain := describeKey(s.Key)
		if n, ok := names[gameName{s.Key.System, strings.ToUpper(s.Key.TitleID)}]; ok && strings.HasPrefix(out, plain) {
			k := s.Key
			out = fmt.Sprintf("%s %s (%s, %s, %s)", k.TitleID, strconv.Quote(n), k.System, k.FormatFamily, k.Slot) + out[len(plain):]
		}
		fmt.Fprint(w, out)
	}
}
