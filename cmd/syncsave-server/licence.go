package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/store"
)

// licenceKeyRequired is the error "serve" logs when no licence signing key
// is configured (E07-REQ-43).
const licenceKeyRequired = config.EnvLicenceKeyFile + " is required: the path of the licence signing key (Docker secret)"

const licenceUsage = `Usage:
  syncsave-server admin licence set --player UUID [--state STATE] [--restart-trial] [--hosting-days N]
      set the licence of a Player: STATE is one of trial, trial_ended,
      preordered, active, refunded; --state trial keeps the start of the
      trial, --restart-trial (with --state trial) starts it again now for
      14 days; N days of hosted option from now, 0 removes it; at least one
      of --state and --hosting-days
  syncsave-server admin licence keygen --out FILE
      create a licence signing key in FILE (PKCS#8 PEM, mode 0600, never
      overwritten) and print its key id and public key; no database
`

// loadLicenceKey reads the licence signing key from the file named by
// SYNCSAVE_LICENCE_KEY_FILE (AD-15). Its errors name the variable and never
// quote the content of the file.
func loadLicenceKey(path string, readFile func(string) ([]byte, error)) (ed25519.PrivateKey, error) {
	if path == "" {
		return nil, errors.New(licenceKeyRequired)
	}
	data, err := readFile(path)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return nil, fmt.Errorf("%s: cannot read %s: %v", config.EnvLicenceKeyFile, path, err)
	}
	defer clear(data)
	priv, err := licence.LoadPrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %s does not hold a licence signing key: %v", config.EnvLicenceKeyFile, path, err)
	}
	return priv, nil
}

func adminLicence(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, licenceUsage)
		return 0
	}
	switch args[0] {
	case "set":
		return adminLicenceSet(args[1:], stdout, stderr)
	case "keygen":
		return adminLicenceKeygen(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, licenceUsage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown licence command %q\n\n%s", args[0], licenceUsage)
		return 2
	}
}

// adminLicenceSet changes the licence of a Player (E07-REQ-40, E07-REQ-41)
// and prints it. Every date is the Service clock (INV-16). Logs go to
// stderr so that stdout holds the answer only.
func adminLicenceSet(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin licence set", flag.ContinueOnError)
	flags.SetOutput(stderr)
	player := flags.String("player", "", "UUID of the Player (required)")
	state := flags.String("state", "", "licence state: trial, trial_ended, preordered, active or refunded")
	hostingDays := flags.Int("hosting-days", 0, "days of hosted option from now; 0 removes it")
	restartTrial := flags.Bool("restart-trial", false, "with --state trial: start the trial again now, by the Service clock")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", flags.Arg(0), licenceUsage)
		return 2
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })

	u, err := uuid.Parse(strings.TrimSpace(*player))
	if err != nil {
		fmt.Fprintf(stderr, "--player is required: the UUID of a Player\n\n%s", licenceUsage)
		return 2
	}
	playerID := u.String()
	var change store.LicenceChange
	if set["state"] {
		s := strings.TrimSpace(*state)
		if !protocol.ValidLicenceState(s) {
			fmt.Fprintf(stderr, "--state %q is not a licence state\n\n%s", s, licenceUsage)
			return 2
		}
		change.State = &s
	}
	// Assumption, to be confirmed by the user: restarting a trial is an
	// explicit option; --state trial alone keeps its start (follow-up review
	// of story 7.2).
	if *restartTrial {
		if change.State == nil || *change.State != protocol.LicenceTrial {
			fmt.Fprintf(stderr, "--restart-trial needs --state trial\n\n%s", licenceUsage)
			return 2
		}
		change.RestartTrial = true
	}
	if set["hosting-days"] {
		if *hostingDays < 0 {
			fmt.Fprintf(stderr, "--hosting-days must be 0 or more\n\n%s", licenceUsage)
			return 2
		}
		n := *hostingDays
		change.HostingDays = &n
	}
	if change.State == nil && change.HostingDays == nil {
		fmt.Fprintf(stderr, "nothing to set: give --state or --hosting-days\n\n%s", licenceUsage)
		return 2
	}

	log := newLogger(stderr).With("command", "admin licence set")
	cfg, err := config.Load(os.Getenv, os.ReadFile)
	if err != nil {
		log.Error("invalid configuration", "error", err.Error())
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, cfg.DatabaseURL, log)
	if err != nil {
		log.Error("database unavailable", "error", err.Error())
		return 1
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		log.Error("migrations failed", "error", err.Error())
		return 1
	}

	lic, err := st.SetLicence(ctx, playerID, change)
	if errors.Is(err, store.ErrPlayerNotFound) {
		fmt.Fprintf(stderr, "player %s does not exist\n", playerID)
		return 1
	}
	if err != nil {
		log.Error("licence change failed", "error", err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "player_id: %s\nlicence_state: %s\ntrial_started_at: %s\nlicence_changed_at: %s\nhosting_until: %s\n",
		lic.PlayerID, lic.State, showTime(lic.TrialStartedAt), showTime(lic.ChangedAt), showTime(lic.HostingEndsAt))
	return 0
}

// showTime writes a recorded date in RFC 3339 UTC, or "none".
func showTime(t *time.Time) string {
	if t == nil {
		return "none"
	}
	return t.UTC().Format(time.RFC3339)
}

// adminLicenceKeygen creates a licence signing key without any database: a
// new file only (O_EXCL), mode 0600, PKCS#8 PEM. It prints the key id and
// the public key, never the private key.
func adminLicenceKeygen(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin licence keygen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "file to create for the private key; never overwritten (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", flags.Arg(0), licenceUsage)
		return 2
	}
	path := strings.TrimSpace(*out)
	if path == "" {
		fmt.Fprintf(stderr, "--out is required\n\n%s", licenceUsage)
		return 2
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintf(stderr, "cannot generate a key: %v\n", err)
		return 1
	}
	defer clear(priv)
	data, err := licence.MarshalPrivateKey(priv)
	if err != nil {
		fmt.Fprintf(stderr, "cannot encode the key: %v\n", err)
		return 1
	}
	defer clear(data)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fmt.Fprintf(stderr, "cannot create the folder of %s: %v\n", path, err)
		return 1
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		fmt.Fprintf(stderr, "%s already exists: it is never overwritten\n", path)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "cannot create %s: %v\n", path, err)
		return 1
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		fmt.Fprintf(stderr, "cannot write %s: %v\n", path, err)
		return 1
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(path)
		fmt.Fprintf(stderr, "cannot write %s: %v\n", path, err)
		return 1
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		fmt.Fprintf(stderr, "cannot write %s: %v\n", path, err)
		return 1
	}
	fmt.Fprintf(stdout, "key_id: %s\npublic_key: %s\n", licence.KeyID(pub), base64.StdEncoding.EncodeToString(pub))
	fmt.Fprintln(stdout, "Keep the file secret: mount it as the Docker secret licence_signing_key; the Daemon trusts the public key.")
	return 0
}
