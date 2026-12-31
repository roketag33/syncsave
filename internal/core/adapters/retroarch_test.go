package adapters

import (
	"slices"
	"testing"
)

// adapterOf returns the decoded Adapter of a catalogue map by its id.
func adapterOf(t *testing.T, m map[string]any, id string) map[string]any {
	t.Helper()
	for _, a := range m["adapters"].([]any) {
		if am := a.(map[string]any); am["id"] == id {
			return am
		}
	}
	t.Fatalf("adapter %q not in the catalogue", id)
	return nil
}

// E03-REQ-37, E03-REQ-38, AD-10: one Adapter per RetroArch core, after the
// Adapters of the catalogue in use, then the generic Adapter.
func TestEmbeddedRetroArch(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, a := range c.Adapters {
		ids = append(ids, a.ID)
	}
	wantIDs := []string{
		"eden", "lichii",
		"retroarch-snes9x", "retroarch-bsnes", "retroarch-fceumm", "retroarch-nestopia",
		"retroarch-mgba", "retroarch-gambatte", "retroarch-genesis-plus-gx", "retroarch",
		// The fork of Ryujinx of story 3.2 comes after them.
		"ryujinx",
		// The emulators of disc systems of story 3.6 come last.
		"dolphin-gc", "dolphin-gc-card", "dolphin-wii", "pcsx2", "pcsx2-folder", "ppsspp",
		// The ports of story 3.4 come after them.
		"ship-of-harkinian", "2-ship-2-harkinian", "zelda64recomp",
		// The Nintendo DS of story 3.7 comes last.
		"melonds", "retroarch-melondsds", "retroarch-melonds",
	}
	// The emulators of the end of 2026 come after them (more_test.go).
	if len(ids) < len(wantIDs) || !slices.Equal(ids[:len(wantIDs)], wantIDs) {
		t.Fatalf("adapters %v, want %v first", ids, wantIDs)
	}
	cases := []struct {
		id, system, family, rule string
		cores, exts              []string
	}{
		{"retroarch-snes9x", "snes", "retroarch-snes9x", "snes", []string{"Snes9x"}, []string{".sfc", ".smc"}},
		{"retroarch-bsnes", "snes", "retroarch-bsnes", "snes", []string{"bsnes"}, []string{".sfc", ".smc"}},
		{"retroarch-fceumm", "nes", "retroarch-fceumm", "nes", []string{"FCEUmm"}, []string{".nes", ".fds"}},
		{"retroarch-nestopia", "nes", "retroarch-nestopia", "nes", []string{"Nestopia"}, []string{".nes", ".fds"}},
		{"retroarch-mgba", "gba", "retroarch-mgba", "plain", []string{"mGBA"}, []string{".gba"}},
		{"retroarch-gambatte", "gb", "retroarch-gambatte", "plain", []string{"Gambatte"}, []string{".gb", ".gbc"}},
		{"retroarch-genesis-plus-gx", "md", "retroarch-genesis-plus-gx", "plain", []string{"Genesis Plus GX"}, []string{".md", ".gen", ".smd", ".sms", ".gg"}},
		{"retroarch", "retroarch", "retroarch-unknown", "plain", nil, nil},
	}
	for _, w := range cases {
		a, ok := c.Lookup(w.id)
		if !ok {
			t.Fatalf("%s missing", w.id)
		}
		if a.System != w.system || a.FormatFamily != w.family || a.Slot != "battery" || a.ROMHash != w.rule {
			t.Errorf("%s: (%s, %s, %s), rule %q", w.id, a.System, a.FormatFamily, a.Slot, a.ROMHash)
		}
		if a.KeyFamily != KeyFamilyROMHash || a.TranslationStrategy != StrategyRetroArchROM {
			t.Errorf("%s: key family %q, strategy %q", w.id, a.KeyFamily, a.TranslationStrategy)
		}
		if !slices.Equal(a.CoreNames, w.cores) || !slices.Equal(a.ROMExtensions, w.exts) {
			t.Errorf("%s: cores %v, extensions %v", w.id, a.CoreNames, a.ROMExtensions)
		}
		if a.UnknownCores() != (len(w.cores) == 0) {
			t.Errorf("%s: UnknownCores = %v", w.id, a.UnknownCores())
		}
		if a.SaveLayout != "saves" || !slices.Equal(a.SavePatterns, []string{RetroArchSavePattern}) || a.TitlePattern != RetroArchTitlePattern {
			t.Errorf("%s: layout %q, patterns %v, title %q", w.id, a.SaveLayout, a.SavePatterns, a.TitlePattern)
		}
		if !a.MatchProfile(RetroArchProfile) || a.MatchProfile("0123456789ABCDEF0123456789ABCDEF") {
			t.Errorf("%s: the profile pattern must accept %q only", w.id, RetroArchProfile)
		}
		if !a.MatchTitle("900150983cd24fb0d6963f7d28e17f72") || !a.MatchTitle("invented-game-usa") || a.MatchTitle("a/b") {
			t.Errorf("%s: title pattern does not behave", w.id)
		}
		if got := a.CanonicalTitle("900150983CD24FB0D6963F7D28E17F72"); got != "900150983cd24fb0d6963f7d28e17f72" {
			t.Errorf("%s: CanonicalTitle = %q", w.id, got)
		}
		if len(a.RootTemplates("windows")) != 2 || len(a.RootTemplates("linux")) != 3 {
			t.Errorf("%s: roots %v", w.id, a.Roots)
		}
	}
	snes, _ := c.Lookup("retroarch-snes9x")
	if !snes.HasCore("snes9x") || !snes.HasCore("SNES9X") || snes.HasCore("bsnes") {
		t.Error("HasCore must compare core names without letter case")
	}
	gpgx, _ := c.Lookup("retroarch-genesis-plus-gx")
	if !gpgx.HasCore("genesis_plus_gx") || !gpgx.HasCore("Genesis-Plus-GX") || gpgx.HasCore("GenesisPlusGX") {
		t.Error("HasCore must compare core names with spaces and - read as _")
	}
	eden, _ := c.Lookup("eden")
	if eden.UnknownCores() || eden.HasCore("") {
		t.Error("a Switch Adapter names no RetroArch core")
	}
}

