package mobile

import (
	"path"
	"path/filepath"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// Opening is what an emulator needs to open one game, on the save that
// SyncSave keeps for it. It stays on the console, and is never logged.
type Opening struct {
	// File is the ROM, or the archive that holds it, as a path in the folder
	// authorised for Role.
	File string
	Role string
	// Core is, for RetroArch, the name of the file of the core that made the
	// save, without its ending.
	Core string
}

// Opening returns what the emulator app needs to open a game, as the last
// reading of the folders found it; File is "" when the emulator opens on its
// own list: no recipe is proven for it, or nothing tells for sure which file
// it reads that save for.
func (a *App) Opening(app, adapter, title string) *Opening {
	a.mu.Lock()
	defer a.mu.Unlock()
	o := a.openings[openingKey(app, adapter, title)]
	return &o
}

func openingKey(app, adapter, title string) string { return app + "/" + adapter + "/" + title }

// openingOf is the part of a recipe that depends on the game; what depends on
// the emulator installed is in the application (Opener.kt). The sources of
// both are in EXPERIENCE.md, section Android.
func openingOf(app string, g daemon.FolderGame) (Opening, bool) {
	if g.ROM == "" || len(g.Paths) != 1 {
		return Opening{}, false
	}
	o := Opening{}
	switch app {
	case "melonds":
		// It looks the file up in its own list, archives included.
	case "retroarch":
		// The name of a save whose ROM is in an archive depends on how the
		// archive was opened. A save out of the folder of a core does not tell
		// which one made it.
		if o.Core = retroCores[path.Base(path.Dir(filepath.ToSlash(g.Paths[0])))]; o.Core == "" || g.ROMArchived {
			return Opening{}, false
		}
	default:
		return Opening{}, false
	}
	for _, role := range []string{RoleSaves, RoleGames} {
		if file, ok := cutFolder(filepath.ToSlash(g.ROM), mountOf(app, role)); ok {
			o.File, o.Role = file, role
			return o, true
		}
	}
	return Opening{}, false
}

// cutFolder returns name as a path in the folder at.
func cutFolder(name, at string) (string, bool) {
	if len(name) <= len(at)+1 || name[:len(at)+1] != at+"/" {
		return "", false
	}
	return name[len(at):], true
}

// retroCores gives the file of each core of RetroArch for Android by the
// folder of its saves, which has the name of the core: corename of
// libretro-core-info, and the files of buildbot.libretro.com
// (nightly/android/latest), read on 2027-01-01. A name that several files have
// (Mupen64Plus-Next, bsnes-mercury) is left out.
var retroCores = map[string]string{
	"Snes9x":               "snes9x",
	"Snes9x 2010":          "snes9x2010",
	"Snes9x 2005 Plus":     "snes9x2005_plus",
	"Snes9x 2005":          "snes9x2005",
	"Snes9x 2002":          "snes9x2002",
	"bsnes":                "bsnes",
	"bsnes-hd beta":        "bsnes_hd_beta",
	"Mesen-S":              "mesen-s",
	"Beetle Supafaust":     "mednafen_supafaust",
	"FCEUmm":               "fceumm",
	"Nestopia":             "nestopia",
	"Mesen":                "mesen",
	"QuickNES":             "quicknes",
	"mGBA":                 "mgba",
	"gpSP":                 "gpsp",
	"VBA-M":                "vbam",
	"VBA Next":             "vba_next",
	"Gambatte":             "gambatte",
	"Gearboy":              "gearboy",
	"SameBoy":              "sameboy",
	"TGB Dual":             "tgbdual",
	"Genesis Plus GX":      "genesis_plus_gx",
	"Genesis Plus GX Wide": "genesis_plus_gx_wide",
	"PicoDrive":            "picodrive",
	"BlastEm":              "blastem",
	"melonDS DS":           "melondsds",
	"melonDS":              "melonds",
	"ParaLLEl N64":         "parallel_n64",
	"PCSX-ReARMed":         "pcsx_rearmed",
	"SwanStation":          "swanstation",
	"Beetle PSX":           "mednafen_psx",
	"Beetle PSX HW":        "mednafen_psx_hw",
	"Beetle PCE":           "mednafen_pce",
	"Beetle PCE Fast":      "mednafen_pce_fast",
	"Beetle SuperGrafx":    "mednafen_supergrafx",
	"Beetle WonderSwan":    "mednafen_wswan",
	"Beetle VB":            "mednafen_vb",
	"Beetle Saturn":        "mednafen_saturn",
	"Yabause":              "yabause",
}
