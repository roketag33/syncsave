package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// joinPollEvery is the period at which account join asks whether its code
// was approved.
const joinPollEvery = 2 * time.Second

// cancelTimeout bounds the call that forgets a pairing stopped by the
// player.
const cancelTimeout = 5 * time.Second

// runAccount runs the commands of story 7.1: account start, account join,
// pair, devices, devices rename and devices remove. Every argument is read
// before the state folder is created. No output holds a token nor a path.
func runAccount(name string, args []string, d deps) int {
	sub := ""
	if (name == "account" || name == "devices") && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	label := strings.TrimSpace(name + " " + sub)
	switch {
	case name == "account" && sub != "start" && sub != "join":
		fmt.Fprintf(d.Stderr, "syncsave account: give start or join\n\n%s", usage)
		return 2
	case name == "devices" && sub != "" && sub != "rename" && sub != "remove":
		fmt.Fprintf(d.Stderr, "syncsave devices: unknown subcommand %q\n\n%s", sub, usage)
		return 2
	}
	fs := flag.NewFlagSet("syncsave "+label, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	stateFlag := fs.String("state-dir", "", "state folder")
	var req daemon.AccountRequest
	if name == "account" {
		fs.StringVar(&req.ServerURL, "server", "", "address of the Service, https://… (http only towards a loopback address)")
		fs.StringVar(&req.DeviceName, "name", "", "name of this device (default: its host name)")
		fs.StringVar(&req.DeviceType, "device-type", "", "type of this device: pc, steam_deck, handheld or android (default: pc)")
	}
	minArgs, maxArgs := 0, 0
	switch label {
	case "pair", "devices remove":
		minArgs, maxArgs = 1, 1
	case "devices rename":
		minArgs, maxArgs = 2, 2
	}
	if code, ok := parse(fs, args, minArgs, maxArgs, d); !ok {
		return code
	}
	pos := fs.Args()
	if name == "account" && strings.TrimSpace(req.ServerURL) == "" {
		// E06-REQ-05: a handheld package carries the address of the
		// Service in its syncsave.conf.
		req.ServerURL = configServer(d)
	}
	if name == "account" && strings.TrimSpace(req.ServerURL) == "" {
		fmt.Fprintf(d.Stderr, "syncsave %s: --server is required\n", label)
		return 2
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
	switch label {
	case "account start":
		res, err := exec.CreateAccount(ctx, req)
		if err != nil {
			return fail(d, label, err)
		}
		fmt.Fprintf(d.Stdout, "Account created: player %s, with %s.\n", res.PlayerID, res.ServerURL)
		fmt.Fprintf(d.Stdout, "This device: %q (%s), %s.\n", res.DeviceName, res.DeviceType, res.DeviceID)
		fmt.Fprintf(d.Stdout, "Trial from %s to %s.\n", res.TrialStartedAt.UTC().Format(time.RFC3339), res.TrialEndsAt.UTC().Format(time.RFC3339))
		fmt.Fprintf(d.Stdout, "To add another device, run on it: syncsave account join --server %s\n", res.ServerURL)
	case "account join":
		return join(ctx, exec, req, d)
	case "pair":
		res, err := exec.Pair(ctx, pos[0])
		if err != nil {
			return fail(d, label, err)
		}
		fmt.Fprintf(d.Stdout, "Code approved: device %q (%s) joins your account; it finishes linking on its own in a few seconds.\n", res.DeviceName, res.DeviceType)
	case "devices":
		res, err := exec.Devices(ctx)
		if err != nil {
			return fail(d, label, err)
		}
		printDevices(d.Stdout, res)
	case "devices rename":
		res, err := exec.RenameDevice(ctx, pos[0], pos[1])
		if err != nil {
			return fail(d, label, err)
		}
		fmt.Fprintf(d.Stdout, "Device %s renamed %q; its Versions show this name.\n", res.Device.DeviceID, res.Device.Name)
	case "devices remove":
		res, err := exec.RemoveDevice(ctx, pos[0])
		if err != nil {
			return fail(d, label, err)
		}
		fmt.Fprintf(d.Stdout, "Device %q (%s) removed: its token no longer works; its saves and Versions stay.\n", res.Device.Name, res.Device.DeviceID)
		if res.StorageNotice != "" {
			fmt.Fprintf(d.Stdout, "Storage: %s.\n", res.StorageNotice)
		}
	}
	return 0
}

// join asks for a pairing code, shows it, then asks every 2 seconds whether
// it was approved, showing each new code, until the Device is linked, the
// player stops or an error other than the Service out of reach ends the
// wait; the pairing is then forgotten.
func join(ctx context.Context, exec daemon.Executor, req daemon.AccountRequest, d deps) int {
	const label = "account join"
	st, err := exec.StartJoin(ctx, req)
	if err != nil {
		return fail(d, label, err)
	}
	clock := d.Clock
	if clock == nil {
		clock = newWaitClock()
	}
	shown := st.PairingCode
	fmt.Fprintf(d.Stdout, "Pairing code: %s\n", shown)
	fmt.Fprintf(d.Stdout, "On a device already linked to your account, run: syncsave pair %s\n", shown)
	fmt.Fprintf(d.Stdout, "The code is valid for %s; a new one comes when it expires. Waiting for the approval (Ctrl+C to stop).\n", validity(st.ExpiresInMS))
	unreachable := false
	for {
		if err := clock.Sleep(ctx, joinPollEvery); err != nil {
			return stopJoin(exec, d)
		}
		st, err = exec.JoinStatus(ctx)
		var opErr *daemon.OpError
		switch {
		case ctx.Err() != nil:
			return stopJoin(exec, d)
		case errors.As(err, &opErr) && opErr.Code == daemon.CodeServiceUnreachable:
			// Said once while the Service stays out of reach; the wait goes on.
			if !unreachable {
				fmt.Fprintf(d.Stderr, "syncsave %s: the Service cannot be reached; still waiting for the approval\n", label)
				unreachable = true
			}
			continue
		case err != nil:
			// The wait ends: it is forgotten, so that a later join does not
			// take it back.
			forgetJoin(exec)
			return fail(d, label, err)
		}
		unreachable = false
		switch st.State {
		case daemon.JoinWaiting:
			if st.PairingCode != shown {
				shown = st.PairingCode
				fmt.Fprintf(d.Stdout, "The code expired; new pairing code: %s\n", shown)
				fmt.Fprintf(d.Stdout, "On a device already linked to your account, run: syncsave pair %s\n", shown)
			}
		case daemon.JoinLinked:
			fmt.Fprintf(d.Stdout, "Linked: device %q (%s) joined player %s with %s", st.DeviceName, st.DeviceID, st.PlayerID, st.ServerURL)
			if st.PairingDurationMS != nil {
				fmt.Fprintf(d.Stdout, " in %s", pairingDuration(*st.PairingDurationMS))
			}
			fmt.Fprintln(d.Stdout, ".")
			return 0
		default:
			fmt.Fprintf(d.Stderr, "syncsave %s: the pairing was cancelled\n", label)
			return 1
		}
	}
}

// stopJoin forgets the pairing that the player stopped.
func stopJoin(exec daemon.Executor, d deps) int {
	forgetJoin(exec)
	fmt.Fprintln(d.Stderr, "syncsave account join: pairing stopped")
	return 1
}

// forgetJoin cancels the pairing in progress, within cancelTimeout and
// whatever the context of the command: the code then expires at the
// Service on its own.
func forgetJoin(exec daemon.Executor) {
	ctx, cancel := context.WithTimeout(context.Background(), cancelTimeout)
	defer cancel()
	_, _ = exec.CancelJoin(ctx)
}

// validity writes the validity of a code: whole minutes, else seconds.
func validity(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%d minutes", int64(d/time.Minute))
	}
	return fmt.Sprintf("%d seconds", int64(d/time.Second))
}

// pairingDuration writes the pairing duration: seconds, or minutes and
// seconds.
func pairingDuration(ms int64) string {
	s := ms / 1000
	if s < 60 {
		return fmt.Sprintf("%d s", s)
	}
	return fmt.Sprintf("%d min %d s", s/60, s%60)
}

// printDevices writes one line per Device: id, name, type, last activity
// by the Service clock, state, and this Device marked.
func printDevices(w io.Writer, res daemon.DevicesResult) {
	if len(res.Devices) == 0 {
		fmt.Fprintln(w, "No device.")
		return
	}
	for _, dv := range res.Devices {
		seen := "never active"
		if dv.LastSeenAt != nil {
			seen = "last active " + *dv.LastSeenAt
		}
		line := fmt.Sprintf("%s  %q  %s  %s  %s", dv.DeviceID, dv.Name, dv.Type, seen, dv.State)
		if dv.Current {
			line += "  (this device)"
		}
		fmt.Fprintln(w, line)
	}
}

// waitClock is the monotonic clock of this process for the waits of
// account join, when deps sets none.
type waitClock struct{ start time.Time }

func newWaitClock() daemon.Clock { return waitClock{start: time.Now()} }

func (c waitClock) Now() time.Duration { return time.Since(c.start) }

func (waitClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
