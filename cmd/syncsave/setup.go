package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// runSetup runs the commands of the setup of the desktop application
// (story 4.5, AD-03): the same operations as /v1/setup* of the local API,
// with the same effect on state.json. No output holds a token or a path.
//
//	syncsave setup [status]
//	syncsave setup consent on|off
//	syncsave setup storage <kind>
//	syncsave setup launch
//	syncsave setup done
func runSetup(args []string, d deps) int {
	sub := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	nargs := 0
	switch sub {
	case "status", "launch", "done":
	case "consent", "storage":
		nargs = 1
	default:
		fmt.Fprintf(d.Stderr, "syncsave setup: give status, consent on|off, storage <kind>, launch or done\n\n%s", usage)
		return 2
	}
	label := "setup " + sub
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, nargs, nargs, d); !ok {
		return code
	}
	pos := fs.Args()
	var consent bool
	if sub == "consent" {
		switch pos[0] {
		case "on":
			consent = true
		case "off":
		default:
			fmt.Fprintf(d.Stderr, "syncsave setup consent: give on or off\n")
			return 2
		}
	}

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
		return 1
	}
	ex, release := d.Executor, func() {}
	if ex == nil {
		ex, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
			return 1
		}
	}
	defer release()
	se, ok := ex.(daemon.SetupExecutor)
	if !ok {
		fmt.Fprintf(d.Stderr, "syncsave %s: the running daemon does not manage the setup; update it\n", label)
		return 1
	}

	ctx := d.Context
	var st daemon.SetupState
	switch sub {
	case "consent":
		st, err = se.SetReportsConsent(ctx, consent)
	case "storage":
		st, err = se.ChooseStorage(ctx, pos[0])
	case "launch":
		st, err = se.RecordFirstLaunch(ctx)
	case "done":
		st, err = se.FinishSetup(ctx)
	default:
		st, err = se.Setup(ctx)
	}
	if err != nil {
		return fail(d, label, err)
	}
	printSetup(d.Stdout, st)
	return 0
}

// printSetup prints the setup of this Device, without a token nor a path.
func printSetup(w io.Writer, st daemon.SetupState) {
	switch {
	case !st.Enrolled:
		fmt.Fprintln(w, "Not linked to an account: run syncsave account start, or syncsave account join.")
	case st.SetupPending:
		fmt.Fprintln(w, "Linked to an account; the setup of the application is not finished.")
	default:
		fmt.Fprintln(w, "Linked to an account; setup finished.")
	}
	if st.ReportsConsent {
		fmt.Fprintln(w, "Anonymous reports: on.")
	} else {
		fmt.Fprintln(w, "Anonymous reports: off (nothing is sent).")
	}
	storage := "not chosen"
	if st.StorageChosen {
		storage = "chosen"
	}
	fmt.Fprintf(w, "Storage: %s; offered: %s.\n", storage, strings.Join(st.StorageKinds, ", "))
	switch {
	case st.FirstSyncDurationMS != nil:
		fmt.Fprintf(w, "First synchronisation: %.1f s after the first launch.\n", float64(*st.FirstSyncDurationMS)/1000)
	case st.FirstSyncInterrupted:
		fmt.Fprintln(w, "First synchronisation: not measured, the device restarted in between.")
	case st.FirstSyncDone:
		fmt.Fprintln(w, "First synchronisation: done, not measured.")
	case st.FirstLaunchRecorded:
		fmt.Fprintln(w, "First synchronisation: not yet; measured from the first launch.")
	default:
		fmt.Fprintln(w, "First synchronisation: not yet.")
	}
	if st.FirstSyncReported {
		fmt.Fprintln(w, "First synchronisation reported anonymously.")
	}
}
