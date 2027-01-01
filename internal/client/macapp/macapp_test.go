package macapp

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBundleAndPlaced(t *testing.T) {
	for _, c := range []struct {
		exe, app string
		placed   bool
	}{
		{"/Applications/SyncSave.app/Contents/MacOS/syncsave", "/Applications/SyncSave.app", true},
		{"/Applications/Jeux/SyncSave.app/Contents/MacOS/syncsave", "/Applications/Jeux/SyncSave.app", true},
		{"/Users/a/Applications/SyncSave.app/Contents/MacOS/syncsave", "/Users/a/Applications/SyncSave.app", true},
		{"/Users/b/Applications/SyncSave.app/Contents/MacOS/syncsave", "/Users/b/Applications/SyncSave.app", false},
		{"/Users/a/Downloads/SyncSave.app/Contents/MacOS/syncsave", "/Users/a/Downloads/SyncSave.app", false},
		{"/Volumes/SyncSave/SyncSave.app/Contents/MacOS/syncsave", "/Volumes/SyncSave/SyncSave.app", false},
		{"/private/var/folders/x/T/AppTranslocation/1/d/SyncSave.app/Contents/MacOS/syncsave", "/private/var/folders/x/T/AppTranslocation/1/d/SyncSave.app", false},
		{"/usr/local/bin/syncsave", "", false},
	} {
		app := Bundle(c.exe)
		if app != c.app || Placed(app, "/Users/a") != c.placed {
			t.Errorf("%s: %q, placed %v", c.exe, app, Placed(app, "/Users/a"))
		}
	}
}

// fakeMac is a Mac where an application is a folder that holds a file with its
// version, and where the versions of broken do not start.
type fakeMac struct {
	t       *testing.T
	dir     string
	running string // the version that runs, "" for none
	opened  []string
	broken  map[string]bool
	stuck   bool
	noSwap  bool
}

func (m *fakeMac) app() string  { return filepath.Join(m.dir, Name) }
func (m *fakeMac) next() string { return filepath.Join(m.dir, nextName) }

func (m *fakeMac) put(app, version string) {
	m.t.Helper()
	if err := os.MkdirAll(app, 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "version"), []byte(version), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *fakeMac) version(app string) string {
	raw, _ := os.ReadFile(filepath.Join(app, "version"))
	return string(raw)
}

func (m *fakeMac) install() Install {
	state := filepath.Join(m.dir, "state")
	if err := os.MkdirAll(filepath.Join(state, WorkDir), 0o755); err != nil {
		m.t.Fatal(err)
	}
	return Install{
		App: m.app(), Next: m.next(), Version: "2.0.0", StateDir: state, Logger: slog.New(slog.DiscardHandler),
		Under: func(string) (map[int]string, error) {
			switch {
			case m.running == "":
				return nil, nil
			case m.broken[m.running]:
				return map[int]string{12: daemon}, nil // its shell stopped
			}
			return map[int]string{11: shell, 12: daemon}, nil
		},
		Signal: func(int, bool) error {
			if !m.stuck {
				m.running = ""
			}
			return nil
		},
		Open: func(app string, _ bool) error {
			m.running = m.version(app)
			m.opened = append(m.opened, m.running)
			return nil
		},
		Serves: func(context.Context) bool { return true },
		Swap: func(a, b string) error {
			if m.noSwap {
				return errors.ErrUnsupported
			}
			c := b + ".c"
			return errors.Join(os.Rename(a, c), os.Rename(b, a), os.Rename(c, b))
		},
		StartWithin: 200 * time.Millisecond, Every: time.Millisecond,
	}
}

func newMac(t *testing.T) *fakeMac {
	m := &fakeMac{t: t, dir: t.TempDir(), running: "1.0.0", broken: map[string]bool{}}
	m.put(m.app(), "1.0.0")
	m.put(m.next(), "2.0.0")
	return m
}

// left fails when something else than the application stays beside it.
func (m *fakeMac) left() {
	m.t.Helper()
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		m.t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != Name && e.Name() != "state" {
			m.t.Errorf("%s is left", e.Name())
		}
	}
}

func TestTheNewVersionTakesItsPlace(t *testing.T) {
	for _, noSwap := range []bool{false, true} {
		m := newMac(t)
		m.noSwap = noSwap
		i := m.install()
		if err := os.WriteFile(filepath.Join(i.StateDir, WorkDir, failedName), []byte(`{"version":"2.0.0"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := i.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if m.version(m.app()) != "2.0.0" || m.running != "2.0.0" || Failed(i.StateDir) != "" {
			t.Errorf("in place %s, running %s, failed %q", m.version(m.app()), m.running, Failed(i.StateDir))
		}
		m.left()
	}
}

// A version that does not start leaves the one before, which runs again, and
// is known as such.
func TestTheVersionBeforeComesBack(t *testing.T) {
	m := newMac(t)
	m.broken["2.0.0"] = true
	i := m.install()
	if err := i.Run(context.Background()); err == nil {
		t.Fatal("a version that does not start is installed")
	}
	if m.version(m.app()) != "1.0.0" || m.running != "1.0.0" || len(m.opened) != 2 || Failed(i.StateDir) != "2.0.0" {
		t.Errorf("in place %s, running %s, opened %v, failed %q", m.version(m.app()), m.running, m.opened, Failed(i.StateDir))
	}
	m.left()
}
