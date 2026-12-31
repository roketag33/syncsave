package daemon_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/client/servicetest"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Synthetic ROMs of story 3.5: invented bytes, padded to romhash.MinBytes
// so that they are hashed.
var (
	retroROM   = retroTestROM("invented SNES game, USA release")
	retroROM2  = retroTestROM("another invented SNES game")
	retroROM3  = retroTestROM("a third invented SNES game")
	retroROMN6 = retroTestROM("invented N64 game")
)

// retroTestROM returns an invented ROM: text, then padding up to
// romhash.MinBytes past the text.
func retroTestROM(text string) []byte {
	return append([]byte(text), make([]byte, romhash.MinBytes)...)
}

// retroHash is the game id of a SNES ROM.
func retroHash(rom []byte) string { return romhash.Sum(romhash.RuleSNES, rom) }

// retroKey is the key of the Save of a SNES ROM.
func retroKey(rom []byte) protocol.SaveKey {
	return protocol.SaveKey{System: "snes", TitleID: retroHash(rom), FormatFamily: "retroarch-snes9x", Slot: "battery"}
}

func retroWrite(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

// retroRoot is the root of RetroArch under the APPDATA of the fixture
// ({APPDATA}/RetroArch, a default location of the catalogue).
func (f *fixture) retroRoot() string { return filepath.Join(f.appdata, "RetroArch") }

// retroDir is the folder of the saves of a core, saves sorted by core.
func (f *fixture) retroDir(core string) string { return filepath.Join(f.retroRoot(), "saves", core) }

// retroROMs puts ROMs in a content folder that retroarch.cfg names.
func (f *fixture) retroROMs(roms map[string][]byte) {
	f.t.Helper()
	dir := filepath.Join(f.appdata, "Roms")
	for name, rom := range roms {
		retroWrite(f.t, filepath.Join(dir, name), rom)
	}
	retroWrite(f.t, filepath.Join(f.retroRoot(), "retroarch.cfg"), []byte("rgui_browser_directory = \""+dir+"\"\n"))
}

// retroPlay writes a save file of a core, as RetroArch does.
func (f *fixture) retroPlay(core, file string, content []byte) {
	f.t.Helper()
	retroWrite(f.t, filepath.Join(f.retroDir(core), file), content)
}

func (f *fixture) retroRead(core, file string) []byte {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.retroDir(core), file))
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

// fileVersion is the id of the Version that holds content as save.srm, and
// nothing else.
func fileVersion(t *testing.T, content []byte) string {
	t.Helper()
	dir := t.TempDir()
	retroWrite(t, filepath.Join(dir, version.FileName), content)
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

// noFileLeftovers checks that no sibling of a write is left in a folder of
// save files.
func noFileLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".syncsave-") {
			t.Errorf("leftover of a write: %s", e.Name())
		}
	}
}

// retroPair enrols two Devices of the Player whose RetroArch holds the same
// ROM under two names, with the same save, and synchronises both.
func retroPair(t *testing.T) (a, b *fixture, svc *servicetest.Service) {
	t.Helper()
	svc = servicetest.New(t)
	a = newFixture(t)
	a.retroROMs(map[string][]byte{"Invented Game (USA).sfc": retroROM})
	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("start"))
	a.enroll(svc)
	a.scan()
	b = newFixture(t)
	b.retroROMs(map[string][]byte{"jeu.sfc": retroROM})
	b.retroPlay("Snes9x", "jeu.srm", []byte("start"))
	b.retroPlay("Snes9x", "jeu.state", []byte("a save state, never sent"))
	b.enrollToken(svc, servicetest.Token2)
	b.scan()
	k := "retroarch-snes9x/" + retroHash(retroROM)
	if it := a.sync()[k]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	if it := b.sync()[k]; it.State != daemon.StateUpToDate || it.Written {
		t.Fatalf("second Device: %+v", it)
	}
	return a, b, svc
}

