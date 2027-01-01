package covers

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxTitle bounds the title of a game, in characters.
const maxTitle = 128

// regions are the ones of the names of the dumps (No-Intro, Redump).
var regions = []string{
	"Asia", "Australia", "Brazil", "Canada", "China", "Europe", "France", "Germany", "Hong Kong", "Italy", "Japan", "Korea",
	"Netherlands", "Russia", "Scandinavia", "Spain", "Sweden", "Taiwan", "UK", "USA", "World",
}

var (
	languages = regexp.MustCompile(`^[A-Z][a-z](-[A-Z][A-Za-z]+)?([,+][A-Z][a-z](-[A-Z][A-Za-z]+)?)*$`)
	// edition are the other marks of a dump that leave the game what it is.
	edition = regexp.MustCompile(`^(Rev [0-9A-Z]{1,3}|[vV][0-9]{1,2}(\.[0-9]{1,3}){0,2}|Disc [0-9]{1,2}|SGB Enhanced|GB Compatible|CGB\+SGB Enhanced|NDSi Enhanced|Rumble Version|Virtual Console)$`)
	marks   = regexp.MustCompile(`\s*(\(([^()]*)\)|\[([^\[\]]*)\])`)
	article = regexp.MustCompile(`^(The|A|An) (.+?)( - .*)?$`)
)

// Names are the names, as the dumps are named, under which the cover of a game
// file may be found: its title with its region, then with the regions that share
// the box. None when the name says something this function does not know: a
// patched game, a demo or a note of the player is not the game of the cover, and
// must not leave the device either.
func Names(file, lang string) []string {
	name := strings.TrimSuffix(file, path.Ext(file))
	if !utf8.ValidString(name) {
		return nil
	}
	title := strings.TrimSpace(name)
	if i := strings.IndexAny(name, "(["); i >= 0 {
		title = strings.TrimSpace(name[:i])
		if strings.TrimSpace(marks.ReplaceAllString(name[i:], "")) != "" {
			return nil
		}
		name = name[i:]
	} else {
		name = ""
	}
	if title == "" || utf8.RuneCountInString(title) > maxTitle || strings.ContainsAny(title, `/\`) ||
		strings.ContainsFunc(title, func(r rune) bool { return !unicode.IsPrint(r) }) || !strings.ContainsFunc(title, unicode.IsLetter) && !strings.ContainsFunc(title, unicode.IsDigit) {
		return nil
	}
	region, spoken := "", ""
	for _, m := range marks.FindAllStringSubmatch(name, -1) {
		tag := strings.TrimSpace(m[2])
		switch {
		case m[3] != "":
			if m[3] != "!" {
				return nil
			}
		case region == "" && isRegion(tag):
			region = tag
		case spoken == "" && languages.MatchString(tag):
			spoken = tag
		case edition.MatchString(tag):
		default:
			return nil
		}
	}
	var out []string
	add := func(t string) {
		if region != "" && spoken != "" {
			out = append(out, t+" ("+region+") ("+spoken+")")
		}
		for _, r := range boxes(region, lang) {
			if n := t + " (" + r + ")"; !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	// "The X - Y" is "X, The - Y" among the dumps.
	if m := article.FindStringSubmatch(title); m != nil {
		title = m[2] + ", " + m[1] + m[3]
	}
	add(title)
	return out
}

func isRegion(tag string) bool {
	for _, r := range strings.Split(tag, ", ") {
		if !slices.Contains(regions, r) {
			return false
		}
	}
	return true
}

// boxes are the regions whose box goes for a game of region, its own first; with
// none, those of the language of the player.
func boxes(region, lang string) []string {
	usual := []string{"USA", "Europe", "USA, Europe", "World", "Japan"}
	switch lang {
	case "fr", "de", "es", "it", "nl", "pt":
		usual = []string{"Europe", "USA, Europe", "World", "USA", "Japan"}
		if own := map[string]string{"fr": "France", "de": "Germany", "es": "Spain", "it": "Italy"}[lang]; own != "" {
			usual = append([]string{own}, usual...)
		}
	case "ja":
		usual = []string{"Japan", "World", "USA", "Europe"}
	}
	switch {
	case region == "":
		return usual
	case region == "Japan":
		// Another game may have the same name elsewhere.
		return []string{region}
	case region == "USA":
		return []string{region, "USA, Europe", "World", "Europe"}
	}
	return []string{region, "Europe", "USA, Europe", "World", "USA"}
}
