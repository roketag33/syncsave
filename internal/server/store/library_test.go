package store_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/store"
)

var libKey = protocol.SaveKey{System: "nds", TitleID: "SYNTH-1", FormatFamily: "nds-raw-sram", Slot: "battery"}

// libID returns the n-th invented id of a prefix of two characters.
func libID(prefix string, n int) string {
	const digits = "abcdefghijklmnopqrstuvwxyz234567"
	return prefix + "aaaa" + string(digits[n/32%32]) + string(digits[n%32])
}

func playthrough(id, name string) protocol.Playthrough {
	return protocol.Playthrough{ID: id, ProfileID: protocol.MainID, Key: libKey, Name: name}
}

func activeID(l protocol.Library, profile string, key protocol.SaveKey) string {
	for _, a := range l.Active {
		if a.ProfileID == profile && a.Key == key {
			return a.PlaythroughID
		}
	}
	return protocol.MainID
}

// AD-25: the library starts empty at revision 0, keeps what the Devices
// write in the order of creation, grows only on a change, and is never seen
// by another Player.
func TestLibrary(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	player := enroll(t, st, "", "PC").PlayerID
	other := enroll(t, st, "", "Other").PlayerID

	empty, err := st.Library(ctx, player, nil)
	if err != nil || empty == nil || empty.Revision != 0 || empty.Profiles == nil || empty.Playthroughs == nil || empty.Active == nil {
		t.Fatalf("Library before any write = %+v, %v; want empty lists", empty, err)
	}
	zero, seven := int64(0), int64(7)
	if got, err := st.Library(ctx, player, &zero); err != nil || got != nil {
		t.Errorf("Library at the known revision = %+v, %v; want nil", got, err)
	}
	if got, err := st.Library(ctx, player, &seven); err != nil || got == nil {
		t.Errorf("Library past the revision of the Service = %+v, %v; want the library", got, err)
	}

	sam := protocol.Profile{ID: "zzzzzzzz", Name: "Sam"}
	lea := protocol.Profile{ID: "aaaaaaaa", Name: "Lea"}
	run := protocol.Playthrough{ID: "bbbbbbbb", ProfileID: sam.ID, Key: libKey, Name: "Second run"}
	choice := protocol.ActivePlaythrough{ProfileID: sam.ID, Key: libKey, PlaythroughID: run.ID}
	steps := []struct {
		name string
		put  func() (protocol.Library, error)
	}{
		{"first profile", func() (protocol.Library, error) { return st.PutProfile(ctx, player, sam) }},
		{"second profile", func() (protocol.Library, error) { return st.PutProfile(ctx, player, lea) }},
		{"playthrough", func() (protocol.Library, error) { return st.PutPlaythrough(ctx, player, run) }},
		{"choice", func() (protocol.Library, error) { return st.PutActive(ctx, player, choice) }},
	}
	var last protocol.Library
	for i, step := range steps {
		// Each write is sent twice, as after a lost answer.
		for range 2 {
			if last, err = step.put(); err != nil || last.Revision != int64(i+1) {
				t.Fatalf("%s: revision %d, %v; want %d", step.name, last.Revision, err, i+1)
			}
		}
	}
	want := protocol.Library{Revision: 4, Profiles: []protocol.Profile{sam, lea},
		Playthroughs: []protocol.Playthrough{run}, Active: []protocol.ActivePlaythrough{choice}}
	if !reflect.DeepEqual(last, want) {
		t.Errorf("library = %+v, want %+v", last, want)
	}
	if got, err := st.Library(ctx, player, &zero); err != nil || got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("Library = %+v, %v; want %+v", got, err, want)
	}

	// Main is listed once named, and main already active is not written.
	if got, err := st.PutActive(ctx, player, protocol.ActivePlaythrough{ProfileID: protocol.MainID, Key: libKey, PlaythroughID: protocol.MainID}); err != nil || got.Revision != 4 || len(got.Active) != 1 {
		t.Errorf("main chosen while active = %+v, %v; want no change", got, err)
	}
	if got, err := st.PutProfile(ctx, player, protocol.Profile{ID: protocol.MainID, Name: "Alex"}); err != nil || got.Revision != 5 || len(got.Profiles) != 3 {
		t.Errorf("main named = %+v, %v", got, err)
	}

	// The other Player sees nothing, and may use the same ids.
	if got, err := st.Library(ctx, other, nil); err != nil || got.Revision != 0 || len(got.Profiles) != 0 {
		t.Errorf("library of another Player = %+v, %v", got, err)
	}
	if _, err := st.PutProfile(ctx, other, sam); err != nil {
		t.Errorf("same id for another Player: %v", err)
	}
}

