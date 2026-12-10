package daemon_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/steamtest"
)

// Story 5.1: the Steam Deck in game mode. A Linux device whose HOME is a
// temporary folder holds Dolphin as a Flatpak and a synthetic Steam tree;
// nothing touches the real Steam folder of the player.

const deckGCI = "dolphin-gc/GALE01"

// newDeck returns a Linux fixture whose HOME holds the Flatpak Dolphin with
// one GameCube save, and the shortcuts of steamtest.
func newDeck(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	f := newFixture(t)
	f.goos = "linux"
	f.getenv = func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}
	f.vars = map[string]string{"HOME": home}
	f.reopen()
	deckWrite(t, f, []byte("gci of an invented game"))
	steamtest.WriteShortcuts(t, home, "123", steamtest.DolphinFlatpak, steamtest.RetroArchEmuDeck, steamtest.Browser)
	return f
}

// deckGCIPath is the GameCube save of the Flatpak Dolphin of the Deck.
func deckGCIPath(f *fixture) string {
	return filepath.Join(f.vars["HOME"], ".var", "app", "org.DolphinEmu.dolphin-emu", "data", "dolphin-emu",
		"GC", "USA", "Card A", "01-GALE-synthetic.gci")
}

func deckWrite(t *testing.T, f *fixture, content []byte) {
	t.Helper()
	retroWrite(t, deckGCIPath(f), content)
}

// enrolledDeck is a Deck enrolled with a fake Service, its save sent once.
func enrolledDeck(t *testing.T) (*fixture, *servicetest.Service) {
	t.Helper()
	svc := servicetest.New(t)
	f := newDeck(t)
	f.enroll(svc)
	f.scan()
	if it := f.sync()[deckGCI]; !sent(it) {
		t.Fatalf("first sync of the Deck: %+v", it)
	}
	return f, svc
}

// deckKey is the save key of the GameCube save of the Deck.
func deckKey(f *fixture) protocol.SaveKey {
	f.t.Helper()
	for _, s := range f.status().Saves {
		for _, b := range s.Bindings {
			if b.Adapter == "dolphin-gc" && s.Key.TitleID == "GALE01" {
				return s.Key
			}
		}
	}
	f.t.Fatal("no save of dolphin-gc/GALE01")
	return protocol.SaveKey{}
}

