package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/store"
)

const countersUsage = `Usage:
  syncsave-server admin counters
      print the waitlist counters: signups, distinct communities, and
      signups by community, device family and title variant; a signup can
      count in several device families, so that section can add up to more
      than the signups; then the preorders paid and not refunded, and those
      preorders by formula (licence, hosted; (unknown) when the order
      carried none), and the preorders whose list price at the provider
      differs from the price shown or is not in euros
`

// adminCounters prints the waitlist counters of OKR-1 (E01-REQ-25) and the
// preorders paid by formula (E01-REQ-26, OKR-2). Like
// admin stats, it applies the pending migrations first, then only reads.
// Logs go to stderr so that stdout holds the answer only.
func adminCounters(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
			fmt.Fprint(stdout, countersUsage)
			return 0
		}
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", args[0], countersUsage)
		return 2
	}
	log := newLogger(stderr).With("command", "admin counters")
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
	c, err := st.SignupCounters(ctx)
	if err != nil {
		log.Error("cannot read the waitlist counters", "error", err.Error())
		return 1
	}
	writeCounters(stdout, c)
	return 0
}

// writeCounters prints one key per line, sections in a fixed order.
func writeCounters(w io.Writer, c store.SignupCounters) {
	fmt.Fprintf(w, "signups: %d\ncommunities: %d\n", c.Signups, c.Communities)
	writeSection(w, "by_community", "(none)", c.ByCommunity)
	writeSection(w, "by_device_family", "(no answer)", c.ByDeviceFamily)
	writeSection(w, "by_title_variant", "(none)", c.ByTitleVariant)
	fmt.Fprintf(w, "preorders_paid: %d\n", c.PreordersPaid)
	writeSection(w, "preorders_paid_by_formula", "(unknown)", c.PreordersByFormula)
	fmt.Fprintf(w, "preorders_price_mismatch: %d\n", c.PreordersPriceMismatch)
}

func writeSection(w io.Writer, name, emptyKey string, counts []store.Count) {
	fmt.Fprintf(w, "%s:\n", name)
	for _, c := range counts {
		key := c.Key
		if key == "" {
			key = emptyKey
		}
		fmt.Fprintf(w, "  %s: %d\n", key, c.Signups)
	}
}
