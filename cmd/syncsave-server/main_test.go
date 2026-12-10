package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/api"
	"github.com/roketag33/syncsave/internal/server/pgtest"
)

func TestRunUsage(t *testing.T) {
	cases := []struct {
		args       []string
		code       int
		stdoutHas  string
		stderrHas  string
		stdoutNone bool
	}{
		{args: []string{"help"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin", "help"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin", "drop-everything"}, code: 2, stderrHas: "unknown admin command", stdoutNone: true},
		{args: []string{"nope"}, code: 2, stderrHas: "unknown command", stdoutNone: true},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%v: exit code %d, want %d", c.args, code, c.code)
		}
		if c.stdoutHas != "" && !strings.Contains(stdout.String(), c.stdoutHas) {
			t.Errorf("%v: stdout %q lacks %q", c.args, stdout.String(), c.stdoutHas)
		}
		if c.stderrHas != "" && !strings.Contains(stderr.String(), c.stderrHas) {
			t.Errorf("%v: stderr %q lacks %q", c.args, stderr.String(), c.stderrHas)
		}
		if c.stdoutNone && stdout.Len() > 0 {
			t.Errorf("%v: unexpected stdout %q", c.args, stdout.String())
		}
	}
}

func TestServeAndMigrateNeedTheDatabaseURL(t *testing.T) {
	t.Setenv("SYNCSAVE_DATABASE_URL", "")
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	for _, args := range [][]string{nil, {"serve"}, {"admin", "migrate"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 {
			t.Errorf("%v: exit code %d, want 1", args, code)
		}
		// The Service writes its JSON logs on standard output (AD-21).
		if !strings.Contains(stdout.String(), `"level":"ERROR"`) || !strings.Contains(stdout.String(), "SYNCSAVE_DATABASE_URL") {
			t.Errorf("%v: expected a JSON error naming the variable on stdout, got %q", args, stdout.String())
		}
	}
}

func TestHealthURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"[::]:8080":      "http://127.0.0.1:8080/healthz",
		"127.0.0.1:8081": "http://127.0.0.1:8081/healthz",
		"[::1]:8082":     "http://[::1]:8082/healthz",
	}
	for addr, want := range cases {
		got, err := healthURL(addr)
		if err != nil || got != want {
			t.Errorf("healthURL(%q) = %q, %v; want %q", addr, got, err, want)
		}
	}
	if _, err := healthURL("no-port"); err == nil {
		t.Error("healthURL(no-port): expected an error")
	}
}

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var tokenLine = regexp.MustCompile(`(?m)^device_token: (ssd_[A-Za-z0-9_-]{43})$`)

func field(t *testing.T, out, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + name + `: (\S+)$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("output lacks %s:\n%s", name, out)
	}
	return m[1]
}

// E02-REQ-18: admin enroll creates the Player, prints the token once and
// stores only its SHA-256 digest; --player reuses a Player; an unknown
// Player exits with 1.
func TestAdminEnroll(t *testing.T) {
	dbURL := pgtest.NewDatabase(t)
	t.Setenv("SYNCSAVE_DATABASE_URL", dbURL)
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "enroll", "--device-name", "PC"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	out := stdout.String()
	m := tokenLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no device token in output:\n%s", out)
	}
	token := m[1]
	player := field(t, out, "player_id")
	device := field(t, out, "device_id")
	if strings.Contains(stderr.String(), token) {
		t.Error("the token reached the logs")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sum := sha256.Sum256([]byte(token))
	var stored []byte
	var name, owner string
	if err := pool.QueryRow(ctx, `SELECT token_sha256, name, player_id::text FROM devices WHERE id = $1`, device).Scan(&stored, &name, &owner); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, sum[:]) || name != "PC" || owner != player {
		t.Errorf("device row: digest match %v, name %q, player %s", bytes.Equal(stored, sum[:]), name, owner)
	}
	var clear int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE position(convert_to($1, 'UTF8') in token_sha256) > 0 OR name = $1`, token).Scan(&clear); err != nil || clear != 0 {
		t.Errorf("the token is stored in clear (%d rows, %v)", clear, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "enroll", "--device-name", "Deck", "--player", player}, &stdout, &stderr); code != 0 {
		t.Fatalf("--player: exit code %d; stderr %s", code, stderr.String())
	}
	if got := field(t, stdout.String(), "player_id"); got != player {
		t.Errorf("--player: player %s, want %s", got, player)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "enroll", "--device-name", "X", "--player", "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"}, &stdout, &stderr); code != 1 {
		t.Errorf("unknown player: exit code %d, want 1", code)
	}
	if code := run([]string{"admin", "enroll"}, &stdout, &stderr); code != 2 {
		t.Errorf("missing --device-name: exit code %d, want 2", code)
	}
}

// E02-REQ-19: an unknown /v1 route is a 404 problem; the page keeps its
// own answers.
func TestRootHandlerRoutesV1ToTheAPI(t *testing.T) {
	sync, err := api.New(api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<!doctype html>page " + r.URL.Path))
	})
	h := rootHandler(sync, page, nil)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/unknown", nil))
	var p protocol.Problem
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != protocol.MediaTypeProblem ||
		json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.Code != protocol.CodeNotFound {
		t.Errorf("/v1/unknown: %d %q %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	for _, path := range []string{"/fr", "/nope", "/v1"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if path == "/v1" {
			// The mux redirects the subtree root to /v1/; the status code
			// (301 or 307) depends on the Go release.
			if rec.Code/100 != 3 || rec.Header().Get("Location") != "/v1/" {
				t.Errorf("/v1: status %d, Location %q, want a redirect to /v1/", rec.Code, rec.Header().Get("Location"))
			}
			continue
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") || !strings.Contains(rec.Body.String(), "page "+path) {
			t.Errorf("%s: not served by the page: %q", path, rec.Body.String())
		}
	}
}
