//go:build updatetest && linux

package updatetest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/roketag33/syncsave/internal/core/releasesign"
)

// deckPlugin is a folder laid out as Decky installs the plugin, and the
// Python of the repository run on it, as the backend of the plugin does.
type deckPlugin struct{ dir string }

// newDeckPlugin ships binary under version, with the unit of the Steam Deck.
func newDeckPlugin(t *testing.T, version, binary string) deckPlugin {
	t.Helper()
	p := deckPlugin{dir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(p.dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(p.dir, "bin", "syncsave"), binary, 0o755)
	copyFile(t, filepath.Join(p.dir, "bin", "syncsave.service"), filepath.Join("..", "steamos", "syncsave.service"), 0o644)
	if err := os.WriteFile(filepath.Join(p.dir, "package.json"), fmt.Appendf(nil, "{\"version\": %q}", version), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// python evaluates one expression of the backend and returns its answer.
func (p deckPlugin) python(t *testing.T, expression string) any {
	t.Helper()
	modules, err := filepath.Abs(filepath.Join("..", "..", "apps", "decky", "py_modules"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-c", "import json, logging, os, sys\n"+
		"from syncsave_decky import setup, update\n"+
		"logging.basicConfig(level=logging.INFO)\n"+
		"home, plugin = os.path.expanduser('~'), sys.argv[1]\n"+
		"print(json.dumps("+expression+"))\n", p.dir)
	cmd.Env = append(os.Environ(), "PYTHONPATH="+modules, "PYTHONDONTWRITEBYTECODE=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	t.Logf("%s: %s%s", expression, out, stderr.String())
	if err != nil {
		t.Fatal(err)
	}
	var answer any
	if err := json.Unmarshal(out, &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

// load is what the plugin does each time Decky loads it.
func (p deckPlugin) load(t *testing.T, want string) {
	t.Helper()
	if got := p.python(t, "setup.ensure_daemon(home, plugin)"); got != want {
		t.Fatalf("the load of the plugin gives %v, want %s", got, want)
	}
}

// ask calls the operation of the panel and wants its state and its code.
func (p deckPlugin) ask(t *testing.T, expression, state, code string) map[string]any {
	t.Helper()
	answer, _ := p.python(t, expression).(map[string]any)
	result, _ := answer["result"].(map[string]any)
	got, _ := result["code"].(string)
	if answer["ok"] != true || result["state"] != state || got != code {
		t.Fatalf("%s: %v, want state %s and code %q", expression, answer, state, code)
	}
	return result
}

// TestSteamDeck, story 5.4: the Daemon the Decky plugin installed goes from N
// to N+1 from the panel, then by a newer plugin installed over the old one;
// an older plugin changes nothing, and a Daemon that does not start gives
// way to the one that worked. The state and the saves stay as they were.
func TestSteamDeck(t *testing.T) {
	current, next := versions(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	pkg := t.TempDir()
	command(t, "tar", "-xzf", input(t, "UPDATE_DAEMON_ARCHIVE"), "-C", pkg, "--strip-components=1")
	oldBinary, newBinary := filepath.Join(pkg, "syncsave"), publishedFile(t, releasesign.KindDaemon)
	bin := filepath.Join(home, ".local", "bin", "syncsave")

	s := startService(t)
	d := newDevice(t, s, oldBinary, filepath.Join(home, ".local", "state", "syncsave"))
	t.Cleanup(func() {
		out, _ := exec.Command("journalctl", "--user", "-u", "syncsave.service", "--no-pager", "-n", "80").CombinedOutput()
		t.Logf("journal of the Daemon:\n%s", out)
		_ = exec.Command("systemctl", "--user", "disable", "--now", "syncsave.service").Run()
	})
	inPlace := func(when, binary, version string) {
		t.Helper()
		d.waitDaemon(t, version, 60*time.Second)
		if digest(t, bin) != digest(t, binary) {
			t.Fatalf("%s: the installed Daemon is not version %s", when, version)
		}
		left, _ := filepath.Glob(bin + ".*")
		if len(left) != 0 {
			t.Fatalf("%s: files left behind: %v", when, left)
		}
	}

	// The first plugin installs its Daemon.
	first := newDeckPlugin(t, current, oldBinary)
	first.load(t, "installed")
	inPlace("first plugin", oldBinary, current)
	d.sync(t)
	before := d.durable(t)

	// From the panel: a forged manifest is refused, the signed one installed.
	const check, apply = "update.check(home, plugin)", "update.apply(home)"
	s.publish(t, func(env []byte) []byte { return forge(t, env, next) })
	first.ask(t, apply, "refused", releasesign.CodeInvalidSignature)
	inPlace("forged manifest", oldBinary, current)
	s.publish(t, nil)
	res := first.ask(t, check, "available", "")
	if res["available_version"] != next || res["plugin_version"] != current || res["download_url"] != s.URL+"/download" {
		t.Fatalf("check: %v", res)
	}
	if res = first.ask(t, apply, "installed", ""); res["restarted"] != true || res["current_version"] != next {
		t.Fatalf("apply: %v", res)
	}
	inPlace("update from the panel", newBinary, next)
	d.unchanged(t, before, "update from the panel")

	// The plugin is still the old one: it never brings its Daemon back.
	first.load(t, "running")
	inPlace("older plugin", newBinary, next)

	// The other way: N runs, and the player installs the plugin N+1.
	goBack := func() {
		t.Helper()
		command(t, "systemctl", "--user", "stop", "syncsave.service")
		if err := os.Remove(bin); err != nil {
			t.Fatal(err)
		}
		copyFile(t, bin, oldBinary, 0o755)
		command(t, "systemctl", "--user", "start", "syncsave.service")
		d.waitDaemon(t, current, 60*time.Second)
	}
	goBack()
	newDeckPlugin(t, next, newBinary).load(t, "upgraded")
	inPlace("newer plugin", newBinary, next)
	d.unchanged(t, before, "newer plugin")

	// A Daemon that says its version, then stops at once.
	goBack()
	broken := filepath.Join(t.TempDir(), "syncsave")
	script := "#!/bin/sh\nif [ \"$1\" = version ]; then echo 'syncsave/99.0.0 (linux/amd64)'; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(broken, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	plugin := newDeckPlugin(t, "99.0.0", broken)
	plugin.load(t, "rolled_back")
	inPlace("Daemon that does not start", oldBinary, current)
	plugin.load(t, "running")
	d.unchanged(t, before, "Daemon that does not start")

	first.ask(t, apply, "installed", "")
	inPlace("update after the return", newBinary, next)
	if got := command(t, bin, "version"); !strings.HasPrefix(got, "syncsave/"+next+" ") {
		t.Fatalf("the installed Daemon says %q", got)
	}
	d.worksAfter(t)
}
