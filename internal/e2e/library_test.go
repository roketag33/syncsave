package e2e

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"testing"

	client "github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/protocol"
)

// AD-25: the fake Service of the Daemon tests keeps the library by the rules
// of the real one: the same writes, drawn from a fixed seed over few ids,
// give the same libraries, revisions and refusals.
func TestFakeLibraryFollowsTheService(t *testing.T) {
	ctx := context.Background()
	real := startService(t)
	token, _ := real.enroll(t, "", "PC")
	rc, err := client.New(real.url, token, nil)
	if err != nil {
		t.Fatal(err)
	}
	fc, err := client.New(servicetest.New(t).URL, servicetest.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(25, 1))
	const letters = "abcdefghijklmnopqrstuvwxyz"
	// One id in twenty is of the other kind.
	id := func(prefix, other string, n int) string {
		switch rng.IntN(20) {
		case 0, 1, 2:
			return protocol.MainID
		case 3:
			prefix = other
		}
		return prefix + string(letters[rng.IntN(n)])
	}
	profileID := func() string { return id("ppppppp", "rrrrrrr", 12) }
	runID := func() string { return id("rrrrrrr", "ppppppp", 26) }
	key := func() protocol.SaveKey {
		return protocol.SaveKey{System: "nds", TitleID: []string{"SYNTH-1", "SYNTH-2"}[rng.IntN(8)/7], FormatFamily: "nds-raw-sram", Slot: "battery"}
	}
	name := func() string { return []string{"One", "Two"}[rng.IntN(2)] }
	seen := map[string]int{}
	for i := range 1500 {
		var call func(*client.Client) (protocol.Library, error)
		switch op := rng.IntN(20); {
		case op < 4:
			p := protocol.Profile{ID: profileID(), Name: name(), Archived: rng.IntN(5) == 0}
			call = func(c *client.Client) (protocol.Library, error) { return c.PutProfile(ctx, p) }
		case op < 15:
			// Mostly the main Profile, so that the bound of a Game is reached.
			profile := protocol.MainID
			if rng.IntN(5) == 0 {
				profile = profileID()
			}
			p := protocol.Playthrough{ID: runID(), ProfileID: profile, Key: key(), Name: name(), Archived: rng.IntN(4) == 0}
			if i > 1200 {
				p.Archived = rng.IntN(20) != 0 // until none is left
			}
			call = func(c *client.Client) (protocol.Library, error) { return c.PutPlaythrough(ctx, p) }
		default:
			a := protocol.ActivePlaythrough{ProfileID: protocol.MainID, Key: key(), PlaythroughID: runID()}
			if rng.IntN(5) == 0 {
				a.ProfileID = profileID()
			}
			call = func(c *client.Client) (protocol.Library, error) { return c.PutActive(ctx, a) }
		}
		want, wantErr := call(rc)
		got, gotErr := call(fc)
		if code(wantErr) != code(gotErr) || !reflect.DeepEqual(got, want) {
			t.Fatalf("write %d: fake %+v, %v; Service %+v, %v", i, got, gotErr, want, wantErr)
		}
		seen[code(wantErr)]++
	}
	for _, c := range []string{"", protocol.CodeTooManyProfiles, protocol.CodeTooManyPlaythroughs, protocol.CodeLibraryIDTaken,
		protocol.CodeUnknownProfile, protocol.CodeUnknownPlaythrough, protocol.CodeMainProfile} {
		if seen[c] == 0 {
			t.Errorf("no write answered %q: %v", c, seen)
		}
	}
}

// code is the problem code of err, "" without an error.
func code(err error) string {
	var pe *client.ProblemError
	if errors.As(err, &pe) {
		return pe.Problem.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}
