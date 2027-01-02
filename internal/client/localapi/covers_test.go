package localapi_test

import (
	"context"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
)

// coversExec answers the operations of the covers.
type coversExec struct {
	daemon.Executor
	res   daemon.CoversResult
	asked []daemon.CoversRequest
	ref   daemon.CoverRef
}

func (e *coversExec) Covers(context.Context) (daemon.CoversResult, error) { return e.res, nil }

func (e *coversExec) SetCovers(_ context.Context, req daemon.CoversRequest) (daemon.CoversResult, error) {
	e.asked = append(e.asked, req)
	return e.res, nil
}

func (e *coversExec) RemoveCover(_ context.Context, req daemon.CoverRef) (daemon.LibraryResult, error) {
	e.ref = req
	if req.TitleID != "abc" {
		return daemon.LibraryResult{}, &daemon.OpError{Code: daemon.CodeUnknownImage, Message: "no such cover"}
	}
	return daemon.LibraryResult{Profile: "main"}, nil
}

func TestLocalAPICovers(t *testing.T) {
	exec := &coversExec{res: daemon.CoversResult{Available: true, Sources: []daemon.CoverSource{{Name: "GameTDB", URL: "https://www.gametdb.com/"}}}}
	c, _ := dialFake(t, exec)
	ctx, yes := context.Background(), true
	if res, err := c.Covers(ctx); err != nil || !res.Available || len(res.Sources) != 1 || res.Sources[0] != exec.res.Sources[0] {
		t.Errorf("%+v, %v", res, err)
	}
	if _, err := c.SetCovers(ctx, daemon.CoversRequest{Shown: &yes, Language: "fr"}); err != nil {
		t.Fatal(err)
	}
	if got := exec.asked[0]; got.Allowed != nil || got.Shown == nil || !*got.Shown || got.Language != "fr" {
		t.Errorf("%+v", got)
	}
	for _, bad := range []daemon.CoversRequest{{}, {Allowed: &yes, Language: "french"}, {Language: "F1"}} {
		if _, err := c.SetCovers(ctx, bad); codeOf(err) != daemon.CodeInvalidRequest {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if len(exec.asked) != 1 {
		t.Errorf("a malformed choice went further: %+v", exec.asked)
	}
	if res, err := c.RemoveCover(ctx, daemon.CoverRef{Adapter: "melonds", TitleID: "abc"}); err != nil || res.Profile != "main" || exec.ref.Adapter != "melonds" {
		t.Errorf("%+v, %v", res, err)
	}
	if _, err := c.RemoveCover(ctx, daemon.CoverRef{Adapter: "melonds", TitleID: "other"}); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("without a cover: %v", err)
	}
	if _, err := c.RemoveCover(ctx, daemon.CoverRef{Adapter: "melonds"}); codeOf(err) != daemon.CodeInvalidRequest {
		t.Errorf("without a game: %v", err)
	}
}

// An executor without the covers says so.
func TestLocalAPICoversUnknown(t *testing.T) {
	c, _ := dialFake(t, &updateExec{})
	yes := true
	_, get := c.Covers(context.Background())
	_, set := c.SetCovers(context.Background(), daemon.CoversRequest{Allowed: &yes})
	_, remove := c.RemoveCover(context.Background(), daemon.CoverRef{Adapter: "melonds", TitleID: "abc"})
	for _, err := range []error{get, set, remove} {
		if codeOf(err) != localapi.CodeNotFound {
			t.Errorf("%v", err)
		}
	}
}
