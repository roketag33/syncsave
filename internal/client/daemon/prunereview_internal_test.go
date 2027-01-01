package daemon

// Follow-up review of story 8.3, on the side of the Daemon.

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Moving to another Player forgets the last known Heads of the former one:
// an export without the Service would read them under the keys of the new
// Player. The same Player keeps them.
func TestAdoptForgetsKnownHeadsOfFormerPlayer(t *testing.T) {
	key := protocol.SaveKey{System: "switch", TitleID: "0100000000AB1000", FormatFamily: "switch-save-fs", Slot: "account"}
	head := "sha256:" + strings.Repeat("ab", 32)
	st := &state.State{}
	adopt(st, "http://127.0.0.1:1", "token-a", "device-1", "player-a")
	st.SetKnownHead(key, &head, nil)
	st.KnownHeadsComplete = true

	adopt(st, "http://127.0.0.1:1", "token-a2", "device-1", "player-a")
	if _, ok := st.KnownHeadOf(key); !ok || !st.KnownHeadsComplete {
		t.Fatalf("the same Player lost its known Heads: %+v, complete %v", st.KnownHeads, st.KnownHeadsComplete)
	}

	adopt(st, "http://127.0.0.1:1", "token-b", "device-2", "player-b")
	if len(st.KnownHeads) != 0 || st.KnownHeadsComplete {
		t.Errorf("another Player kept the known Heads of the former one: %+v, complete %v", st.KnownHeads, st.KnownHeadsComplete)
	}
}

// E08-REQ-34: the export falls back on the storage of the Player when the
// Service does not answer: out of reach, an answer 5xx (Traefik answers 502
// or 504 for a stopped Service), or a 404 that is not a problem of the
// Service (Traefik, once its container is gone). An answer of the Service
// itself keeps its error.
func TestServiceDown(t *testing.T) {
	problem := func(status int, code string) error {
		return &service.ProblemError{Status: status, Problem: protocol.Problem{Status: status, Code: code}}
	}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"out of reach", errors.New("dial tcp: connection refused"), true},
		{"bad gateway of a proxy", problem(http.StatusBadGateway, "http_502"), true},
		{"gateway timeout of a proxy", problem(http.StatusGatewayTimeout, "http_504"), true},
		{"internal error of the Service", problem(http.StatusInternalServerError, "internal_error"), true},
		{"404 of a proxy", problem(http.StatusNotFound, "http_404"), true},
		{"404 of the Service", problem(http.StatusNotFound, protocol.CodeNotFound), false},
		{"device token unknown", problem(http.StatusUnauthorized, protocol.CodeInvalidDeviceToken), false},
		{"forbidden", problem(http.StatusForbidden, "http_403"), false},
	} {
		if got := serviceDown(tc.err); got != tc.want {
			t.Errorf("%s: serviceDown = %v, want %v", tc.name, got, tc.want)
		}
	}
}
