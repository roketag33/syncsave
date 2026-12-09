package localapi_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// gamesExec answers the operations of story 3.3 and records what it got.
type gamesExec struct {
	daemon.Executor

	mu       sync.Mutex
	err      error
	confirms []daemon.GameRequest
	ignores  []daemon.GameRef
	restores []daemon.GameRef
	list     daemon.GamesResult
	game     daemon.GameResult
}

func (g *gamesExec) Games(context.Context) (daemon.GamesResult, error) {
	return g.list, g.err
}

func (g *gamesExec) ConfirmGame(_ context.Context, req daemon.GameRequest) (daemon.GameResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.confirms = append(g.confirms, req)
	return g.game, g.err
}

func (g *gamesExec) IgnoreGame(_ context.Context, ref daemon.GameRef) (daemon.GameResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ignores = append(g.ignores, ref)
	return g.game, g.err
}

func (g *gamesExec) UnignoreGame(_ context.Context, ref daemon.GameRef) (daemon.GamesResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.restores = append(g.restores, ref)
	return g.list, g.err
}

func (g *gamesExec) calls() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.confirms) + len(g.ignores) + len(g.restores)
}

// The four routes of story 3.3 carry their requests and answers through the
// Client unchanged.
func TestLocalAPIGamesRoundTrip(t *testing.T) {
	key := protocol.SaveKey{System: "switch", TitleID: synthtest.TitleB, FormatFamily: "switch-save-fs", Slot: "account"}
	game := daemon.GameResult{
		System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Level: "internal_id",
		Status: daemon.GameToConfirm, Key: &key, Adapters: []string{"eden", "lichii"},
		Message: &daemon.Message{Key: daemon.MessageUnknownTitle, Args: map[string]string{"titleid": synthtest.TitleB}},
	}
	g := &gamesExec{list: daemon.GamesResult{Games: []daemon.GameResult{game}}, game: game}
	client, _ := dialFake(t, g)
	ctx := context.Background()

	list, err := client.Games(ctx)
	if err != nil || !reflect.DeepEqual(list, g.list) {
		t.Fatalf("Games = %+v, %v; want %+v", list, err, g.list)
	}
	req := daemon.GameRequest{System: "switch", Ref: synthtest.TitleB, GameID: synthtest.TitleB, Name: "Synthetic Kart"}
	got, err := client.ConfirmGame(ctx, req)
	if err != nil || !reflect.DeepEqual(got, game) {
		t.Fatalf("ConfirmGame = %+v, %v", got, err)
	}
	if _, err := client.IgnoreGame(ctx, daemon.GameRef{Ref: synthtest.TitleB}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UnignoreGame(ctx, daemon.GameRef{System: "switch", Ref: synthtest.TitleB}); err != nil {
		t.Fatal(err)
	}
	if len(g.confirms) != 1 || g.confirms[0] != req {
		t.Errorf("confirmations = %+v, want [%+v]", g.confirms, req)
	}
	if len(g.ignores) != 1 || g.ignores[0] != (daemon.GameRef{Ref: synthtest.TitleB}) {
		t.Errorf("ignores = %+v", g.ignores)
	}
	if len(g.restores) != 1 || g.restores[0] != (daemon.GameRef{System: "switch", Ref: synthtest.TitleB}) {
		t.Errorf("unignores = %+v", g.restores)
	}
}

// A request without a ref, with an unknown field or the wrong method is
// refused before any operation runs.
func TestLocalAPIGamesRefuseBadRequests(t *testing.T) {
	g := &gamesExec{}
	_, srv := dialFake(t, g)
	cases := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodPost, "/v1/games", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodGet, "/v1/games/confirm", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/games/confirm", "", http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/confirm", `{}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/confirm", `{"ref":"  "}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/confirm", `{"ref":"` + synthtest.TitleB + `","title":"x"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodGet, "/v1/games/ignore", "", http.StatusMethodNotAllowed, localapi.CodeMethodNotAllowed},
		{http.MethodPost, "/v1/games/ignore", `{"system":"switch"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/ignore", `{"ref":"` + synthtest.TitleB + `","name":"x"}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/unignore", `{}`, http.StatusBadRequest, daemon.CodeInvalidRequest},
		{http.MethodPost, "/v1/games/unignore", `{"ref":"` + strings.Repeat("a", 70<<10) + `"}`, http.StatusRequestEntityTooLarge, localapi.CodeRequestTooLarge},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s %s %.40q: status %d, want %d", c.method, c.path, c.body, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code {
			t.Errorf("%s %s %.40q: code %q, want %q", c.method, c.path, c.body, p.Code, c.code)
		}
	}
	if n := g.calls(); n != 0 {
		t.Errorf("%d operations ran on refused requests", n)
	}
	// Without the token: 401.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/games", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if p := problemOf(t, resp); resp.StatusCode != http.StatusUnauthorized || p.Code != localapi.CodeInvalidLocalToken {
		t.Errorf("GET /v1/games without the token: status %d, code %q", resp.StatusCode, p.Code)
	}
}

// The codes of story 3.3 have their HTTP status, and the Client gives them
// back as the *daemon.OpError the operation returned.
func TestLocalAPIGameErrorCodes(t *testing.T) {
	cases := []struct {
		code   string
		status int
	}{
		{daemon.CodeGameNotFound, http.StatusNotFound},
		{daemon.CodeAmbiguousGame, http.StatusConflict},
		{daemon.CodeGameIdentityFixed, http.StatusConflict},
		{daemon.CodeGameNotToConfirm, http.StatusConflict},
		{daemon.CodeInvalidRequest, http.StatusBadRequest},
	}
	for _, c := range cases {
		const message = "a message for the player"
		g := &gamesExec{err: &daemon.OpError{Code: c.code, Message: message}}
		client, srv := dialFake(t, g)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/games/confirm", strings.NewReader(`{"ref":"`+synthtest.TitleB+`"}`))
		req.Header.Set("Authorization", "Bearer "+fakeToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d", c.code, resp.StatusCode, c.status)
		}
		if p := problemOf(t, resp); p.Code != c.code || p.Detail != message {
			t.Errorf("%s: problem %+v", c.code, p)
		}

		ctx := context.Background()
		errs := map[string]error{}
		_, errs["games"] = client.Games(ctx)
		_, errs["confirm"] = client.ConfirmGame(ctx, daemon.GameRequest{Ref: synthtest.TitleB})
		_, errs["ignore"] = client.IgnoreGame(ctx, daemon.GameRef{Ref: synthtest.TitleB})
		_, errs["unignore"] = client.UnignoreGame(ctx, daemon.GameRef{Ref: synthtest.TitleB})
		for name, err := range errs {
			var opErr *daemon.OpError
			if !errors.As(err, &opErr) || opErr.Code != c.code || opErr.Message != message {
				t.Errorf("%s: %s through the Client: %v", c.code, name, err)
			}
		}
	}
}
