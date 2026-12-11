package daemon_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/client/console"
)

// Story 6.3, E06-REQ-62: opening ECR-46 and its help on the save state,
// through the application of the console on the Daemon of a muOS console,
// changes no file of muOS nor of RetroArch: the help only explains.
func TestSettingsAndHelpLeaveTheMuOSTreeAlone(t *testing.T) {
	_, handheld, save, _ := muosPair(t)
	rootfs := save
	for range 7 { // jeu.srm, Snes9x, file, save, MUOS, mmc, mnt
		rootfs = filepath.Dir(rootfs)
	}
	cfgPath := filepath.Join(rootfs, "mnt", "mmc", "MUOS", "retroarch", "retroarch.cfg")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("savestate_auto_load = \"true\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, rootfs)

	cat, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg := console.Config{Server: "https://saves.example.net", ButtonLayout: console.LayoutNintendo, Lang: "en"}
	var api console.API = handheld.ops
	app := console.NewApp(api, cat, cfg, console.SystemClock(), func() bool { return true })
	app.SetSettings(console.SettingsIn(t.TempDir()))
	ctx := context.Background()
	app.Start(ctx)
	m := app.Press(ctx, console.ButtonNorth)
	if m.Screen != console.ScreenSettings {
		t.Fatalf("screen %v, want ECR-46", m.Screen)
	}
	console.Render(cat, m)
	for range 4 { // language, layout, simple press, account, help
		m = app.Press(ctx, console.ButtonDown)
	}
	m = app.Press(ctx, console.ButtonEast)
	if m.Screen != console.ScreenHelp {
		t.Fatalf("screen %v, want the help on the save state", m.Screen)
	}
	console.Render(cat, m)
	m = app.Press(ctx, console.ButtonSouth)
	console.Render(cat, m)

	sameTree(t, before, snapshot(t, rootfs))
}
