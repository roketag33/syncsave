// Package gdrive is the client of the storage of the Player in Google Drive
// (story 8.2), over the API v3. Store implements blobtargets.Store, so the
// Daemon keeps the archives of Versions there under the keys the Service
// uses (version.BlobKey).
//
// The name of a file is the whole key; the files go to a folder "SyncSave"
// the application creates. Google Drive lets two files have the same name,
// so a key is looked up by its exact name, wherever the player moved the
// file, and the oldest file by the clock of Google is the one of the key.
// The scope is drive.file: the application only sees its own files.
//
// The access token goes only in the Authorization header: it is never
// logged nor put in an error message or a URL. Error messages hold neither
// an address nor an answer of Google: only the operation, the HTTP status
// and a sentinel of package blobtargets.
package gdrive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// Addresses of the API v3. They are constants: nothing the Service answers
// sends the Daemon elsewhere. Only the tests replace them (Endpoints).
const (
	DefaultAPIURL    = "https://www.googleapis.com/drive/v3"
	DefaultUploadURL = "https://www.googleapis.com/upload/drive/v3"
)

// FolderName is the folder of the Google Drive of the player that receives
// the archives.
const FolderName = "SyncSave"

const (
	folderMIME = "application/vnd.google-apps.folder"
	userAgent  = "SyncSave"
	// maxAnswerBytes caps a JSON answer.
	maxAnswerBytes = 4 << 20
	// maxAttempts bounds the tries of one request under a rate limit or a
	// 5xx: the waits are 1, 2, 4 and 8 seconds, each with less than one more
	// second at random.
	maxAttempts = 5
	// maxPages bounds a search that never ends.
	maxPages = 1000

	dialTimeout           = 10 * time.Second
	tlsTimeout            = 10 * time.Second
	responseHeaderTimeout = 60 * time.Second
	// requestTimeout bounds one request with its answer, the reading of an
	// archive aside.
	requestTimeout = 5 * time.Minute
	// cleanupTimeout bounds the removal of what a failed upload left, which
	// runs even when its context is canceled.
	cleanupTimeout = 30 * time.Second
)

// defaultChunkSize is the size of one request of an upload; Google wants a
// multiple of 256 KiB.
const defaultChunkSize = 4 << 20

// Endpoints replaces the addresses of the API, for tests only.
type Endpoints struct {
	APIURL    string
	UploadURL string
}

// TokenSource gives the access token of the next request. refused is the
// token Google has just refused (401), "" otherwise: the source must then
// give another one. An error that wraps blobtargets.ErrUnauthorized or
// blobtargets.ErrUnavailable is passed on.
type TokenSource func(ctx context.Context, refused string) (string, error)

// StaticToken is a TokenSource of a single token: refused, it cannot give
// another one.
func StaticToken(token string) TokenSource {
	return func(_ context.Context, refused string) (string, error) {
		if refused != "" || token == "" {
			return "", fmt.Errorf("gdrive: the access token is no longer valid: %w", blobtargets.ErrUnauthorized)
		}
		return token, nil
	}
}

// Config is what Store needs to reach Google Drive.
type Config struct {
	Token TokenSource
	// HTTPClient is the client of every request; nil means a default one
	// that follows no redirect.
	HTTPClient *http.Client
	// Endpoints replaces the addresses of the API; zero means Google.
	Endpoints Endpoints
	// Sleep waits between two tries; nil means the real time.
	Sleep func(ctx context.Context, d time.Duration) error
	// ChunkSize replaces the size of one request of an upload, for tests;
	// 0 means 4 MiB.
	ChunkSize int
	// Written are the files already written, shared by the Stores opened one
	// after the other on the same account; nil means those of this Store only.
	Written *Written
}

// maxWritten bounds the files a Written remembers.
const maxWritten = 256

// Written remembers the files just written, by key: a search of Google may
// not list them yet. It is safe for concurrent use.
type Written struct {
	mu  sync.Mutex
	ids map[string]string
}

func (w *Written) id(key string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ids[key]
}

// remember records the file written under key; "" forgets it.
func (w *Written) remember(key, id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if id == "" {
		delete(w.ids, key)
		return
	}
	if w.ids == nil || len(w.ids) >= maxWritten {
		// The old ones are listed by now.
		w.ids = map[string]string{}
	}
	w.ids[key] = id
}