// E03-REQ-39, E03-REQ-43, E03-REQ-44: the same ROM under two names on two
// Devices is one Save, whose key is the hash of the ROM; the progress of
// one is written into the file of the other, under its own name; the
// Version holds save.srm only, never the ROM.
func TestRetroArchSameROMUnderTwoNames(t *testing.T) {
	a, b, svc := retroPair(t)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	if svc.Puts() != 1 {
		t.Fatalf("%d archives, want 1: the second Device holds the same Version", svc.Puts())
	}
	start := fileVersion(t, []byte("start"))
	if head, ok := svc.Head(retroKey(retroROM)); !ok || head != start {
		t.Fatalf("Head of %+v = %q, want the Version of save.srm alone %s", retroKey(retroROM), head, start)
	}

	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("progress after the boss"))
	it := a.sync()[k]
	want := fileVersion(t, []byte("progress after the boss"))
	if !sent(it) || it.VersionID != want || it.Key != retroKey(retroROM) {
		t.Fatalf("first Device: %+v, want %s sent", it, want)
	}
	stateFile := b.retroRead("Snes9x", "jeu.state")
	got := b.sync()[k]
	if !got.Written || got.State != daemon.StateUpToDate || got.VersionID != want {
		t.Fatalf("second Device: %+v, want written", got)
	}
	if s := b.retroRead("Snes9x", "jeu.srm"); string(s) != "progress after the boss" {
		t.Errorf("jeu.srm = %q", s)
	}
	if _, err := os.Stat(filepath.Join(b.retroDir("Snes9x"), "Invented Game (USA).srm")); err == nil {
		t.Error("the file of the other Device's name was created")
	}
	if s := b.retroRead("Snes9x", "jeu.state"); !bytes.Equal(s, stateFile) {
		t.Error("the save state next to the save changed")
	}
	noFileLeftovers(t, b.retroDir("Snes9x"))
	bb := b.binding("retroarch-snes9x", retroHash(retroROM))
	if bb.BaseVersionID == nil || *bb.BaseVersionID != want || len(bb.Vault) != 1 || !strings.Contains(bb.Vault[0], strings.TrimPrefix(start, "sha256:")) {
		t.Errorf("second Device: base %v, vault %v", bb.BaseVersionID, bb.Vault)
	}
	if svc.Puts() != 2 {
		t.Errorf("%d archives, want 2", svc.Puts())
	}
	// The Game is identified by its ROM, to confirm only for its name.
	g := b.games()[retroHash(retroROM)]
	if g.Level != "rom_hash" || g.Held || g.Key == nil || *g.Key != retroKey(retroROM) {
		t.Errorf("game of the second Device: %+v", g)
	}
}

// E03-REQ-41, INV-1: a save whose ROM is not found is held: neither bound
// nor sent, until the player confirms it; the name of its file is proposed.
// Confirmed, it goes under its reference read from its name.
func TestRetroArchWithoutROMIsHeld(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.retroPlay("Snes9x", "Lost Game (Japan).srm", []byte("progress"))
	f.enroll(svc)
	f.scan()
	items := f.sync()
	if len(items) != 0 || svc.Puts() != 0 || svc.Commits() != 0 {
		t.Fatalf("a held save was synchronised: %+v, %d archives", items, svc.Puts())
	}
	if hasBinding(f.state(), "retroarch-snes9x", "lost-game-japan") {
		t.Fatal("a held save is bound")
	}
	g := f.games()["lost-game-japan"]
	if !g.Held || g.Status != daemon.GameToConfirm || g.Level != "proposed" || g.Key != nil ||
		g.Name != "Lost Game" || g.NameSource != "device" || g.Message != nil {
		t.Fatalf("game without its ROM: %+v", g)
	}
	f.confirmGame(daemon.GameRequest{Ref: "lost-game-japan", Name: "Lost Game"})
	k := "retroarch-snes9x/lost-game-japan"
	if it := f.sync()[k]; !sent(it) || it.Key.TitleID != "lost-game-japan" || it.Key.System != "snes" {
		t.Errorf("confirmed save without its ROM: %+v", it)
	}
}

