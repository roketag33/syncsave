package protocol_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

func TestGameBindingValidate(t *testing.T) {
	valid := protocol.GameBinding{System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid binding: %v", err)
	}
	noName := valid
	noName.Name = ""
	if err := noName.Validate(); err != nil {
		t.Fatalf("binding without a name: %v", err)
	}
	longest := valid
	longest.Name = strings.Repeat("é", protocol.MaxGameNameRunes)
	if err := longest.Validate(); err != nil {
		t.Fatalf("name of %d characters: %v", protocol.MaxGameNameRunes, err)
	}

	cases := map[string]func(b *protocol.GameBinding){
		"empty system":     func(b *protocol.GameBinding) { b.System = "" },
		"upper system":     func(b *protocol.GameBinding) { b.System = "Switch" },
		"long system":      func(b *protocol.GameBinding) { b.System = strings.Repeat("a", 33) },
		"empty ref":        func(b *protocol.GameBinding) { b.Ref = "" },
		"ref with slash":   func(b *protocol.GameBinding) { b.Ref = "a/b" },
		"long ref":         func(b *protocol.GameBinding) { b.Ref = strings.Repeat("A", 65) },
		"empty game id":    func(b *protocol.GameBinding) { b.GameID = "" },
		"game id space":    func(b *protocol.GameBinding) { b.GameID = "A B" },
		"long name":        func(b *protocol.GameBinding) { b.Name = strings.Repeat("é", protocol.MaxGameNameRunes+1) },
		"control in name":  func(b *protocol.GameBinding) { b.Name = "Synthetic\nKart" },
		"name with spaces": func(b *protocol.GameBinding) { b.Name = " Synthetic Kart" },
		"invalid utf-8":    func(b *protocol.GameBinding) { b.Name = "Kart\xff" },
	}
	for name, change := range cases {
		b := valid
		change(&b)
		if err := b.Validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCleanGameName(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"   ", "", true},
		{"  Synthetic Kart ", "Synthetic Kart", true},
		{strings.Repeat("é", protocol.MaxGameNameRunes), strings.Repeat("é", protocol.MaxGameNameRunes), true},
		{strings.Repeat("é", protocol.MaxGameNameRunes+1), "", false},
		{"Synthetic\tKart", "", false},
		{"Kart\xff", "", false},
	}
	for _, tc := range cases {
		got, err := protocol.CleanGameName(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("CleanGameName(%q) = %q, %v; want %q, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestGameBindingRecordJSON(t *testing.T) {
	rec := protocol.GameBindingRecord{
		GameBinding: protocol.GameBinding{System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000", Name: "Synthetic Kart"},
		UpdatedAt:   time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
	}
	data, err := json.Marshal(protocol.GameBindingsResponse{Bindings: []protocol.GameBindingRecord{rec}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"bindings":[{"system":"switch","ref":"0400000000CD2000","game_id":"0400000000CD2000","name":"Synthetic Kart","updated_at":"2026-12-09T10:00:00Z"}]}`
	if string(data) != want {
		t.Errorf("JSON = %s, want %s", data, want)
	}
}

// invisibleNames are names that would show differently from what they hold:
// a zero width space, a right-to-left override, a byte order mark and a
// line separator inside a name, and names made only of them.
func invisibleNames() map[string]string {
	zwsp, rlo, bom, ls := string(rune(0x200B)), string(rune(0x202E)), string(rune(0xFEFF)), string(rune(0x2028))
	return map[string]string{
		"zero width space":   "Synthetic" + zwsp + "Kart",
		"right-to-left":      "Synthetic " + rlo + "traK",
		"byte order mark":    bom + "Synthetic Kart",
		"line separator":     "Synthetic" + ls + "Kart",
		"only zero width":    zwsp + zwsp,
		"only format":        rlo + bom,
		"paragraph inside":   "Synthetic" + string(rune(0x2029)) + "Kart",
		"zero width at ends": zwsp + "Synthetic Kart" + zwsp,
	}
}

// A name that holds an invisible character, or no visible one, is refused
// by the Service and by the Daemon alike.
func TestGameNameRefusesInvisibleCharacters(t *testing.T) {
	valid := protocol.GameBinding{System: "switch", Ref: "0400000000CD2000", GameID: "0400000000CD2000"}
	for label, name := range invisibleNames() {
		b := valid
		b.Name = name
		if err := b.Validate(); err == nil {
			t.Errorf("Validate, %s: expected an error", label)
		}
		if got, err := protocol.CleanGameName(name); err == nil {
			t.Errorf("CleanGameName, %s: %q accepted", label, got)
		}
	}
	for _, r := range []rune{0x200B, 0x202E, 0xFEFF, 0x2028, 0x2029, 0x0007} {
		if !protocol.InvisibleInGameName(r) {
			t.Errorf("InvisibleInGameName(%U) = false", r)
		}
	}
	// Visible names of other scripts and symbols stay valid.
	for _, name := range []string{"Synthetic Kart", "Jeu inventé", "Juego ñ", "合成カート", "Kart 2: ★"} {
		b := valid
		b.Name = name
		if err := b.Validate(); err != nil {
			t.Errorf("Validate(%q): %v", name, err)
		}
		if got, err := protocol.CleanGameName(" " + name + " "); err != nil || got != name {
			t.Errorf("CleanGameName(%q) = %q, %v", name, got, err)
		}
	}
	// A line separator at both ends is a space: it is dropped.
	if got, err := protocol.CleanGameName(string(rune(0x2028)) + "Kart"); err != nil || got != "Kart" {
		t.Errorf("CleanGameName with a line separator at the start = %q, %v; want Kart", got, err)
	}
}
