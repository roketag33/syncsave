// Package androidpc holds the invented folders of the trials of the Android
// application (story 10.4), and what a Daemon of a Linux PC finds in the same
// folders: both must name the same Saves (E10-REQ-26). For tests only.
package androidpc

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// Tree is a folder: '/' paths to contents.
type Tree map[string][]byte

// Case is what a console holds for one emulator.
type Case struct {
	// Saves is the folder the player authorises for the emulator, Games the
	// one of its games when it is another one.
	Saves, Games Tree
	// Confirm are the names of the saves left to confirm.
	Confirm []string
}

func zipped(entry string, content []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entry)
	if err == nil {
		_, err = w.Write(content)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func filled(label string, size int) []byte {
	b := make([]byte, size)
	copy(b, label)
	return b
}

func with(trees ...Tree) Tree {
	out := Tree{}
	for _, t := range trees {
		maps.Copy(out, t)
	}
	return out
}

// Cases returns the cases by name. No byte comes from a game.
func Cases() map[string]Case {
	comet, cave := synthtest.NDSROM("comet quest", 64), synthtest.NDSROM("deep cave", 0)
	lost := synthtest.NDSROM("lost island", 0)
	roms := Tree{
		"nds/Comet Quest.nds": comet, "nds/Île perdue.zip": zipped("Île perdue.nds", lost),
		"nds/more/Deep Cave.nds": cave, "nds/Never Played.nds": synthtest.NDSROM("never played", 0),
		"nds/firmware.bin": []byte("firmware"), "nds/bios7.bin": []byte("bios"),
		"gba/Advance.gba": filled("a GBA ROM", 4096), "gba/Advance.sav": []byte("GBA save"),
	}
	beside := with(roms, Tree{
		"nds/Comet Quest.sav": synthtest.NDSSave("comet at level 3"), "nds/Île perdue.sav": synthtest.NDSSave("île au phare"),
		"nds/more/Deep Cave.sav": {}, "nds/Comet Quest.ml1": []byte("save state"),
	})
	switchSave := "nand/user/save/0000000000000000/" + synthtest.ProfileA + "/"
	eden := Tree{
		switchSave + synthtest.TitleA + "/save.bin": []byte("progress of game A"), switchSave + synthtest.TitleB + "/slot/0.dat": []byte("progress of game B"),
		"keys/prod.keys": []byte("keys"), "nand/system/Contents/registered/x.nca": []byte("firmware"), "config/config.ini": []byte("[UI]"),
	}
	return map[string]Case{
		// The factory setting of melonDS: each save beside its game.
		"melonds": {Saves: beside},
		// The same, with a game opened once and never saved.
		"melonds-empty": {Saves: with(beside, Tree{SavePath("melonds"): {}})},
		// A folder of saves chosen in melonDS.
		"melonds-apart": {
			Saves: Tree{
				"DS/Comet Quest.sav": synthtest.NDSSave("comet at level 3"), "DS/Île perdue.sav": synthtest.NDSSave("île au phare"),
				"DS/Lost Level.sav": synthtest.NDSSave("no game of this name"), "DS/Comet Quest.ml1": []byte("save state"),
			},
			Games: roms, Confirm: []string{"Lost Level"},
		},
		"retroarch": {
			Saves: Tree{
				"saves/Snes9x/Star Runner.srm": filled("star runner", 8192), "saves/mGBA/Pocket Park.srm": filled("pocket park", 32768),
				"saves/melonDS DS/Comet Quest.srm": synthtest.NDSSave("comet at level 3"),
				"states/Snes9x/Star Runner.state":  []byte("save state"), "system/bios7.bin": []byte("bios"), "playlists/readme.txt": []byte("no playlist"),
			},
			Games: Tree{
				"snes/Star Runner.sfc": filled("a SNES ROM", 32768), "gba/Pocket Park.zip": zipped("Pocket Park.gba", filled("another GBA ROM", 4096)),
				"nds/Comet Quest.nds": comet,
			},
		},
		"eden": {Saves: eden},
		"eden-two-profiles": {Saves: with(eden, Tree{
			"nand/user/save/0000000000000000/" + synthtest.ProfileB + "/" + synthtest.TitleA + "/save.bin": []byte("of someone else"),
		})},
	}
}

// SavePath is the file, in the folder of the saves of a case, that the trials
// play on both sides.
func SavePath(name string) string {
	app, _, _ := strings.Cut(name, "-")
	return map[string]string{
		"melonds": "nds/Comet Quest.sav", "retroarch": "saves/Snes9x/Star Runner.srm",
		"eden": "nand/user/save/0000000000000000/" + synthtest.ProfileA + "/" + synthtest.TitleA + "/save.bin",
	}[app]
}

// Progress is the content of that file for a progress told in words, and
// ReadProgress tells it back.
func Progress(name, words string) []byte {
	switch app, _, _ := strings.Cut(name, "-"); app {
	case "melonds":
		return synthtest.NDSSave(words)
	case "retroarch":
		return filled(words, 8192)
	}
	return []byte(words)
}

// ReadProgress returns the words of a content of Progress.
func ReadProgress(data []byte) string { return string(bytes.TrimRight(data, "\x00\xff")) }

// Write writes a tree under dir.
func (t Tree) Write(dir string) error {
	for name, data := range t {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Zip returns the tree as an archive.
func (t Tree) Zip() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(t)) {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(t[name]); err != nil {
			return nil, err
		}
	}
	err := zw.Close()
	return buf.Bytes(), err
}

// Install puts the folders of a case in the home of a Linux PC, with the
// settings of its emulator. It returns the folder of its saves, and the
// environment of a Daemon there.
func Install(name, home string) (saves string, getenv func(string) string, err error) {
	c := Cases()[name]
	app, _, _ := strings.Cut(name, "-")
	root := map[string]string{"melonds": "Saves", "retroarch": ".config/retroarch", "eden": ".local/share/eden"}[app]
	saves, games := filepath.Join(home, filepath.FromSlash(root)), filepath.Join(home, "Roms")
	if err := c.Saves.Write(saves); err != nil {
		return "", nil, err
	}
	if err := c.Games.Write(games); err != nil {
		return "", nil, err
	}
	switch app {
	case "melonds":
		set := synthtest.MelonDS("", filepath.Join(saves, "nds"))
		if c.Games != nil {
			set = synthtest.MelonDS(filepath.Join(saves, "DS"), filepath.Join(games, "nds"))
		}
		if err := (Tree{"melonDS.toml": set}).Write(filepath.Join(home, ".config", "melonDS")); err != nil {
			return "", nil, err
		}
	case "retroarch":
		cfg := "rgui_browser_directory = \"" + games + "\"\n"
		if err := (Tree{"retroarch.cfg": []byte(cfg)}).Write(saves); err != nil {
			return "", nil, err
		}
	}
	return saves, func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}, nil
}