// E03-REQ-45, AD-10: a save of a core no Adapter names goes to the generic
// Adapter and stays held, even confirmed: its format is unknown. The
// generic Adapter hashes no ROM, even one its playlist names.
func TestRetroArchUnknownCoreIsHeld(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	rom := filepath.Join(f.appdata, "Roms", "Other.z64")
	retroWrite(t, rom, retroROMN6)
	pl, err := json.Marshal(map[string]any{"version": "1.5", "items": []any{
		map[string]any{
			"path": rom, "label": "Other",
			"core_path": filepath.Join(f.retroRoot(), "cores", "invented_n64_libretro.dll"),
			"core_name": "Nintendo - Nintendo 64 (Invented N64)",
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	retroWrite(t, filepath.Join(f.retroRoot(), "playlists", "Nintendo 64.lpl"), pl)
	f.retroPlay("Invented N64", "Other.srm", []byte("n64 progress"))
	// A save directly in saves, its ROM in the content folder, without a
	// playlist entry: its core is unknown as well.
	f.retroROMs(map[string][]byte{"Flat Game.sfc": retroROM})
	retroWrite(t, filepath.Join(f.retroRoot(), "saves", "Flat Game.srm"), []byte("flat progress"))
	f.enroll(svc)
	f.scan()
	ref := "other"
	check := func(when string) {
		t.Helper()
		games := f.games()
		g, ok := games[ref]
		if !ok || g.System != "retroarch" || !g.Held || g.Status != daemon.GameToConfirm || g.Key != nil ||
			g.Message == nil || g.Message.Key != daemon.MessageUnknownCore || g.Message.Args["ref"] != ref {
			t.Errorf("%s: game of an unknown core: %+v", when, g)
		}
		flat, ok := games["flat-game"]
		if !ok || flat.System != "retroarch" || !flat.Held || flat.Status != daemon.GameToConfirm ||
			flat.Message == nil || flat.Message.Key != daemon.MessageUnknownCore || flat.Message.Args["ref"] != "flat-game" {
			t.Errorf("%s: flat save without a playlist entry: %+v", when, flat)
		}
		if items := f.sync(); len(items) != 0 || svc.Puts() != 0 {
			t.Errorf("%s: a save of an unknown core was synchronised: %+v", when, items)
		}
	}
	check("before confirmation")
	f.confirmGame(daemon.GameRequest{Ref: ref, Name: "Invented N64 game"})
	check("confirmed")
}

// E03-REQ-44: the save file goes and comes back byte for byte, whatever
// its format: raw SRAM, RZIP or Zstandard compressed by RetroArch. (The family
// of Snes9x is also the one of emulators that read no compressed file.)
func TestRetroArchRoundTripKeepsBytes(t *testing.T) {
	raw := make([]byte, 512)
	for i := range raw {
		raw[i] = byte(i)
	}
	formats := map[string][]byte{
		"raw":  raw,
		"rzip": append([]byte("#RZIPv\x01#"), raw[:64]...),
		"zstd": append([]byte{0x28, 0xB5, 0x2F, 0xFD}, raw[100:180]...),
	}
	roms := map[string][]byte{"raw": retroROM, "rzip": retroROM2, "zstd": retroROM3}
	svc := servicetest.New(t)
	a, b := newFixture(t), newFixture(t)
	a.retroROMs(map[string][]byte{"raw.md": retroROM, "rzip.md": retroROM2, "zstd.md": retroROM3})
	b.retroROMs(map[string][]byte{"Raw Game.gen": retroROM, "Rzip Game.gen": retroROM2, "Zstd Game.gen": retroROM3})
	names := map[string]string{"raw": "Raw Game", "rzip": "Rzip Game", "zstd": "Zstd Game"}
	for f := range formats {
		a.retroPlay("Genesis Plus GX", f+".srm", []byte("start "+f))
		b.retroPlay("Genesis Plus GX", names[f]+".srm", []byte("start "+f))
	}
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	a.sync()
	b.sync()
	for f, content := range formats {
		a.retroPlay("Genesis Plus GX", f+".srm", content)
	}
	a.sync()
	items := b.sync()
	for f, content := range formats {
		k := "retroarch-genesis-plus-gx/" + retroHash(roms[f])
		if it := items[k]; !it.Written || it.VersionID != fileVersion(t, content) {
			t.Errorf("%s: %+v", f, it)
		}
		if got := b.retroRead("Genesis Plus GX", names[f]+".srm"); !bytes.Equal(got, content) {
			t.Errorf("%s: %d bytes written, want the %d bytes sent", f, len(got), len(content))
		}
	}
}

// E02-REQ-32, AD-10: Snes9x and bsnes are declared compatible: the same
// game on both is one Save, the progress of one is written into the other;
// without the group, bsnes is never synchronised with Snes9x.
func TestRetroArchCompatibleCores(t *testing.T) {
	setup := func(cat *adapters.Catalog) (*fixture, *servicetest.Service) {
		t.Helper()
		svc := servicetest.New(t)
		f := newFixtureWith(t, cat)
		f.retroROMs(map[string][]byte{"Invented Game (USA).sfc": retroROM})
		f.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("start"))
		f.retroPlay("bsnes", "Invented Game (USA).srm", []byte("start"))
		f.enroll(svc)
		f.scan()
		return f, svc
	}
	hash := retroHash(retroROM)
	f, svc := setup(nil)
	for k, it := range f.sync() {
		if it.State != daemon.StateUpToDate || it.Key != retroKey(retroROM) {
			t.Errorf("compatible %s: %+v", k, it)
		}
	}
	if svc.Puts() != 1 {
		t.Errorf("%d archives, want 1 (one Save)", svc.Puts())
	}
	f.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("snes9x progress"))
	if it := f.finish("retroarch-snes9x")["retroarch-bsnes/"+hash]; !it.Written {
		t.Errorf("bsnes not written: %+v", it)
	}
	if got := f.retroRead("bsnes", "Invented Game (USA).srm"); string(got) != "snes9x progress" {
		t.Errorf("bsnes holds %q", got)
	}

	c, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	c.CompatibleFormatFamilies = nil
	g, _ := setup(c)
	g.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("snes9x only"))
	items := g.sync()
	if it := items["retroarch-snes9x/"+hash]; !sent(it) {
		t.Errorf("snes9x: %+v", it)
	}
	if it := items["retroarch-bsnes/"+hash]; it.State != daemon.StateFailed || it.Cause != daemon.CauseFamilyIncompatible || it.Written {
		t.Errorf("bsnes: %+v", it)
	}
	if got := g.retroRead("bsnes", "Invented Game (USA).srm"); string(got) != "start" {
		t.Errorf("bsnes holds %q", got)
	}
}

// E03-REQ-47: EmuDeck links the saves folder elsewhere; the write happens
// behind the link, which stays a link.
func TestRetroArchWriteKeepsTheLink(t *testing.T) {
	svc := servicetest.New(t)
	a := newFixture(t)
	a.retroROMs(map[string][]byte{"Invented Game (USA).sfc": retroROM})
	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("start"))
	b := newFixture(t)
	b.retroROMs(map[string][]byte{"jeu.sfc": retroROM})
	target := filepath.Join(b.appdata, "Emulation", "saves", "retroarch", "saves")
	retroWrite(t, filepath.Join(target, "Snes9x", "jeu.srm"), []byte("start"))
	link := filepath.Join(b.retroRoot(), "saves")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	a.sync()
	b.sync()
	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("progress"))
	a.sync()
	if it := b.sync()["retroarch-snes9x/"+retroHash(retroROM)]; !it.Written {
		t.Fatalf("second Device: %+v", it)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the saves folder is no longer a link: %v, %v", info, err)
	}
	if got, err := os.ReadFile(filepath.Join(target, "Snes9x", "jeu.srm")); err != nil || string(got) != "progress" {
		t.Errorf("target of the link holds %q, %v", got, err)
	}
	noFileLeftovers(t, filepath.Join(target, "Snes9x"))
}

