package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/protocol"
)

// What the mark shown over a running game needs (E04, asked by the user on
// 2027-01-01): which programs are emulators, what to say during the game, and
// the sending of the last save at once. SyncSave never saves in place of the
// game: it only sends what the player saved there.

const (
	// playSilence is how long the player plays without saving before the mark
	// says so. It is time played, counted on the monotonic clock between two
	// looks, never a date (INV-16).
	playSilence = 45 * time.Minute
	// playStep bounds what one look adds: a PC that slept played nothing.
	playStep = time.Minute
	// playNoticeFor is how long a save sent is news.
	playNoticeFor = time.Minute
)

// Kinds of PlayNotice.
const (
	PlayNoticeSent    = "sent"
	PlayNoticeSilence = "silence"
)

// Outcomes of SendPlayed.
const (
	// PlaySent: what the player saved is at the Service.
	PlaySent = "sent"
	// PlayNothing: nothing was saved in the game since the last sending.
	PlayNothing = "nothing"
	// PlayOffline: it leaves when the network is back.
	PlayOffline = "offline"
	// PlayLater: it leaves by itself in a while.
	PlayLater = "later"
	// PlayAttention: it waits for the player, in the application.
	PlayAttention = "attention"
)

// PlayExecutor serves the mark over the game. It stands apart from Executor,
// as LaunchExecutor: an executor without it answers 404 not_found.
type PlayExecutor interface {
	// PlayState gives what the mark shows, without the disk nor a synchronisation
	// in progress.
	PlayState(ctx context.Context) (PlayResult, error)
	// SendPlayed sends at once what the player saved in the games that run.
	SendPlayed(ctx context.Context) (PlaySentResult, error)
}

var _ PlayExecutor = (*Ops)(nil)

// PlayResult is the answer of GET /v1/play.
type PlayResult struct {
	// Processes are the executables of the emulators of the catalogue on this
	// system, in lower case.
	Processes []string `json:"processes"`
	// Notice is what to say now, absent most of the time.
	Notice *PlayNotice `json:"notice,omitempty"`
}

// PlayNotice is said once: another one has another ID.
type PlayNotice struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// PlaySentResult is the answer of POST /v1/play/send.
type PlaySentResult struct {
	Outcome string `json:"outcome"`
}

// playNews is the notice in force, read without mu.
type playNews struct {
	mu     sync.Mutex
	prefix string
	n      int
	now    *PlayNotice
	since  time.Duration
}

func (p *playNews) say(kind string, now time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prefix == "" {
		// A Daemon started again must not give the ids of the one before.
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		p.prefix = hex.EncodeToString(b)
	}
	p.n++
	p.now, p.since = &PlayNotice{ID: fmt.Sprintf("%s-%d", p.prefix, p.n), Kind: kind}, now
}

// forget drops the notice of kind: it is no longer true.
func (p *playNews) forget(kind string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now != nil && p.now.Kind == kind {
		p.now = nil
	}
}

func (p *playNews) get(now time.Duration) *PlayNotice {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now == nil || p.now.Kind == PlayNoticeSent && now-p.since >= playNoticeFor {
		return nil
	}
	n := *p.now
	return &n
}

// playing is the game in progress, from the start of an emulator to the end of
// the last one.
type playing struct {
	// looked are the emulators whose saves were looked at: a save that appears
	// there later was made in the game.
	looked map[string]bool
	last   time.Duration
	silent time.Duration
	// sure: the folders were read again before saying that nothing was saved.
	sure     bool
	reminded bool
	// told: the player knows that what they save in this game leaves.
	told bool
}

// marksGames reports whether this device shows the mark over the game.
func (o *Ops) marksGames() bool { return o.cfg.GOOS == "windows" && o.isDesktop() }

// playLookedAt keeps the time played without a save. saved: a save of a running
// emulator changed since the last look; watched: one of them has a save this
// device knows. Called with mu held, at each look.
func (o *Ops) playLookedAt(now time.Duration, saved, watched bool) {
	if !o.marksGames() {
		return
	}
	if len(o.running) == 0 {
		o.play = nil
		o.playNews.forget(PlayNoticeSilence)
		return
	}
	p := o.play
	for id := range o.running {
		if p == nil || !p.looked[id] {
			p, saved = &playing{looked: map[string]bool{}, last: now}, false
			o.playNews.forget(PlayNoticeSilence)
			break
		}
	}
	o.play = p
	clear(p.looked)
	for id := range o.running {
		p.looked[id] = true
	}
	p.silent += min(now-p.last, playStep)
	p.last = now
	if saved {
		p.silent, p.sure, p.reminded = 0, false, false
		o.playNews.forget(PlayNoticeSilence)
	}
	if watched && p.silent >= playSilence && p.sure && !p.reminded {
		p.reminded = true
		o.playNews.say(PlayNoticeSilence, now)
	}
}

