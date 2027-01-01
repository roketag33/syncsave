package localapi_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// libraryExec records what the library operations receive.
type libraryExec struct {
	daemon.Executor
	got []any
	err error
}

var aLibrary = daemon.LibraryResult{
	Profile: "main", Profiles: []daemon.LibraryProfile{{ID: "main"}, {ID: "abcd2345", Name: "Zoé", Rank: 1}},
	Games: []daemon.LibraryGame{{System: "nds", TitleID: "x", Adapter: "melonds", Playthroughs: []daemon.LibraryPlaythrough{{
		ID: "main", Active: true, Here: true, Started: true,
		LastSavedAt: ptr(time.Date(2026, 12, 31, 21, 14, 0, 0, time.UTC)), LastDeviceName: "PC", LastOnThisDevice: true,
	}}}},
}

func (e *libraryExec) answer(v any) (daemon.LibraryResult, error) {
	e.got = append(e.got, v)
	return aLibrary, e.err
}

func (e *libraryExec) Library(context.Context) (daemon.LibraryResult, error) { return e.answer(nil) }
func (e *libraryExec) PutProfile(_ context.Context, p protocol.Profile) (daemon.LibraryResult, error) {
	return e.answer(p)
}
func (e *libraryExec) UseProfile(_ context.Context, id string) (daemon.LibraryResult, error) {
	return e.answer(id)
}
func (e *libraryExec) PutPlaythrough(_ context.Context, r daemon.PlaythroughRequest) (daemon.LibraryResult, error) {
	return e.answer(r)
}
func (e *libraryExec) Resolve(_ context.Context, ref string) (daemon.ResolveResult, error) {
	e.got = append(e.got, "one "+ref)
	return daemon.ResolveResult{Chosen: ref}, e.err
}
func (e *libraryExec) ResolveKeepBoth(_ context.Context, ref string) (daemon.ResolveResult, error) {
	e.got = append(e.got, "both "+ref)
	return daemon.ResolveResult{Chosen: ref}, e.err
}

// AD-25: each operation of the library goes through the local API as it is,
// and its refusals come back with their code.
func TestLibraryThroughTheLocalAPI(t *testing.T) {
	exec := &libraryExec{}
	c, _ := dialFake(t, exec)
	ctx := context.Background()
	profile := protocol.Profile{ID: "abcd2345", Name: "Zoé", Archived: true}
	playthrough := daemon.PlaythroughRequest{Adapter: "melonds", TitleID: "x", Name: "Deux", Copy: true, Use: true}
	calls := []struct {
		name string
		call func() (daemon.LibraryResult, error)
		want any
	}{
		{"library", func() (daemon.LibraryResult, error) { return c.Library(ctx) }, nil},
		{"put profile", func() (daemon.LibraryResult, error) { return c.PutProfile(ctx, profile) }, profile},
		{"use profile", func() (daemon.LibraryResult, error) { return c.UseProfile(ctx, "abcd2345") }, "abcd2345"},
		{"playthrough", func() (daemon.LibraryResult, error) { return c.PutPlaythrough(ctx, playthrough) }, playthrough},
	}
	for _, tc := range calls {
		exec.got, exec.err = nil, nil
		res, err := tc.call()
		if err != nil || !reflect.DeepEqual(res, aLibrary) || !reflect.DeepEqual(exec.got, []any{tc.want}) {
			t.Errorf("%s: %+v, %v, received %+v", tc.name, res, err, exec.got)
		}
		for _, code := range []string{protocol.CodeUnknownProfile, protocol.CodeTooManyPlaythroughs, daemon.CodeNotPlayed, daemon.CodeServiceUnreachable} {
			exec.err = &daemon.OpError{Code: code, Message: "no"}
			var oe *daemon.OpError
			if _, err := tc.call(); !errors.As(err, &oe) || oe.Code != code {
				t.Errorf("%s: %v, want %s", tc.name, err, code)
			}
		}
	}
	exec.got, exec.err = nil, nil
	if _, err := c.Resolve(ctx, "0123456789"); err != nil {
		t.Error(err)
	}
	if _, err := c.ResolveKeepBoth(ctx, "0123456789"); err != nil {
		t.Error(err)
	}
	if !reflect.DeepEqual(exec.got, []any{"one 0123456789", "both 0123456789"}) {
		t.Errorf("choices %+v", exec.got)
	}
	if _, err := c.UseProfile(ctx, ""); err == nil {
		t.Error("an empty profile was accepted")
	}
	if _, err := c.PutPlaythrough(ctx, daemon.PlaythroughRequest{Name: "x"}); err == nil {
		t.Error("a playthrough of no game was accepted")
	}
}
