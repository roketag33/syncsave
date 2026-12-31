package daemon_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// A device that holds an earlier Version of the save, put there before SyncSave,
// goes on from it without a question; what it held is in the vault. A content
// the account never had still asks (INV-3, INV-4).
func TestAnEarlierVersionIsNoConflict(t *testing.T) {
	item := "eden/" + synthtest.TitleA
	for _, c := range []struct {
		name, mine string
		conflict   bool
	}{
		{"the first version", "one", false},
		{"the one before the last", "two", false},
		{"another progress", "mine", true},
	} {
		svc := servicetest.New(t)
		a, b := newFixture(t), newFixture(t)
		a.play("eden", synthtest.TitleA, "one")
		b.play("eden", synthtest.TitleA, c.mine)
		a.enroll(svc)
		for _, progress := range []string{"one", "two", "three"} {
			a.play("eden", synthtest.TitleA, progress)
			a.sync()
		}
		b.enrollToken(svc, servicetest.Token2)
		it := b.sync()[item]
		got := readFile(t, filepath.Join(b.dir("eden", synthtest.TitleA), "save.bin"))
		if c.conflict {
			if it.State != daemon.StateConflict || got != c.mine {
				t.Errorf("%s: %+v, the save holds %q", c.name, it, got)
			}
			continue
		}
		if it.State != daemon.StateUpToDate || !it.Written || got != "three" {
			t.Errorf("%s: %+v, the save holds %q", c.name, it, got)
		}
		if res, err := b.ops.Conflicts(context.Background()); err != nil || len(res.Conflicts) != 0 {
			t.Errorf("%s: conflicts %+v, %v", c.name, res.Conflicts, err)
		}
	}
}

// The account went back to an older version: the newer one a device holds does
// not come before it, and the player decides.
func TestALaterVersionStillAsks(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newFixture(t), newFixture(t)
	a.play("eden", synthtest.TitleA, "one")
	b.play("eden", synthtest.TitleA, "two")
	a.enroll(svc)
	first := a.sync()["eden/"+synthtest.TitleA].VersionID
	a.play("eden", synthtest.TitleA, "two")
	a.sync()
	a.restore("eden", synthtest.TitleA, first)
	b.enrollToken(svc, servicetest.Token2)
	if it := b.sync()["eden/"+synthtest.TitleA]; it.State != daemon.StateConflict || it.Written {
		t.Errorf("%+v", it)
	}
}
