package web

import (
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/i18n"
)

// negotiateLanguage picks the supported language that the Accept-Language
// header prefers, or the default language. Equal weights keep the header
// order; q=0 excludes a language.
func negotiateLanguage(header string) string {
	best, bestQ := i18n.DefaultLanguage, 0.0
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(strings.TrimSpace(tag), "-")
		primary = strings.ToLower(primary)
		if !i18n.Supported(primary) {
			continue
		}
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(p), "=")
			if !ok || strings.ToLower(strings.TrimSpace(name)) != "q" {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed < 0 || parsed > 1 {
				parsed = 0
			}
			q = parsed
		}
		if q > bestQ {
			best, bestQ = primary, q
		}
	}
	return best
}

// pathLanguage returns the language of the first path segment, if supported.
func pathLanguage(path string) (string, bool) {
	segment, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	return segment, i18n.Supported(segment)
}
