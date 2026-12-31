package e2e

// The host side of the trials of the Android application (story 10.3): a
// real Service and a simulated PC, driven over HTTP by the instrumented
// tests of apps/android/app. It runs only when SYNCSAVE_HARNESS is set, in
// .github/workflows/android.yml, and only listens on the loopback address.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/server/store"
)

// harnessLicenceKey signs the licences of the test Service. Its seed is
// public: only the e2e variant of the application trusts it.
func harnessLicenceKey() ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("syncsave android e2e licence key, not a secret"))
	return ed25519.NewKeyFromSeed(seed[:])
}

// The e2e variant of the application trusts the key of the harness.
func TestHarnessLicenceKeyIsTheOneOfTheApplication(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("../../apps/android/app/src/e2e/assets/licence-keys.json"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := licence.ParseKeys(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := licence.KeyID(harnessLicenceKey().Public().(ed25519.PublicKey))
	if !slices.Equal(keys.IDs(), []string{want}) {
		t.Errorf("keys of the application: %v, want %s", keys.IDs(), want)
	}
}

// harnessReleaseKey signs the versions of the test Service. Its seed is
// public: only the e2e variant of the application trusts it.
func harnessReleaseKey() ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("syncsave android e2e release key, not a secret"))
	return ed25519.NewKeyFromSeed(seed[:])
}

// The e2e variant of the application trusts the release key of the harness,
// which no other client knows.
func TestHarnessReleaseKeyIsTheOneOfTheApplication(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("../../apps/android/app/src/e2e/assets/release-keys.json"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := releasesign.ParseKeys(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := releasesign.KeyID(harnessReleaseKey().Public().(ed25519.PublicKey))
	if !slices.Equal(keys.IDs(), []string{want}) {
		t.Errorf("keys of the application: %v, want %s", keys.IDs(), want)
	}
	embedded, err := releasesign.EmbeddedKeys()
	if err != nil || slices.Contains(embedded.IDs(), want) {
		t.Errorf("the players trust the key of the harness: %v, %v", embedded.IDs(), err)
	}
}

// publish makes the Service serve a version of the Android application
// (story 10.7). wrong is "key" for a manifest signed by another key,
// "content" for a file that is not the one signed.
func publish(svc *service, apk, version, wrong string) error {
	data := []byte("an APK")
	if apk != "" {
		var err error
		if data, err = os.ReadFile(filepath.Join(os.Getenv("SYNCSAVE_HARNESS_APKS"), filepath.Base(apk))); err != nil {
			return err
		}
	}
	name := "SyncSave-" + version + "-android.apk"
	sum := sha256.Sum256(data)
	key := harnessReleaseKey()
	if wrong == "key" {
		key = harnessLicenceKey()
	}
	env, err := releasesign.Sign(releasesign.Manifest{Format: releasesign.ManifestFormat, Version: version, Files: []releasesign.File{
		{Kind: releasesign.KindAndroid, Target: releasesign.TargetAndroidARM64, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])},
	}}, key)
	if err != nil {
		return err
	}
	if wrong == "content" {
		data[len(data)/2] ^= 1
	}
	if err := os.WriteFile(filepath.Join(svc.releases, name), data, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(svc.releases, releasesign.ManifestFileName), env, 0o644)
}

// harness is the Service the application talks to, and its PC.
type harness struct {
	t *testing.T

	mu     sync.Mutex
	mode   string // up, down or hang
	free   chan struct{}
	svc    *service
	pc     *daemon.Ops
	player string
	game   *playedPC
	tokens []string // the device tokens and codes seen, never to be logged
}

// reset starts again from an empty Service, reachable, with the account of
// the PC.
func (h *harness) reset() error {
	svc := startAccountServiceWith(h.t, harnessLicenceKey())
	pc, _, _ := newDaemonClock(h.t, h.t.TempDir())
	acc, err := pc.CreateAccount(context.Background(), daemon.AccountRequest{ServerURL: svc.url, DeviceName: "PC"})
	if err != nil {
		return err
	}
	h.setMode("up")
	h.mu.Lock()
	defer h.mu.Unlock()
	h.svc, h.pc, h.player, h.game = svc, pc, acc.PlayerID, nil
	return nil
}

// playedPC is a Linux PC of the same account, with the folders of a case
// (story 10.2): it plays the save of that case.
type playedPC struct {
	ops        *daemon.Ops
	name, save string
}