// AD-25: every refusal leaves the library as it is.
func TestLibraryRefusals(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	player := enroll(t, st, "", "PC").PlayerID
	const profile, run = "aaaaaaaa", "bbbbbbbb"
	if _, err := st.PutProfile(ctx, player, protocol.Profile{ID: profile, Name: "Sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutPlaythrough(ctx, player, playthrough(run, "Second run")); err != nil {
		t.Fatal(err)
	}
	hidden := playthrough("cccccccc", "Hidden")
	hidden.Archived = true
	before, err := st.PutPlaythrough(ctx, player, hidden)
	if err != nil {
		t.Fatal(err)
	}

	otherKey := libKey
	otherKey.TitleID = "SYNTH-2"
	active := func(profile, id string, key protocol.SaveKey) error {
		_, err := st.PutActive(ctx, player, protocol.ActivePlaythrough{ProfileID: profile, Key: key, PlaythroughID: id})
		return err
	}
	put := func(p protocol.Playthrough) error { _, err := st.PutPlaythrough(ctx, player, p); return err }
	prof := func(p protocol.Profile) error { _, err := st.PutProfile(ctx, player, p); return err }
	for name, tc := range map[string]struct{ got, want error }{
		"main archived":                   {prof(protocol.Profile{ID: protocol.MainID, Name: "x", Archived: true}), store.ErrMainProfile},
		"profile with a playthrough id":   {prof(protocol.Profile{ID: run, Name: "x"}), store.ErrLibraryIDTaken},
		"playthrough with a profile id":   {put(playthrough(profile, "x")), store.ErrLibraryIDTaken},
		"playthrough moved to a game":     {put(protocol.Playthrough{ID: run, ProfileID: protocol.MainID, Key: otherKey, Name: "x"}), store.ErrLibraryIDTaken},
		"playthrough moved to a profile":  {put(protocol.Playthrough{ID: run, ProfileID: profile, Key: libKey, Name: "x"}), store.ErrLibraryIDTaken},
		"playthrough of no profile":       {put(protocol.Playthrough{ID: "dddddddd", ProfileID: "eeeeeeee", Key: libKey, Name: "x"}), store.ErrUnknownProfile},
		"choice in no profile":            {active("eeeeeeee", protocol.MainID, libKey), store.ErrUnknownProfile},
		"choice of nothing":               {active(protocol.MainID, "dddddddd", libKey), store.ErrUnknownPlaythrough},
		"choice of an archived one":       {active(protocol.MainID, hidden.ID, libKey), store.ErrUnknownPlaythrough},
		"choice of the one of a game":     {active(protocol.MainID, run, otherKey), store.ErrUnknownPlaythrough},
		"choice of the one of a profile":  {active(profile, run, libKey), store.ErrUnknownPlaythrough},
		"choice of a profile, not a game": {active(protocol.MainID, profile, libKey), store.ErrUnknownPlaythrough},
	} {
		if !errors.Is(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", name, tc.got, tc.want)
		}
	}
	if after, err := st.Library(ctx, player, nil); err != nil || !reflect.DeepEqual(*after, before) {
		t.Errorf("library after the refusals = %+v, %v; want %+v", after, err, before)
	}
}

// AD-25: archiving the active Playthrough activates main, or the oldest one
// left when main is archived; when none is left, main stays active.
func TestLibraryArchivesTheActivePlaythrough(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	player := enroll(t, st, "", "PC").PlayerID
	first, second := playthrough("zzzzzzzz", "First"), playthrough("aaaaaaaa", "Second")
	put := func(p protocol.Playthrough, archived bool) protocol.Library {
		t.Helper()
		p.Archived = archived
		lib, err := st.PutPlaythrough(ctx, player, p)
		if err != nil {
			t.Fatal(err)
		}
		return lib
	}
	check := func(when string, lib protocol.Library, want string) {
		t.Helper()
		if got := activeID(lib, protocol.MainID, libKey); got != want {
			t.Errorf("%s: active = %s, want %s", when, got, want)
		}
	}
	put(first, false)
	// A Playthrough of another Game is no candidate.
	elsewhere := playthrough("bbbbbbbb", "Elsewhere")
	elsewhere.Key.TitleID = "SYNTH-0"
	put(elsewhere, false)
	check("created", put(second, false), protocol.MainID)
	if _, err := st.PutActive(ctx, player, protocol.ActivePlaythrough{ProfileID: protocol.MainID, Key: libKey, PlaythroughID: second.ID}); err != nil {
		t.Fatal(err)
	}
	check("another archived", put(first, true), second.ID)
	check("active archived", put(second, true), protocol.MainID)
	put(first, false)
	put(second, false)
	main := playthrough(protocol.MainID, "Original")
	check("main archived", put(main, true), first.ID)
	check("active archived, main too", put(first, true), second.ID)
	check("all archived", put(second, true), protocol.MainID)
	check("one shown again", put(first, false), protocol.MainID)
	check("main archived again", put(main, true), protocol.MainID)
}

// AD-25: 8 Profiles and 20 Playthroughs per Game and Profile, main counted
// and archived ones not; an entry at the bound may still be named.
func TestLibraryBounds(t *testing.T) {
	st, pool := setup(t)
	ctx := context.Background()
	player := enroll(t, st, "", "PC").PlayerID
	profile := func(n int, archived bool) error {
		_, err := st.PutProfile(ctx, player, protocol.Profile{ID: libID("pp", n), Name: fmt.Sprint("P", n), Archived: archived})
		return err
	}
	run := func(n int, archived bool) error {
		p := playthrough(libID("rr", n), fmt.Sprint("R", n))
		p.Archived = archived
		_, err := st.PutPlaythrough(ctx, player, p)
		return err
	}
	for name, tc := range map[string]struct {
		put func(int, bool) error
		max int
		err error
	}{
		"profiles":     {profile, protocol.MaxProfiles, store.ErrTooManyProfiles},
		"playthroughs": {run, protocol.MaxPlaythroughs, store.ErrTooManyPlaythroughs},
	} {
		for n := 1; n < tc.max; n++ {
			if err := tc.put(n, false); err != nil {
				t.Fatalf("%s: entry %d: %v", name, n, err)
			}
		}
		if err := tc.put(tc.max, false); !errors.Is(err, tc.err) {
			t.Errorf("%s: one more: %v, want %v", name, err, tc.err)
		}
		if err := tc.put(tc.max, true); err != nil {
			t.Errorf("%s: one more, archived: %v", name, err)
		}
		if err := tc.put(tc.max, false); !errors.Is(err, tc.err) {
			t.Errorf("%s: shown at the bound: %v, want %v", name, err, tc.err)
		}
		if err := tc.put(1, true); err != nil {
			t.Errorf("%s: archive at the bound: %v", name, err)
		}
		if err := tc.put(tc.max, false); err != nil {
			t.Errorf("%s: shown in the place left: %v", name, err)
		}
	}
	// Naming at the bound, main included.
	if _, err := st.PutProfile(ctx, player, protocol.Profile{ID: protocol.MainID, Name: "Alex"}); err != nil {
		t.Errorf("name main at the bound: %v", err)
	}
	if _, err := st.PutPlaythrough(ctx, player, playthrough(libID("rr", 2), "Named")); err != nil {
		t.Errorf("name a playthrough at the bound: %v", err)
	}
	// Main archived leaves a place, that main then misses.
	main := playthrough(protocol.MainID, "Original")
	main.Archived = true
	if _, err := st.PutPlaythrough(ctx, player, main); err != nil {
		t.Fatal(err)
	}
	if err := run(1, false); err != nil {
		t.Errorf("place of main: %v", err)
	}
	main.Archived = false
	if _, err := st.PutPlaythrough(ctx, player, main); !errors.Is(err, store.ErrTooManyPlaythroughs) {
		t.Errorf("main shown at the bound: %v", err)
	}
	// Another Profile has its own places.
	if _, err := st.PutPlaythrough(ctx, player, protocol.Playthrough{ID: "qqqqqqqq", ProfileID: libID("pp", 2), Key: libKey, Name: "x"}); err != nil {
		t.Errorf("playthrough of another profile: %v", err)
	}

	// The caps of the rows, archived included, reached by direct SQL.
	if _, err := pool.Exec(ctx, `
		INSERT INTO library_profiles (player_id, id, name, archived, created_revision)
		SELECT $1, 'x' || translate(lpad(g::text, 7, '0'), '0189', 'abcd'), 'x', true, 100000 + g
		FROM generate_series(1, $2::int) AS g`, player, store.MaxProfileRows); err != nil {
		t.Fatal(err)
	}
	if err := profile(500, true); !errors.Is(err, store.ErrTooManyProfiles) {
		t.Errorf("profile beyond the rows: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO library_playthroughs (player_id, profile_id, system, title_id, format_family, slot, id, name, archived, created_revision)
		SELECT $1, 'main', 'nds', 'FILL' || g::text, 'nds-raw-sram', 'battery',
		       'y' || translate(lpad(g::text, 7, '0'), '0189', 'abcd'), 'x', true, 100000 + g
		FROM generate_series(1, $2::int) AS g`, player, store.MaxPlaythroughRows); err != nil {
		t.Fatal(err)
	}
	if err := run(500, true); !errors.Is(err, store.ErrTooManyPlaythroughs) {
		t.Errorf("playthrough beyond the rows: %v", err)
	}
	if _, err := st.PutPlaythrough(ctx, player, playthrough(libID("rr", 2), "Named again")); err != nil {
		t.Errorf("name beyond the rows: %v", err)
	}
}

// AD-25: Devices that write together never pass a bound nor share an id
// between a Profile and a Playthrough, and every change has its revision.
func TestLibraryConcurrentWrites(t *testing.T) {
	st, _ := setup(t)
	ctx := context.Background()
	player := enroll(t, st, "", "PC").PlayerID
	const shared = "ssssssss"
	var wg sync.WaitGroup
	var mu sync.Mutex
	kept, sharedKept := 0, 0
	run := func(f func() error, count *int, refusal error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := f()
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				*count++
			} else if !errors.Is(err, refusal) {
				t.Errorf("concurrent write: %v", err)
			}
		}()
	}
	run(func() error {
		_, err := st.PutProfile(ctx, player, protocol.Profile{ID: shared, Name: "x", Archived: true})
		return err
	}, &sharedKept, store.ErrLibraryIDTaken)
	run(func() error { _, err := st.PutPlaythrough(ctx, player, playthrough(shared, "x")); return err }, &sharedKept, store.ErrLibraryIDTaken)
	for n := range 2 * protocol.MaxProfiles {
		run(func() error {
			_, err := st.PutProfile(ctx, player, protocol.Profile{ID: libID("pp", n), Name: "x"})
			return err
		}, &kept, store.ErrTooManyProfiles)
	}
	wg.Wait()
	if kept != protocol.MaxProfiles-1 || sharedKept != 1 {
		t.Errorf("%d profiles and %d shared ids kept, want %d and 1", kept, sharedKept, protocol.MaxProfiles-1)
	}
	lib, err := st.Library(ctx, player, nil)
	if err != nil || lib.Revision != int64(kept+sharedKept) {
		t.Errorf("revision = %d, %v; want %d", lib.Revision, err, kept+sharedKept)
	}
}
