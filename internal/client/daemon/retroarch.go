package daemon

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/fsx"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/version"
)

// MessageUnknownCore is the i18n key of the text shown for a RetroArch Save
// whose core no Adapter names (story 3.5): it stays held; its argument is
// ref.
const MessageUnknownCore = "catalog.unknown_core"

// MessageCompressedSave is the i18n key of the text shown for a save that
// RetroArch compressed although another emulator of this game cannot read it
// so (story 3.7): it stays held; its argument is ref.
const MessageCompressedSave = "catalog.compressed_save"

func compressedSave(ref string) *Message {
	return &Message{Key: MessageCompressedSave, Args: map[string]string{"ref": ref}}
}

// unknownCore is the text of a Save of an unknown core.
func unknownCore(ref string) *Message {
	return &Message{Key: MessageUnknownCore, Args: map[string]string{"ref": ref}}
}

// spot is where a Save lives on this device: its folder, and for a Save of
// one file (RetroArch) the name of that file in the folder. vacant: nothing is
// there yet, the first save of the game will be (detect.Save.Vacant).
type spot struct {
	dir, file string
	// name is the one of the game, "" when unknown.
	name   string
	vacant bool
}

// spotOf returns the spot of the Save of a Binding in what detection found.
func spotOf(found detect.Result, b state.Binding) (spot, bool) {
	for _, emu := range found.Emulators {
		if emu.Adapter.ID != b.Adapter {
			continue
		}
		for _, s := range emu.Saves {
			if s.ProfileID == b.ProfileID && s.TitleID == b.TitleID {
				return spot{dir: s.Dir, file: s.File, name: s.Name, vacant: s.Vacant}, true
			}
		}
		if p := b.Place; p != nil {
			// Emptied by a change of Playthrough, and not played since.
			return spot{dir: p.Dir, file: p.File, name: p.Name, vacant: true}, true
		}
	}
	return spot{}, false
}

// manifestOf builds the manifest of a Save: the one file of a Save of one
// file, under its canonical name in a Version (a.VersionFile: save.srm,
// card.ps2, save.gci...), or the files of a save folder that the patterns of
// its Adapter accept. A vacant Save has no file, nor a folder perhaps.
func manifestOf(fsys savefs.FS, sp spot, a *adapters.Adapter) (m version.Manifest, err error) {
	if sp.file != "" {
		m, err = version.BuildFileOn(fsys, sp.dir, sp.file, a.VersionFile())
	} else {
		m, err = version.BuildOn(fsys, sp.dir, a.SavePatterns)
	}
	if sp.vacant && errors.Is(err, fs.ErrNotExist) {
		return version.Manifest{Format: version.Format, Files: []version.File{}}, nil
	}
	return m, err
}

// romCacheMax bounds the cache of ROM hashes: past it, the cache starts
// again empty. retroFilesMax bounds st.RetroArchFiles the same way.
const (
	romCacheMax   = 4096
	retroFilesMax = 4096
)

