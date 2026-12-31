package adapters

import (
	"slices"
	"strings"
	"testing"
)

// E03-REQ-53, E03-REQ-54, INV-14, story 3.4: the three embedded ports, the
// Game each one declares, their keys, their default roots and their save
// patterns; Eden and Lichii gain their Linux roots.
func TestEmbeddedPorts(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id, family, gameID, name, layout, pattern, flatpak string
	}{
		{"ship-of-harkinian", "n64-soh-save", "SOH", "The Legend of Zelda: Ocarina of Time (Ship of Harkinian)", "Save", "*.sav",
			"{HOME}/.var/app/com.shipofharkinian.ShipOfHarkinian/data/soh"},
		{"2-ship-2-harkinian", "n64-2s2h-save", "2S2H", "The Legend of Zelda: Majora's Mask (2 Ship 2 Harkinian)", "saves", "*.sav",
			"{HOME}/.var/app/io.github.harbourmasters.2s2h/data/2s2h"},
		{"zelda64recomp", "n64-zelda64recomp-save", "ZELDA64RECOMP", "The Legend of Zelda: Majora's Mask (Zelda64Recomp)", "saves", "*.bin",
			"{HOME}/.var/app/io.github.zelda64recomp.zelda64recomp/config/Zelda64Recompiled"},
	}
	for _, w := range cases {
		a, ok := c.Lookup(w.id)
		if !ok {
			t.Fatalf("%s missing", w.id)
		}
		if a.System != "n64" || a.FormatFamily != w.family || a.KeyFamily != KeyFamilyPort || a.TranslationStrategy != StrategyPortFolder || a.Slot != "save" {
			t.Errorf("%s: (%s, %s, %s, %s, %s)", w.id, a.System, a.FormatFamily, a.KeyFamily, a.TranslationStrategy, a.Slot)
		}
		if a.GameID != w.gameID || a.SaveLayout != w.layout || !slices.Equal(a.SavePatterns, []string{w.pattern}) || a.StabilitySeconds != 5 {
			t.Errorf("%s: game %q, layout %q, patterns %v, stability %d", w.id, a.GameID, a.SaveLayout, a.SavePatterns, a.StabilitySeconds)
		}
		if name, found := c.Name(KeyFamilyPort, w.gameID); !found || name != w.name {
			t.Errorf("%s: Name = %q, %v", w.id, name, found)
		}
		// A port Save is a folder: its Version holds its files.
		if a.VersionFile() != "" || a.SavesInFiles() {
			t.Errorf("%s: VersionFile %q", w.id, a.VersionFile())
		}
		if !a.MatchProfile(DeviceProfile) || a.MatchProfile("retroarch") {
			t.Errorf("%s: the profile pattern must accept %q alone", w.id, DeviceProfile)
		}
		if !a.MatchTitle(w.gameID) || a.MatchTitle("OTHER") {
			t.Errorf("%s: the title pattern must accept %q alone", w.id, w.gameID)
		}
		if got := a.CanonicalTitle(strings.ToLower(w.gameID)); got != w.gameID {
			t.Errorf("%s: CanonicalTitle = %q", w.id, got)
		}
		if len(a.RootTemplates("windows")) == 0 || len(a.RootTemplates("linux")) != 3 || !slices.Contains(a.RootTemplates("linux"), w.flatpak) {
			t.Errorf("%s: roots %v", w.id, a.Roots)
		}
		if len(a.Processes["windows"]) == 0 || len(a.Processes["linux"]) == 0 {
			t.Errorf("%s: processes %v", w.id, a.Processes)
		}
	}
	eden, _ := c.Lookup("eden")
	if !slices.Equal(eden.RootTemplates("linux"), []string{"{XDG_DATA_HOME}/eden", "{HOME}/.local/share/eden", "{HOME}/.var/app/dev.eden_emu.eden/data/eden"}) ||
		!slices.Equal(eden.Processes["linux"], []string{"eden"}) {
		t.Errorf("eden: linux roots %v, processes %v", eden.RootTemplates("linux"), eden.Processes)
	}
	lichii, _ := c.Lookup("lichii")
	if !slices.Equal(lichii.RootTemplates("linux"), []string{"{XDG_DATA_HOME}/lichii", "{HOME}/.local/share/lichii"}) ||
		!slices.Equal(lichii.Processes["linux"], []string{"lichii"}) {
		t.Errorf("lichii: linux roots %v, processes %v", lichii.RootTemplates("linux"), lichii.Processes)
	}
	// No other Adapter declares a Game.
	for _, a := range c.Adapters {
		if a.TranslationStrategy != StrategyPortFolder && (a.GameID != "" || a.GameName != "") {
			t.Errorf("%s declares a Game", a.ID)
		}
	}
}

