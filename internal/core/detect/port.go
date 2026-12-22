package detect

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// scanPortFolder finds the save folder of a port_folder Adapter (story 3.4):
// the folder of its layout under the root is one Save of the one Game the
// Adapter declares (game_id), of the profile adapters.DeviceProfile. The walk
// is the one of the save folders of Eden, whose layout here holds no
// placeholder: it gives one Save of an empty game id when the folder exists,
// and the Parent that holds it, named after its last segment, in every case,
// so that the Daemon undoes there what an interrupted write left. A root
// without a save folder is an emulator found without a Save. No folder is
// created (AD-08).
//
// A save folder that is a symbolic link, or a junction under Windows
// (EmuDeck links the save folders of its emulators to Emulation/saves), is
// read and written where it points: the Save and its Parent are the target
// folder and the folder that holds it, so that a Version is built from the
// files of the target and a write swaps the target, never the link, in the
// folder of the target (one volume: the renames stay atomic). Every link of
// the chain is followed, relative ones from the folder of their link; a
// chain that loops or cannot be read gives no Save. A target that cannot be
// the save folder of the port gives no Save, and its Parent stays the link
// (unsafeLinkTarget): a volume root, a folder that holds the link (the root
// of the port, the home folder), a path that reaches the deny list (a
// folder bios or keys on the way, INV-2) or crosses a ROM folder. Detect
// then drops a target that holds, or lies in, the folders of another
// emulator (isolatePortSaves). The links inside the save folder are never
// followed: version.Build skips them.
func scanPortFolder(fsys savefs.FS, a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu, err := scanEmulator(fsys, a, a.SaveLayout, sameProfile, root, rootEnd, method, log)
	if err != nil {
		return Emulator{}, err
	}
	title := a.CanonicalTitle(a.GameID)
	for i := range emu.Parents {
		p := &emu.Parents[i]
		p.ProfileID, p.TitleID = adapters.DeviceProfile, title
		folder := filepath.Join(p.Dir, p.Name)
		if target, linked, err := followLink(fsys, folder); linked && err == nil && unsafeLinkTarget(fsys, folder, target) == "" {
			p.Dir, p.Name = filepath.Dir(target), filepath.Base(target)
		}
	}
	saves := emu.Saves[:0]
	denied, unsafe := 0, 0
	for _, s := range emu.Saves {
		s.TitleID, s.Key.TitleID = title, title
		if s.Key.Validate() != nil {
			continue
		}
		target, linked, err := followLink(fsys, s.Dir)
		if linked {
			switch why := unsafeLinkTarget(fsys, s.Dir, target); {
			case err != nil:
				unsafe++
				continue
			case why == reasonDenied:
				denied++
				continue
			case why != "":
				unsafe++
				continue
			}
			s.Dir = target
		}
		s.ProfileID = adapters.DeviceProfile
		saves = append(saves, s)
	}
	warnDenied(log, a, denied)
	warnUnsafeLinks(log, a, unsafe)
	emu.Saves = saves
	if len(emu.Saves) == 0 {
		emu.Saves = nil
	}
	emu.Profiles = []string{adapters.DeviceProfile}
	return emu, nil
}

// warnUnsafeLinks logs, with the Adapter and never a path, the save folders
// left out because their link cannot be followed or points where a save
// folder cannot be.
func warnUnsafeLinks(log *slog.Logger, a *adapters.Adapter, n int) {
	if n > 0 {
		log.Warn("linked save folders skipped: the link loops, cannot be read, or points to a folder that holds it, a volume root, a ROM folder or the folders of another emulator", "adapter", a.ID, "entries", n)
	}
}

// maxLinkHops bounds the links followed from a save folder, as Linux does
// (ELOOP).
const maxLinkHops = 40

// errLinkLoop: the links of a save folder loop.
var errLinkLoop = errors.New("detect: the links of the save folder loop")

// isLink reports whether p, whose Lstat is fi, is a symbolic link or, under
// Windows, a junction: since Go 1.23 a junction is ModeIrregular, neither a
// folder nor a link, and only os.Readlink tells it from another reparse
// point (a cloud placeholder is not a link).
func isLink(fsys savefs.FS, p string, fi fs.FileInfo) bool {
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return true
	case fi.Mode()&fs.ModeIrregular != 0:
		_, err := fsys.Readlink(p)
		return err == nil
	}
	return false
}

