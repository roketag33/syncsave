package adapters

import (
	"strings"
	"testing"
)

// Story 3.6: a catalogue that uses a strategy, a key family or
// alt_save_layout with a min_daemon_version older than the Daemons that
// read them is refused, naming the first feature in a stable order; at that
// version or later, it passes.
func TestCheckFeaturesDaemon(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CheckFeaturesDaemon(); err != nil {
		t.Errorf("embedded catalogue: %v", err)
	}
	at := func(version string, change func(m map[string]any)) *Catalog {
		t.Helper()
		parsed, err := Parse(mutate(t, func(m map[string]any) {
			m["min_daemon_version"] = version
			if change != nil {
				change(m)
			}
		}))
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	// The embedded catalogue at 0.0.9: retroarch_rom comes first.
	err = at("0.0.9", nil).CheckFeaturesDaemon()
	if err == nil || !strings.Contains(err.Error(), StrategyRetroArchROM) || !strings.Contains(err.Error(), "0.1.0") {
		t.Errorf("embedded at 0.0.9: %v", err)
	}
	// Only the Adapters of one feature left: that feature is named.
	only := func(ids ...string) func(m map[string]any) {
		return func(m map[string]any) {
			var kept []any
			for _, a := range m["adapters"].([]any) {
				for _, id := range ids {
					if a.(map[string]any)["id"] == id {
						// Almost every Adapter has one, of a later version.
						delete(a.(map[string]any), "portable")
						kept = append(kept, a)
					}
				}
			}
			m["adapters"] = kept
			delete(m, "compatible_format_families")
			delete(m, "firmwares")
			delete(m, "android_apps")
			delete(m, "cover_sources")
		}
	}
	// Story 6.1: the firmwares of the catalogue, and the firmware_roots of
	// an Adapter, need 0.1.0 as well.
	firmwaresOnly := func(m map[string]any) {
		fw := m["firmwares"]
		only("lichii")(m)
		m["firmwares"] = fw
	}
	if err := at("0.0.9", firmwaresOnly).CheckFeaturesDaemon(); err == nil || !strings.Contains(err.Error(), "firmwares") {
		t.Errorf("firmwares at 0.0.9: %v, want firmwares named", err)
	}
	if err := at("0.1.0", firmwaresOnly).CheckFeaturesDaemon(); err != nil {
		t.Errorf("firmwares at 0.1.0: %v", err)
	}
	cases := []struct {
		name   string
		change func(m map[string]any)
		want   string
	}{
		{"ryujinx", only("ryujinx"), StrategyRyujinxIMKVDB},
		{"ppsspp", only("ppsspp"), StrategyTitleFolder},
		{"pcsx2", only("pcsx2"), StrategyMemoryCardFile},
		{"dolphin-gc", only("dolphin-gc"), StrategyDolphinGCI},
		{"eden", only("eden"), "alt_save_layout"},
		// Story 3.4: the ports.
		{"ship-of-harkinian", only("ship-of-harkinian"), StrategyPortFolder},
		{"zelda64recomp", only("zelda64recomp"), StrategyPortFolder},
	}
	for _, w := range cases {
		err := at("0.0.9", w.change).CheckFeaturesDaemon()
		if err == nil || !strings.Contains(err.Error(), w.want) {
			t.Errorf("%s at 0.0.9: %v, want %q named", w.name, err, w.want)
		}
		if err := at("0.1.0", w.change).CheckFeaturesDaemon(); err != nil {
			t.Errorf("%s at 0.1.0: %v", w.name, err)
		}
	}
	// Story 3.7: what the published 0.1.0 does not read asks 0.2.0.
	for id, want := range map[string]string{
		"melonds": StrategyMelonDS, "retroarch-melondsds": "rom_hash nds", "retroarch-melonds": "rom_hash nds",
	} {
		alone := func(m map[string]any) {
			only(id)(m)
			delete(adapterOf(t, m, id), "firmware_roots")
		}
		if err := at("0.1.0", alone).CheckFeaturesDaemon(); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "0.2.0") {
			t.Errorf("%s at 0.1.0: %v, want %q named", id, err, want)
		}
		if err := at("0.2.0", alone).CheckFeaturesDaemon(); err != nil {
			t.Errorf("%s at 0.2.0: %v", id, err)
		}
	}
	// Without its portable folder, Lichii uses none of them: an old
	// min_daemon_version stays allowed.
	portable := func(m map[string]any) {
		only("lichii")(m)
		adapterOf(t, m, "lichii")["portable"] = []any{"user"}
	}
	if err := at("0.1.0", portable).CheckFeaturesDaemon(); err == nil || !strings.Contains(err.Error(), "portable") {
		t.Errorf("portable at 0.1.0: %v", err)
	}
	if err := at("0.0.1", only("lichii")).CheckFeaturesDaemon(); err != nil {
		t.Errorf("lichii at 0.0.1: %v", err)
	}
}
