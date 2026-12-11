// Package console is the console interface of SyncSave for handhelds that
// run an alternative firmware such as muOS (story 6.1, ECR-40 to ECR-42): a
// pure Go program that draws 640 x 480 screens on the framebuffer and reads
// the buttons from evdev, without cgo nor web engine (E06-REQ-29).
//
// It calls the Daemon only through its local API (AD-03), by the API
// interface that *localapi.Client satisfies; it uses the types of package
// daemon only, never its operations.
package console

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/i18n"
)

// ConfigFile is the name of the configuration file of the console
// application, next to its binary.
const ConfigFile = "syncsave.conf"

// Button layouts.
const (
	LayoutNintendo = "nintendo"
	LayoutXbox     = "xbox"
)

// Config is the configuration of the console application, read from
// syncsave.conf.
type Config struct {
	// Server is the `server` of syncsave.conf: the address of the Service.
	Server string
	// PairURL is `pair_url`: the page where the player enters the pairing
	// code, shown as text and as a QR code. It defaults to Server + "/pair".
	// [HYPOTHÈSE: the pairing page of the Service is served under /pair;
	// pair_url changes it without a rebuild.]
	PairURL string
	// ButtonLayout is "nintendo" (default: A on the right) or "xbox" (A at
	// the bottom).
	ButtonLayout string
	// Lang is the language of the screens; "en" unless it is supported.
	Lang string
	// Keys are optional evdev codes that override the default ones, by
	// name: key_south, key_east, key_north, key_west, key_up, key_down,
	// key_left, key_right, key_menu.
	Keys map[string]uint16

	// Fields of story 6.3.

	// SimplePress is `simple_press` (true or false, false by default): one
	// press of A chooses or restores a version instead of a hold of 800 ms
	// (E06-REQ-58). The settings of the console override it.
	SimplePress bool
	// ExportDir is `export_dir`: the folder under which "Get my saves"
	// writes each export, in its first free <n> subfolder (E06-REQ-64).
	// syncsave console defaults it to <application folder>/exports.
	// [HYPOTHÈSE]
	ExportDir string
	// BuyURL is `buy_url`: the purchase page shown as text on ECR-27, and
	// as a QR code when the Daemon gives no purchase link of its own. It
	// defaults to Server + "/buy".
	BuyURL string
}

// ReadConfig reads the configuration file at path. A missing file is an
// error that wraps fs.ErrNotExist.
func ReadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("read the console configuration: %w", err)
	}
	defer f.Close()
	cfg, err := ParseConfig(f)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// ParseConfig parses `key=value` lines. Blank lines and lines that start
// with '#' are skipped; unknown keys are ignored.
func ParseConfig(r io.Reader) (Config, error) {
	var cfg Config
	sc := bufio.NewScanner(r)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return Config{}, fmt.Errorf("line %d: expected key=value", n)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = unquote(strings.TrimSpace(value))
		switch {
		case key == "server":
			cfg.Server = value
		case key == "pair_url":
			cfg.PairURL = value
		case key == "button_layout":
			cfg.ButtonLayout = value
		case key == "lang":
			cfg.Lang = value
		case key == "simple_press":
			on, err := strconv.ParseBool(value)
			if err != nil {
				return Config{}, fmt.Errorf("line %d: simple_press must be true or false", n)
			}
			cfg.SimplePress = on
		case key == "export_dir":
			cfg.ExportDir = value
		case key == "buy_url":
			cfg.BuyURL = value
		case keyNames[key] != ButtonNone:
			code, err := strconv.ParseUint(value, 0, 16)
			if err != nil {
				return Config{}, fmt.Errorf("line %d: %s must be an evdev key code: %v", n, key, err)
			}
			if cfg.Keys == nil {
				cfg.Keys = map[string]uint16{}
			}
			cfg.Keys[key] = uint16(code)
		}
	}
	if err := sc.Err(); err != nil {
		return Config{}, err
	}
	return normalizeConfig(cfg), nil
}

// normalizeConfig applies the defaults.
func normalizeConfig(cfg Config) Config {
	cfg.Server = strings.TrimSpace(cfg.Server)
	if cfg.PairURL == "" && cfg.Server != "" {
		cfg.PairURL = strings.TrimRight(cfg.Server, "/") + "/pair"
	}
	if cfg.BuyURL == "" && cfg.Server != "" {
		cfg.BuyURL = strings.TrimRight(cfg.Server, "/") + "/buy"
	}
	if strings.EqualFold(cfg.ButtonLayout, LayoutXbox) {
		cfg.ButtonLayout = LayoutXbox
	} else {
		cfg.ButtonLayout = LayoutNintendo
	}
	cfg.Lang = strings.ToLower(strings.TrimSpace(cfg.Lang))
	if !i18n.Supported(cfg.Lang) {
		cfg.Lang = i18n.DefaultLanguage
	}
	return cfg
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		return v[1 : len(v)-1]
	}
	return v
}
