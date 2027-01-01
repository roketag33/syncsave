package localapi_test

import (
	"context"
	"errors"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
)

// playExec answers the operations of the mark over the game.
type playExec struct {
	daemon.Executor
	sent int
}

func (p *playExec) PlayState(context.Context) (daemon.PlayResult, error) {
	return daemon.PlayResult{Processes: []string{"melonds.exe"}, Notice: &daemon.PlayNotice{ID: "a-1", Kind: daemon.PlayNoticeSilence}}, nil
}

func (p *playExec) SendPlayed(context.Context) (daemon.PlaySentResult, error) {
	p.sent++
	return daemon.PlaySentResult{Outcome: daemon.PlayOffline}, nil
}

func TestLocalAPIPlay(t *testing.T) {
	exec := &playExec{}
	c, _ := dialFake(t, exec)
	ctx := context.Background()
	got, err := c.PlayState(ctx)
	if err != nil || len(got.Processes) != 1 || got.Notice == nil || got.Notice.Kind != daemon.PlayNoticeSilence || exec.sent != 0 {
		t.Errorf("PlayState = %+v, %v, sent %d times", got, err, exec.sent)
	}
	if out, err := c.SendPlayed(ctx); err != nil || out.Outcome != daemon.PlayOffline || exec.sent != 1 {
		t.Errorf("SendPlayed = %+v, %v, sent %d times", out, err, exec.sent)
	}
}

// An executor without the mark says so.
func TestLocalAPIPlayUnknown(t *testing.T) {
	c, _ := dialFake(t, &updateExec{})
	_, state := c.PlayState(context.Background())
	_, send := c.SendPlayed(context.Background())
	for name, err := range map[string]error{"PlayState": state, "SendPlayed": send} {
		var oe *daemon.OpError
		if !errors.As(err, &oe) || oe.Code != localapi.CodeNotFound {
			t.Errorf("%s = %v, want %s", name, err, localapi.CodeNotFound)
		}
	}
}
