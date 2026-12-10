package adapters

import (
	"strings"
	"testing"
)

// samplePort returns a copy of the Adapter of Ship of Harkinian of m with
// another id, format family, game_id (and the title_pattern that accepts it
// alone) and system.
func samplePort(t *testing.T, m map[string]any, id, family, gameID, system string) map[string]any {
	t.Helper()
	other := map[string]any{}
	for k, v := range adapterOf(t, m, "ship-of-harkinian") {
		other[k] = v
	}
	other["id"], other["format_family"], other["game_id"], other["system"] = id, family, gameID, system
	other["title_pattern"] = "^" + strings.ReplaceAll(gameID, ".", `\.`) + "$"
	other["game_name"] = "Synthetic Port"
	return other
}

// Follow-up review of story 3.4: the game_id of a port names one Game. Two
// ports of one game_id share their system and their family of Save; a port
// never takes a game id another Adapter of its system gives (a disc serial
// of Dolphin, a folder of PPSSPP), while a lower-case reference of
// RetroArch never meets it.
func TestParseRejectsPortGameCollisions(t *testing.T) {
	add := func(m map[string]any, a map[string]any) { m["adapters"] = append(m["adapters"].([]any), a) }
	refused := map[string]func(m map[string]any){
		"two ports, two families": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "n64-sample-save", "SOH", "n64"))
		},
		"two ports, two systems": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "n64-soh-save", "SOH", "pc"))
		},
		"a disc serial of dolphin": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "gc-sample-save", "GALE01", "gc"))
		},
		"a folder of ppsspp": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "psp-sample-save", "ULUS10041", "psp"))
		},
	}
	for name, change := range refused {
		_, err := Parse(mutate(t, change))
		if err == nil || !strings.Contains(err.Error(), "game_id") {
			t.Errorf("%s: Parse = %v, want a refusal that names the game_id", name, err)
		}
	}
	allowed := map[string]func(m map[string]any){
		"a second Adapter of one port": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "n64-soh-save", "SOH", "n64"))
		},
		"a port of a disc system, its own id": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "gc-sample-save", "TP-DUSK", "gc"))
		},
		"a port of a RetroArch system": func(m map[string]any) {
			add(m, samplePort(t, m, "sample-port", "snes-sample-save", "SMW", "snes"))
		},
	}
	for name, change := range allowed {
		if _, err := Parse(mutate(t, change)); err != nil {
			t.Errorf("%s: unexpected refusal: %v", name, err)
		}
	}
}

// AD-09, follow-up review of story 3.4: a received catalogue that drops the
// Adapter of a port and adds another one of its family keeps its game_id:
// otherwise the Saves of the port would move to another key.
func TestKeepsPortGamesOfAFamily(t *testing.T) {
	prev, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	replace := func(gameID string) *Catalog {
		t.Helper()
		c, err := Parse(mutate(t, func(m map[string]any) {
			fork := samplePort(t, m, "soh-fork", "n64-soh-save", gameID, "n64")
			var kept []any
			for _, a := range m["adapters"].([]any) {
				if a.(map[string]any)["id"] != "ship-of-harkinian" {
					kept = append(kept, a)
				}
			}
			m["adapters"] = append(kept, fork)
		}))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	if err := replace("SOHX").KeepsKeysOf(prev); err == nil || !strings.Contains(err.Error(), "game_id") {
		t.Errorf("a family of port renamed: %v", err)
	}
	if err := replace("SOH").KeepsKeysOf(prev); err != nil {
		t.Errorf("a family of port kept: %v", err)
	}
}
