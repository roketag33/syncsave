package state

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadMissingIsEmpty(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.Enrolled() || len(s.Bindings) != 0 || s.Profiles == nil || s.ManualRoots == nil || s.Detections == nil {
		t.Errorf("unexpected empty state %+v", s)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "SyncSave")
	base := "sha256:" + "ab"
	in := &State{
		ServerURL:   "http://127.0.0.1:8080",
		DeviceToken: "ssd_test",
		DeviceID:    "d",
		PlayerID:    "p",
		Profiles:    map[string]string{"eden": "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B"},
		ManualRoots: map[string]string{"lichii": "/games/lichii"},
		Bindings: []Binding{
			{Adapter: "lichii", ProfileID: "P", TitleID: "B"},
			{Adapter: "eden", ProfileID: "P", TitleID: "A", BaseVersionID: &base},
		},
		Detections: map[string]string{"eden": "auto", "lichii": "manual"},
	}
	if err := Save(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Enrolled() || out.ManualRoots["lichii"] != "/games/lichii" || out.Detections["lichii"] != "manual" {
		t.Errorf("round trip lost data: %+v", out)
	}
	if len(out.Bindings) != 2 || out.Bindings[0].TitleID != "A" || out.Bindings[0].BaseVersionID == nil || *out.Bindings[0].BaseVersionID != base {
		t.Errorf("bindings: %+v", out.Bindings)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Errorf("state folder holds %v, want only %s", entries, FileName)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(dir, FileName))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("state.json mode %v, want 0600", fi.Mode().Perm())
		}
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"surprise":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("expected an error")
	}
}

func TestDefaultDir(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"windows", map[string]string{"LOCALAPPDATA": "/u/local"}, filepath.Join("/u/local", "SyncSave")},
		{"linux", map[string]string{"XDG_STATE_HOME": "/x/state", "HOME": "/h"}, filepath.Join("/x/state", "syncsave")},
		{"linux", map[string]string{"XDG_STATE_HOME": "relative", "HOME": "/h"}, filepath.Join("/h", ".local", "state", "syncsave")},
		{"linux", map[string]string{"HOME": "/h"}, filepath.Join("/h", ".local", "state", "syncsave")},
	}
	for _, c := range cases {
		got, err := DefaultDir(c.goos, env(c.env))
		if err != nil || got != c.want {
			t.Errorf("DefaultDir(%s, %v) = %q, %v; want %q", c.goos, c.env, got, err, c.want)
		}
	}
	if _, err := DefaultDir("windows", env(nil)); err == nil {
		t.Error("windows without LOCALAPPDATA: expected an error")
	}
	if _, err := DefaultDir("linux", env(nil)); err == nil {
		t.Error("linux without HOME: expected an error")
	}

	flagDir := t.TempDir()
	envDir := t.TempDir()
	if got, _ := Dir(flagDir, "linux", env(map[string]string{EnvStateDir: envDir})); got != flagDir {
		t.Errorf("flag first: %q", got)
	}
	if got, _ := Dir("", "linux", env(map[string]string{EnvStateDir: envDir})); got != envDir {
		t.Errorf("then SYNCSAVE_STATE_DIR: %q", got)
	}
}
