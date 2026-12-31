package mobile

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
)

func newApp(t *testing.T, url string) (*App, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	a, err := NewApp(&AppConfig{StateDir: dir, ServiceURL: url, DeviceName: "Handheld 5", BootID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	return a, dir
}

// E10-REQ-07, E10-REQ-10, E10-REQ-15, E10-REQ-18: an account without any
// question, by a Device of type android, then its removal.
func TestAppCreatesAndUnpairs(t *testing.T) {
	svc := servicetest.New(t)
	a, dir := newApp(t, svc.URL)
	if err := a.FirstLaunch(); err != nil {
		t.Fatal(err)
	}
	if st, err := state.Load(dir); err != nil || st.FirstLaunch == nil || st.FirstLaunch.BootID != "7" {
		t.Errorf("first launch not measured: %+v, %v", st, err)
	}
	if acc := a.Account(); acc.Linked || acc.Problem != "" {
		t.Fatalf("new device: %+v", acc)
	}
	if acc := a.Create(); !acc.Linked || acc.Problem != "" || acc.DeviceName != "Handheld 5" {
		t.Fatalf("create: %+v", acc)
	}
	devices := svc.Devices()
	if last := devices[len(devices)-1]; last.Type != protocol.DeviceTypeAndroid || last.Name != "Handheld 5" {
		t.Errorf("device at the Service: %+v", last)
	}
	if acc := a.Rename("Travel"); acc.Problem != "" || acc.DeviceName != "Travel" {
		t.Errorf("rename: %+v", acc)
	}
	if acc := a.Rename(" "); acc.Problem != ProblemName {
		t.Errorf("blank name: %+v", acc)
	}

	svc.Down()
	if acc := a.Unpair(); acc.Problem != ProblemOffline || !acc.Linked {
		t.Errorf("unpair out of reach: %+v", acc)
	}
	svc.Up()
	if acc := a.Unpair(); acc.Problem != "" || acc.Linked {
		t.Errorf("unpair: %+v", acc)
	}
}

// E10-REQ-08, E10-REQ-09, E10-REQ-11: the code, its renewal and a Service
// out of reach.
func TestAppJoin(t *testing.T) {
	svc := servicetest.New(t)
	a, _ := newApp(t, svc.URL+"/")
	if a.PairURL() != svc.URL+"/account" || a.PairPlace() != strings.TrimPrefix(svc.URL, "http://")+"/account" {
		t.Errorf("place of the code: %s, %s", a.PairURL(), a.PairPlace())
	}
	svc.Down()
	if p := a.Join(); p.Problem != ProblemOffline || p.Code != "" {
		t.Errorf("join out of reach: %+v", p)
	}
	svc.Up()
	first := a.Join()
	if first.Problem != "" || len(first.Code) != 9 || first.ExpiresInMS <= 0 {
		t.Fatalf("join: %+v", first)
	}
	svc.Advance(time.Hour)
	if p := a.PollJoin(); p.Problem != "" || p.Code == "" || p.Code == first.Code || p.Linked {
		t.Errorf("after the end of the code: %+v", p)
	}
	a.CancelJoin()
	if p := a.PollJoin(); p.Code != "" || p.Linked || p.Problem != "" {
		t.Errorf("after the cancel: %+v", p)
	}
}

// E10-REQ-21: the application finds the folder of the games by the system of
// the emulator, or the one above when it plays many.
func TestSystemsOfTheEmulators(t *testing.T) {
	a, _ := newApp(t, servicetest.New(t).URL)
	raw, err := a.Emulators()
	if err != nil {
		t.Fatal(err)
	}
	var apps []appView
	if err := json.Unmarshal([]byte(raw), &apps); err != nil {
		t.Fatal(err)
	}
	systems := map[string][]string{}
	for _, app := range apps {
		systems[app.ID] = app.Systems
	}
	if s := systems["melonds"]; len(s) != 1 || s[0] != "nds" || len(systems["retroarch"]) < 2 {
		t.Errorf("systems: %v", systems)
	}
}

// INV-9: the player leaves a call that waits; no address, a clear message.
func TestAppInterruptAndNoService(t *testing.T) {
	svc := servicetest.New(t)
	a, _ := newApp(t, svc.URL)
	svc.Hang()
	defer svc.Up()
	done := make(chan *Account)
	go func() { done <- a.Create() }()
	for {
		a.Interrupt()
		select {
		case acc := <-done:
			if acc.Problem != ProblemOffline || acc.Linked {
				t.Errorf("interrupted: %+v", acc)
			}
			none, _ := newApp(t, "")
			if acc := none.Create(); acc.Problem != ProblemNoService {
				t.Errorf("without an address: %+v", acc)
			}
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// E10-REQ-19: the manifest declares every package of the catalogue, or
// Android would hide them.
func TestManifestDeclaresTheEmulators(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash("../apps/android/app/src/main/AndroidManifest.xml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := adapters.Embedded()
	if err != nil || len(c.AndroidApps) == 0 {
		t.Fatalf("catalogue: %v", err)
	}
	for _, app := range c.AndroidApps {
		for _, p := range app.Packages {
			if !strings.Contains(string(raw), `<package android:name="`+p+`" />`) {
				t.Errorf("%s is not in the manifest", p)
			}
		}
	}
}

func TestQR(t *testing.T) {
	q, err := NewQR("https://saves.example.net/account")
	if err != nil || q.Size() < 21 || !q.Dark(0, 0) || q.Dark(7, 7) {
		t.Errorf("QR code: %v", err)
	}
}

// E10-REQ-16, INV-13: every message the application names exists, and no
// text is written in its code.
func TestAppTextsComeFromTheCatalogue(t *testing.T) {
	key := regexp.MustCompile(`"((?:account|android|console|language|legal|pairing|product)\.[a-z0-9_.]+)"`)
	written := regexp.MustCompile(`\b(?:body|title)\("[^"]*[a-z]{2}|\bbutton\("[^"]*", "[^"]*[a-z]{2}|(?:\btext|contentDescription) = "[^"]*[a-z]`)
	var messages map[string]string
	raw, err := Messages("fr")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &messages); err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	root := filepath.FromSlash("../apps/android/app/src/main/kotlin")
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range key.FindAllStringSubmatch(string(src), -1) {
			named[m[1]] = true
			if messages[m[1]] == "" {
				t.Errorf("%s names %s, which the catalogue does not hold", filepath.Base(path), m[1])
			}
		}
		for _, m := range written.FindAllString(string(src), -1) {
			t.Errorf("%s writes a text: %s", filepath.Base(path), m)
		}
		return nil
	})
	if err != nil || len(named) < 30 {
		t.Fatalf("%d messages named, %v", len(named), err)
	}
	// Those the Core names.
	for _, k := range []string{ProblemOffline, ProblemNoService, ProblemTooMany, ProblemName, ProblemGeneric} {
		named[k] = true
	}
	for _, k := range []string{ProblemFolder, ProblemWrongGames, ProblemStopped, ProblemTooManyProfiles, ProblemTooManyPlaythroughs, ProblemNothingToCopy, ProblemCopyLater, ProblemConflictClosed, ProblemUnsent, ProblemUpdate, ProblemUpdateSpace, ProblemUpdateKey} {
		named[k] = true
	}
	for _, app := range []string{"melonds", "retroarch", "eden", "added later"} {
		for _, prefix := range []string{guidePrefix, wrongPrefix, emptyPrefix} {
			named[textOf(prefix, app)] = true
		}
	}
	for _, app := range []string{"melonds", "retroarch"} {
		for _, st := range daemon.States {
			for _, cause := range []string{"", daemon.CauseEmpty, protocol.CodeLicenceTrialEnded, daemon.CauseWriteError, daemon.CauseShrinkUnconfirmed, daemon.CauseReadError, daemon.CauseGameNotLaunched} {
				for _, pending := range []bool{false, true} {
					label, why := stateTexts(app, st, cause, pending)
					named[label], named[why] = true, true
				}
			}
		}
	}
	for k := range named {
		if messages[k] == "" {
			t.Errorf("the catalogue does not hold %s", k)
		}
	}
	for k := range messages {
		if strings.HasPrefix(k, "android.") && !strings.HasPrefix(k, "android.licence.") && !named[k] {
			t.Errorf("%s is never shown", k)
		}
	}
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range key.FindAllStringSubmatch(string(src), -1) {
		if messages[m[1]] == "" {
			t.Errorf("app.go names %s, which the catalogue does not hold", m[1])
		}
	}
	if Languages() != strings.Join(i18n.Languages, ",") {
		t.Errorf("languages: %s", Languages())
	}
}
