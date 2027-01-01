package adapters

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/catalog"
)

// E10-REQ-20: the embedded catalogue declares melonDS, RetroArch and Eden for
// Android, and matches its schema.
func TestEmbeddedCatalogDeclaresAndroid(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for id, pkg := range map[string]string{"melonds": "me.magnum.melonds", "retroarch": "com.retroarch", "eden": "dev.eden.eden_emulator"} {
		app, ok := c.AndroidApp(id)
		if !ok || !strings.Contains(strings.Join(app.Packages, " "), pkg) {
			t.Errorf("%s: %+v", id, app)
		}
	}
	// Every RetroArch Adapter is there: a new one must not be forgotten.
	app, _ := c.AndroidApp("retroarch")
	for _, a := range c.Adapters {
		if a.TranslationStrategy == StrategyRetroArchROM && !strings.Contains(strings.Join(app.Adapters, " "), a.ID) {
			t.Errorf("%s is not read on Android", a.ID)
		}
	}
	for _, a := range c.Adapters {
		// Only what exists nowhere else has one: a catalogue wants a root, and
		// the player shows the folder on Android anyway.
		if a.Roots["android"] != nil && len(a.Roots) > 1 {
			t.Errorf("%s has a root for Android", a.ID)
		}
		if a.Roots["android"] != nil && !slices.ContainsFunc(c.AndroidApps, func(app AndroidApp) bool { return slices.Contains(app.Adapters, a.ID) }) {
			t.Errorf("%s is of no application", a.ID)
		}
	}
}

func TestAndroidAppsRefused(t *testing.T) {
	sch := compileSchema(t)
	at := func(change func(app map[string]any)) []byte {
		var m map[string]any
		if err := json.Unmarshal(catalog.V0(), &m); err != nil {
			t.Fatal(err)
		}
		change(m["android_apps"].([]any)[0].(map[string]any))
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	start := func(s map[string]any) func(map[string]any) {
		return func(app map[string]any) { app["starts"] = []any{s} }
	}
	for name, c := range map[string]struct {
		change func(map[string]any)
		schema bool // the schema refuses it too
	}{
		"unknown adapter":       {func(a map[string]any) { a["adapters"] = []any{"none"} }, false},
		"adapter of another":    {func(a map[string]any) { a["adapters"] = []any{"eden"} }, false},
		"package of another":    {func(a map[string]any) { a["packages"] = []any{"com.retroarch"} }, false},
		"not a package":         {func(a map[string]any) { a["packages"] = []any{"melonds"} }, true},
		"id of another":         {func(a map[string]any) { a["id"] = "eden" }, false},
		"no start":              {func(a map[string]any) { a["starts"] = []any{} }, true},
		"conditional last":      {start(map[string]any{"storage": ".", "permission": "a.b"}), false},
		"climbing":              {start(map[string]any{"storage": "../x"}), false},
		"absolute":              {start(map[string]any{"storage": "/sdcard"}), false},
		"root without provider": {start(map[string]any{"root": "root"}), true},
		"two places":            {start(map[string]any{"storage": ".", "authority": "a.b", "root": "r"}), true},
		"screens alone":         {func(a map[string]any) { delete(a, "game_screens") }, true},
		"screen in both lists":  {func(a map[string]any) { a["game_screens"] = a["left_screens"] }, false},
		"not a screen":          {func(a map[string]any) { a["game_screens"] = []any{"Game"} }, true},
		"other placeholder":     {start(map[string]any{"authority": "{app}.user", "root": "r"}), false},
	} {
		raw := at(c.change)
		if _, err := Parse(raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if err := validateAgainstSchema(t, sch, raw); c.schema && err == nil {
			t.Errorf("%s: accepted by the schema", name)
		}
	}
	// The published 0.1.0 does not know the field.
	raw := at(func(map[string]any) {})
	c, err := Parse([]byte(strings.Replace(string(raw), `"min_daemon_version":"0.5.0"`, `"min_daemon_version":"0.1.0"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	c.Adapters = c.Adapters[:1]
	c.Adapters[0].Portable = nil
	if err := c.CheckFeaturesDaemon(); err == nil || !strings.Contains(err.Error(), "android_apps") {
		t.Errorf("android_apps at 0.1.0: %v", err)
	}
}
