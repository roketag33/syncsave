package daemon

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Launches of syncsave run (story 4.3, E04-REQ-99 to E04-REQ-105).
//
// A launch is the prepare of syncsave run, under the gate of 10 s, plus the
// wait for a choice of the player when the prepare finds a Conflict open
// and the desktop application is there to show it (E04-REQ-103). The
// application reads the waiting launches (GET /v1/launches), which also
// tells the Daemon it is open; it shows the Conflict with its dialog, and
// Resolve, Later or ReleaseLaunch end the wait. Without the application, or
// once it is gone, nothing waits: the game starts with the save of this
// Device and the Conflict stays open (E04-REQ-105, INV-18). Launches live in
// the memory of the Daemon only: a restart forgets them, and a launch it
// does not know waits for nothing.

// AppPresence is how long after its last read of the launches the
// application counts as open: above the slowest poll of the application
// (60 s). LaunchDecisionTimeout caps the wait for a choice. Both run on the
// monotonic clock of the Daemon (INV-16). Assumption, to be confirmed by
// the player: 65 s and 10 min.
const (
	AppPresence           = 65 * time.Second
	LaunchDecisionTimeout = 10 * time.Minute
)

// LaunchExecutor runs the launches of syncsave run, in process (Ops) or
// through the local API (localapi.Client). It stands apart from Executor:
// an executor without it answers 404 not_found on the local API, and
// syncsave run then runs a prepare without any wait.
type LaunchExecutor interface {
	// Launch prepares the emulator about to start under the gate and tells
	// whether the launch waits for a choice of the player (E04-REQ-99,
	// E04-REQ-103).
	Launch(ctx context.Context, req LaunchRequest) (LaunchResult, error)
	// LaunchState tells whether a launch still waits; an unknown launch
	// waits for nothing.
	LaunchState(ctx context.Context, launchID string) (LaunchState, error)
	// Launches lists the launches that wait for a choice; the application
	// calls it at each poll, which marks it present.
	Launches(ctx context.Context) (LaunchesResult, error)
	// ReleaseLaunch ends the wait of a launch: the game starts with the save
	// of this Device and the Conflict stays open.
	ReleaseLaunch(ctx context.Context, launchID string) (LaunchState, error)
}

var _ LaunchExecutor = (*Ops)(nil)

// LaunchRequest is the body of POST /v1/launches: the emulator about to
// start, by its adapter id, or else by the base name of its executable.
type LaunchRequest struct {
	Adapter    string `json:"adapter,omitempty"`
	Executable string `json:"executable,omitempty"`
}

// LaunchResult is the outcome of a launch. Adapter is the emulator
// prepared ("" for every emulator, when the executable names none or
// several). Conflicts are the Saves of that emulator the prepare found in
// conflict; they wait for a choice only when Waiting is true, under
// LaunchID.
type LaunchResult struct {
	LaunchID  string             `json:"launch_id"`
	Adapter   string             `json:"adapter"`
	Waiting   bool               `json:"waiting"`
	Conflicts []protocol.SaveKey `json:"conflicts"`
	Sync      SyncResult         `json:"sync"`
}

// LaunchState is the state of a launch: the Saves whose choice it waits
// for, none once it waits no more.
type LaunchState struct {
	LaunchID  string             `json:"launch_id"`
	Waiting   bool               `json:"waiting"`
	Conflicts []protocol.SaveKey `json:"conflicts"`
}

// LaunchesResult lists the launches that wait for a choice.
type LaunchesResult struct {
	Launches []LaunchState `json:"launches"`
	// Attention changes each time something concerns the player: a choice to
	// make, a save that fails, a licence. It has no other meaning. The desktop
	// application compares it while its window is closed: reading it costs
	// nothing, where a status measures every save.
	Attention string `json:"attention"`
}

// launch is a launch that waits for a choice, in memory.
type launch struct {
	id      string
	keys    []protocol.SaveKey
	created time.Duration
}

// Launch is the prepare of syncsave run (E04-REQ-99): the emulator is
// req.Adapter (an Adapter id, or the alias retroarch of story 6.1, as for
// Prepare), else the only Adapter of the catalogue in use that names the
// executable among its processes for this system; none or several prepare
// every emulator, without a session (an assumption, to be confirmed by the
// player). The Saves of that emulator in conflict, a
// postponed Conflict included (it comes back at the next launch), wait for
// a choice when the application is open; otherwise nothing waits
// (E04-REQ-105).
func (o *Ops) Launch(ctx context.Context, req LaunchRequest) (LaunchResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	// A caller that left while this Daemon was busy (syncsave run past its
	// gate already started the game) gets no prepare: nothing is fetched
	// nor written under a game that may be running (INV-3).
	if err := ctx.Err(); err != nil {
		return LaunchResult{}, err
	}
	adapter := ""
	var only []string
	if name := strings.TrimSpace(req.Adapter); name != "" {
		// Followup review of story 6.1: the alias retroarch names every
		// Adapter of RetroArch, as for a prepare and a finish; like them
		// (story 5.1), a launch of the alias opens one session under it.
		ids, err := o.resolveAdapters(name)
		if err != nil {
			return LaunchResult{}, err
		}
		adapter, only = name, ids
	} else if adapter = o.adapterOfExecutable(req.Executable); adapter != "" {
		only = []string{adapter}
	}
	o.sessionName = groupName(adapter, only)
	res, err := o.run(ctx, only, modePrepare, o.cfg.Clock.Now())
	o.sessionName = ""
	if err != nil {
		return LaunchResult{}, err
	}
	out := LaunchResult{Adapter: adapter, Conflicts: []protocol.SaveKey{}, Sync: res}
	for _, it := range res.Items {
		if it.State != StateConflict || (len(only) > 0 && !slices.Contains(only, it.Adapter)) ||
			it.Key == (protocol.SaveKey{}) || slices.Contains(out.Conflicts, it.Key) {
			continue
		}
		out.Conflicts = append(out.Conflicts, it.Key)
	}
	// A caller that stopped waiting (syncsave run past its gate already
	// started the game) waits for no choice: nothing is recorded.
	if len(out.Conflicts) == 0 || ctx.Err() != nil {
		return out, nil
	}
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	now := o.cfg.Clock.Now()
	if !o.appPresent(now) {
		return out, nil
	}
	id := newLaunchID()
	o.launches[id] = &launch{id: id, keys: slices.Clone(out.Conflicts), created: now}
	out.LaunchID, out.Waiting = id, true
	return out, nil
}

