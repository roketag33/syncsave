package adapters

import (
	"slices"
	"testing"
)

// E03-REQ-58, E03-REQ-59, AD-10: melonDS and its two RetroArch cores share
// one system, one format family and one hash rule, so that a game is one
// Save; each keeps the extension it writes.
func TestEmbeddedNintendoDS(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for id, pattern := range map[string]string{"melonds": "*.sav", "retroarch-melondsds": "*.srm", "retroarch-melonds": "*.sav"} {
		a, ok := c.Lookup(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if a.System != "nds" || a.FormatFamily != "nds-raw-sram" || a.Slot != "battery" || a.ROMHash != "nds" ||
			a.KeyFamily != KeyFamilyROMHash || a.VersionFile() != "save.srm" ||
			!slices.Equal(a.ROMExtensions, []string{".nds"}) || !slices.Equal(a.SavePatterns, []string{pattern}) {
			t.Errorf("%s: %+v", id, a)
		}
	}
	ds, _ := c.Lookup("retroarch-melondsds")
	legacy, _ := c.Lookup("retroarch-melonds")
	for _, core := range []string{"melonDS DS", "melondsds"} {
		if !ds.HasCore(core) || legacy.HasCore(core) {
			t.Errorf("core %q: %v, %v", core, ds.HasCore(core), legacy.HasCore(core))
		}
	}
	if !legacy.HasCore("melonds") || ds.HasCore("melonDS") {
		t.Error("the core melonDS belongs to retroarch-melonds")
	}
}

// INV-2: what a melonds_sav Adapter must not declare; the schema refuses it
// too when it can express it.
func TestParseRejectsMelonDSMistakes(t *testing.T) {
	melon := func(m map[string]any) map[string]any { return adapterOf(t, m, "melonds") }
	cases := map[string]func(m map[string]any){
		"key family":        func(m map[string]any) { melon(m)["key_family"] = KeyFamilyDiscSerial },
		"layout":            func(m map[string]any) { melon(m)["save_layout"] = "saves" },
		"save pattern":      func(m map[string]any) { melon(m)["save_patterns"] = []any{"*"} },
		"title pattern":     func(m map[string]any) { melon(m)["title_pattern"] = "^.*$" },
		"unknown rule":      func(m map[string]any) { melon(m)["rom_hash"] = "n64" },
		"no rule":           func(m map[string]any) { delete(melon(m), "rom_hash") },
		"no ROM extension":  func(m map[string]any) { delete(melon(m), "rom_extensions") },
		"core names":        func(m map[string]any) { melon(m)["core_names"] = []any{"melonDS X"} },
		"profile":           func(m map[string]any) { melon(m)["profile_pattern"] = "^x$" },
		"ROM not denied":    func(m map[string]any) { melon(m)["rom_extensions"] = []any{".sav"} },
		"generic with .sav": func(m map[string]any) { adapterOf(t, m, "retroarch")["save_patterns"] = []any{"*.sav"} },
	}
	inCore := []string{"profile", "ROM not denied", "generic with .sav"}
	sch := compileSchema(t)
	for name, change := range cases {
		data := mutate(t, change)
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if err := validateAgainstSchema(t, sch, data); (err == nil) != slices.Contains(inCore, name) {
			t.Errorf("%s: schema: %v", name, err)
		}
	}
}