// followLink follows the links of p, a save folder. It returns false when p
// is not a link. Otherwise it returns the real path of the folder at the
// end of the chain, every link followed (relative ones from the folder of
// their link, the folders above resolved when they can be); when that
// folder is absent (a write interrupted while the target was moved aside),
// the path the last link names, so that the Daemon puts the folder back
// there. An error means a loop or a link that cannot be read.
func followLink(fsys savefs.FS, p string) (string, bool, error) {
	fi, err := fsys.Lstat(p)
	if err != nil || !isLink(fsys, p, fi) {
		return "", false, nil
	}
	cur := p
	for hops := 0; ; hops++ {
		fi, err := fsys.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(realPath(fsys, filepath.Dir(cur)), filepath.Base(cur)), true, nil
		}
		if err != nil {
			return "", true, err
		}
		if !isLink(fsys, cur, fi) {
			return realPath(fsys, cur), true, nil
		}
		if hops == maxLinkHops {
			return "", true, errLinkLoop
		}
		t, err := fsys.Readlink(cur)
		if err != nil {
			return "", true, err
		}
		if !filepath.IsAbs(t) {
			if v := filepath.VolumeName(cur); v != "" && t != "" && os.IsPathSeparator(t[0]) {
				t = v + t // \folder under Windows: on the volume of the link
			} else {
				t = filepath.Join(filepath.Dir(cur), t)
			}
		}
		cur = filepath.Clean(t)
	}
}

// realPath returns p with its links resolved when it can, else absolute
// and clean.
func realPath(fsys savefs.FS, p string) string {
	if r, err := fsys.EvalSymlinks(p); err == nil {
		return r
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// within reports whether p is dir or lies under it.
func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Why the target of a linked save folder cannot be the save folder.
const (
	reasonRoot   = "a volume root"
	reasonHolds  = "a folder that holds the link"
	reasonDenied = "a path that reaches the deny list"
	reasonROMs   = "a ROM folder"
)

// unsafeLinkTarget returns why target, where the save folder folder links,
// cannot be the save folder of a port, "" when it can: a write moves the
// target aside and puts a new folder in its place, a Version is built from
// its files. A volume root cannot be renamed; a folder that holds the link
// (the root of the port, the home folder, "/") would move the link, the
// port and everything under it; a path that reaches the deny list holds
// keys, firmware or BIOS (INV-2); a path that crosses a folder roms holds
// the ROMs of the player (INV-1, INV-2).
// [HYPOTHÈSE : a folder named roms, whatever its case, is a ROM folder
// (EmuDeck: Emulation/roms); a save folder is never under one.]
func unsafeLinkTarget(fsys savefs.FS, folder, target string) string {
	slash := filepath.ToSlash(target)
	switch {
	case filepath.Dir(target) == target:
		return reasonRoot
	case within(realPath(fsys, filepath.Dir(folder)), target):
		return reasonHolds
	case scope.Denied(slash):
		return reasonDenied
	}
	for _, seg := range strings.Split(slash, "/") {
		if strings.EqualFold(strings.TrimRight(seg, ". "), "roms") {
			return reasonROMs
		}
	}
	return ""
}

// isolatePortSaves drops the Save of a port whose save folder is a link
// (scanPortFolder) to a folder that holds the root, a save folder or a
// folder of saves of another emulator, or that lies in a save folder of
// another emulator: a write would swap that folder with the other
// emulator's saves in it, or the other emulator's writes would swap the
// port's (two links to one target included). Every emulator is judged
// against what detection found, before any Save is dropped. The Parent of a
// dropped Save is the link again, as found.
func isolatePortSaves(fsys savefs.FS, emus []Emulator, log *slog.Logger) {
	drop := map[int]map[int]bool{}
	for i := range emus {
		e := &emus[i]
		a := e.Adapter
		if a.TranslationStrategy != adapters.StrategyPortFolder {
			continue
		}
		folder := filepath.Join(e.Root, filepath.FromSlash(a.SaveLayout))
		for k, s := range e.Saves {
			if s.Dir != folder && overlapsOthers(fsys, emus, i, s.Dir) {
				if drop[i] == nil {
					drop[i] = map[int]bool{}
				}
				drop[i][k] = true
			}
		}
	}
	for i, ks := range drop {
		e := &emus[i]
		a := e.Adapter
		folder := filepath.Join(e.Root, filepath.FromSlash(a.SaveLayout))
		var keep []Save
		for k, s := range e.Saves {
			if !ks[k] {
				keep = append(keep, s)
			}
		}
		warnUnsafeLinks(log, a, len(ks))
		e.Saves = keep
		if len(e.Saves) == 0 {
			e.Saves = nil
		}
		for j := range e.Parents {
			p := &e.Parents[j]
			p.Dir, p.Name = filepath.Dir(folder), filepath.Base(folder)
		}
	}
}

// overlapsOthers reports whether dir, the real save folder of the port of
// emus[self], holds a folder of another emulator, or lies in a save folder
// of another emulator.
func overlapsOthers(fsys savefs.FS, emus []Emulator, self int, dir string) bool {
	for j, o := range emus {
		if j == self {
			continue
		}
		folders := append([]string{o.Root, o.SavesDir}, o.FileDirs...)
		for _, p := range o.Parents {
			folders = append(folders, p.Dir)
		}
		for _, s := range o.Saves {
			folders = append(folders, s.Dir)
			if s.File == "" && within(dir, realPath(fsys, s.Dir)) {
				return true
			}
		}
		for _, f := range folders {
			if f != "" && within(realPath(fsys, f), dir) {
				return true
			}
		}
	}
	return false
}
