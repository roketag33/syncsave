package detect

import (
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// ErrNoLayout: no folder under the one given holds the saves of the
// emulator, or several do and none can be told apart.
var ErrNoLayout = errors.New("detect: not the folder of this emulator")

// folder is a folder seen by Locate.
type folder struct {
	path, rel      string
	folders, files []string
}

// Locate returns the root of an Adapter in a folder the player gave (story
// 10.4, E10-REQ-24, E10-REQ-25): the folder itself, or the only one that has
// the layout of the Adapter among those up to contentDepth levels under it,
// the nearest first. It lists folders and opens nothing. The error is the one
// of the folder itself when it cannot be read.
func Locate(fsys savefs.FS, a *adapters.Adapter, dir string) (string, error) {
	tree, err := listTree(fsys, dir)
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(a.SaveLayout, "/")
	holds := func(f folder) bool { return slices.Contains(f.folders, first) }
	switch a.TranslationStrategy {
	case adapters.StrategyMelonDS:
		return locateROMFiles(a, tree)
	case adapters.StrategyROMSave:
		// The root of the emulator, else a folder of saves or of ROMs.
		if first == "." || !holds(tree[0]) {
			return locateROMFiles(a, tree)
		}
	}
	if holds(tree[0]) {
		return dir, nil
	}
	if a.TranslationStrategy == adapters.StrategyRetroArchROM {
		// Any program may have a folder of this name: under the folder given,
		// what RetroArch creates beside it tells its own.
		saves := holds
		holds = func(f folder) bool {
			return saves(f) && slices.ContainsFunc(retroSiblings, func(s string) bool {
				return slices.Contains(f.folders, s) || slices.Contains(f.files, s)
			})
		}
	}
	for depth := 1; depth <= contentDepth; depth++ {
		found := ""
		for _, f := range tree {
			if strings.Count(f.rel, "/") != depth-1 || f.rel == "" || !holds(f) {
				continue
			}
			if found != "" {
				return "", ErrNoLayout
			}
			found = f.path
		}
		if found != "" {
			return found, nil
		}
	}
	return "", ErrNoLayout
}

// retroSiblings are entries that RetroArch creates beside its saves folder.
var retroSiblings = []string{"states", "system", "playlists", "retroarch.cfg"}

// systemFolders are the usual names of the folder of the saves of a system.
var systemFolders = map[string][]string{
	"nds": {"ds", "nds", "melonds", "nintendo ds", "nintendods"},
	"gba": {"gba", "gameboy advance", "game boy advance"},
	"gb":  {"gb", "gbc", "gameboy", "game boy"},
	"psx": {"psx", "ps1", "playstation"},
}

// locateROMFiles accepts a folder with ROMs of the Adapter in it or under it, or with save
// files in it. A folder that only holds other folders with save files, and no
// ROM, gives the only one of them, or the only one named after the system.
func locateROMFiles(a *adapters.Adapter, tree []folder) (string, error) {
	isSave := func(name string) bool { ok, _ := path.Match(a.SavePatterns[0], name); return ok }
	isROM := func(name string) bool {
		ext := strings.ToLower(filepath.Ext(name))
		return slices.Contains(a.ROMExtensions, ext)
	}
	if slices.ContainsFunc(tree[0].files, isSave) {
		return tree[0].path, nil
	}
	var saves, named []string
	for _, f := range tree {
		if slices.ContainsFunc(f.files, isROM) {
			return tree[0].path, nil
		}
		if !slices.ContainsFunc(f.files, isSave) {
			continue
		}
		// A save beside an archive of its name: the archive may hold its ROM.
		if slices.ContainsFunc(f.files, func(n string) bool {
			return romhash.IsZip(n) && slices.Contains(f.files, baseOf(n)+a.SaveSuffix())
		}) {
			return tree[0].path, nil
		}
		saves = append(saves, f.path)
		if slices.Contains(systemFolders[a.System], strings.ToLower(path.Base(f.rel))) {
			named = append(named, f.path)
		}
	}
	switch {
	case len(saves) == 1:
		return saves[0], nil
	case len(named) == 1:
		return named[0], nil
	}
	return "", ErrNoLayout
}

// HoldsROMs returns ErrNoLayout when no file with one of the extensions, nor
// a .zip archive, is in dir or under it. It opens nothing.
func HoldsROMs(fsys savefs.FS, extensions []string, dir string) error {
	tree, err := listTree(fsys, dir)
	if err != nil {
		return err
	}
	for _, f := range tree {
		for _, name := range f.files {
			if romhash.IsZip(name) || slices.Contains(extensions, strings.ToLower(filepath.Ext(name))) {
				return nil
			}
		}
	}
	return ErrNoLayout
}

// listTree lists dir and the folders under it, within the bounds of
// indexContent, the nearest first; tree[0] is dir. The folders of the deny
// list are not entered, and one that cannot be read is left out.
func listTree(fsys savefs.FS, dir string) ([]folder, error) {
	queue := []folder{{path: dir}}
	var tree []folder
	read := 0
	for len(queue) > 0 && read < contentMaxEntries {
		cur := queue[0]
		queue = queue[1:]
		entries, err := fsys.ReadDir(cur.path)
		if err != nil {
			if cur.rel == "" {
				return nil, err
			}
			continue
		}
		read += len(entries)
		for _, e := range entries {
			name := e.Name()
			switch {
			case e.Type().IsRegular():
				cur.files = append(cur.files, name)
			case e.IsDir():
				cur.folders = append(cur.folders, name)
				rel := path.Join(cur.rel, name)
				if strings.HasPrefix(name, ".") || strings.Count(rel, "/") >= contentDepth || scope.Denied(path.Join(rel, "probe")) {
					continue
				}
				queue = append(queue, folder{path: filepath.Join(cur.path, name), rel: rel})
			}
		}
		tree = append(tree, cur)
	}
	return tree, nil
}
