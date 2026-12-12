package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/roketag33/syncsave/contracts"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/web"
)

// RelayPath is the route of the relay of the anonymous events (AD-21).
const RelayPath = "/v1/telemetry"

const (
	// MaxEventBytes caps the body of one event (16 KiB).
	MaxEventBytes = 16 << 10
	// DefaultEventsPerHour caps the events of one client address in a
	// sliding hour; the next one blocks the address for an hour.
	DefaultEventsPerHour = 60
	// CodeTooManyReports answers an address over the limit (429).
	CodeTooManyReports = "too_many_reports"
)

// Events of the schema (contracts/telemetry/events.schema.json).
const (
	EventFirstSync   = "first_sync"
	EventClientError = "client_error"
)

// RelayStore keeps the anonymous aggregates: no device, no address, no
// message.
type RelayStore interface {
	RecordFirstSync(ctx context.Context, client, outcome string, durationMS *int64) error
	RecordClientError(ctx context.Context, client, code string) error
}

// RelayOptions configures the relay.
type RelayOptions struct {
	// Store keeps the aggregates (required).
	Store RelayStore
	// Clients reports the errors of the clients to the GlitchTip project
	// syncsave-clients; nil sends nothing (E02-REQ-64).
	Clients *Reporter
	// Metrics counts the accepted events; nil counts nothing.
	Metrics *Metrics
	// Logger receives the failures of the store; nil discards them.
	Logger *slog.Logger
	// TrustedProxies are the proxies whose X-Forwarded-For is believed for
	// the limit per address (SYNCSAVE_TRUSTED_PROXIES).
	TrustedProxies []netip.Prefix
	// EventsPerHour caps the events per client address and hour; 0 means
	// DefaultEventsPerHour.
	EventsPerHour int
	// Now is the clock of the limit; nil means time.Now.
	Now func() time.Time
}

type relay struct {
	opts   RelayOptions
	schema *jsonschema.Schema
	limit  *web.AttemptLimiter
	log    *slog.Logger
}

// event holds the fields of both events of schema 1.
type event struct {
	Event      string `json:"event"`
	Client     string `json:"client"`
	Outcome    string `json:"outcome"`
	DurationMS *int64 `json:"duration_ms"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

// NewRelay returns the handler of POST /v1/telemetry. It takes no token:
// an event is anonymous (INV-19). An event outside the schema is a 400
// invalid_request problem; an accepted event answers 202 without a body.
// first_sync goes into its aggregate; client_error counts its code and
// passes its message, rid of personal paths, to the syncsave-clients
// project when one is configured, and never to a log.
func NewRelay(opts RelayOptions) (http.Handler, error) {
	if opts.Store == nil {
		return nil, errors.New("telemetry: a store is required")
	}
	schema, err := compileEvents()
	if err != nil {
		return nil, err
	}
	per := opts.EventsPerHour
	if per <= 0 {
		per = DefaultEventsPerHour
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	r := &relay{
		opts:   opts,
		schema: schema,
		limit:  web.NewAttemptLimiter(per, opts.Now),
		log:    log.With("component", "telemetry"),
	}
	return web.WithRequestID(http.HandlerFunc(r.serve)), nil
}

// compileEvents compiles the embedded schema of the events.
func compileEvents() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(contracts.EventsSchema()))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(contracts.EventsSchemaName, doc); err != nil {
		return nil, err
	}
	return c.Compile(contracts.EventsSchemaName)
}

func (rl *relay) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeProblem(w, http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed, "allowed: POST")
		return
	}
	key := web.ClientKey(web.ClientIP(r, rl.opts.TrustedProxies))
	ok, retry := rl.limit.Admit(key)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Round(time.Second)/time.Second))))
		writeProblem(w, http.StatusTooManyRequests, CodeTooManyReports, "")
		return
	}
	// Every event counts in the limit, accepted or not.
	defer rl.limit.Done(key, true)

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxEventBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeProblem(w, http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge, "")
			return
		}
		writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "")
		return
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "not JSON")
		return
	}
	if err := rl.schema.Validate(inst); err != nil {
		writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "not an event of contracts/telemetry/events.schema.json")
		return
	}
	var ev event
	if err := json.Unmarshal(body, &ev); err != nil {
		writeProblem(w, http.StatusBadRequest, protocol.CodeInvalidRequest, "")
		return
	}

	switch ev.Event {
	case EventFirstSync:
		err = rl.opts.Store.RecordFirstSync(r.Context(), ev.Client, ev.Outcome, ev.DurationMS)
	case EventClientError:
		err = rl.opts.Store.RecordClientError(r.Context(), ev.Client, ev.Code)
		if err == nil {
			rl.opts.Clients.CaptureMessage(ScrubPaths(ev.Message),
				map[string]string{"client": ev.Client, "code": ev.Code},
				EventClientError, ev.Client, ev.Code)
		}
	}
	if err != nil {
		rl.log.LogAttrs(r.Context(), slog.LevelError, "telemetry event not kept",
			slog.String("request_id", web.RequestID(r.Context())),
			slog.String("code", ev.Event),
			slog.String("error", err.Error()),
		)
		writeProblem(w, http.StatusInternalServerError, protocol.CodeInternalError, "")
		return
	}
	rl.opts.Metrics.IncEvent(ev.Event)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	p := protocol.Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: code, Detail: detail}
	h := w.Header()
	h.Set("Content-Type", protocol.MediaTypeProblem)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}
