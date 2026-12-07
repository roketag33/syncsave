package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunUsage(t *testing.T) {
	cases := []struct {
		args       []string
		code       int
		stdoutHas  string
		stderrHas  string
		stdoutNone bool
	}{
		{args: []string{"help"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin", "help"}, code: 0, stdoutHas: "admin migrate"},
		{args: []string{"admin", "drop-everything"}, code: 2, stderrHas: "unknown admin command", stdoutNone: true},
		{args: []string{"nope"}, code: 2, stderrHas: "unknown command", stdoutNone: true},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%v: exit code %d, want %d", c.args, code, c.code)
		}
		if c.stdoutHas != "" && !strings.Contains(stdout.String(), c.stdoutHas) {
			t.Errorf("%v: stdout %q lacks %q", c.args, stdout.String(), c.stdoutHas)
		}
		if c.stderrHas != "" && !strings.Contains(stderr.String(), c.stderrHas) {
			t.Errorf("%v: stderr %q lacks %q", c.args, stderr.String(), c.stderrHas)
		}
		if c.stdoutNone && stdout.Len() > 0 {
			t.Errorf("%v: unexpected stdout %q", c.args, stdout.String())
		}
	}
}

func TestServeAndMigrateNeedTheDatabaseURL(t *testing.T) {
	t.Setenv("SYNCSAVE_DATABASE_URL", "")
	t.Setenv("SYNCSAVE_DATABASE_URL_FILE", "")
	for _, args := range [][]string{nil, {"serve"}, {"admin", "migrate"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 {
			t.Errorf("%v: exit code %d, want 1", args, code)
		}
		// The Service writes its JSON logs on standard output (AD-21).
		if !strings.Contains(stdout.String(), `"level":"ERROR"`) || !strings.Contains(stdout.String(), "SYNCSAVE_DATABASE_URL") {
			t.Errorf("%v: expected a JSON error naming the variable on stdout, got %q", args, stdout.String())
		}
	}
}

func TestHealthURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/healthz",
		"[::]:8080":      "http://127.0.0.1:8080/healthz",
		"127.0.0.1:8081": "http://127.0.0.1:8081/healthz",
		"[::1]:8082":     "http://[::1]:8082/healthz",
	}
	for addr, want := range cases {
		got, err := healthURL(addr)
		if err != nil || got != want {
			t.Errorf("healthURL(%q) = %q, %v; want %q", addr, got, err, want)
		}
	}
	if _, err := healthURL("no-port"); err == nil {
		t.Error("healthURL(no-port): expected an error")
	}
}
