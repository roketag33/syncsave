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

// E07-REQ-16: a Device name is 1 to 64 printable runes, trimmed. Follow-up
// review: no invisible format character, no line separator, and at least
// one visible character, so that no name shows empty or reorders the text.
func TestCleanDeviceName(t *testing.T) {
	// u writes code points, so that no invisible character hides in the
	// source.
	u := func(cps ...rune) string { return string(cps) }
	const (
		zeroWidthSpace = 0x200B
		rtlOverride    = 0x202E
		hangulFiller   = 0x3164
		blankBraille   = 0x2800
	)
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		// Format characters (Cf), alone or inside a name.
		{"P" + u(zeroWidthSpace) + "C", "", false},
		{"Deck" + u(rtlOverride) + "gnp.exe", "", false},
		{u(zeroWidthSpace), "", false},
		{u(0x200D, 0x2060, 0xFEFF), "", false}, // joiner, word joiner, BOM
		{"PC" + u(0x00AD), "", false},          // soft hyphen
		{u(0x061C), "", false},                 // Arabic letter mark
		// Line and paragraph separators.
		{"PC" + u(0x2028) + "bis", "", false},
		{"PC" + u(0x2029) + "bis", "", false},
		// Nothing visible: marks alone, blank letters, alone or between
		// spaces.
		{u(0x0301, 0x0301), "", false}, // combining acute accents
		{u(hangulFiller), "", false},
		{u(0x115F, 0x1160), "", false}, // Hangul choseong and jungseong fillers
		{u(0xFFA0), "", false},         // halfwidth Hangul filler
		{u(blankBraille, blankBraille), "", false},
		{" " + u(hangulFiller) + " " + u(blankBraille) + " ", "", false},
		// One visible character is enough; spaces and marks inside stay.
		{u(hangulFiller) + "A", u(hangulFiller) + "A", true},
		{"e" + u(0x0301), "e" + u(0x0301), true},
		{"PC" + u(0x00A0) + "bis", "PC" + u(0x00A0) + "bis", true}, // no-break space inside
		{"7", "7", true},
		{"#", "#", true},
		{u(0x1F3AE), u(0x1F3AE), true}, // video game symbol
		{"スチームデック", "スチームデック", true},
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
