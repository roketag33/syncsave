package daemon

import (
	"errors"
	"reflect"
	"testing"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Invented TitleIDs.
const (
	refusedTitle = "0100000000AB1000"
	renamedTitle = "0100000000CD2000"
	pendingTitle = "0400000000EF3000"
	remoteTitle  = "0400000000AA4000"
)

func record(ref, name string) protocol.GameBindingRecord {
	return protocol.GameBindingRecord{GameBinding: protocol.GameBinding{System: "switch", Ref: ref, GameID: ref, Name: name}}
}

// A confirmation the Service refused stays on this device; a binding the
// Service holds replaces a local one that is not pending; a pending one
// keeps its place; a binding only the Service has is added; a binding of
// the Service that breaks the rules is left out.
func TestMergeBindingsKeepsARefusedConfirmation(t *testing.T) {
	local := []state.GameBinding{
		{System: "switch", Ref: refusedTitle, GameID: refusedTitle, Name: "Refused by the Service"},
		{System: "switch", Ref: renamedTitle, GameID: renamedTitle, Name: "Old name"},
		{System: "switch", Ref: pendingTitle, GameID: pendingTitle, Name: "Mine", Pending: true},
	}
	remote := []protocol.GameBindingRecord{
		record(renamedTitle, "Name from the other device"),
		record(pendingTitle, "Older name"),
		record(remoteTitle, ""),
		record("not a ref!", "Broken"),
	}
	want := []state.GameBinding{
		{System: "switch", Ref: refusedTitle, GameID: refusedTitle, Name: "Refused by the Service"},
		{System: "switch", Ref: renamedTitle, GameID: renamedTitle, Name: "Name from the other device"},
		{System: "switch", Ref: remoteTitle, GameID: remoteTitle},
		{System: "switch", Ref: pendingTitle, GameID: pendingTitle, Name: "Mine", Pending: true},
	}
	if got := mergeBindings(local, remote); !reflect.DeepEqual(got, want) {
		t.Errorf("mergeBindings =\n%+v\nwant\n%+v", got, want)
	}
}

// Moving to another Player drops the Games confirmed for the former one:
// they are not sent to the account of the new Player.
func TestAdoptAnotherPlayerDropsTheGameBindings(t *testing.T) {
	st := &state.State{
		PlayerID:     "player-a",
		GameBindings: []state.GameBinding{{System: "switch", Ref: pendingTitle, GameID: pendingTitle, Pending: true}},
		IgnoredGames: []state.GameRef{{System: "switch", Ref: refusedTitle}},
	}
	adopt(st, "http://127.0.0.1:1", "token-a", "device-1", "player-a")
	if len(st.GameBindings) != 1 {
		t.Fatalf("the same Player lost its bindings: %+v", st.GameBindings)
	}
	adopt(st, "http://127.0.0.1:1", "token-b", "device-2", "player-b")
	if st.GameBindings != nil {
		t.Errorf("bindings of the former Player kept: %+v", st.GameBindings)
	}
	if len(st.IgnoredGames) != 1 {
		t.Errorf("ignoring is of this device and stays: %+v", st.IgnoredGames)
	}
}

// Only an explicit refusal ends a confirmation; a Service older than the
// game bindings keeps it pending, as every other answer does.
func TestSentOfClassifiesTheAnswers(t *testing.T) {
	b := protocol.GameBinding{System: "switch", Ref: pendingTitle, GameID: pendingTitle}
	problem := func(status int, code string) error {
		return &service.ProblemError{Status: status, Problem: protocol.Problem{Status: status, Code: code}}
	}
	cases := []struct {
		name    string
		err     error
		outcome bindingOutcome
		code    string
	}{
		{"kept", nil, bindingKept, ""},
		{"unreachable", errors.New("connection refused"), bindingUnreachable, ""},
		{"400", problem(400, protocol.CodeInvalidRequest), bindingRefused, protocol.CodeInvalidRequest},
		{"409 limit", problem(409, protocol.CodeTooManyGameBindings), bindingRefused, protocol.CodeTooManyGameBindings},
		{"413", problem(413, protocol.CodeRequestTooLarge), bindingRefused, protocol.CodeRequestTooLarge},
		{"422", problem(422, "http_422"), bindingRefused, "http_422"},
		{"404", problem(404, protocol.CodeNotFound), bindingOld, ""},
		{"405", problem(405, protocol.CodeMethodNotAllowed), bindingOld, ""},
		{"501", problem(501, "http_501"), bindingOld, ""},
		{"other 409", problem(409, "head_changed"), bindingRetry, ""},
		{"401", problem(401, protocol.CodeInvalidDeviceToken), bindingRetry, ""},
		{"403", problem(403, "forbidden"), bindingRetry, ""},
		{"408", problem(408, "http_408"), bindingRetry, ""},
		{"429", problem(429, "too_many_requests"), bindingRetry, ""},
		{"500", problem(500, "internal_error"), bindingRetry, ""},
		{"503", problem(503, protocol.CodeSyncDisabled), bindingRetry, ""},
	}
	for _, c := range cases {
		if s := sentOf(b, c.err); s.outcome != c.outcome || s.code != c.code || s.b != b {
			t.Errorf("%s: %+v, want outcome %d code %q", c.name, s, c.outcome, c.code)
		}
	}
}

// A refused confirmation keeps its refusal through the merge with the list
// of the Service, which does not hold it; a binding of the Service for the
// same reference replaces it.
func TestMergeBindingsKeepsTheRefusal(t *testing.T) {
	local := []state.GameBinding{
		{System: "switch", Ref: refusedTitle, GameID: refusedTitle, Name: "Mine", Refused: protocol.CodeTooManyGameBindings},
		{System: "switch", Ref: renamedTitle, GameID: renamedTitle, Name: "Mine too", Refused: protocol.CodeInvalidRequest},
	}
	remote := []protocol.GameBindingRecord{record(renamedTitle, "From the other device")}
	want := []state.GameBinding{
		{System: "switch", Ref: refusedTitle, GameID: refusedTitle, Name: "Mine", Refused: protocol.CodeTooManyGameBindings},
		{System: "switch", Ref: renamedTitle, GameID: renamedTitle, Name: "From the other device"},
	}
	if got := mergeBindings(local, remote); !reflect.DeepEqual(got, want) {
		t.Errorf("mergeBindings =\n%+v\nwant\n%+v", got, want)
	}
}

// A queued entry that names the reference of its folder leaves only while
// that Save resolves to its Game; an entry of an older state.json, without
// Ref, or whose Save is not found, is judged by its key.
func TestQueueHeldFollowsTheReference(t *testing.T) {
	o := &Ops{
		held: map[bindingKey]bool{{"eden", "p", renamedTitle}: true},
		idents: map[bindingKey]resolved{
			{"eden", "p", refusedTitle}: {game: pendingTitle},
			{"eden", "p", remoteTitle}:  {game: remoteTitle, withheld: true},
			{"eden", "p", pendingTitle}: {game: pendingTitle},
		},
	}
	st := &state.State{}
	entry := func(title, ref string) state.QueueEntry {
		return state.QueueEntry{Key: protocol.SaveKey{System: "switch", TitleID: title}, Adapter: "eden", ProfileID: "p", TitleID: title, Ref: ref}
	}
	cases := []struct {
		name string
		e    state.QueueEntry
		held bool
	}{
		{"bound to its Game", entry(pendingTitle, refusedTitle), false},
		{"bound to another Game since", entry(renamedTitle, refusedTitle), true},
		{"its Save is withheld", entry(remoteTitle, remoteTitle), true},
		{"its own Game", entry(pendingTitle, pendingTitle), false},
		{"older entry, key held", entry(renamedTitle, ""), true},
		{"older entry, key free", entry(pendingTitle, ""), false},
		{"Save not found, key free", entry(pendingTitle, "0100000000FF9000"), false},
		{"Save not found, key held", entry(renamedTitle, "0100000000FF9000"), true},
	}
	for _, c := range cases {
		if got := o.queueHeld(st, c.e); got != c.held {
			t.Errorf("%s: queueHeld = %v, want %v", c.name, got, c.held)
		}
	}
	st.IgnoredGames = []state.GameRef{{System: "switch", Ref: pendingTitle}}
	if !o.queueHeld(st, entry(pendingTitle, refusedTitle)) {
		t.Error("an entry under an ignored reference leaves")
	}
	if got := o.refOf(state.Binding{Adapter: "eden", ProfileID: "p", TitleID: pendingTitle}); got != pendingTitle {
		t.Errorf("refOf(%s) = %s, want its own reference first", pendingTitle, got)
	}
	delete(o.idents, bindingKey{"eden", "p", pendingTitle})
	if got := o.refOf(state.Binding{Adapter: "eden", ProfileID: "p", TitleID: pendingTitle}); got != refusedTitle {
		t.Errorf("refOf(%s) = %s, want the reference of the folder bound to it, %s", pendingTitle, got, refusedTitle)
	}
	if got := o.refOf(state.Binding{Adapter: "eden", ProfileID: "p", TitleID: remoteTitle}); got != remoteTitle {
		t.Errorf("refOf of a withheld Save = %s, want its title", got)
	}
}
