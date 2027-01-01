//go:build updatetest && (windows || darwin)

package updatetest

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// E04, "Play" in the shelf: the real application, its real window and an
// emulator with a window of its own, driven with the keyboard as a player does.

const (
	// backWithin is how soon the window is wanted once the emulator closed.
	backWithin = 5 * time.Second
	// costOver is how long the processor time of the application is measured,
	// several looks at the Daemon long.
	costOver = 90 * time.Second
	// costMore is what a game may add to it: the noise of two looks.
	costMore = 150 * time.Millisecond
)

// desk is what each system knows of its screen.
type desk interface {
	// windows counts the visible windows of SyncSave, views its web views.
	windows() (int, error)
	views() (int, error)
	// rests tells whether a window that never showed goes by itself: macOS holds
	// the page of a hidden window still, and it never asks to.
	rests() bool
	// inFront is nil when SyncSave, or the emulator of this name, has the front.
	inFront(emulator string) error
	// cpu is the processor time the application used so far.
	cpu() time.Duration
	// enter presses Enter, in the window in front.
	enter()
	// openWindow opens SyncSave, as its icon does.
	openWindow()
	// run starts an emulator as a player does, and close closes it.
	run(emulator string)
	close(emulator string)
	picture(name string)
}

func (d *Device) playing(t *testing.T, want bool) {
	t.Helper()
	waitFor(t, fmt.Sprintf("playing: %v", want), time.Minute, func() error {
		res, err := d.call(http.MethodGet, "/v1/launches")
		if err == nil && (res["playing"] == true) != want {
			err = fmt.Errorf("the Daemon says %v", res)
		}
		return err
	})
}

// version is the version of the save the Service has, as this device knows it.
func (d *Device) version(t *testing.T) string {
	t.Helper()
	bindings, _ := d.durable(t).state["bindings"].([]any)
	if len(bindings) == 1 {
		if b, _ := bindings[0].(map[string]any); b["base_version_id"] != nil {
			return fmt.Sprint(b["base_version_id"])
		}
	}
	t.Fatalf("no save sent: %v", bindings)
	return ""
}

// press presses Enter until the emulator is in front, and returns how many times.
func press(t *testing.T, k desk, most int) int {
	t.Helper()
	for n := 1; n <= most; n++ {
		k.enter()
		for range 12 {
			time.Sleep(250 * time.Millisecond)
			if k.inFront("eden") == nil {
				return n
			}
		}
	}
	k.picture("play-failed")
	t.Fatalf("no emulator in front after %d presses of Enter: %v", most, k.inFront("eden"))
	return 0
}

func noWindow(t *testing.T, k desk, within time.Duration) {
	t.Helper()
	waitFor(t, "no window of SyncSave", within, func() error {
		n, err := k.windows()
		if err == nil && n != 0 {
			err = fmt.Errorf("%d windows", n)
		}
		return err
	})
}

func atRestNow(t *testing.T, k desk) {
	t.Helper()
	noWindow(t, k, 10*time.Second)
	waitFor(t, "no web view", 3*time.Minute, func() error {
		n, err := k.views()
		if err == nil && n != 0 {
			err = fmt.Errorf("%d web views", n)
		}
		return err
	})
}

func cost(k desk) time.Duration {
	before := k.cpu()
	time.Sleep(costOver)
	return k.cpu() - before
}

func comesBack(t *testing.T, k desk) {
	t.Helper()
	start := time.Now()
	waitFor(t, "the window of SyncSave, in front", 30*time.Second, func() error {
		if n, err := k.windows(); err != nil || n == 0 {
			return errors.Join(errors.New("no window"), err)
		}
		return k.inFront("")
	})
	took := time.Since(start)
	t.Logf("the window came back in front %s after the emulator closed", took.Round(10*time.Millisecond))
	if took > backWithin {
		t.Errorf("it took more than %s", backWithin)
	}
}

// playTest: d is enrolled, and the application runs without a window.
func playTest(t *testing.T, d *Device, k desk, inGame func()) {
	t.Helper()
	// The player opens the emulator once: SyncSave learns where it is.
	k.run("eden")
	d.playing(t, true)
	k.close("eden")
	d.playing(t, false)
	d.sync(t)

	if k.rests() {
		atRestNow(t, k)
	}
	rest := cost(k)

	k.openWindow()
	waitFor(t, "the window", time.Minute, func() error { return k.inFront("") })
	time.Sleep(6 * time.Second)
	k.picture("play-1-who")
	// Who plays, the game, "Play".
	presses := press(t, k, 6)
	t.Logf("the emulator is in front after %d presses of Enter", presses)
	noWindow(t, k, 5*time.Second)
	k.picture("play-2-game")
	if err := k.inFront("eden"); err != nil {
		t.Fatalf("once the window went: %v", err)
	}
	if inGame != nil {
		inGame()
	}
	atRestNow(t, k)
	d.playing(t, true)
	game := cost(k)
	t.Logf("processor time of the application over %s: %s at rest, %s during the game", costOver, rest, game)
	if game > rest+costMore {
		t.Errorf("the game costs more than the rest")
	}
	if err := k.inFront("eden"); err != nil {
		t.Fatalf("after a while: %v", err)
	}

	// The player saves in the game, then ends it.
	sent := d.version(t)
	d.play(t)
	time.Sleep(3 * time.Second)
	k.close("eden")
	comesBack(t, k)
	start := time.Now()
	waitFor(t, "the last save sent", 30*time.Second, func() error {
		if d.version(t) == sent {
			return errors.New("the Service has the one before")
		}
		return nil
	})
	t.Logf("its save is at the Service %s later", time.Since(start).Round(100*time.Millisecond))
	time.Sleep(5 * time.Second)
	k.picture("play-3-back")
	// The game, "Play": nobody was asked who plays.
	if again := press(t, k, 6); again != 2 {
		t.Errorf("%d presses of Enter to play again, want 2 (%d at first)", again, presses)
	}
	noWindow(t, k, 5*time.Second)

	// Another emulator runs: the window does not come over it. The web view is
	// still there, this time.
	k.run("melonDS")
	d.playing(t, true)
	k.close("eden")
	for range 100 {
		if n, err := k.windows(); err != nil || n != 0 {
			t.Fatalf("the window came over another emulator: %d, %v", n, err)
		}
		time.Sleep(250 * time.Millisecond)
	}
	k.close("melonDS")
	d.playing(t, false)
	time.Sleep(5 * time.Second)
	if n, err := k.windows(); err != nil || n != 0 {
		t.Fatalf("the window came back for a game it did not open: %d, %v", n, err)
	}
}
