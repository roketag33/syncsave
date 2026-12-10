package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// runShortcut runs syncsave shortcut <game-id> (story 5.1, AD-03): the CLI
// twin of POST /v1/shortcuts/resolve. It prints the emulator the non-Steam
// shortcut of that 64-bit game id runs, read from the shortcuts of Steam,
// which it never changes.
func runShortcut(args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave shortcut", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, 1, 1, d); !ok {
		return code
	}
	gameID := fs.Arg(0)

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave shortcut: %v\n", err)
		return 1
	}
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave shortcut: %v\n", err)
			return 1
		}
	}
	defer release()
	se, ok := exec.(daemon.ShortcutExecutor)
	if !ok {
		fmt.Fprintln(d.Stderr, "syncsave shortcut: this daemon does not link the shortcuts of Steam")
		return 1
	}
	res, err := se.ResolveShortcut(d.Context, gameID)
	if err != nil {
		return fail(d, "shortcut", err)
	}
	printShortcut(d.Stdout, res)
	return 0
}

// printShortcut prints the link of a shortcut: linked: false, or the name
// prepare and finish take and the Adapters it covers.
func printShortcut(w io.Writer, res daemon.ShortcutResult) {
	fmt.Fprintf(w, "game id: %s\n", res.GameID)
	if !res.Linked {
		fmt.Fprintln(w, "linked: false (no emulator of the catalogue; the game starts without a gate)")
		return
	}
	fmt.Fprintln(w, "linked: true")
	fmt.Fprintf(w, "emulator: %s\n", res.Name)
	fmt.Fprintf(w, "adapters: %s\n", strings.Join(res.Adapters, ", "))
}
