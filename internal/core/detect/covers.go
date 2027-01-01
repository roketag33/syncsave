package detect

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// The covers the player already has, which another launcher put on the device.
// SyncSave downloads none. They are looked for by the name of the game file,
// under fixed names in fixed folders; no link is followed.

// coverFolders are the folders beside a game where Boxshelf keeps the covers,
// under the name of the game file. The other sides of the box have a suffix
// (-back, -spine, -disc...), so the exact name is the front.
var coverFolders = []string{"covers", "Boxshelf Art"}

// coverEndings are the formats of ES-DE (USERGUIDE.md, "Manually copying game
// media files") and of Boxshelf.
var coverEndings = []string{".png", ".jpg", ".jpeg", ".webp"}

// coverSystems are, by system, the folders of ES-DE (USERGUIDE.md, "Supported
// game systems") and the playlists of RetroArch, which name its folders of
// thumbnails (docs.libretro.com, "ROMs, Playlists, and Thumbnails").
var coverSystems = map[string]struct{ esde, libretro []string }{
	"gb":     {[]string{"gb", "gbc"}, []string{"Nintendo - Game Boy", "Nintendo - Game Boy Color"}},
	"gba":    {[]string{"gba"}, []string{"Nintendo - Game Boy Advance"}},
	"gc":     {[]string{"gc"}, []string{"Nintendo - GameCube"}},
	"md":     {[]string{"megadrive", "genesis"}, []string{"Sega - Mega Drive - Genesis"}},
	"n3ds":   {[]string{"n3ds"}, []string{"Nintendo - Nintendo 3DS"}},
	"n64":    {[]string{"n64"}, []string{"Nintendo - Nintendo 64"}},
	"nds":    {[]string{"nds"}, []string{"Nintendo - Nintendo DS"}},
	"nes":    {[]string{"nes", "famicom"}, []string{"Nintendo - Nintendo Entertainment System"}},
	"pce":    {[]string{"pcengine"}, []string{"NEC - PC Engine - TurboGrafx 16"}},
	"ps3":    {[]string{"ps3"}, []string{"Sony - PlayStation 3"}},
	"psp":    {[]string{"psp"}, []string{"Sony - PlayStation Portable"}},
	"psx":    {[]string{"psx"}, []string{"Sony - PlayStation"}},
	"saturn": {[]string{"saturn"}, []string{"Sega - Saturn"}},
	"snes":   {[]string{"snes", "sfc"}, []string{"Nintendo - Super Nintendo Entertainment System"}},
	"switch": {[]string{"switch"}, nil},
	"vb":     {[]string{"virtualboy"}, []string{"Nintendo - Virtual Boy"}},
	"wii":    {[]string{"wii"}, []string{"Nintendo - Wii"}},
	"wiiu":   {[]string{"wiiu"}, []string{"Nintendo - Wii U"}},
	"ws":     {[]string{"wonderswan"}, []string{"Bandai - WonderSwan"}},
}

// CoverRoots are the folders of covers of the launchers of this device.
type CoverRoots struct {
	// ESDE is the folder of the media of ES-DE, RetroArch those of the
	// thumbnails; "" and nil when there are none.
	ESDE      string
	RetroArch []string
}

var esdeMedia = regexp.MustCompile(`<string name="MediaDirectory" value="([^"]*)"`)

// FindCoverRoots looks for the folders of covers: where ES-DE keeps them, or its
// settings say, and under the roots of RetroArch.
func FindCoverRoots(env Env, retroArch []string) CoverRoots {
	env.FS = savefs.Or(env.FS)
	var out CoverRoots
	home := env.Getenv("HOME")
	if env.OS == "windows" {
		home = env.Getenv("USERPROFILE")
	}
	own := func(v string) string {
		if rest, ok := strings.CutPrefix(v, "~"); ok && home != "" {
			return home + rest
		}
		return v
	}
	if home != "" {
		app := filepath.Join(home, "ES-DE")
		media := filepath.Join(app, "downloaded_media")
		if raw, ok := readSettings(env, filepath.Join(app, "settings", "es_settings.xml")); ok {
			if m := esdeMedia.FindSubmatch(raw); m != nil && len(m[1]) > 0 {
				media = own(string(m[1]))
			}
		}
		out.ESDE = hostFolder(env.FS, media)
	}
	for _, root := range retroArch {
		dir := filepath.Join(root, "thumbnails")
		if raw, ok := readSettings(env, filepath.Join(root, "retroarch.cfg")); ok {
			if v := iniValues(raw)["/thumbnails_directory"]; v != "" && v != "default" {
				if rest, ok := strings.CutPrefix(v, ":"); ok {
					v = root + rest // beside RetroArch
				}
				dir = own(v)
			}
		}
		if dir = hostFolder(env.FS, dir); dir != "" && !slices.Contains(out.RetroArch, dir) {
			out.RetroArch = append(out.RetroArch, dir)
		}
	}
	return out
}

// thumbnailName is the name of the thumbnail of a game: some characters are
// replaced.
func thumbnailName(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("&*/:`<>?\\|", r) {
			return '_'
		}
		return r
	}, name)
}

// Covers are the places where a cover of a game may be, the best one first.
func (c CoverRoots) Covers(a *adapters.Adapter, s Save, g GameFile) []Picture {
	game := g.File
	if game == "" {
		game = s.ROM // in an archive, which has the name
	}
	name := ""
	switch {
	case game != "":
		name = baseOf(filepath.Base(game))
	case a.KeyFamily == adapters.KeyFamilyROMHash && s.File != "":
		name = strings.TrimSuffix(s.File, a.SaveSuffix()) // the one of the ROM
	}
	if name == "" {
		return nil
	}
	var out []Picture
	add := func(dir, name string, endings []string) {
		for _, e := range endings {
			out = append(out, Picture{Path: filepath.Join(dir, name+e), Cover: true, whole: true, read: gameicon.Cover})
		}
	}
	if game != "" {
		for _, f := range coverFolders {
			add(filepath.Join(filepath.Dir(game), f), name, coverEndings)
		}
	}
	system := coverSystems[a.System]
	if c.ESDE != "" {
		for _, f := range system.esde {
			add(filepath.Join(c.ESDE, f, "covers"), name, coverEndings)
		}
	}
	for _, root := range c.RetroArch {
		for _, f := range system.libretro {
			add(filepath.Join(root, f, "Named_Boxarts"), thumbnailName(name), coverEndings[:2])
		}
	}
	return out
}

// plain reports whether the file of a cover and its folder are what they seem,
// and not links that lead elsewhere.
func plain(fsys savefs.FS, p string) bool {
	dir, err := fsys.Lstat(filepath.Dir(p))
	if err != nil || !dir.IsDir() {
		return false
	}
	info, err := fsys.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}