// detectEnv is the Env of detection: the system and the variables of the
// device, the roots linked by hand, the cache of ROM hashes, and what the
// Daemon recorded of the RetroArch save files (st.RetroArchFiles, written by
// recordFiles), by their path.
func (o *Ops) detectEnv(st *state.State) detect.Env {
	pins := make(map[string]state.RetroArchFile, len(st.RetroArchFiles))
	for _, f := range st.RetroArchFiles {
		pins[f.Path] = f
	}
	env := detect.Env{
		OS: o.cfg.GOOS, Getenv: o.cfg.Getenv, ManualRoots: st.ManualRoots, Logger: o.cfg.Logger, HashROM: hashROM,
		Pinned: func(p string) (string, string, bool) {
			f, ok := pins[p]
			return f.Adapter, f.ROMHash, ok
		},
		FS: o.detectFS(), ContentRoots: st.ContentRoots, Programs: st.Programs, FileID: o.cfg.FileID,
		Names: &o.names, Wanted: o.wanted(st), Kept: func(adapter, title string) bool {
			return slices.ContainsFunc(st.Bindings, func(b state.Binding) bool { return b.Adapter == adapter && b.TitleID == title && !b.Awaited })
		},
	}
	if o.cfg.HashROM != nil {
		env.HashROM = o.cfg.HashROM
	}
	if o.access != nil {
		env.HashROM = o.access.hashROM(env.HashROM)
	}
	if !env.FS.Native() || o.cfg.GOOS == "darwin" {
		// An access withdrawn from one emulator, or that the player did not
		// give on macOS, leaves the others.
		o.unread, o.barred = map[string]bool{}, map[string]bool{}
		env.Failed = func(adapter string, err error) {
			o.unread[adapter] = true
			if env.FS.Native() && errors.Is(err, fs.ErrPermission) {
				o.barred[adapter] = true
			}
		}
	}
	// Story 6.1: the firmware is recognised again at each detection, by the
	// markers of the catalogue in use; its id is logged, never a path.
	env.Firmware = detect.Firmware(o.cat, env)
	if !o.firmwareKnown || env.Firmware != o.firmware {
		o.firmware, o.firmwareKnown = env.Firmware, true
		if env.Firmware != "" {
			o.cfg.Logger.Info("firmware recognised", "firmware", env.Firmware)
		}
	}
	return env
}

// recordFiles records in st what detection found of each save file named by
// the hash of its ROM (RetroArch, and melonDS since story 3.7): the Adapter of its core when an Adapter names it, and the hash of
// its ROM when found. A file the detection found without either keeps what
// was recorded of it, as does a file not detected this time that is still
// on disk (an emulator not found, a root linked elsewhere); the record of a
// file gone leaves. The next detection reads it back (detectEnv): a file
// whose core or ROM is no longer known keeps its Adapter and its Game
// (follow-up review of story 3.5). It holds no date (INV-6).
func recordFiles(fsys savefs.FS, st *state.State, found detect.Result) {
	now := map[string]state.RetroArchFile{}
	for _, emu := range found.Emulators {
		a := emu.Adapter
		if a.KeyFamily != adapters.KeyFamilyROMHash {
			continue
		}
		for _, s := range emu.Saves {
			// The place RetroArch will give to a save is recorded before the
			// save: once written, it stays with the Adapter that found it even
			// if only the default core of a playlist told which one.
			if s.File == "" || (s.Vacant && a.TranslationStrategy != adapters.StrategyRetroArchROM) {
				continue
			}
			f := state.RetroArchFile{Path: filepath.Join(s.Dir, s.File), ROMHash: s.ROMHash}
			if !a.UnknownCores() {
				f.Adapter = a.ID
			}
			if f.Adapter != "" || f.ROMHash != "" {
				now[f.Path] = f
			}
		}
	}
	out := make([]state.RetroArchFile, 0, len(now)+len(st.RetroArchFiles))
	for _, f := range st.RetroArchFiles {
		if _, ok := now[f.Path]; ok {
			continue
		}
		// Through a documents provider, a folder that cannot be read says
		// nothing of its files.
		if _, err := fsys.Lstat(f.Path); err != nil && (fsys.Native() || errors.Is(err, fs.ErrNotExist)) {
			continue
		}
		out = append(out, f)
	}
	for _, f := range now {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b state.RetroArchFile) int { return strings.Compare(a.Path, b.Path) })
	if len(out) > retroFilesMax {
		out = out[:retroFilesMax]
	}
	if len(out) == 0 {
		out = nil
	}
	st.RetroArchFiles = out
}

// romHashes caches the hashes of the ROMs, by path, rule, size,
// modification time and identity of the file: its change time under Linux
// (changeTime), and os.SameFile (device and inode, or volume and file
// index). AD-05 allows the dates of a ROM here: they never decide between
// two Versions of a save, they only spare reading a ROM again at every
// detection; a ROM replaced by another of the same size and date is a
// different file. Every Ops of the process shares it: the same file gives
// the same hash. It lives in memory only: a restart reads each ROM once.
var romHashes = struct {
	sync.Mutex
	m map[string]romHash
}{m: map[string]romHash{}}

