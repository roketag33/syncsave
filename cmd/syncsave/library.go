package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// runLibrary runs the commands of AD-25: profiles [add|use|rename|archive] and
// playthroughs [new|copy|use|rename|archive]. The id "main" is the one of the
// profile and of the playthrough that need no creation.
func runLibrary(command string, args []string, d deps) int {
	sub := "list"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		sub, args = args[0], args[1:]
	}
	want, known := map[string]map[string]int{
		"profiles":     {"list": 0, "add": 1, "use": 1, "rename": 2, "archive": 2},
		"playthroughs": {"list": 0, "new": 3, "copy": 3, "use": 3, "rename": 4, "archive": 4},
	}[command][sub]
	if !known {
		fmt.Fprintf(d.Stderr, "syncsave %s: unknown subcommand %q\n\n%s", command, sub, usage)
		return 2
	}
	label := command + " " + sub
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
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
		if exec, release, err = executor(dir, d); err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
			return 1
		}
	}
	defer release()
	res, err := changeLibrary(context.Background(), exec, label, pos)
	if err != nil {
		var oe *daemon.OpError
		if errors.As(err, &oe) {
			fmt.Fprintf(d.Stderr, "syncsave %s: %s\n", label, oe.Message)
		} else {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
		}
		return 1
	}
	if command == "profiles" {
		printProfiles(d.Stdout, res)
	} else {
		printPlaythroughs(d.Stdout, res)
	}
	return 0
}

func changeLibrary(ctx context.Context, exec daemon.Executor, label string, pos []string) (daemon.LibraryResult, error) {
	game := func(r daemon.PlaythroughRequest) (daemon.LibraryResult, error) {
		r.Adapter, r.TitleID = pos[0], pos[1]
		return exec.PutPlaythrough(ctx, r)
	}
	switch label {
	case "profiles add":
		return exec.PutProfile(ctx, protocol.Profile{Name: pos[0]})
	case "profiles use":
		return exec.UseProfile(ctx, pos[0])
	case "profiles rename", "profiles archive":
		return exec.PutProfile(ctx, protocol.Profile{ID: pos[0], Name: pos[1], Archived: label == "profiles archive"})
	case "playthroughs new", "playthroughs copy":
		return game(daemon.PlaythroughRequest{Name: pos[2], Use: true, Copy: label == "playthroughs copy"})
	case "playthroughs use":
		return game(daemon.PlaythroughRequest{ID: pos[2], Use: true})
	case "playthroughs rename", "playthroughs archive":
		return game(daemon.PlaythroughRequest{ID: pos[2], Name: pos[3], Archived: label == "playthroughs archive"})
	default:
		return exec.Library(ctx)
	}
}

func mark(on bool) string {
	if on {
		return "*"
	}
	return " "
}

func printProfiles(w io.Writer, res daemon.LibraryResult) {
	for _, p := range res.Profiles {
		fmt.Fprintf(w, "%s %s  %q\n", mark(p.ID == res.Profile), p.ID, p.Name)
	}
}

func printPlaythroughs(w io.Writer, res daemon.LibraryResult) {
	for _, g := range res.Games {
		fmt.Fprintf(w, "%s %s (%s)\n", g.System, g.TitleID, g.Adapter)
		for _, p := range g.Playthroughs {
			state := ""
			if !p.Started {
				state = "  not started"
			}
			if p.Active && !p.Here {
				state += "  not in the folder yet"
			}
			fmt.Fprintf(w, "  %s %s  %q%s\n", mark(p.Active), p.ID, p.Name, state)
		}
	}
}
