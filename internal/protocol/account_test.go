package protocol_test

import (
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// E07-REQ-05: the alphabet has 31 signs and none of 0, O, 1, I, L.
func TestPairingAlphabet(t *testing.T) {
	if n := len(protocol.PairingAlphabet); n != 31 {
		t.Errorf("alphabet of %d signs, want 31", n)
	}
	for _, c := range "0O1IL" {
		if strings.ContainsRune(protocol.PairingAlphabet, c) {
			t.Errorf("alphabet holds %q", c)
		}
	}
	seen := map[rune]bool{}
	for _, c := range protocol.PairingAlphabet {
		if seen[c] {
			t.Errorf("alphabet holds %q twice", c)
		}
		seen[c] = true
	}
}

func TestFormatAndNormalizePairingCode(t *testing.T) {
	if got := protocol.FormatPairingCode("ABCD2345"); got != "ABCD-2345" {
		t.Errorf("FormatPairingCode = %q", got)
	}
	cases := []struct {
		typed string
		want  string
		ok    bool
	}{
		{"ABCD-2345", "ABCD2345", true},
		{"abcd 2345", "ABCD2345", true},
		{" ab-cd-23-45 ", "ABCD2345", true},
		{"ABCD2345", "ABCD2345", true},
		{"ABCD-234", "", false},
		{"ABCD-23456", "", false},
		{"ABCD-2340", "", false}, // 0
		{"ABCO-2345", "", false}, // O
		{"ABCD-2341", "", false}, // 1
		{"ABCI-2345", "", false}, // I
		{"ABCL-2345", "", false}, // L
		{"ABCD_2345", "", false},
		{"ÀBCD-2345", "", false},
		{"", "", false},
		{strings.Repeat("A", 1000), "", false},
	}
	for _, c := range cases {
		got, ok := protocol.NormalizePairingCode(c.typed)
		if got != c.want || ok != c.ok {
			t.Errorf("NormalizePairingCode(%q) = %q, %v; want %q, %v", c.typed, got, ok, c.want, c.ok)
		}
	}
}

// E07-REQ-16: a Device name is 1 to 64 printable runes, trimmed.
func TestCleanDeviceName(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"Portable", "Portable", true},
		{"  Steam Deck  ", "Steam Deck", true},
		{"Écran du salon", "Écran du salon", true},
		{strings.Repeat("é", 64), strings.Repeat("é", 64), true},
		{strings.Repeat("é", 65), "", false},
		{"", "", false},
		{"   ", "", false},
		{"PC\nbis", "", false},
		{"PC\x00", "", false},
		{"P\u0085C", "", false},
		{"P​C", "P​C", true}, // a format character, not a control one
		{"\xff\xfe", "", false},
	}
	for _, c := range cases {
		got, ok := protocol.CleanDeviceName(c.name)
		if got != c.want || ok != c.ok {
			t.Errorf("CleanDeviceName(%q) = %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestValidDeviceType(t *testing.T) {
	for in, want := range map[string]string{"": "pc", "pc": "pc", "steam_deck": "steam_deck", "handheld": "handheld", "android": "android"} {
		if got, ok := protocol.ValidDeviceType(in); !ok || got != want {
			t.Errorf("ValidDeviceType(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"web", "PC", "console", "steam-deck"} {
		if _, ok := protocol.ValidDeviceType(in); ok {
			t.Errorf("ValidDeviceType(%q) accepted", in)
		}
	}
}
