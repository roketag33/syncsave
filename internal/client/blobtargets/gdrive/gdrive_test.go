package gdrive_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive/gdrivetest"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/blob/blobtest"
)

const player = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

var key = "syncsave/" + player + "/v/ab/ab" + strings.Repeat("0", 62) + ".tar.zst"

// sleeps records the simulated waits of a Store.
type sleeps struct {
	mu   sync.Mutex
	list []time.Duration
}

func (s *sleeps) sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, d)
	return ctx.Err()
}

func newStore(t *testing.T, g *gdrivetest.Server, chunk int) (*gdrive.Store, *sleeps) {
	t.Helper()
	sl := &sleeps{}
	st, err := gdrive.New(gdrive.Config{
		// A refused token is renewed, as the Daemon does by the Service.
		Token: renewing(g), HTTPClient: g.Client(), Sleep: sl.sleep, ChunkSize: chunk,
		Endpoints: gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, sl
}

func renewing(g *gdrivetest.Server) gdrive.TokenSource {
	var mu sync.Mutex
	token := g.NewAccessToken()
	return func(_ context.Context, refused string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if refused == token {
			token = g.NewAccessToken()
		}
		return token, nil
	}
}

func checkClean(t *testing.T, g *gdrivetest.Server, err error) {
	t.Helper()
	if err == nil {
		return
	}
	for _, s := range append(g.Secrets(), g.URL) {
		if strings.Contains(err.Error(), s) {
			t.Error("an error message holds a secret or an address")
		}
	}
}

func readAll(t *testing.T, s blob.Store, k string) []byte {
	t.Helper()
	rc, err := s.Get(context.Background(), k)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// E08-REQ-46, INV-11: the common suite, with whole uploads and with
// uploads in many chunks.
func TestConformance(t *testing.T) {
	for name, chunk := range map[string]int{"OneChunk": 0, "ManyChunks": 1000} {
		t.Run(name, func(t *testing.T) {
			blobtest.Run(t, func(t *testing.T) blob.Store {
				s, _ := newStore(t, gdrivetest.New(t), chunk)
				return s
			})
		})
	}
}

// The file is named by its whole key in the folder SyncSave, made once; a
// file moved or trashed by the player is found, or missing.
func TestLayoutAndTrash(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	other := strings.Replace(key, "/v/ab/", "/v/cd/", 1)
	for _, k := range []string{key, other} {
		if _, err := s.Put(ctx, k, strings.NewReader("archive")); err != nil {
			t.Fatal(err)
		}
	}
	files := g.Files()
	if len(files) != 2 {
		t.Fatalf("%d files, want 2", len(files))
	}
	for _, f := range files {
		if len(f.Parents) != 1 || g.FolderName(f.Parents[0]) != gdrive.FolderName || f.Parents[0] != files[0].Parents[0] {
			t.Errorf("file in %v, want the only folder %s", f.Parents, gdrive.FolderName)
		}
	}
	g.Trash(key)
	if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Stat of a file in the trash = %v, want ErrNotFound", err)
	}
	if _, err := s.Put(ctx, key, strings.NewReader("archive")); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, s, key); string(got) != "archive" {
		t.Errorf("Get after writing again = %q", got)
	}
}

// A folder SyncSave deleted between two uploads is made again.
func TestFolderDeletedMeanwhile(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	if _, err := s.Put(ctx, key, strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	folder := g.Files()[0].Parents[0]
	req, _ := http.NewRequest(http.MethodDelete, g.APIURL()+"/files/"+folder, nil)
	req.Header.Set("Authorization", "Bearer "+g.NewAccessToken())
	if resp, err := g.Client().Do(req); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
	}
	other := strings.Replace(key, "/v/ab/", "/v/cd/", 1)
	if _, err := s.Put(ctx, other, strings.NewReader("b")); err != nil {
		t.Fatalf("Put after the folder was deleted: %v", err)
	}
}

// E08-REQ-55: a content altered on its way is deleted and fails; nothing
// stays under the key.
func TestCorruptedUpload(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	g.CorruptUploads(1)
	_, err := s.Put(ctx, key, strings.NewReader("archive"))
	if err == nil {
		t.Fatal("Put of an altered content: expected an error")
	}
	checkClean(t, g, err)
	if n := len(g.Files()); n != 0 {
		t.Errorf("%d files left by the altered upload, want 0", n)
	}
	if _, err := s.Put(ctx, key, strings.NewReader("archive")); err != nil {
		t.Errorf("Put again: %v", err)
	}
}

// A cut session goes on from what Google holds; one that never ends leaves
// no file.
func TestCutSession(t *testing.T) {
	ctx := context.Background()
	content := bytes.Repeat([]byte("0123456789"), 1000)
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 3000)
	g.CutUploads(2)
	n, err := s.Put(ctx, key, bytes.NewReader(content))
	if err != nil || n != int64(len(content)) {
		t.Fatalf("Put over a cut connection = %d, %v", n, err)
	}
	if got := readAll(t, s, key); !bytes.Equal(got, content) {
		t.Error("the content written over a cut connection differs")
	}

	g = gdrivetest.New(t)
	s, sl := newStore(t, g, 0)
	g.CutUploads(1000)
	_, err = s.Put(ctx, key, bytes.NewReader(content))
	if !errors.Is(err, blobtargets.ErrUnavailable) {
		t.Errorf("Put over a connection always cut = %v, want ErrUnavailable", err)
	}
	checkClean(t, g, err)
	if len(g.Files()) != 0 {
		t.Error("a cut session left a file")
	}
	if len(sl.list) == 0 || len(sl.list) > 8 {
		t.Errorf("%d waits, want a bounded number", len(sl.list))
	}
}

