package covers_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// site answers for every source, in memory, and keeps what it was asked.
type site struct {
	mu     sync.Mutex
	asked  []*http.Request
	answer http.HandlerFunc
	down   bool
}

func (s *site) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.asked = append(s.asked, r.Clone(context.Background()))
	h, down := s.answer, s.down
	s.mu.Unlock()
	if down {
		return nil, errors.New("no network")
	}
	rec := httptest.NewRecorder()
	h(rec, r)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	res := rec.Result()
	res.Request = r
	return res, nil
}

func (s *site) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.asked)
}

func gives(kind string, data []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(data)
	}
}

const address = "https://art.gametdb.com/ds/coverM/US/ZZZE.jpg"

func TestNames(t *testing.T) {
	for file, want := range map[string][]string{
		"Invented Quest (USA).gba":                   {"Invented Quest (USA)", "Invented Quest (USA, Europe)", "Invented Quest (World)", "Invented Quest (Europe)"},
		"Invented Quest (Japan) (Rev 1).gba":         {"Invented Quest (Japan)"},
		"Invented Quest (Europe) (En,Fr,De) [!].gba": {"Invented Quest (Europe) (En,Fr,De)", "Invented Quest (Europe)", "Invented Quest (USA, Europe)", "Invented Quest (World)", "Invented Quest (USA)"},
		"The Invented Quest - Part Two (Japan).gba":  {"Invented Quest, The - Part Two (Japan)"},
		"Invented Quest.gba":                         {"Invented Quest (France)", "Invented Quest (Europe)", "Invented Quest (USA, Europe)", "Invented Quest (World)", "Invented Quest (USA)", "Invented Quest (Japan)"},
		"Invented Quest (USA) (Hack).gba":            nil, // another game under the same name
		"Invented Quest (USA) [h1].gba":              nil,
		"Invented Quest (USA) (Beta).gba":            nil,
		"Invented Quest (save of Camille).gba":       nil, // a note of the player never leaves
		"Invented Quest (USA) for Camille.gba":       nil,
		"Invented Quest (USA.gba":                    nil,
		"(USA).gba":                                  nil,
		"---.gba":                                    nil,
		strings.Repeat("a", 129) + ".gba":            nil,
		"Invented\x07Quest.gba":                      nil,
		"":                                           nil,
	} {
		if got := covers.Names(file, "fr"); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", file, got, want)
		}
	}
	if got := covers.Names("Invented Quest.gba", "en"); got[0] != "Invented Quest (USA)" {
		t.Errorf("%q", got)
	}
}

func TestRequests(t *testing.T) {
	tdb, retro := covers.Sources([]string{"gametdb", "unknown"}), covers.Sources([]string{"libretro"})
	if len(tdb) != 1 || tdb[0].Name != "GameTDB" || len(retro) != 1 || len(covers.Sources(nil)) != 0 {
		t.Fatalf("%v %v", tdb, retro)
	}
	const art = "https://art.gametdb.com/"
	for _, c := range []struct {
		g    covers.Game
		lang string
		want []string
	}{
		{covers.Game{System: "nds", Code: "ZZZE", File: "Secret name.nds"}, "fr", []string{art + "ds/coverM/US/ZZZE.jpg"}},
		{covers.Game{System: "nds", Code: "ZZZP"}, "fr", []string{art + "ds/coverM/FR/ZZZP.jpg", art + "ds/coverM/EN/ZZZP.jpg"}},
		{covers.Game{System: "nds", Code: "ZZZP"}, "xx", []string{art + "ds/coverM/EN/ZZZP.jpg"}},
		{covers.Game{System: "nds", Code: "ZZZD"}, "fr", []string{art + "ds/coverM/DE/ZZZD.jpg", art + "ds/coverM/EN/ZZZD.jpg"}},
		{covers.Game{System: "n3ds", Code: "ZZZJ"}, "fr", []string{art + "3ds/coverM/JA/ZZZJ.jpg"}},
		{covers.Game{System: "gc", Code: "GZZE99"}, "", []string{art + "wii/cover/US/GZZE99.png"}},
		{covers.Game{System: "wiiu", Code: "AZZK99"}, "", []string{art + "wiiu/coverM/KO/AZZK99.jpg"}},
		{covers.Game{System: "ps3", Code: "BLES99999"}, "es", []string{art + "ps3/coverM/ES/BLES99999.jpg", art + "ps3/coverM/EN/BLES99999.jpg"}},
		{covers.Game{System: "ps3", Code: "BLUS99999"}, "es", []string{art + "ps3/coverM/US/BLUS99999.jpg"}},
		// No code, or one that is not: nothing is guessed.
		{covers.Game{System: "nds", File: "Invented Quest (USA).nds"}, "fr", nil},
		{covers.Game{System: "nds", Code: "../E"}, "fr", nil},
		{covers.Game{System: "nds", Code: "####"}, "fr", nil},
		{covers.Game{System: "gba", Code: "ZZZE"}, "fr", nil},
	} {
		if got := tdb[0].Requests(c.g, c.lang); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.g, got, c.want)
		}
	}
	got := retro[0].Requests(covers.Game{System: "gb", File: "Rock & Roll? (Japan).gbc"}, "fr")
	if want := []string{"https://thumbnails.libretro.com/Nintendo%20-%20Game%20Boy%20Color/Named_Boxarts/Rock%20_%20Roll_%20%28Japan%29.png"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := retro[0].Requests(covers.Game{System: "switch", File: "A.nsp"}, "fr"); got != nil {
		t.Errorf("%q", got)
	}
}

