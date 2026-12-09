package adapters

import (
	"strings"
	"testing"
)

// Invented names; the TitleIDs are those of internal/synthtest.
const (
	titleA = "0400000000AB1000"
	titleB = "0400000000CD2000"
)

// E03-REQ-29, INV-2: game_names is checked by the Core and by the schema.
func TestGameNames(t *testing.T) {
	sch := compileSchema(t)

	valid := mutate(t, func(m map[string]any) {
		m["game_names"] = map[string]any{
			KeyFamilySwitchTitleID: map[string]any{titleA: "  Invented Quest  ", titleB: "Synthetic Kart"},
		}
	})
	c, err := Parse(valid)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := validateAgainstSchema(t, sch, valid); err != nil {
		t.Fatalf("valid names do not match the schema: %v", err)
	}
	if name, ok := c.Name(KeyFamilySwitchTitleID, titleA); !ok || name != "Invented Quest" {
		t.Errorf("Name(titleA) = %q, %v", name, ok)
	}
	if name, ok := c.Name(KeyFamilySwitchTitleID, "0400000000EF3000"); ok || name != "" {
		t.Errorf("Name(unknown) = %q, %v", name, ok)
	}
	if name, ok := c.Name("other-family", titleA); ok || name != "" {
		t.Errorf("Name(other family) = %q, %v", name, ok)
	}
	var none *Catalog
	if _, ok := none.Name(KeyFamilySwitchTitleID, titleA); ok {
		t.Error("a nil catalogue must name nothing")
	}

	cases := map[string]any{
		"unknown family": map[string]any{"serial": map[string]any{titleA: "Invented Quest"}},
		"lower-case id":  map[string]any{KeyFamilySwitchTitleID: map[string]any{strings.ToLower(titleA): "Invented Quest"}},
		"short id":       map[string]any{KeyFamilySwitchTitleID: map[string]any{"0400": "Invented Quest"}},
		"empty name":     map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: ""}},
		"spaces only":    map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: "   "}},
		"too long":       map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: strings.Repeat("é", MaxGameNameRunes+1)}},
		"control":        map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: "Invented\tQuest"}},
		"not a map":      []any{"Invented Quest"},
	}
	for name, names := range cases {
		data := mutate(t, func(m map[string]any) { m["game_names"] = names })
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// The schema refuses what it can express.
	for _, name := range []string{"unknown family", "lower-case id", "short id", "empty name", "too long", "not a map"} {
		data := mutate(t, func(m map[string]any) { m["game_names"] = cases[name] })
		if err := validateAgainstSchema(t, sch, data); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}

	longest := mutate(t, func(m map[string]any) {
		m["game_names"] = map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: strings.Repeat("é", MaxGameNameRunes)}}
	})
	if _, err := Parse(longest); err != nil {
		t.Errorf("a name of %d characters: %v", MaxGameNameRunes, err)
	}
}

// The embedded catalogue names no Game: names arrive by a signed catalogue.
func TestEmbeddedCatalogNamesNoGame(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.GameNames) != 0 {
		t.Errorf("embedded game_names = %v, want none", c.GameNames)
	}
}

// INV-2, AD-09: a name of the catalogue that holds an invisible character
// (zero width space, right-to-left override, byte order mark, line or
// paragraph separator inside), or no visible one, makes Parse refuse the
// catalogue; the schema cannot express it.
func TestGameNamesRefuseInvisibleCharacters(t *testing.T) {
	zwsp, rlo, bom, ls := string(rune(0x200B)), string(rune(0x202E)), string(rune(0xFEFF)), string(rune(0x2028))
	for label, name := range map[string]string{
		"zero width space": "Invented" + zwsp + "Quest",
		"right-to-left":    "Invented " + rlo + "tseuQ",
		"byte order mark":  bom + "Invented Quest",
		"line separator":   "Invented" + ls + "Quest",
		"paragraph":        "Invented" + string(rune(0x2029)) + "Quest",
		"only invisible":   zwsp + bom,
	} {
		if ValidGameName(name) {
			t.Errorf("ValidGameName, %s: accepted", label)
		}
		data := mutate(t, func(m map[string]any) {
			m["game_names"] = map[string]any{KeyFamilySwitchTitleID: map[string]any{titleA: name}}
		})
		if _, err := Parse(data); err == nil {
			t.Errorf("Parse, %s: expected an error", label)
		}
	}
	for _, name := range []string{"Invented Quest", "Quête inventée", "合成カート", " ★ "} {
		if !ValidGameName(name) {
			t.Errorf("ValidGameName(%q) = false", name)
		}
	}
}
