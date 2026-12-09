package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// MessageUnknownCore is the i18n key of the text shown for a RetroArch Save
// whose core no Adapter names (story 3.5): it stays held; its argument is
// ref.
const MessageUnknownCore = "catalog.unknown_core"

// unknownCore is the text of a Save of an unknown core.
func unknownCore(ref string) *Message {
	return &Message{Key: MessageUnknownCore, Args: map[string]string{"ref": ref}}
}

// spot is where a Save lives on this device: its folder, and for a Save of
// one file (RetroArch) the name of that file in the folder.
type spot struct {
	dir, file string
}

// spotOf returns the spot of the Save of a Binding in what detection found.
func spotOf(found detect.Result, b state.Binding) (spot, bool) {
	for _, emu := range found.Emulators {
		if emu.Adapter.ID != b.Adapter {
			continue
		}
		for _, s := range emu.Saves {
			if s.ProfileID == b.ProfileID && s.TitleID == b.TitleID {
				return spot{dir: s.Dir, file: s.File}, true
			}
		}
	}
	return spot{}, false
}

// manifestOf builds the manifest of a Save: the one file of a Save of one
// file, under its canonical name in a Version (version.FileName), or the
// files of a save folder that the patterns of its Adapter accept.
func manifestOf(sp spot, a *adapters.Adapter) (version.Manifest, error) {
	if sp.file != "" {
		return version.BuildFile(sp.dir, sp.file, version.FileName)
	}
	return version.Build(sp.dir, a.SavePatterns)
}

// romCacheMax bounds the cache of ROM hashes: past it, the cache starts
// again empty.
const romCacheMax = 4096

// romHashes caches the hashes of the ROMs, by path, rule, size and
// modification time. AD-05 allows the date of a ROM here: it never decides
// between two Versions of a save, it only spares reading a ROM again at
// every detection. Every Ops of the process shares it: the same file gives
// the same hash.
var romHashes = struct {
	sync.Mutex
	m map[string]romHash
}{m: map[string]romHash{}}

type romHash struct {
	rule string
	size int64
	mod  time.Time
	hash string
}

// hashROM returns the hash of a ROM by a rule of package romhash, from the
// cache when the file did not change. detectRaw passes it to detection.
func hashROM(rule, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	romHashes.Lock()
	c, ok := romHashes.m[path]
	romHashes.Unlock()
	if ok && c.rule == rule && c.size == info.Size() && c.mod.Equal(info.ModTime()) {
		return c.hash, nil
	}
	h, err := romhash.File(rule, path)
	if err != nil {
		return "", err
	}
	romHashes.Lock()
	if len(romHashes.m) >= romCacheMax {
		clear(romHashes.m)
	}
	romHashes.m[path] = romHash{rule: rule, size: info.Size(), mod: info.ModTime(), hash: h}
	romHashes.Unlock()
	return h, nil
}

// recoverFiles undoes what a crash during the write of a Save of one file
// left (fsx.RecoverFile), in the saves folders of every RetroArch emulator
// found and their folders per core. RetroArch has no Parents: without it, a
// save file moved aside, whose file is then absent, would not be detected
// again. The old file of a Save that detection found is removed only when
// the file holds the known Head of its Save; otherwise it is kept as an
// orphan. It reports whether a file was put back.
func (o *Ops) recoverFiles(st *state.State, found detect.Result) bool {
	restored := false
	seen := map[string]bool{}
	for _, emu := range found.Emulators {
		a := emu.Adapter
		if a.TranslationStrategy != adapters.StrategyRetroArchROM {
			continue
		}
		for _, dir := range savesFolders(filepath.Join(emu.Root, filepath.FromSlash(a.SaveLayout))) {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			names, err := fsx.FileLeftovers(dir)
			if err != nil {
				o.cfg.Logger.Warn("the leftovers of an interrupted write cannot be listed", "adapter", a.ID)
				continue
			}
			for _, name := range names {
				owner, title, target := o.fileHead(st, found, dir, name)
				if owner == "" {
					owner = a.ID
				}
				rec, err := fsx.RecoverFile(dir, name, version.FileName, target)
				o.logRecovered(owner, title, rec)
				if err != nil {
					o.cfg.Logger.Warn("an interrupted write could not be undone", "adapter", owner, "title_id", title)
				}
				restored = restored || rec.Restored
			}
		}
	}
	return restored
}

// savesFolders returns the saves folder of RetroArch and its folders per
// core (a link to a folder included), hidden folders left out.
func savesFolders(saves string) []string {
	out := []string{saves}
	entries, err := os.ReadDir(saves)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(saves, e.Name())
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// fileHead returns the Adapter, the game and the known Head of the Save of
// the file name of dir, when detection found it; "" otherwise.
func (o *Ops) fileHead(st *state.State, found detect.Result, dir, name string) (string, string, string) {
	for _, emu := range found.Emulators {
		a := emu.Adapter
		for _, s := range emu.Saves {
			if s.File != name || s.Dir != dir {
				continue
			}
			key := protocol.SaveKey{System: a.System, TitleID: s.TitleID, FormatFamily: o.cat.SaveFamily(a.FormatFamily), Slot: a.Slot}
			if h := knownHead(st, key, false); h != nil {
				return a.ID, s.TitleID, *h
			}
			return a.ID, s.TitleID, ""
		}
	}
	return "", "", ""
}