// A request holds the address, and headers that are the same on every device.
func TestWhatLeaves(t *testing.T) {
	s := &site{answer: gives("image/jpeg", synthtest.JPEG(300, 200))}
	data, err := covers.NewClient(s).Get(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || c.Width != 300 || c.Height != 200 {
		t.Errorf("%+v, %v", c, err)
	}
	r := s.asked[0]
	if r.Method != http.MethodGet || r.URL.String() != address || r.Body != nil {
		t.Errorf("%s %s", r.Method, r.URL)
	}
	if want := (http.Header{"User-Agent": {"SyncSave"}, "Accept": {"image/png, image/jpeg"}}); len(r.Header) != len(want) || r.Header.Get("User-Agent") != "SyncSave" || r.Header.Get("Accept") != want["Accept"][0] {
		t.Errorf("headers: %v", r.Header)
	}
}

func TestOnlyTheSourcesAreAsked(t *testing.T) {
	s := &site{answer: gives("image/png", synthtest.PNG(100, 100))}
	c := covers.NewClient(s)
	for _, a := range []string{
		"http://art.gametdb.com/a.png", "https://example.net/a.png", "https://art.gametdb.com.example.net/a.png",
		"https://art.gametdb.com:8443/a.png", "https://me@art.gametdb.com/a.png", "file:///a.png",
	} {
		if _, err := c.Get(context.Background(), a); err == nil {
			t.Errorf("%s: asked", a)
		}
	}
	if s.count() != 0 {
		t.Errorf("%d requests", s.count())
	}
	for to, want := range map[string]bool{
		"https://art.gametdb.com/other.png": true, "/other.png": true,
		"https://example.net/other.png": false, "http://art.gametdb.com/other.png": false, "https://thumbnails.libretro.com/other.png": false,
	} {
		s := &site{}
		s.answer = func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/other.png" {
				http.Redirect(w, r, to, http.StatusFound)
				return
			}
			gives("image/png", synthtest.PNG(100, 100))(w, r)
		}
		_, err := covers.NewClient(s).Get(context.Background(), address)
		if (err == nil) != want || !want && (!errors.Is(err, covers.ErrNone) || s.count() != 1) {
			t.Errorf("to %s: %v, %d requests", to, err, s.count())
		}
		if want && s.asked[1].Header.Get("Referer") != "" {
			t.Errorf("to %s: a referer", to)
		}
	}
	loop := &site{answer: func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, address, http.StatusFound) }}
	if _, err := covers.NewClient(loop).Get(context.Background(), address); err == nil || loop.count() > 5 {
		t.Errorf("%v, %d requests", err, loop.count())
	}
}

func TestHostileAnswers(t *testing.T) {
	// A PNG that says it is 60000 pixels a side.
	huge := bytes.Clone(synthtest.PNG(100, 100))
	binary.BigEndian.PutUint32(huge[16:], 60000)
	binary.BigEndian.PutUint32(huge[20:], 60000)
	good := synthtest.PNG(100, 100)
	for name, h := range map[string]http.HandlerFunc{
		"a page":          gives("text/html", []byte("<html>")),
		"a page as a PNG": gives("image/png", []byte("<html>")),
		"a PNG as a page": gives("text/html", good),
		"a PNG as a JPEG": gives("image/jpeg", good),
		"an SVG":          gives("image/svg+xml", []byte("<svg/>")),
		"no type":         gives("", good),
		"cut":             gives("image/png", good[:len(good)/2]),
		"huge sides":      gives("image/png", huge),
		"a dot":           gives("image/png", synthtest.PNG(1, 1)),
		"too long":        gives("image/png", append(bytes.Clone(good), make([]byte, 5<<20)...)),
		"said to be longer": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "99999999")
			gives("image/png", good)(w, r)
		},
		"not found": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
	} {
		if data, err := covers.NewClient(&site{answer: h}).Get(context.Background(), address); !errors.Is(err, covers.ErrNone) || data != nil {
			t.Errorf("%s: %d bytes, %v", name, len(data), err)
		}
	}
	data, err := covers.NewClient(&site{answer: gives("image/png", synthtest.PNG(1200, 600))}).Get(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || c.Width != 512 || c.Height != 256 {
		t.Errorf("%+v, %v", c, err)
	}
}

