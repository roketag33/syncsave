package daemon_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/catalogtest"
	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// coverSite answers for the sources, in memory, and keeps the addresses asked.
type coverSite struct {
	asked  []string
	answer http.HandlerFunc
}

func (s *coverSite) RoundTrip(r *http.Request) (*http.Response, error) {
	s.asked = append(s.asked, r.URL.String())
	rec := httptest.NewRecorder()
	if s.answer != nil {
		s.answer(rec, r)
	} else {
		rec.Header().Set("Content-Type", "image/png")
		_, _ = rec.Write(synthtest.PNG(200, 300))
	}
	return rec.Result(), nil
}

// spy keeps all that goes to the Service.
type spy struct{ said bytes.Buffer }

func (s *spy) RoundTrip(r *http.Request) (*http.Response, error) {
	s.said.WriteString(r.Method + " " + r.URL.String() + "\n")
	if r.Body != nil {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		s.said.Write(body)
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	return http.DefaultTransport.RoundTrip(r)
}

// coversDevice follows one DS game, of the invented code ZZZP, on a device whose
// Service can sign a catalogue.
type coversDevice struct {
	*catalogFixture
	site  *coverSite
	spy   *spy
	rom   string
	title string
}

func onCovers(t *testing.T) *coversDevice {
	t.Helper()
	f := newFixture(t)
	games, home := filepath.Join(f.appdata, "Jeux"), filepath.Join(f.appdata, "EmuDeck", "Emulators", "melonDS")
	rom := synthtest.NDSWithIcon("a game with a box")
	copy(rom[0x0C:], "ZZZP")
	pub, priv := catalogtest.NewKey(t)
	logs := &bytes.Buffer{}
	d := &coversDevice{
		catalogFixture: &catalogFixture{fixture: f, svc: servicetest.New(t), pub: pub, priv: priv, logs: logs},
		site:           &coverSite{}, spy: &spy{}, rom: filepath.Join(games, oddName+".nds"), title: romhash.Sum(romhash.RuleNDS, rom),
	}
	f.trustedKeys, f.logger = catalogsign.NewKeySet(pub), slog.New(slog.NewJSONHandler(logs, nil))
	f.covers, f.httpClient = d.site, &http.Client{Transport: d.spy}
	retroWrite(t, d.rom, rom)
	retroWrite(t, filepath.Join(games, oddName+".sav"), progress1)
	retroWrite(t, filepath.Join(home, "melonDS.exe"), nil)
	retroWrite(t, filepath.Join(home, "melonDS.toml"), synthtest.MelonDS("", games))
	f.reopen()
	f.enroll(d.svc)
	f.sync()
	f.catalogTick()
	return d
}

func (d *coversDevice) tick(n int) {
	d.t.Helper()
	d.ops.CoversTick(context.Background())
	if len(d.site.asked) != n {
		d.t.Fatalf("asked %q, want %d requests", d.site.asked, n)
	}
}

func (d *coversDevice) choose(allowed, shown bool) daemon.CoversResult {
	d.t.Helper()
	res, err := d.ops.SetCovers(context.Background(), daemon.CoversRequest{Allowed: &allowed, Shown: &shown, Language: "fr"})
	if err != nil {
		d.t.Fatal(err)
	}
	return res
}

func (d *coversDevice) game() daemon.LibraryGame {
	d.t.Helper()
	return gameOf(d.t, d.library(), d.title)
}

const frenchBox = "https://art.gametdb.com/ds/coverM/FR/ZZZP.jpg"

// Nothing leaves before the player agrees and looks at covers; then one address
// does, straight to the source, and the Service hears nothing of it.
func TestCoversNeedTheAgreement(t *testing.T) {
	d := onCovers(t)
	res, err := d.ops.Covers(context.Background())
	if err != nil || !res.Available || res.Allowed || res.Answered || res.Shown || len(res.Sources) != 1 ||
		res.Sources[0] != (daemon.CoverSource{Name: "GameTDB", URL: "https://www.gametdb.com/"}) {
		t.Fatalf("%+v, %v", res, err)
	}
	d.tick(0)
	d.choose(false, true)
	d.tick(0)
	d.choose(true, false)
	d.tick(0)
	icon := d.game()
	if icon.CoverID != "" || icon.IconID == "" || icon.ImageID != icon.IconID || icon.CoverSource != "" || icon.CoverComing {
		t.Fatalf("%+v", icon)
	}

	d.choose(true, true)
	if !d.game().CoverComing {
		t.Error("the cover to come is not told")
	}
	said, calls := d.spy.said.Len(), d.logs.Len()
	d.tick(1)
	d.tick(1)
	if d.site.asked[0] != frenchBox {
		t.Errorf("asked %q", d.site.asked)
	}
	if d.spy.said.Len() != said {
		t.Errorf("said to the Service: %s", d.spy.said.String()[said:])
	}
	g := d.game()
	if g.CoverID == "" || g.CoverSource != "GameTDB" || g.IconID != icon.IconID || g.ImageID != g.CoverID || g.ImageKind != daemon.ImageCover || g.CoverComing {
		t.Errorf("%+v", g)
	}
	for _, id := range []string{g.CoverID, g.IconID} {
		if img, err := d.ops.GameImage(context.Background(), id); err != nil || len(img.PNG) == 0 {
			t.Errorf("%s: %v", id, err)
		}
	}
	// Nor later, nor in the logs.
	d.sync()
	for what, text := range map[string]string{"Service": d.spy.said.String()[said:], "logs": d.logs.String()[calls:]} {
		for _, secret := range []string{"ZZZP", "gametdb", g.CoverID, "cover"} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(secret)) {
				t.Errorf("%s: %q told", what, secret)
			}
		}
	}

	// The cartridges keep the cover; a no deletes it.
	d.choose(true, false)
	if g := d.game(); g.CoverID == "" {
		t.Error("the cover went with the cartridges")
	}
	d.choose(false, true)
	if g := d.game(); g.CoverID != "" || g.ImageID != icon.IconID {
		t.Errorf("after a no: %+v", g)
	}
	if files, _ := filepath.Glob(filepath.Join(d.stateDir, "covers", "*.png")); len(files) != 0 {
		t.Errorf("%q", files)
	}
	d.tick(1)
}

