package adapters

import (
	"slices"
	"testing"
)

// adapterByID returns the adapter of id in a decoded catalogue.
func adapterByID(m map[string]any, id string) map[string]any {
	for _, a := range m["adapters"].([]any) {
		if a := a.(map[string]any); a["id"] == id {
			return a
		}
	}
	return nil
}

// E06-REQ-08, AD-09: a catalogue without firmwares nor firmware roots (the
// catalogue of story 3.5) reads as before and matches the schema; the
// catalogue of story 6.1, with them, matches too.
func TestCatalogWithoutFirmwareReadsAsBefore(t *testing.T) {
	sch := compileSchema(t)
	old := mutate(t, func(m map[string]any) {
		delete(m, "firmwares")
		for _, a := range m["adapters"].([]any) {
			delete(a.(map[string]any), "firmware_roots")
		}
	})
	if err := validateAgainstSchema(t, sch, old); err != nil {
		t.Fatalf("catalogue without firmware roots does not match the schema: %v", err)
	}
	c, err := Parse(old)
	if err != nil {
		t.Fatalf("catalogue without firmware roots: %v", err)
	}
	if len(c.Firmwares) != 0 {
		t.Errorf("firmwares %v", c.Firmwares)
	}
	for _, a := range c.Adapters {
		if a.FirmwareRoots != nil {
			t.Errorf("%s: firmware roots %v", a.ID, a.FirmwareRoots)
		}
	}
}

// E06-REQ-07, E06-REQ-08: the embedded catalogue declares muOS and, for
// every retroarch_rom Adapter, its roots, the declared storage first.
func TestEmbeddedCatalogDeclaresMuOS(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Firmwares) != 1 || c.Firmwares[0].ID != "muos" || c.Firmwares[0].OS != "linux" ||
		len(c.Firmwares[0].Markers) == 0 || c.Firmwares[0].Markers[0] != "{SYNCSAVE_ROOTFS}/opt/muos" {
		t.Fatalf("firmwares %+v", c.Firmwares)
	}
	for _, a := range c.Adapters {
		roots := a.FirmwareRootsOf("muos")
		if a.TranslationStrategy != StrategyRetroArchROM {
			if roots != nil {
				t.Errorf("%s: firmware roots on a save folder Adapter", a.ID)
			}
			continue
		}
		if len(roots) != 3 || roots[0].Root != "{SYNCSAVE_ROOTFS}/run/muos/storage" || roots[0].SaveLayout != "save/file" || len(roots[0].Content) != 2 {
			t.Errorf("%s: muOS roots %+v", a.ID, roots)
		}
		if a.FirmwareRootsOf("") != nil {
			t.Errorf("%s: roots without a firmware", a.ID)
		}
	}
	// The group is every retroarch_rom Adapter, the generic one included,
	// however many the catalogue holds; no save folder Adapter (eden, a
	// port) is in it.
	var retro []string
	for _, a := range c.Adapters {
		if a.TranslationStrategy == StrategyRetroArchROM {
			retro = append(retro, a.ID)
		}
	}
	var group []string
	for _, a := range c.Group(RetroArchGroup) {
		group = append(group, a.ID)
	}
	if len(retro) < 2 || !slices.Equal(group, retro) || !slices.Contains(group, "retroarch") {
		t.Errorf("group retroarch %v, want the retroarch_rom Adapters %v, the generic one included", group, retro)
	}
	if g := c.Group("eden"); len(g) != 1 || g[0].ID != "eden" {
		t.Errorf("group eden %v", g)
	}
	if c.Group("nothing") != nil {
		t.Error("unknown name resolves to Adapters")
	}
}

// E06-REQ-08: a firmware root of an unknown firmware, on a save folder
// Adapter, off the template form, or reaching the deny list is refused;
// the schema refuses the same shapes.
func TestParseRejectsInvalidFirmwareRoots(t *testing.T) {
	sch := compileSchema(t)
	root := func(r map[string]any) func(m map[string]any) {
		return func(m map[string]any) {
			adapterByID(m, "retroarch-snes9x")["firmware_roots"] = map[string]any{"muos": []any{r}}
		}
	}
	cases := map[string]struct {
		change func(m map[string]any)
		schema bool // the schema refuses it too
	}{
		"unknown firmware": {func(m map[string]any) {
			adapterByID(m, "retroarch-snes9x")["firmware_roots"] = map[string]any{"knulli": []any{map[string]any{"root": "{SYNCSAVE_ROOTFS}/x", "save_layout": "saves"}}}
		}, false},
		"on eden": {func(m map[string]any) {
			adapterByID(m, "eden")["firmware_roots"] = map[string]any{"muos": []any{map[string]any{"root": "{SYNCSAVE_ROOTFS}/x", "save_layout": "saves"}}}
		}, true},
		"root without var":   {root(map[string]any{"root": "/run/muos", "save_layout": "save/file"}), true},
		"root parent":        {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/../etc", "save_layout": "save/file"}), false},
		"root reaches keys":  {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/keys", "save_layout": "save/file"}), false},
		"layout firmware":    {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt", "save_layout": "firmware/file"}), false},
		"layout placeholder": {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt", "save_layout": "{profile}"}), true},
		"content no var":     {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt", "save_layout": "save/file", "content": []any{"/mnt/ROMS"}}), true},
		"unknown field":      {root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt", "save_layout": "save/file", "extra": 1}), true},
		"firmware twice": {func(m map[string]any) {
			fw := m["firmwares"].([]any)[0]
			m["firmwares"] = []any{fw, fw}
		}, false},
		"firmware no marker": {func(m map[string]any) {
			m["firmwares"] = []any{map[string]any{"id": "muos", "os": "linux", "markers": []any{}}}
		}, true},
		"firmware bad marker": {func(m map[string]any) {
			m["firmwares"] = []any{map[string]any{"id": "muos", "os": "linux", "markers": []any{"/opt/muos"}}}
		}, true},
	}
	for name, tc := range cases {
		data := mutate(t, tc.change)
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
		if err := validateAgainstSchema(t, sch, data); tc.schema && err == nil {
			t.Errorf("%s: the schema accepts it", name)
		}
	}
	// Content folders hold ROMs on purpose: they are read for their hash
	// only, the deny list does not judge them.
	if _, err := Parse(mutate(t, root(map[string]any{"root": "{SYNCSAVE_ROOTFS}/mnt", "save_layout": "save/file", "content": []any{"{SYNCSAVE_ROOTFS}/mnt/ROMS/SFC"}}))); err != nil {
		t.Errorf("content folder refused: %v", err)
	}
}
