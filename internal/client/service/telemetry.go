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

// SendTelemetry sends one anonymous event to the relay of the Service
// (POST /v1/telemetry), within the metadata time limit. Call it on a client
// of NewAnonymous: an event never carries the device token (INV-19). Any 2xx
// answer, with or without a body, accepts the event; an error answer is a
// *ProblemError, as for the other calls.
func (c *Client) SendTelemetry(ctx context.Context, event any) error {
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	resp, err := c.send(ctx, http.MethodPost, TelemetryPath, bytes.NewReader(raw), int64(len(raw)), "application/json", "application/json, "+protocol.MediaTypeProblem)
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
