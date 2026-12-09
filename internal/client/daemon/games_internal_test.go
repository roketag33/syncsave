package daemon

import (
	"reflect"
	"testing"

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
