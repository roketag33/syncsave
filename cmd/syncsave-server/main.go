// Command syncsave-server is the SyncSave Service: it serves the landing
// page and the /v1 synchronisation API. Administration goes only through
// the "admin" subcommand, run with docker exec (AD-19).
//
//	syncsave-server [serve]        run the HTTP server (applies migrations first)
//	syncsave-server admin migrate  apply the database migrations and exit
//	syncsave-server admin enroll --device-name NAME [--player UUID]
//	                               issue a device token (shown once)
//	syncsave-server admin publish-catalog --file FILE|-
//	                               check and publish a signed catalogue
//	syncsave-server healthcheck    GET the local /healthz (Compose healthcheck)
//	syncsave-server admin licence set --player UUID [--state S] [--hosting-days N]
//	                               set the licence of a Player
//	syncsave-server admin licence keygen --out FILE
//	                               create a licence signing key (no database)
//	syncsave-server admin stats    print the sales counters
//	syncsave-server admin counters print the waitlist counters and the preorders paid
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/billing"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/blob/fsblob"
	servercatalog "github.com/roketag33/syncsave/internal/server/catalog"
	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/releases"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/telemetry"
	"github.com/roketag33/syncsave/internal/server/web"
)

const usage = `Usage:
  syncsave-server [serve]        run the HTTP server (applies migrations first)
  syncsave-server admin migrate  apply the database migrations and exit
  syncsave-server admin enroll --device-name NAME [--player UUID]
                                 issue a device token for a Player (shown once)
  syncsave-server admin publish-catalog --file FILE|-
                                 check a signed catalogue of Adapters and publish it
  syncsave-server healthcheck    check that the local server answers /healthz
  syncsave-server admin licence set --player UUID [--state STATE] [--hosting-days N]
                                 set the licence of a Player and print it
  syncsave-server admin licence keygen --out FILE
                                 create a licence signing key (no database)
  syncsave-server admin stats    print the sales counters (licences, options, refunds)
  syncsave-server admin counters print the waitlist counters (communities, devices, titles, preorders)

Configuration (environment):
  SYNCSAVE_DATABASE_URL or SYNCSAVE_DATABASE_URL_FILE  Postgres connection (required)
  SYNCSAVE_HTTP_ADDR      listen address (default :8080)
  SYNCSAVE_PUBLIC_URL     public base URL of the page, for the share link (optional)
  SYNCSAVE_CONTACT_EMAIL  address shown on the contact page and the legal notice (optional)
  SYNCSAVE_PUBLISHER_NAME    publisher of the legal notice; empty shows "to be provided" (optional)
  SYNCSAVE_HOSTING_PROVIDER  hosting provider of the legal notice; empty shows "to be provided" (optional)
  SYNCSAVE_SIGNUP_LIMIT_PER_HOUR  waitlist signups per client address and hour (default 20)
  SYNCSAVE_TRUSTED_PROXIES  comma-separated IPs or CIDRs whose X-Forwarded-For is believed;
                          empty: the TCP peer is the client (optional)
  SYNCSAVE_BLOB_DIR      folder of the Version archives; empty disables /v1 (optional)
  SYNCSAVE_MAX_VERSION_BYTES  cap of a Version in bytes (default 536870912)
  SYNCSAVE_LICENCE_KEY_FILE  path of the licence signing key, a Docker secret (required by serve)
  SYNCSAVE_STORAGE_KEY_FILE  file holding the key that seals the storage credentials of
                          the Players (standard base64 of 32 bytes); empty or invalid
                          disables the storage of the Players (optional)
  SYNCSAVE_GOOGLE_CLIENT_ID, SYNCSAVE_GOOGLE_CLIENT_SECRET_FILE
                          OAuth application at Google and path of its secret; without both,
                          or without the storage key, Google Drive is hidden (optional)
  SYNCSAVE_BILLING_PROVIDER  payment provider: paddle, polar or empty (no purchase)
  SYNCSAVE_BILLING_API_KEY_FILE, SYNCSAVE_BILLING_WEBHOOK_SECRET_FILE
                          paths of the Docker secrets of the provider; unreadable: no purchase
  SYNCSAVE_BILLING_PRICE_LICENCE, SYNCSAVE_BILLING_PRICE_HOSTING, SYNCSAVE_BILLING_PRICE_PREORDER
                          ids of the products at the provider (preorder optional)
  SYNCSAVE_BILLING_PRICE_PREORDER_HOSTED
                          id of the preorder with one year of hosting; the preorders open
                          only with both preorder ids (optional)
  SYNCSAVE_PRICE_LICENCE_PREORDER, SYNCSAVE_PRICE_LICENCE_LAUNCH, SYNCSAVE_PRICE_HOSTED_PREORDER,
  SYNCSAVE_PRICE_HOSTED_LAUNCH, SYNCSAVE_PRICE_HOSTED_YEARLY
                          amounts shown by the page, whole euros (defaults 9, 12, 21, 24, 12);
                          keep them equal to the prices of the products at the provider
  SYNCSAVE_BILLING_SANDBOX  true uses the sandbox of the provider (default false)
  SYNCSAVE_RELEASES_DIR  folder of the signed client binaries (release-tool sign), served
                          on /v1/releases; empty publishes nothing (optional)
  SYNCSAVE_DOWNLOAD_PUBLIC  true announces the download page (/en/download): a link on the
                          home page, and search engines may index it; false or empty: the
                          page exists at its address only (default false)
  SYNCSAVE_GLITCHTIP_SERVER_DSN   DSN of the GlitchTip project syncsave-server, which receives
                          the internal errors of the Service; empty sends nothing (optional)
  SYNCSAVE_GLITCHTIP_CLIENTS_DSN  DSN of the GlitchTip project syncsave-clients, which receives
                          the errors the clients report to /v1/telemetry; empty sends nothing (optional)
`

