// Package steamtest writes synthetic Steam trees for the tests of story
// 5.1: a shortcuts.vdf under a temporary HOME, never the real Steam folder
// of the player. Only tests import it; the Daemon never writes a file of
// Steam.
package steamtest

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/roketag33/syncsave/internal/client/steam"
)

// Encode returns the binary shortcuts.vdf of list, as Steam writes it.
func Encode(list []steam.Shortcut) []byte {
	var b bytes.Buffer
	str := func(key, v string) {
		b.WriteByte(0x01)
		b.WriteString(key)
		b.WriteByte(0)
		b.WriteString(v)
		b.WriteByte(0)
	}
	b.WriteByte(0x00)
	b.WriteString("shortcuts")
	b.WriteByte(0)
	for i, s := range list {
		b.WriteByte(0x00)
		b.WriteString(strconv.Itoa(i))
		b.WriteByte(0)
		b.WriteByte(0x02)
		b.WriteString("appid")
		b.WriteByte(0)
		_ = binary.Write(&b, binary.LittleEndian, s.AppID)
		str("AppName", s.AppName)
		str("Exe", s.Exe)
		str("StartDir", "")
		str("LaunchOptions", s.LaunchOptions)
		b.WriteByte(0x02)
		b.WriteString("LastPlayTime")
		b.WriteByte(0)
		_ = binary.Write(&b, binary.LittleEndian, uint32(0))
		b.WriteByte(0x00)
		b.WriteString("tags")
		b.WriteByte(0)
		b.WriteByte(0x08)
		b.WriteByte(0x08)
	}
	b.WriteByte(0x08)
	b.WriteByte(0x08)
	return b.Bytes()
}

// Shortcuts of the tests, as Steam ROM Manager and EmuDeck write them on a
// Steam Deck.
var (
	// Dolphin installed as a Flatpak.
	DolphinFlatpak = steam.Shortcut{
		AppID: 0x9a3b1c2d, AppName: "Invented Disc Game",
		Exe:           `"/usr/bin/flatpak"`,
		LaunchOptions: `run --branch=stable --arch=x86_64 --command=dolphin-emu org.DolphinEmu.dolphin-emu -b -e "/run/media/deck/SD/Emulation/roms/gc/Invented Game.rvz"`,
	}
	// RetroArch through the launcher of EmuDeck.
	RetroArchEmuDeck = steam.Shortcut{
		AppID: 0x8b4c2d3e, AppName: "Invented Cartridge Game",
		Exe:           `"/home/deck/Emulation/tools/launchers/retroarch.sh"`,
		LaunchOptions: `-L /home/deck/.var/app/org.libretro.RetroArch/config/retroarch/cores/snes9x_libretro.so "/run/media/deck/SD/Emulation/roms/snes/Invented Game.sfc"`,
	}
	// A web browser, linked to no emulator.
	Browser = steam.Shortcut{
		AppID: 0xa1b2c3d4, AppName: "Web browser",
		Exe:           `"/usr/bin/flatpak"`,
		LaunchOptions: `run --branch=stable --arch=x86_64 --command=/app/bin/chromium com.google.Chrome`,
	}
)

// WriteShortcuts writes list as the shortcuts.vdf of the Steam user user
// under home (~/.steam/steam/userdata/<user>/config) and returns its path.
func WriteShortcuts(t testing.TB, home, user string, list ...steam.Shortcut) string {
	t.Helper()
	dir := filepath.Join(home, ".steam", "steam", "userdata", user, "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "shortcuts.vdf")
	if err := os.WriteFile(p, Encode(list), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// GameID returns the game id of s as the plugin sends it: decimal.
func GameID(s steam.Shortcut) string { return strconv.FormatUint(s.GameID(), 10) }