func TestRetryAfter(t *testing.T) {
	for v, want := range map[string]time.Duration{
		"": time.Hour, "120": 2 * time.Minute, "0": time.Minute, "-5": time.Hour, "99999999999": 7 * 24 * time.Hour, "soon": time.Hour,
		"Fri, 01 Jan 2027 12:30:00 GMT": 30 * time.Minute,
	} {
		for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
			s := &site{answer: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Date", "Fri, 01 Jan 2027 12:00:00 GMT")
				w.Header().Set("Retry-After", v)
				w.WriteHeader(status)
			}}
			_, err := covers.NewClient(s).Get(context.Background(), address)
			var we *covers.WaitError
			if !errors.As(err, &we) || we.For != want {
				t.Errorf("%q: %v, want %s", v, err, want)
			}
		}
	}
}

// shop is a store on a simulated clock.
type shop struct {
	t     *testing.T
	dir   string
	site  *site
	now   time.Duration
	store *covers.Store
	may   bool
}

func newShop(t *testing.T) *shop {
	s := &shop{t: t, dir: filepath.Join(t.TempDir(), "covers"), site: &site{answer: gives("image/png", synthtest.PNG(200, 300))}, may: true}
	s.open()
	return s
}

func (s *shop) open() {
	s.store = covers.Open(s.dir, covers.NewClient(s.site), func() time.Duration { return s.now }, func(ctx context.Context, d time.Duration) error {
		s.now += d
		return ctx.Err()
	})
}

var (
	quest = covers.Ref{System: "nds", Title: "quest"}
	yes   = true
	no    = false
)

func (s *shop) set(allowed, shown *bool) {
	s.t.Helper()
	if err := s.store.Set(allowed, shown, "fr"); err != nil {
		s.t.Fatal(err)
	}
}

// look asks for a European game: two addresses.
func (s *shop) look(r covers.Ref) {
	src := covers.Sources([]string{"gametdb"})
	if s.store.Wants(r, src, "a") {
		s.store.Fetch(context.Background(), r, "a", covers.Game{System: "nds", Code: "ZZZP"}, src, func() bool { return s.may })
	}
}

func (s *shop) wantAsked(n int) {
	s.t.Helper()
	if got := s.site.count(); got != n {
		s.t.Errorf("%d requests, want %d", got, n)
	}
}

func (s *shop) files() int {
	f, _ := filepath.Glob(filepath.Join(s.dir, "*.png"))
	return len(f)
}

func TestNothingBeforeTheAgreement(t *testing.T) {
	s := newShop(t)
	if s.store.Settings() != (covers.Settings{}) {
		t.Errorf("%+v", s.store.Settings())
	}
	fetch := func() {
		s.store.Fetch(context.Background(), quest, "a", covers.Game{System: "nds", Code: "ZZZP"}, covers.Sources([]string{"gametdb"}), func() bool { return true })
	}
	s.look(quest)
	fetch()
	s.set(nil, &yes) // the shelf shows covers, the player said nothing
	s.look(quest)
	fetch()
	s.set(&yes, &no) // they agreed, and look at the cartridges
	s.look(quest)
	fetch()
	s.wantAsked(0)
	s.set(nil, &yes)
	s.look(quest)
	s.wantAsked(1)
	k, ok := s.store.Of(quest)
	if data, read := s.store.Read(k.ID); !ok || !read || k.Source != "gametdb" || len(data) == 0 {
		t.Errorf("%+v %v %v", k, ok, read)
	}
	// Back to the cartridges: nothing is lost, nothing leaves.
	s.set(nil, &no)
	s.look(covers.Ref{System: "nds", Title: "other"})
	s.wantAsked(1)
	if s.files() != 1 {
		t.Error("the cover is gone")
	}
	// A no empties the folder, and lasts.
	s.set(&no, nil)
	s.open()
	s.set(nil, &yes)
	s.look(quest)
	s.wantAsked(1)
	if _, ok := s.store.Of(quest); ok || s.files() != 0 || s.store.Settings() != (covers.Settings{Answered: true, Shown: true, Language: "fr"}) {
		t.Errorf("%v, %d files, %+v", ok, s.files(), s.store.Settings())
	}
}

