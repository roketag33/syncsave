// Command syncsave-server is the SyncSave Service: it serves the landing
// page and, later, the /v1 API. Administration goes only through the
// "admin" subcommand, run with docker exec (AD-19).
//
//	syncsave-server [serve]        run the HTTP server (applies migrations first)
//	syncsave-server admin migrate  apply the database migrations and exit
//	syncsave-server healthcheck    GET the local /healthz (Compose healthcheck)
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/config"
	"github.com/roketag33/syncsave/internal/server/store"
	"github.com/roketag33/syncsave/internal/server/web"
)

const usage = `Usage:
  syncsave-server [serve]        run the HTTP server (applies migrations first)
  syncsave-server admin migrate  apply the database migrations and exit
  syncsave-server healthcheck    check that the local server answers /healthz

Configuration (environment):
  SYNCSAVE_DATABASE_URL or SYNCSAVE_DATABASE_URL_FILE  Postgres connection (required)
  SYNCSAVE_HTTP_ADDR      listen address (default :8080)
  SYNCSAVE_PUBLIC_URL     public base URL of the page, for the share link (optional)
  SYNCSAVE_CONTACT_EMAIL  address shown on the contact page (optional)
`

const adminUsage = `Usage:
  syncsave-server admin migrate  apply the database migrations and exit
`

// dbWait bounds how long startup waits for Postgres.
const dbWait = 60 * time.Second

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
		return serve(stderr)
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

	handler, err := web.New(web.Options{
		Store:        st,
		Catalog:      catalog,
		Logger:       web.NewLogger(logOut),
		PublicURL:    cfg.PublicURL,
		ContactEmail: cfg.ContactEmail,
	})
	if err != nil {
		log.Error("cannot build the HTTP handler", "error", err.Error())
		return 1
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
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
		return adminMigrate(stderr)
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
