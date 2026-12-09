package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/server/pgtest"
)

// writeLicenceKey writes a licence signing key generated in memory to a
// temporary file and returns its path.
func writeLicenceKey(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data, err := licence.MarshalPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "licence-signing-key")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// E07-REQ-43: serve refuses to start without a readable licence signing
// key, before it opens the database, with a JSON error naming
// SYNCSAVE_LICENCE_KEY_FILE that never quotes the file.
func TestServeRefusesWithoutLicenceKey(t *testing.T) {
	// Unparsable: serve would fail at once if it reached the database.
	t.Setenv("SYNCSAVE_DATABASE_URL", "postgres://%zz/none")
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	t.Setenv("SYNCSAVE_BLOB_DIR", "")
	dir := t.TempDir()
	const secret = "not-a-key-but-a-secret-1234567890"
	garbage := filepath.Join(dir, "garbage")
	if err := os.WriteFile(garbage, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	public := filepath.Join(dir, "public.pem")
	if err := os.WriteFile(public, []byte("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, file, want string
	}{
		{"unset", "", "SYNCSAVE_LICENCE_KEY_FILE is required: the path of the licence signing key (Docker secret)"},
		{"missing file", filepath.Join(dir, "none"), "SYNCSAVE_LICENCE_KEY_FILE: cannot read"},
		{"not a key", garbage, "SYNCSAVE_LICENCE_KEY_FILE: "},
		{"another PEM", public, "SYNCSAVE_LICENCE_KEY_FILE: "},
	}
	for _, c := range cases {
		t.Setenv("SYNCSAVE_LICENCE_KEY_FILE", c.file)
		var stdout, stderr bytes.Buffer
		if code := run([]string{"serve"}, &stdout, &stderr); code != 1 {
			t.Errorf("%s: exit code %d, want 1", c.name, code)
		}
		out := stdout.String()
		if !strings.Contains(out, `"level":"ERROR"`) || !strings.Contains(out, c.want) {
			t.Errorf("%s: expected a JSON error with %q on stdout, got %q", c.name, c.want, out)
		}
		if strings.Contains(out, secret) || strings.Contains(out, "AAAA") {
			t.Errorf("%s: the log quotes the key file: %q", c.name, out)
		}
		if strings.Contains(out, "database") {
			t.Errorf("%s: serve reached the database: %q", c.name, out)
		}
	}

	// A valid key lets serve go on, to the database here.
	t.Setenv("SYNCSAVE_LICENCE_KEY_FILE", writeLicenceKey(t))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"serve"}, &stdout, &stderr); code != 1 {
		t.Errorf("valid key: exit code %d, want 1 (no database)", code)
	}
	if out := stdout.String(); strings.Contains(out, "SYNCSAVE_LICENCE_KEY_FILE") || !strings.Contains(out, "database unavailable") {
		t.Errorf("valid key: expected the database error only, got %q", out)
	}
}

