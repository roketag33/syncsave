package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/protocol"
)

// ReleaseManifest downloads the signed manifest of the client binaries
// (GET /v1/releases/manifest, public, story 4.1). The envelope is returned
// as received, at most releasesign.MaxEnvelopeBytes: the caller verifies its
// signature before it reads anything of it. An error answer is a
// *ProblemError (404 release_not_found when nothing is published).
func (c *Client) ReleaseManifest(ctx context.Context) ([]byte, error) {
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	const path = "/v1/releases/manifest"
	resp, err := c.send(ctx, http.MethodGet, path, nil, -1, "", "application/json, "+protocol.MediaTypeProblem)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, releasesign.MaxEnvelopeBytes+1))
	if err != nil {
		return nil, fmt.Errorf("GET %s: read answer: %w", path, err)
	}
	if resp.StatusCode >= 300 {
		return nil, problemOf(resp, raw)
	}
	if len(raw) > releasesign.MaxEnvelopeBytes {
		return nil, fmt.Errorf("GET %s: answer larger than %d bytes", path, releasesign.MaxEnvelopeBytes)
	}
	return raw, nil
}

// ReleaseFile downloads a binary named by the manifest (GET
// /v1/releases/files/{name}, public). The caller reads the body, which
// fails with ErrBlobTooLarge past limit bytes, verifies its size and its
// SHA-256 against the manifest (releasesign.Verify) and closes it. ctx
// bounds the whole download, body included. An error answer is a
// *ProblemError.
func (c *Client) ReleaseFile(ctx context.Context, name string, limit int64) (io.ReadCloser, error) {
	if !releasesign.ValidFileName(name) {
		return nil, fmt.Errorf("invalid release file name %q", name)
	}
	path := "/v1/releases/files/" + url.PathEscape(name)
	resp, err := c.send(ctx, http.MethodGet, path, nil, -1, "", "application/octet-stream, "+protocol.MediaTypeProblem)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		if err != nil {
			return nil, fmt.Errorf("GET %s: read answer: %w", path, err)
		}
		return nil, problemOf(resp, raw)
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %w", path, ErrBlobTooLarge)
	}
	return &limitedBody{rc: resp.Body, left: limit}, nil
}
