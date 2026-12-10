package servicetest

import (
	"io"
	"net/http"
	"slices"

	"github.com/roketag33/syncsave/internal/protocol"
)

// TelemetryEvent is an event POST /v1/telemetry received while the relay
// was on (story 4.5): its body as sent, and whether the request carried an
// Authorization header (an event is anonymous: it never should), and its
// SyncSave-Client header.
type TelemetryEvent struct {
	Body          []byte
	Authorization bool
	Client        string
}

// telemetryState is the relay of the anonymous reports of the fake
// Service, guarded by mu. Off, the route answers 404 not_found, as the
// Service before story 2.4.
type telemetryState struct {
	on     bool
	events []TelemetryEvent
}

// AcceptTelemetry turns the relay of the anonymous reports on: POST
// /v1/telemetry answers 202 and keeps the events. RefuseTelemetry turns it
// off again.
func (s *Service) AcceptTelemetry() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tele.on = true
}

// RefuseTelemetry turns the relay off: POST /v1/telemetry answers 404.
func (s *Service) RefuseTelemetry() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tele.on = false
}

// TelemetryEvents returns the events the relay kept.
func (s *Service) TelemetryEvents() []TelemetryEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tele.events)
}

func (s *Service) telemetry(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.mu.Lock()
	on := s.tele.on
	if on {
		s.tele.events = append(s.tele.events, TelemetryEvent{
			Body: body, Authorization: r.Header.Get("Authorization") != "", Client: r.Header.Get(protocol.HeaderClient),
		})
	}
	s.mu.Unlock()
	if !on {
		problem(w, http.StatusNotFound, protocol.CodeNotFound)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