// E07-REQ-40, E07-REQ-41: admin licence set changes the state and the
// hosted option of a Player by the Service clock and prints the licence; an
// unknown Player exits with 1.
func TestAdminLicenceSet(t *testing.T) {
	dbURL := pgtest.NewDatabase(t)
	t.Setenv("SYNCSAVE_DATABASE_URL", dbURL)
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	t.Setenv("SYNCSAVE_LICENCE_KEY_FILE", "")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "enroll", "--device-name", "PC"}, &stdout, &stderr); code != 0 {
		t.Fatalf("enroll: exit code %d; stderr %s", code, stderr.String())
	}
	player := field(t, stdout.String(), "player_id")

	set := func(args ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"admin", "licence", "set", "--player", player}, args...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	before := time.Now().Add(-time.Second)
	code, out, errOut := set("--state", "active")
	if code != 0 {
		t.Fatalf("--state active: exit code %d; stderr %s", code, errOut)
	}
	if field(t, out, "player_id") != player || field(t, out, "licence_state") != "active" || field(t, out, "hosting_until") != "none" {
		t.Errorf("--state active printed:\n%s", out)
	}
	changed, err := time.Parse(time.RFC3339, field(t, out, "licence_changed_at"))
	if err != nil || changed.Before(before.Truncate(time.Second)) || changed.After(time.Now().Add(time.Second)) {
		t.Errorf("licence_changed_at %v (%v), want the Service time of the change", changed, err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var state string
	var stamped *time.Time
	if err := pool.QueryRow(ctx, `SELECT licence_state, licence_changed_at FROM players WHERE id = $1`, player).Scan(&state, &stamped); err != nil {
		t.Fatal(err)
	}
	if state != "active" || stamped == nil {
		t.Errorf("recorded licence %q changed at %v, want active with its time of change", state, stamped)
	}

	code, out, errOut = set("--hosting-days", "365")
	if code != 0 {
		t.Fatalf("--hosting-days 365: exit code %d; stderr %s", code, errOut)
	}
	hosting, err := time.Parse(time.RFC3339, field(t, out, "hosting_until"))
	want := before.UTC().AddDate(0, 0, 365)
	if err != nil || hosting.Before(want.Truncate(time.Second)) || hosting.After(want.Add(time.Minute)) {
		t.Errorf("hosting_until %v (%v), want about %v", hosting, err, want)
	}
	if field(t, out, "licence_state") != "active" {
		t.Errorf("--hosting-days changed the state:\n%s", out)
	}

	code, out, errOut = set("--state", "refunded", "--hosting-days", "0")
	if code != 0 {
		t.Fatalf("--state refunded --hosting-days 0: exit code %d; stderr %s", code, errOut)
	}
	if field(t, out, "licence_state") != "refunded" || field(t, out, "hosting_until") != "none" {
		t.Errorf("--state refunded --hosting-days 0 printed:\n%s", out)
	}

	// Follow-up review of 7.2 (assumption): --state trial keeps the start of
	// a trial that ended; --restart-trial starts it again at the Service
	// time.
	if _, err := pool.Exec(ctx, `UPDATE players SET trial_started_at = now() - interval '20 days' WHERE id = $1`, player); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = set("--state", "trial")
	if code != 0 {
		t.Fatalf("--state trial: exit code %d; stderr %s", code, errOut)
	}
	kept, err := time.Parse(time.RFC3339, field(t, out, "trial_started_at"))
	if err != nil || field(t, out, "licence_state") != "trial" || kept.After(time.Now().Add(-19*24*time.Hour)) {
		t.Errorf("--state trial moved the start of the trial (%v):\n%s", err, out)
	}
	restartFrom := time.Now().Add(-time.Second)
	code, out, errOut = set("--state", "trial", "--restart-trial")
	if code != 0 {
		t.Fatalf("--state trial --restart-trial: exit code %d; stderr %s", code, errOut)
	}
	restarted, err := time.Parse(time.RFC3339, field(t, out, "trial_started_at"))
	if err != nil || field(t, out, "licence_state") != "trial" || restarted.Before(restartFrom.Truncate(time.Second)) || restarted.After(time.Now().Add(time.Second)) {
		t.Errorf("--restart-trial: trial_started_at %v (%v), want the Service time of the change:\n%s", restarted, err, out)
	}
	var recorded *time.Time
	if err := pool.QueryRow(ctx, `SELECT trial_started_at FROM players WHERE id = $1`, player).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded == nil || recorded.Before(restartFrom) {
		t.Errorf("recorded trial start %v, want the restart", recorded)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "licence", "set", "--player", "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", "--state", "active"}, &stdout, &stderr); code != 1 {
		t.Errorf("unknown player: exit code %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "does not exist") || stdout.Len() != 0 {
		t.Errorf("unknown player: stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}

// E07-REQ-41: admin licence set refuses with 2, before any database, an
// unknown state, an invalid UUID, no setting, negative days or an extra
// argument.
func TestAdminLicenceSetRefusals(t *testing.T) {
	// No database: a refusal must come before the configuration.
	t.Setenv("SYNCSAVE_DATABASE_URL", "")
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	const player = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	for _, args := range [][]string{
		{"set"},
		{"set", "--state", "active"},
		{"set", "--player", "not-a-uuid", "--state", "active"},
		{"set", "--player", player},
		{"set", "--player", player, "--state", "lifetime"},
		{"set", "--player", player, "--state", ""},
		{"set", "--player", player, "--hosting-days", "-1"},
		{"set", "--player", player, "--hosting-days", "many"},
		{"set", "--player", player, "--state", "active", "extra"},
		{"set", "--player", player, "--restart-trial"},
		{"set", "--player", player, "--state", "active", "--restart-trial"},
		{"set", "--player", player, "--hosting-days", "3", "--restart-trial"},
		{"set", "--nope"},
		{"keygen"},
		{"drop"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(append([]string{"admin", "licence"}, args...), &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit code %d, want 2; stderr %s", args, code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("%v: unexpected stdout %q", args, stdout.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "licence"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "admin licence set") {
		t.Errorf("admin licence: exit code %d, stdout %q", code, stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"admin", "help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "admin licence keygen") {
		t.Errorf("admin help lacks the licence commands: %q", stdout.String())
	}
}

// E07-REQ-43: admin licence keygen creates the signing key without any
// database, in a new file of mode 0600 that it never overwrites, and prints
// only its key id and public key.
func TestAdminLicenceKeygen(t *testing.T) {
	t.Setenv("SYNCSAVE_DATABASE_URL", "")
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	out := filepath.Join(t.TempDir(), "secrets", "licence-signing-key")

	var stdout, stderr bytes.Buffer
	if code := run([]string{"admin", "licence", "keygen", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d; stderr %s", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := licence.LoadPrivateKey(data)
	if err != nil {
		t.Fatalf("the file holds no licence signing key: %v", err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	printed := stdout.String()
	if got := field(t, printed, "key_id"); got != licence.KeyID(pub) {
		t.Errorf("key_id %s, want %s", got, licence.KeyID(pub))
	}
	if got := field(t, printed, "public_key"); got != base64.StdEncoding.EncodeToString(pub) {
		t.Errorf("public_key %s, want %s", got, base64.StdEncoding.EncodeToString(pub))
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.Contains(line, "-----") {
			continue
		}
		if strings.Contains(printed, line) || strings.Contains(stderr.String(), line) {
			t.Error("the private key was printed")
		}
	}
	if strings.Contains(printed+stderr.String(), "PRIVATE") {
		t.Errorf("the output names the PEM block: %q", printed)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("mode %v, want 0600", mode)
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"admin", "licence", "keygen", "--out", out}, &stdout, &stderr); code != 1 {
		t.Errorf("existing file: exit code %d, want 1", code)
	}
	if again, err := os.ReadFile(out); err != nil || !bytes.Equal(again, data) {
		t.Errorf("the existing key was changed (%v)", err)
	}
	if stdout.Len() != 0 || !strings.Contains(stderr.String(), "already exists") {
		t.Errorf("existing file: stdout %q, stderr %q", stdout.String(), stderr.String())
	}
	if code := run([]string{"admin", "licence", "keygen"}, &stdout, &stderr); code != 2 {
		t.Errorf("missing --out: exit code %d, want 2", code)
	}
}
