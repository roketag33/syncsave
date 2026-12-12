package telemetry

import (
	"io"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/getsentry/sentry-go"
)

// GlitchTip projects of the Service (AD-21, OQ-28).
const (
	ProjectServer  = "syncsave-server"
	ProjectClients = "syncsave-clients"
)

// ReporterOptions configures a Reporter.
type ReporterOptions struct {
	// DSN of the GlitchTip project. Empty: the reporter sends nothing and
	// makes no request (E02-REQ-65).
	DSN string
	// Project names the project in the logs of the reporter.
	Project string
	// Release names the build of the Service in the events.
	Release string
	// Logger receives the failures of the reporter: an invalid DSN, a send
	// that failed. It must not report to this reporter. Nil discards them.
	Logger *slog.Logger
	// Transport replaces the asynchronous transport of the SDK, for tests
	// (sentry.NewHTTPSyncTransport). Nil: asynchronous, never blocking.
	Transport sentry.Transport
	// RoundTripper sends the requests of the SDK; nil means
	// http.DefaultTransport. Failed sends are logged in every case.
	RoundTripper http.RoundTripper
}

// Reporter sends errors to one GlitchTip project with the Sentry SDK
// (AD-21). Its zero value and a nil *Reporter send nothing.
type Reporter struct {
	client  *sentry.Client
	project string
}

// NewReporter returns the reporter of one GlitchTip project. Without a DSN
// it is a nil reporter: no client is built and no request ever leaves the
// Service. An invalid DSN is logged, the reporter is disabled, and the
// Service starts all the same.
func NewReporter(opts ReporterOptions) *Reporter {
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	log = log.With("component", "glitchtip", "project", opts.Project)
	if opts.DSN == "" {
		return nil
	}
	base := opts.RoundTripper
	if base == nil {
		base = http.DefaultTransport
	}
	release := opts.Release
	if release == "" {
		release = "syncsave-server@unknown"
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:              opts.DSN,
		Release:          release,
		ServerName:       "syncsave-server",
		AttachStacktrace: false,
		SendDefaultPII:   false,
		Transport:        opts.Transport,
		HTTPTransport:    loggingTransport{base: base, log: log},
		MaxBreadcrumbs:   -1,
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			// Nothing about a person: no user, no request, no host name.
			event.User = sentry.User{}
			event.Request = nil
			event.ServerName = "syncsave-server"
			return event
		},
	})
	if err != nil {
		// The DSN holds a key: never quote it.
		log.Error("GlitchTip reporting disabled: invalid DSN")
		return nil
	}
	log.Info("GlitchTip reporting enabled")
	return &Reporter{client: client, project: opts.Project}
}

// Enabled reports whether r sends anything.
func (r *Reporter) Enabled() bool { return r != nil && r.client != nil }

// Capture sends err with the tags attrs, without waiting: the SDK queues
// the event and a failed send is only logged. A nil reporter does nothing.
func (r *Reporter) Capture(err error, attrs map[string]string) {
	if !r.Enabled() || err == nil {
		return
	}
	scope := sentry.NewScope()
	for _, k := range sortedKeys(attrs) {
		scope.SetTag(k, attrs[k])
	}
	r.client.CaptureException(err, nil, scope)
}

// CaptureMessage sends a message event with the tags attrs, grouped by
// fingerprint when one is given, without waiting.
func (r *Reporter) CaptureMessage(message string, attrs map[string]string, fingerprint ...string) {
	if !r.Enabled() {
		return
	}
	event := r.client.EventFromMessage(message, sentry.LevelError)
	event.Tags = map[string]string{}
	for k, v := range attrs {
		event.Tags[k] = v
	}
	if len(fingerprint) > 0 {
		event.Fingerprint = fingerprint
	}
	r.client.CaptureEvent(event, nil, sentry.NewScope())
}

// Flush waits at most timeout for the queued events.
func (r *Reporter) Flush(timeout time.Duration) {
	if !r.Enabled() {
		return
	}
	r.client.Flush(timeout)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// loggingTransport logs the sends to GlitchTip that fail, by status code or
// by error, without the URL (it holds the key of the DSN).
type loggingTransport struct {
	base http.RoundTripper
	log  *slog.Logger
}

func (t loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		t.log.Warn("GlitchTip send failed", "error", err.Error())
		return nil, err
	}
	if resp.StatusCode >= 300 {
		t.log.Warn("GlitchTip send refused", "status", resp.StatusCode)
	}
	return resp, nil
}
