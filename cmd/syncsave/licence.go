package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// runLicence runs the commands on the licence: licence buy (story 7.4)
// asks the Service for a single-use purchase link of this device and
// prints it, with its expiry by the Service clock. Nothing is bought here:
// the player opens the link in a browser.
func runLicence(args []string, d deps) int {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	if sub != "buy" {
		fmt.Fprintf(d.Stderr, "syncsave licence: give buy\n\n%s", usage)
		return 2
	}
	fs := flag.NewFlagSet("syncsave licence buy", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave licence buy: %v\n", err)
		return 1
	}
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave licence buy: %v\n", err)
			return 1
		}
	}
	defer release()

	link, err := exec.PurchaseLink(d.Context)
	if err != nil {
		return fail(d, "licence buy", err)
	}
	printPurchaseLink(d.Stdout, link)
	return 0
}

// printPurchaseLink prints the purchase link and when it expires.
func printPurchaseLink(w io.Writer, link daemon.PurchaseLink) {
	fmt.Fprintf(w, "Open this link to buy the licence or the hosted option:\n%s\nThe link works once and expires at %s.\n", link.URL, link.ExpiresAt)
}
