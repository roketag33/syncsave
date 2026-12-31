package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
)

// romSaveCatalog adds two invented emulators of the rom_sav strategy: one of
// cartridges, whose saves are beside the ROMs, and one of discs, with a card
// per game in a folder of its own.
func romSaveCatalog(t *testing.T) *adapters.Catalog {
	t.Helper()
	add := func(id, system, layout, pattern, rule string, exts ...string) func(map[string]any) {
		return func(m map[string]any) {
			raw, err := json.Marshal(map[string]any{
				"id": id, "display_name": id, "system": system, "format_family": system + "-invented",
				"key_family": "rom-hash", "translation_strategy": "rom_sav", "slot": "battery",
				"roots": map[string]any{"windows": []string{"{APPDATA}/" + id}}, "save_layout": layout,
				"profile_pattern": "^device$", "title_pattern": adapters.RetroArchTitlePattern,
				"save_patterns": []string{pattern}, "stability_seconds": 5, "rom_extensions": exts, "rom_hash": rule,
			})
			if err != nil {
				t.Fatal(err)
			}
			var a map[string]any
			if err := json.Unmarshal(raw, &a); err != nil {
				t.Fatal(err)
			}
			m["adapters"] = append(m["adapters"].([]any), a)
		}
	}
	c, err := adapters.Parse(catalogtest.Catalog(t, 2,
		add("invented-gba", "gba", ".", "*.sav", "plain", ".gba"),
		add("invented-disc", "psx", "memcards", "*_1.mcd", "name", ".chd", ".cue")))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func romSaveScan(t *testing.T, env Env, id string) Emulator {
	t.Helper()
	res, err := Detect(romSaveCatalog(t), env)
	if err != nil {
		t.Fatal(err)
	}
	return emulator(t, res, id)
}

// A game on disc is known by the name of its card, without its ROM: the same
// card has the same key on two devices. Only the first card of a game is one.
func TestROMSaveNamedCards(t *testing.T) {
	dir := t.TempDir()
	env := envOf("windows", map[string]string{"APPDATA": dir})
	cards, roms := filepath.Join(dir, "invented-disc", "memcards"), filepath.Join(dir, "Roms", "psx")
	writeAll(t, cards, map[string][]byte{
		"Invented Quest (Europe)_1.mcd": []byte("card"), "Invented Quest (Europe)_2.mcd": []byte("second slot"), "shared.txt": []byte("no card"),
	})
	id := romhash.NameHash("invented quest (europe)")
	e := romSaveScan(t, env, "invented-disc")
	if len(e.Saves) != 1 || !slices.Equal(e.FileDirs, []string{cards}) {
		t.Fatalf("%+v", e)
	}
	s := e.Saves[0]
	if s.File != "Invented Quest (Europe)_1.mcd" || s.TitleID != id || s.ROMHash != id || s.Name != "Invented Quest" ||
		s.Key.System != "psx" || s.Key.Validate() != nil {
		t.Errorf("%+v", s)
	}

	// The account has the save of a game whose disc is here and that never ran.
	writeAll(t, roms, map[string][]byte{"Second Quest.chd": []byte("disc"), "Third Quest.cue": []byte("disc")})
	second := romhash.NameHash("Second Quest")
	env.ContentRoots = map[string][]string{"invented-disc": {roms}}
	env.Wanted = map[string]map[string]bool{"invented-disc": {second: true, id: true, romhash.NameHash("Not here"): true}}
	e = romSaveScan(t, env, "invented-disc")
	i := slices.IndexFunc(e.Saves, func(s Save) bool { return s.Vacant })
	if len(e.Saves) != 2 || i < 0 {
		t.Fatalf("%+v", e.Saves)
	}
	if v := e.Saves[i]; v.File != "Second Quest_1.mcd" || v.Dir != cards || v.TitleID != second {
		t.Errorf("vacant: %+v", v)
	}
}

// A folder of ROMs linked by hand: each cartridge gives its hash to the save
// beside it, the save of another system is left out, and one without a ROM
// waits for the player.
func TestROMSaveBesideROMs(t *testing.T) {
	dir := t.TempDir()
	env := envOf("windows", map[string]string{"APPDATA": filepath.Join(dir, "none")})
	rom, never := make([]byte, 4096), append(make([]byte, 4096), 1)
	writeAll(t, dir, map[string][]byte{
		"Advance.gba": rom, "Advance.sav": []byte("battery"), "Alone.sav": []byte("no ROM"),
		"Double.nds": ndsROM, "Double.sav": ndsSave, "sub/Never.gba": never,
	})
	env.ManualRoots = map[string]string{"invented-gba": dir}
	hash := romhash.Sum(romhash.RulePlain, never)
	env.Wanted = map[string]map[string]bool{"invented-gba": {hash: true}}
	e := romSaveScan(t, env, "invented-gba")
	got := savesByFile(e)
	base := filepath.Base(dir)
	if s := got[base+"/Advance.sav"]; s.ROMHash != romhash.Sum(romhash.RulePlain, rom) || s.Vacant {
		t.Errorf("Advance: %+v", s)
	}
	if s, ok := got[base+"/Alone.sav"]; !ok || s.ROMHash != "" || s.TitleID != "alone" {
		t.Errorf("Alone: %+v", s)
	}
	if _, ok := got[base+"/Double.sav"]; ok {
		t.Error("the save of another system was taken")
	}
	if s, ok := got["sub/Never.sav"]; ok {
		t.Errorf("a place with doubts: %+v", s)
	}
	if len(e.Saves) != 2 {
		t.Errorf("%d saves: %+v", len(e.Saves), e.Saves)
	}

	// Every save is beside its ROM: the first one of a game goes there too.
	if err := os.Remove(filepath.Join(dir, "Alone.sav")); err != nil {
		t.Fatal(err)
	}
	if v := savesByFile(romSaveScan(t, env, "invented-gba"))["sub/Never.sav"]; !v.Vacant || v.TitleID != hash {
		t.Errorf("vacant: %+v", v)
	}
}