// E08-REQ-56: two devices write the same key together: at least one file
// stays, and both read the same one.
func TestTwoDevicesWriteTheSameKey(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	a, _ := newStore(t, g, 0)
	b, _ := newStore(t, g, 0)
	var wg sync.WaitGroup
	for i, s := range []*gdrive.Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Put(ctx, key, strings.NewReader(strings.Repeat("x", 100+i))); err != nil {
				t.Errorf("Put %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	if n := len(g.Named(key)); n < 1 {
		t.Fatalf("%d files under the key, want at least 1", n)
	}
	if !bytes.Equal(readAll(t, a, key), readAll(t, b, key)) {
		t.Error("the two devices read two different files")
	}
}

// E08-REQ-56, E08-REQ-57: among doubles spread over several pages, the
// oldest one is read, then the one with the smaller id; a deletion removes
// them all.
func TestDoubles(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	g.Place("d", key, []byte("newest"), at.Add(time.Hour))
	g.Place("c", key, []byte("same date, greater id"), at)
	g.Place("b", key, []byte("reference"), at)
	g.Place("e", key, []byte("newer"), at.Add(time.Minute))
	g.SetPageSize(1)
	a, _ := newStore(t, g, 0)
	b, _ := newStore(t, g, 0)
	for _, s := range []*gdrive.Store{a, b} {
		if got := readAll(t, s, key); string(got) != "reference" {
			t.Errorf("Get among doubles = %q, want the oldest with the smaller id", got)
		}
		if n, err := s.Stat(ctx, key); err != nil || n != int64(len("reference")) {
			t.Errorf("Stat among doubles = %d, %v", n, err)
		}
	}
	if n, existed, err := a.Upload(ctx, key, strings.NewReader("mine")); err != nil || !existed || n != int64(len("reference")) {
		t.Errorf("Upload on a key already there = %d, %v, %v", n, existed, err)
	}
	if n := len(g.Named(key)); n != 4 {
		t.Errorf("an upload changed the doubles: %d files, want 4", n)
	}
	if err := a.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if n := len(g.Files()); n != 0 {
		t.Errorf("%d doubles left by Delete, want 0", n)
	}
}

// An incomplete search is a passing failure, never an absence.
func TestIncompleteSearch(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	g.SetIncomplete(true)
	_, err := s.Stat(ctx, key)
	if !errors.Is(err, blobtargets.ErrUnavailable) || errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Stat with an incomplete search = %v, want ErrUnavailable", err)
	}
	if _, err := s.Put(ctx, key, strings.NewReader("x")); !errors.Is(err, blobtargets.ErrUnavailable) {
		t.Errorf("Put with an incomplete search = %v, want ErrUnavailable", err)
	}
	if len(g.Files()) != 0 {
		t.Error("a file was written although the key could not be looked up")
	}
}

