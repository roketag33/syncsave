package adapters

import (
	"testing"
)

// E03-REQ-19, E03-REQ-26, AD-10: the embedded fork of Ryujinx keeps the key
// parts of Eden (one Save for both) and reads its index; Eden has its second
// layout.
func TestEmbeddedRyujinx(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, ok := c.Lookup("ryujinx")
	if !ok {
		t.Fatal("ryujinx missing")
	}
	eden, _ := c.Lookup("eden")
	if r.System != eden.System || r.FormatFamily != eden.FormatFamily || r.Slot != eden.Slot || r.KeyFamily != eden.KeyFamily {
		t.Errorf("ryujinx key parts (%s, %s, %s, %s), want those of eden", r.System, r.FormatFamily, r.Slot, r.KeyFamily)
	}
	if r.TranslationStrategy != StrategyRyujinxIMKVDB || r.SaveLayout != "bis/user/save/{save_data_id}/0" || r.AltSaveLayout != "" {
		t.Errorf("ryujinx strategy %q, layout %q, alt %q", r.TranslationStrategy, r.SaveLayout, r.AltSaveLayout)
	}
	if got := r.RootTemplates("windows"); len(got) != 1 || got[0] != "{APPDATA}/Ryujinx" {
		t.Errorf("windows roots %v", got)
	}
	if got := r.RootTemplates("linux"); len(got) != 3 {
		t.Errorf("linux roots %v", got)
	}
	if !r.MatchProfile("00000000000000010000000000000000") || r.MatchProfile("00000000000000010000000000000000"[:31]+"A") {
		t.Error("the profile pattern of ryujinx takes 32 lower-case hex digits")
	}
	if !r.MatchTitle("0100ABCDEF000000") || r.MatchTitle("0100abcdef000000") {
		t.Error("the title pattern of ryujinx takes 16 upper-case hex digits")
	}
	if eden.AltSaveLayout != "nand/user/save/account/{profile}/{title_id}/0" {
		t.Errorf("eden alt_save_layout %q", eden.AltSaveLayout)
	}
	if lichii, _ := c.Lookup("lichii"); lichii.AltSaveLayout != "" {
		t.Errorf("lichii alt_save_layout %q", lichii.AltSaveLayout)
	}
}