// A newer signed catalogue without the source cuts it, on a device in use.
func TestASourceIsCutByTheCatalogue(t *testing.T) {
	d := onCovers(t)
	d.choose(true, true)
	d.serve(2, func(m map[string]any) { delete(m, "cover_sources") })
	d.check()
	d.wantInUse(2, daemon.OriginReceived)
	d.sync()
	d.tick(0)
	if res, _ := d.ops.Covers(context.Background()); res.Available || res.Sources == nil || len(res.Sources) != 0 {
		t.Errorf("%+v", res)
	}
	d.serve(3, func(m map[string]any) { m["cover_sources"] = []any{"unknown", "gametdb"} })
	d.check()
	d.tick(1)
}

// A process that did not ask for the catalogue yet does not know whether the
// source is still allowed.
func TestCoversWaitForTheCatalogue(t *testing.T) {
	d := onCovers(t)
	d.choose(true, true)
	d.reopen()
	d.sync()
	d.tick(0)
	if d.game().CoverComing {
		t.Error("a cover is told to come before the catalogue allowed it")
	}
	d.catalogTick()
	d.tick(1)
}

// What waits on the screen ends by itself: when no source has the cover, and
// while one asks to be left alone.
func TestACoverThatDoesNotComeIsNotWaitedFor(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusInternalServerError} {
		d := onCovers(t)
		d.choose(true, true)
		d.site.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
		if !d.game().CoverComing {
			t.Errorf("%d: not waited for", status)
		}
		for range 3 {
			d.ops.CoversTick(context.Background())
		}
		if g := d.game(); g.CoverComing || g.CoverID != "" {
			t.Errorf("%d: still waited for: %+v", status, g)
		}
	}
}

func TestNoCoverDuringAGame(t *testing.T) {
	d := onCovers(t)
	d.choose(true, true)
	d.procs.set("melonds.exe")
	d.tick(0)
	d.procs.fail(io.ErrUnexpectedEOF)
	d.tick(0)
	d.procs.fail(nil)
	d.procs.set()
	// A game that starts between two requests: the second waits.
	d.site.answer = func(w http.ResponseWriter, _ *http.Request) {
		d.procs.set("melonds.exe")
		w.WriteHeader(http.StatusNotFound)
	}
	d.tick(1)
	d.tick(1)
	d.procs.set()
	d.site.answer = nil
	d.tick(2)
}

// The cover beside the game comes first: nothing is asked for it, and it takes
// the place of a downloaded one.
func TestTheCoverOfThePlayerIsNotAskedFor(t *testing.T) {
	d := onCovers(t)
	d.choose(true, true)
	own := filepath.Join(filepath.Dir(d.rom), "covers", oddName+".png")
	retroWrite(t, own, synthtest.PNG(300, 300))
	d.sync()
	d.tick(0)
	if g := d.game(); g.CoverID == "" || g.CoverSource != "" || g.IconID == "" {
		t.Errorf("%+v", g)
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	d.sync()
	d.tick(1)
	downloaded := d.game()
	if downloaded.CoverSource != "GameTDB" {
		t.Fatalf("%+v", downloaded)
	}
	retroWrite(t, own, synthtest.PNG(300, 300))
	d.sync()
	if g := d.game(); g.CoverSource != "" || g.CoverID == downloaded.CoverID || g.CoverID == "" {
		t.Errorf("%+v", g)
	}
	if files, _ := filepath.Glob(filepath.Join(d.stateDir, "covers", "*.png")); len(files) != 0 {
		t.Errorf("%q", files)
	}
}

func TestRemoveACover(t *testing.T) {
	d := onCovers(t)
	d.choose(true, true)
	ref := daemon.CoverRef{Adapter: "melonds", TitleID: d.title}
	remove := func() error { _, err := d.ops.RemoveCover(context.Background(), ref); return err }
	if err := remove(); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("before any: %v", err)
	}
	d.tick(1)
	res, err := d.ops.RemoveCover(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, res, d.title); g.CoverID != "" || g.ImageKind != daemon.ImageIcon || g.CoverComing {
		t.Errorf("%+v", g)
	}
	d.reopen()
	d.sync()
	d.catalogTick()
	d.tick(1)
	ref.Adapter = "unknown"
	if err := remove(); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("unknown emulator: %v", err)
	}
}
