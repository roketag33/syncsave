package i18n

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// forbiddenBrandWords must never appear in the catalogue (E01-REQ-16).
var forbiddenBrandWords = []string{
	"nintendo", "switch", "gamecube", "wii", "game boy", "gameboy", "mario", "zelda", "pokémon", "pokemon",
}

// TestEmbeddedCatalogIsComplete is the "i18n completeness" check of the CI
// workflow (E01-REQ-31, INV-13).
func TestEmbeddedCatalogIsComplete(t *testing.T) {
	if err := Check(FS()); err != nil {
		t.Fatal(err)
	}
	cat, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cat.Has(ProductKey) {
		t.Fatalf("missing %s", ProductKey)
	}
}

func TestEmbeddedCatalogHasNoForbiddenBrandWords(t *testing.T) {
	cat, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, lang := range Languages {
		for _, key := range cat.Keys() {
			msg := strings.ToLower(cat.T(lang, key))
			for _, word := range forbiddenBrandWords {
				if strings.Contains(msg, word) {
					t.Errorf("%s %q contains the forbidden word %q", lang, key, word)
				}
			}
		}
	}
}

// copyCatalog returns an editable copy of the embedded catalogue.
func copyCatalog(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(FS(), path)
		if err != nil {
			return err
		}
		out[path] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func editFile(t *testing.T, fsys fstest.MapFS, name string, edit func(map[string]string)) {
	t.Helper()
	var values map[string]string
	if err := json.Unmarshal(fsys[name].Data, &values); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	edit(values)
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	fsys[name] = &fstest.MapFile{Data: data}
}

// E01-REQ-31: a key removed from one language fails the check and is named.
func TestCheckReportsMissingKey(t *testing.T) {
	fsys := copyCatalog(t)
	editFile(t, fsys, "es/landing.json", func(v map[string]string) { delete(v, "hero.title_a") })

	err := Check(fsys)
	if err == nil {
		t.Fatal("Check passed with a key missing in es")
	}
	if !strings.Contains(err.Error(), `es: missing key "hero.title_a"`) {
		t.Errorf("error does not name the missing key: %v", err)
	}
	if _, err := LoadFS(fsys); err == nil {
		t.Error("LoadFS accepted an incomplete catalogue")
	}
}

func TestCheckReportsPlaceholderMismatch(t *testing.T) {
	fsys := copyCatalog(t)
	editFile(t, fsys, "fr/landing.json", func(v map[string]string) { v["conflict.title"] = "Deux versions de {jeu}" })

	err := Check(fsys)
	if err == nil || !strings.Contains(err.Error(), `"conflict.title"`) {
		t.Fatalf("expected a placeholder mismatch on conflict.title, got %v", err)
	}
}

func TestCheckReportsOtherProblems(t *testing.T) {
	empty := copyCatalog(t)
	editFile(t, empty, "en/common.json", func(v map[string]string) { v["back.home"] = "  " })
	if err := Check(empty); err == nil || !strings.Contains(err.Error(), "empty message") {
		t.Errorf("empty message: got %v", err)
	}

	dup := copyCatalog(t)
	dup["fr/extra.json"] = &fstest.MapFile{Data: []byte(`{"back.home": "Accueil"}`)}
	if err := Check(dup); err == nil || !strings.Contains(err.Error(), "already defined") {
		t.Errorf("duplicate key: got %v", err)
	}

	nested := copyCatalog(t)
	nested["en/nested.json"] = &fstest.MapFile{Data: []byte(`{"a": {"b": "c"}}`)}
	if err := Check(nested); err == nil {
		t.Error("nested object: expected an error")
	}

	missingLang := copyCatalog(t)
	delete(missingLang, "es/common.json")
	delete(missingLang, "es/landing.json")
	if err := Check(missingLang); err == nil || !strings.Contains(err.Error(), "es: no message file") {
		t.Errorf("missing language: got %v", err)
	}
}

func TestT(t *testing.T) {
	fsys := fstest.MapFS{}
	for _, lang := range Languages {
		fsys[lang+"/common.json"] = &fstest.MapFile{Data: []byte(
			`{"product.name": "Prod-` + lang + `", "greet": "{product} says hi to {name}", "plain": "plain ` + lang + `"}`)}
	}
	cat, err := LoadFS(fsys)
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if got := cat.T("fr", "greet", "name", "Sam"); got != "Prod-fr says hi to Sam" {
		t.Errorf("T(fr, greet) = %q", got)
	}
	if got := cat.T("es", "greet"); got != "Prod-es says hi to {name}" {
		t.Errorf("missing argument should stay visible: %q", got)
	}
	if got := cat.T("de", "plain"); got != "plain en" {
		t.Errorf("unknown language should fall back to en: %q", got)
	}
	if got := cat.T("en", "nope"); got != "nope" {
		t.Errorf("unknown key should return the key: %q", got)
	}
}

func TestPlaceholders(t *testing.T) {
	got := Placeholders("{b} and {a} and {b} but not { c } nor {1x}")
	if strings.Join(got, ",") != "a,b" {
		t.Errorf("Placeholders = %v", got)
	}
}

func TestSupported(t *testing.T) {
	for _, lang := range []string{"en", "fr", "es"} {
		if !Supported(lang) {
			t.Errorf("%s should be supported", lang)
		}
	}
	for _, lang := range []string{"", "de", "EN", "fr-FR"} {
		if Supported(lang) {
			t.Errorf("%q should not be supported", lang)
		}
	}
}