const adminUsage = `Usage:
  syncsave-server admin migrate  apply the database migrations and exit
  syncsave-server admin enroll --device-name NAME [--player UUID]
      create a Device (and a new Player unless --player names one) and print
      its token once; only the SHA-256 digest of the token is stored
  syncsave-server admin publish-catalog --file FILE|-
      check a signed catalogue (made by catalog-tool sign) with the public
      keys embedded in this binary, then publish it on GET /v1/catalog; a
      refusal is an RFC 9457 problem on stderr and nothing is kept
  syncsave-server admin licence set --player UUID [--state STATE] [--hosting-days N]
      set the licence of a Player (trial, trial_ended, preordered, active,
      refunded) and its hosted option, then print the licence
  syncsave-server admin licence keygen --out FILE
      create a licence signing key in FILE (mode 0600, never overwritten)
      and print its key id and public key; no database
  syncsave-server admin stats
      print the sales counters: licences paid, preorders, years of the
      hosted option paid and refunds
  syncsave-server admin counters
      print the waitlist counters: signups, communities, and signups by
      community, device family and title variant, then the preorders paid
      and not refunded, by formula
`

// catalogKeys returns the public keys that publish-catalog trusts: the keys
// embedded in the binary (catalog/keys.json). Tests replace it. The Service
// never reads a private key.
var catalogKeys = catalogsign.EmbeddedKeys

// stdin is read by publish-catalog --file -; tests replace it.
var stdin io.Reader = os.Stdin

// dbWait bounds how long startup waits for Postgres.
const dbWait = 60 * time.Second

