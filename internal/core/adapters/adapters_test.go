package adapters

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
// catalogue declares none, and a family outside every group is its own.
func TestSaveFamily(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.CompatibleFormatFamilies) != 0 {
		t.Errorf("embedded catalogue declares compatible families: %v", c.CompatibleFormatFamilies)
	}
	if got := c.SaveFamily("switch-save-fs"); got != "switch-save-fs" {
		t.Errorf("SaveFamily without group = %q", got)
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
