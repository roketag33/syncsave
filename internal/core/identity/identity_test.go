package identity_test

import (
	"testing"

	"github.com/roketag33/syncsave/internal/core/identity"
)

// names is an invented catalogue of names: key family, then id, then name.
type names map[string]map[string]string

func (n names) Name(keyFamily, gameID string) (string, bool) {
	name, ok := n[keyFamily][gameID]
	return name, ok
}

const family = "switch-title-id"

var ref = identity.Ref{System: "switch", Ref: "0400000000AB1000"}

func TestResolveLevelsInOrder(t *testing.T) {
	confirmed := &identity.Binding{Ref: ref, GameID: "CONFIRMED", Name: "Invented Quest"}
	cases := []struct {
		name      string
		ev        identity.Evidence
		confirmed *identity.Binding
		wantID    string
		wantLevel string
		wantHeld  bool
	}{
		{"internal id", identity.Evidence{Ref: ref, InternalID: "INTERNAL", ROMHash: "HASH", Proposed: "PROPOSED"}, confirmed, "INTERNAL", identity.LevelInternalID, false},
		{"rom hash", identity.Evidence{Ref: ref, ROMHash: "HASH", Proposed: "PROPOSED"}, confirmed, "HASH", identity.LevelROMHash, false},
		{"confirmed", identity.Evidence{Ref: ref, Proposed: "PROPOSED"}, confirmed, "CONFIRMED", identity.LevelConfirmed, false},
		{"proposed", identity.Evidence{Ref: ref, Proposed: "PROPOSED"}, nil, "PROPOSED", identity.LevelProposed, true},
		{"nothing", identity.Evidence{Ref: ref}, nil, "", identity.LevelProposed, true},
		{"confirmed without game", identity.Evidence{Ref: ref, Proposed: "PROPOSED"}, &identity.Binding{Ref: ref}, "PROPOSED", identity.LevelProposed, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := identity.Resolve(tc.ev, nil, tc.confirmed)
			if got.GameID != tc.wantID || got.Level != tc.wantLevel || got.Held != tc.wantHeld {
				t.Fatalf("Resolve = %+v, want game %q level %q held %v", got, tc.wantID, tc.wantLevel, tc.wantHeld)
			}
		})
	}
}

func TestResolveNames(t *testing.T) {
	catalog := names{family: {"0400000000AB1000": "Catalogue Name"}}
	ev := identity.Evidence{Ref: ref, KeyFamily: family, InternalID: "0400000000AB1000"}

	got := identity.Resolve(ev, catalog, nil)
	if got.Name != "Catalogue Name" || got.NameSource != identity.NameSourceCatalog {
		t.Fatalf("catalogue name: %+v", got)
	}

	named := ev
	named.DeviceName = "Device Name"
	if got := identity.Resolve(named, catalog, nil); got.Name != "Catalogue Name" {
		t.Fatalf("the device name hides the one of the catalogue: %+v", got)
	}
	if got := identity.Resolve(named, nil, nil); got.Name != "Device Name" || got.NameSource != identity.NameSourceDevice || got.ToConfirm {
		t.Fatalf("device name: %+v", got)
	}
	// A name is no evidence: a Game only proposed stays held (INV-1).
	proposed := identity.Evidence{Ref: ref, KeyFamily: family, Proposed: "lost", DeviceName: "Device Name"}
	if got := identity.Resolve(proposed, nil, nil); !got.Held || !got.ToConfirm || got.Name != "Device Name" {
		t.Fatalf("proposed game with a device name: %+v", got)
	}

	got = identity.Resolve(ev, catalog, &identity.Binding{Ref: ref, GameID: "0400000000AB1000", Name: "Player Name"})
	if got.Name != "Player Name" || got.NameSource != identity.NameSourcePlayer {
		t.Fatalf("player name: %+v", got)
	}

	got = identity.Resolve(ev, catalog, &identity.Binding{Ref: ref, GameID: "0400000000AB1000"})
	if got.Name != "Catalogue Name" || got.NameSource != identity.NameSourceCatalog {
		t.Fatalf("binding without a name keeps the catalogue name: %+v", got)
	}

	other := identity.Evidence{Ref: ref, KeyFamily: "other-family", InternalID: "0400000000AB1000"}
	if got := identity.Resolve(other, catalog, nil); got.Name != "" || got.NameSource != "" {
		t.Fatalf("name of another key family: %+v", got)
	}
	if got := identity.Resolve(ev, nil, nil); got.Name != "" || got.NameSource != "" {
		t.Fatalf("nil names: %+v", got)
	}
}

// E03-REQ-49, E03-REQ-50, story 3.6: a disc serial is an internal id; a
// memory card keeps its level and is neither held nor to confirm.
func TestResolveDiscEvidence(t *testing.T) {
	card := identity.Resolve(identity.Evidence{Ref: identity.Ref{System: "ps2", Ref: "Mcd001.ps2"}, KeyFamily: "memory-card", InternalID: "Mcd001.ps2", Container: true}, nil, nil)
	if card.GameID != "Mcd001.ps2" || card.Level != identity.LevelInternalID || card.Held || card.ToConfirm || card.Name != "" {
		t.Errorf("memory card: %+v", card)
	}
	serial := identity.Resolve(identity.Evidence{Ref: identity.Ref{System: "psp", Ref: "ULUS10041DATA00"}, KeyFamily: "disc-serial", InternalID: "ULUS10041DATA00"}, nil, nil)
	if serial.GameID != "ULUS10041DATA00" || serial.Level != identity.LevelInternalID || serial.Held || !serial.ToConfirm {
		t.Errorf("disc serial without a name: %+v", serial)
	}
	named := identity.Resolve(identity.Evidence{Ref: identity.Ref{System: "gc", Ref: "GALE01"}, KeyFamily: "disc-serial", InternalID: "GALE01"},
		names{"disc-serial": {"GALE01": "Synthetic Melee"}}, nil)
	if named.Name != "Synthetic Melee" || named.ToConfirm {
		t.Errorf("disc serial named by the catalogue: %+v", named)
	}
}

func TestResolveToConfirm(t *testing.T) {
	catalog := names{family: {"0400000000AB1000": "Catalogue Name"}}
	known := identity.Evidence{Ref: ref, KeyFamily: family, InternalID: "0400000000AB1000"}
	unknown := identity.Evidence{Ref: ref, KeyFamily: family, InternalID: "0400000000CD2000"}
	proposed := identity.Evidence{Ref: ref, KeyFamily: family, Proposed: "0400000000CD2000"}

	cases := []struct {
		name      string
		ev        identity.Evidence
		confirmed *identity.Binding
		want      bool
	}{
		{"named by the catalogue", known, nil, false},
		{"unknown title", unknown, nil, true},
		{"unknown title confirmed without a name", unknown, &identity.Binding{Ref: ref, GameID: "0400000000CD2000"}, false},
		{"proposed", proposed, nil, true},
		{"proposed then confirmed", proposed, &identity.Binding{Ref: ref, GameID: "0400000000CD2000"}, false},
		// E03-REQ-50, story 3.6: a shared memory card names no Game, it is
		// never to confirm.
		{"memory card", identity.Evidence{Ref: ref, KeyFamily: "memory-card", InternalID: "Mcd001.ps2", Container: true}, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := identity.Resolve(tc.ev, catalog, tc.confirmed); got.ToConfirm != tc.want {
				t.Fatalf("Resolve = %+v, want to confirm %v", got, tc.want)
			}
		})
	}
}