// INV-3: a crash during a write leaves the save file moved aside
// (.syncsave-old-<file>-<hex>) and the file absent, which detection alone
// would no longer see; the next sync puts it back in place, sends nothing
// and leaves no sibling.
func TestRetroArchRecoversAFileMovedAside(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.retroROMs(map[string][]byte{"jeu.sfc": retroROM})
	f.retroPlay("Snes9x", "jeu.srm", []byte("progress"))
	f.enroll(svc)
	f.scan()
	k := "retroarch-snes9x/" + retroHash(retroROM)
	if it := f.sync()[k]; !sent(it) {
		t.Fatalf("first sync: %+v", it)
	}
	dir := f.retroDir("Snes9x")
	if err := os.Rename(filepath.Join(dir, "jeu.srm"), filepath.Join(dir, ".syncsave-old-jeu.srm-0a1b2c3d")); err != nil {
		t.Fatal(err)
	}
	it := f.sync()[k]
	if it.State != daemon.StateUpToDate || it.Written || it.VersionID != fileVersion(t, []byte("progress")) {
		t.Errorf("after the crash: %+v", it)
	}
	if got := f.retroRead("Snes9x", "jeu.srm"); string(got) != "progress" {
		t.Errorf("jeu.srm = %q", got)
	}
	noFileLeftovers(t, dir)
	if svc.Puts() != 1 {
		t.Errorf("%d archives, want 1", svc.Puts())
	}
}

