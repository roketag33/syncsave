// Package webdav is the client of the storage of the Player: a WebDAV
// server, Nextcloud included (E08). Store implements blob.Store, so the
// Daemon keeps the archives of Versions in the storage of the Player under
// the keys the Service uses (version.BlobKey).
//
// The password goes only in the Authorization header (HTTP Basic): it is
// never logged nor put in an error message, a URL or a command argument.
// Error messages hold neither the URL nor the username: only the
// operation, the HTTP status and a sentinel. The package runs no external
// program and never asks the storage for a conditional write or a lock: a
// blob is written to a temporary file, then moved under its key with
// "Overwrite: F", which keeps the first blob of a key.
package webdav

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// Errors and stable codes of the storage of the Player, common to every
// client (package blobtargets).
const (
	CodeAuthFailed  = blobtargets.CodeAuthFailed
	CodeUnavailable = blobtargets.CodeUnavailable
	CodeRefused     = blobtargets.CodeRefused
	CodeTestFailed  = blobtargets.CodeTestFailed
)

var (
	// ErrUnauthorized: the storage answered 401 (or 403 to the Login Flow).
	ErrUnauthorized = blobtargets.ErrUnauthorized
	// ErrUnavailable: network error, time limit, canceled or expired
	// context during a request, 5xx answer other than 507, or a status
	// that passes (408, 423, 425, 429).
	ErrUnavailable = blobtargets.ErrUnavailable
	// ErrRefused: the storage refused the request itself: a 4xx other than
	// 401 and those that pass, or 507 (quota full).
	ErrRefused = blobtargets.ErrRefused
	// ErrTestFailed: the connection test read back something else than it
	// wrote.
	ErrTestFailed = blobtargets.ErrTestFailed
)

// Code maps an error of this package to its stable code: "" for nil.
func Code(err error) string { return blobtargets.Code(err) }

// Time limits of the default HTTP client and of the clean-up of a
// temporary file.
const (
	dialTimeout = 10 * time.Second
	tlsTimeout  = 10 * time.Second
	// responseHeaderTimeout bounds the wait for the answer once a request,
	// body included, is sent. An upload as a whole has no limit: its length
	// depends on the size of the archive.
	responseHeaderTimeout = 60 * time.Second
	// writeStallTimeout bounds one write on the connection: an upload to a
	// storage that stopped reading fails instead of waiting forever.
	writeStallTimeout = 60 * time.Second
	// cleanupTimeout bounds the deletion of a temporary file, which runs
	// even when the context of the Put is canceled.
	cleanupTimeout = 10 * time.Second
)

const (
	userAgent = "SyncSave"
	// maxAnswerBytes caps a PROPFIND answer.
	maxAnswerBytes = 1 << 20
	// maxDrainBytes caps what is read of an answer that is thrown away, to
	// keep its connection for the next request.
	maxDrainBytes = 64 << 10
)

// Config is what Store needs to reach the storage.
type Config struct {
	// URL is the base folder that holds syncsave/, such as
	// https://cloud.example/remote.php/dav/files/bob/. It must pass
	// protocol.ValidateStorageURL: https, or http towards a loopback
	// address.
	URL      string
	Username string
	Password string
	// HTTPClient is the client of every request; nil means a default
	// client: system TLS roots, proxy from the environment, time limits to
	// connect, for the TLS handshake, for the answer headers and for a
	// stalled write, no limit on a whole transfer, no redirect followed.
	HTTPClient *http.Client
}

// Store is a blob.Store in a WebDAV folder. It is safe for concurrent use.
type Store struct {
	base     string // validated base URL, with a trailing slash
	username string
	password string
	hc       *http.Client

	// mkcol lets one folder creation run at a time, so that two Puts do not
	// create the same folder together.
	mkcol chan struct{}

	mu   sync.Mutex
	dirs map[string]bool     // folders known to exist, relative, with a trailing slash
	keys map[string]*keyLock // one lock per key being moved
}

var _ blobtargets.Store = (*Store)(nil)

type keyLock struct {
	ch   chan struct{}
	refs int
}

var (
	errEmptyUsername = errors.New("webdav: empty username")
	errEmptyPassword = errors.New("webdav: empty password")
)