type romHash struct {
	rule  string
	info  os.FileInfo
	ctime int64
	hash  string
}

// hashROM returns the hash of a ROM by a rule of package romhash, from the
// cache when the file did not change. detectEnv passes it to detection. A
// ROM in a .zip archive (romhash.ArchivePath) is judged by its archive.
func hashROM(rule, path string) (string, error) {
	statPath := path
	if archive, _, ok := romhash.SplitArchive(path); ok {
		if _, err := os.Stat(path); err != nil {
			statPath = archive
		}
	}
	info, err := os.Stat(statPath)
	if err != nil {
		return "", err
	}
	ctime := changeTime(info)
	romHashes.Lock()
	c, ok := romHashes.m[path]
	romHashes.Unlock()
	if ok && c.rule == rule && c.ctime == ctime && sameROM(c.info, info) {
		return c.hash, nil
	}
	h, err := romhash.File(rule, path)
	if err != nil {
		return "", err
	}
	// os.SameFile reads the identity of a file of Windows at its first
	// call: read it now, while the file is the one just hashed.
	os.SameFile(info, info)
	romHashes.Lock()
	if len(romHashes.m) >= romCacheMax {
		clear(romHashes.m)
	}
	romHashes.m[path] = romHash{rule: rule, info: info, ctime: ctime, hash: h}
	romHashes.Unlock()
	return h, nil
}

// sameROM reports whether two stats are of the same file, unchanged.
func sameROM(prev, cur os.FileInfo) bool {
	return prev.Size() == cur.Size() && prev.ModTime().Equal(cur.ModTime()) && os.SameFile(prev, cur)
}

// recoverFiles undoes what a crash during the write of a Save of one file
// left (fsx.RecoverFile), in the saves folders of every RetroArch emulator
// found and their folders per core, and in the folders of the save files of
// the other Adapters of save files (emu.FileDirs: memory cards, GCI files,
// story 3.6). Saves of one file have no Parents: without it, a save file
// moved aside, whose file is then absent, would not be detected again. The
// old file of a Save that detection found is removed only when the file
// holds the known Head of its Save; otherwise it is kept as an orphan. It
// reports whether a file was put back.
func (o *Ops) recoverFiles(st *state.State, found detect.Result) bool {
	restored := false
	seen := map[string]bool{}
	for _, emu := range found.Emulators {
		a := emu.Adapter
		var dirs []string
		switch {
		case a.TranslationStrategy == adapters.StrategyRetroArchROM:
			saves := emu.SavesDir
			if saves == "" {
				saves = filepath.Join(emu.Root, filepath.FromSlash(a.SaveLayout))
			}
			dirs = savesFolders(savefs.Or(o.cfg.FS), saves)
		case a.SavesInFiles():
			dirs = emu.FileDirs
		default:
			continue
		}
		for _, dir := range dirs {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			names, err := fsx.FileLeftoversOn(savefs.Or(o.cfg.FS), dir)
			if err != nil {
				o.cfg.Logger.Warn("the leftovers of an interrupted write cannot be listed", "adapter", a.ID)
				continue
			}
			for _, name := range names {
				owner, title, target := o.fileHead(st, found, dir, name)
				inVersion := a.VersionFile()
				if owner == "" {
					owner = a.ID
				} else if oa, ok := o.cat.Lookup(owner); ok && oa.VersionFile() != "" {
					inVersion = oa.VersionFile()
				}
				rec, err := fsx.RecoverFileOn(o.saveFS(), dir, name, inVersion, target)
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
func savesFolders(fsys savefs.FS, saves string) []string {
	out := []string{saves}
	entries, err := fsys.ReadDir(saves)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(saves, e.Name())
		if info, err := fsys.Stat(p); err == nil && info.IsDir() {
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
			key := o.keyHeld(st, a, s.ProfileID, s.TitleID)
			if h := knownHead(st, key, false); h != nil {
				return a.ID, s.TitleID, *h
			}
			return a.ID, s.TitleID, ""
		}
	}
	return "", "", ""
}
