package adapters

import (
	"slices"
	"strings"
	"testing"
)

// E03-REQ-48, INV-14, story 3.6: the six embedded Adapters of Dolphin, PCSX2
// and PPSSPP, their keys, their default roots and the name of their file in
// a Version.
func TestEmbeddedDiscEmulators(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id, system, family, key, strategy, slot, layout, versionFile string
		stability                                                    int
	}{
		{"dolphin-gc", "gc", "gc-gci", KeyFamilyDiscSerial, StrategyDolphinGCI, "save", "GC", "save.gci", 5},
		{"dolphin-gc-card", "gc", "gc-raw-card", KeyFamilyMemoryCard, StrategyMemoryCardFile, "card", "GC", "card.raw", 10},
		{"dolphin-wii", "wii", "wii-save-data", KeyFamilyDiscSerial, StrategyTitleFolder, "save", "Wii/title/00010000/{title_id}/data", "", 5},
		{"pcsx2", "ps2", "ps2-memcard-file", KeyFamilyMemoryCard, StrategyMemoryCardFile, "card", "memcards", "card.ps2", 10},
		{"pcsx2-folder", "ps2", "ps2-memcard-folder", KeyFamilyMemoryCard, StrategyTitleFolder, "card", "memcards/{title_id}", "", 10},
		{"ppsspp", "psp", "psp-savedata", KeyFamilyDiscSerial, StrategyTitleFolder, "save", "PSP/SAVEDATA/{title_id}", "", 5},
	}
	for _, w := range cases {
		a, ok := c.Lookup(w.id)
		if !ok {
			t.Fatalf("%s missing", w.id)
		}
		if a.System != w.system || a.FormatFamily != w.family || a.KeyFamily != w.key || a.TranslationStrategy != w.strategy || a.Slot != w.slot {
			t.Errorf("%s: (%s, %s, %s, %s, %s)", w.id, a.System, a.FormatFamily, a.KeyFamily, a.TranslationStrategy, a.Slot)
		}
		if a.SaveLayout != w.layout || a.StabilitySeconds != w.stability {
			t.Errorf("%s: layout %q, stability %d", w.id, a.SaveLayout, a.StabilitySeconds)
		}
		if got := a.VersionFile(); got != w.versionFile {
			t.Errorf("%s: VersionFile = %q, want %q", w.id, got, w.versionFile)
		}
		if a.SavesInFiles() != (w.versionFile != "") {
			t.Errorf("%s: SavesInFiles = %v", w.id, a.SavesInFiles())
		}
		if !a.MatchProfile(DeviceProfile) || a.MatchProfile("retroarch") {
			t.Errorf("%s: the profile pattern must accept %q alone", w.id, DeviceProfile)
		}
		if len(a.RootTemplates("windows")) == 0 || len(a.RootTemplates("linux")) < 3 {
			t.Errorf("%s: roots %v", w.id, a.Roots)
		}
		if len(a.Processes["windows"]) == 0 || len(a.Processes["linux"]) == 0 {
			t.Errorf("%s: processes %v", w.id, a.Processes)
		}
	}
	dolphin, _ := c.Lookup("dolphin-gc")
	if got := dolphin.RootTemplates("windows")[0]; got != "{APPDATA}/Dolphin Emulator" {
		t.Errorf("dolphin windows root %q", got)
	}
	if !slices.Contains(dolphin.RootTemplates("linux"), "{HOME}/.var/app/org.DolphinEmu.dolphin-emu/data/dolphin-emu") {
		t.Errorf("dolphin has no Flatpak root: %v", dolphin.RootTemplates("linux"))
	}
	// The canonical ids: serials in upper case, cards as named.
	ppsspp, _ := c.Lookup("ppsspp")
	if got := ppsspp.CanonicalTitle("ULUS10041data00"); got != "ULUS10041DATA00" {
		t.Errorf("ppsspp CanonicalTitle = %q", got)
	}
	if !ppsspp.MatchTitle("ULUS10041DATA00") || !ppsspp.MatchTitle("NPJH50465") || ppsspp.MatchTitle("ULUS1004") {
		t.Error("the title pattern of ppsspp does not behave")
	}
	wii, _ := c.Lookup("dolphin-wii")
	if got := wii.CanonicalTitle("524d4745"); got != "524D4745" || !wii.MatchTitle("524d4745") || wii.MatchTitle("524D4745") {
		t.Errorf("dolphin-wii: CanonicalTitle %q", got)
	}
	pcsx2, _ := c.Lookup("pcsx2")
	if got := pcsx2.CanonicalTitle("Mcd001.ps2"); got != "Mcd001.ps2" || !pcsx2.MatchTitle("Mcd001.ps2") || pcsx2.MatchTitle("Mcd001.raw") {
		t.Errorf("pcsx2: CanonicalTitle %q", got)
	}
	card, _ := c.Lookup("dolphin-gc-card")
	if !card.MatchTitle("MemoryCardA.USA.raw") || !card.MatchTitle("MemoryCardB.JAP.raw") || card.MatchTitle("MemoryCardC.USA.raw") {
		t.Error("the title pattern of dolphin-gc-card does not behave")
	}
	// The Adapters of save folders and RetroArch keep their shape.
	if eden, _ := c.Lookup("eden"); eden.VersionFile() != "" || eden.SavesInFiles() {
		t.Error("eden has save folders")
	}
	if ra, _ := c.Lookup("retroarch"); ra.VersionFile() != "save.srm" || !ra.SavesInFiles() {
		t.Error("retroarch has save files named save.srm")
	}
}

