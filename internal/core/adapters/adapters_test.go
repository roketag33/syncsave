package adapters

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/roketag33/syncsave/catalog"
)

const schemaPath = "../../../contracts/catalog/adapter.schema.json"

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(schemaPath))
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse schema: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("adapter.schema.json", doc); err != nil {
		t.Fatalf("add schema: %v", err)
	}
	sch, err := c.Compile("adapter.schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}
	return sch
}

func validateAgainstSchema(t *testing.T, sch *jsonschema.Schema, data []byte) error {
	t.Helper()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("parse instance: %v", err)
	}
	return sch.Validate(inst)
}

// E02-REQ-04, E02-REQ-08: the embedded catalogue is valid against the
// contract schema.
func TestEmbeddedCatalogMatchesSchema(t *testing.T) {
	sch := compileSchema(t)
	if err := validateAgainstSchema(t, sch, catalog.V0()); err != nil {
		t.Fatalf("embedded catalogue does not match %s:\n%v", schemaPath, err)
	}
	// The schema is not a rubber stamp: a catalogue missing a field fails.
	broken := mutate(t, func(m map[string]any) {
		delete(m["adapters"].([]any)[0].(map[string]any), "save_layout")
	})
	if err := validateAgainstSchema(t, sch, broken); err == nil {
		t.Error("a catalogue without save_layout must not match the schema")
	}
	unknown := mutate(t, func(m map[string]any) { m["extra"] = true })
	if err := validateAgainstSchema(t, sch, unknown); err == nil {
		t.Error("a catalogue with an unknown field must not match the schema")
	}
}

// E02-REQ-04, E02-REQ-08
func TestEmbeddedCatalog(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatalf("Embedded: %v", err)
	}
	if c.FormatVersion != 0 {
		t.Errorf("format_version = %d, want 0", c.FormatVersion)
	}
	for _, id := range []string{"eden", "lichii"} {
		a, ok := c.Lookup(id)
		if !ok {
			t.Fatalf("adapter %q missing", id)
		}
		// Canonical key: (switch, TitleID in upper case, switch-save-fs, account).
		if a.System != "switch" || a.FormatFamily != "switch-save-fs" || a.Slot != "account" {
			t.Errorf("%s: key parts = (%s, %s, %s)", id, a.System, a.FormatFamily, a.Slot)
		}
		if a.KeyFamily != KeyFamilySwitchTitleID || a.TranslationStrategy != StrategyEdenProfileUUID {
			t.Errorf("%s: key family %q, strategy %q", id, a.KeyFamily, a.TranslationStrategy)
		}
		if got := a.CanonicalTitle("0100abcdef000000"); got != "0100ABCDEF000000" {
			t.Errorf("%s: CanonicalTitle = %q", id, got)
		}
		if len(a.RootTemplates("windows")) == 0 {
			t.Errorf("%s: no Windows root", id)
		}
		if !a.MatchProfile(strings.Repeat("A1", 16)) || a.MatchProfile("not-a-profile") {
			t.Errorf("%s: profile pattern does not behave", id)
		}
		if !a.MatchTitle("0100000000010000") || a.MatchTitle("0100") {
			t.Errorf("%s: title pattern does not behave", id)
		}
	}
	if _, ok := c.Lookup("dolphin"); ok {
		t.Error("unexpected adapter dolphin")
	}
}