// INV-3, INV-4: a local change not sent is never replaced; both Versions
// are kept in a Conflict.
func TestRetroArchNoOverwriteOfALocalChange(t *testing.T) {
	a, b, svc := retroPair(t)
	k := "retroarch-snes9x/" + retroHash(retroROM)
	a.retroPlay("Snes9x", "Invented Game (USA).srm", []byte("first Device progress"))
	if it := a.sync()[k]; !sent(it) {
		t.Fatalf("first Device: %+v", it)
	}
	b.retroPlay("Snes9x", "jeu.srm", []byte("second Device progress"))
	it := b.sync()[k]
	if it.Written || it.State != daemon.StateConflict {
		t.Errorf("second Device: %+v, want a conflict without a write", it)
	}
	if got := b.retroRead("Snes9x", "jeu.srm"); string(got) != "second Device progress" {
		t.Errorf("jeu.srm = %q: the local change was replaced", got)
	}
	if cs := svc.Conflicts(retroKey(retroROM)); len(cs) != 1 {
		t.Errorf("Service conflicts %+v", cs)
	}
}

// E03-REQ-42: two files of the same name whose ROMs differ (two regions,
// two dumps) are two Saves: nothing goes from one to the other.
func TestRetroArchSameNameDifferentROMs(t *testing.T) {
	svc := servicetest.New(t)
	a, b := newFixture(t), newFixture(t)
	a.retroROMs(map[string][]byte{"jeu.sfc": retroROM})
	b.retroROMs(map[string][]byte{"jeu.sfc": retroROM2})
	a.retroPlay("Snes9x", "jeu.srm", []byte("first Device"))
	b.retroPlay("Snes9x", "jeu.srm", []byte("second Device"))
	a.enroll(svc)
	b.enrollToken(svc, servicetest.Token2)
	if it := a.sync()["retroarch-snes9x/"+retroHash(retroROM)]; !sent(it) {
		t.Errorf("first Device: %+v", it)
	}
	if it := b.sync()["retroarch-snes9x/"+retroHash(retroROM2)]; !sent(it) {
		t.Errorf("second Device: %+v", it)
	}
	a.retroPlay("Snes9x", "jeu.srm", []byte("first Device again"))
	a.sync()
	b.sync()
	if got := b.retroRead("Snes9x", "jeu.srm"); string(got) != "second Device" {
		t.Errorf("second Device jeu.srm = %q", got)
	}
	if svc.Puts() != 3 {
		t.Errorf("%d archives, want 3", svc.Puts())
	}
}

