package webdav_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav/webdavtest"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/blob/blobtest"
)

const player = "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

var (
	key       = "syncsave/" + player + "/v/ab/ab" + strings.Repeat("0", 62) + ".tar.zst"
	otherKey  = "syncsave/" + player + "/v/cd/cd" + strings.Repeat("1", 62) + ".tar.zst"
	tmpFolder = "syncsave/" + player + "/tmp"
)

func newStore(t *testing.T, s *webdavtest.Server) *webdav.Store {
	t.Helper()
	st, err := webdav.New(webdav.Config{URL: s.URL, Username: s.User, Password: s.Password, HTTPClient: s.Client()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return st
}

// secretsOf lists what no error message may hold: the password, its Basic
// form, the URL and the username.
func secretsOf(s *webdavtest.Server, password string) []string {
	return []string{password, base64.StdEncoding.EncodeToString([]byte(s.User + ":" + password)), s.URL, s.User}
}

// assertClean fails when the message of err holds one of secrets; the
// message is shown with them masked.
func assertClean(t *testing.T, err error, secrets []string) {
	t.Helper()
	if err == nil {
		return
	}
	msg := err.Error()
	masked, leak := msg, false
	for _, sec := range secrets {
		if sec != "" && strings.Contains(msg, sec) {
			leak = true
			masked = strings.ReplaceAll(masked, sec, "<secret>")
		}
	}
	if leak {
		t.Errorf("the error message holds a password, a URL or a username: %q", masked)
	}
}

// tmpFiles returns the files left in the temporary folder of the Player.
func tmpFiles(files map[string][]byte) []string {
	var out []string
	for p := range files {
		if strings.HasPrefix(p, tmpFolder+"/") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// INV-11, E08-REQ-24: the WebDAV client passes the suite of blob.Store.
func TestConformance(t *testing.T) {
	t.Parallel()
	blobtest.Run(t, func(t *testing.T) blob.Store { return newStore(t, webdavtest.New(t)) })
}

// cutReader gives left bytes, then err.
type cutReader struct {
	left int
	err  error
}

func (c *cutReader) Read(p []byte) (int, error) {
	if c.left == 0 {
		return 0, c.err
	}
	n := min(len(p), c.left)
	for i := range p[:n] {
		p[i] = 'x'
	}
	c.left -= n
	return n, nil
}

// sizedCutReader announces size bytes and gives fewer before its error, as
// a file cut in the middle of its upload.
type sizedCutReader struct {
	*cutReader
	size int
}

func (s sizedCutReader) Len() int { return s.size }

// E08-REQ-14: a write cut in the middle returns the error of the reader and
// leaves nothing under the key nor in the temporary folder.
func TestCutWriteLeavesNoTrace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, known := range []bool{false, true} {
		t.Run("KnownLength="+strconv.FormatBool(known), func(t *testing.T) {
			s := webdavtest.New(t)
			st := newStore(t, s)
			boom := errors.New("cable pulled")
			cut := &cutReader{left: 64 << 10, err: boom}
			var r io.Reader = cut
			if known {
				r = sizedCutReader{cutReader: cut, size: 128 << 10}
			}
			_, err := st.Put(ctx, key, r)
			if !errors.Is(err, boom) {
				t.Fatalf("Put = %v, want the error of the reader", err)
			}
			assertClean(t, err, secretsOf(s, s.Password))
			if _, err := st.Stat(ctx, key); !errors.Is(err, blob.ErrNotFound) {
				t.Errorf("Stat after a cut write = %v, want ErrNotFound", err)
			}
			files := s.Files()
			if _, ok := files[key]; ok {
				t.Error("a cut write left a file under the key")
			}
			if left := tmpFiles(files); len(left) != 0 {
				t.Errorf("a cut write left files in the temporary folder: %v", left)
			}
			if n := s.Requests("MOVE"); n != 0 {
				t.Errorf("a cut write sent %d MOVE, want none", n)
			}
			if n := s.Requests(http.MethodDelete); n == 0 {
				t.Error("a cut write did not delete its temporary file")
			}
		})
	}
}

// eofReader records whether its reader reached its end.
type eofReader struct {
	r   io.Reader
	eof bool
}

func (e *eofReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if errors.Is(err, io.EOF) {
		e.eof = true
	}
	return n, err
}

// E08-REQ-15: a second Put of a key is answered 412 on its MOVE, which
// counts as a success: the first content and its size stay, the temporary
// file is deleted.
func TestExistingKeyKeepsTheFirstContent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	st := newStore(t, s)
	first := []byte("first content")
	if n, err := st.Put(ctx, key, bytes.NewReader(first)); err != nil || n != int64(len(first)) {
		t.Fatalf("first Put = %d, %v", n, err)
	}
	moves := s.Requests("MOVE")
	second := &eofReader{r: strings.NewReader("second, other and longer content")}
	n, err := st.Put(ctx, key, second)
	if err != nil {
		t.Fatalf("second Put = %v, want nil", err)
	}
	if n != int64(len(first)) {
		t.Errorf("second Put returned %d, want the stored size %d", n, len(first))
	}
	if !second.eof {
		t.Error("second Put did not read its reader to the end")
	}
	if got := s.Requests("MOVE") - moves; got != 1 {
		t.Errorf("second Put sent %d MOVE, want 1", got)
	}
	files := s.Files()
	if !bytes.Equal(files[key], first) {
		t.Errorf("stored content = %q, want %q", files[key], first)
	}
	if left := tmpFiles(files); len(left) != 0 {
		t.Errorf("files left in the temporary folder: %v", left)
	}
}

// onlyReader hides every method of its reader but Read.
type onlyReader struct{ io.Reader }

// A folder removed behind the back of the Store is created again.
func TestPutCreatesMissingFoldersAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("TemporaryFolder", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		if _, err := st.Put(ctx, key, strings.NewReader("one")); err != nil {
			t.Fatal(err)
		}
		if err := st.Delete(ctx, tmpFolder); err != nil {
			t.Fatal(err)
		}
		// The PUT gets 409; the content can seek back: it is sent again.
		n, err := st.Put(ctx, otherKey, bytes.NewReader([]byte("two")))
		if err != nil || n != 3 {
			t.Fatalf("Put after the temporary folder was removed = %d, %v", n, err)
		}
		files := s.Files()
		if string(files[otherKey]) != "two" {
			t.Errorf("stored content = %q, want %q", files[otherKey], "two")
		}
		if left := tmpFiles(files); len(left) != 0 {
			t.Errorf("files left in the temporary folder: %v", left)
		}
	})

	t.Run("TemporaryFolderContentAlreadyRead", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		if _, err := st.Put(ctx, key, strings.NewReader("one")); err != nil {
			t.Fatal(err)
		}
		if err := st.Delete(ctx, tmpFolder); err != nil {
			t.Fatal(err)
		}
		// The content was read by the refused PUT and cannot be read again.
		_, err := st.Put(ctx, otherKey, onlyReader{strings.NewReader("two")})
		if err == nil {
			t.Fatal("Put of a content read once into a removed folder: expected an error")
		}
		if code := webdav.Code(err); code != webdav.CodeTestFailed {
			t.Errorf("Code = %q, want %q (error %v)", code, webdav.CodeTestFailed, err)
		}
		assertClean(t, err, secretsOf(s, s.Password))
		if _, ok := s.Files()[otherKey]; ok {
			t.Error("a failed Put left a file under the key")
		}
	})

	t.Run("DestinationFolder", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		if _, err := st.Put(ctx, key, strings.NewReader("one")); err != nil {
			t.Fatal(err)
		}
		if err := st.Delete(ctx, "syncsave/"+player+"/v"); err != nil {
			t.Fatal(err)
		}
		// The MOVE gets 409, the parents are created again, the MOVE is
		// sent once more.
		if n, err := st.Put(ctx, key, strings.NewReader("again")); err != nil || n != 5 {
			t.Fatalf("Put after the folder of the key was removed = %d, %v", n, err)
		}
		files := s.Files()
		if string(files[key]) != "again" {
			t.Errorf("stored content = %q, want %q", files[key], "again")
		}
		if n := s.Requests("MOVE"); n != 3 {
			t.Errorf("%d MOVE sent, want 3 (one, then 409 and a new one)", n)
		}
		if left := tmpFiles(files); len(left) != 0 {
			t.Errorf("files left in the temporary folder: %v", left)
		}
	})
}

