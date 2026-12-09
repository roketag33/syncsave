package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// updateExec answers update check and update apply with canned results.
type updateExec struct {
	daemon.Executor

	mu    sync.Mutex
	calls []string
	res   daemon.UpdateResult
	err   error
}

func (f *updateExec) UpdateCheck(context.Context) (daemon.UpdateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "check")
	return f.res, f.err
}

func (f *updateExec) UpdateApply(context.Context) (daemon.UpdateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "apply")
	return f.res, f.err
}

// withKeys replaces the keys embedded in the binary for one test.
func withKeys(t *testing.T, dist func() (*releasesign.KeySet, error), cat func() (*catalogsign.KeySet, error)) {
	t.Helper()
	oldDist, oldCat, oldLic := distributionKeys, catalogueKeys, licenceKeys
	distributionKeys, catalogueKeys = dist, cat
	// The licence keys stay empty here: TestUpdateKeysPrintsLicenceKeyIDs
	// sets them (story 7.2).
	licenceKeys = func() (*licence.KeySet, error) { return licence.NewKeySet(), nil }
	t.Cleanup(func() { distributionKeys, catalogueKeys, licenceKeys = oldDist, oldCat, oldLic })
}

func publicKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

// E04-REQ-35: syncsave update keys prints the key ids embedded in the
// binary, one line per use, without a state folder nor a Daemon.
func TestUpdateKeysPrintsEmbeddedKeyIDs(t *testing.T) {
	dv := newDevice(t)
	a, b, c := publicKey(t), publicKey(t), publicKey(t)
	withKeys(t,
		func() (*releasesign.KeySet, error) { return releasesign.NewKeySet(a, b), nil },
		func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(c), nil })
	r := dv.run("", "update", "keys")
	ids := releasesign.NewKeySet(a, b).IDs()
	want := "distribution: " + ids[0] + " " + ids[1] + "\ncatalogue: " + catalogsign.KeyID(c) + "\nlicence: none\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("update keys (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, want)
	}
	if _, err := os.Stat(dv.stateDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("update keys touched the state folder: %v", err)
	}

	withKeys(t,
		func() (*releasesign.KeySet, error) { return releasesign.NewKeySet(), nil },
		func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(), nil })
	if r := dv.run("", "update", "keys"); r.code != 0 || r.stdout != "distribution: none\ncatalogue: none\nlicence: none\n" {
		t.Errorf("update keys without keys (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}

	withKeys(t,
		func() (*releasesign.KeySet, error) { return nil, errors.New("distribution keys: format") },
		func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(), nil })
	if r := dv.run("", "update", "keys"); r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "distribution keys") {
		t.Errorf("update keys with unreadable keys (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// Story 7.2: the licence line names the licence keys embedded in the
// binary; an unreadable set fails the command.
func TestUpdateKeysPrintsLicenceKeyIDs(t *testing.T) {
	dv := newDevice(t)
	withKeys(t,
		func() (*releasesign.KeySet, error) { return releasesign.NewKeySet(), nil },
		func() (*catalogsign.KeySet, error) { return catalogsign.NewKeySet(), nil })
	l := publicKey(t)
	licenceKeys = func() (*licence.KeySet, error) { return licence.NewKeySet(l), nil }
	want := "distribution: none\ncatalogue: none\nlicence: " + licence.KeyID(l) + "\n"
	if r := dv.run("", "update", "keys"); r.code != 0 || r.stdout != want {
		t.Errorf("update keys (code %d):\n%s%s\nwant:\n%s", r.code, r.stdout, r.stderr, want)
	}
	licenceKeys = func() (*licence.KeySet, error) { return nil, errors.New("licence keys: format") }
	if r := dv.run("", "update", "keys"); r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "licence keys") {
		t.Errorf("update keys with unreadable licence keys (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// The keys of the repository: the lines the job of the CI compares.
func TestUpdateKeysOfTheRepository(t *testing.T) {
	r := newDevice(t).run("", "update", "keys")
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if r.code != 0 || len(lines) != 3 || !strings.HasPrefix(lines[0], "distribution: ") ||
		!strings.HasPrefix(lines[1], "catalogue: ") || !strings.HasPrefix(lines[2], "licence: ") {
		t.Errorf("update keys (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
	dist, err := releasesign.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if want := "distribution: " + keyIDs(dist.IDs()); lines[0] != want {
		t.Errorf("first line %q, want %q", lines[0], want)
	}
	lic, err := licence.EmbeddedKeys()
	if err != nil {
		t.Fatal(err)
	}
	if want := "licence: " + keyIDs(lic.IDs()); lines[2] != want {
		t.Errorf("third line %q, want %q", lines[2], want)
	}
}

// E04-REQ-31 to E04-REQ-34: update check and update apply print the state,
// the versions and the code, and exit with 1 when the update is refused or
// disabled.
func TestUpdateCheckAndApply(t *testing.T) {
	dv := newDevice(t)
	base := daemon.UpdateResult{CurrentVersion: "0.2.0", Kind: "daemon", Target: "linux-amd64"}
	with := func(edit func(r *daemon.UpdateResult)) daemon.UpdateResult {
		r := base
		edit(&r)
		return r
	}
	cases := []struct {
		args []string
		res  daemon.UpdateResult
		code int
		want []string
	}{
		{[]string{"check"}, with(func(r *daemon.UpdateResult) { r.State = daemon.UpdateUpToDate }), 0,
			[]string{"SyncSave 0.2.0 is up to date (daemon, linux-amd64)."}},
		{[]string{"check"}, with(func(r *daemon.UpdateResult) { r.State, r.AvailableVersion = daemon.UpdateAvailable, "0.3.0" }), 0,
			[]string{"SyncSave 0.3.0 is available (daemon, linux-amd64); this one is 0.2.0.", "syncsave update apply"}},
		{[]string{"apply"}, with(func(r *daemon.UpdateResult) {
			r.State, r.AvailableVersion, r.RestartRequired = daemon.UpdateInstalled, "0.3.0", true
		}), 0, []string{"SyncSave 0.3.0 is installed (daemon, linux-amd64); it runs once the daemon restarts."}},
		{[]string{"apply"}, with(func(r *daemon.UpdateResult) {
			r.State, r.AvailableVersion, r.Code = daemon.UpdateRefused, "0.1.0", daemon.CodeUpdateDowngrade
		}), 1, []string{"Update refused (update_downgrade): SyncSave 0.2.0 stays in place; the Service offers 0.1.0."}},
		{[]string{"check"}, with(func(r *daemon.UpdateResult) {
			r.State, r.Code = daemon.UpdateRefused, releasesign.CodeInvalidSignature
		}), 1, []string{"Update refused (update_invalid_signature): SyncSave 0.2.0 stays in place."}},
		{[]string{"check"}, with(func(r *daemon.UpdateResult) {
			r.State, r.Code = daemon.UpdateDisabled, releasesign.CodeNoTrustedKey
		}), 1, []string{"Remote updates are disabled (update_no_trusted_key)"}},
		{[]string{"check"}, with(func(r *daemon.UpdateResult) {
			r.State, r.Code = daemon.UpdateDisabled, daemon.CodeNotEnrolled
		}), 1, []string{"(not_enrolled)", "syncsave account"}},
		{[]string{"check"}, with(func(r *daemon.UpdateResult) {
			r.State, r.Code, r.Target = daemon.UpdateRefused, daemon.CodeUpdateNoFile, ""
		}), 1, []string{"Update refused (update_no_file)"}},
	}
	for _, c := range cases {
		f := &updateExec{res: c.res}
		r := dv.runWith(f, append([]string{"update"}, c.args...)...)
		if r.code != c.code {
			t.Errorf("update %v: code %d, want %d\n%s%s", c.args, r.code, c.code, r.stdout, r.stderr)
		}
		for _, w := range c.want {
			if !strings.Contains(r.stdout, w) {
				t.Errorf("update %v: output lacks %q:\n%s", c.args, w, r.stdout)
			}
		}
		if !slices.Equal(f.calls, c.args) {
			t.Errorf("update %v: operations called %q", c.args, f.calls)
		}
	}

	f := &updateExec{err: errors.New("state folder unreadable")}
	if r := dv.runWith(f, "update", "apply"); r.code != 1 || !strings.Contains(r.stderr, "syncsave update apply: state folder unreadable") {
		t.Errorf("update apply with a local failure (code %d):\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func TestUpdateUsage(t *testing.T) {
	dv := newDevice(t)
	f := &updateExec{}
	for _, args := range [][]string{
		{"update"}, {"update", "install"}, {"update", "--state-dir", "x"}, {"update", "check", "extra"}, {"update", "keys", "--force"},
	} {
		if r := dv.runWith(f, args...); r.code != 2 {
			t.Errorf("%v: code %d, want 2\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("operations called: %q", f.calls)
	}
}

// INV-9: syncsave status lists the last refused update with its code.
func TestStatusShowsUpdateFailure(t *testing.T) {
	var out bytes.Buffer
	printStatus(&out, daemon.StatusResult{UpdateFailure: &daemon.UpdateFailure{Code: releasesign.CodeDigestMismatch, Version: "0.3.0"}})
	if !strings.HasSuffix(out.String(), "\nLast update refused (update_digest_mismatch): the version in place is kept.\n") {
		t.Errorf("status:\n%s", out.String())
	}
	out.Reset()
	printStatus(&out, daemon.StatusResult{})
	if strings.Contains(out.String(), "update") {
		t.Errorf("status without a failure:\n%s", out.String())
	}
}