func (f *fixture) resolveShortcut(gameID string) daemon.ShortcutResult {
	f.t.Helper()
	res, err := f.ops.ResolveShortcut(context.Background(), gameID)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// E05-REQ-10, E05-REQ-12: the Dolphin Flatpak shortcut links to the three
// Adapters of Dolphin under the name dolphin-emu, the RetroArch shortcut of
// EmuDeck to the alias retroarch, the browser to nothing; prepare and finish
// take each name.
func TestE05ShortcutLinks(t *testing.T) {
	f := newDeck(t)
	d := f.resolveShortcut(steamtest.GameID(steamtest.DolphinFlatpak))
	if !d.Linked || d.Name != "dolphin-emu" || d.Adapter != "" ||
		!slices.Equal(d.Adapters, []string{"dolphin-gc", "dolphin-gc-card", "dolphin-wii"}) ||
		d.GameID != steamtest.GameID(steamtest.DolphinFlatpak) {
		t.Errorf("Dolphin shortcut: %+v", d)
	}
	r := f.resolveShortcut(steamtest.GameID(steamtest.RetroArchEmuDeck))
	if !r.Linked || r.Name != "retroarch" || len(r.Adapters) < 2 {
		t.Errorf("RetroArch shortcut: %+v", r)
	}
	b := f.resolveShortcut(steamtest.GameID(steamtest.Browser))
	if b.Linked || b.Name != "" || b.Adapters == nil || len(b.Adapters) != 0 {
		t.Errorf("browser shortcut: %+v", b)
	}
	if u := f.resolveShortcut("42"); u.Linked {
		t.Errorf("unknown shortcut: %+v", u)
	}
	for _, bad := range []string{"", "dolphin", "-1", "18446744073709551616"} {
		if _, err := f.ops.ResolveShortcut(context.Background(), bad); codeOf(err) != daemon.CodeInvalidRequest {
			t.Errorf("game id %q: %v, want invalid_request", bad, err)
		}
	}
	// The names of a shortcut are names prepare and finish know.
	for _, name := range []string{d.Name, r.Name} {
		if _, err := f.ops.Prepare(context.Background(), name); codeOf(err) == daemon.CodeUnknownAdapter {
			t.Errorf("prepare %q: %v", name, err)
		}
	}

	// Outside Linux, nothing is linked.
	w := newFixture(t)
	if res := w.resolveShortcut(steamtest.GameID(steamtest.DolphinFlatpak)); res.Linked {
		t.Errorf("Windows: %+v", res)
	}
}

// E05-REQ-10: a shortcuts.vdf that cannot be read links nothing, and the
// log of it names no path.
func TestE05ShortcutUnreadable(t *testing.T) {
	f := newDeck(t)
	var logs bytes.Buffer
	f.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	f.reopen()
	vdf := filepath.Join(f.vars["HOME"], ".steam", "steam", "userdata", "123", "config", "shortcuts.vdf")
	if err := os.WriteFile(vdf, []byte{0x00, 's', 'h'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := f.resolveShortcut(steamtest.GameID(steamtest.DolphinFlatpak)); res.Linked {
		t.Errorf("unreadable file: %+v", res)
	}
	if !strings.Contains(logs.String(), "could not be read") || strings.Contains(logs.String(), f.vars["HOME"]) ||
		strings.Contains(logs.String(), "shortcuts.vdf") {
		t.Errorf("log %q", logs.String())
	}
}

// E05-REQ-27 (OKR-3): prepare then finish of the name dolphin-emu open and
// close one session, under that name, counted without intervention.
func TestE05SessionCountedOnDolphinEmu(t *testing.T) {
	f, _ := enrolledDeck(t)
	if it := f.prepare("dolphin-emu")[deckGCI]; it.State != daemon.StateUpToDate {
		t.Fatalf("prepare: %+v", it)
	}
	if open := f.state().OpenSessions; len(open) != 1 || open["dolphin-emu"] != state.FetchOK {
		t.Fatalf("open sessions %v, want one for dolphin-emu", open)
	}
	f.clock.advance(time.Minute)
	deckWrite(t, f, []byte("progress on the Deck"))
	if it := f.finish("dolphin-emu")[deckGCI]; !sent(it) {
		t.Fatalf("finish: %+v", it)
	}
	ss := f.status().Sessions
	if len(ss) != 1 || ss[0].Adapter != "dolphin-emu" || ss[0].Fetch != state.FetchOK || ss[0].Upload != state.UploadSent ||
		!ss[0].Unattended || ss[0].DurationMS == nil || *ss[0].DurationMS < 60_000 {
		t.Errorf("sessions %+v, want one unattended session of dolphin-emu", ss)
	}
	if st := f.state(); len(st.OpenSessions) != 0 || len(st.ClosedSessions) != 0 {
		t.Errorf("open %v, closed %v after the finish", st.OpenSessions, st.ClosedSessions)
	}
}

// E05-REQ-23: the Daemon sees Dolphin close and sends the Version; the
// finish of the plugin that follows sends nothing more, and the game counts
// one session.
func TestE05FinishAfterTheLoopSentNothingMore(t *testing.T) {
	f, svc := enrolledDeck(t)
	f.prepare("dolphin-emu")
	f.tick() // the first tick knows no previous list
	f.procs.set("dolphin-emu")
	f.tick()
	if st := f.state(); len(st.OpenSessions) != 1 {
		t.Fatalf("the start of Dolphin opened other sessions: %v", st.OpenSessions)
	}
	deckWrite(t, f, []byte("progress on the Deck"))
	puts := svc.Puts()
	f.procs.set()
	f.tick()
	if svc.Puts() != puts+1 {
		t.Fatalf("puts %d, want %d: the loop did not send the Version", svc.Puts(), puts+1)
	}
	head, _ := svc.Head(deckKey(f))
	if it := f.finish("dolphin-emu")[deckGCI]; it.State != daemon.StateUpToDate || it.Action == daemon.ActionUpload {
		t.Errorf("finish after the loop: %+v", it)
	}
	if svc.Puts() != puts+1 || len(svc.Versions(deckKey(f))) != 2 {
		t.Errorf("puts %d, versions %v: the finish sent another Version", svc.Puts(), svc.Versions(deckKey(f)))
	}
	if h, _ := svc.Head(deckKey(f)); h != head {
		t.Errorf("head moved from %s to %s", head, h)
	}
	ss := f.state().Sessions
	if len(ss) != 1 || ss[0].Adapter != "dolphin-emu" || ss[0].Upload != state.UploadSent {
		t.Errorf("sessions %+v, want one of dolphin-emu", ss)
	}
	if st := f.state(); len(st.OpenSessions) != 0 || len(st.ClosedSessions) != 0 {
		t.Errorf("open %v, closed %v", st.OpenSessions, st.ClosedSessions)
	}
}

// E05-REQ-23, E05-REQ-27: the key of the session of the alias retroarch is
// also the id of the generic Adapter of RetroArch; the loop sees RetroArch
// close and closes that one session with every core, then the finish of
// the alias sends nothing more and counts no second session.
func TestE05RetroArchAliasClosedByTheLoopCountsOnce(t *testing.T) {
	_, console, save, svc := muosPair(t)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	console.prepare("retroarch")
	console.tick() // the first tick knows no previous list
	console.procs.set("retroarch")
	console.tick()
	// Followup review: the close is marked at the last tick that saw
	// RetroArch run, so a tick a minute later, while it still runs, makes
	// the session last that minute.
	console.clock.advance(time.Minute)
	console.tick()
	retroWrite(t, save, []byte("progress of the console"))
	puts := svc.Puts()
	before := len(console.state().Sessions)
	console.procs.set()
	console.tick()
	if svc.Puts() != puts+1 {
		t.Fatalf("puts %d, want %d: the loop did not send the Version", svc.Puts(), puts+1)
	}
	if it := console.finish("retroarch")[k]; it.State != daemon.StateUpToDate || it.Action == daemon.ActionUpload {
		t.Errorf("finish after the loop: %+v", it)
	}
	if svc.Puts() != puts+1 {
		t.Errorf("puts %d: the finish sent another Version", svc.Puts())
	}
	st := console.state()
	added := st.Sessions[before:]
	if len(added) != 1 || added[0].Adapter != "retroarch" || added[0].DurationMS == nil || *added[0].DurationMS < 60_000 {
		t.Errorf("sessions %+v, want one of retroarch lasting 1 min at least", added)
	}
	if len(st.OpenSessions) != 0 || len(st.ClosedSessions) != 0 {
		t.Errorf("open %v, closed %v", st.OpenSessions, st.ClosedSessions)
	}
}

// E05-REQ-28 (OKR-4, INV-16): the Deck sleeps between the exit and the
// acceptance by the Service: the delay is interrupted, never completed by
// the system time. Without a sleep, it is measured.
func TestE05SleepInterruptsTheUploadDelay(t *testing.T) {
	f, svc := enrolledDeck(t)
	f.sleepClock = &fakeClock{}
	f.reopen()

	svc.Down()
	deckWrite(t, f, []byte("progress before the sleep"))
	if it := f.finish("dolphin-emu")[deckGCI]; it.State != daemon.StateUploadPending {
		t.Fatalf("finish offline: %+v", it)
	}
	f.tick() // notes both clocks
	// 60 s more on the clock that counts the sleep.
	f.clock.advance(10 * time.Second)
	f.sleepClock.advance(70 * time.Second)
	svc.Up()
	// E05-REQ-26: the tick after the sleep catches up at once, without
	// waiting for the 30 s of the retry.
	f.tick()
	st := f.state()
	if len(st.Queue) != 0 {
		t.Fatalf("queue %+v after the wake-up tick", st.Queue)
	}
	if d := st.UploadDelays; len(d) != 1 || !d[0].Interrupted || d[0].DelayMS != 0 {
		t.Errorf("delays %+v, want one interrupted", d)
	}

	// Without a sleep the delay is measured.
	svc.Down()
	deckWrite(t, f, []byte("progress without a sleep"))
	f.finish("dolphin-emu")
	f.clock.advance(30 * time.Second)
	f.sleepClock.advance(30 * time.Second)
	svc.Up()
	f.tick()
	if d := f.state().UploadDelays; len(d) != 2 || d[1].Interrupted || d[1].DelayMS < 30_000 {
		t.Errorf("delays %+v, want a measured second one", d)
	}
}