// adapterOfExecutable returns the only Adapter whose processes for this
// system name exe (its base name, without regard to case or to a final
// .exe), "" when none or several do.
func (o *Ops) adapterOfExecutable(exe string) string {
	name := executableName(exe)
	if name == "" {
		return ""
	}
	found := ""
	for _, a := range o.cat.Adapters {
		if !slices.ContainsFunc(a.Processes[o.cfg.GOOS], func(p string) bool { return executableName(p) == name }) {
			continue
		}
		if found != "" {
			return ""
		}
		found = a.ID
	}
	return found
}

// executableName is the base name of an executable in lower case, without
// a final .exe; both separators are cut, whatever the system of this
// process.
func executableName(exe string) string {
	exe = strings.TrimSpace(exe)
	if i := strings.LastIndexAny(exe, `/\`); i >= 0 {
		exe = exe[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(exe), ".exe")
}

// LaunchState tells whether the launch id still waits for a choice.
func (o *Ops) LaunchState(_ context.Context, launchID string) (LaunchState, error) {
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	o.pruneLaunches(o.cfg.Clock.Now())
	if l, ok := o.launches[launchID]; ok {
		return stateOfLaunch(l), nil
	}
	return LaunchState{LaunchID: launchID, Conflicts: []protocol.SaveKey{}}, nil
}

// Launches lists the launches that wait for a choice, oldest first. The
// call itself is the sign that the application is open (E04-REQ-103).
func (o *Ops) Launches(_ context.Context) (LaunchesResult, error) {
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	now := o.cfg.Clock.Now()
	o.appSeen, o.appSeenOK = now, true
	o.pruneLaunches(now)
	ls := make([]*launch, 0, len(o.launches))
	for _, l := range o.launches {
		ls = append(ls, l)
	}
	slices.SortFunc(ls, func(a, b *launch) int {
		if a.created != b.created {
			if a.created < b.created {
				return -1
			}
			return 1
		}
		return strings.Compare(a.id, b.id)
	})
	out := LaunchesResult{Launches: make([]LaunchState, 0, len(ls)), Attention: o.attention()}
	for _, l := range ls {
		out.Launches = append(out.Launches, stateOfLaunch(l))
	}
	return out, nil
}

// attention sums up, from the state kept on disk, what the player must know.
func (o *Ops) attention() string {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return ""
	}
	var lines []string
	for i := range st.Saves {
		if sv := &st.Saves[i]; inConflict(sv) && !sv.Postponed {
			lines = append(lines, fmt.Sprintf("conflict %+v", sv.Key))
		}
	}
	for _, b := range st.Bindings {
		if b.State == StateFailed {
			lines = append(lines, fmt.Sprintf("failed %s %s %s", b.Adapter, b.TitleID, b.Cause))
		}
	}
	slices.Sort(lines)
	lines = append(lines, "licence "+st.LicenceRefusal)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}

// ReleaseLaunch ends the wait of the launch id; an unknown launch is
// already released.
func (o *Ops) ReleaseLaunch(_ context.Context, launchID string) (LaunchState, error) {
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	delete(o.launches, launchID)
	return LaunchState{LaunchID: launchID, Conflicts: []protocol.SaveKey{}}, nil
}

// releaseKeys ends the wait for the Saves keys in every launch: their
// Conflict was decided (Resolve) or postponed (Later). A launch left with
// no Save to wait for is released. Called with mu held, or alone.
func (o *Ops) releaseKeys(keys ...protocol.SaveKey) {
	if len(keys) == 0 {
		return
	}
	o.launchMu.Lock()
	defer o.launchMu.Unlock()
	for id, l := range o.launches {
		l.keys = slices.DeleteFunc(l.keys, func(k protocol.SaveKey) bool { return slices.Contains(keys, k) })
		if len(l.keys) == 0 {
			delete(o.launches, id)
		}
	}
}

// appPresent reports whether the application read the launches less than
// AppPresence before now. Called with launchMu held.
func (o *Ops) appPresent(now time.Duration) bool {
	return o.appSeenOK && now >= o.appSeen && now-o.appSeen <= AppPresence
}

// pruneLaunches drops the launches that wait no more: no Save left, the
// application gone, or the wait longer than LaunchDecisionTimeout. Called
// with launchMu held.
func (o *Ops) pruneLaunches(now time.Duration) {
	present := o.appPresent(now)
	for id, l := range o.launches {
		if len(l.keys) == 0 || !present || now < l.created || now-l.created > LaunchDecisionTimeout {
			delete(o.launches, id)
		}
	}
}

func stateOfLaunch(l *launch) LaunchState {
	return LaunchState{LaunchID: l.id, Waiting: true, Conflicts: slices.Clone(l.keys)}
}

// newLaunchID returns 16 random bytes in hex.
func newLaunchID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
