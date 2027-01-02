//go:build updatetest

package updatetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/pgtest"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// input returns a variable the CI sets; the test never skips.
func input(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("%s is not set: see the jobs update-windows and update-linux of ci.yml", name)
	}
	return v
}

// Inputs shared by the installs: the version installed first, the version
// published next, its signed release folder, and the installed file N.
func versions(t *testing.T) (current, next string) {
	return input(t, "UPDATE_CURRENT_VERSION"), input(t, "UPDATE_NEXT_VERSION")
}

func waitFor(t *testing.T, what string, timeout time.Duration, check func() error) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var err error
	for {
		if err = check(); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s: %v", timeout, what, err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func digest(t *testing.T, name string) string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func copyFile(t *testing.T, dst, src string, mode os.FileMode) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// Service is a real syncsave-server over HTTP on a loopback address, with
// its own database and its own folder of releases, empty at first.
type Service struct {
	URL      string
	releases string
	bin      string
	env      []string
}

func startService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	s := &Service{URL: "http://" + addr, releases: filepath.Join(dir, "releases"), bin: input(t, "UPDATE_SERVER_BIN")}
	blobs, key := filepath.Join(dir, "blobs"), filepath.Join(dir, "licence.pem")
	for _, d := range []string{s.releases, blobs} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.env = append(os.Environ(),
		"SYNCSAVE_DATABASE_URL="+pgtest.NewDatabase(t),
		"SYNCSAVE_HTTP_ADDR="+addr,
		"SYNCSAVE_BLOB_DIR="+blobs,
		"SYNCSAVE_LICENCE_KEY_FILE="+key,
		"SYNCSAVE_RELEASES_DIR="+s.releases,
	)
	s.admin(t, "licence", "keygen", "--out", key)
	log, err := os.Create(filepath.Join(dir, "service.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(s.bin, "serve")
	cmd.Env, cmd.Stdout, cmd.Stderr = s.env, log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		log.Close()
	})
	waitFor(t, "the Service", 60*time.Second, func() error {
		res, err := http.Get(s.URL + "/healthz")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("healthz answers %d", res.StatusCode)
		}
		return nil
	})
	return s
}

func (s *Service) admin(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command(s.bin, append([]string{"admin"}, args...)...)
	cmd.Env = s.env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("syncsave-server admin %s: %v: %s", args[0], err, stderr.String())
	}
	return string(out)
}

