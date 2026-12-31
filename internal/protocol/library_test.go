package protocol

import (
	"strings"
	"testing"
)

func TestPlaythroughSlot(t *testing.T) {
	const p, q = "aaaaaaaa", "bbbbbbbb"
	cases := []struct{ profile, playthrough, want string }{
		{MainID, MainID, "battery"},
		{"", "", "battery"},
		{MainID, q, "battery_" + q},
		{p, MainID, "battery_" + p},
		{p, q, "battery_" + q},
	}
	for _, tc := range cases {
		got := PlaythroughSlot("battery", tc.profile, tc.playthrough)
		if got != tc.want {
			t.Errorf("PlaythroughSlot(%q, %q) = %q, want %q", tc.profile, tc.playthrough, got, tc.want)
		}
		base, id := SplitSlot(got)
		if base != "battery" || (id == "") != (got == "battery") || got != base && got != base+"_"+id {
			t.Errorf("SplitSlot(%q) = %q, %q", got, base, id)
		}
		if err := (SaveKey{System: "nds", TitleID: "x", FormatFamily: "nds-raw-sram", Slot: got}).Validate(); err != nil {
			t.Errorf("key of %q: %v", got, err)
		}
	}
	longest := strings.Repeat("a", MaxBaseSlot)
	if !ValidBaseSlot(longest) || ValidBaseSlot(longest+"a") || ValidBaseSlot("battery_") || ValidBaseSlot("") {
		t.Error("ValidBaseSlot")
	}
	if got := PlaythroughSlot(longest, MainID, q); !slotPattern.MatchString(got) {
		t.Errorf("%q is no slot", got)
	}
}

func TestLibraryValidate(t *testing.T) {
	key := SaveKey{System: "nds", TitleID: "x", FormatFamily: "nds-raw-sram", Slot: "battery"}
	used := key
	used.Slot = "battery_aaaaaaaa"
	const id = "abcd2345"
	for name, tc := range map[string]struct {
		v  interface{ Validate() error }
		ok bool
	}{
		"profile":            {Profile{ID: id, Name: "Zoé"}, true},
		"main profile":       {Profile{ID: MainID, Name: "Me"}, true},
		"no name":            {Profile{ID: id}, false},
		"spaces":             {Profile{ID: id, Name: " Zoé"}, false},
		"long name":          {Profile{ID: id, Name: strings.Repeat("é", MaxLibraryNameRunes+1)}, false},
		"invisible":          {Profile{ID: id, Name: "a\u200bb"}, false},
		"bad id":             {Profile{ID: "ABCD2345", Name: "x"}, false},
		"playthrough":        {Playthrough{ID: id, ProfileID: MainID, Key: key, Name: "Partie 2"}, true},
		"playthrough's slot": {Playthrough{ID: id, ProfileID: MainID, Key: used, Name: "Partie 2"}, false},
		"no profile":         {Playthrough{ID: id, Key: key, Name: "Partie 2"}, false},
		"active":             {ActivePlaythrough{ProfileID: id, Key: key, PlaythroughID: MainID}, true},
		"active, no choice":  {ActivePlaythrough{ProfileID: id, Key: key}, false},
	} {
		if err := tc.v.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
