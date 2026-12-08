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
// 30 s for a write that makes no progress.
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
	return &http.Client{Transport: t}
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

// ProblemError is an error answer of the Service.
type ProblemError struct {
	Status  int
	Problem protocol.Problem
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

	base   string
	token  string
	http   *http.Client
	header string
}

// New returns a client. hc nil means NewHTTPClient().
func New(serverURL, token string, hc *http.Client) (*Client, error) {
	base, err := ValidateServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	if !ValidToken(token) {
		return nil, errors.New("the device token does not have the form ssd_<43 characters>")
	}
	if hc == nil {
		hc = defaultHTTPClient
	}
	return &Client{base: base, token: token, http: hc, header: buildinfo.Client(runtime.GOOS, runtime.GOARCH)}, nil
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

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, size int64, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set(protocol.HeaderClient, c.header)
	req.Header.Set("Accept", "application/json, "+protocol.MediaTypeProblem)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, stripURL(err))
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
		pe := &ProblemError{Status: resp.StatusCode}
		if json.Unmarshal(raw, &pe.Problem) != nil || pe.Problem.Code == "" {
			pe.Problem = protocol.Problem{Status: resp.StatusCode, Code: "http_" + strconv.Itoa(resp.StatusCode), Title: http.StatusText(resp.StatusCode)}
		}
		return pe
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: invalid answer: %w", method, path, err)
	}
	return nil
}

// stripURL keeps the cause of a transport error without repeating the URL.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
