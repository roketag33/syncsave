package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// storagePollEvery is the period at which storage connect --nextcloud asks
// whether the login was approved.
const storagePollEvery = 2 * time.Second

// storageLoginWait bounds the wait for the approval of a Nextcloud login,
// as the Daemon and Nextcloud do.
const storageLoginWait = 20 * time.Minute

// maxPasswordBytes bounds the app password read on standard input.
const maxPasswordBytes = 4096

// openBrowser opens the Nextcloud login address in the browser of the
// player, at best: the address is always printed as well. Tests replace it.
var openBrowser = func(address string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("not a web address")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String())
	case "darwin":
		cmd = exec.Command("open", u.String())
	default:
		cmd = exec.Command("xdg-open", u.String())
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// runStorage runs the commands of story 8.1: storage connect, storage
// status and storage reconnect. The app password is read on standard input,
// never from an argument (E08-REQ-12), and no output holds it.
func runStorage(args []string, d deps) int {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	if sub != "connect" && sub != "status" && sub != "reconnect" {
		fmt.Fprintf(d.Stderr, "syncsave storage: give connect, status or reconnect\n\n%s", usage)
		return 2
	}
	label := "storage " + sub
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	var req daemon.StorageRequest
	google := false
	if sub != "status" {
		fs.StringVar(&req.URL, "url", "", "WebDAV address of the folder that holds syncsave/, https://… (http only towards this computer)")
		fs.StringVar(&req.Username, "user", "", "user name of the storage; the app password is read on standard input")
		fs.StringVar(&req.Nextcloud, "nextcloud", "", "address of a Nextcloud server: connect by approving SyncSave in a browser")
		fs.BoolVar(&google, "google", false, "connect your Google Drive from the web account space, opened in a browser")
	}
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	needPassword := false
	switch {
	case sub == "status":
	case google && (req.Nextcloud != "" || req.URL != "" || req.Username != ""):
		fmt.Fprintf(d.Stderr, "syncsave %s: give --google alone\n", label)
		return 2
	case google:
		req.Kind = protocol.StorageKindGoogleDrive
	case req.Nextcloud != "" && (req.URL != "" || req.Username != ""):
		fmt.Fprintf(d.Stderr, "syncsave %s: give either --nextcloud or --url and --user\n", label)
		return 2
	case req.Nextcloud != "":
	case sub == "connect" && (req.URL == "" || req.Username == ""):
		fmt.Fprintf(d.Stderr, "syncsave %s: give --url and --user (the app password on standard input), --nextcloud or --google\n", label)
		return 2
	case sub == "connect", req.URL != "" || req.Username != "":
		needPassword = true
	}
	if needPassword {
		password, err := readPassword(d)
		if err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: %v\n", label, err)
			return 1
		}
		req.Password = password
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
	se, ok := ex.(daemon.StorageExecutor)
	if !ok {
		fmt.Fprintf(d.Stderr, "syncsave %s: the running daemon does not manage a storage of the player; update it\n", label)
		return 1
	}

	ctx := d.Context
	var st daemon.StorageStatus
	switch sub {
	case "connect":
		st, err = se.ConnectStorage(ctx, req)
	case "reconnect":
		st, err = se.ReconnectStorage(ctx, req)
	default:
		st, err = se.StorageStatus(ctx)
	}
	if err != nil {
		return fail(d, label, err)
	}
	if st.State == daemon.StorageWaitingLogin && sub != "status" {
		return waitStorageLogin(ctx, se, st, label, d)
	}
	printStorage(d.Stdout, st)
	if sub != "status" && st.State != daemon.StorageConnected {
		return 1
	}
	return 0
}

// readPassword reads the app password: hidden after a prompt on a
// terminal, else one line of standard input without its line end.
func readPassword(d deps) (string, error) {
	if f, ok := d.Stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(d.Stderr, "App password of the storage: ")
		raw, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(d.Stderr)
		if err != nil {
			return "", errors.New("cannot read the app password")
		}
		return checkPassword(raw)
	}
	if d.Stdin == nil {
		return "", errors.New("give the app password on standard input")
	}
	r := bufio.NewReader(io.LimitReader(d.Stdin, maxPasswordBytes+1))
	raw, err := r.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("cannot read the app password on standard input")
	}
	if len(raw) > maxPasswordBytes {
		return "", fmt.Errorf("the app password is longer than %d bytes", maxPasswordBytes)
	}
	raw = bytes.TrimSuffix(raw, []byte("\n"))
	raw = bytes.TrimSuffix(raw, []byte("\r"))
	return checkPassword(raw)
}

func checkPassword(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", errors.New("the app password is empty: give it on standard input")
	}
	return string(raw), nil
}

