package detect

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func embedded(t *testing.T) *adapters.Catalog {
	t.Helper()
	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func windowsEnv(appdata string) Env {
	return Env{OS: "windows", Getenv: synthtest.Env(appdata)}
}

// E02-REQ-01, E02-REQ-02, E02-REQ-05, INV-14: Eden and Lichii found
// without any path typed, with the same two games under the same profile.
func TestDetectEdenAndLichii(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)

	res, err := Detect(embedded(t), windowsEnv(appdata))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(res.Emulators) != 2 {
		t.Fatalf("found %d emulators, want 2", len(res.Emulators))
	}
	keys := map[protocol.SaveKey][]string{}
	for i, want := range []string{"eden", "lichii"} {
		emu := res.Emulators[i]
		if emu.Adapter.ID != want || emu.Method != MethodAuto {
			t.Errorf("emulator %d = %s (%s), want %s (auto)", i, emu.Adapter.ID, emu.Method, want)
		}
		if emu.Root != filepath.Join(appdata, want) {
			t.Errorf("%s: root %q", want, emu.Root)
		}
		if !slices.Equal(emu.Profiles, []string{synthtest.ProfileA}) {
			t.Errorf("%s: profiles %v", want, emu.Profiles)
		}
		if len(emu.Saves) != 2 {
			t.Fatalf("%s: %d saves, want 2", want, len(emu.Saves))
		}
		for _, s := range emu.Saves {
			keys[s.Key] = append(keys[s.Key], emu.Adapter.ID)
			if !isDirectory(s.Dir) {
				t.Errorf("%s: save folder %q is not a folder", want, s.Dir)
			}
		}
	}
	// Two Saves, each with the two Bindings of Eden and Lichii.
	if len(keys) != 2 {
		t.Fatalf("got %d distinct keys, want 2: %v", len(keys), keys)
	}
	for _, title := range []string{synthtest.TitleA, synthtest.TitleB} {
		k := protocol.SaveKey{System: "switch", TitleID: title, FormatFamily: "switch-save-fs", Slot: "account"}
		if !slices.Equal(keys[k], []string{"eden", "lichii"}) {
			t.Errorf("key %+v bound to %v, want [eden lichii]", k, keys[k])
		}
	}
}

// An absent emulator is not listed and is not an error.
func TestDetectAbsentEmulator(t *testing.T) {
	appdata := t.TempDir()
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "x"})
	res, err := Detect(embedded(t), windowsEnv(appdata))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(res.Emulators) != 1 || res.Emulators[0].Adapter.ID != "eden" {
		t.Fatalf("emulators = %+v, want only eden", res.Emulators)
	}

	// No APPDATA, or another OS: nothing found, no error.
	for _, env := range []Env{{OS: "windows", Getenv: func(string) string { return "" }}, {OS: "linux", Getenv: synthtest.Env(appdata)}} {
		res, err := Detect(embedded(t), env)
		if err != nil || len(res.Emulators) != 0 {
			t.Errorf("env %s: emulators %+v, err %v; want none", env.OS, res.Emulators, err)
		}
	}
}

