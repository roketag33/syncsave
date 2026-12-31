package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/protocol"
)

// AD-25: the routes of the library need the token of a Device, serve every
// Device of the Player, answer 204 at the known revision and refuse with
// the codes of the contract.
func TestAPILibrary(t *testing.T) {
	e := newEnv(t, 0)
	key := protocol.SaveKey{System: "nds", TitleID: "SYNTH-1", FormatFamily: "nds-raw-sram", Slot: "battery"}
	const profiles, playthroughs, active = "/v1/library/profiles", "/v1/library/playthroughs", "/v1/library/active"

	problem(t, e.do(http.MethodGet, "/v1/library", "", nil), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
	for _, path := range []string{profiles, playthroughs, active} {
		problem(t, e.send(http.MethodPut, path, "", protocol.Profile{}), http.StatusUnauthorized, protocol.CodeInvalidDeviceToken)
		problem(t, e.do(http.MethodGet, path, e.token, nil), http.StatusMethodNotAllowed, protocol.CodeMethodNotAllowed)
	}

	// Lists are written as [], never null.
	r := e.do(http.MethodGet, "/v1/library", e.token, nil)
	if got := strings.TrimSpace(string(r.body)); r.status != http.StatusOK || got != `{"revision":0,"profiles":[],"playthroughs":[],"active":[]}` {
		t.Fatalf("empty library = %d %s", r.status, got)
	}
	if r := e.do(http.MethodGet, "/v1/library?revision=0", e.token, nil); r.status != http.StatusNoContent || len(r.body) != 0 || r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("known revision = %d %q", r.status, r.body)
	}
	for _, q := range []string{"-1", "", "x", "1&revision=1", "99999999999999999999"} {
		problem(t, e.do(http.MethodGet, "/v1/library?revision="+q, e.token, nil), http.StatusBadRequest, protocol.CodeInvalidRequest)
	}

	for name, tc := range map[string]struct{ path, body string }{
		"unknown field":    {profiles, `{"id":"aaaaaaaa","name":"Sam","age":3}`},
		"no name":          {profiles, `{"id":"aaaaaaaa"}`},
		"bad id":           {profiles, `{"id":"AAAAAAAA","name":"Sam"}`},
		"not JSON":         {profiles, `x`},
		"trailing data":    {profiles, `{"id":"aaaaaaaa","name":"Sam"} {}`},
		"playthrough slot": {playthroughs, `{"id":"bbbbbbbb","profile_id":"main","name":"x","key":{"system":"nds","title_id":"x","format_family":"nds","slot":"battery_aaaaaaaa"}}`},
		"no key":           {playthroughs, `{"id":"bbbbbbbb","profile_id":"main","name":"x"}`},
		"no playthrough":   {active, `{"profile_id":"main","key":{"system":"nds","title_id":"x","format_family":"nds","slot":"battery"}}`},
	} {
		r := e.do(http.MethodPut, tc.path, e.token, strings.NewReader(tc.body))
		if r.status != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, r.status)
			continue
		}
		problem(t, r, http.StatusBadRequest, protocol.CodeInvalidRequest)
	}
	problem(t, e.do(http.MethodPut, profiles, e.token, strings.NewReader(`{"name":"`+strings.Repeat("x", 70<<10)+`"}`)), http.StatusRequestEntityTooLarge, protocol.CodeRequestTooLarge)

	sam := protocol.Profile{ID: "aaaaaaaa", Name: "Sam"}
	run := protocol.Playthrough{ID: "bbbbbbbb", ProfileID: sam.ID, Key: key, Name: "Second run"}
	choice := protocol.ActivePlaythrough{ProfileID: sam.ID, Key: key, PlaythroughID: run.ID}
	problem(t, e.send(http.MethodPut, playthroughs, e.token, run), http.StatusNotFound, protocol.CodeUnknownProfile)
	decode[protocol.Library](t, e.send(http.MethodPut, profiles, e.token, sam), http.StatusOK)
	problem(t, e.send(http.MethodPut, active, e.token, choice), http.StatusNotFound, protocol.CodeUnknownPlaythrough)
	decode[protocol.Library](t, e.send(http.MethodPut, playthroughs, e.token, run), http.StatusOK)
	if lib := decode[protocol.Library](t, e.send(http.MethodPut, active, e.token, choice), http.StatusOK); lib.Revision != 3 {
		t.Errorf("revision = %d, want 3", lib.Revision)
	}
	problem(t, e.send(http.MethodPut, profiles, e.token, protocol.Profile{ID: run.ID, Name: "x"}), http.StatusConflict, protocol.CodeLibraryIDTaken)
	problem(t, e.send(http.MethodPut, profiles, e.token, protocol.Profile{ID: protocol.MainID, Name: "x", Archived: true}), http.StatusConflict, protocol.CodeMainProfile)
	for n := 0; ; n++ {
		r := e.send(http.MethodPut, profiles, e.token, protocol.Profile{ID: "pppppp" + string(rune('a'+n)) + "a", Name: "x"})
		if r.status != http.StatusOK {
			problem(t, r, http.StatusConflict, protocol.CodeTooManyProfiles)
			break
		}
	}
	for n := 0; ; n++ {
		r := e.send(http.MethodPut, playthroughs, e.token, protocol.Playthrough{ID: "rrrrrr" + string(rune('a'+n)) + "a", ProfileID: protocol.MainID, Key: key, Name: "x"})
		if r.status != http.StatusOK {
			problem(t, r, http.StatusConflict, protocol.CodeTooManyPlaythroughs)
			break
		}
	}

	// Another Device of the Player reads it; another Player does not.
	deck, _, _ := e.enroll(e.player)
	if lib := decode[protocol.Library](t, e.do(http.MethodGet, "/v1/library?revision=0", deck, nil), http.StatusOK); len(lib.Active) != 1 || lib.Active[0] != choice {
		t.Errorf("library of the second Device = %+v", lib)
	}
	stranger, _, _ := e.enroll("")
	if lib := decode[protocol.Library](t, e.do(http.MethodGet, "/v1/library", stranger, nil), http.StatusOK); lib.Revision != 0 || len(lib.Profiles) != 0 {
		t.Errorf("library of another Player = %+v", lib)
	}
}
