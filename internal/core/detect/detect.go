// Package detect finds the emulators of the catalogue on a device and the
// save folders they hold (E02-REQ-01, E02-REQ-02, E02-REQ-05, INV-14).
//
// Detection only reads: it calls os.Stat and os.ReadDir, never creates a
// folder (AD-08: the Daemon enumerates profile folders, it never builds
// them).
package detect

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Method tells how an emulator was found (OKR-6, E02-REQ-22).
type Method string

// Detection methods.
const (
	// MethodAuto: found at a default location of the catalogue.
	MethodAuto Method = "auto"
	// MethodManual: found at a root the player linked by hand.
	MethodManual Method = "manual"
)

// Env is what detection reads from the device. Tests inject it.
type Env struct {
	// OS is a GOOS value: it selects the root templates.
	OS string
	// Getenv expands the {VAR} of root templates.
	Getenv func(string) string
	// ManualRoots maps an adapter id to a root folder linked by hand. A
	// manual root takes precedence over the default locations.
	ManualRoots map[string]string
}

// Result lists the emulators found, in catalogue order.
type Result struct {
	Emulators []Emulator
}

// Emulator is an emulator found on the device.
type Emulator struct {
	Adapter *adapters.Adapter
	// Root is the root folder, with OS separators.
	Root   string
	Method Method
	// Profiles are the profile folders found, sorted. The all-zero profile
	// (device space) is not one of them.
	Profiles []string
	// Saves are the save folders of every profile, sorted by profile then
	// game.
	Saves []Save
	// Parents are the folders that hold the save folders of every profile,
	// found or not: package fsx leaves there the siblings of a write that a
	// crash interrupted, next to a save folder that may then be absent.
	Parents []Parent
}

// Parent is a folder of an emulator that holds save folders.
type Parent struct {
	ProfileID string
	// TitleID is the game of the only save folder of Dir, when the game id
	// is not the last segment of the layout; Name is then the name of that
	// save folder. Both are "" when the game id is the last segment: Dir
	// holds one save folder per game, named after it.
	TitleID string
	Name    string
	// Dir is the folder, with OS separators.
	Dir string
}

// Save is a save folder found under a profile.
type Save struct {
	ProfileID string
	// TitleID is the canonical game id (upper case for Switch).
	TitleID string
	// Dir is the save folder, with OS separators.
	Dir string
	Key protocol.SaveKey
}

// SavesOf returns the saves of one profile.
func (e Emulator) SavesOf(profile string) []Save {
	var out []Save
	for _, s := range e.Saves {
		if s.ProfileID == profile {
			out = append(out, s)
		}
	}
	return out
}

// Detect finds the emulators of the catalogue. An emulator absent from the
// device is not listed and is not an error.
func Detect(c *adapters.Catalog, env Env) (Result, error) {
	if env.Getenv == nil {
		env.Getenv = func(string) string { return "" }
	}
	var res Result
	for i := range c.Adapters {
		a := &c.Adapters[i]
		root, method, ok := findRoot(a, env)
		if !ok {
			continue
		}
		emu, err := scanEmulator(a, root, method)
		if err != nil {
			return Result{}, fmt.Errorf("detect %s: %w", a.ID, err)
		}
		res.Emulators = append(res.Emulators, emu)
	}
	return res, nil
}

func findRoot(a *adapters.Adapter, env Env) (string, Method, bool) {
	if manual := env.ManualRoots[a.ID]; manual != "" {
		if isDir(manual) {
			return filepath.Clean(manual), MethodManual, true
		}
		// A manual root that no longer exists never hides the default
		// locations (INV-14).
	}
	for _, tpl := range a.RootTemplates(env.OS) {
		expanded, ok := adapters.ExpandRoot(tpl, env.Getenv)
		if !ok {
			continue
		}
		root := filepath.Clean(filepath.FromSlash(expanded))
		if isDir(root) {
			return root, MethodAuto, true
		}
	}
	return "", "", false
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// scanEmulator walks the save layout of an Adapter under root.
func scanEmulator(a *adapters.Adapter, root string, method Method) (Emulator, error) {
	emu := Emulator{Adapter: a, Root: root, Method: method}
	segments := strings.Split(a.SaveLayout, "/")
	profiles := map[string]bool{}
	var walk func(dir string, segs []string, profile, title string) error
	walk = func(dir string, segs []string, profile, title string) error {
		if len(segs) == 0 {
			emu.Saves = append(emu.Saves, Save{
				ProfileID: profile,
				TitleID:   title,
				Dir:       dir,
				Key: protocol.SaveKey{
					System:       a.System,
					TitleID:      title,
					FormatFamily: a.FormatFamily,
					Slot:         a.Slot,
				},
			})
			return nil
		}
		seg, rest := segs[0], segs[1:]
		if len(rest) == 0 {
			p := Parent{ProfileID: profile, Dir: dir}
			if seg != adapters.TitleSegment {
				p.TitleID, p.Name = title, seg
			}
			emu.Parents = append(emu.Parents, p)
		}
		switch seg {
		case adapters.ProfileSegment, adapters.TitleSegment:
			names, err := subdirs(dir)
			if err != nil {
				return err
			}
			for _, name := range names {
				if seg == adapters.ProfileSegment {
					if !a.MatchProfile(name) || isZeroProfile(name) {
						continue
					}
					profiles[name] = true
					if err := walk(filepath.Join(dir, name), rest, name, title); err != nil {
						return err
					}
					continue
				}
				if !a.MatchTitle(name) {
					continue
				}
				if err := walk(filepath.Join(dir, name), rest, profile, a.CanonicalTitle(name)); err != nil {
					return err
				}
			}
			return nil
		default:
			next := filepath.Join(dir, seg)
			if !isDir(next) {
				return nil
			}
			return walk(next, rest, profile, title)
		}
	}
	if err := walk(root, segments, "", ""); err != nil {
		return Emulator{}, err
	}
	for p := range profiles {
		emu.Profiles = append(emu.Profiles, p)
	}
	sort.Strings(emu.Profiles)
	sort.SliceStable(emu.Saves, func(i, j int) bool {
		if emu.Saves[i].ProfileID != emu.Saves[j].ProfileID {
			return emu.Saves[i].ProfileID < emu.Saves[j].ProfileID
		}
		return emu.Saves[i].TitleID < emu.Saves[j].TitleID
	})
	return emu, nil
}

// subdirs lists the real sub-folders of dir, sorted. Symbolic links are
// skipped. A missing folder has no sub-folder.
func subdirs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// isZeroProfile reports the all-zero UUID, the device save space.
// Assumption, to be confirmed by the user: "device" saves are out of the MVP.
func isZeroProfile(name string) bool {
	return strings.Trim(name, "0") == ""
}
