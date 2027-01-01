package daemon_test

import (
	"os"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// The first time a player opens an emulator on a device of the account: the save
// of their game must be there when they open it again, at once. Seen on a Mac on
// 2027-01-01: 100 seconds.
func TestTheSaveComesAsTheFirstGameCloses(t *testing.T) {
	svc := servicetest.New(t)
	b := newFixture(t)
	b.melon()
	save := synthtest.NDSSave("made on the console")
	retroWrite(t, b.melonFile(), save)
	b.enrollToken(svc, servicetest.Token2)
	b.sync()

	f := newFixture(t)
	f.packaging = releasesign.KindDesktop
	f.reopen()
	f.enroll(svc)
	f.tick()
	f.procs.set("melonds.exe")
	f.tick()
	f.plays(time.Minute)
	// melonDS writes the game it opened in its settings as it closes.
	f.melon()
	f.procs.set()
	for waited := time.Duration(0); waited <= 3*time.Minute; waited += 5 * time.Second {
		f.tick()
		if got, err := os.ReadFile(f.melonFile()); err == nil {
			if string(got) != string(save) {
				t.Fatal("another content")
			}
			if waited > 5*time.Second {
				t.Errorf("the save came after %v", waited)
			}
			return
		}
		f.clock.advance(5 * time.Second)
	}
	t.Error("the save never came")
}