// E02-REQ-02: detection never creates a folder, even where the layout is
// incomplete.
func TestDetectCreatesNothing(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	// An Eden-like folder with no save layout at all, and a manual root
	// that does not exist.
	if err := os.MkdirAll(filepath.Join(appdata, "lichii-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, appdata)
	env := windowsEnv(appdata)
	env.ManualRoots = map[string]string{"lichii": filepath.Join(appdata, "lichii-empty")}
	if _, err := Detect(embedded(t), env); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	env.ManualRoots = map[string]string{"lichii": filepath.Join(appdata, "missing")}
	if _, err := Detect(embedded(t), env); err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if after := snapshot(t, appdata); !slices.Equal(before, after) {
		t.Fatalf("detection changed the tree:\nbefore %v\nafter  %v", before, after)
	}
}

// E02-REQ-02, E02-REQ-03: every profile folder is listed; the all-zero
// profile and folders that are not profiles are skipped.
func TestDetectProfiles(t *testing.T) {
	appdata := t.TempDir()
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileB, synthtest.TitleB, map[string]string{"save.bin": "b"})
	synthtest.SwitchSave(t, appdata, "eden", strings.Repeat("0", 32), synthtest.TitleA, map[string]string{"save.bin": "device"})
	synthtest.SwitchSave(t, appdata, "eden", "not-a-profile", synthtest.TitleA, map[string]string{"save.bin": "x"})
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, "notatitle", map[string]string{"save.bin": "x"})

	res, err := Detect(embedded(t), windowsEnv(appdata))
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	emu := res.Emulators[0]
	if !slices.Equal(emu.Profiles, []string{synthtest.ProfileB, synthtest.ProfileA}) &&
		!slices.Equal(emu.Profiles, []string{synthtest.ProfileA, synthtest.ProfileB}) {
		t.Fatalf("profiles = %v", emu.Profiles)
	}
	if !slices.IsSorted(emu.Profiles) {
		t.Errorf("profiles are not sorted: %v", emu.Profiles)
	}
	if got := emu.SavesOf(synthtest.ProfileA); len(got) != 1 || got[0].TitleID != synthtest.TitleA {
		t.Errorf("saves of profile A = %+v", got)
	}
	if got := emu.SavesOf(synthtest.ProfileB); len(got) != 1 || got[0].TitleID != synthtest.TitleB {
		t.Errorf("saves of profile B = %+v", got)
	}
}

// TitleIDs are canonical in upper case, whatever the folder case.
func TestDetectCanonicalTitle(t *testing.T) {
	appdata := t.TempDir()
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, strings.ToLower(synthtest.TitleA), map[string]string{"save.bin": "a"})
	res, err := Detect(embedded(t), windowsEnv(appdata))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Emulators[0].Saves[0].Key.TitleID; got != synthtest.TitleA {
		t.Errorf("TitleID = %q, want %q", got, synthtest.TitleA)
	}
}

// E02-REQ-22: a manual root is found with the manual method and wins over
// the default location.
func TestDetectManualRoot(t *testing.T) {
	appdata := t.TempDir()
	elsewhere := t.TempDir()
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	synthtest.SwitchSave(t, elsewhere, "portable-lichii", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})

	env := windowsEnv(appdata)
	env.ManualRoots = map[string]string{"lichii": filepath.Join(elsewhere, "portable-lichii")}
	res, err := Detect(embedded(t), env)
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]Method{}
	for _, e := range res.Emulators {
		methods[e.Adapter.ID] = e.Method
	}
	if methods["eden"] != MethodAuto || methods["lichii"] != MethodManual {
		t.Errorf("methods = %v, want eden auto and lichii manual", methods)
	}
}

// deniedCatalog has two Adapters that Parse accepts but that reach the deny
// list on a device: jx, whose layout starts with "system", linked by hand
// to a folder named "nand"; jy, whose game ids may start with "scph".
const deniedCatalog = `{
  "format_version": 0, "catalog_version": 1, "min_daemon_version": "0.1.0",
  "adapters": [
    {
      "id": "jx", "display_name": "JX", "system": "switch", "format_family": "switch-save-fs",
      "key_family": "switch-title-id", "translation_strategy": "eden_profile_uuid", "slot": "account",
      "roots": {"windows": ["{APPDATA}/jx"]},
      "save_layout": "system/save/{profile}/{title_id}",
      "profile_pattern": "^[0-9A-Fa-f]{32}$", "title_pattern": "^[0-9A-Fa-f]{16}$",
      "save_patterns": ["**"], "stability_seconds": 0
    },
    {
      "id": "jy", "display_name": "JY", "system": "switch", "format_family": "switch-save-fs",
      "key_family": "switch-title-id", "translation_strategy": "eden_profile_uuid", "slot": "account",
      "roots": {"windows": ["{APPDATA}/jy"]},
      "save_layout": "{profile}/{title_id}",
      "profile_pattern": "^[0-9A-Fa-f]{32}$", "title_pattern": "^[0-9A-Za-z]{16}$",
      "save_patterns": ["**"], "stability_seconds": 0
    }
  ]
}`

