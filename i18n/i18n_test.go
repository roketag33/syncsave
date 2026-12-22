package i18n

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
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

// switchEmulatorNames must never be named by the page (E01-REQ-34). The same
// list is kept in the tests of internal/server/web.
var switchEmulatorNames = []string{"eden", "lichii", "ryujinx", "yuzu", "suyu", "sudachi", "citron", "torzu"}

// words splits a message into lower-cased words: runs of Unicode letters and
// digits.
func words(msg string) []string {
	return strings.FieldsFunc(strings.ToLower(msg), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// pageMessageFiles are the catalogue files that the page renders. A future
// desktop catalogue may name Switch emulators; the page never does.
var pageMessageFiles = []string{"common.json", "landing.json", "purchase.json", "account.json", "download.json"}

// E01-REQ-34: no Switch emulator in the messages of the page, as a whole
// word, case ignored.
func TestEmbeddedCatalogNamesNoSwitchEmulator(t *testing.T) {
	for _, lang := range Languages {
		for _, file := range pageMessageFiles {
			name := lang + "/" + file
			data, err := fs.ReadFile(FS(), name)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			var messages map[string]string
			if err := json.Unmarshal(data, &messages); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for key, msg := range messages {
				for _, w := range words(msg) {
					if slices.Contains(switchEmulatorNames, w) {
						t.Errorf("%s %q names the Switch emulator %q", name, key, w)
					}
				}
			}
		}
	}
}

// assertNoWords fails for each message of lang that contains one of the
// banned words.
func assertNoWords(t *testing.T, lang string, banned []string) {
	t.Helper()
	cat, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, key := range cat.Keys() {
		for _, w := range words(cat.T(lang, key)) {
			if slices.Contains(banned, w) {
				t.Errorf("%s %q contains %q", lang, key, w)
			}
		}
	}
}

// E01-REQ-62: French addresses the visitor as "vous".
func TestEmbeddedCatalogFrenchUsesVous(t *testing.T) {
	assertNoWords(t, "fr", []string{"tu", "toi", "ton", "ta", "tes"})
}

// E01-REQ-63: Spanish is neutral and uses "tú", never "usted" nor "vosotros".
func TestEmbeddedCatalogSpanishUsesTu(t *testing.T) {
	assertNoWords(t, "es", []string{
		"usted", "ustedes", "vosotros", "vosotras", "vuestro", "vuestra", "vuestros", "vuestras",
	})
}

func TestWords(t *testing.T) {
	got := words("Eden, l'option «Ryujinx» et PCSX2 ; muOS-KNULLI.")
	want := []string{"eden", "l", "option", "ryujinx", "et", "pcsx2", "muos", "knulli"}
	if !slices.Equal(got, want) {
		t.Errorf("words = %v, want %v", got, want)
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
	// Every message file of the language goes, whatever the stories added
	// (landing, desktop, ...).
	for name := range missingLang {
		if strings.HasPrefix(name, "es/") {
			delete(missingLang, name)
		}
	}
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

// INV-13, story 1.2: every preorder.* key lives in landing.json of each
// language, with a message, and in no other file.
func TestEmbeddedCatalogHasEveryPreorderKey(t *testing.T) {
	keys := map[string][]string{} // key -> languages that define it
	for _, lang := range Languages {
		files, err := fs.Glob(FS(), lang+"/*.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			data, err := fs.ReadFile(FS(), name)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			var messages map[string]string
			if err := json.Unmarshal(data, &messages); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for key, msg := range messages {
				if !strings.HasPrefix(key, "preorder.") {
					continue
				}
				if name != lang+"/landing.json" {
					t.Errorf("%s: %s belongs in %s/landing.json", name, key, lang)
				}
				if strings.TrimSpace(msg) == "" {
					t.Errorf("%s: %s is empty", name, key)
				}
				keys[key] = append(keys[key], lang)
			}
		}
	}
	if len(keys) < 20 {
		t.Errorf("%d preorder.* keys, want the texts of ECR-04 and ECR-05", len(keys))
	}
	for key, langs := range keys {
		if len(langs) != len(Languages) {
			t.Errorf("%s exists in %v only", key, langs)
		}
	}
}