// forge returns the envelope with one byte of its manifest changed: the
// last digit of the version, so that everything but the signature is valid.
func forge(t *testing.T, env []byte, version string) []byte {
	t.Helper()
	var e map[string]string
	if err := json.Unmarshal(env, &e); err != nil {
		t.Fatal(err)
	}
	m, err := base64.StdEncoding.DecodeString(e["manifest"])
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(m, []byte(`"version":"`+version+`"`))
	if at < 0 {
		t.Fatalf("the manifest does not name version %s", version)
	}
	last := at + len(`"version":"`+version) - 1
	if m[last] == '9' {
		m[last] = '8'
	} else {
		m[last]++
	}
	e["manifest"] = base64.StdEncoding.EncodeToString(m)
	out, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// publish puts the signed release in the folder of the Service. change
// alters the envelope and the files before the manifest is in place.
func (s *Service) publish(t *testing.T, change func(env []byte) []byte) {
	t.Helper()
	src := input(t, "UPDATE_RELEASE_DIR")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != releasesign.ManifestFileName {
			copyFile(t, filepath.Join(s.releases, e.Name()), filepath.Join(src, e.Name()), 0o644)
		}
	}
	env, err := os.ReadFile(filepath.Join(src, releasesign.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		env = change(env)
	}
	if err := os.WriteFile(filepath.Join(s.releases, releasesign.ManifestFileName), env, 0o644); err != nil {
		t.Fatal(err)
	}
}

// publishedFile returns the path of the file of a kind in the signed release.
func publishedFile(t *testing.T, kind string) string {
	t.Helper()
	src := input(t, "UPDATE_RELEASE_DIR")
	env, err := os.ReadFile(filepath.Join(src, releasesign.ManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	m, err := releasesign.PeekManifest(env)
	if err != nil {
		t.Fatal(err)
	}
	target := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "darwin" {
		target = releasesign.TargetDarwinUniversal
	}
	f, ok := m.Lookup(kind, target)
	if !ok {
		t.Fatalf("the release has no %s for this system", kind)
	}
	return filepath.Join(src, f.Name)
}

// Device is an enrolled device with one save of Eden.
type Device struct {
	service  *Service
	stateDir string
	saves    string
	saveFile string
	edits    int
}

const (
	profileID = "0123456789ABCDEF0123456789ABCDEF"
	titleID   = "0100000000010000"
)

// newDevice enrols a device through the commands of the Daemon cli (version
// N), as syncsave enroll does, before any Daemon runs on stateDir.
func newDevice(t *testing.T, s *Service, cli, stateDir string) *Device {
	t.Helper()
	if _, err := os.Stat(filepath.Join(stateDir, "state.json")); err == nil {
		t.Fatalf("a state exists already: this test is for throwaway machines only")
	}
	d := &Device{service: s, stateDir: stateDir, saves: filepath.Join(t.TempDir(), "eden")}
	d.saveFile = filepath.Join(d.saves, "nand", "user", "save", "0000000000000000", profileID, titleID, "main.sav")
	if err := os.MkdirAll(filepath.Dir(d.saveFile), 0o755); err != nil {
		t.Fatal(err)
	}
	d.play(t)
	out := s.admin(t, "enroll", "--device-name", "update test")
	token := regexp.MustCompile(`(?m)^device_token: (\S+)\r?$`).FindStringSubmatch(out)
	if token == nil {
		t.Fatal("admin enroll printed no device token")
	}
	run := func(stdin string, args ...string) {
		t.Helper()
		cmd := exec.Command(cli, append(args[:1:1], append([]string{"--state-dir", stateDir}, args[1:]...)...)...)
		cmd.Stdin = strings.NewReader(stdin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("syncsave %s: %v: %s", args[0], err, out)
		}
	}
	run("", "link", "eden", d.saves)
	run(token[1]+"\n", "enroll", "--server", s.URL, "--token-file", "-")
	return d
}

// play writes the save as a game would.
func (d *Device) play(t *testing.T) {
	t.Helper()
	d.edits++
	if err := os.WriteFile(d.saveFile, []byte(fmt.Sprintf("synthetic save %d\n", d.edits)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// call sends one request to the local API of the running Daemon, with the
// address and the token it wrote, as the application does.
func (d *Device) call(method, route string) (map[string]any, error) {
	read := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(d.stateDir, name))
		return strings.TrimSpace(string(b)), err
	}
	addr, err := read("localapi.addr")
	if err != nil {
		return nil, err
	}
	token, err := read("localapi.token")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://"+addr+route, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s %s answers %d: %s", method, route, res.StatusCode, raw)
	}
	var out map[string]any
	return out, json.Unmarshal(raw, &out)
}

// waitDaemon waits until the Daemon that serves stateDir says it is version.
func (d *Device) waitDaemon(t *testing.T, version string, timeout time.Duration) {
	t.Helper()
	waitFor(t, "a Daemon "+version, timeout, func() error {
		res, err := d.call(http.MethodPost, "/v1/update/check")
		if err != nil {
			return err
		}
		if res["current_version"] != version {
			return fmt.Errorf("the Daemon says %v", res)
		}
		return nil
	})
}

// becomes waits until the Daemon is version, without a call that would look
// for an update in its place.
func (d *Device) becomes(t *testing.T, version string, timeout time.Duration) {
	t.Helper()
	waitFor(t, "a Daemon "+version+" by itself", timeout, func() error {
		res, err := d.call(http.MethodGet, "/v1/status")
		if err != nil {
			return err
		}
		if res["daemon_version"] != version {
			return fmt.Errorf("the Daemon says %v, update %v", res["daemon_version"], res["update"])
		}
		return nil
	})
}

// update asks the Daemon for route (check or apply) and wants state and
// code ("" for none) in its answer.
func (d *Device) update(t *testing.T, route, state, code string) {
	t.Helper()
	res, err := d.call(http.MethodPost, "/v1/update/"+route)
	if err != nil {
		t.Fatalf("update %s: %v", route, err)
	}
	t.Logf("update %s: %v", route, res)
	got, _ := res["code"].(string)
	if res["state"] != state || got != code {
		t.Fatalf("update %s: %v, want state %s and code %q", route, res, state, code)
	}
}

// sync synchronises and wants the Service to hold the save as it is.
func (d *Device) sync(t *testing.T) {
	t.Helper()
	res, err := d.call(http.MethodPost, "/v1/sync")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	items, _ := res["items"].([]any)
	if len(items) == 1 {
		item, _ := items[0].(map[string]any)
		if item["state"] == "up_to_date" && item["version_id"] != nil && item["head"] == item["version_id"] {
			return
		}
	}
	t.Fatalf("the save is not on the Service: %v", res)
}

// durable is what an update must leave as it is: the account, the links,
// the base of every save, the queue, and every byte of the save folder. The
// rest of the state folder is the live state of a running Daemon (time of
// the Service, last check of the catalogue, address of the local API).
type durable struct {
	state map[string]any
	saves map[string]string
}

func (d *Device) durable(t *testing.T) durable {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(d.stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	out := durable{state: map[string]any{}, saves: map[string]string{}}
	keys := []string{"server_url", "device_id", "player_id", "profiles", "manual_roots", "bindings", "queue"}
	if runtime.GOOS != "windows" {
		// Sealed again by Windows at each write; the sync that follows the
		// update proves it still opens.
		keys = append(keys, "device_token")
	}
	for _, k := range keys {
		out.state[k] = st[k]
	}
	if out.state["device_id"] == nil || out.state["bindings"] == nil {
		t.Fatal("the state holds no device or no save")
	}
	err = filepath.WalkDir(d.saves, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		out.saves[p] = digest(t, p) + " " + fi.ModTime().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (d *Device) unchanged(t *testing.T, before durable, when string) {
	t.Helper()
	after := d.durable(t)
	for k, v := range before.state {
		if !reflect.DeepEqual(v, after.state[k]) {
			t.Errorf("%s: %s changed in state.json", when, k)
		}
	}
	if !reflect.DeepEqual(before.saves, after.saves) {
		t.Errorf("%s: the save folder changed", when)
	}
	if t.Failed() {
		t.FailNow()
	}
}

// refusesForgeries publishes N+1 with one byte of its manifest changed,
// then with a changed binary: the running Daemon refuses both with their
// codes, and the installed files stay as they were, byte for byte
// (E04-REQ-135). It ends with the genuine release published.
func (d *Device) refusesForgeries(t *testing.T, kind, current, next string, installed ...string) {
	t.Helper()
	before := map[string]string{}
	for _, f := range installed {
		before[f] = digest(t, f)
	}
	inPlace := func(when string) {
		t.Helper()
		for _, f := range installed {
			if digest(t, f) != before[f] {
				t.Fatalf("%s: %s changed", when, filepath.Base(f))
			}
		}
		d.waitDaemon(t, current, 10*time.Second)
	}
	d.service.publish(t, func(env []byte) []byte { return forge(t, env, next) })
	d.update(t, "check", "refused", releasesign.CodeInvalidSignature)
	d.update(t, "apply", "refused", releasesign.CodeInvalidSignature)
	inPlace("forged manifest")

	d.service.publish(t, nil)
	served := filepath.Join(d.service.releases, filepath.Base(publishedFile(t, kind)))
	f, err := os.OpenFile(served, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := f.ReadAt(b, 4096); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 1
	if _, err := f.WriteAt(b, 4096); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	d.update(t, "check", "available", "")
	d.update(t, "apply", "refused", releasesign.CodeDigestMismatch)
	inPlace("changed binary")

	d.service.publish(t, nil)
	d.update(t, "check", "available", "")
}

// worksAfter proves that the updated Daemon still synchronises.
func (d *Device) worksAfter(t *testing.T) {
	t.Helper()
	d.update(t, "check", "up_to_date", "")
	d.play(t)
	d.sync(t)
}