// play gives the account a second PC that holds the case name, and sends its
// saves.
func (h *harness) play(ctx context.Context, svc *service, pc *daemon.Ops, name string) (*playedPC, error) {
	saves, getenv, err := androidpc.Install(name, h.t.TempDir())
	if err != nil {
		return nil, err
	}
	ops, err := daemon.New(daemon.Config{StateDir: h.t.TempDir(), GOOS: "linux", Getenv: getenv, Clock: &fakeClock{},
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil }})
	if err != nil {
		return nil, err
	}
	join, err := ops.StartJoin(ctx, daemon.AccountRequest{ServerURL: svc.url, DeviceName: "Game PC"})
	if err != nil {
		return nil, err
	}
	if _, err := pc.Pair(ctx, join.PairingCode); err != nil {
		return nil, err
	}
	if st, err := ops.JoinStatus(ctx); err != nil || st.State != daemon.JoinLinked {
		return nil, fmt.Errorf("the PC is not linked: %+v, %w", st, err)
	}
	p := &playedPC{ops: ops, name: name, save: filepath.Join(saves, filepath.FromSlash(androidpc.SavePath(name)))}
	return p, p.sync(ctx)
}

func (p *playedPC) sync(ctx context.Context) error {
	_, err := p.ops.Sync(ctx)
	return err
}