// New returns a Store on the folder of cfg. An address that
// protocol.ValidateStorageURL refuses gives an error that wraps
// protocol.ErrStorageURLInsecure or protocol.ErrStorageURLInvalid.
func New(cfg Config) (*Store, error) {
	base, err := protocol.ValidateStorageURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("webdav: storage address: %w", err)
	}
	if cfg.Username == "" {
		return nil, errEmptyUsername
	}
	if cfg.Password == "" {
		return nil, errEmptyPassword
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = defaultHTTPClient
	}
	return &Store{
		base:     base,
		username: cfg.Username,
		password: cfg.Password,
		hc:       hc,
		mkcol:    make(chan struct{}, 1),
		dirs:     make(map[string]bool),
		keys:     make(map[string]*keyLock),
	}, nil
}

// defaultHTTPClient is shared by the Stores and the Login Flow, so that they
// share their idle connections.
var defaultHTTPClient = newHTTPClient()

func newHTTPClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := d.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return stallConn{c}, nil
	}
	t.TLSHandshakeTimeout = tlsTimeout
	t.ResponseHeaderTimeout = responseHeaderTimeout
	return &http.Client{
		Transport: t,
		// A redirect could lead the credential elsewhere, or to plain http.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// stallConn gives every write writeStallTimeout to complete.
type stallConn struct{ net.Conn }

func (c stallConn) Write(b []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(time.Now().Add(writeStallTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

// Put writes the content of r under key: a PUT of a temporary file in
// syncsave/<player>/tmp/, then a MOVE under key with "Overwrite: F". A key
// that already holds a blob keeps it: Put then returns its size, r being
// read to its end. An error of r is returned wrapped; it leaves nothing
// under key, and the temporary file is deleted in every case.
func (s *Store) Put(ctx context.Context, key string, r io.Reader) (int64, error) {
	size, _, err := s.Upload(ctx, key, r)
	return size, err
}

// Upload is Put that also reports whether key already held a blob, which
// stays in place (existed true): size is then the size of that blob, whose
// content the caller should check before trusting it (another device, or
// anyone with access to the storage, wrote it).
func (s *Store) Upload(ctx context.Context, key string, r io.Reader) (size int64, existed bool, err error) {
	if err := blob.ValidateKey(key); err != nil {
		return 0, false, err
	}
	if r == nil {
		r = bytes.NewReader(nil)
	}
	l := layout(key)
	if err := s.ensureDirs(ctx, "put", l.all, false); err != nil {
		return 0, false, err
	}
	// No ".part" extension: Nextcloud forbids it in every file name (it
	// uses it internally) and would refuse the PUT with 400.
	tmp := l.tmpDirs[len(l.tmpDirs)-1] + "upload-" + randomHex(16)
	defer s.cleanup(ctx, tmp)
	sent, err := s.upload(ctx, tmp, l.tmpDirs, r)
	if err != nil {
		return 0, false, err
	}
	return s.publish(ctx, tmp, key, l.parents, sent)
}

// folders are the folders Put needs for a key, each relative to the base
// folder with a trailing slash, parents first.
type folders struct {
	// parents are the parent folders of the key.
	parents []string
	// tmpDirs lead to the temporary folder of the Player, the last one: the
	// first two segments of the key + "tmp/" (fewer for a shorter key).
	tmpDirs []string
	// all is every folder: tmpDirs, then the other parents.
	all []string
}

func layout(key string) folders {
	var f folders
	segs := strings.Split(key, "/")
	for i := 1; i < len(segs); i++ {
		f.parents = append(f.parents, strings.Join(segs[:i], "/")+"/")
	}
	k := min(len(segs)-1, 2)
	tmpDir := strings.Join(segs[:k], "/")
	if tmpDir != "" {
		tmpDir += "/"
	}
	f.tmpDirs = append(append([]string{}, f.parents[:k]...), tmpDir+"tmp/")
	f.all = append(append([]string{}, f.tmpDirs...), f.parents[k:]...)
	return f
}

// upload sends r to the temporary file tmp and returns the number of bytes
// sent. tmpDirs are the folders to create again when the storage answers
// that the folder of tmp is missing (404 or 409); the content is then sent
// once more if it was not read yet, or if r can seek back to its start.
func (s *Store) upload(ctx context.Context, tmp string, tmpDirs []string, r io.Reader) (int64, error) {
	size := knownSize(r)
	seeker, start, seekable := startOffset(r)
	tr := newTracker(r)
	status, err := s.putTemp(ctx, tmp, tr, size)
	if err != nil {
		return 0, err
	}
	if status == http.StatusNotFound || status == http.StatusConflict {
		// The folder of tmp is gone although known: create it again, then
		// send once more if the content can be read again.
		again := tr.unread()
		if !again && seekable {
			_, serr := seeker.Seek(start, io.SeekStart)
			again = serr == nil
		}
		if !again {
			// Not a refusal of the storage: the content cannot be sent
			// a second time.
			return 0, fmt.Errorf("webdav put: storage answered %d and the content cannot be read again", status)
		}
		if err := s.ensureDirs(ctx, "put", tmpDirs, true); err != nil {
			return 0, err
		}
		tr = newTracker(r)
		if status, err = s.putTemp(ctx, tmp, tr, size); err != nil {
			return 0, err
		}
	}
	if status < 200 || status > 299 {
		return 0, statusError("put", status)
	}
	return tr.count(), nil
}

// putTemp sends one PUT of tr and returns the status of the answer. An
// error of the content comes first, wrapped.
func (s *Store) putTemp(ctx context.Context, tmp string, tr *tracker, size int64) (int, error) {
	resp, err := s.send(ctx, "put", http.MethodPut, tmp, tr, size, nil)
	if err == nil {
		drain(resp)
	}
	// The transport may read the body after Do returns: wait until it
	// closes it before looking at what was read.
	tr.wait(ctx)
	if rerr := tr.readErr(); rerr != nil {
		return 0, fmt.Errorf("webdav put: read the content: %w", rerr)
	}
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

// publish moves tmp under key, one move of a key at a time in this Store.
// existed reports a key that already held a blob, kept in place.
func (s *Store) publish(ctx context.Context, tmp, key string, parents []string, sent int64) (int64, bool, error) {
	unlock, err := s.lockKey(ctx, key)
	if err != nil {
		return 0, false, unavailable("move", err)
	}
	defer unlock()
	retried := false
	for {
		status, err := s.move(ctx, tmp, key)
		if err != nil {
			return 0, false, err
		}
		switch status {
		case http.StatusCreated, http.StatusNoContent:
			return sent, false, nil
		case http.StatusPreconditionFailed:
			// The key already holds a blob: keys are immutable, keep it.
			size, err := s.Stat(ctx, key)
			if errors.Is(err, blob.ErrNotFound) {
				return 0, false, errors.New("webdav move: storage answered 412 but the key is missing")
			}
			return size, err == nil, err
		case http.StatusLocked:
			// Someone else holds the key: done if a blob is there.
			size, err := s.Stat(ctx, key)
			if errors.Is(err, blob.ErrNotFound) {
				return 0, false, fmt.Errorf("webdav move: storage answered 423: %w", ErrUnavailable)
			}
			return size, err == nil, err
		case http.StatusConflict:
			// A parent folder is gone although known: create the parents
			// again, then move once more.
			if !retried {
				retried = true
				if err := s.ensureDirs(ctx, "move", parents, true); err != nil {
					return 0, false, err
				}
				continue
			}
		}
		return 0, false, statusError("move", status)
	}
}

func (s *Store) move(ctx context.Context, tmp, key string) (int, error) {
	resp, err := s.send(ctx, "move", "MOVE", tmp, nil, -1, map[string]string{
		"Destination": s.resource(key),
		"Overwrite":   "F",
	})
	if err != nil {
		return 0, err
	}
	drain(resp)
	return resp.StatusCode, nil
}

// cleanup deletes a temporary file, even when ctx is canceled; a missing
// file and any failure are ignored.
func (s *Store) cleanup(ctx context.Context, rel string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if resp, err := s.send(ctx, "delete", http.MethodDelete, rel, nil, -1, nil); err == nil {
		drain(resp)
	}
}

// lockKey takes the lock of key; the returned function releases it.
func (s *Store) lockKey(ctx context.Context, key string) (func(), error) {
	s.mu.Lock()
	kl := s.keys[key]
	if kl == nil {
		kl = &keyLock{ch: make(chan struct{}, 1)}
		s.keys[key] = kl
	}
	kl.refs++
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		kl.refs--
		if kl.refs == 0 {
			delete(s.keys, key)
		}
		s.mu.Unlock()
	}
	select {
	case kl.ch <- struct{}{}:
		return func() { <-kl.ch; release() }, nil
	case <-ctx.Done():
		release()
		return nil, ctx.Err()
	}
}

// ensureDirs creates the folders dirs, parents first. Without fresh, a
// folder this Store knows to exist is skipped.
func (s *Store) ensureDirs(ctx context.Context, op string, dirs []string, fresh bool) error {
	for _, d := range dirs {
		if !fresh && s.known(d) {
			continue
		}
		if err := s.makeDir(ctx, op, d, fresh); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) makeDir(ctx context.Context, op, dir string, fresh bool) error {
	op += ": mkcol"
	select {
	case s.mkcol <- struct{}{}:
	case <-ctx.Done():
		return unavailable(op, ctx.Err())
	}
	defer func() { <-s.mkcol }()
	if !fresh && s.known(dir) {
		return nil
	}
	resp, err := s.send(ctx, op, "MKCOL", dir, nil, -1, nil)
	if err != nil {
		return err
	}
	drain(resp)
	// 405: the folder is already there.
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed {
		s.mu.Lock()
		s.dirs[dir] = true
		s.mu.Unlock()
		return nil
	}
	return statusError(op, resp.StatusCode)
}

func (s *Store) known(dir string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dirs[dir]
}

// Get opens the content of key, or returns an error that wraps
// blob.ErrNotFound. The caller closes the body.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := blob.ValidateKey(key); err != nil {
		return nil, err
	}
	resp, err := s.send(ctx, "get", http.MethodGet, key, nil, -1, nil)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusNotFound:
		drain(resp)
		return nil, fmt.Errorf("webdav get: %w", blob.ErrNotFound)
	}
	drain(resp)
	return nil, statusError("get", resp.StatusCode)
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>` + "\n" +
	`<d:propfind xmlns:d="DAV:"><d:prop><d:getcontentlength/></d:prop></d:propfind>`

// Stat returns the size of key, or an error that wraps blob.ErrNotFound.
func (s *Store) Stat(ctx context.Context, key string) (int64, error) {
	if err := blob.ValidateKey(key); err != nil {
		return 0, err
	}
	resp, err := s.send(ctx, "stat", "PROPFIND", key, strings.NewReader(propfindBody), int64(len(propfindBody)), map[string]string{
		"Depth":        "0",
		"Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusMultiStatus:
	case http.StatusNotFound:
		drain(resp)
		return 0, fmt.Errorf("webdav stat: %w", blob.ErrNotFound)
	default:
		drain(resp)
		return 0, statusError("stat", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return 0, unavailable("stat", err)
	}
	if len(raw) > maxAnswerBytes {
		return 0, fmt.Errorf("webdav stat: answer larger than %d bytes", maxAnswerBytes)
	}
	return contentLength(raw)
}

type davMultistatus struct {
	Responses []davResponse `xml:"DAV: response"`
}

type davResponse struct {
	Href      string        `xml:"DAV: href"`
	Propstats []davPropstat `xml:"DAV: propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"DAV: prop"`
	Status string  `xml:"DAV: status"`
}

type davProp struct {
	Length *string `xml:"DAV: getcontentlength"`
}

// contentLength reads getcontentlength from a 207 answer of PROPFIND.
func contentLength(raw []byte) (int64, error) {
	var ms davMultistatus
	if err := xml.Unmarshal(raw, &ms); err != nil {
		return 0, errors.New("webdav stat: invalid answer")
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			if ps.Prop.Length == nil {
				continue
			}
			if f := strings.Fields(ps.Status); len(f) < 2 || f[1] != "200" {
				continue
			}
			n, err := strconv.ParseInt(strings.TrimSpace(*ps.Prop.Length), 10, 64)
			if err != nil || n < 0 {
				return 0, errors.New("webdav stat: invalid size in the answer")
			}
			return n, nil
		}
	}
	return 0, errors.New("webdav stat: no size in the answer")
}

// Delete removes key; a missing key is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := blob.ValidateKey(key); err != nil {
		return err
	}
	resp, err := s.send(ctx, "delete", http.MethodDelete, key, nil, -1, nil)
	if err != nil {
		return err
	}
	drain(resp)
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return statusError("delete", resp.StatusCode)
}