// Store is a blobtargets.Store in Google Drive. It is safe for concurrent
// use.
type Store struct {
	token     TokenSource
	hc        *http.Client
	api       string
	upload    string
	sleep     func(ctx context.Context, d time.Duration) error
	chunkSize int

	written *Written

	mu     sync.Mutex
	folder string // id of the folder SyncSave, "" until known
}

var _ blobtargets.Store = (*Store)(nil)

// New returns a Store on the Google Drive the tokens of cfg open.
func New(cfg Config) (*Store, error) {
	if cfg.Token == nil {
		return nil, errors.New("gdrive: a token source is required")
	}
	s := &Store{written: cfg.Written, token: cfg.Token, hc: cfg.HTTPClient, sleep: cfg.Sleep, chunkSize: cfg.ChunkSize,
		api: strings.TrimRight(cfg.Endpoints.APIURL, "/"), upload: strings.TrimRight(cfg.Endpoints.UploadURL, "/")}
	if s.written == nil {
		s.written = &Written{}
	}
	if s.api == "" {
		s.api = DefaultAPIURL
	}
	if s.upload == "" {
		s.upload = DefaultUploadURL
	}
	if s.hc == nil {
		s.hc = defaultHTTPClient
	}
	if s.sleep == nil {
		s.sleep = realSleep
	}
	if s.chunkSize <= 0 {
		s.chunkSize = defaultChunkSize
	}
	return s, nil
}

var defaultHTTPClient = newHTTPClient()

func newHTTPClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = tlsTimeout
	t.ResponseHeaderTimeout = responseHeaderTimeout
	return &http.Client{
		Transport: t,
		// A redirect could lead the token elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func realSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Account is the Google account the tokens belong to. ID is the stable
// identifier of the user in Google Drive (about.user.permissionId), Email
// serves the display only.
type Account struct {
	ID    string
	Email string
}

// Account reads the account of the tokens.
func (s *Store) Account(ctx context.Context) (Account, error) {
	var out struct {
		User struct {
			PermissionID string `json:"permissionId"`
			EmailAddress string `json:"emailAddress"`
		} `json:"user"`
	}
	if err := s.getJSON(ctx, "about", s.api+"/about?"+url.Values{"fields": {"user(permissionId,emailAddress)"}}.Encode(), &out); err != nil {
		return Account{}, err
	}
	if out.User.PermissionID == "" {
		return Account{}, errors.New("gdrive about: the answer names no account")
	}
	return Account{ID: out.User.PermissionID, Email: out.User.EmailAddress}, nil
}

// file is a file as Google Drive describes it.
type file struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        string `json:"size"`
	CreatedTime string `json:"createdTime"`
	SHA256      string `json:"sha256Checksum"`
}

const fileFields = "id,name,size,createdTime,sha256Checksum"

func (f *file) size() (int64, error) {
	n, err := strconv.ParseInt(f.Size, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("gdrive: invalid size in the answer")
	}
	return n, nil
}

// before reports whether f is the file of the key rather than g: the older
// by the clock of Google, then the smaller identifier (E08-REQ-56). The
// dates only tell apart two files of the same Version (INV-16).
func (f *file) before(g *file) bool {
	ft, ferr := time.Parse(time.RFC3339, f.CreatedTime)
	gt, gerr := time.Parse(time.RFC3339, g.CreatedTime)
	if ferr == nil && gerr == nil && !ft.Equal(gt) {
		return ft.Before(gt)
	}
	return f.ID < g.ID
}

// oldest is the file of the key among files, nil when there is none.
func oldest(files []file) *file {
	var ref *file
	for i := range files {
		if ref == nil || files[i].before(ref) {
			ref = &files[i]
		}
	}
	return ref
}

