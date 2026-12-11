package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

// Keys embedded in this binary, read from the repository at build time
// (E04-REQ-35); tests replace them.
var (
	distributionKeys = releasesign.EmbeddedKeys
	catalogueKeys    = catalogsign.EmbeddedKeys
	licenceKeys      = licence.EmbeddedKeys
)

// updateTick runs the automatic update of a muOS console when it is due
// (story 6.4); its log names no path.
func updateTick(ctx context.Context, ops *daemon.Ops, logger *slog.Logger) {
	if err := ops.UpdateTick(ctx); err != nil && ctx.Err() == nil {
		logger.Warn("update check failed")
	}
}

// recoverPackage finishes or undoes an update of the muOS package that a
// power cut stopped (story 6.4); a failure is logged without its error
// text, which may hold a path. It reports whether it finished the renames
// of a committed update: this process then runs an old binary beside the
// new files and must run the installed binary instead.
func recoverPackage(appDir string, logger *slog.Logger) (finished bool) {
	pending := muos.Pending(appDir)
	if err := muos.Recover(appDir); err != nil {
		logger.Warn("an interrupted update of the package could not be finished")
		return false
	}
	if pending {
		logger.Info("an interrupted update of the package was finished")
	}
	return pending
}

// runsPreviousBinary reports whether this process runs syncsave.old, the
// binary of the previous version, which runInstalled starts when the
// installed binary cannot run (story 6.4). Such a Daemon checks no update
// by itself: it would install the same binary again, fail to run it again
// and come back to syncsave.old, a loop of downloads at every start.
// [HYPOTHÈSE : the automatic update stays off for the life of that
// process; the next Daemon run from syncsave checks again as usual.]
func runsPreviousBinary(executable func() (string, error)) bool {
	if executable == nil {
		executable = os.Executable
	}
	exe, err := executable()
	return err == nil && filepath.Base(exe) == muos.OldBinary
}

// runInstalled replaces this process by the binary of the muOS package,
// with the same daemon arguments (story 6.4). When the installed binary
// cannot run, it runs syncsave.old, the binary of the previous version, so
// that the console keeps a Daemon. It returns only on failure, with the
// error of the installed binary.
func runInstalled(appDir string, args []string, reexec func(string, []string) error) error {
	if reexec == nil {
		reexec = execBinary
	}
	daemonArgs := append([]string{"daemon"}, args...)
	bin := filepath.Join(appDir, "syncsave")
	err := reexec(bin, append([]string{bin}, daemonArgs...))
	if err == nil {
		return nil
	}
	old := filepath.Join(appDir, muos.OldBinary)
	if oerr := reexec(old, append([]string{old}, daemonArgs...)); oerr == nil {
		return nil
	}
	return err
}

// runUpdate runs the commands of story 4.1: update check, update apply and
// update keys. check and apply exit with 1 when the update is refused or
// disabled; their output names codes and versions, never a path nor a key.
func runUpdate(args []string, d deps) int {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "check", "apply", "keys":
	default:
		fmt.Fprintf(d.Stderr, "syncsave update: give check, apply or keys\n\n%s", usage)
		return 2
	}
	label := "update " + sub
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	if sub == "keys" {
		// No state folder and no Daemon: the keys of this binary only.
		return printKeys(d.Stdout, d.Stderr)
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

	var res daemon.UpdateResult
	if sub == "check" {
		res, err = exec.UpdateCheck(d.Context)
	} else {
		res, err = exec.UpdateApply(d.Context)
	}
	if err != nil {
		return fail(d, label, err)
	}
	printUpdate(d.Stdout, res)
	if res.State == daemon.UpdateRefused || res.State == daemon.UpdateDisabled {
		return 1
	}
	return 0
}

// printKeys prints the key ids of the public keys embedded in this binary:
// distribution, catalogue, licence, one line each (E04-REQ-35).
func printKeys(stdout, stderr io.Writer) int {
	dist, err := distributionKeys()
	if err != nil {
		fmt.Fprintf(stderr, "syncsave update keys: %v\n", err)
		return 1
	}
	cat, err := catalogueKeys()
	if err != nil {
		fmt.Fprintf(stderr, "syncsave update keys: %v\n", err)
		return 1
	}
	lic, err := licenceKeys()
	if err != nil {
		fmt.Fprintf(stderr, "syncsave update keys: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "distribution: %s\n", keyIDs(dist.IDs()))
	fmt.Fprintf(stdout, "catalogue: %s\n", keyIDs(cat.IDs()))
	// Story 7.2: the keys of internal/core/licence/keys.json.
	fmt.Fprintf(stdout, "licence: %s\n", keyIDs(lic.IDs()))
	return 0
}

func keyIDs(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, " ")
}

// printUpdate describes an update check or apply.
func printUpdate(w io.Writer, res daemon.UpdateResult) {
	what := fmt.Sprintf("%s, %s", res.Kind, res.Target)
	if res.Target == "" {
		what = res.Kind + ", no target"
	}
	switch res.State {
	case daemon.UpdateUpToDate:
		fmt.Fprintf(w, "SyncSave %s is up to date (%s).\n", res.CurrentVersion, what)
	case daemon.UpdateAvailable:
		fmt.Fprintf(w, "SyncSave %s is available (%s); this one is %s. Install it with: syncsave update apply\n",
			res.AvailableVersion, what, res.CurrentVersion)
	case daemon.UpdateInstalled:
		fmt.Fprintf(w, "SyncSave %s is installed (%s); it runs once the daemon restarts.\n", res.AvailableVersion, what)
	case daemon.UpdatePostponed:
		fmt.Fprintf(w, "Update to SyncSave %s waits (%s): a game is running; SyncSave %s stays in place. Try again once the game is closed.\n",
			res.AvailableVersion, res.Code, res.CurrentVersion)
	case daemon.UpdateDisabled:
		switch res.Code {
		case releasesign.CodeNoTrustedKey:
			fmt.Fprintf(w, "Remote updates are disabled (%s): this build embeds no distribution key.\n", res.Code)
		case daemon.CodeNotEnrolled:
			fmt.Fprintf(w, "Remote updates wait for an account (%s): run syncsave account start or syncsave account join.\n", res.Code)
		default:
			fmt.Fprintf(w, "Remote updates are disabled (%s).\n", res.Code)
		}
	default:
		line := fmt.Sprintf("Update refused (%s): SyncSave %s stays in place", res.Code, res.CurrentVersion)
		if res.AvailableVersion != "" {
			line += fmt.Sprintf("; the Service offers %s", res.AvailableVersion)
		}
		fmt.Fprintln(w, line+".")
	}
}