// waitStorageLogin shows the Nextcloud login address, opens it at best,
// then asks every 2 seconds whether the login was approved, for 20 minutes
// at most.
func waitStorageLogin(ctx context.Context, se daemon.StorageExecutor, st daemon.StorageStatus, label string, d deps) int {
	clock := d.Clock
	if clock == nil {
		clock = newWaitClock()
	}
	google := st.Kind == protocol.StorageKindGoogleDrive
	if google {
		fmt.Fprintf(d.Stdout, "Open this address in a browser, on this device or another one, and connect Google Drive in the Storage section of your account:\n  %s\n", st.LoginURL)
	} else {
		fmt.Fprintf(d.Stdout, "Open this address in a browser and approve SyncSave in your Nextcloud:\n  %s\n", st.LoginURL)
	}
	if err := openBrowser(st.LoginURL); err != nil {
		fmt.Fprintln(d.Stderr, "syncsave "+label+": no browser could be opened; open the address yourself")
	}
	fmt.Fprintln(d.Stdout, "Waiting for the approval (20 minutes at most, Ctrl+C to stop).")
	start := clock.Now()
	unreachable := false
	for {
		if clock.Now()-start >= storageLoginWait {
			fmt.Fprintf(d.Stderr, "syncsave %s: the login was not approved within 20 minutes; run the command again\n", label)
			return 1
		}
		if err := clock.Sleep(ctx, storagePollEvery); err != nil {
			fmt.Fprintf(d.Stderr, "syncsave %s: login stopped\n", label)
			return 1
		}
		st, err := se.StorageStatus(ctx)
		switch {
		case ctx.Err() != nil:
			fmt.Fprintf(d.Stderr, "syncsave %s: login stopped\n", label)
			return 1
		case err != nil:
			return fail(d, label, err)
		case st.State == daemon.StorageWaitingLogin:
			if st.Code == daemon.CodeStorageUnavailable && !unreachable && !google {
				fmt.Fprintf(d.Stderr, "syncsave %s: Nextcloud cannot be reached; still waiting for the approval\n", label)
			}
			unreachable = st.Code == daemon.CodeStorageUnavailable
			continue
		}
		printStorage(d.Stdout, st)
		if st.State != daemon.StorageConnected {
			return 1
		}
		return 0
	}
}

// printStorage writes the state of the storage, never its password.
func printStorage(w io.Writer, st daemon.StorageStatus) {
	switch st.State {
	case daemon.StorageConnected:
		if st.Kind == protocol.StorageKindGoogleDrive {
			fmt.Fprintf(w, "Storage connected: Google Drive%s. New saves go to its SyncSave folder; every device of the account uses it.\n", account(st))
			return
		}
		fmt.Fprintf(w, "Storage connected: %s %s as %s. New saves go there; every device of the account uses it.\n", st.Kind, st.URL, st.Username)
	case daemon.StorageError:
		if st.Kind == protocol.StorageKindGoogleDrive || st.Kind == "" {
			printGoogleError(w, st)
			return
		}
		fmt.Fprintf(w, "Storage %s as %s: %s.\n", st.URL, st.Username, st.Code)
		switch st.Code {
		case daemon.CodeStorageAuthFailed:
			fmt.Fprintln(w, "The storage refuses the app password; it is not contacted again until you run: syncsave storage reconnect --user <name> (the new app password on standard input), or syncsave storage reconnect --nextcloud <address>.")
		case daemon.CodeStorageUnavailable:
			fmt.Fprintln(w, "The storage does not answer; the saves wait on this device and leave on their own when it answers again.")
		}
	case daemon.StorageWaitingLogin:
		if st.Kind == protocol.StorageKindGoogleDrive {
			fmt.Fprintf(w, "Waiting for the connection to Google Drive: open %s\n", st.LoginURL)
			return
		}
		fmt.Fprintf(w, "Waiting for the Nextcloud login: open %s\n", st.LoginURL)
	default:
		fmt.Fprintln(w, "No storage connected: the saves go to the Service.")
		switch st.Code {
		case daemon.CodeServiceUnreachable:
			fmt.Fprintln(w, "(The Service could not be asked whether the account has a storage.)")
		case daemon.CodeStorageEncryptionUnavailable:
			fmt.Fprintln(w, "(The Service has no key to protect a storage credential.)")
		}
	}
}

// account names the account of a Google Drive, when it is known.
func account(st daemon.StorageStatus) string {
	if st.AccountLabel == "" {
		return ""
	}
	return " (" + st.AccountLabel + ")"
}

// printGoogleError explains the error of a storage without a password.
func printGoogleError(w io.Writer, st daemon.StorageStatus) {
	fmt.Fprintf(w, "Storage%s: %s.\n", account(st), st.Code)
	switch st.Code {
	case daemon.CodeStorageAuthFailed:
		fmt.Fprintln(w, "The access to your storage was withdrawn; your saves wait on this device until you run: syncsave storage reconnect --google")
	case daemon.CodeStorageKindUnsupported:
		fmt.Fprintln(w, "This version does not know the storage of the account: update SyncSave. Your saves stay on this device.")
	default:
		fmt.Fprintln(w, "The saves wait on this device and leave on their own when the storage answers again.")
	}
}