// search lists every file that matches q, through all its pages. An
// incomplete search is a temporary failure, never an absence.
func (s *Store) search(ctx context.Context, op, q string) ([]file, error) {
	var out []file
	err := s.searchPages(ctx, op, q, fileFields, 100, func(files []file) bool {
		out = append(out, files...)
		return false
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// searchPages gives each page of the files that match q to each, until it
// returns true. An incomplete search is a temporary failure, as in search.
func (s *Store) searchPages(ctx context.Context, op, q, fields string, size int, each func([]file) (done bool)) error {
	page := ""
	for range maxPages {
		v := url.Values{
			"q":        {q},
			"spaces":   {"drive"},
			"pageSize": {strconv.Itoa(size)},
			"fields":   {"nextPageToken,incompleteSearch,files(" + fields + ")"},
		}
		if page != "" {
			v.Set("pageToken", page)
		}
		var ans struct {
			NextPageToken    string `json:"nextPageToken"`
			IncompleteSearch bool   `json:"incompleteSearch"`
			Files            []file `json:"files"`
		}
		if err := s.getJSON(ctx, op, s.api+"/files?"+v.Encode(), &ans); err != nil {
			return err
		}
		if ans.IncompleteSearch {
			return fmt.Errorf("gdrive %s: incomplete search: %w", op, blobtargets.ErrUnavailable)
		}
		if each(ans.Files) || ans.NextPageToken == "" {
			return nil
		}
		page = ans.NextPageToken
	}
	return fmt.Errorf("gdrive %s: endless search: %w", op, blobtargets.ErrUnavailable)
}

// filesOf lists the files that hold key, those in the trash left out: a
// file the player threw away is missing (E08-REQ-32). A valid key holds no
// quote nor backslash.
func (s *Store) filesOf(ctx context.Context, op, key string) ([]file, error) {
	// Read before the search: a double older than this file already exists,
	// and the search finds it. Read after, this file could look like the
	// oldest one while another writer is about to remove it.
	mine := s.written.id(key)
	all, err := s.search(ctx, op, "name = '"+key+"' and trashed = false")
	if err != nil {
		return nil, err
	}
	files := all[:0]
	for _, f := range all {
		if f.Name == key && f.ID != "" {
			files = append(files, f)
		}
		if f.ID == mine {
			mine = ""
		}
	}
	if mine == "" {
		return files, nil
	}
	f, err := s.fileOf(ctx, op, mine)
	if err != nil {
		return nil, err
	}
	if f != nil && f.Name == key {
		files = append(files, *f)
	}
	return files, nil
}

// fileOf reads the file id, nil when it is gone or in the trash.
func (s *Store) fileOf(ctx context.Context, op, id string) (*file, error) {
	resp, err := s.do(ctx, op, http.MethodGet, s.fileURL(id)+"?"+url.Values{"fields": {fileFields + ",trashed"}}.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		drain(resp)
		return nil, nil
	default:
		return nil, failure(op, resp)
	}
	var f struct {
		file
		Trashed bool `json:"trashed"`
	}
	if err := decode(op, resp, &f); err != nil {
		return nil, err
	}
	if f.Trashed {
		return nil, nil
	}
	return &f.file, nil
}

// reference is the file of key among files, nil when there is none. A search
// may still list a file deleted or thrown away a moment ago (by the pruning
// of the Service, for instance): the file is read by its identifier before
// anything relies on it, so that no Version is held to be kept by a file that
// is gone (INV-8). trusted is a file known to exist, "" for none.
func (s *Store) reference(ctx context.Context, op, key string, files []file, trusted string) (*file, error) {
	for {
		ref := oldest(files)
		if ref == nil || ref.ID == trusted {
			return ref, nil
		}
		now, err := s.fileOf(ctx, op, ref.ID)
		if err != nil {
			return nil, err
		}
		if now != nil && now.Name == key {
			return now, nil
		}
		gone := ref.ID
		files = slices.DeleteFunc(slices.Clone(files), func(f file) bool { return f.ID == gone })
	}
}

// folderID is the folder SyncSave, created when it is missing. A folder
// moved, renamed or in double loses nothing: the archives are found by their
// name.
func (s *Store) folderID(ctx context.Context) (string, error) {
	s.mu.Lock()
	id := s.folder
	s.mu.Unlock()
	if id != "" {
		return id, nil
	}
	id, err := s.ensureFolder(ctx, FolderName, nil)
	if err != nil {
		return "", err
	}
	s.setFolder(id)
	return id, nil
}

// ensureFolder is the folder named name, created in parents when there is
// none anywhere.
func (s *Store) ensureFolder(ctx context.Context, name string, parents []string) (string, error) {
	found, err := s.search(ctx, "folder", "name = '"+name+"' and mimeType = '"+folderMIME+"' and trashed = false")
	if err != nil {
		return "", err
	}
	if ref := oldest(found); ref != nil && ref.ID != "" {
		return ref.ID, nil
	}
	body, _ := json.Marshal(struct {
		Name     string   `json:"name"`
		MIMEType string   `json:"mimeType"`
		Parents  []string `json:"parents,omitempty"`
	}{name, folderMIME, parents})
	var made file
	if err := s.doJSON(ctx, "folder", http.MethodPost, s.api+"/files?fields=id", body, &made); err != nil {
		return "", err
	}
	if made.ID == "" {
		return "", errors.New("gdrive folder: the answer names no folder")
	}
	return made.ID, nil
}

// CheckAccount returns blobtargets.ErrOtherAccount when this Google Drive
// keeps files of other SyncSave accounts and none of the Player (story
// 8.6). The scope drive.file shows the files of SyncSave only. Those that
// someone else shares with the player do not count: anyone could share one.
// It writes nothing.
func (s *Store) CheckAccount(ctx context.Context, playerID string) error {
	check := blobtargets.AccountCheck{PlayerID: playerID}
	err := s.searchPages(ctx, "accounts", "'me' in owners and trashed = false", "id,name", 1000, func(files []file) bool {
		for _, f := range files {
			if check.See(blobtargets.AccountOf(f.Name)) {
				return true
			}
		}
		return false
	})
	if err != nil {
		return err
	}
	return check.Err()
}

func (s *Store) setFolder(id string) {
	s.mu.Lock()
	s.folder = id
	s.mu.Unlock()
}

// Stat returns the size of key, or an error that wraps blob.ErrNotFound.
func (s *Store) Stat(ctx context.Context, key string) (int64, error) {
	ref, err := s.find(ctx, "stat", key)
	if err != nil {
		return 0, err
	}
	return ref.size()
}

func (s *Store) find(ctx context.Context, op, key string) (*file, error) {
	if err := blob.ValidateKey(key); err != nil {
		return nil, err
	}
	files, err := s.filesOf(ctx, op, key)
	if err != nil {
		return nil, err
	}
	ref, err := s.reference(ctx, op, key, files, "")
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, fmt.Errorf("gdrive %s: %w", op, blob.ErrNotFound)
	}
	return ref, nil
}

// Get opens the content of key, or returns an error that wraps
// blob.ErrNotFound. The caller closes the body.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	ref, err := s.find(ctx, "get", key)
	if err != nil {
		return nil, err
	}
	resp, err := s.do(ctx, "get", http.MethodGet, s.fileURL(ref.ID)+"?alt=media", nil, nil)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusNotFound:
		drain(resp)
		return nil, fmt.Errorf("gdrive get: %w", blob.ErrNotFound)
	}
	return nil, failure("get", resp)
}

