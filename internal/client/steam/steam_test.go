package steam_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/client/steam"
	"github.com/roketag33/syncsave/internal/steamtest"
)

// E05-REQ-10, E05-REQ-11: the shortcuts written as Steam writes them are
// read back, each with its 64-bit game id.
func TestParseShortcutsRoundTrip(t *testing.T) {
	list := []steam.Shortcut{steamtest.DolphinFlatpak, steamtest.RetroArchEmuDeck, steamtest.Browser}
	got, err := steam.ParseShortcuts(steamtest.Encode(list))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, list) {
		t.Fatalf("shortcuts %+v, want %+v", got, list)
	}
	if id := got[0].GameID(); id>>32 != uint64(steamtest.DolphinFlatpak.AppID) || id&0xffffffff != 0x02000000 {
		t.Errorf("game id %x", id)
	}
}

// A shortcut without app id (older Steam) takes the CRC-32 of its
// executable and name, high bit set.
func TestLegacyAppID(t *testing.T) {
	id := steam.LegacyAppID(`"/usr/bin/a"`, "A")
	if id&0x80000000 == 0 {
		t.Errorf("legacy app id %x without its high bit", id)
	}
	if steam.LegacyAppID(`"/usr/bin/a"`, "A") != id {
		t.Error("legacy app id not stable")
	}
}

// A truncated or unknown document is refused, never a panic.
func TestParseRefusesInvalid(t *testing.T) {
	data := steamtest.Encode([]steam.Shortcut{steamtest.DolphinFlatpak})
	for _, bad := range [][]byte{data[:len(data)/2], {0x05, 'x', 0}, {0x01, 'k'}} {
		if _, err := steam.ParseShortcuts(bad); !errors.Is(err, steam.ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", bad, err)
		}
	}
}

// E05-REQ-10: Find reads the shortcuts of the Steam users of a synthetic
// HOME; an unreadable file is reported without its path.
func TestFind(t *testing.T) {
	home := t.TempDir()
	steamtest.WriteShortcuts(t, home, "123", steamtest.DolphinFlatpak, steamtest.Browser)
	s, ok, err := steam.Find(home, steamtest.RetroArchEmuDeck.GameID())
	if ok || err != nil {
		t.Fatalf("absent shortcut: %+v %v %v", s, ok, err)
	}
	s, ok, err = steam.Find(home, steamtest.DolphinFlatpak.GameID())
	if !ok || err != nil || s.AppName != steamtest.DolphinFlatpak.AppName {
		t.Fatalf("Dolphin shortcut: %+v %v %v", s, ok, err)
	}
	bad := filepath.Join(home, ".local", "share", "Steam", "userdata", "456", "config")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "shortcuts.vdf"), []byte{0x00, 's'}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, ok, err = steam.Find(home, steamtest.RetroArchEmuDeck.GameID())
	if ok || !errors.Is(err, steam.ErrUnreadable) {
		t.Fatalf("unreadable file: %v %v", ok, err)
	}
	if err != nil && filepath.IsAbs(err.Error()) {
		t.Errorf("error %q names a path", err)
	}
}

// Followup review of story 5.1: every truncation of a real document and a
// hostile nesting are refused without a panic; the depth is bounded.
func TestParseHostile(t *testing.T) {
	data := steamtest.Encode([]steam.Shortcut{steamtest.DolphinFlatpak, steamtest.Browser})
	for i := range data {
		if _, err := steam.Parse(data[:i]); err != nil && !errors.Is(err, steam.ErrInvalid) {
			t.Fatalf("truncated at %d: %v", i, err)
		}
	}
	deep := bytes.Repeat([]byte{0x00, 'k', 0}, 100_000)
	if _, err := steam.Parse(deep); !errors.Is(err, steam.ErrInvalid) {
		t.Errorf("deep nesting: %v, want ErrInvalid", err)
	}
}

// Followup review of story 5.1: a shortcuts.vdf larger than MaxFileBytes,
// or one that is not a regular file (a folder here; a FIFO or /dev/zero
// alike), is never read whole: it is unreadable, and the other users'
// shortcuts are still found.
func TestFindBoundsTheFile(t *testing.T) {
	home := t.TempDir()
	steamtest.WriteShortcuts(t, home, "123", steamtest.DolphinFlatpak)
	huge := filepath.Join(home, ".local", "share", "Steam", "userdata", "456", "config", "shortcuts.vdf")
	if err := os.MkdirAll(filepath.Dir(huge), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(steam.MaxFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := steam.Find(home, steamtest.Browser.GameID()); ok || !errors.Is(err, steam.ErrUnreadable) {
		t.Errorf("huge file: %v %v, want ErrUnreadable", ok, err)
	}
	if s, ok, err := steam.Find(home, steamtest.DolphinFlatpak.GameID()); !ok || err != nil || s.AppID != steamtest.DolphinFlatpak.AppID {
		t.Errorf("Dolphin beside a huge file: %+v %v %v", s, ok, err)
	}

	if err := os.Remove(huge); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(huge, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := steam.Find(home, steamtest.Browser.GameID()); ok || !errors.Is(err, steam.ErrUnreadable) {
		t.Errorf("folder: %v %v, want ErrUnreadable", ok, err)
	}
}

// Tokens splits a command as a shell would, without expanding anything.
func TestTokens(t *testing.T) {
	got := steam.Tokens(`"/usr/bin/flatpak"`, `run --command=x 'a b' "c d" e\ f`)
	want := []string{"/usr/bin/flatpak", "run", "--command=x", "a b", "c d", "e f"}
	if !slices.Equal(got, want) {
		t.Errorf("tokens %q, want %q", got, want)
	}
	if got := steam.Tokens("", ""); len(got) != 0 {
		t.Errorf("empty command: %q", got)
	}
}
