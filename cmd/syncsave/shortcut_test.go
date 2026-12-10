package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/steamtest"
)

// runLinux runs the CLI as on a Steam Deck whose HOME is home.
func runLinux(t *testing.T, home string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := map[string]string{"HOME": home}
	code := run(args, deps{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		Getenv: func(k string) string { return env[k] }, GOOS: "linux", Context: context.Background(),
		Clock: &instantClock{}, Processes: noEmulator,
	})
	return result{code, stdout.String(), stderr.String()}
}

// E05-REQ-10, E05-REQ-12, E05-REQ-24, AD-03: syncsave shortcut prints the
// emulator of a synthetic Dolphin Flatpak shortcut, linked: false for a
// browser, refuses a game id that is not a number, and leaves the
// shortcuts of Steam as they were.
func TestShortcutCommand(t *testing.T) {
	home := t.TempDir()
	vdf := steamtest.WriteShortcuts(t, home, "123", steamtest.DolphinFlatpak, steamtest.RetroArchEmuDeck, steamtest.Browser)
	before, err := os.ReadFile(vdf)
	if err != nil {
		t.Fatal(err)
	}

	r := runLinux(t, home, "shortcut", steamtest.GameID(steamtest.DolphinFlatpak))
	if r.code != 0 || !strings.Contains(r.stdout, "linked: true") || !strings.Contains(r.stdout, "emulator: dolphin-emu") ||
		!strings.Contains(r.stdout, "dolphin-gc, dolphin-gc-card, dolphin-wii") {
		t.Errorf("Dolphin (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	r = runLinux(t, home, "shortcut", steamtest.GameID(steamtest.RetroArchEmuDeck))
	if r.code != 0 || !strings.Contains(r.stdout, "emulator: retroarch") {
		t.Errorf("RetroArch (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	r = runLinux(t, home, "shortcut", steamtest.GameID(steamtest.Browser))
	if r.code != 0 || !strings.Contains(r.stdout, "linked: false") {
		t.Errorf("browser (code %d): %q %q", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(r.stdout+r.stderr, home) {
		t.Errorf("an output names the HOME: %q %q", r.stdout, r.stderr)
	}
	if r := runLinux(t, home, "shortcut", "not-a-number"); r.code != 1 || !strings.Contains(r.stderr, "decimal") {
		t.Errorf("invalid game id (code %d): %q", r.code, r.stderr)
	}
	for _, args := range [][]string{{"shortcut"}, {"shortcut", "1", "2"}} {
		if r := runLinux(t, home, args...); r.code != 2 {
			t.Errorf("%v: code %d, want 2", args, r.code)
		}
	}
	after, err := os.ReadFile(vdf)
	if err != nil || !bytes.Equal(before, after) {
		t.Errorf("shortcuts.vdf changed (%v)", err)
	}
	if !strings.Contains(usage, "syncsave shortcut <game-id>") {
		t.Error("the help lacks syncsave shortcut")
	}
}