// E08-REQ-58: a rate limit or a 5xx is tried again after growing waits,
// then is a passing failure; a full quota is a refusal at once.
func TestRetries(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		status int
		reason string
	}{
		{http.StatusForbidden, "userRateLimitExceeded"},
		{http.StatusForbidden, "rateLimitExceeded"},
		{http.StatusTooManyRequests, "rateLimitExceeded"},
		{http.StatusInternalServerError, "internalError"},
		{http.StatusServiceUnavailable, "backendError"},
	} {
		for _, where := range []string{"GET /drive/v3/files", "POST /upload/", "PUT /upload/"} {
			g := gdrivetest.New(t)
			s, sl := newStore(t, g, 0)
			g.Fail(3, where, tc.status, tc.reason)
			if _, err := s.Put(ctx, key, strings.NewReader("x")); err != nil {
				t.Errorf("%s %d %s three times: %v", where, tc.status, tc.reason, err)
			}
			if len(sl.list) != 3 {
				t.Errorf("%s %d %s: waits %v, want 3", where, tc.status, tc.reason, sl.list)
			}
			for i := 1; i < len(sl.list); i++ {
				if sl.list[i] <= sl.list[i-1] {
					t.Errorf("the waits do not grow: %v", sl.list)
				}
			}

			g = gdrivetest.New(t)
			s, sl = newStore(t, g, 0)
			g.Fail(100, where, tc.status, tc.reason)
			_, err := s.Put(ctx, key, strings.NewReader("x"))
			if !errors.Is(err, blobtargets.ErrUnavailable) {
				t.Errorf("%s %d %s for ever = %v, want ErrUnavailable", where, tc.status, tc.reason, err)
			}
			checkClean(t, g, err)
			if len(sl.list) != 4 {
				t.Errorf("%s %d %s for ever: %d waits, want 4", where, tc.status, tc.reason, len(sl.list))
			}
			for _, d := range sl.list {
				if d > 10*time.Second {
					t.Errorf("a wait of %v, want at most 10 s", d)
				}
			}
		}
	}

	g := gdrivetest.New(t)
	s, sl := newStore(t, g, 0)
	g.Fail(1, "PUT /upload/", http.StatusForbidden, "storageQuotaExceeded")
	_, err := s.Put(ctx, key, strings.NewReader("x"))
	if blobtargets.Code(err) != blobtargets.CodeRefused || len(sl.list) != 0 {
		t.Errorf("full quota = %v after %d waits, want a refusal at once", err, len(sl.list))
	}
}

// E08-REQ-54: a token that expires in the middle of an upload is renewed
// and the upload goes on: one session, one file. A token the source cannot
// renew stops with its own cause.
func TestTokenExpiresDuringUpload(t *testing.T) {
	ctx := context.Background()
	content := bytes.Repeat([]byte("0123456789"), 1000)
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 3000)
	g.ExpireOnChunk(2)
	if _, err := s.Put(ctx, key, bytes.NewReader(content)); err != nil {
		t.Fatalf("Put with a token that expires: %v", err)
	}
	if n := g.Requests("POST /upload/"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
	if got := readAll(t, s, key); !bytes.Equal(got, content) || len(g.Files()) != 1 {
		t.Error("the content sent across two tokens differs, or was sent twice")
	}

	g = gdrivetest.New(t)
	st, err := gdrive.New(gdrive.Config{Token: gdrive.StaticToken(g.NewAccessToken()), HTTPClient: g.Client(),
		Endpoints: gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()}})
	if err != nil {
		t.Fatal(err)
	}
	g.ExpireAccessTokens()
	_, err = st.Stat(ctx, key)
	if !errors.Is(err, blobtargets.ErrUnauthorized) {
		t.Errorf("Stat with an expired token = %v, want ErrUnauthorized", err)
	}
	checkClean(t, g, err)
}

func TestAccountAndTest(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	acc, err := s.Account(ctx)
	if want := g.Account(); err != nil || acc.ID != want.ID || acc.Email != want.Email {
		t.Errorf("Account = %+v, %v; want %+v", acc, err, want)
	}
	if err := s.Test(ctx, player); err != nil {
		t.Errorf("Test: %v", err)
	}
	if n := len(g.Files()); n != 0 {
		t.Errorf("%d files left by Test, want 0", n)
	}
	if g.Requests("GET /drive/v3/files/") == 0 || g.Requests("DELETE /drive/v3/files/") == 0 {
		t.Error("Test did not read back and delete its file")
	}
	g.CorruptUploads(1)
	if err := s.Test(ctx, player); blobtargets.Code(err) != blobtargets.CodeTestFailed {
		t.Errorf("Test over an altering storage = %v, want storage_test_failed", err)
	}
	if n := len(g.Files()); n != 0 {
		t.Errorf("%d files left by a failed Test, want 0", n)
	}
	if err := s.Test(ctx, "../x"); err == nil {
		t.Error("Test accepted an invalid player id")
	}
}

// A search of Google may not list a file just made: the Store that wrote it
// still finds it, and deletes it.
func TestSearchLags(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	g.SetLag(true)
	if err := s.Test(ctx, player); err != nil {
		t.Errorf("Test while the searches lag: %v", err)
	}
	if n := len(g.Files()); n != 0 {
		t.Errorf("%d files left, want 0", n)
	}
	if _, err := s.Put(ctx, key, strings.NewReader("archive")); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Stat(ctx, key); err != nil || n != int64(len("archive")) {
		t.Errorf("Stat = %d, %v", n, err)
	}
	g.Trash(key)
	if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Stat of a file in the trash = %v, want ErrNotFound", err)
	}
}

