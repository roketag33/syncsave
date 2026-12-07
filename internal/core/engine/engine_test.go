package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/version"
)

func p(s string) *string { return &s }

// E02-REQ-23: the decision table on fixed cases.
func TestDecideFixedCases(t *testing.T) {
	a, b, c := p("sha256:a"), p("sha256:b"), p("sha256:c")
	cases := []struct {
		name              string
		base, local, head *string
		want              Action
	}{
		{"all equal", a, a, a, Nothing},
		{"local changed", a, b, a, Upload},
		{"head changed", a, a, b, Fetch},
		{"both changed, differently", a, b, c, Conflict},
		{"both changed, equally", a, b, b, Nothing},
		{"first upload", nil, a, nil, Upload},
		{"first meeting, same content", nil, a, a, Nothing},
		{"first meeting, other content", nil, a, b, Conflict},
		{"no local file, head moved", a, nil, b, Fetch},
		{"no local file, nothing anywhere", nil, nil, nil, Nothing},
		{"no local file, head is base", a, nil, a, Nothing},
		{"no local file, new save elsewhere", nil, nil, a, Fetch},
		{"local back to base, head elsewhere", a, a, c, Fetch},
	}
	for _, tc := range cases {
		if got := Decide(tc.base, tc.local, tc.head); got != tc.want {
			t.Errorf("%s: Decide = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// E02-REQ-23: an absent local Version is never sent.
func TestDecideNeverUploadsAnAbsence(t *testing.T) {
	a, b := p("sha256:a"), p("sha256:b")
	for _, base := range []*string{nil, a, b} {
		for _, head := range []*string{nil, a, b} {
			if got := Decide(base, nil, head); got == Upload || got == Conflict {
				t.Errorf("Decide(%v, nil, %v) = %v", base, head, got)
			}
		}
	}
}

// INV-3: a local Version that differs from the base is never fetched over,
// whatever the Head.
func TestNoOverwriteDecide(t *testing.T) {
	ids := []*string{nil, p("sha256:a"), p("sha256:b"), p("sha256:c")}
	for _, base := range ids {
		for _, local := range ids[1:] {
			if same(local, base) {
				continue
			}
			for _, head := range ids {
				if got := Decide(base, local, head); got == Fetch {
					t.Errorf("Decide(%v, %v, %v) = Fetch over a local change", base, local, head)
				}
			}
		}
	}
}

// INV-6, E02-REQ-23: file dates changed between two calls change no
// decision: the ids come from the content only.
func TestDecideIgnoresFileDates(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "save.bin")
	if err := os.WriteFile(file, []byte("progress"), 0o644); err != nil {
		t.Fatal(err)
	}
	idOf := func() *string {
		t.Helper()
		m, err := version.Build(dir, []string{"**"})
		if err != nil {
			t.Fatal(err)
		}
		id, err := m.ID()
		if err != nil {
			t.Fatal(err)
		}
		return &id
	}
	base := idOf()
	before := Decide(base, idOf(), base)
	for _, when := range []time.Time{time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().Add(48 * time.Hour)} {
		if err := os.Chtimes(file, when, when); err != nil {
			t.Fatal(err)
		}
		if got := Decide(base, idOf(), base); got != before || got != Nothing {
			t.Errorf("after a date change to %v: Decide = %v, want %v", when, got, Nothing)
		}
	}
}

func TestActionString(t *testing.T) {
	for a, want := range map[Action]string{Nothing: "nothing", Upload: "upload", Fetch: "fetch", Conflict: "conflict"} {
		if a.String() != want {
			t.Errorf("%d.String() = %q, want %q", a, a.String(), want)
		}
	}
}
