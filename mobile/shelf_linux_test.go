package mobile

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/androidpc"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// readAll reads the pictures as the application does, one turn after another.
func readAll(t *testing.T, a *App) map[string]imageView {
	t.Helper()
	for range 100 {
		if !a.ReadPictures(a.Turn()) {
			return images(t, a)
		}
	}
	t.Fatal("the pictures never end")
	return nil
}

// images are the pictures kept, by title.
func images(t *testing.T, a *App) map[string]imageView {
	t.Helper()
	var list []imageView
	if err := json.Unmarshal([]byte(a.Images()), &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]imageView{}
	for _, v := range list {
		out[v.Title] = v
	}
	return out
}

func iconROM(label, code string) []byte {
	rom := synthtest.NDSWithIcon(label)
	copy(rom[0x0C:], code)
	return rom
}

// padded makes every cover the same size.
func padded(t *testing.T, raw []byte) []byte {
	t.Helper()
	const size = 64 << 10
	if len(raw) > size {
		t.Fatalf("a cover of %d bytes", len(raw))
	}
	return append(raw, make([]byte, size-len(raw))...)
}

func titleOf(rom []byte) string { return romhash.Sum(romhash.RuleNDS, rom) }

// The pictures come from the folders the player authorised: the icon in the
// ROM, the cover beside it. A synchronisation reads none, nor does anything
// while SyncSave is not on the screen; the folder does not change.
func TestPicturesInTheFolders(t *testing.T) {
	odd := iconROM("a game with an icon", "ZZZP")
	comet := androidpc.Cases()["melonds"].Saves["nds/Comet Quest.nds"]
	p := newPair(t, "melonds", androidpc.Tree{
		"nds/Odd.nds": odd, "nds/Odd.sav": synthtest.NDSSave("odd"), "nds/covers/Comet Quest.png": padded(t, synthtest.PNG(200, 300)),
	})
	if s := p.a.Sync(true); s.Problem != "" {
		t.Fatal(s.Problem)
	}
	before, err := os.ReadDir(filepath.Join(p.root, "nds"))
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, p.a); len(got) != 0 {
		t.Fatalf("read while SyncSave is not on the screen: %v", got)
	}
	p.a.Shown(true)
	old := p.a.Turn()
	p.a.Interrupt()
	if p.a.ReadPictures(old); len(images(t, p.a)) != 0 {
		t.Fatal("read after its turn")
	}
	got := readAll(t, p.a)
	o, c := got[titleOf(odd)], got[titleOf(comet)]
	if o.Icon == "" || o.Cover != "" || c.Cover == "" || c.Source != "" || o.System != "nds" {
		t.Fatalf("pictures %+v", got)
	}
	for id, size := range map[string]int{o.Icon: 32, c.Cover: 200} {
		raw, err := p.a.Image(id)
		if err != nil {
			t.Fatal(err)
		}
		if img, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil || img.Width != size {
			t.Errorf("a picture of %d pixels: %+v, %v", size, img, err)
		}
	}
	if _, err := p.a.Image("../state.json"); err == nil {
		t.Error("another file than a picture is given")
	}
	after, err := os.ReadDir(filepath.Join(p.root, "nds"))
	if err != nil || len(after) != len(before) {
		t.Errorf("the folder changed: %v, %v, %v", before, after, err)
	}

	// Another cover of the same size: the date of the provider tells.
	cover := filepath.Join(p.root, "nds", "covers", "Comet Quest.png")
	if err := os.WriteFile(cover, padded(t, synthtest.JPEG(120, 90)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cover, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.a.Scan()
	if now := readAll(t, p.a)[titleOf(comet)]; now.Cover == "" || now.Cover == c.Cover {
		t.Errorf("the cover replaced still shows: %+v", now)
	}
	// The cover the player took away goes.
	if err := os.Remove(cover); err != nil {
		t.Fatal(err)
	}
	p.a.Scan()
	if now := readAll(t, p.a)[titleOf(comet)]; now.Cover != "" {
		t.Errorf("a cover that is not there any more: %+v", now)
	}
}

// A reading given up forgets nothing of what it did not reach: the next one
// finds every picture.
func TestPicturesGivenUp(t *testing.T) {
	odd, even := iconROM("odd", "ZZZP"), iconROM("even", "ZZYP")
	p := newPair(t, "melonds", androidpc.Tree{
		"nds/Odd.nds": odd, "nds/Odd.sav": synthtest.NDSSave("odd"), "nds/covers/Odd.png": synthtest.PNG(200, 300),
		"nds/Even.nds": even, "nds/Even.sav": synthtest.NDSSave("even"), "nds/covers/Even.png": synthtest.PNG(210, 300),
	})
	w := watched{fakeDocuments{p.root}, new([]string), new(bool), nil}
	stopAt := 0
	w.onOpen = func() {
		if stopAt > 0 && len(*w.opened) == stopAt {
			p.a.Interrupt()
		}
	}
	choose(t, p.a, "melonds", RoleSaves, w)
	p.a.Scan()
	p.a.Shown(true)
	for stopAt = 1; stopAt <= 4; stopAt++ {
		*w.opened = nil
		p.a.ReadPictures(p.a.Turn())
	}
	stopAt = 0
	got := readAll(t, p.a)
	for _, rom := range [][]byte{odd, even} {
		if v := got[titleOf(rom)]; v.Cover == "" || v.Icon == "" {
			t.Errorf("a picture was lost: %+v", v)
		}
	}
}

// covering answers for the sites of covers.
type covering struct{ asked []string }

func (c *covering) RoundTrip(r *http.Request) (*http.Response, error) {
	c.asked = append(c.asked, r.URL.String())
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "image/png")
	_, _ = rec.Write(synthtest.PNG(180, 250))
	return rec.Result(), nil
}

