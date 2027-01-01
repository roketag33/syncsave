package adapters

import (
	"slices"
	"strings"
	"testing"
)

// The embedded catalogue allows only the source whose terms allow an
// application; a catalogue that carries sources asks a Daemon that reads them.
func TestCoverSources(t *testing.T) {
	c, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.CoverSources, []string{"gametdb"}) {
		t.Errorf("%q", c.CoverSources)
	}
	sch := compileSchema(t)
	for name, c := range map[string]struct {
		v  any
		ok bool
	}{
		"none": {[]any{}, true}, "one unknown": {[]any{"some-site"}, true},
		"an address": {[]any{"https://example.net"}, false}, "twice": {[]any{"gametdb", "gametdb"}, false}, "a text": {"gametdb", false},
	} {
		raw := mutate(t, func(m map[string]any) { m["cover_sources"] = c.v })
		if _, err := Parse(raw); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if err := validateAgainstSchema(t, sch, raw); (err == nil) != c.ok {
			t.Errorf("%s: schema: %v", name, err)
		}
	}
	old, err := Parse(mutate(t, func(m map[string]any) { m["min_daemon_version"] = "0.4.0" }))
	if err != nil {
		t.Fatal(err)
	}
	if err := old.CheckFeaturesDaemon(); err == nil || !strings.Contains(err.Error(), "cover_sources") {
		t.Errorf("at 0.4.0: %v", err)
	}
	old.CoverSources = nil
	if err := old.CheckFeaturesDaemon(); err != nil {
		t.Errorf("at 0.4.0 without sources: %v", err)
	}
}
