package telemetry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/getsentry/sentry-go"
)

// fakeGlitchTip is a GlitchTip that keeps every request it receives.
type fakeGlitchTip struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []fakeRequest
}

type fakeRequest struct {
	path string
	body string
}

func newFakeGlitchTip(t *testing.T) *fakeGlitchTip {
	t.Helper()
	f := &fakeGlitchTip{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, fakeRequest{path: r.URL.Path, body: string(body)})
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// dsn is the DSN of project 1 on the fake.
func (f *fakeGlitchTip) dsn() string {
	u, _ := url.Parse(f.srv.URL)
	return "http://publickey@" + u.Host + "/1"
}

// events returns the bodies of the envelopes that carry an event.
func (f *fakeGlitchTip) events() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.requests {
		if strings.HasSuffix(r.path, "/api/1/envelope/") && strings.Contains(r.body, `"type":"event"`) {
			out = append(out, r.body)
		}
	}
	return out
}

func (f *fakeGlitchTip) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

// syncReporter reports to f with the synchronous transport of the SDK, so
// that an event has arrived when Capture returns.
func syncReporter(f *fakeGlitchTip, project string) *Reporter {
	return NewReporter(ReporterOptions{DSN: f.dsn(), Project: project, Release: "test", Transport: sentry.NewHTTPSyncTransport()})
}

// countingTransport counts the requests that would leave the Service.
type countingTransport struct {
	mu sync.Mutex
	n  int
}

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Header: http.Header{}}, nil
}

func (c *countingTransport) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
