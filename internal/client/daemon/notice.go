package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
)

// noticeWait is how long a save waits before the notification area says so: an
// upload takes a few seconds, and concerns nobody.
const noticeWait = 5 * time.Minute

// noticeTrialDays: from this many days left, each day of the trial counts.
const noticeTrialDays = 3

// notice sums up what the notification area and the notifications of the
// desktop application tell, for the time its window is closed. It is kept at
// each save of the state: reading it touches neither the disk nor mu, which a
// synchronisation holds.
type notice struct {
	mu     sync.Mutex
	known  bool
	sum    string
	update string
	// offer is the newer version to tell, "" when there is none.
	offer string
	// waits is since when something waits to be sent or received, or the
	// Service does not answer; nil when nothing does.
	waits *time.Duration
	// playing: an emulator runs, or its last save is being dealt with.
	playing bool
}

func (n *notice) play(on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.playing = on
}

func (n *notice) plays() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.playing
}

// mark changes each time something concerns the player; "" while unknown.
func (n *notice) mark(now time.Duration) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.known {
		return ""
	}
	long := n.waits != nil && now-*n.waits >= noticeWait
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\nupdate %s\noffer %s\nwaits %v", n.sum, n.update, n.offer, long)))
	return hex.EncodeToString(sum[:8])
}

func (n *notice) setUpdate(f *UpdateFailure) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.update = ""
	if f != nil {
		n.update = f.Code + " " + f.Version
	}
}

func (n *notice) setOffer(version string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.offer = version
}

// note keeps the notice of st. Called with mu held, or before the Ops serve.
func (o *Ops) note(st *state.State) {
	var lines []string
	waits, held := len(st.Queue) > 0, false
	for i := range st.Saves {
		if sv := &st.Saves[i]; inConflict(sv) && !sv.Postponed {
			lines = append(lines, fmt.Sprintf("conflict %+v", sv.Key))
		}
	}
	for _, b := range st.Bindings {
		switch b.State {
		case StateFailed:
			lines = append(lines, fmt.Sprintf("failed %s %s %s", b.Adapter, b.TitleID, b.Cause))
		case StateLocalChanges, StateBehind, StateUploadPending, StateUnverified:
			// What waits for the end of the game is told apart: it is sent then,
			// and lasts as long as the player plays.
			switch b.Cause {
			case CauseSaveRemoved:
			case CauseEmulatorRunning:
				held = true
			default:
				waits = true
			}
		}
	}
	slices.Sort(lines)
	l := o.licenceStatus(st)
	days := ""
	if l.TrialDaysLeft != nil && *l.TrialDaysLeft <= noticeTrialDays {
		days = fmt.Sprint(*l.TrialDaysLeft)
	}
	lines = append(lines, fmt.Sprintf("licence %s %s %s %v", l.LicenceState, l.Cause, days, l.HostingEnded), fmt.Sprintf("held %v", held))

	n, now := &o.notice, o.cfg.Clock.Now()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.known, n.sum = true, strings.Join(lines, "\n")
	switch {
	case !waits:
		n.waits = nil
	case n.waits == nil:
		n.waits = &now
	}
}