// A file is sent from its current offset, with its length.
func TestPutFromFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	st := newStore(t, s)
	f, err := os.Create(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("header:payload"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(int64(len("header:")), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	n, err := st.Put(ctx, key, f)
	if err != nil || n != int64(len("payload")) {
		t.Fatalf("Put = %d, %v; want %d", n, err, len("payload"))
	}
	if got := s.Files()[key]; string(got) != "payload" {
		t.Errorf("stored content = %q, want %q", got, "payload")
	}
}

// E08-REQ-02, E08-REQ-03: the connection test writes, reads back and
// deletes a file; a refused credential and a storage out of reach give
// their stable codes.
func TestConnectionTest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("Succeeds", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		if err := st.Test(ctx, player); err != nil {
			t.Fatalf("Test = %v", err)
		}
		if files := s.Files(); len(files) != 0 {
			t.Errorf("Test left files: %v", tmpFiles(files))
		}
		if n := s.Requests("MKCOL"); n != 3 {
			t.Errorf("%d MKCOL, want 3 (syncsave/, the Player, tmp/)", n)
		}
		// Follow-up review of story 8.1 (L1): the test file takes the path
		// of an archive, a PUT in tmp/ then a MOVE under its key.
		if n := s.Requests(http.MethodPut); n != 1 {
			t.Errorf("%d PUT, want 1", n)
		}
		if n := s.Requests("MOVE"); n != 1 {
			t.Errorf("%d MOVE, want 1 (the test file moved under its key)", n)
		}
		if n := s.Requests(http.MethodGet); n < 1 {
			t.Errorf("%d GET, want the written file read back", n)
		}
		// The clean-up of the temporary file, then the test file.
		if n := s.Requests(http.MethodDelete); n != 2 {
			t.Errorf("%d DELETE, want 2", n)
		}
		// The folders are there: a Put needs no new folder of the Player.
		if _, err := st.Put(ctx, key, strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("WrongPassword", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		old := s.Password
		s.SetPassword("changed-" + old)
		err := st.Test(ctx, player)
		if !errors.Is(err, webdav.ErrUnauthorized) || webdav.Code(err) != webdav.CodeAuthFailed {
			t.Fatalf("Test with a refused password = %v (code %q), want %q", err, webdav.Code(err), webdav.CodeAuthFailed)
		}
		assertClean(t, err, append(secretsOf(s, old), secretsOf(s, s.Password)...))
	})

	t.Run("ServerDown", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		s.Down()
		err := st.Test(ctx, player)
		if !errors.Is(err, webdav.ErrUnavailable) || webdav.Code(err) != webdav.CodeUnavailable {
			t.Fatalf("Test with the server down = %v (code %q), want %q", err, webdav.Code(err), webdav.CodeUnavailable)
		}
		assertClean(t, err, secretsOf(s, s.Password))
		s.Up()
		if err := st.Test(ctx, player); err != nil {
			t.Fatalf("Test once the server is back = %v", err)
		}
	})

	t.Run("InvalidPlayer", func(t *testing.T) {
		s := webdavtest.New(t)
		st := newStore(t, s)
		for _, id := range []string{"", "0190A1B2-C3D4-7E5F-8A9B-0C1D2E3F4A5B", "../x", player + "/tmp"} {
			err := st.Test(ctx, id)
			if err == nil {
				t.Errorf("Test(%q): expected an error", id)
				continue
			}
			if code := webdav.Code(err); code != webdav.CodeTestFailed {
				t.Errorf("Test(%q) code = %q, want %q", id, code, webdav.CodeTestFailed)
			}
		}
		if n := s.Requests(""); n != 0 {
			t.Errorf("an invalid player id sent %d requests, want none", n)
		}
	})

	t.Run("ReadBackDiffers", func(t *testing.T) {
		var deletes atomic.Int32
		fake := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			switch r.Method {
			case "MKCOL", http.MethodPut, "MOVE":
				w.WriteHeader(http.StatusCreated)
			case http.MethodGet:
				_, _ = io.WriteString(w, "not what was written")
			case http.MethodDelete:
				deletes.Add(1)
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		defer fake.Close()
		st, err := webdav.New(webdav.Config{URL: fake.URL + "/dav/", Username: "bob", Password: "fake-secret-password", HTTPClient: fake.Client()})
		if err != nil {
			t.Fatal(err)
		}
		err = st.Test(ctx, player)
		if !errors.Is(err, webdav.ErrTestFailed) || webdav.Code(err) != webdav.CodeTestFailed {
			t.Fatalf("Test against a storage that changes the file = %v (code %q), want %q", err, webdav.Code(err), webdav.CodeTestFailed)
		}
		if strings.Contains(err.Error(), "fake-secret-password") {
			t.Error("the error message holds the password")
		}
		if deletes.Load() == 0 {
			t.Error("the test file was not deleted")
		}
	})
}

// E08-REQ-10: no error message holds the password, the URL or the username,
// whatever the failure.
func TestErrorsHoldNoSecret(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	st := newStore(t, s)
	old := s.Password
	if _, err := st.Put(ctx, key, strings.NewReader("content")); err != nil {
		t.Fatal(err)
	}
	calls := []struct {
		name string
		run  func() error
	}{
		// The folders of key are known: the PUT itself is refused.
		{"PutKnownFolder", func() error { _, err := st.Put(ctx, key, strings.NewReader("content")); return err }},
		// A new folder: the MKCOL is refused.
		{"PutNewFolder", func() error { _, err := st.Put(ctx, otherKey, strings.NewReader("other")); return err }},
		{"Get", func() error {
			rc, err := st.Get(ctx, key)
			if err == nil {
				rc.Close()
			}
			return err
		}},
		{"Stat", func() error { _, err := st.Stat(ctx, key); return err }},
		{"Delete", func() error { return st.Delete(ctx, otherKey) }},
		{"Test", func() error { return st.Test(ctx, player) }},
	}

	s.SetPassword("changed-" + old)
	secrets := append(secretsOf(s, old), secretsOf(s, s.Password)...)
	for _, c := range calls {
		err := c.run()
		if webdav.Code(err) != webdav.CodeAuthFailed {
			t.Errorf("%s with a refused password = %v (code %q), want %q", c.name, err, webdav.Code(err), webdav.CodeAuthFailed)
		}
		assertClean(t, err, secrets)
	}

	s.Down()
	for _, c := range calls {
		err := c.run()
		if webdav.Code(err) != webdav.CodeUnavailable {
			t.Errorf("%s with the server down = %v (code %q), want %q", c.name, err, webdav.Code(err), webdav.CodeUnavailable)
		}
		assertClean(t, err, secrets)
	}
	s.Up()

	s.SetPassword(old)
	rc, err := st.Get(ctx, otherKey)
	if err == nil {
		rc.Close()
	}
	if !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Get of a missing key = %v, want ErrNotFound", err)
	}
	assertClean(t, err, secrets)
	_, err = st.Stat(ctx, otherKey)
	if !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("Stat of a missing key = %v, want ErrNotFound", err)
	}
	assertClean(t, err, secrets)
	_, err = st.Put(ctx, otherKey, &cutReader{left: 10, err: errors.New("cut")})
	if err == nil {
		t.Error("Put of a cut content: expected an error")
	}
	assertClean(t, err, secrets)
}

