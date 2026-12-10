package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/protocol"
)

// E06-REQ-26: OnServiceTime receives the time of each answer whose Date
// header reads, error answers included; an answer without a readable Date
// gives none.
func TestOnServiceTime(t *testing.T) {
	date := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var withDate atomic.Bool
	withDate.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if withDate.Load() {
			w.Header().Set("Date", date.Format(http.TimeFormat))
		} else {
			w.Header()["Date"] = []string{"not a date"}
		}
		if r.URL.Path == "/v1/device" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"device_id":"d","player_id":"p","name":"n"}`)
			return
		}
		w.Header().Set("Content-Type", protocol.MediaTypeProblem)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"code":"not_found"}`)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, testToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []time.Time
	c.OnServiceTime = func(t time.Time) { got = append(got, t) }
	if _, err := c.Device(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Saves(context.Background()); err == nil {
		t.Fatal("an error answer read as a success")
	}
	if len(got) != 2 || !got[0].Equal(date) || !got[1].Equal(date) {
		t.Fatalf("service times %v, want %v twice", got, date)
	}
	withDate.Store(false)
	_, _ = c.Device(context.Background())
	if len(got) != 2 {
		t.Errorf("an unreadable Date gave a time: %v", got)
	}
}

// Followup review of story 6.1: over TLS, a Date past the end of the
// certificate the connection was checked with never reaches OnServiceTime,
// so that it cannot push the bounded time past every certificate; a Date
// within the validity of the certificate does.
func TestOnServiceTimeRefusesADatePastTheCertificate(t *testing.T) {
	var date atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", date.Load().(time.Time).Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"device_id":"d","player_id":"p","name":"n"}`)
	}))
	t.Cleanup(srv.Close)
	notAfter := srv.Certificate().NotAfter.UTC()
	c, err := New(srv.URL, testToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	var got []time.Time
	c.OnServiceTime = func(t time.Time) { got = append(got, t) }

	beyond := notAfter.Add(24 * time.Hour).Truncate(time.Second)
	date.Store(beyond)
	if _, err := c.Device(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("a Date past the certificate (%v) gave %v", notAfter, got)
	}
	within := notAfter.Add(-24 * time.Hour).Truncate(time.Second)
	date.Store(within)
	if _, err := c.Device(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Equal(within) {
		t.Errorf("service times %v, want %v", got, within)
	}
}
