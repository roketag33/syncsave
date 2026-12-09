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