// INV-2, AD-09: the Core refuses a ryujinx_imkvdb Adapter whose layout is
// not one of a SaveDataId, or that reaches the deny list, and an
// alt_save_layout out of eden_profile_uuid or against the rules of
// save_layout; the schema refuses what it can express.
func TestParseRejectsIndexMistakes(t *testing.T) {
	fork := func(m map[string]any) map[string]any { return adapterOf(t, m, "ryujinx") }
	eden := func(m map[string]any) map[string]any { return adapterOf(t, m, "eden") }
	cases := map[string]func(m map[string]any){
		"no save data id":            func(m map[string]any) { fork(m)["save_layout"] = "bis/user/save/0" },
		"save data id twice":         func(m map[string]any) { fork(m)["save_layout"] = "{save_data_id}/{save_data_id}/0" },
		"save data id in a name":     func(m map[string]any) { fork(m)["save_layout"] = "bis/user/save/x{save_data_id}/0" },
		"profile in the layout":      func(m map[string]any) { fork(m)["save_layout"] = "bis/user/save/{profile}/{save_data_id}/0" },
		"title in the layout":        func(m map[string]any) { fork(m)["save_layout"] = "bis/user/save/{save_data_id}/{title_id}" },
		"layout bis/system":          func(m map[string]any) { fork(m)["save_layout"] = "bis/system/save/{save_data_id}/0" },
		"layout BIS/System":          func(m map[string]any) { fork(m)["save_layout"] = "BIS/System/save/{save_data_id}/0" },
		"layout keys":                func(m map[string]any) { fork(m)["save_layout"] = "keys/{save_data_id}/0" },
		"layout parent":              func(m map[string]any) { fork(m)["save_layout"] = "../save/{save_data_id}/0" },
		"layout absolute":            func(m map[string]any) { fork(m)["save_layout"] = "/save/{save_data_id}/0" },
		"profile pattern upper case": func(m map[string]any) { fork(m)["profile_pattern"] = "^[0-9A-F]{32}$" },
		"title pattern lower case":   func(m map[string]any) { fork(m)["title_pattern"] = "^[0-9a-f]{16}$" },
		"rom-hash family on fork":    func(m map[string]any) { fork(m)["key_family"] = KeyFamilyROMHash },
		"core names on fork":         func(m map[string]any) { fork(m)["core_names"] = []any{"Ryujinx"} },
		"rom hash on fork":           func(m map[string]any) { fork(m)["rom_hash"] = "plain" },
		"alt layout on fork":         func(m map[string]any) { fork(m)["alt_save_layout"] = "nand/user/save/account/{profile}/{title_id}/0" },
		"alt layout on retroarch":    func(m map[string]any) { adapterOf(t, m, "retroarch")["alt_save_layout"] = "saves2" },
		"alt layout no profile":      func(m map[string]any) { eden(m)["alt_save_layout"] = "nand/user/save/account/{title_id}/0" },
		"alt layout title first":     func(m map[string]any) { eden(m)["alt_save_layout"] = "nand/{title_id}/{profile}/0" },
		"alt layout save data id":    func(m map[string]any) { eden(m)["alt_save_layout"] = "nand/{profile}/{title_id}/{save_data_id}" },
		"alt layout nand/system":     func(m map[string]any) { eden(m)["alt_save_layout"] = "nand/system/{profile}/{title_id}/0" },
		"alt layout firmware after":  func(m map[string]any) { eden(m)["alt_save_layout"] = "nand/{profile}/{title_id}/firmware" },
		"alt layout keys":            func(m map[string]any) { eden(m)["alt_save_layout"] = "keys/{profile}/{title_id}" },
		"fork root through bis/system": func(m map[string]any) {
			fork(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/Ryujinx/bis/system"}}
		},
		"fork root ending with bis, layout starting with system": func(m map[string]any) {
			fork(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/Ryujinx/bis"}}
			fork(m)["save_layout"] = "system/save/{save_data_id}/0"
		},
		"eden root ending with nand, alt layout starting with system": func(m map[string]any) {
			eden(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/nand"}}
			eden(m)["alt_save_layout"] = "system/save/account/{profile}/{title_id}/0"
		},
	}
	for name, change := range cases {
		if _, err := Parse(mutate(t, change)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	sch := compileSchema(t)
	for _, name := range []string{
		"no save data id", "save data id in a name", "profile in the layout", "title in the layout",
		"layout absolute", "rom-hash family on fork", "core names on fork", "rom hash on fork",
		"alt layout on fork", "alt layout on retroarch", "alt layout no profile", "alt layout title first",
	} {
		if err := validateAgainstSchema(t, sch, mutate(t, cases[name])); err == nil {
			t.Errorf("%s: the schema must refuse it", name)
		}
	}
	allowed := map[string]func(m map[string]any){
		"save data id first": func(m map[string]any) { fork(m)["save_layout"] = "{save_data_id}/0" },
		"save data id last":  func(m map[string]any) { fork(m)["save_layout"] = "bis/user/save/{save_data_id}" },
		"no alt layout":      func(m map[string]any) { delete(eden(m), "alt_save_layout") },
		"alt layout on lichii": func(m map[string]any) {
			adapterOf(t, m, "lichii")["alt_save_layout"] = "nand/user/save/account/{profile}/{title_id}/0"
		},
		"another fork": func(m map[string]any) {
			other := map[string]any{}
			for k, v := range fork(m) {
				other[k] = v
			}
			other["id"], other["display_name"] = "other-fork", "Other fork"
			other["roots"] = map[string]any{"linux": []any{"{HOME}/.config/other-fork"}}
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

// AD-09: a received catalogue that adds the fork at the end, or Eden's
// second layout, keeps the keys of the catalogue in use; moving the fork
// before Eden or changing its strategy does not.
func TestKeepsKeysOfRyujinx(t *testing.T) {
	prev, err := Parse(mutate(t, func(m map[string]any) {
		// The catalogue before story 3.2: the Adapters before the fork.
		delete(m, "android_apps")
		list := m["adapters"].([]any)
		for i, a := range list {
			if a.(map[string]any)["id"] == "ryujinx" {
				m["adapters"] = list[:i]
				break
			}
		}
		delete(adapterOf(t, m, "eden"), "alt_save_layout")
	}))
	if err != nil {
		t.Fatal(err)
	}
	next, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if err := next.KeepsKeysOf(prev); err != nil {
		t.Errorf("adding the fork and the second layout: %v", err)
	}
	if err := next.KeepsKeysOf(next); err != nil {
		t.Errorf("same catalogue: %v", err)
	}
	moved, err := Parse(mutate(t, func(m map[string]any) {
		list := m["adapters"].([]any)
		last := list[len(list)-1]
		m["adapters"] = append([]any{last}, list[:len(list)-1]...)
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := moved.KeepsKeysOf(next); err == nil {
		t.Error("moving the fork first must be refused")
	}
}