// PCSaves returns, for each save that the Daemon of a Linux PC binds in the
// same folders, "<path in the folder of the saves>|<key>|<Version id>",
// sorted. profile is the one chosen, "" when there is only one.
func PCSaves(t testing.TB, name, profile string) ([]string, error) {
	t.Helper()
	app, _, _ := strings.Cut(name, "-")
	saves, getenv, err := Install(name, t.TempDir())
	if err != nil {
		return nil, err
	}
	ops, err := daemon.New(daemon.Config{
		StateDir: t.TempDir(), GOOS: "linux", Getenv: getenv,
		Processes: func() (map[string]bool, error) { return nil, nil },
	})
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	res, err := ops.Scan(ctx)
	if err == nil && profile != "" {
		res, err = ops.SetProfile(ctx, app, profile)
	}
	if err != nil {
		return nil, err
	}
	// The Daemon names the Saves; detection tells where they are.
	catalog, err := adapters.Embedded()
	if err != nil {
		return nil, err
	}
	found, err := detect.Detect(catalog, detect.Env{OS: "linux", Getenv: getenv})
	if err != nil {
		return nil, err
	}
	places := map[protocol.SaveKey][]detect.Save{}
	patterns := map[protocol.SaveKey][]string{}
	for _, emu := range found.Emulators {
		for _, s := range emu.Saves {
			if profile != "" && s.ProfileID != profile {
				continue
			}
			k := s.Key
			k.FormatFamily = catalog.SaveFamily(k.FormatFamily)
			places[k], patterns[k] = append(places[k], s), emu.Adapter.SavePatterns
		}
	}
	var out []string
	for _, r := range res.Saves {
		k := r.Key
		if len(places[k]) != 1 {
			return nil, fmt.Errorf("the save of %+v is in %d places", k, len(places[k]))
		}
		s := places[k][0]
		var m version.Manifest
		if s.File != "" {
			m, err = version.BuildFile(s.Dir, s.File, version.FileName)
		} else {
			m, err = version.Build(s.Dir, patterns[k])
		}
		if err != nil {
			return nil, err
		}
		id := ""
		if len(m.Files) > 0 {
			if id, err = m.ID(); err != nil {
				return nil, err
			}
		}
		rel, err := filepath.Rel(saves, filepath.Join(s.Dir, s.File))
		if err != nil {
			return nil, err
		}
		out = append(out, strings.Join([]string{filepath.ToSlash(rel), k.System + "/" + k.TitleID + "/" + k.FormatFamily + "/" + k.Slot, id}, "|"))
	}
	slices.Sort(out)
	return out, nil
}