// reportFlush bounds how long the Service waits, when it stops, for the
// errors still queued for GlitchTip.
const reportFlush = 2 * time.Second

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		return serve(stdout)
	case "admin":
		return admin(args, stdout, stderr)
	case "healthcheck":
		return healthcheck(stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

func newLogger(w io.Writer) *slog.Logger {
	return web.NewLogger(w).With("component", "server")
}

func serve(logOut io.Writer) int {
	log := newLogger(logOut)
	cfg, err := config.Load(os.Getenv, os.ReadFile)
	if err != nil {
		log.Error("invalid configuration", "error", err.Error())
		return 1
	}
	// GlitchTip (AD-21): each DSN is optional; without it nothing leaves
	// the Service for that project (E02-REQ-65). The reporters log their
	// own failures on the plain logger; every other logger of the Service
	// sends its error records to syncsave-server (E02-REQ-61).
	metrics := telemetry.NewMetrics()
	serverReporter := telemetry.NewReporter(telemetry.ReporterOptions{
		DSN: cfg.GlitchTipServerDSN, Project: telemetry.ProjectServer, Release: release(), Logger: log,
	})
	clientsReporter := telemetry.NewReporter(telemetry.ReporterOptions{
		DSN: cfg.GlitchTipClientsDSN, Project: telemetry.ProjectClients, Release: release(), Logger: log,
	})
	defer func() {
		serverReporter.Flush(reportFlush)
		clientsReporter.Flush(reportFlush)
	}()
	reporting := telemetry.NewLogHandler(web.NewLogger(logOut).Handler(), serverReporter, metrics)
	reqLog := slog.New(reporting)
	log = reqLog.With("component", "server")

	// The licence signing key comes before anything else: without it the
	// Service does not start (E07-REQ-43). Its errors never quote the key.
	if cfg.LicenceKeyFile == "" {
		log.Error(licenceKeyRequired)
		return 1
	}
	licenceKey, err := loadLicenceKey(cfg.LicenceKeyFile, os.ReadFile)
	if err != nil {
		log.Error("invalid licence signing key", "error", err.Error())
		return 1
	}
	catalog, err := i18n.Load()
	if err != nil {
		log.Error("invalid message catalogue", "error", err.Error())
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
	log.Info("migrations applied")

	// The payment provider is optional: without it nothing is sold and
	// everything else works (E07-REQ-46).
	provider := billingProvider(cfg.Billing, os.ReadFile, log)
	var webBilling *web.Billing
	var purchases api.PurchaseStore
	var webhook http.Handler
	if provider != nil {
		webBilling = &web.Billing{Provider: provider, Refs: st, Preorders: preordersOpen(cfg.Billing)}
		purchases = st
		webhook = billing.NewWebhookHandler(provider, st, nil, reqLog)
	}

	// The BlobStore is optional: without a blob folder, /v1 answers 503
	// sync_disabled, the export of the account space answers 503 and the
	// pages keep working.
	var blobs blob.Store
	if cfg.BlobDir != "" {
		fs, err := fsblob.New(cfg.BlobDir)
		if err != nil {
			log.Error("blob folder unavailable", "error", err.Error())
			return 1
		}
		blobs = fs
	} else {
		log.Warn("synchronisation disabled: " + config.EnvBlobDir + " is not set")
	}

	// One count of unknown licence keys per address, shared by the account
	// space and /v1 (E07-REQ-75).
	keyAttempts := web.NewAttemptLimiter(web.MaxWrongAttemptsPerHour, nil)
	// The key of the storage credentials is optional (story 8.1): without
	// it, /v1/storage and the Storage panel of the account space answer 503.
	sealer := storageSealer(cfg.StorageKeyFile, log)
	// Google Drive is optional too (story 8.2): hidden without its OAuth
	// application or without the storage key.
	google := googleStorage(cfg, sealer, os.ReadFile, log)
	// The amounts of the page and of the preorders (E01-REQ-18): those of
	// the configuration, the decided ones otherwise.
	pricing := pagePricing(cfg.Prices)
	// The signed client binaries are optional (story 4.1): without a folder,
	// /v1/releases answers 404. A nil *releases.Dir never goes into the
	// interface.
	var releaseStore api.ReleaseStore
	if cfg.ReleasesDir != "" {
		releaseStore = releases.New(cfg.ReleasesDir)
	}
	download, err := downloadPage(cfg)
	if err != nil {
		log.Error("invalid distribution keys", "error", err.Error())
		return 1
	}
	page, err := web.New(web.Options{
		Store:              st,
		Catalog:            catalog,
		Logger:             reqLog,
		PublicURL:          cfg.PublicURL,
		ContactEmail:       cfg.ContactEmail,
		PublisherName:      cfg.PublisherName,
		HostingProvider:    cfg.HostingProvider,
		SignupLimitPerHour: cfg.SignupLimitPerHour,
		TrustedProxies:     cfg.TrustedProxies,
		Pricing:            &pricing,
		Billing:            webBilling,
		Account: &web.Account{
			Store:           st,
			Blobs:           blobs,
			KeyAttempts:     keyAttempts,
			MaxVersionBytes: cfg.MaxVersionBytes,
			// The Storage panel (story 8.4) reaches the storage of a player by
			// the guarded client: no internal address, no redirect.
			Storage: &web.AccountStorage{Store: st, Sealer: sealer, Google: google},
		},
		Download: download,
	})
	if err != nil {
		log.Error("cannot build the HTTP handler", "error", err.Error())
		return 1
	}
	sync, err := api.New(api.Options{
		Store:           st,
		Blobs:           blobs,
		MaxVersionBytes: cfg.MaxVersionBytes,
		Logger:          reqLog,
		TrustedProxies:  cfg.TrustedProxies,
		Catalogs:        st,
		GameBindings:    st,
		Library:         st,
		LicenceKey:      licenceKey,
		Storage:         st,
		Sealer:          sealer,
		Google:          google,
		Purchases:       purchases,
		Releases:        releaseStore,
		AccountWeb:      st,
		KeyAttempts:     keyAttempts,
	})
	// The API keeps its own copy of the key.
	clear(licenceKey)
	if err != nil {
		log.Error("cannot build the API handler", "error", err.Error())
		return 1
	}

	// The relay of the anonymous events (story 2.4): no token, a schema,
	// a limit per address, aggregates without any identifier (INV-19).
	relay, err := telemetry.NewRelay(telemetry.RelayOptions{
		Store:          st,
		Clients:        clientsReporter,
		Metrics:        metrics,
		Logger:         reqLog,
		TrustedProxies: cfg.TrustedProxies,
	})
	if err != nil {
		log.Error("cannot build the telemetry relay", "error", err.Error())
		return 1
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: rootHandlerWith(sync, page, webhook, serviceRoutes{
			Ready:     telemetry.Probes{Ping: st.Ping}.Ready(),
			Metrics:   metrics,
			Telemetry: relay,
			Logger:    log,
			// The subnet of the Traefik network: its containers never
			// reach the probes (review 2.4).
			ProxyNetworks: cfg.TrustedProxies,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	// With synchronisation on, the pruner removes the Versions the Service
	// no longer keeps and their archives a day later (AD-04, AD-20). It stops
	// with the server, before the store closes (defers run in reverse).
	// With the key of the storage credentials, it also deletes the archives
	// of pruned Versions kept in the storage of their Player (story 8.3).
	if blobs != nil {
		pruneCtx, cancelPrune := context.WithCancel(ctx)
		pruned := make(chan struct{})
		var player *api.PlayerStorage
		if sealer != nil {
			player = &api.PlayerStorage{Store: st, Sealer: sealer, Google: google}
		}
		go func() {
			defer close(pruned)
			api.RunPrunerWith(pruneCtx, st, blobs, player, reqLog, api.DefaultPruneEvery)
		}()
		defer func() {
			cancelPrune()
			<-pruned
		}()
	}

	errs := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr)
		errs <- srv.ListenAndServe()
	}()

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "error", err.Error())
			return 1
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error("shutdown", "error", err.Error())
			return 1
		}
	}
	return 0
}