// playUnsure reports, once per silence, that the folders must be read again
// before saying that nothing was saved: the first save of a game this device
// does not know yet shows only then. Called with mu held.
func (o *Ops) playUnsure() bool {
	p := o.play
	if p == nil || p.sure || p.silent < playSilence {
		return false
	}
	p.sure = true
	return true
}

// playTold says, once per game, that what the player saves leaves by itself.
func (o *Ops) playTold(res SyncResult, ids []string) {
	if o.play == nil || o.play.told || !playSent(res, ids) {
		return
	}
	o.play.told = true
	o.playNews.say(PlayNoticeSent, o.cfg.Clock.Now())
}

func playSent(res SyncResult, ids []string) bool {
	return slices.ContainsFunc(res.Items, func(it SyncItem) bool {
		return slices.Contains(ids, it.Adapter) && it.Action == ActionUpload && it.State == StateUpToDate
	})
}

// PlayState gives what the mark over the game shows. It takes neither mu, which a
// synchronisation holds, nor the disk: it is read every few seconds.
func (o *Ops) PlayState(context.Context) (PlayResult, error) {
	res := PlayResult{Processes: []string{}}
	if !o.isDesktop() {
		return res, nil
	}
	if cat := o.catView.Load(); cat != nil {
		for _, a := range cat.Adapters {
			for _, name := range a.Processes[o.cfg.GOOS] {
				res.Processes = append(res.Processes, strings.ToLower(name))
			}
		}
	}
	slices.Sort(res.Processes)
	res.Processes = slices.Compact(res.Processes)
	if o.marksGames() {
		res.Notice = o.playNews.get(o.cfg.Clock.Now())
	}
	return res, nil
}

// SendPlayed is the shortcut of the player: what they saved in the games that
// run leaves now, without the wait of savedInGame. Nothing is written under a
// running emulator, as always.
func (o *Ops) SendPlayed(ctx context.Context) (PlaySentResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	set, err := o.cfg.Processes()
	if err != nil {
		return PlaySentResult{}, err
	}
	var ids []string
	for id := range runningAdapters(o.cat, o.cfg.GOOS, set) {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return PlaySentResult{Outcome: PlayNothing}, nil
	}
	slices.Sort(ids)
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return PlaySentResult{}, err
	}
	// What changed since the last sending: a failure of another save is not the
	// answer to this request.
	changed := map[bindingKey]bool{}
	for _, b := range st.Bindings {
		if p := o.played[keyOf(b)]; p != nil && b.At != nil && o.glance(b.At) != p.told {
			changed[keyOf(b)] = true
		}
	}
	// The player asked: this session is not an unattended one (OKR-3).
	if err := o.markManualSessions(); err != nil {
		return PlaySentResult{}, err
	}
	now := o.cfg.Clock.Now()
	res, err := o.run(ctx, ids, modePlaying, now)
	if err != nil {
		return PlaySentResult{}, err
	}
	out := o.playOutcome(res, ids, changed)
	if out == PlaySent {
		if o.playSent == nil {
			o.playSent = map[string]time.Duration{}
		}
		for _, id := range ids {
			if playSent(res, []string{id}) {
				o.playSent[id] = now
			}
		}
		if o.play != nil {
			// The answer to the shortcut says it already.
			o.play.told = true
		}
	}
	return PlaySentResult{Outcome: out}, nil
}

// playOutcome sums up a run of the adapters ids for the player.
func (o *Ops) playOutcome(res SyncResult, ids []string, changed map[bindingKey]bool) string {
	if playSent(res, ids) {
		return PlaySent
	}
	out := PlayNothing
	for _, it := range res.Items {
		if !slices.Contains(ids, it.Adapter) {
			continue
		}
		mine := changed[bindingKey{it.Adapter, it.ProfileID, it.Key.TitleID}] || it.Action == ActionUpload || it.Action == ActionConflict
		switch {
		case protocol.IsLicenceRefusal(it.Cause), mine && (it.State == StateConflict || it.State == StateFailed):
			return PlayAttention
		case it.State == StateUploadPending && o.offline:
			out = PlayOffline
		case it.State == StateUploadPending, it.State == StateLocalChanges && it.Cause == CauseUnstable:
			if out == PlayNothing {
				out = PlayLater
			}
		}
	}
	return out
}

// runningAdapters are the adapters of cat one of whose processes is in set.
func runningAdapters(cat *adapters.Catalog, goos string, set map[string]bool) map[string]bool {
	running := map[string]bool{}
	for _, a := range cat.Adapters {
		for _, n := range a.Processes[goos] {
			if procs.Has(set, n) {
				running[a.ID] = true
			}
		}
	}
	return running
}
