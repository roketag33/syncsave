// Package service is the Daemon's client of the Service /v1 API.
//
// The device token goes only in the Authorization header; it is never
// logged nor put in an error message.
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/buildinfo"
	"github.com/roketag33/syncsave/internal/protocol"
)

// maxResponseBytes caps a JSON answer of the Service.
const maxResponseBytes = 8 << 20

// Time limits towards the Service (E02-REQ-30): offline, with packets
// lost, or towards a Service that takes the connection and never answers,
// a call gives up instead of holding the Daemon, which then works as when
// the Service is down.
const (
	// DefaultCallTimeout bounds a whole metadata call (device, Saves,
	// commit), answer read included.
	DefaultCallTimeout = 30 * time.Second
	dialTimeout        = 5 * time.Second
	tlsTimeout         = 10 * time.Second
	// responseHeaderTimeout bounds the wait for the answer once a request,
	// body included, is sent: the only limit of a blob upload as a whole,
	// whose length depends on the size of the Version.
	responseHeaderTimeout = 30 * time.Second
	// writeStallTimeout bounds one write on the connection: an upload to a
	// Service that stopped reading fails instead of waiting forever.
	writeStallTimeout = 30 * time.Second
)

// NewHTTPClient returns the HTTP client the Daemon uses when none is given:
// 5 s to connect, 10 s for the TLS handshake, 30 s for the answer headers,
// 30 s for a write that makes no progress; no redirect is followed.
func NewHTTPClient() *http.Client {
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
	return &http.Client{Transport: t, CheckRedirect: noRedirect}
}

// noRedirect stops a client at the first redirect, whose answer comes back
// as it is: a 307 or 308 would send the body again to the new address, and
// a body holds a wait token, a pairing code or a Version; the Service of
// the API never redirects.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// withoutRedirects returns the client the API calls go through: hc, or a
// copy of it that follows no redirect, whatever hc says; nil means the
// shared default client.
func withoutRedirects(hc *http.Client) *http.Client {
	if hc == nil {
		return defaultHTTPClient
	}
	c := *hc
	c.CheckRedirect = noRedirect
	return &c
}

// stallConn gives every write writeStallTimeout to complete.
type stallConn struct{ net.Conn }