// Follow-up review of story 3.5: two save files of one ROM under two names
// on one Device are both kept by detection, and both held by the Daemon:
// neither replaces the other, nothing is sent, and the player is told to
// keep only one.
func TestRetroArchDuplicateFilesAreHeld(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.retroROMs(map[string][]byte{"Jeu (USA).sfc": retroROM, "jeu.sfc": retroROM})
	f.retroPlay("Snes9x", "Jeu (USA).srm", []byte("first file"))
	f.retroPlay("Snes9x", "jeu.srm", []byte("second file"))
	f.enroll(svc)
	f.scan()
	if items := f.sync(); len(items) != 0 || svc.Puts() != 0 || svc.Commits() != 0 {
		t.Fatalf("duplicate save files were synchronised: %+v, %d archives", items, svc.Puts())
	}
	hash := retroHash(retroROM)
	if hasBinding(f.state(), "retroarch-snes9x", hash) {
		t.Fatal("a duplicate save file is bound")
	}
	g, ok := f.games()[hash]
	if !ok || !g.Held || g.Status != daemon.GameToConfirm ||
		g.Message == nil || g.Message.Key != daemon.MessageDuplicateSave || g.Message.Args["ref"] != hash {
		t.Fatalf("game of duplicate save files: %+v", g)
	}
	if a, b := f.retroRead("Snes9x", "Jeu (USA).srm"), f.retroRead("Snes9x", "jeu.srm"); string(a) != "first file" || string(b) != "second file" {
		t.Errorf("a duplicate save file changed: %q, %q", a, b)
	}
	// One file left: it is synchronised.
	if err := os.Remove(filepath.Join(f.retroDir("Snes9x"), "Jeu (USA).srm")); err != nil {
		t.Fatal(err)
	}
	if it := f.sync()["retroarch-snes9x/"+hash]; !sent(it) || it.VersionID != fileVersion(t, []byte("second file")) {
		t.Errorf("the save file left: %+v", it)
	}
}

// Follow-up review of story 3.5: a save confirmed by its name, whose ROM is
// found since, follows the Game of its ROM and keeps its base (the Binding
// under its name moves to the key of the hash); the ROM removed again, the
// save keeps the hash the Daemon recorded for it.
func TestRetroArchROMFoundAfterConfirmation(t *testing.T) {
	svc := servicetest.New(t)
	f := newFixture(t)
	f.retroPlay("Snes9x", "Lost Game (Japan).srm", []byte("progress"))
	f.enroll(svc)
	f.scan()
	f.confirmGame(daemon.GameRequest{Ref: "lost-game-japan", Name: "Lost Game"})
	v1 := fileVersion(t, []byte("progress"))
	if it := f.sync()["retroarch-snes9x/lost-game-japan"]; !sent(it) || it.VersionID != v1 {
		t.Fatalf("confirmed save: %+v", it)
	}

	f.retroROMs(map[string][]byte{"Lost Game (Japan).sfc": retroROM})
	hash := retroHash(retroROM)
	g, ok := f.games()[hash]
	if !ok || g.Level != "rom_hash" || g.Message == nil || g.Message.Key != daemon.MessageROMFound ||
		g.Message.Args["ref"] != "lost-game-japan" || g.Message.Args["gameid"] != "lost-game-japan" {
		t.Fatalf("game of the ROM found: %+v", g)
	}
	f.sync()
	st := f.state()
	if hasBinding(st, "retroarch-snes9x", "lost-game-japan") {
		t.Error("the Binding under the confirmed name stayed")
	}
	if b := f.binding("retroarch-snes9x", hash); b.BaseVersionID == nil || *b.BaseVersionID != v1 {
		t.Errorf("Binding of the hash: base %v, want %s", b.BaseVersionID, v1)
	}

	// The ROM removed (a memory card taken out): the save keeps its key.
	if err := os.RemoveAll(filepath.Join(f.appdata, "Roms")); err != nil {
		t.Fatal(err)
	}
	f.retroPlay("Snes9x", "Lost Game (Japan).srm", []byte("more progress"))
	if it := f.sync()["retroarch-snes9x/"+hash]; !sent(it) || it.VersionID != fileVersion(t, []byte("more progress")) {
		t.Errorf("save whose ROM is gone: %+v", it)
	}
	if hasBinding(f.state(), "retroarch-snes9x", "lost-game-japan") {
		t.Error("the save went back to its name")
	}
}
