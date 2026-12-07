// Package pgtest runs tests against a real Postgres: it starts an embedded
// Postgres once per test binary and gives each test a fresh, migrated
// database.
//
// Use it from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }
//
// then call NewDatabase in each test that needs a database. Postgres starts
// on the first call only, so unit tests of the same package never start it.
package pgtest

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/server/store"
)

// PostgresVersion is the version of the embedded Postgres binaries, aligned
// with the postgres:19.0 image of the Compose stacks.
const PostgresVersion = embeddedpostgres.PostgresVersion("19.0.0")

const (
	user         = "syncsave"
	password     = "syncsave"
	templateName = "syncsave_template"
)

var (
	startOnce  sync.Once
	startErr   error
	server     *embeddedpostgres.EmbeddedPostgres
	runtimeDir string
	port       uint32

	createMu sync.Mutex
	counter  atomic.Int64
)

// Main runs the tests and stops Postgres afterwards if a test started it.
func Main(m *testing.M) int {
	code := m.Run()
	if server != nil {
		if err := server.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "pgtest: stop postgres: %v\n", err)
		}
	}
	if runtimeDir != "" {
		_ = os.RemoveAll(runtimeDir)
	}
	return code
}

// NewDatabase creates an empty database with every migration applied and
// returns its connection URL. The database is dropped when the test ends.
func NewDatabase(t testing.TB) string {
	t.Helper()
	startOnce.Do(start)
	if startErr != nil {
		t.Fatalf("pgtest: %v", startErr)
	}

	name := fmt.Sprintf("test_%d", counter.Add(1))
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, connURL("postgres"))
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()

	createMu.Lock()
	_, err = admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, templateName))
	createMu.Unlock()
	if err != nil {
		t.Fatalf("pgtest: create database: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, connURL("postgres"))
		if err != nil {
			t.Errorf("pgtest: connect for cleanup: %v", err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)); err != nil {
			t.Errorf("pgtest: drop database: %v", err)
		}
	})

	return connURL(name)
}

func connURL(database string) string {
	return fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/%s?sslmode=disable", user, password, port, database)
}

func start() {
	dir, err := os.MkdirTemp("", "syncsave-pgtest-")
	if err != nil {
		startErr = fmt.Errorf("create runtime directory: %w", err)
		return
	}
	runtimeDir = dir

	p, err := freePort()
	if err != nil {
		startErr = err
		return
	}
	port = p

	var logs bytes.Buffer
	cfg := embeddedpostgres.DefaultConfig().
		Version(PostgresVersion).
		Port(port).
		Username(user).
		Password(password).
		Database("postgres").
		Encoding("UTF8").
		RuntimePath(filepath.Join(dir, "runtime")).
		DataPath(filepath.Join(dir, "data")).
		StartTimeout(2 * time.Minute).
		StartParameters(map[string]string{
			"fsync":              "off",
			"synchronous_commit": "off",
			"full_page_writes":   "off",
			"max_connections":    "100",
		}).
		Logger(&logs)

	pg := embeddedpostgres.NewDatabase(cfg)
	if err := pg.Start(); err != nil {
		startErr = fmt.Errorf("start embedded postgres %s: %w\n%s", PostgresVersion, err, logs.String())
		return
	}
	server = pg

	if err := createTemplate(); err != nil {
		startErr = err
	}
}

// createTemplate creates and migrates the template that each test database
// copies.
func createTemplate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, connURL("postgres"))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+templateName); err != nil {
		return fmt.Errorf("create template database: %w", err)
	}

	pool, err := pgxpool.New(ctx, connURL(templateName))
	if err != nil {
		return fmt.Errorf("connect to template database: %w", err)
	}
	// A template must have no open connection when it is copied.
	defer pool.Close()
	if err := store.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate template database: %w", err)
	}
	return nil
}

func freePort() (uint32, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("find a free port: %w", err)
	}
	defer func() { _ = l.Close() }()
	return uint32(l.Addr().(*net.TCPAddr).Port), nil
}
