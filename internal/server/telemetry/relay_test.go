package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// fakeAggregates is the RelayStore of the tests.
type fakeAggregates struct {
	mu         sync.Mutex
	firstSyncs []string
	errors     []string
	fail       bool
}

func (f *fakeAggregates) RecordFirstSync(_ context.Context, client, outcome string, durationMS *int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("database down")
	}
	d := "none"
	if durationMS != nil {
		d = "set"
	}
	f.firstSyncs = append(f.firstSyncs, client+" "+outcome+" "+d)
	return nil
}

func (f *fakeAggregates) RecordClientError(_ context.Context, client, code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("database down")
	}
	f.errors = append(f.errors, client+" "+code)
	return nil
}

func newTestRelay(t *testing.T, opts RelayOptions) http.Handler {
	t.Helper()
	h, err := NewRelay(opts)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func post(h http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, RelayPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p protocol.Problem
	if rec.Header().Get("Content-Type") != protocol.MediaTypeProblem || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
		t.Fatalf("not a problem: %q %s", rec.Header().Get("Content-Type"), rec.Body.String())
	}
	return p.Code
}

func eventJSON(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// E04-REQ-76, E02-REQ-63, INV-19: an event of the contract is accepted
// without any token and kept in the aggregate only.
func TestRelayKeepsFirstSync(t *testing.T) {
	store := &fakeAggregates{}
	m := NewMetrics()
	h := newTestRelay(t, RelayOptions{Store: store, Metrics: m})
	rec := post(h, `{"schema":1,"event":"first_sync","outcome":"measured","duration_ms":123456,"client":"desktop"}`)
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("measured: %d %s", rec.Code, rec.Body.String())
	}
	rec = post(h, `{"schema":1,"event":"first_sync","outcome":"interrupted","client":"console"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("interrupted: %d %s", rec.Code, rec.Body.String())
	}
	if got := strings.Join(store.firstSyncs, ","); got != "desktop measured set,console interrupted none" {
		t.Errorf("aggregates %q", got)
	}
	var out strings.Builder
	m.Write(&out)
	if !strings.Contains(out.String(), `syncsave_telemetry_events_total{event="first_sync"} 2`) {
		t.Errorf("events not counted:\n%s", out.String())
	}
}

// E02-REQ-64: an event outside the schema is a 400 invalid_request problem
// and nothing is kept.
func TestRelayRefusesEventsOutsideTheSchema(t *testing.T) {
	store := &fakeAggregates{}
	h := newTestRelay(t, RelayOptions{Store: store, EventsPerHour: 1000})
	for _, body := range []string{
		``,
		`not json`,
		`{}`,
		`{"schema":2,"event":"first_sync","outcome":"interrupted","client":"desktop"}`,
		`{"schema":1,"event":"first_sync","outcome":"measured","client":"desktop"}`,
		`{"schema":1,"event":"first_sync","outcome":"interrupted","client":"desktop","device_id":"x"}`,
		`{"schema":1,"event":"first_sync","outcome":"interrupted","client":"phone"}`,
		`{"schema":1,"event":"client_error","client":"desktop","code":"Bad Code","message":"x"}`,
		`{"schema":1,"event":"client_error","client":"desktop","code":"x"}`,
		`{"schema":1,"event":"client_error","client":"desktop","code":"x","message":"` + strings.Repeat("a", 2001) + `"}`,
		`{"schema":1,"event":"unknown","client":"desktop"}`,
	} {
		rec := post(h, body)
		if rec.Code != http.StatusBadRequest || problemCode(t, rec) != protocol.CodeInvalidRequest {
			t.Errorf("%.80q: %d %s, want 400 invalid_request", body, rec.Code, rec.Body.String())
		}
	}
	if len(store.firstSyncs)+len(store.errors) != 0 {
		t.Errorf("kept %v %v", store.firstSyncs, store.errors)
	}
}

// E02-REQ-64, INV-19: the message of a client error loses every personal
// path before the syncsave-clients project receives it, and only its code
// reaches the aggregate.
func TestRelayScrubsClientErrors(t *testing.T) {
	f := newFakeGlitchTip(t)
	store := &fakeAggregates{}
	h := newTestRelay(t, RelayOptions{Store: store, Clients: syncReporter(f, ProjectClients)})
	for _, message := range []string{
		`open C:\Users\alex\AppData\Roaming\eden\nand\user\save: access denied`,
		`read /home/alex/.local/share/eden/nand: permission denied`,
	} {
		body := eventJSON(t, map[string]any{"schema": 1, "event": "client_error", "client": "daemon", "code": "storage.write_failed", "message": message})
		req := httptest.NewRequest(http.MethodPost, RelayPath, strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%q: %d %s", message, rec.Code, rec.Body.String())
		}
	}
	events := f.events()
	if len(events) != 2 {
		t.Fatalf("%d events at syncsave-clients, want 2", len(events))
	}
	for i, want := range []string{"access denied", "permission denied"} {
		if !strings.Contains(events[i], want) || !strings.Contains(events[i], `"code":"storage.write_failed"`) {
			t.Errorf("event %d lacks %q or its code:\n%s", i, want, events[i])
		}
		for _, never := range []string{"alex", "AppData", ".local"} {
			if strings.Contains(events[i], never) {
				t.Errorf("event %d holds %q:\n%s", i, never, events[i])
			}
		}
	}
	if got := strings.Join(store.errors, ","); got != "daemon storage.write_failed,daemon storage.write_failed" {
		t.Errorf("aggregates %q", got)
	}
}

// E02-REQ-64, E02-REQ-65: without the DSN of the clients, a client error
// is still accepted and counted, and nothing leaves the Service.
func TestRelayWithoutClientsDSN(t *testing.T) {
	counting := &countingTransport{}
	store := &fakeAggregates{}
	h := newTestRelay(t, RelayOptions{Store: store, Clients: NewReporter(ReporterOptions{Project: ProjectClients, RoundTripper: counting})})
	rec := post(h, `{"schema":1,"event":"client_error","client":"console","code":"x","message":"C:\\Users\\alex"}`)
	if rec.Code != http.StatusAccepted || len(store.errors) != 1 || counting.count() != 0 {
		t.Errorf("%d, aggregates %v, %d requests", rec.Code, store.errors, counting.count())
	}
}

func TestRelayMethodSizeAndLimit(t *testing.T) {
	store := &fakeAggregates{}
	h := newTestRelay(t, RelayOptions{Store: store, EventsPerHour: 2})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, RelayPath, nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost || problemCode(t, rec) != protocol.CodeMethodNotAllowed {
		t.Errorf("GET: %d %q", rec.Code, rec.Header().Get("Allow"))
	}

	rec = post(h, `{"schema":1,"message":"`+strings.Repeat("a", MaxEventBytes)+`"}`)
	if rec.Code != http.StatusRequestEntityTooLarge || problemCode(t, rec) != protocol.CodeRequestTooLarge {
		t.Errorf("oversized: %d %s", rec.Code, rec.Body.String())
	}

	// The oversized event counted: one more passes, then the address waits.
	ok := `{"schema":1,"event":"first_sync","outcome":"interrupted","client":"daemon"}`
	if rec := post(h, ok); rec.Code != http.StatusAccepted {
		t.Errorf("second event: %d", rec.Code)
	}
	rec = post(h, ok)
	if rec.Code != http.StatusTooManyRequests || problemCode(t, rec) != CodeTooManyReports || rec.Header().Get("Retry-After") == "" {
		t.Errorf("over the limit: %d %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
}

// A store that fails is a 500 internal_error; the event is not counted.
func TestRelayStoreFailure(t *testing.T) {
	h := newTestRelay(t, RelayOptions{Store: &fakeAggregates{fail: true}})
	rec := post(h, `{"schema":1,"event":"first_sync","outcome":"interrupted","client":"daemon"}`)
	if rec.Code != http.StatusInternalServerError || problemCode(t, rec) != protocol.CodeInternalError {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestNewRelayNeedsAStore(t *testing.T) {
	if _, err := NewRelay(RelayOptions{}); err == nil {
		t.Error("NewRelay without a store succeeded")
	}
}
