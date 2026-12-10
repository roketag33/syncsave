package e2e

// Verify of story 3.5 with the real Service: two Daemons of one Player, a
// Windows PC whose RetroArch sorts its saves by core and finds its ROM in
// the content folder of retroarch.cfg, and a Linux EmuDeck whose Flatpak
// RetroArch keeps its saves directly in a saves folder linked to
// Emulation/, its ROM named otherwise and found by a playlist. Synthetic
// ROMs and saves only.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// e2eROM is an invented SNES ROM: a few bytes, padded to romhash.MinBytes
// so that it is hashed.
var e2eROM = append([]byte("invented SNES game for the end-to-end test"), make([]byte, romhash.MinBytes)...)

func writeTestFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// oneFileVersion is the id of the Version that holds content as save.srm,
// and nothing else.
func oneFileVersion(t *testing.T, content []byte) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, version.FileName), content)
	m, err := version.Build(dir, []string{"**"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.ID()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func syncItem(t *testing.T, ops *daemon.Ops, key string) daemon.SyncItem {
	t.Helper()
	res, err := ops.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	it, ok := byKey(res)[key]
	if !ok {
		t.Fatalf("no item %s in %+v", key, res)
	}
	return it
}

// E03-REQ-37 to E03-REQ-47, INV-1, INV-2: the same ROM under two names on
// Windows and on an EmuDeck is one Save; the progress of each is written
// into the file of the other, behind the link of the EmuDeck, under its own
// name; no Version holds a ROM.
func TestE2ERetroArchAcrossWindowsAndEmuDeck(t *testing.T) {
	svc := startService(t)
	tokenA, player := svc.enroll(t, "", "PC")
	tokenB, _ := svc.enroll(t, player, "Deck")

	// The PC: {APPDATA}/RetroArch, saves sorted by core.
	appA := t.TempDir()
	romsA := filepath.Join(appA, "Roms")
	writeTestFile(t, filepath.Join(romsA, "snes", "Invented Game (USA).sfc"), e2eROM)
	rootA := filepath.Join(appA, "RetroArch")
	writeTestFile(t, filepath.Join(rootA, "retroarch.cfg"), []byte("rgui_browser_directory = \""+romsA+"\"\n"))
	fileA := filepath.Join(rootA, "saves", "Snes9x", "Invented Game (USA).srm")
	writeTestFile(t, fileA, []byte("start"))
	a := newDevice(t, svc, appA, "", tokenA)

	// The EmuDeck: Flatpak RetroArch, saves linked to Emulation/, the core
	// of the save read in a playlist.
	home := t.TempDir()
	rootB := filepath.Join(home, ".var", "app", "org.libretro.RetroArch", "config", "retroarch")
	rom := filepath.Join(home, "Emulation", "roms", "snes", "jeu.sfc")
	writeTestFile(t, rom, e2eROM)
	pl, err := json.Marshal(map[string]any{"version": "1.5", "items": []any{
		map[string]any{
			"path": rom, "label": "jeu",
			"core_path": filepath.Join(rootB, "cores", "snes9x_libretro.so"),
			"core_name": "Nintendo - SNES / SFC (Snes9x - Current)",
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(rootB, "playlists", "Nintendo - Super Nintendo Entertainment System.lpl"), pl)
	target := filepath.Join(home, "Emulation", "saves", "retroarch", "saves")
	writeTestFile(t, filepath.Join(target, "jeu.srm"), []byte("start"))
	link := filepath.Join(rootB, "saves")
	linked := os.Symlink(target, link) == nil
	if !linked {
		// Without symbolic links (Windows without the privilege), the
		// EmuDeck keeps its saves in place; the rest still runs.
		t.Log("symbolic links unavailable: the saves folder of the EmuDeck is a real folder")
		target = link
		writeTestFile(t, filepath.Join(target, "jeu.srm"), []byte("start"))
	}
	fileB := filepath.Join(target, "jeu.srm")
	dirB := filepath.Join(t.TempDir(), "SyncSave")
	clockB := &fakeClock{}
	opsB, err := daemon.New(daemon.Config{
		StateDir:  dirB,
		GOOS:      "linux",
		Getenv:    func(k string) string { return map[string]string{"HOME": home}[k] },
		Clock:     clockB,
		Processes: func() (map[string]bool, error) { return map[string]bool{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := opsB.Enroll(context.Background(), svc.url, tokenB); err != nil {
		t.Fatal(err)
	}

	hash := romhash.Sum(romhash.RuleSNES, e2eROM)
	key := protocol.SaveKey{System: "snes", TitleID: hash, FormatFamily: "retroarch-snes9x", Slot: "battery"}
	k := "retroarch-snes9x/" + hash
	start := oneFileVersion(t, []byte("start"))

	if it := syncItem(t, a.ops, k); it.Action != daemon.ActionUpload || it.State != daemon.StateUpToDate || it.VersionID != start || it.Key != key {
		t.Fatalf("first sync of the PC: %+v, want %s under %+v", it, start, key)
	}
	if it := syncItem(t, opsB, k); it.State != daemon.StateUpToDate || it.Written || it.Key != key {
		t.Fatalf("first sync of the EmuDeck: %+v", it)
	}

	// The PC plays: the EmuDeck gets the progress behind its link.
	writeTestFile(t, fileA, []byte("progress from the PC"))
	fromPC := oneFileVersion(t, []byte("progress from the PC"))
	if it := syncItem(t, a.ops, k); it.VersionID != fromPC || it.Head != fromPC {
		t.Fatalf("the PC did not send its progress: %+v", it)
	}
	if it := syncItem(t, opsB, k); !it.Written || it.VersionID != fromPC {
		t.Fatalf("the EmuDeck did not write the progress: %+v", it)
	}
	if got, err := os.ReadFile(fileB); err != nil || string(got) != "progress from the PC" {
		t.Errorf("jeu.srm of the EmuDeck = %q, %v", got, err)
	}
	if linked {
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("the saves folder of the EmuDeck is no longer a link: %v", err)
		}
	}

	// The EmuDeck plays: the PC gets it under its own name.
	writeTestFile(t, fileB, []byte("progress from the Deck"))
	fromDeck := oneFileVersion(t, []byte("progress from the Deck"))
	if it := syncItem(t, opsB, k); it.VersionID != fromDeck || it.Head != fromDeck {
		t.Fatalf("the EmuDeck did not send its progress: %+v", it)
	}
	if it := syncItem(t, a.ops, k); !it.Written || it.VersionID != fromDeck {
		t.Fatalf("the PC did not write the progress: %+v", it)
	}
	if got, err := os.ReadFile(fileA); err != nil || string(got) != "progress from the Deck" {
		t.Errorf("save file of the PC = %q, %v", got, err)
	}

	// INV-2: every Version the Service keeps holds save.srm alone: no ROM.
	for _, id := range []string{start, fromPC, fromDeck} {
		if !svc.blobExists(t, player, id) {
			t.Errorf("archive of %s missing", id)
		}
	}
	puts := 0
	for _, token := range []string{tokenA, tokenB} {
		for _, id := range []string{start, fromPC, fromDeck} {
			puts += len(svc.requests.of(token, http.MethodPut, "/v1/blobs/"+id))
		}
	}
	if puts != 3 {
		t.Errorf("%d archives sent, want 3", puts)
	}
	for _, dir := range []string{filepath.Dir(fileA), filepath.Dir(fileB)} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".syncsave-") {
				t.Errorf("leftover of a write in %s: %s", dir, e.Name())
			}
		}
	}
}