// E03-REQ-52, INV-2, AD-10, story 3.6: the Core refuses an Adapter of the
// new strategies that pairs them with another key family, has a layout of
// another shape or reaching the deny list, or patterns against the rules of
// its strategy; the schema refuses what it can express.
func TestParseRejectsDiscMistakes(t *testing.T) {
	of := func(id string) func(m map[string]any) map[string]any {
		return func(m map[string]any) map[string]any { return adapterOf(t, m, id) }
	}
	ppsspp, wii, pcsx2, folder, gci, card := of("ppsspp"), of("dolphin-wii"), of("pcsx2"), of("pcsx2-folder"), of("dolphin-gc"), of("dolphin-gc-card")
	cases := map[string]func(m map[string]any){
		// Families and strategies go together.
		"disc-serial on eden":           func(m map[string]any) { of("eden")(m)["key_family"] = KeyFamilyDiscSerial },
		"memory-card on ryujinx":        func(m map[string]any) { of("ryujinx")(m)["key_family"] = KeyFamilyMemoryCard },
		"switch family on title_folder": func(m map[string]any) { ppsspp(m)["key_family"] = KeyFamilySwitchTitleID },
		"rom-hash on title_folder":      func(m map[string]any) { ppsspp(m)["key_family"] = KeyFamilyROMHash },
		"disc-serial on card file":      func(m map[string]any) { pcsx2(m)["key_family"] = KeyFamilyDiscSerial },
		"memory-card on gci":            func(m map[string]any) { gci(m)["key_family"] = KeyFamilyMemoryCard },
		"profile pattern without device": func(m map[string]any) {
			ppsspp(m)["profile_pattern"] = "^[0-9a-f]{32}$"
		},
		// title_folder: {title_id} once, alone.
		"profile in title_folder":  func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/{profile}/{title_id}" },
		"title twice":              func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/{title_id}/{title_id}" },
		"no title":                 func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/SAVEDATA" },
		"title in a name":          func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/SAVEDATA/x{title_id}" },
		"save data id":             func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/{save_data_id}/{title_id}" },
		"layout bios":              func(m map[string]any) { ppsspp(m)["save_layout"] = "bios/{title_id}" },
		"layout Wii/sys":           func(m map[string]any) { wii(m)["save_layout"] = "Wii/sys/{title_id}" },
		"layout system titles":     func(m map[string]any) { wii(m)["save_layout"] = "Wii/title/00000001/{title_id}" },
		"layout title as a system": func(m map[string]any) { wii(m)["save_layout"] = "Wii/title/{title_id}/data" },
		"layout flash0":            func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/flash0/{title_id}" },
		"layout StateSaves":        func(m map[string]any) { wii(m)["save_layout"] = "StateSaves/{title_id}" },
		"layout PPSSPP_STATE":      func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/PPSSPP_STATE/{title_id}" },
		"layout keys":              func(m map[string]any) { ppsspp(m)["save_layout"] = "keys/{title_id}" },
		"layout parent":            func(m map[string]any) { ppsspp(m)["save_layout"] = "../{title_id}" },
		"layout absolute":          func(m map[string]any) { ppsspp(m)["save_layout"] = "/PSP/{title_id}" },
		"alt layout on title":      func(m map[string]any) { ppsspp(m)["alt_save_layout"] = "PSP/{title_id}" },
		"core names on title":      func(m map[string]any) { ppsspp(m)["core_names"] = []any{"PPSSPP"} },
		"title pattern takes bios": func(m map[string]any) {
			folder(m)["title_pattern"] = "^[a-z0-9]{1,8}$"
			folder(m)["save_layout"] = "{title_id}"
		},
		"root through bios": func(m map[string]any) { pcsx2(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/PCSX2/bios"}} },
		"root through sstates": func(m map[string]any) {
			folder(m)["roots"] = map[string]any{"linux": []any{"{HOME}/.config/PCSX2/sstates"}}
		},
		"root ending in wii, sys": func(m map[string]any) {
			wii(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/Dolphin/Wii"}}
			wii(m)["save_layout"] = "sys/{title_id}"
		},
		"title pattern takes ticket": func(m map[string]any) {
			wii(m)["title_pattern"] = "^(ticket|[0-9a-f]{8})$"
			wii(m)["save_layout"] = "Wii/{title_id}"
		},
		"title pattern takes hidden titles": func(m map[string]any) {
			wii(m)["save_layout"] = "Wii/title/{title_id}/x/data"
		},
		"save pattern state folder": func(m map[string]any) { ppsspp(m)["save_patterns"] = []any{"PPSSPP_STATE/**"} },
		// memory_card_file: a folder, one pattern of one segment.
		"card layout placeholder":   func(m map[string]any) { pcsx2(m)["save_layout"] = "memcards/{title_id}" },
		"card layout bios":          func(m map[string]any) { pcsx2(m)["save_layout"] = "bios" },
		"card pattern **":           func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"**"} },
		"card pattern in a folder":  func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"a/*.ps2"} },
		"card two patterns":         func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"*.ps2", "*.mcd"} },
		"card pattern no extension": func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"Mcd*"} },
		"card pattern upper ext":    func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"*.PS2"} },
		"card pattern denied ext":   func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"*.p2s"} },
		"card pattern bios ext":     func(m map[string]any) { card(m)["save_patterns"] = []any{"*.rom0"} },
		"card pattern ext glob":     func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"*.ps*"} },
		// dolphin_gci: its own patterns.
		"gci other pattern":       func(m map[string]any) { gci(m)["save_patterns"] = []any{"*.sav"} },
		"gci two patterns":        func(m map[string]any) { gci(m)["save_patterns"] = []any{"*.gci", "*.raw"} },
		"gci other title pattern": func(m map[string]any) { gci(m)["title_pattern"] = "^[0-9A-Z]{4}$" },
		"gci layout placeholder":  func(m map[string]any) { gci(m)["save_layout"] = "GC/{title_id}" },
		"gci layout StateSaves":   func(m map[string]any) { gci(m)["save_layout"] = "StateSaves" },
		// A group of compatible families whose Versions differ.
		"group card file and card folder": func(m map[string]any) {
			m["compatible_format_families"] = append(m["compatible_format_families"].([]any), []any{"ps2-memcard-file", "ps2-memcard-folder"})
		},
		"group card.ps2 and card.raw": func(m map[string]any) {
			m["compatible_format_families"] = append(m["compatible_format_families"].([]any), []any{"ps2-memcard-file", "gc-raw-card"})
		},
		"group gci and save.srm": func(m map[string]any) {
			m["compatible_format_families"] = append(m["compatible_format_families"].([]any), []any{"gc-gci", "retroarch-mgba"})
		},
	}
	for name, change := range cases {
		_, err := Parse(mutate(t, change))
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if strings.HasPrefix(name, "card layout placeholder") && strings.Contains(err.Error(), StrategyRetroArchROM) {
			t.Errorf("%s: error %v names another strategy", name, err)
		}
		if strings.HasPrefix(name, "group") && !strings.Contains(err.Error(), "mixes") {
			t.Errorf("%s: error %v does not tell the group mixes Versions", name, err)
		}
	}
	sch := compileSchema(t)
	for _, name := range []string{
		"disc-serial on eden", "memory-card on ryujinx", "switch family on title_folder", "rom-hash on title_folder",
		"disc-serial on card file", "memory-card on gci", "profile in title_folder", "no title", "title in a name",
		"layout absolute", "alt layout on title", "core names on title", "card layout placeholder", "card pattern **",
		"card pattern in a folder", "card two patterns", "card pattern no extension", "card pattern upper ext",
		"gci other pattern", "gci two patterns", "gci other title pattern", "gci layout placeholder",
	} {
		if err := validateAgainstSchema(t, sch, mutate(t, cases[name])); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}
	allowed := map[string]func(m map[string]any){
		"title first":       func(m map[string]any) { ppsspp(m)["save_layout"] = "{title_id}" },
		"title not last":    func(m map[string]any) { ppsspp(m)["save_layout"] = "PSP/SAVEDATA/{title_id}/x" },
		"card pattern name": func(m map[string]any) { pcsx2(m)["save_patterns"] = []any{"Mcd*.ps2"} },
		"device or other":   func(m map[string]any) { ppsspp(m)["profile_pattern"] = "^(device|other)$" },
		"group of cards of one file": func(m map[string]any) {
			other := map[string]any{}
			for k, v := range pcsx2(m) {
				other[k] = v
			}
			other["id"], other["format_family"] = "pcsx2-other", "ps2-memcard-other"
			m["adapters"] = append(m["adapters"].([]any), other)
			m["compatible_format_families"] = append(m["compatible_format_families"].([]any), []any{"ps2-memcard-file", "ps2-memcard-other"})
		},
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

// Story 3.6: game_names takes disc-serial ids in upper case; a memory card
// names no Game.
func TestGameNamesOfDiscSerials(t *testing.T) {
	sch := compileSchema(t)
	ok := mutate(t, func(m map[string]any) {
		m["game_names"] = map[string]any{KeyFamilyDiscSerial: map[string]any{"ULUS10041DATA00": "Synthetic Quest", "GALE01": "Synthetic Melee"}}
	})
	c, err := Parse(ok)
	if err != nil {
		t.Fatalf("disc-serial names: %v", err)
	}
	if err := validateAgainstSchema(t, sch, ok); err != nil {
		t.Errorf("the schema refuses disc-serial names: %v", err)
	}
	if name, found := c.Name(KeyFamilyDiscSerial, "GALE01"); !found || name != "Synthetic Melee" {
		t.Errorf("Name = %q, %v", name, found)
	}
	for name, names := range map[string]map[string]any{
		"memory-card": {KeyFamilyMemoryCard: map[string]any{"Mcd001.ps2": "Card"}},
		"lower case":  {KeyFamilyDiscSerial: map[string]any{"ulus10041": "Synthetic Quest"}},
	} {
		data := mutate(t, func(m map[string]any) { m["game_names"] = names })
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: Parse must refuse it", name)
		}
		if err := validateAgainstSchema(t, sch, data); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}
}
