// Package covers downloads the covers of the games of the player, once they
// agreed, straight from the sites that allow it, and keeps them on the device
// (E04, decision of the user of 2027-01-01, AD-27).
//
// A request holds the code of one game, or its cleaned name, and the language
// or the region of its box: no account, no device, no path, no hash of a ROM.
// The Service takes no part in it. Which sources may be called comes from the
// signed catalogue (cover_sources); their addresses are here, so that no
// catalogue sends a request anywhere else.
package covers

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Game is what a cover is looked for with.
type Game struct {
	System string
	// Code is the one its maker gave the game, "" when unknown (ValidCode).
	Code string
	// File is the name of the file of the game, without its folder and its
	// ending; it is never sent as it is (Names).
	File string
}

// Source is a site that gives covers.
type Source struct {
	// ID names it in the catalogue, Name and Home for the player.
	ID, Name, Home string
	host           string
	// paths are the addresses of the cover of a game, the best one first; none
	// when the source cannot tell for sure which cover it is.
	paths func(g Game, lang string) []string
}

// maxTries bounds the requests for one game at one source.
const maxTries = 6

// sources are the ones this version knows, the one asked first first. Their
// terms, read on 2027-01-01:
//   - GameTDB, www.gametdb.com/Main/FAQ, "Developers": its artwork may be used
//     in a software; it asks for a link, which the contract gives the screens
//     (Covers.sources), and to be told about the project.
//   - libretro: neither its documentation, nor its repository, nor its server
//     says anything of the use by another application. It is therefore not in the
//     catalogue, and not called.
var sources = []Source{
	{ID: "gametdb", Name: "GameTDB", Home: "https://www.gametdb.com/", host: "art.gametdb.com", paths: gameTDB},
	{ID: "libretro", Name: "libretro", Home: "https://thumbnails.libretro.com/", host: "thumbnails.libretro.com", paths: libretro},
}

// Sources are those of ids that this version knows.
func Sources(ids []string) []Source {
	return slices.DeleteFunc(slices.Clone(sources), func(s Source) bool { return !slices.Contains(ids, s.ID) })
}

// Requests are the addresses to ask for the cover of a game, in order.
func (s Source) Requests(g Game, lang string) []string {
	var out []string
	for _, p := range s.paths(g, lang) {
		u := url.URL{Scheme: "https", Host: s.host, Path: p}
		if a := u.String(); !slices.Contains(out, a) && len(out) < maxTries {
			out = append(out, a)
		}
	}
	return out
}

// codes are, by system, the form of the code of a game that GameTDB knows, and
// where it keeps the front of its box.
var codes = map[string]struct {
	form        *regexp.Regexp
	folder, end string
}{
	"nds":  {regexp.MustCompile(`^[A-Z][A-Z0-9]{2}[A-Z]$`), "ds/coverM", ".jpg"},
	"n3ds": {regexp.MustCompile(`^[A-Z][A-Z0-9]{2}[A-Z]$`), "3ds/coverM", ".jpg"},
	"gc":   {regexp.MustCompile(`^[A-Z][A-Z0-9]{2}[A-Z][A-Z0-9]{2}$`), "wii/cover", ".png"},
	"wii":  {regexp.MustCompile(`^[A-Z][A-Z0-9]{2}[A-Z][A-Z0-9]{2}$`), "wii/cover", ".png"},
	"wiiu": {regexp.MustCompile(`^[A-Z][A-Z0-9]{2}[A-Z][A-Z0-9]{2}$`), "wiiu/coverM", ".jpg"},
	"ps3":  {regexp.MustCompile(`^[BN][CLP][AEJKU][A-Z][0-9]{5}$`), "ps3/coverM", ".jpg"},
}

// ValidCode reports whether code has the form of those of a system.
func ValidCode(system, code string) bool {
	c, ok := codes[system]
	return ok && c.form.MatchString(code)
}

// regionsOf are the boxes GameTDB may have of a code, whose letter tells the
// region of the game: the box of that region, in the language of the player when
// the region has several.
func regionsOf(letter byte, lang string) []string {
	europe := []string{"EN"}
	if slices.Contains([]string{"fr", "de", "es", "it", "nl", "pt"}, lang) {
		europe = []string{strings.ToUpper(lang), "EN"}
	}
	switch letter {
	case 'E', 'U':
		return []string{"US"}
	case 'J':
		return []string{"JA"}
	case 'K':
		return []string{"KO"}
	case 'D':
		return []string{"DE", "EN"}
	case 'F':
		return []string{"FR", "EN"}
	case 'S':
		return []string{"ES", "EN"}
	case 'I':
		return []string{"IT", "EN"}
	case 'H':
		return []string{"NL", "EN"}
	case 'P', 'X', 'Y', 'Z', 'V':
		return europe
	case 'A': // free of region
		return append([]string{"US"}, append(europe, "JA")...)
	}
	return nil
}

func gameTDB(g Game, lang string) []string {
	c, ok := codes[g.System]
	if !ok || !c.form.MatchString(g.Code) {
		return nil
	}
	letter := g.Code[3]
	if g.System == "ps3" {
		// BLES, BLUS, BLJM...: the third letter is the region, E for Europe.
		letter = map[byte]byte{'E': 'P', 'U': 'E', 'J': 'J', 'K': 'K', 'A': 'A'}[g.Code[2]]
	}
	var out []string
	for _, region := range regionsOf(letter, lang) {
		out = append(out, "/"+c.folder+"/"+region+"/"+g.Code+c.end)
	}
	return out
}

// playlists are, by system, the folders of libretro (docs.libretro.com, "ROMs,
// Playlists, and Thumbnails").
var playlists = map[string]string{
	"gb":     "Nintendo - Game Boy",
	"gba":    "Nintendo - Game Boy Advance",
	"gc":     "Nintendo - GameCube",
	"md":     "Sega - Mega Drive - Genesis",
	"n3ds":   "Nintendo - Nintendo 3DS",
	"n64":    "Nintendo - Nintendo 64",
	"nds":    "Nintendo - Nintendo DS",
	"nes":    "Nintendo - Nintendo Entertainment System",
	"pce":    "NEC - PC Engine - TurboGrafx 16",
	"psp":    "Sony - PlayStation Portable",
	"psx":    "Sony - PlayStation",
	"saturn": "Sega - Saturn",
	"snes":   "Nintendo - Super Nintendo Entertainment System",
	"vb":     "Nintendo - Virtual Boy",
	"wii":    "Nintendo - Wii",
	"wiiu":   "Nintendo - Wii U",
	"ws":     "Bandai - WonderSwan",
}

func libretro(g Game, lang string) []string {
	folder := playlists[g.System]
	if folder == "" {
		return nil
	}
	if g.System == "gb" && strings.HasSuffix(strings.ToLower(g.File), ".gbc") {
		folder = "Nintendo - Game Boy Color"
	}
	var out []string
	for _, n := range Names(g.File, lang) {
		n = strings.Map(func(r rune) rune {
			if strings.ContainsRune("&*/:`<>?\\|\"", r) {
				return '_'
			}
			return r
		}, n)
		out = append(out, "/"+folder+"/Named_Boxarts/"+n+".png")
	}
	return out
}
