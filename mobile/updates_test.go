package mobile

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/releasesign"
)

const apkName = "SyncSave-0.3.0-android.apk"

// fakeUpdater stands for the installer of Android.
type fakeUpdater struct {
	answer  string
	files   [][]byte
	version string
	during  func()
}

func (u *fakeUpdater) Install(path, version string) string {
	data, _ := os.ReadFile(path)
	u.files, u.version = append(u.files, data), version
	if u.during != nil {
		u.during()
	}
	return u.answer
}

type updateFixture struct {
	t    *testing.T
	svc  *servicetest.Service
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
	conf AppConfig
	app  *App
}

// newUpdateFixture is an application 0.2.0 linked to its account, which
// trusts a distribution key made in memory.
func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := json.Marshal(map[string]any{"format": releasesign.KeysFormat, "keys": []map[string]string{
		{"key_id": releasesign.KeyID(pub), "public_key": base64.StdEncoding.EncodeToString(pub)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	svc := servicetest.New(t)
	f := &updateFixture{t: t, svc: svc, pub: pub, priv: priv, conf: AppConfig{
		StateDir: filepath.Join(t.TempDir(), "state"), ServiceURL: svc.URL, DeviceName: "Handheld", BootID: "1",
		Updates: true, Version: "0.2.0", ReleaseKeys: string(keys),
	}}
	f.open()
	if acc := f.app.Create(); !acc.Linked {
		t.Fatalf("create: %+v", acc)
	}
	return f
}

func (f *updateFixture) open() {
	f.t.Helper()
	conf := f.conf
	a, err := NewApp(&conf)
	if err != nil {
		f.t.Fatal(err)
	}
	f.app = a
}

func file(kind, target, name string, data []byte) releasesign.File {
	sum := sha256.Sum256(data)
	return releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
}

// publish signs a version with priv and serves served as its APK.
func (f *updateFixture) publish(version string, priv ed25519.PrivateKey, apk, served []byte) {
	f.t.Helper()
	other := []byte("a daemon")
	env, err := releasesign.Sign(releasesign.Manifest{Format: releasesign.ManifestFormat, Version: version, Files: []releasesign.File{
		file(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "syncsave", other),
		file(releasesign.KindAndroid, releasesign.TargetAndroidARM64, apkName, apk),
	}}, priv)
	if err != nil {
		f.t.Fatal(err)
	}
	f.svc.SetRelease(env, map[string][]byte{"syncsave": other, apkName: served})
}

func (f *updateFixture) downloads() int {
	return f.svc.Calls(http.MethodGet, "/v1/releases/files/"+apkName)
}

func (f *updateFixture) left() int {
	entries, _ := os.ReadDir(filepath.Join(f.conf.StateDir, daemon.UpdatesDir))
	return len(entries)
}

// E10-REQ-67: the newer version is found, downloaded, verified, then given
// to Android; the account stays, and the APK does not.
func TestUpdateOfTheApplication(t *testing.T) {
	f := newUpdateFixture(t)
	if up := f.app.CheckUpdate(); *up != (Update{}) {
		t.Errorf("nothing is published: %+v", up)
	}
	apk := bytes.Repeat([]byte("apk"), 5000)
	f.publish("0.3.0", f.priv, apk, apk)
	if up := f.app.CheckUpdate(); *up != (Update{Version: "0.3.0"}) {
		t.Fatalf("check: %+v", up)
	}
	if f.downloads() != 0 || f.app.UpdatePercent() != -1 {
		t.Error("a check downloads")
	}
	u := &fakeUpdater{}
	if up := f.app.ApplyUpdate(u); *up != (Update{}) {
		t.Fatalf("apply: %+v", up)
	}
	if len(u.files) != 1 || !bytes.Equal(u.files[0], apk) || u.version != "0.3.0" {
		t.Fatalf("Android got %d files, version %s", len(u.files), u.version)
	}

	// The new version starts on the state of the old one.
	f.conf.Version = "0.3.0"
	f.open()
	if f.left() != 0 {
		t.Error("the APK stays after the update")
	}
	if acc := f.app.Account(); !acc.Linked {
		t.Errorf("the account is lost: %+v", acc)
	}
	if up := f.app.CheckUpdate(); *up != (Update{}) {
		t.Errorf("the same version again: %+v", up)
	}
}

// E10-REQ-68, INV-16: nothing false nor older reaches Android.
func TestUpdateRefusedBeforeAndroid(t *testing.T) {
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	apk := bytes.Repeat([]byte("apk"), 100)
	changed := bytes.Clone(apk)
	changed[7] ^= 1
	for _, c := range []struct {
		name, version string
		other         bool
		served        []byte
		downloads     int
		problem       string
	}{
		{"another key", "0.3.0", true, apk, 0, ProblemUpdate},
		{"another content", "0.3.0", false, changed, 1, ProblemUpdate},
		{"too short", "0.3.0", false, apk[:50], 1, ProblemUpdate},
		{"too long", "0.3.0", false, append(bytes.Clone(apk), 'x'), 1, ProblemUpdate},
		{"older", "0.1.0", false, apk, 0, ""},
		{"the same", "0.2.0", false, apk, 0, ""},
	} {
		f := newUpdateFixture(t)
		key := f.priv
		if c.other {
			key = other
		}
		f.publish(c.version, key, apk, c.served)
		u := &fakeUpdater{}
		if up := f.app.ApplyUpdate(u); up.Problem != c.problem || up.Version != "" {
			t.Errorf("%s: %+v, want %q", c.name, up, c.problem)
		}
		if len(u.files) != 0 || f.downloads() != c.downloads || f.left() != 0 {
			t.Errorf("%s: %d files given to Android, %d downloads, %d files left", c.name, len(u.files), f.downloads(), f.left())
		}
	}
}

// E10-REQ-71: while Android works, no save is written nor sent: the
// synchronisation waits for its answer.
func TestUpdateHoldsTheOtherOperations(t *testing.T) {
	f := newUpdateFixture(t)
	apk := []byte("apk")
	f.publish("0.3.0", f.priv, apk, apk)
	synced := make(chan struct{})
	u := &fakeUpdater{answer: UpdateLater, during: func() {
		started := make(chan struct{})
		go func() {
			close(started)
			_, _ = f.app.ops.Sync(t.Context())
			close(synced)
		}()
		<-started
		select {
		case <-synced:
			t.Error("a synchronisation ran during the installation")
		case <-time.After(200 * time.Millisecond):
		}
	}}
	if up := f.app.ApplyUpdate(u); *up != (Update{Later: true}) {
		t.Errorf("put off: %+v", up)
	}
	<-synced
	if f.left() != 0 {
		t.Error("the APK stays")
	}
	// What Android says is what the player reads.
	u = &fakeUpdater{answer: ProblemUpdateKey}
	if up := f.app.ApplyUpdate(u); *up != (Update{Problem: ProblemUpdateKey}) {
		t.Errorf("refused by Android: %+v", up)
	}
	f.svc.Down()
	if up := f.app.CheckUpdate(); up.Problem != ProblemOffline {
		t.Errorf("offline: %+v", up)
	}
}

// The trial build never asks for an update (E10-REQ-06): its key is public.
func TestTrialBuildNeverUpdates(t *testing.T) {
	f := newUpdateFixture(t)
	f.publish("9.0.0", f.priv, []byte("apk"), []byte("apk"))
	f.conf.Updates = false
	f.open()
	u := &fakeUpdater{}
	if up := f.app.CheckUpdate(); *up != (Update{}) {
		t.Errorf("check: %+v", up)
	}
	if up := f.app.ApplyUpdate(u); *up != (Update{}) || len(u.files) != 0 {
		t.Errorf("apply: %+v", up)
	}
	if n := f.svc.Calls(http.MethodGet, "/v1/releases/manifest"); n != 0 {
		t.Errorf("%d requests", n)
	}
}

// The published application trusts the keys of the distribution.
func TestUpdateKeysAreTheEmbeddedOnes(t *testing.T) {
	keys, err := updateKeys(&AppConfig{Updates: true})
	if err != nil {
		t.Fatal(err)
	}
	if want, err := releasesign.EmbeddedKeys(); err != nil || !slices.Equal(keys.IDs(), want.IDs()) {
		t.Errorf("keys %v, want %v, %v", keys.IDs(), want.IDs(), err)
	}
	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{ProblemUpdate, ProblemUpdateSpace, ProblemUpdateKey} {
		if cat.T("fr", key) == key {
			t.Errorf("no message %s", key)
		}
	}
}
