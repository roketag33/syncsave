package buildinfo

import (
	"testing"
	"time"
)

// AD-16: the build time is a floor of the bounded wall clock; without a
// date set at build, it is the date of the source.
func TestBuildTime(t *testing.T) {
	later := time.Date(2027, 3, 4, 5, 6, 7, 0, time.UTC)
	cases := map[string]time.Time{
		"":                          sourceDate,
		"not a date":                sourceDate,
		"2027-03-04":                sourceDate,
		"1970-01-01T00:00:00Z":      sourceDate,
		"2027-03-04T05:06:07Z":      later,
		"2027-03-04T06:06:07+01:00": later,
	}
	for in, want := range cases {
		if got := buildTime(in); !got.Equal(want) {
			t.Errorf("buildTime(%q) = %v, want %v", in, got, want)
		}
	}
	if got := BuildTime(); got.Before(sourceDate) {
		t.Errorf("BuildTime() = %v, before the source date", got)
	}
}

func TestClient(t *testing.T) {
	if got, want := Client("linux", "amd64"), "syncsave/"+Version+" (linux/amd64)"; got != want {
		t.Errorf("Client = %q, want %q", got, want)
	}
}