func TestParseRejectsInvalidCatalogues(t *testing.T) {
	cases := map[string]func(m map[string]any){
		"format version":      func(m map[string]any) { m["format_version"] = 1 },
		"catalog version":     func(m map[string]any) { m["catalog_version"] = 0 },
		"min daemon version":  func(m map[string]any) { m["min_daemon_version"] = "v1" },
		"no adapter":          func(m map[string]any) { m["adapters"] = []any{} },
		"unknown field":       func(m map[string]any) { m["extra"] = 1 },
		"duplicate id":        func(m map[string]any) { first(m)["id"] = "lichii" },
		"bad id":              func(m map[string]any) { first(m)["id"] = "Eden" },
		"unknown strategy":    func(m map[string]any) { first(m)["translation_strategy"] = "magic" },
		"unknown key family":  func(m map[string]any) { first(m)["key_family"] = "serial" },
		"layout nand/system":  func(m map[string]any) { first(m)["save_layout"] = "nand/system/{profile}/{title_id}" },
		"layout keys":         func(m map[string]any) { first(m)["save_layout"] = "keys/{profile}/{title_id}" },
		"layout no profile":   func(m map[string]any) { first(m)["save_layout"] = "nand/user/save/{title_id}" },
		"layout twice":        func(m map[string]any) { first(m)["save_layout"] = "{profile}/{title_id}/{title_id}" },
		"layout parent":       func(m map[string]any) { first(m)["save_layout"] = "../{profile}/{title_id}" },
		"unanchored pattern":  func(m map[string]any) { first(m)["profile_pattern"] = "[0-9A-F]{32}" },
		"bad regexp":          func(m map[string]any) { first(m)["title_pattern"] = "^([0-9]$" },
		"no save pattern":     func(m map[string]any) { first(m)["save_patterns"] = []any{} },
		"bad save pattern":    func(m map[string]any) { first(m)["save_patterns"] = []any{"../x"} },
		"no root":             func(m map[string]any) { first(m)["roots"] = map[string]any{} },
		"root without var":    func(m map[string]any) { first(m)["roots"] = map[string]any{"windows": []any{"C:/eden"}} },
		"negative stability":  func(m map[string]any) { first(m)["stability_seconds"] = -1 },
		"missing displayname": func(m map[string]any) { delete(first(m), "display_name") },
		"family group of one": func(m map[string]any) { m["compatible_format_families"] = []any{[]any{"switch-save-fs"}} },
		"family in two groups": func(m map[string]any) {
			m["compatible_format_families"] = []any{[]any{"switch-save-fs", "switch-other"}, []any{"switch-save-fs", "switch-third"}}
		},
		"family twice": func(m map[string]any) {
			m["compatible_format_families"] = []any{[]any{"switch-save-fs", "switch-save-fs"}}
		},
		"bad family in group": func(m map[string]any) { m["compatible_format_families"] = []any{[]any{"switch-save-fs", "Switch"}} },
		// A Version of one file and a Version of a folder never name one
		// Save (follow-up review of story 3.5).
		"group mixes strategies": func(m map[string]any) {
			m["compatible_format_families"] = []any{[]any{"switch-save-fs", "retroarch-snes9x"}}
		},
	}
	for name, change := range cases {
		if _, err := Parse(mutate(t, change)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := Parse(append(catalog.V0(), []byte(` {}`)...)); err == nil {
		t.Error("trailing data: expected an error")
	}
	if _, err := Parse([]byte(`not json`)); err == nil {
		t.Error("not JSON: expected an error")
	}
}

// E02-REQ-32: compatible format families name one Save; the embedded
// catalogue groups the RetroArch cores of one system whose saves are the
// same (story 3.5), and a family outside every group is its own.
func TestSaveFamily(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	// The first family of a group is in the keys of the saves: it never changes.
	var first []string
	for _, g := range c.CompatibleFormatFamilies {
		first = append(first, g[0])
	}
	if want := []string{"retroarch-snes9x", "psx-memory-card", "retroarch-genesis-plus-gx", "retroarch-beetle-pce", "retroarch-fceumm"}; !reflect.DeepEqual(first, want) {
		t.Errorf("embedded compatible families = %v, want %v", first, want)
	}
	for f, want := range map[string]string{
		"switch-save-fs":            "switch-save-fs",
		"retroarch-bsnes":           "retroarch-snes9x",
		"retroarch-nestopia":        "retroarch-fceumm",
		"retroarch-mgba":            "retroarch-mgba",
		"retroarch-genesis-plus-gx": "retroarch-genesis-plus-gx",
		"retroarch-unknown":         "retroarch-unknown",
		"snes-raw-srm":              "retroarch-snes9x",
		"retroarch-swanstation":     "psx-memory-card",
	} {
		if got := c.SaveFamily(f); got != want {
			t.Errorf("embedded SaveFamily(%q) = %q, want %q", f, got, want)
		}
	}
	grouped := mutate(t, func(m map[string]any) {
		m["compatible_format_families"] = []any{[]any{"switch-save-fs", "switch-raw-fs"}, []any{"psp-x", "psp-a"}}
	})
	sch := compileSchema(t)
	if err := validateAgainstSchema(t, sch, grouped); err != nil {
		t.Fatalf("catalogue with compatible families does not match the schema: %v", err)
	}
	g, err := Parse(grouped)
	if err != nil {
		t.Fatal(err)
	}
	// The first family of a group names the Save, whatever the byte order:
	// a family added at the end of a group renames no existing Save.
	for f, want := range map[string]string{
		"switch-save-fs": "switch-save-fs",
		"switch-raw-fs":  "switch-save-fs",
		"psp-x":          "psp-x",
		"psp-a":          "psp-x",
		"switch-other":   "switch-other",
	} {
		if got := g.SaveFamily(f); got != want {
			t.Errorf("SaveFamily(%q) = %q, want %q", f, got, want)
		}
	}
	// A family smaller in byte order, added at the end, renames nothing.
	grown, err := Parse(mutate(t, func(m map[string]any) {
		m["compatible_format_families"] = []any{[]any{"switch-save-fs", "switch-raw-fs", "switch-aaa-fs"}}
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"switch-save-fs", "switch-raw-fs", "switch-aaa-fs"} {
		if got := grown.SaveFamily(f); got != "switch-save-fs" {
			t.Errorf("grown group: SaveFamily(%q) = %q, want switch-save-fs", f, got)
		}
	}
	lone := mutate(t, func(m map[string]any) { m["compatible_format_families"] = []any{[]any{"switch-save-fs"}} })
	if err := validateAgainstSchema(t, sch, lone); err == nil {
		t.Error("a group of one family must not match the schema")
	}
}

// INV-2: no root, layout or save pattern of a catalogue reaches a folder or
// a file of the deny list; the embedded catalogue still parses.
func TestParseRejectsDeniedTargets(t *testing.T) {
	if _, err := Embedded(); err != nil {
		t.Fatalf("the embedded catalogue no longer parses: %v", err)
	}
	cases := map[string]func(m map[string]any){
		"root ending with keys": func(m map[string]any) { first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/keys"}} },
		"root through firmware": func(m map[string]any) {
			first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/firmware/eden"}}
		},
		"root through nand/system":  func(m map[string]any) { first(m)["roots"] = map[string]any{"linux": []any{"{HOME}/eden/nand/system"}} },
		"root on a ROM":             func(m map[string]any) { first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/game.xci"}} },
		"layout nand/system inside": func(m map[string]any) { first(m)["save_layout"] = "x/nand/system/{profile}/{title_id}" },
		"layout registered":         func(m map[string]any) { first(m)["save_layout"] = "nand/registered/{profile}/{title_id}" },
		"layout firmware after":     func(m map[string]any) { first(m)["save_layout"] = "{profile}/{title_id}/firmware" },
		"pattern keys folder":       func(m map[string]any) { first(m)["save_patterns"] = []any{"keys/**"} },
		"pattern Switch content":    func(m map[string]any) { first(m)["save_patterns"] = []any{"**/*.nsp"} },
		"pattern prod.keys":         func(m map[string]any) { first(m)["save_patterns"] = []any{"*", "prod.keys"} },
		"pattern save states":       func(m map[string]any) { first(m)["save_patterns"] = []any{"*.state"} },
		"second adapter keys layout": func(m map[string]any) {
			m["adapters"].([]any)[1].(map[string]any)["save_layout"] = "a/keys/{profile}/{title_id}"
		},
		// The root and the layout reach nand/system together.
		"root ending with nand, layout starting with system": func(m map[string]any) {
			first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/nand"}}
			first(m)["save_layout"] = "system/save/0000000000000000/{profile}/{title_id}"
		},
		"linux root ending with nand, layout starting with System": func(m map[string]any) {
			first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden"}, "linux": []any{"{HOME}/.local/share/eden/NAND"}}
			first(m)["save_layout"] = "System/save/{profile}/{title_id}"
		},
		// A pattern lets a profile or a game id take a name of the deny list.
		"profile named system under nand": func(m map[string]any) {
			first(m)["save_layout"] = "nand/{profile}/save/{title_id}"
			first(m)["profile_pattern"] = "^(system|[0-9A-Fa-f]{32})$"
		},
		"profile named System in another case": func(m map[string]any) {
			first(m)["save_layout"] = "nand/{profile}/save/{title_id}"
			first(m)["profile_pattern"] = "^(SyStEm|[0-9A-Fa-f]{32})$"
		},
		"profile any word under nand": func(m map[string]any) {
			first(m)["save_layout"] = "nand/{profile}/save/{title_id}"
			first(m)["profile_pattern"] = "^[a-z]+$"
		},
		"game id named keys": func(m map[string]any) {
			first(m)["save_layout"] = "nand/user/save/{profile}/{title_id}"
			first(m)["title_pattern"] = "^(keys|[0-9A-Fa-f]{16})$"
		},
		"profile nand before a system folder": func(m map[string]any) {
			first(m)["save_layout"] = "{profile}/system/{title_id}"
			first(m)["profile_pattern"] = "^(nand|[0-9A-Fa-f]{32})$"
		},
	}
	for name, change := range cases {
		if _, err := Parse(mutate(t, change)); err == nil {
			t.Errorf("%s: expected a refusal", name)
		}
	}
	// What the deny list does not name stays allowed.
	allowed := map[string]func(m map[string]any){
		"save files": func(m map[string]any) { first(m)["save_patterns"] = []any{"*.bin", "meta/*.dat", "**"} },
		"linux root": func(m map[string]any) {
			first(m)["roots"] = map[string]any{"linux": []any{"{XDG_DATA_HOME}/eden", "{HOME}/.local/share/eden"}}
		},
		"layout under user": func(m map[string]any) { first(m)["save_layout"] = "nand/user/save/{profile}/{title_id}/data" },
		"root ending with nand, layout under user": func(m map[string]any) {
			first(m)["roots"] = map[string]any{"windows": []any{"{APPDATA}/eden/nand"}}
			first(m)["save_layout"] = "user/save/0000000000000000/{profile}/{title_id}"
		},
		"profile pattern that names no folder of the deny list": func(m map[string]any) {
			first(m)["save_layout"] = "nand/{profile}/save/{title_id}"
			first(m)["profile_pattern"] = "^user[0-9]?$"
		},
	}
	for name, change := range allowed {
		if _, err := Parse(mutate(t, change)); err != nil {
			t.Errorf("%s: unexpected refusal: %v", name, err)
		}
	}
}

// E03-REQ-10, E03-REQ-11: the header is read without judging the rest.
func TestReadHeader(t *testing.T) {
	h, err := ReadHeader(catalog.V0())
	if err != nil {
		t.Fatal(err)
	}
	if h != (Header{FormatVersion: 0, CatalogVersion: 1, MinDaemonVersion: "0.2.0"}) {
		t.Errorf("header of the embedded catalogue = %+v", h)
	}
	future := []byte(`{"format_version": 1, "catalog_version": 7, "min_daemon_version": "2.0.0", "something_new": {"x": 1}}`)
	h, err = ReadHeader(future)
	if err != nil || h.FormatVersion != 1 || h.CatalogVersion != 7 || h.MinDaemonVersion != "2.0.0" {
		t.Errorf("header of a future catalogue = %+v, %v", h, err)
	}
	for _, bad := range []string{`not json`, `[1]`, `{"format_version": "1"}`, `{"format_version": 0} {}`} {
		if _, err := ReadHeader([]byte(bad)); err == nil {
			t.Errorf("ReadHeader(%s): expected an error", bad)
		}
	}
}

func TestSupportsDaemon(t *testing.T) {
	cases := []struct {
		min, daemon string
		want        bool
	}{
		{"0.1.0", "0.1.0", true},
		{"0.1.0", "0.1.0-dev", true},
		{"0.1.0", "0.1.0+build.7", true},
		{"0.1.0", "0.2.0", true},
		{"0.1.0", "1.0.0", true},
		{"0.1.10", "0.1.9", false},
		{"0.2.0", "0.1.9", false},
		{"99.0.0", "0.1.0-dev", false},
		{"1.2.3", "1.10.0", true},
		{"v1", "1.0.0", false},
		{"1.0.0", "dev", false},
		{"1.0.0", "", false},
		{"1.0.0", "1.0", false},
		{"1.0.0", "99999999999999999999.0.0", false},
	}
	for _, c := range cases {
		if got := SupportsDaemon(c.min, c.daemon); got != c.want {
			t.Errorf("SupportsDaemon(%q, %q) = %v, want %v", c.min, c.daemon, got, c.want)
		}
	}
}

// AD-09: a received catalogue keeps the keys of the Saves of the catalogue
// in use; removing an Adapter is allowed.
func TestKeepsKeysOf(t *testing.T) {
	prev, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if err := prev.KeepsKeysOf(prev); err != nil {
		t.Errorf("a catalogue keeps its own keys: %v", err)
	}
	parse := func(change func(map[string]any)) *Catalog {
		t.Helper()
		c, err := Parse(mutate(t, change))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	added := parse(func(m map[string]any) {
		fork := map[string]any{}
		for k, v := range first(m) {
			fork[k] = v
		}
		fork["id"], fork["display_name"] = "sample-fork", "Sample Fork"
		fork["format_family"] = "switch-fork-fs"
		m["adapters"] = append(m["adapters"].([]any), fork)
		m["compatible_format_families"] = append(m["compatible_format_families"].([]any), []any{"switch-save-fs", "switch-fork-fs"})
	})
	if err := added.KeepsKeysOf(prev); err != nil {
		t.Errorf("a new Adapter and a family added at the end of a group: %v", err)
	}
	removed := parse(func(m map[string]any) {
		m["adapters"] = m["adapters"].([]any)[1:]
		delete(m, "android_apps")
	})
	if err := removed.KeepsKeysOf(prev); err != nil {
		t.Errorf("an Adapter removed: %v", err)
	}
	changed := map[string]func(m map[string]any){
		"system":        func(m map[string]any) { first(m)["system"] = "switch2" },
		"format family": func(m map[string]any) { first(m)["format_family"] = "switch-other-fs" },
		"slot":          func(m map[string]any) { first(m)["slot"] = "device" },
		"save family": func(m map[string]any) {
			m["compatible_format_families"] = []any{[]any{"switch-aaa-fs", "switch-save-fs"}}
		},
		// E02-REQ-32: the first Binding of a game in catalogue order gives
		// its reference family; the profile pattern chooses the profile.
		"order": func(m map[string]any) {
			as := m["adapters"].([]any)
			m["adapters"] = []any{as[1], as[0]}
			delete(m, "android_apps")
		},
		"new adapter first": func(m map[string]any) {
			fork := map[string]any{}
			for k, v := range first(m) {
				fork[k] = v
			}
			fork["id"], fork["display_name"] = "sample-fork", "Sample Fork"
			m["adapters"] = append([]any{fork}, m["adapters"].([]any)...)
		},
		"new adapter between": func(m map[string]any) {
			fork := map[string]any{}
			for k, v := range first(m) {
				fork[k] = v
			}
			fork["id"], fork["display_name"] = "sample-fork", "Sample Fork"
			as := m["adapters"].([]any)
			m["adapters"] = []any{as[0], fork, as[1]}
			delete(m, "android_apps")
		},
		"profile pattern": func(m map[string]any) { first(m)["profile_pattern"] = "^[0-9A-Fa-f]{16,32}$" },
		// A ROM of a dropped extension is no longer found (follow-up review
		// of story 3.5).
		"rom extension dropped": func(m map[string]any) {
			for _, a := range m["adapters"].([]any) {
				if am := a.(map[string]any); am["id"] == "retroarch-snes9x" {
					am["rom_extensions"] = []any{".sfc"}
				}
			}
		},
	}
	for name, change := range changed {
		if err := parse(change).KeepsKeysOf(prev); err == nil {
			t.Errorf("%s changed: expected an error", name)
		}
	}
	// Key families and strategies have one known value each today: compare
	// catalogues built in memory.
	base := &Catalog{Adapters: []Adapter{{ID: "x", System: "s", FormatFamily: "s-f", KeyFamily: "k1", Slot: "a", TranslationStrategy: "t1"}}}
	for name, a := range map[string]Adapter{
		"key family": {ID: "x", System: "s", FormatFamily: "s-f", KeyFamily: "k2", Slot: "a", TranslationStrategy: "t1"},
		"strategy":   {ID: "x", System: "s", FormatFamily: "s-f", KeyFamily: "k1", Slot: "a", TranslationStrategy: "t2"},
	} {
		if err := (&Catalog{Adapters: []Adapter{a}}).KeepsKeysOf(base); err == nil {
			t.Errorf("%s changed: expected an error", name)
		}
	}
	// A group of prev that the new catalogue drops renames the Saves of its
	// second family.
	grouped := parse(func(m map[string]any) {
		m["compatible_format_families"] = []any{[]any{"switch-save-fs", "switch-raw-fs"}}
	})
	if err := prev.KeepsKeysOf(grouped); err == nil {
		t.Error("a group dropped: expected an error")
	}
}

func TestExpandRoot(t *testing.T) {
	env := map[string]string{"APPDATA": `C:\Users\p\AppData\Roaming`}
	got, ok := ExpandRoot("{APPDATA}/eden", func(k string) string { return env[k] })
	if !ok || got != `C:\Users\p\AppData\Roaming/eden` {
		t.Errorf("ExpandRoot = %q, %v", got, ok)
	}
	if _, ok := ExpandRoot("{HOME}/eden", func(string) string { return "" }); ok {
		t.Error("an empty variable must make the root not apply")
	}
}

func first(m map[string]any) map[string]any {
	return m["adapters"].([]any)[0].(map[string]any)
}

// mutate decodes the embedded catalogue, applies change and re-encodes it.
func mutate(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(catalog.V0(), &m); err != nil {
		t.Fatal(err)
	}
	change(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
