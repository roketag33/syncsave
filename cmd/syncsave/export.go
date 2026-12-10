package main

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// runExport runs syncsave export --out DIR (story 7.2, E07-REQ-39): the
// Head of every Save of the account is written into DIR, which must be
// absent or empty. A relative DIR is taken from the current folder before
// it goes to the Daemon, which works in another folder. Whatever the
// licence: a suspended upload never holds the saves back (INV-15).
func runExport(args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave export", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	out := fs.String("out", "", "folder that receives the saves; absent or empty")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	if strings.TrimSpace(*out) == "" {
		fmt.Fprintf(d.Stderr, "syncsave export: --out is required\n\n%s", usage)
		return 2
	}
	target, err := filepath.Abs(*out)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave export: %v\n", err)
		return 1
	}

	dir, err := stateDir(*stateFlag, d)
	if err != nil {
		fmt.Fprintf(d.Stderr, "syncsave export: %v\n", err)
		return 1
	}
	exec, release := d.Executor, func() {}
	if exec == nil {
		exec, release, err = executor(dir, d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave export: %v\n", err)
			return 1
		}
	}
	defer release()

	res, err := exec.Export(d.Context, target)
	if err != nil {
		return fail(d, "export", err)
	}
	printExport(d.Stdout, res)
	if len(res.Missing) > 0 {
		// A partial export exits 1, so that a script notices it
		// (E08-REQ-35).
		return 1
	}
	return 0
}

// printExport lists the Saves an export wrote and where, says when it ran
// without the Service (E08-REQ-34), and names the Saves whose Head could
// not be read (E08-REQ-35).
func printExport(w io.Writer, res daemon.ExportResult) {
	if res.Offline {
		fmt.Fprintln(w, "The Service cannot be reached: exported offline, the last Heads known to this device, read from your storage; the account may hold more recent ones.")
	}
	switch len(res.Saves) {
	case 0:
		switch {
		case len(res.Missing) > 0:
			fmt.Fprintf(w, "No save could be exported; %s stays empty.\n", res.Out)
		case res.Offline:
			fmt.Fprintf(w, "This device knows no Head of a save yet; %s stays empty.\n", res.Out)
		default:
			fmt.Fprintf(w, "The account holds no save yet; %s stays empty.\n", res.Out)
		}
	case 1:
		fmt.Fprintf(w, "1 save exported into %s:\n", res.Out)
	default:
		fmt.Fprintf(w, "%d saves exported into %s:\n", len(res.Saves), res.Out)
	}
	for _, s := range res.Saves {
		rel, err := filepath.Rel(res.Out, s.Folder)
		if err != nil {
			rel = s.Folder
		}
		fmt.Fprintf(w, "  %s: Version %s in %s\n", describeKey(s.Key), shortID(s.VersionID), rel)
	}
	if len(res.Missing) == 0 {
		return
	}
	if len(res.Missing) == 1 {
		fmt.Fprintln(w, "1 save could not be exported:")
	} else {
		fmt.Fprintf(w, "%d saves could not be exported:\n", len(res.Missing))
	}
	for _, m := range res.Missing {
		fmt.Fprintf(w, "  %s: Version %s (%s): %s\n", describeKey(m.Key), shortID(m.VersionID), m.Code, m.Message)
	}
}

// printLicence prints the licence line of syncsave status: why the upload
// is suspended, and that nothing else is; or, when this Daemon checks the
// licence, what the token held allows. Nothing when there is nothing to
// say (a Daemon that does not check the licence and was never refused).
func printLicence(w io.Writer, l daemon.LicenceStatus) {
	switch {
	case l.UploadSuspended:
		// Follow-up review of 7.2: a Conflict with a Version of this device
		// that waits in the queue cannot be decided while the upload is
		// suspended; export is the way to the saves of the account.
		fmt.Fprintf(w, "Upload suspended by the licence (%s): your saves stay on this device and in the queue. Fetching, prepare, restore and export still work; a conflict with a version that waits on this device cannot be decided until the upload is allowed again: run syncsave export --out DIR to get the saves of the account.\n", l.Cause)
	case l.Checked && l.LicenceState != "":
		line := "Licence: " + l.LicenceState
		if l.UploadUntil != nil {
			line += ", upload allowed until " + *l.UploadUntil
		}
		fmt.Fprintln(w, line+".")
	}
}
