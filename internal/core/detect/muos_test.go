package detect

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/scope"
)

// muosEnv is a muOS device simulated under rootfs: SYNCSAVE_ROOTFS stands
// for "/" (story 6.1).
func muosEnv(t *testing.T, rootfs string) Env {
	t.Helper()
	env := envOf("linux", map[string]string{"SYNCSAVE_ROOTFS": rootfs, "HOME": filepath.Join(rootfs, "root")})
	env.Firmware = Firmware(embedded(t), env)
	return env
}

// E06-REQ-07, E06-REQ-09, INV-14: on a muOS tree of one SD card, muOS is
// recognised by its marker and the save of Snes9x, sorted in save/file by
// core, is found without a link, under the rom-hash key of its ROM read in
// ROMS/.
func TestMuOSOneCard(t *testing.T) {
	rootfs := t.TempDir()
	writeAll(t, rootfs, map[string][]byte{
		"opt/muos/version.txt":                  []byte("invented"),
		"mnt/mmc/MUOS/save/file/Snes9x/Jeu.srm": []byte("progress"),
		"mnt/mmc/ROMS/SFC/Jeu.sfc":              romUSA,
	})
	env := muosEnv(t, rootfs)
	if env.Firmware != "muos" {
		t.Fatalf("firmware %q, want muos", env.Firmware)
	}
	res := detectWith(t, env)
	emu := emulator(t, res, "retroarch-snes9x")
	if emu.Method != MethodAuto || emu.Root != filepath.Join(rootfs, "mnt", "mmc", "MUOS") {
		t.Errorf("Snes9x found %s at %s", emu.Method, emu.Root)
	}
	hash := romhash.Sum(romhash.RuleSNES, romUSA)
	if len(emu.Saves) != 1 || emu.Saves[0].TitleID != hash || emu.Saves[0].Key.TitleID != hash ||
		emu.Saves[0].File != "Jeu.srm" || emu.Saves[0].Dir != filepath.Join(rootfs, "mnt", "mmc", "MUOS", "save", "file", "Snes9x") {
		t.Errorf("Snes9x saves %+v, want Jeu.srm under %s", emu.Saves, hash)
	}
}

// E06-REQ-07: without the marker, no firmware is recognised and the muOS
// folders are not roots: only the generic Linux roots apply.
func TestMuOSMarkerAbsent(t *testing.T) {
	rootfs := t.TempDir()
	writeAll(t, rootfs, map[string][]byte{
		"mnt/mmc/MUOS/save/file/Snes9x/Jeu.srm": []byte("progress"),
	})
	env := muosEnv(t, rootfs)
	if env.Firmware != "" {
		t.Fatalf("firmware %q without its marker", env.Firmware)
	}
	if res := detectWith(t, env); len(res.Emulators) != 0 {
		t.Errorf("emulators found without the firmware: %v", ids(res))
	}
	// A firmware of another OS is never recognised.
	win := envOf("windows", map[string]string{"SYNCSAVE_ROOTFS": rootfs})
	writeAll(t, rootfs, map[string][]byte{"opt/muos/x": nil})
	if fw := Firmware(embedded(t), win); fw != "" {
		t.Errorf("firmware %q on windows", fw)
	}
}

// E06-REQ-10: with a second SD card, muOS declares its storage in
// run/muos/storage: it is tried first; without it, the saves on the second
// card (mnt/sdcard/MUOS) are found, and the ROMs of either card.
func TestMuOSSecondCard(t *testing.T) {
	hash := romhash.Sum(romhash.RuleSNES, romUSA)

	rootfs := t.TempDir()
	writeAll(t, rootfs, map[string][]byte{
		"opt/muos/x": nil,
		"run/muos/storage/save/file/Snes9x/Jeu.srm": []byte("declared storage"),
		"mnt/mmc/MUOS/save/file/Snes9x/Jeu.srm":     []byte("stale"),
		"mnt/sdcard/ROMS/SFC/Jeu.sfc":               romUSA,
	})
	emu := emulator(t, detectWith(t, muosEnv(t, rootfs)), "retroarch-snes9x")
	if emu.Root != filepath.Join(rootfs, "run", "muos", "storage") || len(emu.Saves) != 1 || emu.Saves[0].TitleID != hash {
		t.Errorf("declared storage: root %s, saves %+v", emu.Root, emu.Saves)
	}

	rootfs = t.TempDir()
	writeAll(t, rootfs, map[string][]byte{
		"opt/muos/x": nil,
		"mnt/sdcard/MUOS/save/file/Snes9x/Jeu.srm": []byte("second card"),
		"mnt/mmc/ROMS/SFC/Jeu.sfc":                 romUSA,
	})
	emu = emulator(t, detectWith(t, muosEnv(t, rootfs)), "retroarch-snes9x")
	if emu.Root != filepath.Join(rootfs, "mnt", "sdcard", "MUOS") || len(emu.Saves) != 1 || emu.Saves[0].TitleID != hash {
		t.Errorf("second card: root %s, saves %+v", emu.Root, emu.Saves)
	}
}

// E06-REQ-11, INV-1, INV-2: save states of muOS and a ROM next to the saves
// are never saves; the ROMs are read for their hash only.
func TestMuOSSaveStatesAndROMsLeftOut(t *testing.T) {
	rootfs := t.TempDir()
	writeAll(t, rootfs, map[string][]byte{
		"opt/muos/x":                                    nil,
		"mnt/mmc/MUOS/save/file/Snes9x/Jeu.srm":         []byte("progress"),
		"mnt/mmc/MUOS/save/file/Snes9x/Jeu.sfc":         romUSA,
		"mnt/mmc/MUOS/save/state/Snes9x/Jeu.state0":     []byte("state"),
		"mnt/mmc/MUOS/save/state/Snes9x/Jeu.state.auto": []byte("state"),
		"mnt/mmc/ROMS/SFC/Jeu.sfc":                      romUSA,
	})
	res := detectWith(t, muosEnv(t, rootfs))
	for _, emu := range res.Emulators {
		for _, s := range emu.Saves {
			if s.File != "Jeu.srm" || strings.Contains(s.Dir, "state") || scope.Denied(s.File) {
				t.Errorf("%s: save %s in %s", emu.Adapter.ID, s.File, s.Dir)
			}
		}
	}
	if emu := emulator(t, res, "retroarch-snes9x"); len(emu.Saves) != 1 {
		t.Errorf("Snes9x saves %+v", emu.Saves)
	}
}