// CheckAccount returns blobtargets.ErrOtherAccount when syncsave/ holds
// folders of other accounts and none of the Player (story 8.6): a PROPFIND
// of its direct children. A missing syncsave/ is a new storage. It writes
// nothing.
func (s *Store) CheckAccount(ctx context.Context, playerID string) error {
	const op = "accounts"
	resp, err := s.send(ctx, op, "PROPFIND", blobtargets.AccountsRoot+"/", strings.NewReader(propfindBody), int64(len(propfindBody)), map[string]string{
		"Depth":        "1",
		"Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusMultiStatus:
	case http.StatusNotFound:
		drain(resp)
		return nil
	default:
		drain(resp)
		return statusError(op, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return unavailable(op, err)
	}
	var ms davMultistatus
	if len(raw) > maxAnswerBytes || xml.Unmarshal(raw, &ms) != nil {
		return fmt.Errorf("webdav %s: invalid answer: %w", op, ErrTestFailed)
	}
	check := blobtargets.AccountCheck{PlayerID: playerID}
	for _, r := range ms.Responses {
		u, err := url.Parse(strings.TrimSpace(r.Href))
		if err != nil {
			return fmt.Errorf("webdav %s: invalid answer: %w", op, ErrTestFailed)
		}
		check.See(blobtargets.AccountOf(blobtargets.AccountsRoot + "/" + path.Base(u.Path)))
	}
	return check.Err()
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Test checks the credential before the Daemon keeps it: it creates
// syncsave/, syncsave/<playerID>/ and its tmp/ folder, writes a small random
// file under a test key of the Player by the path of every archive (Upload:
// a PUT in tmp/, then a MOVE), reads it back, compares it and deletes it. A
// refused credential gives ErrUnauthorized, a storage out of reach
// ErrUnavailable, a refused request ErrRefused, a different content
// ErrTestFailed.
func (s *Store) Test(ctx context.Context, playerID string) error {
	if !uuidPattern.MatchString(playerID) {
		return errors.New("webdav test: the player id is not a lowercase uuid")
	}
	root := "syncsave/" + playerID + "/"
	if err := s.ensureDirs(ctx, "test", []string{"syncsave/", root, root + "tmp/"}, true); err != nil {
		return err
	}
	probe := root + "connection-test-" + randomHex(16)
	want := make([]byte, 32)
	_, _ = rand.Read(want)
	done := false
	defer func() {
		if !done {
			s.cleanup(ctx, probe)
		}
	}()
	n, existed, err := s.Upload(ctx, probe, bytes.NewReader(want))
	if err != nil {
		return err
	}
	if existed || n != int64(len(want)) {
		return fmt.Errorf("webdav test: the test file was not written whole: %w", ErrTestFailed)
	}
	rc, err := s.Get(ctx, probe)
	if errors.Is(err, blob.ErrNotFound) {
		return fmt.Errorf("webdav test: the file just written is missing: %w", ErrTestFailed)
	}
	if err != nil {
		return err
	}
	got, err := io.ReadAll(io.LimitReader(rc, int64(len(want))+1))
	rc.Close()
	if err != nil {
		return unavailable("test: get", err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("webdav test: %w", ErrTestFailed)
	}
	done = true
	return s.Delete(ctx, probe)
}

// send sends one request with the credential and returns the answer,
// whatever its status; the caller closes its body. A transport failure is
// ErrUnavailable. size > 0 sets the length of body.
func (s *Store) send(ctx context.Context, op, method, rel string, body io.Reader, size int64, header map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.resource(rel), body)
	if err != nil {
		// The error of NewRequest holds the URL: leave it out.
		if c, ok := body.(io.Closer); ok {
			c.Close()
		}
		return nil, fmt.Errorf("webdav %s: invalid request", op)
	}
	if size > 0 {
		req.ContentLength = size
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", userAgent)
	req.SetBasicAuth(s.username, s.password)
	resp, err := s.hc.Do(req)
	if err != nil {
		return nil, unavailable(op, err)
	}
	return resp, nil
}

// resource returns the URL of rel, a '/'-separated path relative to the
// base folder, each segment escaped.
func (s *Store) resource(rel string) string {
	segs := strings.Split(rel, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return s.base + strings.Join(segs, "/")
}

// statusError maps an unexpected status: 401 to ErrUnauthorized; a status
// that passes (408, 423, 425, 429) and 5xx other than 507 to
// ErrUnavailable, tried again without the player (E08-REQ-21); any other
// 4xx (403 for a read-only folder or a file policy, 413…) and 507 (quota
// full) to ErrRefused, which needs the player.
func statusError(op string, status int) error {
	switch {
	case status == http.StatusUnauthorized:
		return fmt.Errorf("webdav %s: storage answered %d: %w", op, status, ErrUnauthorized)
	case status == http.StatusRequestTimeout, status == http.StatusLocked, status == http.StatusTooEarly,
		status == http.StatusTooManyRequests:
		return fmt.Errorf("webdav %s: storage answered %d: %w", op, status, ErrUnavailable)
	case status == http.StatusInsufficientStorage, status >= 400 && status < 500:
		return fmt.Errorf("webdav %s: storage answered %d: %w", op, status, ErrRefused)
	case status >= 500:
		return fmt.Errorf("webdav %s: storage answered %d: %w", op, status, ErrUnavailable)
	default:
		return fmt.Errorf("webdav %s: storage answered %d", op, status)
	}
}

// unavailable wraps a transport failure in ErrUnavailable. A *url.Error
// repeats the URL of the request: only its cause is kept.
func unavailable(op string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("webdav %s: %w: %w", op, ErrUnavailable, err)
}

// drain reads a little of an answer, to keep its connection, and closes it.
func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
	resp.Body.Close()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// knownSize returns the number of bytes left in r when it can tell: a
// reader with Len, or a regular file (its size minus its offset); -1
// otherwise.
func knownSize(r io.Reader) int64 {
	switch v := r.(type) {
	case *os.File:
		fi, err := v.Stat()
		if err != nil || !fi.Mode().IsRegular() {
			return -1
		}
		off, err := v.Seek(0, io.SeekCurrent)
		if err != nil || off > fi.Size() {
			return -1
		}
		return fi.Size() - off
	case interface{ Len() int }:
		return int64(v.Len())
	}
	return -1
}

// startOffset returns r as a Seeker and its current offset, when it can
// seek.
func startOffset(r io.Reader) (io.Seeker, int64, bool) {
	sk, ok := r.(io.Seeker)
	if !ok {
		return nil, 0, false
	}
	off, err := sk.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, 0, false
	}
	return sk, off, true
}

// errBodyClosed is returned by a read of a body the transport has closed.
var errBodyClosed = errors.New("webdav: body already closed")

// tracker is the body of a PUT: it counts the bytes read, keeps the first
// error of its reader and tells when the transport has closed it. It never
// closes its reader, which belongs to the caller of Put.
type tracker struct {
	r    io.Reader
	done chan struct{}
	once sync.Once

	mu     sync.Mutex
	n      int64
	err    error
	closed bool
}

func newTracker(r io.Reader) *tracker {
	return &tracker{r: r, done: make(chan struct{})}
}

func (t *tracker) Read(p []byte) (int, error) {
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return 0, errBodyClosed
	}
	n, err := t.r.Read(p)
	t.mu.Lock()
	t.n += int64(n)
	if err != nil && err != io.EOF && t.err == nil {
		t.err = err
	}
	t.mu.Unlock()
	return n, err
}

func (t *tracker) Close() error {
	t.once.Do(func() {
		t.mu.Lock()
		t.closed = true
		t.mu.Unlock()
		close(t.done)
	})
	return nil
}

// wait returns once the transport has closed the body, or ctx is done.
func (t *tracker) wait(ctx context.Context) {
	select {
	case <-t.done:
	case <-ctx.Done():
	}
}

func (t *tracker) readErr() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

func (t *tracker) count() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n
}

// unread reports whether nothing was taken from the reader.
func (t *tracker) unread() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n == 0 && t.err == nil
}