// AD-27 on a console: nothing leaves without the agreement of the player, nor
// for cartridges, nor while SyncSave is not on the screen; then one address,
// with the code of the game alone.
func TestCoversOfTheConsole(t *testing.T) {
	odd := iconROM("a game with a box", "ZZZP")
	p := newPair(t, "melonds", androidpc.Tree{"nds/Odd.nds": odd, "nds/Odd.sav": synthtest.NDSSave("odd")})
	site := &covering{}
	a, err := NewApp(&AppConfig{StateDir: p.dir, ServiceURL: p.svc.URL, DeviceName: "Handheld 5", BootID: "7", clock: p.clock, covers: site})
	if err != nil {
		t.Fatal(err)
	}
	a.Mount("melonds", RoleSaves, fakeDocuments{p.root})
	a.Watch(&closedAs{state: EmulatorStopped})
	a.Sync(true)
	a.Shown(true)
	readAll(t, a)
	none := func(when string) {
		t.Helper()
		if a.FetchCover(a.Turn()) || len(site.asked) != 0 {
			t.Fatalf("%s: asked %q", when, site.asked)
		}
	}
	c, err := a.Covers()
	if err != nil || !c.Available || c.Allowed || c.Answered || c.Source != "GameTDB" || c.URL == "" {
		t.Fatalf("at first: %+v, %v", c, err)
	}
	none("without an answer")
	if _, err := a.ShowCovers(true, "fr"); err != nil {
		t.Fatal(err)
	}
	none("without an answer, with covers")
	if c, err = a.AllowCovers(true, "fr"); err != nil || !c.Allowed || !c.Answered {
		t.Fatalf("a yes: %+v, %v", c, err)
	}
	if _, err := a.ShowCovers(false, "fr"); err != nil {
		t.Fatal(err)
	}
	none("with cartridges")
	if _, err := a.ShowCovers(true, "fr"); err != nil {
		t.Fatal(err)
	}
	a.Shown(false)
	none("while SyncSave is not on the screen")
	a.Shown(true)
	if !images(t, a)[titleOf(odd)].Coming {
		t.Error("the cover to come is not told")
	}
	old := a.Turn()
	a.Interrupt()
	if a.FetchCover(old); len(site.asked) != 0 {
		t.Fatal("asked after its turn")
	}
	if !a.FetchCover(a.Turn()) || len(site.asked) != 1 || site.asked[0] != "https://art.gametdb.com/ds/coverM/FR/ZZZP.jpg" {
		t.Fatalf("asked %q", site.asked)
	}
	v := images(t, a)[titleOf(odd)]
	if v.Cover == "" || v.Icon == "" || v.Source != "GameTDB" || v.Coming {
		t.Fatalf("after the download: %+v", v)
	}
	if a.FetchCover(a.Turn()) {
		t.Errorf("asked again: %q", site.asked)
	}
	if problem := a.RemoveCover("melonds", titleOf(odd)); problem != "" || images(t, a)[titleOf(odd)].Cover != "" || images(t, a)[titleOf(odd)].Coming {
		t.Errorf("a cover removed: %q", problem)
	}
	if a.FetchCover(a.Turn()) {
		t.Error("the cover removed is asked for again")
	}
}

// The test build never reaches a site, whatever the answer of the player.
func TestTheTestBuildAsksNoSite(t *testing.T) {
	if _, err := (noSite{}).RoundTrip(nil); err == nil {
		t.Error("a site answers")
	}
}