// downloadPage configures the download page (story 4.7), which trusts the
// distribution keys embedded in this binary. It offers a version only when
// its links work: they go through /v1, which serves the releases folder and
// answers 503 without a blob folder.
func downloadPage(cfg config.Config) (*web.Download, error) {
	d := &web.Download{Public: cfg.DownloadPublic}
	if cfg.ReleasesDir == "" || cfg.BlobDir == "" {
		return d, nil
	}
	keys, err := releasesign.EmbeddedKeys()
	if err != nil {
		return nil, err
	}
	d.Releases, d.Keys = releases.New(cfg.ReleasesDir), keys
	return d, nil
}

// storageSealer returns the sealer of the storage credentials of the
// Players, or nil (E08-REQ-07). Without a key file, or with one that cannot
// be read or does not hold a valid key, the Service still runs: GET and PUT
// /v1/storage answer 503 storage_encryption_unavailable and the rest of /v1
// works. The log names the cause, never the content of the file.
func storageSealer(path string, log *slog.Logger) *credentials.Sealer {
	if path == "" {
		log.Warn("player storage disabled: " + config.EnvStorageKeyFile + " is not set")
		return nil
	}
	key, err := credentials.LoadKeyFile(path)
	if err != nil {
		log.Error("player storage disabled: invalid storage key", "error", err.Error())
		return nil
	}
	sealer, err := credentials.NewSealer(key)
	clear(key) // the sealer keeps no reference to it
	if err != nil {
		log.Error("player storage disabled: invalid storage key", "error", err.Error())
		return nil
	}
	return sealer
}