// missingSystems returns the ids of the Adapters of c that declare no root
// for Windows or for Linux, with the system they lack.
func missingSystems(c *Catalog) []string {
	var out []string
	for _, a := range c.Adapters {
		if len(a.RootTemplates("android")) > 0 {
			continue // an emulator of Android only
		}
		for _, goos := range []string{"windows", "linux"} {
			if len(a.RootTemplates(goos)) == 0 {
				out = append(out, a.ID+" ("+goos+")")
			}
		}
	}
	return out
}

// E03-REQ-57: every embedded Adapter declares its default locations on
// Windows and on Linux.
func TestEmbeddedAdaptersDeclareWindowsAndLinux(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if missing := missingSystems(c); len(missing) != 0 {
		t.Errorf("Adapters without a default location: %v", missing)
	}
}

// E03-REQ-57: the check of TestEmbeddedAdaptersDeclareWindowsAndLinux names
// an Adapter without Linux or without Windows roots.
func TestMissingSystemsFlagsAnAdapter(t *testing.T) {
	c, err := Parse(mutate(t, func(m map[string]any) {
		adapterOf(t, m, "lichii")["roots"] = map[string]any{"windows": []any{"{APPDATA}/lichii"}}
		adapterOf(t, m, "zelda64recomp")["roots"] = map[string]any{"linux": []any{"{HOME}/.config/Zelda64Recompiled"}}
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"lichii (linux)", "zelda64recomp (windows)"}
	if got := missingSystems(c); !slices.Equal(got, want) {
		t.Errorf("missingSystems = %v, want %v", got, want)
	}
}

// INV-1, INV-2, AD-10, story 3.4: the Core refuses a port_folder Adapter
// without its Game, with another key family, a layout with a placeholder or
// reaching the deny list, or a save pattern that could take an asset
// archive, an executable or any file; the port family and the Game fields
// stay with port_folder. The schema refuses what it can express.
func TestParseRejectsPortMistakes(t *testing.T) {
	soh := func(m map[string]any) map[string]any { return adapterOf(t, m, "ship-of-harkinian") }
	cases := map[string]func(m map[string]any){
		"no game_id":                 func(m map[string]any) { delete(soh(m), "game_id") },
		"no game_name":               func(m map[string]any) { delete(soh(m), "game_name") },
		"game_id lower case":         func(m map[string]any) { soh(m)["game_id"] = "soh" },
		"game_id refused by title":   func(m map[string]any) { soh(m)["game_id"] = "OOT" },
		"game_id with a space":       func(m map[string]any) { soh(m)["game_id"], soh(m)["title_pattern"] = "S H", "^S H$" },
		"game_id too long":           func(m map[string]any) { soh(m)["game_id"], soh(m)["title_pattern"] = strings.Repeat("S", 65), "^S+$" },
		"game_name blank":            func(m map[string]any) { soh(m)["game_name"] = "   " },
		"game_name control":          func(m map[string]any) { soh(m)["game_name"] = "Zelda" + string(rune(0x07)) },
		"game_name zero width":       func(m map[string]any) { soh(m)["game_name"] = "Zel" + string(rune(0x200B)) + "da" },
		"game_name too long":         func(m map[string]any) { soh(m)["game_name"] = strings.Repeat("z", MaxGameNameRunes+1) },
		"port family on eden":        func(m map[string]any) { first(m)["key_family"] = KeyFamilyPort },
		"port family on ppsspp":      func(m map[string]any) { adapterOf(t, m, "ppsspp")["key_family"] = KeyFamilyPort },
		"switch family on port":      func(m map[string]any) { soh(m)["key_family"] = KeyFamilySwitchTitleID },
		"disc-serial family on port": func(m map[string]any) { soh(m)["key_family"] = KeyFamilyDiscSerial },
		"game_id on eden":            func(m map[string]any) { first(m)["game_id"] = "SOH" },
		"game_name on ppsspp":        func(m map[string]any) { adapterOf(t, m, "ppsspp")["game_name"] = "Synthetic Quest" },
		"profile without device":     func(m map[string]any) { soh(m)["profile_pattern"] = "^[0-9a-f]{32}$" },
		"pattern **":                 func(m map[string]any) { soh(m)["save_patterns"] = []any{"**"} },
		"pattern **/*.sav":           func(m map[string]any) { soh(m)["save_patterns"] = []any{"**/*.sav"} },
		"pattern *":                  func(m map[string]any) { soh(m)["save_patterns"] = []any{"*"} },
		"pattern no extension":       func(m map[string]any) { soh(m)["save_patterns"] = []any{"file*"} },
		"pattern extension glob":     func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.sa?"} },
		"pattern extension star":     func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.*"} },
		"pattern upper extension":    func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.SAV"} },
		"pattern otr":                func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.sav", "*.otr"} },
		"pattern o2r":                func(m map[string]any) { adapterOf(t, m, "2-ship-2-harkinian")["save_patterns"] = []any{"*.o2r"} },
		"pattern exe":                func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.exe"} },
		"pattern appimage":           func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.appimage"} },
		"pattern ROM":                func(m map[string]any) { adapterOf(t, m, "zelda64recomp")["save_patterns"] = []any{"*.z64"} },
		"pattern save state":         func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.state"} },
		"pattern in a folder":        func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.sav", "backup/*.sav"} },
		"pattern in any folder":      func(m map[string]any) { soh(m)["save_patterns"] = []any{"*/*.sav"} },
		"pattern parent":             func(m map[string]any) { soh(m)["save_patterns"] = []any{"../*.sav"} },
		"pattern backslash":          func(m map[string]any) { soh(m)["save_patterns"] = []any{"logs\\*.sav"} },
		"firmware roots on port": func(m map[string]any) {
			soh(m)["firmware_roots"] = map[string]any{"muos": []any{map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt/soh", "save_layout": "Save"}}}
		},
		"layout placeholder": func(m map[string]any) { soh(m)["save_layout"] = "Save/{title_id}" },
		"layout profile":     func(m map[string]any) { soh(m)["save_layout"] = "{profile}" },
		"layout keys":        func(m map[string]any) { soh(m)["save_layout"] = "keys" },
		"layout bios":        func(m map[string]any) { soh(m)["save_layout"] = "bios" },
		"layout absolute":    func(m map[string]any) { soh(m)["save_layout"] = "/Save" },
		"layout parent":      func(m map[string]any) { soh(m)["save_layout"] = "../Save" },
		"alt layout on port": func(m map[string]any) { soh(m)["alt_save_layout"] = "Save" },
		"core names on port": func(m map[string]any) { soh(m)["core_names"] = []any{"Snes9x2"} },
		"rom hash on port":   func(m map[string]any) { soh(m)["rom_hash"] = "plain" },
		"root through bios": func(m map[string]any) {
			soh(m)["roots"] = map[string]any{"windows": []any{"{LOCALAPPDATA}/soh/bios"}}
		},
		"root ending in keys": func(m map[string]any) {
			soh(m)["roots"] = map[string]any{"linux": []any{"{HOME}/.local/share/keys"}}
		},
	}
	for name, change := range cases {
		_, err := Parse(mutate(t, change))
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if strings.HasPrefix(name, "layout placeholder") && (strings.Contains(err.Error(), StrategyRetroArchROM) || !strings.Contains(err.Error(), StrategyPortFolder)) {
			t.Errorf("%s: error %v must name %s alone", name, err, StrategyPortFolder)
		}
	}
	sch := compileSchema(t)
	for _, name := range []string{
		"no game_id", "no game_name", "game_id lower case", "game_id with a space", "game_id too long", "game_name too long",
		"port family on eden", "port family on ppsspp", "switch family on port", "disc-serial family on port",
		"game_id on eden", "game_name on ppsspp", "pattern **", "pattern **/*.sav", "pattern *", "pattern no extension",
		"pattern extension glob", "pattern extension star", "pattern upper extension", "layout placeholder", "layout profile",
		"layout absolute", "alt layout on port", "core names on port", "rom hash on port",
		"pattern in a folder", "pattern in any folder", "pattern parent", "pattern backslash", "firmware roots on port",
	} {
		if err := validateAgainstSchema(t, sch, mutate(t, cases[name])); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}
	allowed := map[string]func(m map[string]any){
		"two patterns":        func(m map[string]any) { soh(m)["save_patterns"] = []any{"*.sav", "*.bak"} },
		"pattern with a name": func(m map[string]any) { soh(m)["save_patterns"] = []any{"file*.sav", "global.sav"} },
		"deeper layout":       func(m map[string]any) { soh(m)["save_layout"] = "data/Save" },
		"device or other":     func(m map[string]any) { soh(m)["profile_pattern"] = "^(device|other)$" },
		"title pattern wider": func(m map[string]any) { soh(m)["title_pattern"] = "^[A-Z0-9]{1,8}$" },
		"a fourth port": func(m map[string]any) {
			other := map[string]any{}
			for k, v := range soh(m) {
				other[k] = v
			}
			other["id"], other["format_family"], other["game_id"], other["title_pattern"] = "sample-port", "n64-sample-save", "SAMPLE.PORT_1-X", "^SAMPLE\\.PORT_1-X$"
			other["game_name"] = "Synthetic Port"
			m["adapters"] = append(m["adapters"].([]any), other)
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

// Story 3.4: game_names takes port ids in upper case and names a port before
// its Adapter does; a port the catalogue does not hold has no name.
func TestGameNamesOfPorts(t *testing.T) {
	sch := compileSchema(t)
	ok := mutate(t, func(m map[string]any) {
		m["game_names"] = map[string]any{KeyFamilyPort: map[string]any{"SOH": "  Synthetic Ocarina  "}}
	})
	c, err := Parse(ok)
	if err != nil {
		t.Fatalf("port names: %v", err)
	}
	if err := validateAgainstSchema(t, sch, ok); err != nil {
		t.Errorf("the schema refuses port names: %v", err)
	}
	if name, found := c.Name(KeyFamilyPort, "SOH"); !found || name != "Synthetic Ocarina" {
		t.Errorf("Name(SOH) = %q, %v", name, found)
	}
	if name, found := c.Name(KeyFamilyPort, "2S2H"); !found || name != "The Legend of Zelda: Majora's Mask (2 Ship 2 Harkinian)" {
		t.Errorf("Name(2S2H) = %q, %v", name, found)
	}
	for family, id := range map[string]string{KeyFamilyPort: "OOT", KeyFamilyDiscSerial: "SOH", KeyFamilySwitchTitleID: "SOH"} {
		if name, found := c.Name(family, id); found {
			t.Errorf("Name(%s, %s) = %q", family, id, name)
		}
	}
	var none *Catalog
	if _, found := none.Name(KeyFamilyPort, "SOH"); found {
		t.Error("a nil catalogue names nothing")
	}
	for name, names := range map[string]map[string]any{
		"lower case": {KeyFamilyPort: map[string]any{"soh": "Synthetic Ocarina"}},
		"empty name": {KeyFamilyPort: map[string]any{"SOH": ""}},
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

// AD-09, story 3.4: the game_id of a port is the game id in the key of its
// Save: a received catalogue never changes it; its name may change, and a
// new port comes after the Adapters in use.
func TestKeepsKeysOfPorts(t *testing.T) {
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
	moved := parse(func(m map[string]any) {
		a := adapterOf(t, m, "ship-of-harkinian")
		a["game_id"], a["title_pattern"] = "SOH2", "^SOH2?$"
	})
	if err := moved.KeepsKeysOf(prev); err == nil || !strings.Contains(err.Error(), "game_id") {
		t.Errorf("game_id changed: %v", err)
	}
	renamed := parse(func(m map[string]any) { adapterOf(t, m, "ship-of-harkinian")["game_name"] = "Synthetic Ocarina" })
	if err := renamed.KeepsKeysOf(prev); err != nil {
		t.Errorf("game_name changed: %v", err)
	}
	// A catalogue in use before story 3.4 has no port, the one of 0.1.0 no
	// Nintendo DS (story 3.7): the embedded one keeps their keys and adds the
	// rest at the end.
	for _, first := range []string{"ship-of-harkinian", "melonds"} {
		older := parse(func(m map[string]any) {
			delete(m, "android_apps")
			all := m["adapters"].([]any)
			for i, a := range all {
				if a.(map[string]any)["id"] == first {
					m["adapters"] = all[:i]
					return
				}
			}
			t.Fatalf("%s missing", first)
		})
		if err := prev.KeepsKeysOf(older); err != nil {
			t.Errorf("the Adapters from %s on added at the end: %v", first, err)
		}
	}
}