// A search of Google may still list a file just deleted: nothing relies on
// it. The key is missing, a new upload writes the archive again and is not
// given up for the file that is gone (INV-8); a double that is still there
// is read instead.
func TestSearchListsDeletedFiles(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	if _, err := s.Put(ctx, key, strings.NewReader("archive")); err != nil {
		t.Fatal(err)
	}
	g.SetStale(true)
	g.Remove(key)
	if _, err := s.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Stat of a deleted file still listed = %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Get of a deleted file still listed = %v, want ErrNotFound", err)
	}
	other, _ := newStore(t, g, 0)
	if _, existed, err := other.Upload(ctx, key, strings.NewReader("archive")); err != nil || existed {
		t.Errorf("Upload over a deleted file still listed: existed %v, %v", existed, err)
	}
	if n := len(g.Named(key)); n != 1 {
		t.Fatalf("%d files under the key, want 1", n)
	}
	if got := readAll(t, s, key); string(got) != "archive" {
		t.Errorf("Get = %q", got)
	}
}

// Two clients opened one after the other on the same account share what was
// just written: the second one finds it although the searches lag.
func TestWrittenShared(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	g.SetLag(true)
	var w gdrive.Written
	open := func() *gdrive.Store {
		s, err := gdrive.New(gdrive.Config{Token: renewing(g), HTTPClient: g.Client(), Written: &w,
			Endpoints: gdrive.Endpoints{APIURL: g.APIURL(), UploadURL: g.UploadURL()}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := open().Put(ctx, key, strings.NewReader("archive")); err != nil {
		t.Fatal(err)
	}
	if n, err := open().Stat(ctx, key); err != nil || n != int64(len("archive")) {
		t.Errorf("Stat by a second client = %d, %v", n, err)
	}
	if _, existed, err := open().Upload(ctx, key, strings.NewReader("archive")); err != nil || !existed || len(g.Named(key)) != 1 {
		t.Errorf("Upload by a second client: existed %v, %v, %d files", existed, err, len(g.Named(key)))
	}
}

// The token and the archive never follow a session to another address, and
// an error says nothing of it.
func TestSessionElsewhereRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/upload"):
			w.Header().Set("Location", "https://evil.example/upload?upload_id=x")
		case r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `{"id":"folder"}`)
		default:
			_, _ = io.WriteString(w, `{"files":[]}`)
		}
	}))
	defer srv.Close()
	var hosts []string
	hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		return http.DefaultTransport.RoundTrip(r)
	})}
	s, err := gdrive.New(gdrive.Config{Token: gdrive.StaticToken("ya29.x"), HTTPClient: hc,
		Endpoints: gdrive.Endpoints{APIURL: srv.URL, UploadURL: srv.URL + "/upload"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(context.Background(), key, strings.NewReader("x")); err == nil || strings.Contains(err.Error(), "evil") {
		t.Errorf("Put to a session elsewhere = %v, want an error without the address", err)
	}
	for _, h := range hosts {
		if !strings.HasPrefix(srv.URL, "http://"+h) {
			t.Errorf("a request went to %s", h)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Story 8.6: the accounts of a Google Drive are read through all its pages;
// an incomplete search never approves; the test leaves the folder of its
// account.
func TestCheckAccount(t *testing.T) {
	ctx := context.Background()
	g := gdrivetest.New(t)
	s, _ := newStore(t, g, 0)
	const other = "0190a1b2-c3d4-7e5f-8a9b-ffffffffffff"
	check := func(what, id string, want error) {
		t.Helper()
		if err := s.CheckAccount(ctx, id); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	check("empty", player, nil)
	if err := s.Test(ctx, player); err != nil {
		t.Fatal(err)
	}
	check("its own folder", player, nil)
	check("the folder of another account", other, blobtargets.ErrOtherAccount)
	g.Trash(blobtargets.AccountFolder(player))
	check("folder in the trash", other, nil)

	g.SetPageSize(1)
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	g.Place("a", "syncsave/"+other+"/v/ab/x.tar.zst", nil, now)
	g.Place("z", "notes.txt", nil, now)
	check("archives of another account on the last page", player, blobtargets.ErrOtherAccount)
	g.Place("0", key, nil, now)
	check("archives of both", player, nil)
	g.SetIncomplete(true)
	check("incomplete search", player, blobtargets.ErrUnavailable)

	// Another Google account sees none of it.
	g.SetIncomplete(false)
	g.SignIn(gdrivetest.Account{ID: "99887766554433221100", Email: "other@example.test"})
	s, _ = newStore(t, g, 0)
	check("another Google account", "0190a1b2-c3d4-7e5f-8a9b-eeeeeeeeeeee", nil)
}