// INV-2: detection skips every folder whose path, the end of the root
// joined to its real path, reaches the deny list, real profile and game ids
// included, and logs it with the Adapter only, never a path. What the deny
// list does not name is still found.
func TestDetectSkipsFoldersOfTheDenyList(t *testing.T) {
	c, err := adapters.Parse([]byte(deniedCatalog))
	if err != nil {
		t.Fatalf("the catalogue of the test must parse: %v", err)
	}
	appdata, elsewhere := t.TempDir(), t.TempDir()
	write := func(parts ...string) {
		t.Helper()
		dir := filepath.Join(parts...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "save.bin"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// jx linked by hand to a folder named nand: nand/system/save/...
	write(elsewhere, "nand", "system", "save", synthtest.ProfileA, synthtest.TitleA)
	// jy: a game id that starts with scph, next to a plain one.
	write(appdata, "jy", synthtest.ProfileA, "SCPH000000000001")
	write(appdata, "jy", synthtest.ProfileA, synthtest.TitleA)

	logs := &bytes.Buffer{}
	env := windowsEnv(appdata)
	env.ManualRoots = map[string]string{"jx": filepath.Join(elsewhere, "nand")}
	env.Logger = slog.New(slog.NewJSONHandler(logs, nil))
	res, err := Detect(c, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Emulators) != 2 {
		t.Fatalf("found %d emulators, want 2", len(res.Emulators))
	}
	jx, jy := res.Emulators[0], res.Emulators[1]
	if jx.Adapter.ID != "jx" || jx.Method != MethodManual {
		t.Fatalf("first emulator %s (%s), want jx (manual)", jx.Adapter.ID, jx.Method)
	}
	if len(jx.Saves) != 0 || len(jx.Profiles) != 0 || len(jx.Parents) != 0 {
		t.Errorf("jx under nand/system: saves %+v, profiles %v, parents %+v; want none", jx.Saves, jx.Profiles, jx.Parents)
	}
	if len(jy.Saves) != 1 || jy.Saves[0].TitleID != synthtest.TitleA {
		t.Errorf("jy saves %+v, want only %s", jy.Saves, synthtest.TitleA)
	}
	out := logs.String()
	for _, want := range []string{"folders skipped", `"adapter":"jx"`, `"adapter":"jy"`} {
		if !strings.Contains(out, want) {
			t.Errorf("the logs lack %s:\n%s", want, out)
		}
	}
	for _, p := range []string{appdata, elsewhere} {
		escaped, _ := json.Marshal(p)
		if strings.Contains(out, p) || strings.Contains(out, strings.Trim(string(escaped), `"`)) {
			t.Errorf("the logs name a path:\n%s", out)
		}
	}

	// The same layout under a folder that is not named nand is found.
	write(elsewhere, "portable", "system", "save", synthtest.ProfileA, synthtest.TitleA)
	env.ManualRoots = map[string]string{"jx": filepath.Join(elsewhere, "portable")}
	res, err = Detect(c, env)
	if err != nil {
		t.Fatal(err)
	}
	if saves := res.Emulators[0].Saves; len(saves) != 1 || saves[0].TitleID != synthtest.TitleA {
		t.Errorf("jx under portable/system: saves %+v, want %s", saves, synthtest.TitleA)
	}
}

func isDirectory(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// snapshot lists every path under root with its kind.
func snapshot(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		kind := "f"
		if d.IsDir() {
			kind = "d"
		}
		out = append(out, kind+" "+filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Every profile folder that holds save folders is a parent, even when the
// save folder of a game is absent (a write interrupted by a crash leaves it
// aside there): the Daemon looks for leftovers in it.
func TestDetectParents(t *testing.T) {
	appdata := t.TempDir()
	synthtest.SwitchSave(t, appdata, "eden", synthtest.ProfileA, synthtest.TitleA, map[string]string{"save.bin": "a"})
	emptyProfile := filepath.Join(appdata, "eden", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileB)
	if err := os.MkdirAll(emptyProfile, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Detect(embedded(t), windowsEnv(appdata))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Emulators[0].Parents
	want := map[string]string{
		synthtest.ProfileA: filepath.Join(appdata, "eden", filepath.FromSlash(synthtest.SaveRoot), synthtest.ProfileA),
		synthtest.ProfileB: emptyProfile,
	}
	if len(got) != len(want) {
		t.Fatalf("parents = %+v", got)
	}
	for _, p := range got {
		if p.Dir != want[p.ProfileID] || p.TitleID != "" || p.Name != "" {
			t.Errorf("parent %+v, want %s", p, want[p.ProfileID])
		}
	}
}
