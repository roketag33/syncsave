// Package console is the console interface of SyncSave for handhelds that
// run an alternative firmware such as muOS (story 6.1, ECR-40 to ECR-42): a
// pure Go program that draws 640 x 480 screens on the framebuffer and reads
// the buttons from evdev, without cgo nor web engine (E06-REQ-29).
//
// It is a client of the local API of the Daemon only (AD-03): it never
// imports the Service client nor the Core, and asks the Daemon for
// everything through the API interface, which *localapi.Client satisfies.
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
	// [HYPOTHÈSE : la page d'appairage du Service est servie sous /pair ;
	// pair_url permet de la changer sans recompiler.]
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