// E08-REQ-05: plain http is accepted only towards a loopback address.
func TestNew(t *testing.T) {
	t.Parallel()
	const password = "hunter2-secret"
	for _, tc := range []struct {
		name, url string
		want      error
		code      string
	}{
		{"PublicHTTP", "http://cloud.example/", protocol.ErrStorageURLInsecure, protocol.CodeStorageURLInsecure},
		{"PublicHTTPWithPath", "http://cloud.example/remote.php/dav/files/bob/", protocol.ErrStorageURLInsecure, protocol.CodeStorageURLInsecure},
		{"Garbage", "not a url", protocol.ErrStorageURLInvalid, protocol.CodeStorageURLInvalid},
		{"Scheme", "ftp://cloud.example/", protocol.ErrStorageURLInvalid, protocol.CodeStorageURLInvalid},
		{"Credentials", "https://bob:" + password + "@cloud.example/", protocol.ErrStorageURLInvalid, protocol.CodeStorageURLInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := webdav.New(webdav.Config{URL: tc.url, Username: "bob", Password: password})
			if !errors.Is(err, tc.want) {
				t.Fatalf("New(%q) = %v, want %v", tc.url, err, tc.want)
			}
			if code := webdav.Code(err); code != tc.code {
				t.Errorf("Code = %q, want %q", code, tc.code)
			}
			if msg := err.Error(); strings.Contains(msg, password) || strings.Contains(msg, "cloud.example") {
				t.Errorf("the error message holds the address or the password: %q", strings.ReplaceAll(msg, password, "<secret>"))
			}
		})
	}
	for _, u := range []string{
		"http://127.0.0.1:1/",
		"http://localhost:8081/remote.php/dav/files/bob/",
		"http://[::1]:8081/dav",
		"https://cloud.example/remote.php/dav/files/bob",
	} {
		if _, err := webdav.New(webdav.Config{URL: u, Username: "bob", Password: password}); err != nil {
			t.Errorf("New(%q) = %v, want nil", u, err)
		}
	}
	if _, err := webdav.New(webdav.Config{URL: "https://cloud.example/", Password: password}); err == nil {
		t.Error("New without a username: expected an error")
	}
	if _, err := webdav.New(webdav.Config{URL: "https://cloud.example/", Username: "bob"}); err == nil {
		t.Error("New without a password: expected an error")
	}
}