func (c stallConn) Write(b []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(time.Now().Add(writeStallTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

var tokenPattern = regexp.MustCompile(`^ssd_[A-Za-z0-9_-]{43}$`)

// ValidToken reports whether token has the form of a device token.
func ValidToken(token string) bool { return tokenPattern.MatchString(token) }

// ValidateServerURL checks the address of a Service and returns it without
// trailing slash. HTTPS is required, except towards a loopback address
// where plain HTTP is accepted (local development stack).
// Assumption, to be confirmed by the user: plain HTTP only towards a loopback address.
func ValidateServerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", errors.New("not an http(s) URL with a host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("the URL must not hold credentials, a query or a fragment")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return "", errors.New("plain http is accepted only towards a loopback address; use https")
		}
	default:
		return "", errors.New("the scheme must be https (or http towards a loopback address)")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ProblemError is an error answer of the Service. RetryAfter is the wait
// its Retry-After header gives in whole seconds (a 429), 0 when the header
// is absent or is not a number of seconds; a date is not read, so that no
// device clock is involved.
type ProblemError struct {
	Status     int
	Problem    protocol.Problem
	RetryAfter time.Duration
}

func (e *ProblemError) Error() string {
	if e.Problem.Detail != "" {
		return fmt.Sprintf("service answered %d %s: %s", e.Status, e.Problem.Code, e.Problem.Detail)
	}
	return fmt.Sprintf("service answered %d %s", e.Status, e.Problem.Code)
}

// IsCode reports whether err is a problem answer with the given code.
func IsCode(err error, code string) bool {
	var pe *ProblemError
	return errors.As(err, &pe) && pe.Problem.Code == code
}

// Client calls the /v1 API of one Service with one device token.
type Client struct {
	// CallTimeout bounds each metadata call (Device, Saves, Commit); 0
	// means DefaultCallTimeout. Blob uploads have no such bound: the time
	// limits of the HTTP client apply to them.
	CallTimeout time.Duration
	// OnServiceTime, when set, receives the time of each answer whose Date
	// header reads (story 6.1): a floor of the bounded time of the TLS check
	// and of the licence, never a time to decide on a save (INV-16).
	OnServiceTime func(time.Time)

	base   string
	token  string
	http   *http.Client
	header string
}

// BaseURL is the address of the Service, without a final slash.
func (c *Client) BaseURL() string { return c.base }

// New returns a client. hc nil means NewHTTPClient(); whatever hc, the
// client follows no redirect: a 3xx answer is a *ProblemError.
func New(serverURL, token string, hc *http.Client) (*Client, error) {
	base, err := ValidateServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	if !ValidToken(token) {
		return nil, errors.New("the device token does not have the form ssd_<43 characters>")
	}
	return &Client{base: base, token: token, http: withoutRedirects(hc), header: buildinfo.Client(runtime.GOOS, runtime.GOARCH)}, nil
}

// defaultHTTPClient is shared by the clients, so that they share their
// idle connections.
var defaultHTTPClient = NewHTTPClient()

// metadata returns the context of a metadata call: ctx bounded by
// CallTimeout.
func (c *Client) metadata(ctx context.Context) (context.Context, context.CancelFunc) {
	d := c.CallTimeout
	if d <= 0 {
		d = DefaultCallTimeout
	}
	return context.WithTimeout(ctx, d)
}

// Device returns the Device of the token.
func (c *Client) Device(ctx context.Context) (protocol.DeviceInfo, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.DeviceInfo
	err := c.do(ctx, http.MethodGet, "/v1/device", nil, -1, "", &out)
	return out, err
}

// PutBlob uploads the archive of a Version; size is its length in bytes.
func (c *Client) PutBlob(ctx context.Context, versionID string, body io.Reader, size int64) (protocol.BlobInfo, error) {
	var out protocol.BlobInfo
	if !protocol.ValidVersionID(versionID) {
		return out, fmt.Errorf("invalid version id %q", versionID)
	}
	err := c.do(ctx, http.MethodPut, "/v1/blobs/"+versionID, body, size, "application/octet-stream", &out)
	return out, err
}

// Commit asks the Service to move the Head of a Save. A stale base gives a
// *ProblemError with code head_changed.
func (c *Client) Commit(ctx context.Context, req protocol.CommitRequest) (protocol.CommitResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.CommitResponse
	raw, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	err = c.do(ctx, http.MethodPost, "/v1/commits", bytes.NewReader(raw), int64(len(raw)), "application/json", &out)
	return out, err
}

// Saves lists the Saves of the Player.
func (c *Client) Saves(ctx context.Context) (protocol.SavesResponse, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	var out protocol.SavesResponse
	err := c.do(ctx, http.MethodGet, "/v1/saves", nil, -1, "", &out)
	return out, err
}

// Changes returns the Saves that changed after cursor (AD-17); an empty
// cursor asks for every Save.
func (c *Client) Changes(ctx context.Context, cursor string) (protocol.ChangesResponse, error) {
	var out protocol.ChangesResponse
	if cursor == "" {
		cursor = "0"
	}
	if !digits(cursor) {
		return out, fmt.Errorf("invalid changes cursor %q", cursor)
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	err := c.do(ctx, http.MethodGet, "/v1/changes?since="+cursor, nil, -1, "", &out)
	if err == nil && !digits(out.Cursor) {
		return protocol.ChangesResponse{}, fmt.Errorf("GET /v1/changes: invalid cursor in the answer")
	}
	return out, err
}

func digits(s string) bool {
	if s == "" || len(s) > 19 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ErrBlobTooLarge is returned by a read of GetBlob past its limit.
var ErrBlobTooLarge = errors.New("archive larger than its limit")

// GetBlob downloads the archive of a Version. The caller reads the body,
// verifies it (version.VerifyArchive) and closes it; reading past limit
// bytes fails with ErrBlobTooLarge. ctx bounds the whole download, body
// included. An error answer is a *ProblemError, as for the other calls.
func (c *Client) GetBlob(ctx context.Context, versionID string, limit int64) (io.ReadCloser, error) {
	if !protocol.ValidVersionID(versionID) {
		return nil, fmt.Errorf("invalid version id %q", versionID)
	}
	path := "/v1/blobs/" + versionID
	resp, err := c.send(ctx, http.MethodGet, path, nil, -1, "", "application/octet-stream, "+protocol.MediaTypeProblem)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		if err != nil {
			return nil, fmt.Errorf("GET %s: read answer: %w", path, err)
		}
		return nil, problemOf(resp, raw)
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %w", path, ErrBlobTooLarge)
	}
	return &limitedBody{rc: resp.Body, left: limit}, nil
}

// limitedBody fails a read that goes past its limit.
type limitedBody struct {
	rc   io.ReadCloser
	left int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		// One more byte would pass the limit: check that the body ends.
		var one [1]byte
		n, err := b.rc.Read(one[:])
		if n > 0 {
			return 0, ErrBlobTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

// Resolve closes an open Conflict with the Version the player chose
// (INV-5). A Head that moved since req.BaseVersionID gives a *ProblemError
// with code head_changed.
func (c *Client) Resolve(ctx context.Context, conflictID string, req protocol.ResolveRequest) (protocol.ResolveResponse, error) {
	var out protocol.ResolveResponse
	if conflictID == "" {
		return out, errors.New("empty conflict id")
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	err = c.do(ctx, http.MethodPost, "/v1/conflicts/"+url.PathEscape(conflictID)+"/resolution", bytes.NewReader(raw), int64(len(raw)), "application/json", &out)
	return out, err
}

// History lists the Versions the Service keeps for a Save.
func (c *Client) History(ctx context.Context, saveID string) (protocol.HistoryResponse, error) {
	var out protocol.HistoryResponse
	if saveID == "" {
		return out, errors.New("empty save id")
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	err := c.do(ctx, http.MethodGet, "/v1/saves/"+url.PathEscape(saveID)+"/versions", nil, -1, "", &out)
	return out, err
}

// Catalog downloads the signed catalogue of Adapters (E03-REQ-07).
// ifNoneMatch is the entity tag of the catalogue the Daemon uses, such as
// `"2"`; notModified is true when the Service has nothing newer (304). The
// envelope is returned as received: the caller verifies its signature
// before it reads anything of it. An error answer is a *ProblemError (404
// catalog_not_found when nothing was published).
func (c *Client) Catalog(ctx context.Context, ifNoneMatch string) (env []byte, notModified bool, err error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	const path = "/v1/catalog"
	var extra http.Header
	if ifNoneMatch != "" {
		extra = http.Header{"If-None-Match": {ifNoneMatch}}
	}
	resp, err := c.sendWith(ctx, http.MethodGet, path, nil, -1, "", "application/json, "+protocol.MediaTypeProblem, extra)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, true, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, false, fmt.Errorf("GET %s: read answer: %w", path, err)
	}
	if resp.StatusCode >= 300 {
		return nil, false, problemOf(resp, raw)
	}
	if len(raw) > maxResponseBytes {
		return nil, false, fmt.Errorf("GET %s: answer larger than %d bytes", path, maxResponseBytes)
	}
	return raw, false, nil
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, size int64, contentType string, out any) error {
	resp, err := c.send(ctx, method, path, body, size, contentType, "application/json, "+protocol.MediaTypeProblem)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("%s %s: read answer: %w", method, path, err)
	}
	if len(raw) > maxResponseBytes {
		return fmt.Errorf("%s %s: answer larger than %d bytes", method, path, maxResponseBytes)
	}
	if resp.StatusCode >= 300 {
		return problemOf(resp, raw)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: invalid answer: %w", method, path, err)
	}
	return nil
}

// send sends one request with the token and the client header; the caller
// closes the body of the answer.
func (c *Client) send(ctx context.Context, method, path string, body io.Reader, size int64, contentType, accept string) (*http.Response, error) {
	return c.sendWith(ctx, method, path, body, size, contentType, accept, nil)
}

// sendWith is send with extra request headers.
func (c *Client) sendWith(ctx context.Context, method, path string, body io.Reader, size int64, contentType, accept string, extra http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	for name, values := range extra {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	// An anonymous client (NewAnonymous) sends no Authorization header.
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set(protocol.HeaderClient, c.header)
	req.Header.Set("Accept", accept)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, trimQuery(path), stripURL(err))
	}
	if c.OnServiceTime != nil {
		// E06-REQ-26: the time the Service gives in its Date header; one
		// that does not read is ignored, and so is one past the end of the
		// certificate the connection was checked with (followup review of
		// story 6.1).
		if t, err := http.ParseTime(resp.Header.Get("Date")); err == nil && plausibleServiceTime(resp, t) {
			c.OnServiceTime(t)
		}
	}
	return resp, nil
}

// plausibleServiceTime tells whether t, the Date of resp, can raise the
// floor of the bounded time. Over TLS, a Date past the NotAfter of the leaf
// certificate is refused: the bounded time only ever moves forward and is
// kept in the state, so a Service whose clock jumps, or whoever holds a key
// the bounded time still accepts, would otherwise push it past every
// certificate and leave the Device unable to reach the Service, or its
// licence expired, for good. Below that end, the time comes from the peer
// the certificate check authenticated. Plain HTTP is only accepted towards
// a loopback address (ValidateServerURL): its Date is taken as it is.
func plausibleServiceTime(resp *http.Response, t time.Time) bool {
	if resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 {
		return resp.TLS == nil
	}
	return !t.After(resp.TLS.PeerCertificates[0].NotAfter)
}

// problemOf reads an error answer whose body is raw: a problem with its
// code, or, for a body that is not one (a proxy, a redirect), the code
// http_<status>; and the wait of its Retry-After header.
func problemOf(resp *http.Response, raw []byte) *ProblemError {
	status := resp.StatusCode
	pe := &ProblemError{Status: status, RetryAfter: retryAfter(resp.Header.Get("Retry-After"))}
	if json.Unmarshal(raw, &pe.Problem) != nil || pe.Problem.Code == "" {
		pe.Problem = protocol.Problem{Status: status, Code: "http_" + strconv.Itoa(status), Title: http.StatusText(status)}
	}
	return pe
}

// maxRetryAfter caps the wait read from Retry-After: longer is not a wait
// the Service gives (its blocks last an hour).
const maxRetryAfter = 7 * 24 * time.Hour

// retryAfter reads a Retry-After header given in whole seconds; 0 when it
// is absent, is an HTTP date, or is not a positive number.
func retryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" || !digits(v) {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	if n > int64(maxRetryAfter/time.Second) {
		return maxRetryAfter
	}
	return time.Duration(n) * time.Second
}

func trimQuery(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		return path[:i]
	}
	return path
}

// stripURL keeps the cause of a transport error without repeating the URL.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
