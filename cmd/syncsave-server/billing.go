package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/web"
)

// billingProvider builds the payment provider of the configuration, or nil
// (story 7.4). No provider configured: nothing is sold (E07-REQ-46). A
// secret that cannot be read, an empty one or a missing product id turns
// the purchase off and the rest of the Service starts, as an unreadable
// storage key does; the log names the cause, never the content of a file.
// Only paddle and polar can be built: the test provider lives in tests.
func billingProvider(cfg config.Billing, readFile func(string) ([]byte, error), log *slog.Logger) billing.Provider {
	if cfg.Provider == "" {
		log.Warn("purchase disabled: " + config.EnvBillingProvider + " is not set")
		return nil
	}
	apiKey, err := readSecret(config.EnvBillingAPIKeyFile, cfg.APIKeyFile, readFile)
	if err != nil {
		log.Error("purchase disabled: invalid billing API key", "error", err.Error())
		return nil
	}
	secret, err := readSecret(config.EnvBillingWebhookSecretFile, cfg.WebhookSecretFile, readFile)
	if err != nil {
		log.Error("purchase disabled: invalid billing webhook secret", "error", err.Error())
		return nil
	}
	bc := billing.Config{
		APIKey:        apiKey,
		WebhookSecret: secret,
		Prices:        billingPrices(cfg),
		Sandbox:       cfg.Sandbox,
	}
	var p billing.Provider
	switch cfg.Provider {
	case config.BillingPaddle:
		p, err = billing.NewPaddle(bc)
	case config.BillingPolar:
		p, err = billing.NewPolar(bc)
	default:
		err = fmt.Errorf("unknown provider %q", cfg.Provider)
	}
	if err != nil {
		log.Error("purchase disabled: incomplete billing configuration", "error", err.Error(),
			"hint", "set "+config.EnvBillingPriceLicence+" and "+config.EnvBillingPriceHosting)
		return nil
	}
	log.Info("purchase enabled", "provider", p.Name(), "sandbox", cfg.Sandbox, "preorders", preordersOpen(cfg))
	return p
}

// billingPrices returns the ids of the products of the configuration.
func billingPrices(cfg config.Billing) billing.Prices {
	return billing.Prices{
		Licence: cfg.PriceLicence, Preorder: cfg.PricePreorder, Hosting: cfg.PriceHosting,
		PreorderHosted: cfg.PricePreorderHosted,
	}
}

// preordersOpen reports whether the page sells the preorders (story 1.2):
// both preorder products have an id at the provider. Only one of them would
// sell one formula and not the other, so neither is sold.
func preordersOpen(cfg config.Billing) bool { return billingPrices(cfg).Preorders() }

// pagePricing returns the amounts of the page: those of the configuration,
// the decided amounts for the others (E01-REQ-18).
func pagePricing(p config.Prices) web.Pricing {
	out := web.DefaultPricing
	for _, v := range []struct{ from, to *int }{
		{&p.LicencePreorder, &out.LicencePreorder},
		{&p.LicenceLaunch, &out.LicenceLaunch},
		{&p.HostedPreorder, &out.HostedPreorder},
		{&p.HostedLaunch, &out.HostedLaunch},
		{&p.HostedYearly, &out.HostedYearly},
	} {
		if *v.from > 0 {
			*v.to = *v.from
		}
	}
	return out
}

// readSecret reads the Docker secret named by the variable env. Its errors
// never quote the content of the file.
func readSecret(env, path string, readFile func(string) ([]byte, error)) (string, error) {
	if path == "" {
		return "", errors.New(env + " is not set")
	}
	data, err := readFile(path)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return "", fmt.Errorf("%s: cannot read %s: %v", env, path, err)
	}
	defer clear(data)
	v := strings.TrimSpace(string(data))
	if v == "" {
		return "", fmt.Errorf("%s: %s is empty", env, path)
	}
	return v, nil
}

const statsUsage = `Usage:
  syncsave-server admin stats
      print the sales counters: licences paid, preorders, years of the
      hosted option paid (renewals included) and refunds; each purchase
      counts once, refunded or not
`

// adminStats prints the sales counters (E07-REQ-58, OKR-7). Logs go to
// stderr so that stdout holds the answer only.
func adminStats(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
			fmt.Fprint(stdout, statsUsage)
			return 0
		}
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", args[0], statsUsage)
		return 2
	}
	log := newLogger(stderr).With("command", "admin stats")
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
	c, err := st.SalesCounters(ctx)
	if err != nil {
		log.Error("cannot read the sales counters", "error", err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "licences_paid: %d\npreorders_paid: %d\nhosting_years_paid: %d\nrefunds: %d\npreorders_converted: %d\n",
		c.Licences, c.Preorders, c.HostingYears, c.Refunds, c.Conversions)
	return 0
}