// INV-2, AD-10: the Core refuses what would mix a RetroArch Adapter with
// the other strategies, let a ROM enter a Version or give a core two
// Adapters; the schema refuses what it can express.
func TestParseRejectsRetroArchMistakes(t *testing.T) {
	snes := func(m map[string]any) map[string]any { return adapterOf(t, m, "retroarch-snes9x") }
	cases := map[string]func(m map[string]any){
		"rom extension not denied": func(m map[string]any) { snes(m)["rom_extensions"] = []any{".sfc", ".txt"} },
		"rom extension upper case": func(m map[string]any) { snes(m)["rom_extensions"] = []any{".SFC"} },
		"rom extension twice":      func(m map[string]any) { snes(m)["rom_extensions"] = []any{".sfc", ".sfc"} },
		"unknown rom hash":         func(m map[string]any) { snes(m)["rom_hash"] = "md5" },
		"no rom hash":              func(m map[string]any) { delete(snes(m), "rom_hash") },
		"core names on eden":       func(m map[string]any) { first(m)["core_names"] = []any{"Snes9x2"} },
		"rom extensions on eden":   func(m map[string]any) { first(m)["rom_extensions"] = []any{".sfc"} },
		"rom hash on eden":         func(m map[string]any) { first(m)["rom_hash"] = "plain" },
		"rom-hash family on eden":  func(m map[string]any) { first(m)["key_family"] = KeyFamilyROMHash },
		"switch family on retroarch": func(m map[string]any) {
			snes(m)["key_family"] = KeyFamilySwitchTitleID
		},
		"title pattern":            func(m map[string]any) { snes(m)["title_pattern"] = "^[0-9a-f]{32}$" },
		"save patterns":            func(m map[string]any) { snes(m)["save_patterns"] = []any{"*.srm", "*.state"} },
		"other save pattern":       func(m map[string]any) { snes(m)["save_patterns"] = []any{"*.bin"} },
		"profile pattern":          func(m map[string]any) { snes(m)["profile_pattern"] = "^[0-9A-F]{32}$" },
		"layout with placeholder":  func(m map[string]any) { snes(m)["save_layout"] = "saves/{profile}" },
		"layout keys":              func(m map[string]any) { snes(m)["save_layout"] = "keys" },
		"layout parent":            func(m map[string]any) { snes(m)["save_layout"] = "../saves" },
		"core in two adapters":     func(m map[string]any) { adapterOf(t, m, "retroarch-bsnes")["core_names"] = []any{"SNES9X"} },
		"core twice":               func(m map[string]any) { snes(m)["core_names"] = []any{"Snes9x", "snes9x"} },
		"core twice in two forms":  func(m map[string]any) { snes(m)["core_names"] = []any{"Snes9x", "Snes 9x", "snes_9x"} },
		"same core, two adapters":  func(m map[string]any) { snes(m)["core_names"] = []any{"Snes9x", "genesis_plus_gx"} },
		"two generic adapters":     func(m map[string]any) { delete(snes(m), "core_names") },
		"core name with a slash":   func(m map[string]any) { snes(m)["core_names"] = []any{"Snes/9x"} },
		"core name with a space":   func(m map[string]any) { snes(m)["core_names"] = []any{"Snes9x "} },
		"core folder on deny list": func(m map[string]any) { snes(m)["core_names"] = []any{"keys"} },
	}
	for name, change := range cases {
		if _, err := Parse(mutate(t, change)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	sch := compileSchema(t)
	for _, name := range []string{
		"unknown rom hash", "no rom hash", "core names on eden", "rom extensions on eden", "rom hash on eden",
		"rom-hash family on eden", "switch family on retroarch", "title pattern", "save patterns",
		"other save pattern", "layout with placeholder", "rom extension upper case",
	} {
		if err := validateAgainstSchema(t, sch, mutate(t, cases[name])); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}
	// What stays allowed: another core and extension, a saves folder deeper.
	allowed := map[string]func(m map[string]any){
		"another core":        func(m map[string]any) { snes(m)["core_names"] = []any{"Snes9x", "Snes9x Invented"} },
		"no rom extension":    func(m map[string]any) { delete(snes(m), "rom_extensions") },
		"saves folder deeper": func(m map[string]any) { snes(m)["save_layout"] = "data/saves" },
	}
	for name, change := range allowed {
		data := mutate(t, change)
		if _, err := Parse(data); err != nil {
			t.Errorf("%s: unexpected refusal: %v", name, err)
		}
		if err := validateAgainstSchema(t, sch, data); err != nil {
			t.Errorf("%s: the schema refuses it: %v", name, err)
		}
	}
}

// AD-09: the hash rule of an Adapter is the game id of its Saves; a new
// core added to an Adapter, or a new Adapter at the end, keeps the keys.
func TestKeepsKeysOfRetroArch(t *testing.T) {
	prev, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	parse := func(change func(map[string]any)) *Catalog {
		t.Helper()
		c, err := Parse(mutate(t, change))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	rule := parse(func(m map[string]any) { adapterOf(t, m, "retroarch-snes9x")["rom_hash"] = "plain" })
	if err := rule.KeepsKeysOf(prev); err == nil {
		t.Error("rom_hash changed: expected an error")
	}
	cores := parse(func(m map[string]any) {
		adapterOf(t, m, "retroarch-snes9x")["core_names"] = []any{"Snes9x", "Snes9x Invented"}
	})
	if err := cores.KeepsKeysOf(prev); err != nil {
		t.Errorf("a core added: %v", err)
	}
	// Spelled in another form, the same core is kept.
	spelled := parse(func(m map[string]any) {
		adapterOf(t, m, "retroarch-genesis-plus-gx")["core_names"] = []any{"genesis_plus_gx"}
	})
	if err := spelled.KeepsKeysOf(prev); err != nil {
		t.Errorf("a core spelled in another form: %v", err)
	}
	// A core removed sends its saves to the generic Adapter; a core moved
	// to another Adapter sends them to another format family.
	removed := parse(func(m map[string]any) {
		adapterOf(t, m, "retroarch-fceumm")["core_names"] = []any{"FCEUmm Next"}
	})
	if err := removed.KeepsKeysOf(prev); err == nil {
		t.Error("a core removed: expected an error")
	}
	moved := parse(func(m map[string]any) {
		adapterOf(t, m, "retroarch-fceumm")["core_names"] = []any{"FCEUmm Next"}
		adapterOf(t, m, "retroarch-nestopia")["core_names"] = []any{"Nestopia", "FCEUmm"}
	})
	if err := moved.KeepsKeysOf(prev); err == nil {
		t.Error("a core moved: expected an error")
	}
	// A compatible group dropped renames the Saves of bsnes.
	dropped := parse(func(m map[string]any) {
		m["compatible_format_families"] = []any{[]any{"retroarch-fceumm", "retroarch-nestopia"}}
	})
	if err := dropped.KeepsKeysOf(prev); err == nil {
		t.Error("a group dropped: expected an error")
	}
}
