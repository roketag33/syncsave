package covers

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/core/gameicon"
)

const (
	// UserAgent is the same on every device: it tells neither the version, nor
	// the system, nor whom to write to.
	UserAgent = "SyncSave"

	requestTimeout = 20 * time.Second
	maxRedirects   = 3
	// maxAnswer bounds what is read of an answer; minSide, below which a picture
	// is not a cover but a mark of the site.
	maxAnswer = 4 << 20
	minSide   = 64

	// defaultWait follows a 429 that gives no delay, and maxWait bounds the one
	// it gives.
	defaultWait = time.Hour
	maxWait     = 7 * 24 * time.Hour
)

// ErrNone: the source has no cover at this address, or what it gives is none.
var ErrNone = errors.New("covers: no cover")

var errRedirect = errors.New("covers: a redirection out of the source")

// WaitError: the source asks to leave it alone for a while.
type WaitError struct{ For time.Duration }

func (*WaitError) Error() string { return "covers: the source asks to wait" }

// statusError: the source answered, and not with a cover.
type statusError int

func (e statusError) Error() string { return "covers: answer " + strconv.Itoa(int(e)) }

// Client asks the sources.
type Client struct{ http http.Client }

// NewClient returns a client of its own, which shares nothing with the one of
// the Service: no cookie, no token. t is for tests; nil means the network.
func NewClient(t http.RoundTripper) *Client {
	if t == nil {
		own := http.DefaultTransport.(*http.Transport).Clone()
		own.DialContext = (&net.Dialer{Timeout: 10 * time.Second}).DialContext
		own.TLSHandshakeTimeout, own.ResponseHeaderTimeout = 10*time.Second, 15*time.Second
		own.DisableCompression = true // a picture is compressed already
		own.MaxResponseHeaderBytes = 64 << 10
		t = own
	}
	return &Client{http.Client{Transport: t, Timeout: requestTimeout, CheckRedirect: checkRedirect}}
}

// known reports whether an address is one of a source, and nothing else.
func known(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && slices.ContainsFunc(sources, func(s Source) bool { return u.Host == s.host })
}

// checkRedirect follows a redirection inside the source only: another source is
// not asked by this one, which the catalogue may have cut off.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects || !known(req.URL) || req.URL.Host != via[0].URL.Host {
		return errRedirect
	}
	req.Header.Del("Referer")
	return nil
}

// Get asks for a cover and gives it as a PNG, drawn again from its pixels.
func (c *Client) Get(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || !known(u) {
		return nil, errors.New("covers: not an address of a source")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "image/png, image/jpeg")
	res, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return nil, ErrNone
		}
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
	case res.StatusCode == http.StatusTooManyRequests, res.StatusCode == http.StatusServiceUnavailable:
		return nil, &WaitError{retryAfter(res.Header)}
	case res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusGone:
		return nil, ErrNone
	default:
		// 403 included: the source does not want this client now.
		return nil, statusError(res.StatusCode)
	}
	if res.ContentLength > maxAnswer {
		return nil, ErrNone
	}
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	start, ok := map[string]string{"image/png": "\x89PNG\r\n\x1a\n", "image/jpeg": "\xFF\xD8\xFF"}[kind]
	if !ok {
		return nil, ErrNone
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAnswer || !bytes.HasPrefix(data, []byte(start)) {
		return nil, ErrNone
	}
	// The dimensions are checked before anything is decoded.
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || c.Width < minSide || c.Height < minSide {
		return nil, ErrNone
	}
	img, err := gameicon.Cover(nil, data)
	if err != nil {
		return nil, ErrNone
	}
	return gameicon.Encode(img, gameicon.MaxCoverSide)
}

// retryAfter reads the delay a source asks for: seconds, or a date, which its
// own clock judges when it gives it.
func retryAfter(h http.Header) time.Duration {
	wait := defaultWait
	v := strings.TrimSpace(h.Get("Retry-After"))
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
		wait = time.Duration(min(n, int64(maxWait/time.Second))) * time.Second
	} else if at, err := http.ParseTime(v); err == nil {
		now, err := http.ParseTime(h.Get("Date"))
		if err != nil {
			return defaultWait
		}
		wait = at.Sub(now)
	}
	return min(max(wait, time.Minute), maxWait)
}
