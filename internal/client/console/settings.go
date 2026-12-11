package console

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/state"
)

// SettingsFile is the name of the file of the settings the player chose on
// the console (ECR-46), in the state folder. [HYPOTHÈSE]
const SettingsFile = "console-settings.json"

// Settings are the choices of the player in ECR-46 (story 6.3): they
// survive a restart and override the values of syncsave.conf. An empty
// field (nil for SimplePress) keeps the value of syncsave.conf.
type Settings struct {
	Lang         string `json:"lang,omitempty"`
	ButtonLayout string `json:"button_layout,omitempty"`
	SimplePress  *bool  `json:"simple_press,omitempty"`
}

// Apply returns cfg with the settings over its values; a language or a
// layout it does not know is left out.
func (s Settings) Apply(cfg Config) Config {
	if i18n.Supported(s.Lang) {
		cfg.Lang = s.Lang
	}
	if s.ButtonLayout == LayoutNintendo || s.ButtonLayout == LayoutXbox {
		cfg.ButtonLayout = s.ButtonLayout
	}
	if s.SimplePress != nil {
		cfg.SimplePress = *s.SimplePress
	}
	return cfg
}

// SettingsStore keeps the settings of the console. Load returns the zero
// Settings, without error, when none were saved yet.
type SettingsStore interface {
	Load() (Settings, error)
	Save(Settings) error
}

// FileSettings keeps the settings in the JSON file at Path.
type FileSettings struct{ Path string }

// SettingsIn returns the store of the settings of the state folder dir.
func SettingsIn(dir string) FileSettings {
	return FileSettings{Path: filepath.Join(dir, SettingsFile)}
}

// Load reads the settings; a missing file is the zero Settings.
func (f FileSettings) Load() (Settings, error) {
	raw, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read the console settings: %w", err)
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, fmt.Errorf("read the console settings: %w", err)
	}
	return s, nil
}

// Save writes the settings atomically: a power cut leaves the old file or
// the new one, never half of one.
func (f FileSettings) Save(s Settings) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return fmt.Errorf("save the console settings: %w", err)
	}
	if err := state.WriteFileAtomic(f.Path, append(raw, '\n')); err != nil {
		return fmt.Errorf("save the console settings: %w", err)
	}
	return nil
}

// WithSettings returns cfg with the settings of store over it. Settings
// that cannot be read leave cfg as syncsave.conf gives it.
func WithSettings(cfg Config, store SettingsStore) Config {
	if store == nil {
		return cfg
	}
	s, err := store.Load()
	if err != nil {
		return cfg
	}
	return s.Apply(cfg)
}

// NextExportDir returns the first folder base/<n>, n from 1, that does not
// exist: each "Get my saves" writes a new folder, and no clock names it
// (INV-16).
func NextExportDir(base string) (string, error) {
	if base == "" {
		return "", errors.New("no export folder is configured")
	}
	for n := 1; n < 100000; n++ {
		dir := filepath.Join(base, strconv.Itoa(n))
		_, err := os.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return dir, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("the export folder is full")
}
