// Package state keeps the local state of the Daemon in state.json, inside
// the state folder: enrolment, chosen profiles, linked roots, Bindings and
// how each emulator was found.
//
// Assumption, to be confirmed by the user: JSON instead of SQLite (AD-02) while the state stays small;
// SQLite comes with the upload queue of story 2.2.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileName is the name of the state file in the state folder.
const FileName = "state.json"

// EnvStateDir overrides the default state folder.
const EnvStateDir = "SYNCSAVE_STATE_DIR"

// Binding ties a save folder of an emulator to a Save (a Liaison). Its base
// is the last Version this Binding committed or met as the Head; nil means
// none yet.
type Binding struct {
	Adapter       string  `json:"adapter"`
	ProfileID     string  `json:"profile_id"`
	TitleID       string  `json:"title_id"`
	BaseVersionID *string `json:"base_version_id"`
}

// State is the content of state.json.
type State struct {
	ServerURL   string `json:"server_url,omitempty"`
	DeviceToken string `json:"device_token,omitempty"`
	DeviceID    string `json:"device_id,omitempty"`
	PlayerID    string `json:"player_id,omitempty"`
	// Profiles maps an adapter id to the chosen profile folder.
	Profiles map[string]string `json:"profiles"`
	// ManualRoots maps an adapter id to a root linked by hand.
	ManualRoots map[string]string `json:"manual_roots"`
	Bindings    []Binding         `json:"bindings"`
	// KeptBases holds the bases of Bindings dropped because another profile
	// of their emulator was chosen, by (adapter, profile, title): when the
	// player chooses that profile again, its Bindings get their base back
	// instead of committing with none (which would open a false Conflict).
	KeptBases []Binding `json:"kept_bases"`
	// Detections maps an adapter id to "auto" or "manual" (OKR-6).
	Detections map[string]string `json:"detections"`
}

// Enrolled reports whether the Device has a Service and a token.
func (s *State) Enrolled() bool { return s.ServerURL != "" && s.DeviceToken != "" }

func (s *State) normalize() {
	if s.Profiles == nil {
		s.Profiles = map[string]string{}
	}
	if s.ManualRoots == nil {
		s.ManualRoots = map[string]string{}
	}
	if s.Detections == nil {
		s.Detections = map[string]string{}
	}
	if s.Bindings == nil {
		s.Bindings = []Binding{}
	}
	if s.KeptBases == nil {
		s.KeptBases = []Binding{}
	}
	sortBindings(s.Bindings)
	sortBindings(s.KeptBases)
}

func sortBindings(bs []Binding) {
	sort.SliceStable(bs, func(i, j int) bool {
		a, b := bs[i], bs[j]
		if a.TitleID != b.TitleID {
			return a.TitleID < b.TitleID
		}
		if a.Adapter != b.Adapter {
			return a.Adapter < b.Adapter
		}
		return a.ProfileID < b.ProfileID
	})
}

// Load reads the state of dir. A missing file is an empty state.
func Load(dir string) (*State, error) {
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		s := &State{}
		s.normalize()
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var s State
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Join(dir, FileName), err)
	}
	s.normalize()
	return &s, nil
}

// Save writes the state of dir atomically: temporary file in the same
// folder, fsync, then rename. The file is readable by its owner only: it
// holds the device token.
func Save(dir string, s *State) error {
	s.normalize()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state folder: %w", err)
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return WriteFileAtomic(filepath.Join(dir, FileName), raw)
}

// WriteFileAtomic writes data to path through a temporary sibling and a
// rename. os.CreateTemp creates the file with mode 0600.
func WriteFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

// DefaultDir returns the default state folder: %LOCALAPPDATA%\SyncSave on
// Windows, $XDG_STATE_HOME/syncsave or ~/.local/state/syncsave elsewhere.
func DefaultDir(goos string, getenv func(string) string) (string, error) {
	if goos == "windows" {
		local := getenv("LOCALAPPDATA")
		if local == "" {
			return "", errors.New("LOCALAPPDATA is not set: pass --state-dir")
		}
		return filepath.Join(local, "SyncSave"), nil
	}
	// XDG paths are POSIX paths: judge them by goos, not by the host, so
	// that a Windows host computing a Linux default agrees with Linux.
	if xdg := getenv("XDG_STATE_HOME"); strings.HasPrefix(filepath.ToSlash(xdg), "/") {
		return filepath.Join(xdg, "syncsave"), nil
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state", "syncsave"), nil
	}
	return "", errors.New("HOME is not set: pass --state-dir")
}

// Dir picks the state folder: the flag, then SYNCSAVE_STATE_DIR, then the
// default. The result is absolute.
func Dir(flag, goos string, getenv func(string) string) (string, error) {
	dir := flag
	if dir == "" {
		dir = getenv(EnvStateDir)
	}
	if dir == "" {
		d, err := DefaultDir(goos, getenv)
		if err != nil {
			return "", err
		}
		dir = d
	}
	return filepath.Abs(dir)
}