// archives lists the files of every archive the Service keeps, "<name>
// <size>" (INV-1).
func (h *harness) archives(ctx context.Context, svc *service, player string) (string, error) {
	rows, err := svc.pool.Query(ctx, `SELECT DISTINCT version_id FROM versions WHERE player_id::text = $1`, player)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		key, err := version.BlobKey(player, id)
		if err != nil {
			return "", err
		}
		r, err := os.Open(filepath.Join(svc.blobRoot, filepath.FromSlash(key)))
		if err != nil {
			return "", err
		}
		_, err = version.Walk(r, id, 1<<30, func(f version.File) (io.WriteCloser, error) {
			out = append(out, fmt.Sprintf("%s %d", f.Path, f.Size))
			return discard{}, nil
		})
		r.Close()
		if err != nil {
			return "", err
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n"), rows.Err()
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
func (discard) Close() error                { return nil }

func (h *harness) setMode(mode string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mode = mode
	if h.free != nil {
		close(h.free)
	}
	h.free = make(chan struct{})
}

// ServeHTTP is the Service as the application sees it.
func (h *harness) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	mode, free, svc := h.mode, h.free, h.svc
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && !slices.Contains(h.tokens, token) {
		h.tokens = append(h.tokens, token)
	}
	h.mu.Unlock()
	switch mode {
	case "down":
		panic(http.ErrAbortHandler)
	case "hang":
		select {
		case <-free:
		case <-r.Context().Done():
		}
		panic(http.ErrAbortHandler)
	}
	svc.h.ServeHTTP(w, r)
}

// control runs one order of a test and returns its answer.
func (h *harness) control(r *http.Request) (string, error) {
	ctx := context.Background()
	q := r.URL.Query()
	switch r.URL.Path {
	case "/reset":
		return "", h.reset()
	case "/mode":
		h.setMode(q.Get("m"))
		return "", nil
	case "/tokens":
		h.mu.Lock()
		defer h.mu.Unlock()
		return strings.Join(h.tokens, "\n"), nil
	}
	switch r.URL.Path {
	case "/tree": // The folder of a case of story 10.4, as an archive.
		c, ok := androidpc.Cases()[q.Get("case")]
		if !ok {
			return "", errors.New("no such case")
		}
		tree := c.Saves
		if q.Get("role") == "games" {
			tree = c.Games
		}
		raw, err := tree.Zip()
		return string(raw), err
	case "/pcsaves": // What the Daemon of a Linux PC finds in it.
		lines, err := androidpc.PCSaves(h.t, q.Get("case"), q.Get("profile"))
		return strings.Join(lines, "\n"), err
	case "/path":
		return androidpc.SavePath(q.Get("case")), nil
	case "/progress": // The content of the save of a case, told in words.
		return string(androidpc.Progress(q.Get("case"), q.Get("words"))), nil
	}
	h.mu.Lock()
	svc, pc, player, game := h.svc, h.pc, h.player, h.game
	h.mu.Unlock()
	if svc == nil {
		return "", errors.New("no reset yet")
	}
	switch r.URL.Path {
	case "/pair": // The player types the code on the PC.
		h.mu.Lock()
		h.tokens = append(h.tokens, q.Get("code"))
		h.mu.Unlock()
		res, err := pc.Pair(ctx, q.Get("code"))
		var oe *daemon.OpError
		if errors.As(err, &oe) {
			return oe.Code, nil
		}
		return res.DeviceType, err
	case "/publish":
		return "", publish(svc, q.Get("apk"), q.Get("version"), q.Get("wrong"))
	case "/play": // The PC plays the save of a case, and sends it.
		if game == nil || game.name != q.Get("case") {
			var err error
			if game, err = h.play(ctx, svc, pc, q.Get("case")); err != nil {
				return "", err
			}
			h.mu.Lock()
			h.game = game
			h.mu.Unlock()
		}
		if err := os.WriteFile(game.save, androidpc.Progress(game.name, q.Get("words")), 0o644); err != nil {
			return "", err
		}
		return "", game.sync(ctx)
	case "/played": // What its save holds, after a synchronisation.
		if err := game.sync(ctx); err != nil {
			return "", err
		}
		raw, err := os.ReadFile(game.save)
		return androidpc.ReadProgress(raw), err
	case "/keep": // The player keeps the save of the PC, in the open Conflict.
		if err := game.sync(ctx); err != nil {
			return "", err
		}
		st, err := game.ops.Conflicts(ctx)
		if err != nil || len(st.Conflicts) != 1 {
			return "", fmt.Errorf("%d conflicts, %w", len(st.Conflicts), err)
		}
		// The one its folder holds: the PC may have sent the other one too,
		// before it played on.
		for _, v := range st.Conflicts[0].Versions {
			if v.Adapter != "" {
				_, err := game.ops.Resolve(ctx, v.VersionID)
				return "", err
			}
		}
		return "", errors.New("the conflict holds no version of the PC")
	case "/archives":
		return h.archives(ctx, svc, player)
	case "/expire":
		_, err := svc.pool.Exec(ctx, `UPDATE pairing_codes SET expires_at = now() - interval '1 minute'`)
		return "", err
	case "/devices": // name|type|same player as the PC|removed
		rows, err := svc.pool.Query(ctx, `SELECT name || '|' || type || '|' || (player_id::text = $1)::text || '|' || (removed_at IS NOT NULL)::text
			FROM devices WHERE type <> 'pc' ORDER BY created_at`, player)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return "", err
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n"), rows.Err()
	case "/licence":
		state := q.Get("state")
		rows, err := svc.pool.Query(ctx, `SELECT id::text FROM players`)
		if err != nil {
			return "", err
		}
		var players []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				rows.Close()
				return "", err
			}
			players = append(players, s)
		}
		rows.Close()
		for _, p := range players {
			if _, err := svc.st.SetLicence(ctx, p, store.LicenceChange{State: &state}); err != nil {
				return "", err
			}
		}
		return "", rows.Err()
	case "/remove": // The player removes the console from the PC.
		devices, err := pc.Devices(ctx)
		if err != nil {
			return "", err
		}
		for _, d := range devices.Devices {
			if !d.Current {
				if _, err := pc.RemoveDevice(ctx, d.DeviceID); err != nil {
					return "", err
				}
			}
		}
		return "", nil
	}
	return "", fmt.Errorf("unknown order %s", r.URL.Path)
}

// TestHarness serves the Service on 127.0.0.1:8080 and its orders on
// 127.0.0.1:8090 until the order /quit.
func TestHarness(t *testing.T) {
	if os.Getenv("SYNCSAVE_HARNESS") == "" {
		t.Skip("only for the trials of the Android application")
	}
	h := &harness{t: t}
	if err := h.reset(); err != nil {
		t.Fatal(err)
	}
	quit := make(chan struct{})
	front := &http.Server{Addr: "127.0.0.1:8080", Handler: h}
	orders := &http.Server{Addr: "127.0.0.1:8090", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/quit" {
			close(quit)
			return
		}
		out, err := h.control(r)
		if err != nil {
			t.Logf("%s: %v", r.URL.Path, err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, out)
	})}
	failed := make(chan error, 2)
	go func() { failed <- front.ListenAndServe() }()
	go func() { failed <- orders.ListenAndServe() }()
	select {
	case <-quit:
	case err := <-failed:
		t.Error(err)
	}
	h.setMode("up")
	_ = front.Close()
	_ = orders.Close()
}