// rootHandler routes /v1/ to the API, POST /webhooks/billing to the
// webhooks of the payment provider when one is configured (webhook non-nil),
// and the rest to the page. The body limit and the cross-origin protection
// of the page do not apply to /v1 nor to the webhooks, which the provider
// sends from its own servers; the HTML answers of the page do not change.
func rootHandler(sync, page, webhook http.Handler) http.Handler {
	return rootHandlerWith(sync, page, webhook, serviceRoutes{})
}

// serviceRoutes are the routes of the light observability (story 2.4,
// AD-21). Each nil field leaves its route out.
type serviceRoutes struct {
	// Ready serves /readyz, on the internal network only.
	Ready http.Handler
	// Metrics serves /metrics, on the internal network only, and counts
	// the requests of /v1, of the page and of the webhooks.
	Metrics *telemetry.Metrics
	// Telemetry is the relay of the anonymous events, /v1/telemetry.
	Telemetry http.Handler
	// Logger logs at error level the panics of the relay and of the
	// webhooks, which do not recover their own (the API and the page do).
	Logger *slog.Logger
	// ProxyNetworks are the networks of the reverse proxy
	// (SYNCSAVE_TRUSTED_PROXIES): a peer there gets 404 from the probes,
	// like a request that carries a forwarded header.
	ProxyNetworks []netip.Prefix
}

// rootHandlerWith is rootHandler with the probes, the metrics and the
// relay. /healthz, /readyz and /metrics answer 404 to a request that came
// through Traefik (E02-REQ-62) or from a peer of the proxy network; the
// relay takes /v1/telemetry before the
// API.
func rootHandlerWith(sync, page, webhook http.Handler, routes serviceRoutes) http.Handler {
	m := routes.Metrics
	mux := http.NewServeMux()
	mux.Handle("/v1/", m.Instrument(telemetry.HandlerV1, sync))
	if routes.Telemetry != nil {
		mux.Handle(telemetry.RelayPath, telemetry.LogPanics(routes.Logger, m.Instrument(telemetry.HandlerV1, routes.Telemetry)))
	}
	if webhook != nil {
		mux.Handle(billing.WebhookPath, telemetry.LogPanics(routes.Logger, m.Instrument(telemetry.HandlerWebhook, webhook)))
	}
	internal := func(h http.Handler) http.Handler { return telemetry.InternalOnlyOutside(routes.ProxyNetworks, h) }
	mux.Handle("GET /healthz", internal(page))
	if routes.Ready != nil {
		mux.Handle("GET /readyz", internal(routes.Ready))
	}
	if m != nil {
		mux.Handle("GET /metrics", internal(m.Handler()))
	}
	mux.Handle("/", m.Instrument(telemetry.HandlerWeb, page))
	return mux
}

// release names the build in the events sent to GlitchTip: the VCS
// revision when the binary carries it.
func release() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				return "syncsave-server@" + s.Value
			}
		}
	}
	return "syncsave-server@unknown"
}

