package localapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
)

// shelfExec answers the operations of the shelf.
type shelfExec struct {
	daemon.Executor
	asked daemon.OpenGameRequest
	ids   []string
}

var imageA = strings.Repeat("a1", 32)

func (e *shelfExec) GameImage(_ context.Context, id string) (daemon.GameImage, error) {
	e.ids = append(e.ids, id)
	if id != imageA {
		return daemon.GameImage{}, &daemon.OpError{Code: daemon.CodeUnknownImage, Message: "no such picture"}
	}
	return daemon.GameImage{PNG: []byte("\x89PNG")}, nil
}

func (e *shelfExec) OpenGame(_ context.Context, req daemon.OpenGameRequest) (daemon.OpenGameResult, error) {
	e.asked = req
	return daemon.OpenGameResult{Outcome: daemon.OpenedGame, Emulator: "melonDS"}, nil
}

func codeOf(err error) string {
	var oe *daemon.OpError
	if errors.As(err, &oe) {
		return oe.Code
	}
	return ""
}

func TestLocalAPIShelf(t *testing.T) {
	exec := &shelfExec{}
	c, _ := dialFake(t, exec)
	ctx := context.Background()
	if img, err := c.GameImage(ctx, imageA); err != nil || string(img.PNG) != "\x89PNG" {
		t.Errorf("GameImage = %+v, %v", img, err)
	}
	if _, err := c.GameImage(ctx, strings.Repeat("0", 64)); codeOf(err) != daemon.CodeUnknownImage {
		t.Errorf("an unknown picture: %v", err)
	}
	asked := len(exec.ids)
	for _, id := range []string{"", "../state", strings.Repeat("A1", 32), imageA + "0", imageA + "\n"} {
		if _, err := c.GameImage(ctx, id); codeOf(err) != daemon.CodeInvalidRequest {
			t.Errorf("%q: %v", id, err)
		}
	}
	if len(exec.ids) != asked {
		t.Errorf("a malformed id went further: %q", exec.ids[asked:])
	}
	req := daemon.OpenGameRequest{Adapter: "melonds", TitleID: "abc", Playthrough: "main"}
	if out, err := c.OpenGame(ctx, req); err != nil || out.Outcome != daemon.OpenedGame || out.Emulator != "melonDS" || exec.asked != req {
		t.Errorf("OpenGame = %+v, %v, asked %+v", out, err, exec.asked)
	}
	if _, err := c.OpenGame(ctx, daemon.OpenGameRequest{Adapter: "melonds"}); codeOf(err) != daemon.CodeInvalidRequest {
		t.Errorf("without a game: %v", err)
	}
}

// An executor without the shelf says so.
func TestLocalAPIShelfUnknown(t *testing.T) {
	c, _ := dialFake(t, &updateExec{})
	_, image := c.GameImage(context.Background(), imageA)
	_, open := c.OpenGame(context.Background(), daemon.OpenGameRequest{Adapter: "melonds", TitleID: "abc"})
	if codeOf(image) != localapi.CodeNotFound || codeOf(open) != localapi.CodeNotFound {
		t.Errorf("%v, %v", image, open)
	}
}