// Delete removes every file that holds key (E08-REQ-57), for good: the
// quota of the player is freed without going through the trash. A missing
// key is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := blob.ValidateKey(key); err != nil {
		return err
	}
	files, err := s.filesOf(ctx, "delete", key)
	if err != nil {
		return err
	}
	var errs []error
	for _, f := range files {
		if err := s.deleteFile(ctx, f.ID); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		s.written.remember(key, "")
	}
	return errors.Join(errs...)
}

func (s *Store) deleteFile(ctx context.Context, id string) error {
	resp, err := s.do(ctx, "delete", http.MethodDelete, s.fileURL(id), nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusNotFound {
		drain(resp)
		return nil
	}
	return failure("delete", resp)
}

// cleanupFile deletes a file this Store has just written, even when ctx is
// canceled.
func (s *Store) cleanupFile(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	return s.deleteFile(ctx, id)
}

func (s *Store) fileURL(id string) string { return s.api + "/files/" + url.PathEscape(id) }

// Put writes the content of r under key, as Upload.
func (s *Store) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	size, _, err := s.Upload(ctx, key, r)
	return size, err
}

// Upload writes the content of r under key, unless key already holds a
// file, which stays (existed true). Google Drive has no unique name: the
// key is looked up again after the upload, and when the file of the key is
// not the one just written (E08-REQ-56), that one is deleted; the file of
// another device never is. A file whose size or SHA-256 at Google differs
// from what was sent is deleted and gives an error (E08-REQ-55).
func (s *Store) Upload(ctx context.Context, key string, r io.Reader) (size int64, existed bool, err error) {
	if err := blob.ValidateKey(key); err != nil {
		return 0, false, err
	}
	if r == nil {
		r = bytes.NewReader(nil)
	}
	files, err := s.filesOf(ctx, "put", key)
	if err != nil {
		return 0, false, err
	}
	ref, err := s.reference(ctx, "put", key, files, "")
	if err != nil {
		return 0, false, err
	}
	if ref != nil {
		if _, err := io.Copy(io.Discard, r); err != nil {
			return 0, false, fmt.Errorf("gdrive put: read the content: %w", err)
		}
		size, err := ref.size()
		return size, err == nil, err
	}
	mine, sent, err := s.send(ctx, key, r)
	if err != nil {
		return 0, false, err
	}
	s.written.remember(key, mine.ID)
	if files, err = s.filesOf(ctx, "put", key); err == nil {
		ref, err = s.reference(ctx, "put", key, files, mine.ID)
	}
	if err != nil {
		// The file is whole and verified, but this Store cannot tell whether
		// it is the one of the key: it stays, a double loses nothing, and the
		// next try finds it.
		return 0, false, err
	}
	if ref == nil || ref.ID == mine.ID || !ref.before(mine) {
		return sent, false, nil
	}
	size, err = ref.size()
	if err != nil {
		return 0, false, err
	}
	// Best effort: a double that stays is pruned with its key.
	_ = s.cleanupFile(ctx, mine.ID)
	s.written.remember(key, ref.ID)
	return size, true, nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Test checks the access before it is kept: it writes a small random file
// for the Player by the path of every archive, reads it back, compares it
// and deletes it (E08-REQ-51).
func (s *Store) Test(ctx context.Context, playerID string) error {
	if !uuidPattern.MatchString(playerID) {
		return errors.New("gdrive test: the player id is not a lowercase uuid")
	}
	name := make([]byte, 16)
	want := make([]byte, 32)
	_, _ = rand.Read(name)
	_, _ = rand.Read(want)
	probe := "syncsave/" + playerID + "/connection-test-" + hex.EncodeToString(name)
	done := false
	defer func() {
		if !done {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
			defer cancel()
			_ = s.Delete(ctx, probe)
		}
	}()
	n, existed, err := s.Upload(ctx, probe, bytes.NewReader(want))
	if err != nil {
		return err
	}
	if existed || n != int64(len(want)) {
		return fmt.Errorf("gdrive test: the test file was not written whole: %w", blobtargets.ErrTestFailed)
	}
	rc, err := s.Get(ctx, probe)
	if errors.Is(err, blob.ErrNotFound) {
		return fmt.Errorf("gdrive test: the file just written is missing: %w", blobtargets.ErrTestFailed)
	}
	if err != nil {
		return err
	}
	got, err := io.ReadAll(io.LimitReader(rc, int64(len(want))+1))
	rc.Close()
	if err != nil {
		return unavailable("test", err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("gdrive test: %w", blobtargets.ErrTestFailed)
	}
	done = true
	if err := s.Delete(ctx, probe); err != nil {
		return err
	}
	root, err := s.folderID(ctx)
	if err != nil {
		return err
	}
	_, err = s.ensureFolder(ctx, blobtargets.AccountFolder(playerID), []string{root})
	return err
}

// getJSON reads a JSON answer.
func (s *Store) getJSON(ctx context.Context, op, address string, out any) error {
	return s.doJSON(ctx, op, http.MethodGet, address, nil, out)
}

func (s *Store) doJSON(ctx context.Context, op, method, address string, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var h http.Header
	if body != nil {
		h = http.Header{"Content-Type": {"application/json; charset=UTF-8"}}
	}
	resp, err := s.do(ctx, op, method, address, h, body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return failure(op, resp)
	}
	return decode(op, resp, out)
}

func decode(op string, resp *http.Response, out any) error {
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return unavailable(op, err)
	}
	if len(raw) > maxAnswerBytes || json.Unmarshal(raw, out) != nil {
		// The error of the decoder may quote the answer: leave it out.
		return fmt.Errorf("gdrive %s: invalid answer: %w", op, blobtargets.ErrUnavailable)
	}
	return nil
}

// do sends a request until its answer is neither a refused token nor a
// passing failure. A refused token (401) is renewed once by the token
// source; a rate limit or a 5xx waits a growing time, maxAttempts tries in
// all (E08-REQ-58). The caller closes the body of the answer.
func (s *Store) do(ctx context.Context, op, method, address string, header http.Header, body []byte) (*http.Response, error) {
	renewed := false
	token, err := s.token(ctx, "")
	if err != nil {
		return nil, tokenError(op, err)
	}
	for try := 1; ; {
		resp, err := s.once(ctx, op, method, address, header, body, token)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized {
			drain(resp)
			if renewed {
				return nil, fmt.Errorf("gdrive %s: storage answered 401: %w", op, blobtargets.ErrUnauthorized)
			}
			renewed = true
			if token, err = s.token(ctx, token); err != nil {
				return nil, tokenError(op, err)
			}
			continue
		}
		passing, perr := passingFailure(op, resp)
		if !passing {
			return resp, nil
		}
		if try >= maxAttempts {
			return nil, perr
		}
		if err := s.pause(ctx, op, try); err != nil {
			return nil, err
		}
		try++
	}
}

// pause waits before the try that follows the one numbered try.
func (s *Store) pause(ctx context.Context, op string, try int) error {
	d := time.Second << (try - 1)
	if n, err := rand.Int(rand.Reader, big.NewInt(int64(time.Second))); err == nil {
		d += time.Duration(n.Int64())
	}
	if err := s.sleep(ctx, d); err != nil {
		return unavailable(op, err)
	}
	return nil
}

// once sends one request with token.
func (s *Store) once(ctx context.Context, op, method, address string, header http.Header, body []byte, token string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, rd)
	if err != nil {
		return nil, fmt.Errorf("gdrive %s: invalid request", op)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, unavailable(op, err)
	}
	return resp, nil
}