func TestANoStopsTheRequestInProgress(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.site.answer = func(w http.ResponseWriter, r *http.Request) {
		s.set(&no, nil)
		gives("image/png", synthtest.PNG(200, 300))(w, r)
	}
	s.look(quest)
	if _, ok := s.store.Of(quest); ok || s.files() != 0 {
		t.Error("a cover kept after the no")
	}
	s.wantAsked(1)
}

func TestARemovedCoverStaysRemoved(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.look(quest)
	if ok, err := s.store.Remove(quest); !ok || err != nil || s.files() != 0 {
		t.Fatalf("%v, %v", ok, err)
	}
	if ok, _ := s.store.Remove(quest); ok {
		t.Error("removed twice")
	}
	s.look(quest)
	s.open()
	s.look(quest)
	s.set(&no, nil)
	s.set(&yes, nil)
	s.look(quest)
	s.wantAsked(1)
}

func TestFailuresAreRemembered(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.site.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	before := s.now
	s.look(quest)
	s.wantAsked(2) // FR then EN
	if s.now == before {
		t.Error("no pause between two requests")
	}
	for range 3 {
		s.now += 30 * 24 * time.Hour
		s.look(quest)
		s.open()
	}
	s.wantAsked(2)

	// An error of the site: not before five minutes, then longer and longer.
	other := covers.Ref{System: "nds", Title: "other"}
	s.site.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }
	s.look(other)
	s.look(other)
	s.now += 4 * time.Minute
	s.look(other)
	s.wantAsked(3)
	s.now += 2 * time.Minute
	s.look(other)
	s.now += 6 * time.Minute
	s.look(other)
	s.wantAsked(4)
	// The delay the site asks for.
	s.now += time.Hour
	s.site.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "7200")
		w.WriteHeader(http.StatusTooManyRequests)
	}
	s.look(other)
	s.now += 119 * time.Minute
	s.look(other)
	s.wantAsked(5)
	s.site.answer = gives("image/png", synthtest.PNG(200, 300))
	s.now += 2 * time.Minute
	s.look(other)
	s.wantAsked(6)
	if _, ok := s.store.Of(other); !ok {
		t.Error("no cover after the delay")
	}
}

// Without a network, the covers come soon after it is back.
func TestOfflineIsShort(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.site.down = true
	for range 8 {
		s.look(quest)
		s.now += 6 * time.Hour
	}
	s.look(quest)
	s.site.down = false
	s.now += 16 * time.Minute
	s.look(quest)
	if _, ok := s.store.Of(quest); !ok {
		t.Error("no cover once the network is back")
	}
}

func TestNothingLeavesWhenItMayNot(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.may = false
	s.look(quest)
	s.wantAsked(0)
	s.may = true
	s.look(quest)
	s.wantAsked(1)
}

// The folder may hold anything: an unreadable list is no agreement, and only
// what its hash names is given.
func TestHostileFolder(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.look(quest)
	k, _ := s.store.Of(quest)
	if err := os.WriteFile(filepath.Join(s.dir, k.ID+".png"), []byte("something else"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.store.Read(k.ID); ok {
		t.Error("another content given")
	}
	for _, bad := range []string{"", "{", `{"allowed":true,"shown":true,"language":"../x","kept":[{"system":"nds","title":"quest","id":"../../state","size":1}]}`} {
		if err := os.WriteFile(filepath.Join(s.dir, "index.json"), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		s.open()
		if _, ok := s.store.Of(quest); ok || s.store.Settings().Language != "" {
			t.Errorf("%q: %+v", bad, s.store.Settings())
		}
	}
	for _, id := range []string{"../index.json", "..", k.ID} {
		if _, ok := s.store.Read(id); ok {
			t.Errorf("%q given", id)
		}
	}
}

func TestTheGamesThatLeftTakeTheirCover(t *testing.T) {
	s := newShop(t)
	s.set(&yes, &yes)
	s.look(quest)
	if err := s.store.Keep(func(covers.Ref) bool { return false }); err != nil || s.files() != 0 {
		t.Errorf("%v, %d files", err, s.files())
	}
}