// openStore connects to Postgres, retrying while it starts.
func openStore(ctx context.Context, databaseURL string, log *slog.Logger) (*store.Store, error) {
	st, err := store.Open(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(dbWait)
	for {
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := st.Ping(pingCtx)
		cancel()
		if err == nil {
			return st, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			st.Close()
			return nil, err
		}
		log.Warn("waiting for the database", "error", err.Error())
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func admin(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, adminUsage)
		return 0
	}
	switch args[0] {
	case "migrate":
		return adminMigrate(stdout)
	case "enroll":
		return adminEnroll(args[1:], stdout, stderr)
	case "publish-catalog":
		return adminPublishCatalog(args[1:], stdout, stderr)
	case "licence":
		return adminLicence(args[1:], stdout, stderr)
	case "stats":
		return adminStats(args[1:], stdout, stderr)
	case "counters":
		return adminCounters(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, adminUsage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown admin command %q\n\n%s", args[0], adminUsage)
		return 2
	}
}

func adminMigrate(logOut io.Writer) int {
	log := newLogger(logOut).With("command", "admin migrate")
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
	log.Info("migrations applied")
	return 0
}

// adminEnroll creates a Device and prints its token once (E02-REQ-18). The
// database keeps only the SHA-256 digest of the token. Logs go to stderr so
// that stdout holds the answer only.
func adminEnroll(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin enroll", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("device-name", "", "name of the Device, 1 to 64 characters (required)")
	player := flags.String("player", "", "UUID of an existing Player; empty creates a new Player")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", flags.Arg(0), adminUsage)
		return 2
	}
	deviceName := strings.TrimSpace(*name)
	if deviceName == "" || utf8.RuneCountInString(deviceName) > 64 || strings.IndexFunc(deviceName, unicode.IsControl) >= 0 {
		fmt.Fprintf(stderr, "--device-name is required: 1 to 64 printable characters\n\n%s", adminUsage)
		return 2
	}
	playerID := strings.TrimSpace(*player)
	if playerID != "" {
		u, err := uuid.Parse(playerID)
		if err != nil {
			fmt.Fprintf(stderr, "--player %q is not a UUID\n", playerID)
			return 2
		}
		playerID = u.String()
	}

	log := newLogger(stderr).With("command", "admin enroll")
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

	token, digest := api.NewDeviceToken()
	dev, err := st.EnrollDevice(ctx, store.NewDevice{PlayerID: playerID, Name: deviceName, TokenSHA256: digest[:]})
	if errors.Is(err, store.ErrPlayerNotFound) {
		fmt.Fprintf(stderr, "player %s does not exist\n", playerID)
		return 1
	}
	if err != nil {
		log.Error("enrolment failed", "error", err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "player_id: %s\ndevice_id: %s\ndevice_name: %s\ndevice_token: %s\n", dev.PlayerID, dev.ID, dev.Name, token)
	fmt.Fprintln(stdout, "The token is shown only once. On the device, run: syncsave enroll --server <URL> --token-file -")
	return 0
}

// adminPublishCatalog checks a signed catalogue with the embedded public
// keys and keeps it (E03-REQ-05, E03-REQ-06). A refusal is written as an
// RFC 9457 problem on one line of stderr, with exit code 1, and nothing is
// kept. Logs go to stderr so that stdout holds the answer only.
func adminPublishCatalog(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("admin publish-catalog", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("file", "", "signed catalogue made by catalog-tool sign; - reads standard input (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n\n%s", flags.Arg(0), adminUsage)
		return 2
	}
	if *file == "" {
		fmt.Fprintf(stderr, "--file is required\n\n%s", adminUsage)
		return 2
	}
	var in io.Reader = stdin
	if *file != "-" {
		f, err := os.Open(*file)
		if err != nil {
			fmt.Fprintf(stderr, "cannot read %s\n", *file)
			return 1
		}
		defer f.Close()
		in = f
	}
	// One byte more than the limit, so that an oversized envelope is refused
	// by the check rather than cut.
	env, err := io.ReadAll(io.LimitReader(in, catalogsign.MaxEnvelopeBytes+1))
	if err != nil {
		fmt.Fprintf(stderr, "cannot read %s\n", *file)
		return 1
	}

	log := newLogger(stderr).With("command", "admin publish-catalog")
	keys, err := catalogKeys()
	if err != nil {
		log.Error("invalid embedded catalogue keys", "error", err.Error())
		return 1
	}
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

	pub, err := servercatalog.Publish(ctx, st, keys, env)
	var refusal *servercatalog.Refusal
	if errors.As(err, &refusal) {
		line, merr := json.Marshal(refusal.Problem())
		if merr != nil {
			log.Error("publication refused", "code", refusal.Code)
			return 1
		}
		fmt.Fprintf(stderr, "%s\n", line)
		return 1
	}
	if err != nil {
		log.Error("publication failed", "error", err.Error())
		return 1
	}
	outcome := "published"
	if !pub.Stored {
		outcome = "already published"
	}
	fmt.Fprintf(stdout, "catalog_version: %d\nkey_id: %s\n%s\n", pub.Version, pub.KeyID, outcome)
	return 0
}

// healthcheck requests /healthz on the local server. The runtime image has
// no shell nor curl, so Compose runs this subcommand.
func healthcheck(stderr io.Writer) int {
	target, err := healthURL(config.HTTPAddr(os.Getenv))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(target)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "healthz answered %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

// healthURL turns a listen address into the local /healthz URL.
func healthURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("invalid %s %q: %w", config.EnvHTTPAddr, addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}