// tokenError passes on the sentinel of the token source; any other error is
// a passing one.
func tokenError(op string, err error) error {
	if errors.Is(err, blobtargets.ErrUnauthorized) || errors.Is(err, blobtargets.ErrUnavailable) {
		return fmt.Errorf("gdrive %s: %w", op, err)
	}
	return fmt.Errorf("gdrive %s: no access token: %w: %w", op, blobtargets.ErrUnavailable, err)
}

// reasons are the 403 of Google Drive that pass by themselves: a rate
// limit, or an API the publisher has not switched on, which is no fault of
// the player.
var passingReasons = map[string]bool{
	"userRateLimitExceeded": true,
	"rateLimitExceeded":     true,
	"dailyLimitExceeded":    true,
	"accessNotConfigured":   true,
	"backendError":          true,
}

// passingFailure reports whether the answer is a rate limit or a failure of
// Google that a later try may not meet, with its error; the body is then
// consumed. A 403 is read and its body put back.
func passingFailure(op string, resp *http.Response) (bool, error) {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusRequestTimeout, resp.StatusCode >= 500:
		drain(resp)
		return true, fmt.Errorf("gdrive %s: storage answered %d: %w", op, resp.StatusCode, blobtargets.ErrUnavailable)
	case resp.StatusCode == http.StatusForbidden:
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxDrainBytes))
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		if passingReasons[reasonOf(raw)] {
			return true, fmt.Errorf("gdrive %s: storage answered 403: %w", op, blobtargets.ErrUnavailable)
		}
	}
	return false, nil
}

// reasonOf is the reason of a JSON error of the API v3.
func reasonOf(raw []byte) string {
	var ans struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &ans) != nil || len(ans.Error.Errors) == 0 {
		return ""
	}
	return ans.Error.Errors[0].Reason
}

// failure is the error of an answer that does not pass, and consumes it: a
// 4xx (403 storageQuotaExceeded for a full quota, for instance) is a refusal
// the player must see (INV-9).
func failure(op string, resp *http.Response) error {
	drain(resp)
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return fmt.Errorf("gdrive %s: storage answered %d: %w", op, resp.StatusCode, blobtargets.ErrRefused)
	}
	return fmt.Errorf("gdrive %s: storage answered %d: %w", op, resp.StatusCode, blobtargets.ErrUnavailable)
}

// unavailable wraps a transport failure. A *url.Error repeats the URL of
// the request: only its cause is kept.
func unavailable(op string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("gdrive %s: %w: %w", op, blobtargets.ErrUnavailable, err)
}

// maxDrainBytes caps what is read of an answer that is thrown away.
const maxDrainBytes = 64 << 10

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
	resp.Body.Close()
}
