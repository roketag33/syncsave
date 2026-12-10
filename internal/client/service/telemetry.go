package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/roketag33/syncsave/internal/protocol"
)

// TelemetryPath is the relay of the anonymous reports of the Service
// (AD-21); story 2.4 adds it to the Service.
const TelemetryPath = "/v1/telemetry"

// TelemetryClientHeader is the SyncSave-Client header of an anonymous
// event: the bare product name, without the version nor the system of the
// device, so that only what the event holds leaves the device (INV-19,
// follow-up review of story 4.5).
const TelemetryClientHeader = "syncsave"

// SendTelemetry sends one anonymous event to the relay of the Service
// (POST /v1/telemetry), within the metadata time limit. Whatever client it
// is called on, the request carries no device token and a SyncSave-Client
// header without version nor system (INV-19). Any 2xx answer, with or
// without a body, accepts the event; an error answer is a *ProblemError, as
// for the other calls.
func (c *Client) SendTelemetry(ctx context.Context, event any) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	anon := *c
	anon.token, anon.header = "", TelemetryClientHeader
	ctx, cancel := anon.metadata(ctx)
	defer cancel()
	resp, err := anon.send(ctx, http.MethodPost, TelemetryPath, bytes.NewReader(raw), int64(len(raw)), "application/json", "application/json, "+protocol.MediaTypeProblem)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("POST %s: read answer: %w", TelemetryPath, err)
	}
	if resp.StatusCode >= 300 {
		return problemOf(resp, body)
	}
	return nil
}
