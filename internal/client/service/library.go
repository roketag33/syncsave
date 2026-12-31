package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/roketag33/syncsave/internal/protocol"
)

// Library reads the library of the Player (GET /v1/library, AD-25). revision
// is the one of the library the Daemon holds, 0 for none: the answer is nil,
// without an error, while the Service still has that one (204). A library
// nobody wrote to has revision 0. A list missing from the answer reads as
// empty.
func (c *Client) Library(ctx context.Context, revision int64) (*protocol.Library, error) {
	if revision < 0 {
		return nil, fmt.Errorf("invalid library revision %d", revision)
	}
	ctx, cancel := c.metadata(ctx)
	defer cancel()
	const path = "/v1/library"
	resp, err := c.send(ctx, http.MethodGet, path+"?revision="+strconv.FormatInt(revision, 10), nil, -1, "", "application/json, "+protocol.MediaTypeProblem)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("GET %s: read answer: %w", path, err)
	}
	if len(raw) > maxResponseBytes {
		return nil, fmt.Errorf("GET %s: answer larger than %d bytes", path, maxResponseBytes)
	}
	if resp.StatusCode >= 300 {
		return nil, problemOf(resp, raw)
	}
	var out protocol.Library
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("GET %s: invalid answer: %w", path, err)
	}
	if out.Revision < 0 {
		return nil, errors.New("GET " + path + ": invalid revision in the answer")
	}
	fillLibrary(&out)
	return &out, nil
}

// PutProfile creates, names or archives a Profile (PUT
// /v1/library/profiles) and returns the whole library. The caller drew the
// id: the same write can be sent again after a lost answer.
func (c *Client) PutProfile(ctx context.Context, p protocol.Profile) (protocol.Library, error) {
	return c.putLibrary(ctx, "/v1/library/profiles", p)
}

// PutPlaythrough creates, names or archives a Playthrough (PUT
// /v1/library/playthroughs) and returns the whole library. The same write
// can be sent again after a lost answer.
func (c *Client) PutPlaythrough(ctx context.Context, p protocol.Playthrough) (protocol.Library, error) {
	return c.putLibrary(ctx, "/v1/library/playthroughs", p)
}

// PutActive chooses the Playthrough of a Game that every Device on the
// Profile opens (PUT /v1/library/active) and returns the whole library.
func (c *Client) PutActive(ctx context.Context, a protocol.ActivePlaythrough) (protocol.Library, error) {
	return c.putLibrary(ctx, "/v1/library/active", a)
}

func (c *Client) putLibrary(ctx context.Context, path string, in any) (protocol.Library, error) {
	var out protocol.Library
	if err := c.postJSON(ctx, http.MethodPut, path, in, &out); err != nil {
		return protocol.Library{}, err
	}
	fillLibrary(&out)
	return out, nil
}

// fillLibrary makes a missing list an empty one.
func fillLibrary(l *protocol.Library) {
	if l.Profiles == nil {
		l.Profiles = []protocol.Profile{}
	}
	if l.Playthroughs == nil {
		l.Playthroughs = []protocol.Playthrough{}
	}
	if l.Active == nil {
		l.Active = []protocol.ActivePlaythrough{}
	}
}
