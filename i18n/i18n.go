// Package i18n holds the message catalogue shared by every surface (AD-22):
// i18n/{en,fr,es}/*.json, flat stable keys, ICU simple arguments such as
// {name}. The {product} argument is always resolved from the product.name
// message, so that renaming the product only touches the catalogue.
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

//go:embed en/*.json fr/*.json es/*.json
var embedded embed.FS

// Languages are the supported languages, in display order. The first one is
// the default.
var Languages = []string{"en", "fr", "es"}

// DefaultLanguage is used when no supported language matches.
const DefaultLanguage = "en"

// ProductKey is the message that names the product; {product} resolves to it.
const ProductKey = "product.name"

var placeholderPattern = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Catalog is a loaded, checked message catalogue.
type Catalog struct {
	messages map[string]map[string]string // language -> key -> message
}

// FS returns the embedded catalogue files.
func FS() fs.FS { return embedded }

// Load loads and checks the embedded catalogue.
func Load() (*Catalog, error) { return LoadFS(embedded) }

// LoadFS loads and checks the catalogue found in fsys.
func LoadFS(fsys fs.FS) (*Catalog, error) {
	messages, err := read(fsys)
	if err != nil {
		return nil, err
	}
	if err := check(messages); err != nil {
		return nil, err
	}
	return &Catalog{messages: messages}, nil
}

// Check reports every problem of the catalogue in fsys: unreadable files,
// a key defined in two files of one language (a key repeated inside one
// file is not detected: the JSON decoder keeps the last value), empty messages, a key missing in one language, and
// arguments that differ between languages. It returns nil when the catalogue
// is complete.
func Check(fsys fs.FS) error {
	messages, err := read(fsys)
	if err != nil {
		return err
	}
	return check(messages)
}

// Supported reports whether lang is one of Languages.
func Supported(lang string) bool { return slices.Contains(Languages, lang) }

// Keys returns every key of the catalogue, sorted.
func (c *Catalog) Keys() []string {
	keys := make([]string, 0, len(c.messages[DefaultLanguage]))
	for k := range c.messages[DefaultLanguage] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Has reports whether key exists.
func (c *Catalog) Has(key string) bool {
	_, ok := c.messages[DefaultLanguage][key]
	return ok
}

// T returns the message key in lang with its arguments replaced. args holds
// name/value pairs: T("fr", "conflict.title", "game", "Jeu A"). {product}
// resolves to product.name. An unknown language falls back to the default
// language; an unknown key returns the key itself.
func (c *Catalog) T(lang, key string, args ...string) string {
	msgs, ok := c.messages[lang]
	if !ok {
		lang = DefaultLanguage
		msgs = c.messages[lang]
	}
	msg, ok := msgs[key]
	if !ok {
		return key
	}
	if !strings.Contains(msg, "{") {
		return msg
	}
	values := map[string]string{"product": msgs[ProductKey]}
	for i := 0; i+1 < len(args); i += 2 {
		values[args[i]] = args[i+1]
	}
	return placeholderPattern.ReplaceAllStringFunc(msg, func(m string) string {
		if v, ok := values[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// Placeholders returns the argument names used by msg, sorted and unique.
func Placeholders(msg string) []string {
	var names []string
	for _, m := range placeholderPattern.FindAllStringSubmatch(msg, -1) {
		if !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	sort.Strings(names)
	return names
}

// read loads every <lang>/*.json file of fsys. Each file is a flat JSON
// object of string messages.
func read(fsys fs.FS) (map[string]map[string]string, error) {
	var problems []string
	messages := make(map[string]map[string]string, len(Languages))
	origin := map[string]string{} // lang/key -> file
	for _, lang := range Languages {
		messages[lang] = map[string]string{}
		files, err := fs.Glob(fsys, lang+"/*.json")
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			problems = append(problems, fmt.Sprintf("%s: no message file", lang))
			continue
		}
		for _, file := range files {
			data, err := fs.ReadFile(fsys, file)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", file, err))
				continue
			}
			var values map[string]string
			if err := json.Unmarshal(data, &values); err != nil {
				problems = append(problems, fmt.Sprintf("%s: must be a flat JSON object of strings: %v", file, err))
				continue
			}
			for key, msg := range values {
				if prev, dup := origin[lang+"/"+key]; dup {
					problems = append(problems, fmt.Sprintf("%s: key %q already defined in %s", file, key, path.Base(prev)))
					continue
				}
				origin[lang+"/"+key] = file
				messages[lang][key] = msg
			}
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, errors.New("i18n catalogue:\n  " + strings.Join(problems, "\n  "))
	}
	return messages, nil
}

func check(messages map[string]map[string]string) error {
	var problems []string
	all := map[string]bool{}
	for _, lang := range Languages {
		for key := range messages[lang] {
			all[key] = true
		}
	}
	for key := range all {
		var reference []string
		referenceLang := ""
		for _, lang := range Languages {
			msg, ok := messages[lang][key]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: missing key %q", lang, key))
				continue
			}
			if strings.TrimSpace(msg) == "" {
				problems = append(problems, fmt.Sprintf("%s: empty message for key %q", lang, key))
			}
			names := Placeholders(msg)
			if referenceLang == "" {
				reference, referenceLang = names, lang
				continue
			}
			if !slices.Equal(names, reference) {
				problems = append(problems, fmt.Sprintf("%s: key %q uses arguments %v, %s uses %v",
					lang, key, names, referenceLang, reference))
			}
		}
	}
	if !all[ProductKey] {
		problems = append(problems, fmt.Sprintf("missing key %q", ProductKey))
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return errors.New("i18n catalogue is incomplete:\n  " + strings.Join(problems, "\n  "))
	}
	return nil
}
