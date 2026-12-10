package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// INV-19, follow-up review of story 4.5: an anonymous event carries no
// device token, even sent from an authenticated client, and a
// SyncSave-Client header without the version nor the system of the device;
// the body is the event as given. A refusal of the relay is a ProblemError.
func TestSendTelemetryIsAnonymous(t *testing.T) {
	var got struct {
		auth, client, body string
		calls              int
	}
	status := http.StatusAccepted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != TelemetryPath {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		got.auth, got.client, got.body = r.Header.Get("Authorization"), r.Header.Get(protocol.HeaderClient), string(b)
		got.calls++
		if status != http.StatusAccepted {
			w.Header().Set("Content-Type", protocol.MediaTypeProblem)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"type":"about:blank","title":"Not Found","status":404,"code":"not_found"}`)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	authed, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	anon, err := NewAnonymous(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	event := map[string]any{"schema": 1, "event": "first_sync", "outcome": "interrupted", "client": "daemon"}
	for name, c := range map[string]*Client{"authenticated": authed, "anonymous": anon} {
		if err := c.SendTelemetry(context.Background(), event); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.auth != "" {
			t.Errorf("%s: Authorization %q on an anonymous event", name, got.auth)
		}
		if got.client != TelemetryClientHeader {
			t.Errorf("%s: SyncSave-Client %q, want %q (no version nor system)", name, got.client, TelemetryClientHeader)
		}
		if want := `{"client":"daemon","event":"first_sync","outcome":"interrupted","schema":1}`; got.body != want {
			t.Errorf("%s: body %s, want %s", name, got.body, want)
		}
	}
	// The authenticated client keeps its token for its other calls.
	if authed.token != testToken || authed.header == TelemetryClientHeader {
		t.Error("SendTelemetry changed the client it was called on")
	}

	status = http.StatusNotFound
	err = anon.SendTelemetry(context.Background(), event)
	var pe *ProblemError
	if !errors.As(err, &pe) || pe.Status != http.StatusNotFound {
		t.Errorf("relay absent: %v, want a 404 ProblemError", err)
	}
	if got.calls != 3 {
		t.Errorf("%d requests, want 3", got.calls)
	}
}
