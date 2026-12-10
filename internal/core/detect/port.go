package detect

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/core/adapters"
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
// A save folder that is a symbolic link (EmuDeck links the save folders of
// its emulators to Emulation/saves) is read and written where it points: the
// Save and its Parent are the target folder and the folder that holds it, so
// that a Version is built from the files of the target and a write swaps the
// target, never the link. A target whose path reaches the deny list (a
// folder bios or keys on the way) gives no Save (INV-2).
func scanPortFolder(a *adapters.Adapter, root, rootEnd string, method Method, log *slog.Logger) (Emulator, error) {
	emu, err := scanEmulator(a, a.SaveLayout, sameProfile, root, rootEnd, method, log)
	if err != nil {
		return Emulator{}, err
	}
	title := a.CanonicalTitle(a.GameID)
	for i := range emu.Parents {
		p := &emu.Parents[i]
		p.ProfileID, p.TitleID = adapters.DeviceProfile, title
		if target, ok := linkTarget(filepath.Join(p.Dir, p.Name)); ok {
			p.Dir, p.Name = filepath.Dir(target), filepath.Base(target)
		}
	}
	saves := emu.Saves[:0]
	denied := 0
	for _, s := range emu.Saves {
		s.TitleID, s.Key.TitleID = title, title
		if s.Key.Validate() != nil {
			continue
		}
		if target, ok := linkTarget(s.Dir); ok {
			if scope.Denied(filepath.ToSlash(target)) {
				denied++
				continue
			}
			s.Dir = target
		}
		s.ProfileID = adapters.DeviceProfile
		saves = append(saves, s)
	}
	warnDenied(log, a, denied)
	emu.Saves = saves
	if len(emu.Saves) == 0 {
		emu.Saves = nil
	}
	emu.Profiles = []string{adapters.DeviceProfile}
	return emu, nil
}

// linkTarget returns the folder a symbolic link p points to, all links
// followed, or, when that folder is absent (a write interrupted while the
// target was moved aside), the path the link names; false when p is not a
// link or cannot be read.
func linkTarget(p string) (string, bool) {
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real, true
	}
	t, err := os.Readlink(p)
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return filepath.Clean(t), true
}