func TestCode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("op: %w", webdav.ErrUnauthorized), webdav.CodeAuthFailed},
		{fmt.Errorf("op: %w: %w", webdav.ErrUnavailable, context.Canceled), webdav.CodeUnavailable},
		{fmt.Errorf("op: %w", webdav.ErrTestFailed), webdav.CodeTestFailed},
		{fmt.Errorf("op: %w", webdav.ErrRefused), webdav.CodeRefused},
		{fmt.Errorf("op: %w: %w", webdav.ErrUnavailable, webdav.ErrAddressForbidden), webdav.CodeAddressForbidden},
		{fmt.Errorf("op: %w", protocol.ErrStorageURLInsecure), protocol.CodeStorageURLInsecure},
		{fmt.Errorf("op: %w", protocol.ErrStorageURLInvalid), protocol.CodeStorageURLInvalid},
		{fmt.Errorf("op: %w", blob.ErrInvalidKey), webdav.CodeTestFailed},
		{errors.New("anything else"), webdav.CodeTestFailed},
	} {
		if got := webdav.Code(tc.err); got != tc.want {
			t.Errorf("Code(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

// Follow-up review of story 8.1 (M5): Upload tells a key that already held
// a blob, kept in place, from a blob it has just written.
func TestUploadReportsExistingKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := webdavtest.New(t)
	st := newStore(t, s)
	n, existed, err := st.Upload(ctx, key, strings.NewReader("first"))
	if err != nil || existed || n != int64(len("first")) {
		t.Fatalf("first Upload = %d, existed %v, %v; want %d, false", n, existed, err, len("first"))
	}
	n, existed, err = st.Upload(ctx, key, strings.NewReader("second, longer"))
	if err != nil || !existed || n != int64(len("first")) {
		t.Fatalf("second Upload = %d, existed %v, %v; want the size of the kept blob, true", n, existed, err)
	}
	if got := s.Files()[key]; string(got) != "first" {
		t.Errorf("stored content = %q, want the first blob kept", got)
	}
	if left := tmpFiles(s.Files()); len(left) != 0 {
		t.Errorf("files left in the temporary folder: %v", left)
	}
}

// Follow-up review of story 8.1 (L2): a write the storage refuses by
// itself (507 quota full, 403 read-only folder, 413) gives
// storage_refused; a status that passes (429, 503) stays
// storage_unavailable. Nothing is left under the key.
func TestRefusedWrites(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tc := range []struct {
		status int
		want   error
		code   string
	}{
		{http.StatusInsufficientStorage, webdav.ErrRefused, webdav.CodeRefused},
		{http.StatusForbidden, webdav.ErrRefused, webdav.CodeRefused},
		{http.StatusRequestEntityTooLarge, webdav.ErrRefused, webdav.CodeRefused},
		{http.StatusTooManyRequests, webdav.ErrUnavailable, webdav.CodeUnavailable},
		{http.StatusServiceUnavailable, webdav.ErrUnavailable, webdav.CodeUnavailable},
	} {
		t.Run(strconv.Itoa(tc.status), func(t *testing.T) {
			s := webdavtest.New(t)
			st := newStore(t, s)
			s.RefuseWrites(tc.status)
			_, err := st.Put(ctx, key, strings.NewReader("content"))
			if !errors.Is(err, tc.want) || webdav.Code(err) != tc.code {
				t.Fatalf("Put with %d = %v (code %q), want %q", tc.status, err, webdav.Code(err), tc.code)
			}
			assertClean(t, err, secretsOf(s, s.Password))
			if err := st.Test(ctx, player); webdav.Code(err) != tc.code {
				t.Errorf("Test with %d = %v, want %q", tc.status, err, tc.code)
			}
			s.RefuseWrites(0)
			if _, ok := s.Files()[key]; ok {
				t.Error("a refused write left a file under the key")
			}
			if _, err := st.Put(ctx, key, strings.NewReader("content")); err != nil {
				t.Errorf("Put once the storage takes writes again = %v", err)
			}
		})
	}
}

// E08-REQ-26: the client runs no external program; only the test server
// imports x/net/webdav.
func TestNoExternalProgram(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{".", "webdavtest"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no Go file in %s: %v", dir, err)
		}
		for _, f := range files {
			af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", f, err)
			}
			for _, imp := range af.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatalf("%s: import %s: %v", f, imp.Path.Value, err)
				}
				if p == "os/exec" {
					t.Errorf("%s imports os/exec", f)
				}
				if p == "golang.org/x/net/webdav" && dir == "." {
					t.Errorf("%s imports golang.org/x/net/webdav, kept for the test server", f)
				}
			}
		}
	}
}

// Story 8.6: the folders under syncsave/ tell the accounts of a storage; a
// storage that refuses or does not answer is never approved.
func TestCheckAccount(t *testing.T) {
	ctx := context.Background()
	s := webdavtest.New(t)
	st := newStore(t, s)
	const other = "0190a1b2-c3d4-7e5f-8a9b-ffffffffffff"
	check := func(what, id string, want error) {
		t.Helper()
		if err := st.CheckAccount(ctx, id); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	check("no folder", player, nil)
	s.Place("syncsave/readme.txt", []byte("x"))
	s.Place(other+"/x", []byte("x"))
	check("no account", player, nil)
	s.Place("syncsave/"+other+"/v/ab/x.tar.zst", []byte("x"))
	check("another account", player, blobtargets.ErrOtherAccount)
	check("its own", other, nil)
	if err := st.Test(ctx, player); err != nil {
		t.Fatal(err)
	}
	check("both", player, nil)
	s.SetPassword("changed")
	check("refused credential", player, webdav.ErrUnauthorized)
	s.Down()
	check("down", player, webdav.ErrUnavailable)
}
