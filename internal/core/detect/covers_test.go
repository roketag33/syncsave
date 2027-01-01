package detect

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// firstCover is the place of the first cover that loads.
func firstCover(places []Picture) string {
	for _, p := range places {
		if _, err := p.Load(nil); err == nil && p.Cover {
			return p.Path
		}
	}
	return ""
}

func TestCoversOfOtherLaunchers(t *testing.T) {
	cat, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := cat.Lookup("melonds")
	home, games, retro, media := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	rom := filepath.Join(games, "Q & A (Europe).nds")
	save, game := Save{File: "Q & A (Europe).sav"}, GameFile{File: rom}
	env := Env{OS: "windows", Getenv: func(k string) string {
		if k == "USERPROFILE" {
			return home
		}
		return ""
	}}
	look := func(g GameFile) string { return firstCover(FindCoverRoots(env, []string{retro}).Covers(a, save, g)) }
	pic := synthtest.PNG(60, 90)
	for _, side := range []string{"-back", "-spine", "-disc", "-full", "-backmade"} {
		put(t, pic, games, "covers", "Q & A (Europe)"+side+".png")
	}
	if got := look(game); got != "" {
		t.Errorf("another side of the box: %s", got)
	}
	thumb := put(t, pic, retro, "thumbnails", "Nintendo - Nintendo DS", "Named_Boxarts", "Q _ A (Europe).png")
	if got := look(game); got != thumb {
		t.Errorf("RetroArch: %q", got)
	}
	esde := put(t, synthtest.JPEG(60, 90), home, "ES-DE", "downloaded_media", "nds", "covers", "Q & A (Europe).jpg")
	// The name of the save is enough: it is the one of the ROM.
	if got := look(GameFile{}); got != esde {
		t.Errorf("ES-DE: %q", got)
	}
	put(t, []byte(`<string name="MediaDirectory" value="`+filepath.ToSlash(media)+`" />`), home, "ES-DE", "settings", "es_settings.xml")
	if got := look(game); got != thumb {
		t.Errorf("ES-DE keeps its media elsewhere: %q", got)
	}
	art := put(t, pic, games, "Boxshelf Art", "Q & A (Europe).jpg") // a PNG under another name
	if got := look(game); got != art {
		t.Errorf("Boxshelf Art: %q", got)
	}
	own := put(t, pic, games, "covers", "Q & A (Europe).png")
	if got := look(game); got != own {
		t.Errorf("covers: %q", got)
	}
}

// No link is followed, of the file nor of its folder.
func TestCoversFollowNoLink(t *testing.T) {
	dir := t.TempDir()
	secret := put(t, synthtest.PNG(4, 4), dir, "elsewhere", "Game.png")
	if err := os.Mkdir(filepath.Join(dir, "covers"), 0o755); err != nil {
		t.Fatal(err)
	}
	art := filepath.Join(dir, "Boxshelf Art")
	if runtime.GOOS == "windows" {
		junctionOrSkip(t, filepath.Dir(secret), art)
	} else if err := os.Symlink(filepath.Dir(secret), art); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "covers", "Game.png")); err != nil {
		t.Logf("only a folder may be linked on this system: %v", err)
	}
	cat, _ := adapters.Embedded()
	a, _ := cat.Lookup("melonds")
	places := CoverRoots{}.Covers(a, Save{}, GameFile{File: filepath.Join(dir, "Game.nds")})
	if !slices.ContainsFunc(places, func(p Picture) bool { return filepath.Base(p.Path) == "Game.png" }) {
		t.Fatal("no place looked at")
	}
	for _, p := range places {
		if _, err := p.Load(nil); !errors.Is(err, gameicon.ErrNone) {
			t.Errorf("%s: %v", p.Path, err)
		}
	}
}
