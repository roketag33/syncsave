package daemon

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/procs"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/savefs"
	"github.com/roketag33/syncsave/internal/protocol"
)

var _ ShelfExecutor = (*Ops)(nil)

// openAgain is how long a program just opened counts as running, whatever the
// list of the processes says: a second press opens nothing, and nothing is
// written under it.
const openAgain = 15 * time.Second

// openedGame is the last game opened of a program.
type openedGame struct {
	req   OpenGameRequest
	res   OpenGameResult
	at    time.Duration
	ended <-chan struct{}
}

// recipes are the arguments that open one game, by Adapter. One is here only
// when the source of the emulator, read on 2027-01-01, shows that a game opened
// so goes through the same function as from the list of the emulator, with the
// same settings and the same user: its save is then the same one.
//
//   - melonDS: main.cpp, CLI.cpp and MainWindow::preloadROMs; the save is named
//     by EmuInstance::loadROM for both.
//   - mGBA: Window::argumentsPassed calls CoreManager::loadGame, as its menu.
//   - VisualBoyAdvance-M: wxvbam.cpp and panel.cpp give the file to the loading
//     that its menu uses (pending_load).
//   - DuckStation: QtHost::ParseCommandLineParametersAndInitializeConfig.
//   - Dolphin: UICommon/CommandLineParse.cpp, then BootParameters, as its list.
//   - PPSSPP: NativeInit boots the file in EmuScreen, as its list.
//   - Eden and Lichii: core/launch_params.cpp, then MainWindow::BootGame, which
//     asks for the user, or not, as from the list.
//   - Ryujinx (Ryubing): MainWindow.CheckLaunchState calls LoadApplication, as
//     the list; without --profile, the user is the last one.
//   - Azahar: GMainWindow reads the last argument, then BootGame.
//   - Cemu: LaunchSettings (-g), then MainWindow::FileLoad, as its list.
//   - RPCS3: main, then Emu.BootGame, as its list; without --user-id, the user is
//     the active one.
//   - RetroArch: -L and the content; the folder of the saves comes from its
//     settings and from the core (detect.Save.Core).
//
// Left out: PCSX2 and the memory card of Dolphin, whose save is a card of
// several games, and Citron, Sudachi, Suyu, yuzu and Citra, whose official
// source could not be read.
var recipes = map[string]func(detect.GameFile) []string{
	"melonds":     fileAlone,
	"mgba":        fileAlone,
	"ppsspp":      fileAlone,
	"ryujinx":     fileAlone,
	"azahar":      fileAlone,
	"vba-m":       fileAlone,
	"rpcs3":       fileAlone,
	"duckstation": func(g detect.GameFile) []string { return []string{"--", g.File} },
	"dolphin-gc":  func(g detect.GameFile) []string { return []string{"-e", g.File} },
	"dolphin-wii": func(g detect.GameFile) []string { return []string{"-e", g.File} },
	"eden":        func(g detect.GameFile) []string { return []string{"-g", g.File} },
	"lichii":      func(g detect.GameFile) []string { return []string{"-g", g.File} },
	"eglantine":   func(g detect.GameFile) []string { return []string{"-g", g.File} },
	"cemu":        func(g detect.GameFile) []string { return []string{"-g", g.File} },
}

func fileAlone(g detect.GameFile) []string { return []string{g.File} }

// openArgs are the arguments that open the game g, nil when none are proven.
// The path of a game is absolute: no name can pass for an option.
func openArgs(a *adapters.Adapter, g detect.GameFile) []string {
	if g.File == "" || !filepath.IsAbs(g.File) {
		return nil
	}
	if a.TranslationStrategy == adapters.StrategyRetroArchROM {
		if g.Core == "" {
			return nil
		}
		return []string{"-L", g.Core, g.File}
	}
	if recipe := recipes[a.ID]; recipe != nil {
		return recipe(g)
	}
	return nil
}

// otherProcesses are processes of the catalogue that show no list of games: they
// are not the ones to open.
var otherProcesses = []string{"mgba-sdl.exe", "mgba"}

func opensIn(a *adapters.Adapter, process, goos string) bool {
	return a.ID != "mgba" || goos == "darwin" || !slices.Contains(otherProcesses, strings.ToLower(process))
}

// learnLauncher records what starts the emulator a, which runs, and reports
// whether it is new.
func (o *Ops) learnLauncher(st *state.State, a *adapters.Adapter) bool {
	for _, name := range a.Processes[o.cfg.GOOS] {
		if !opensIn(a, name, o.cfg.GOOS) {
			continue
		}
		p := o.cfg.Program(name)
		if p == "" {
			continue
		}
		if st.Launchers[a.ID] == p {
			return false
		}
		if st.Launchers == nil {
			st.Launchers = map[string]string{}
		}
		st.Launchers[a.ID] = p
		return true
	}
	return false
}

// launcherOf returns what starts the emulator a: what this device saw run, else
// its executable beside the data it keeps there; "" when it is not known.
// direct tells that, started so, it uses the data this device follows: only then
// may it be told to open a game.
func (o *Ops) launcherOf(st *state.State, a *adapters.Adapter) (launcher string, direct bool) {
	root := o.shelf.roots[a.ID]
	if p := st.Launchers[a.ID]; p != "" {
		if id, ok := strings.CutPrefix(p, procs.FlatpakPrefix); ok {
			return p, strings.Contains(filepath.ToSlash(root)+"/", "/.var/app/"+id+"/")
		}
		if _, err := os.Stat(p); err == nil {
			return p, o.usesRoot(st, a, filepath.Dir(p), root)
		}
	}
	dirs := []string{st.Programs[a.ID]}
	for _, sub := range a.Portable {
		if sub == "." {
			dirs = append(dirs, root)
		} else if dir, ok := strings.CutSuffix(filepath.ToSlash(root), "/"+sub); ok {
			dirs = append(dirs, filepath.FromSlash(dir))
		}
	}
	for _, dir := range dirs {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		for _, name := range a.Processes[o.cfg.GOOS] {
			if opensIn(a, name, o.cfg.GOOS) {
				if p := o.programIn(dir, name); p != "" {
					return p, o.usesRoot(st, a, dir, root)
				}
			}
		}
	}
	return "", false
}

// usesRoot reports whether the emulator a, whose executable is in dir, keeps its
// data in root.
func (o *Ops) usesRoot(st *state.State, a *adapters.Adapter, dir, root string) bool {
	return root != "" && !strings.Contains(filepath.ToSlash(root), "/.var/app/") &&
		detect.SameFolder(o.cfg.FS, detect.RootBeside(a, dir, o.detectEnv(st)), root)
}

// programIn returns the program of the process name in the folder dir, "" when
// it is not there.
func (o *Ops) programIn(dir, name string) string {
	if o.cfg.GOOS != "darwin" {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && (o.cfg.GOOS == "windows" || info.Mode()&0o111 != 0) {
			return p
		}
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if app := filepath.Join(dir, e.Name()); strings.EqualFold(path.Ext(e.Name()), ".app") {
			if info, err := os.Stat(filepath.Join(app, "Contents", "MacOS", name)); err == nil && info.Mode().IsRegular() {
				return app
			}
		}
	}
	return ""
}

// justOpened reports whether OpenGame started the program a moment ago and did
// not see it end. Called with mu held.
func (o *Ops) justOpened(program string) bool {
	last, ok := o.opened[program]
	if !ok || o.cfg.Clock.Now()-last.at >= openAgain {
		return false
	}
	select {
	case <-last.ended: // never ready when nil
		return false
	default:
		return true
	}
}

// OpenGame puts a playthrough in place, as a change of the library then a
// prepare do, and opens its game. It decides nothing of its own on a save: what
// the prepare left in the folder tells whether the game may open.
func (o *Ops) OpenGame(ctx context.Context, req OpenGameRequest) (OpenGameResult, error) {
	o.openMu.Lock()
	defer o.openMu.Unlock()
	o.mu.Lock()
	defer o.mu.Unlock()
	a, ok := o.cat.Lookup(req.Adapter)
	if !ok {
		return OpenGameResult{}, o.unknownAdapter(req.Adapter)
	}
	res := func(outcome string) (OpenGameResult, error) {
		return OpenGameResult{Outcome: outcome, Emulator: a.Program()}, nil
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return OpenGameResult{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return OpenGameResult{}, err
	}
	key, _, err := o.saveKey(a.ID, req.TitleID)
	if err != nil {
		return OpenGameResult{}, err
	}
	b := o.bindingOf(st, a, key)
	if b == nil {
		return OpenGameResult{}, opErr(CodeUnknownGame, "no save of this device is the game %s", key.TitleID)
	}
	profile := profileOf(st)
	active := activePlaythrough(st.Library, profile, key)
	wanted := cmp.Or(req.Playthrough, active)
	lib := st.Library
	if lib == nil {
		lib = &protocol.Library{}
	}
	if !slices.ContainsFunc(o.playthroughs(st, lib, profile, a, key), func(p LibraryPlaythrough) bool { return p.ID == wanted }) {
		return OpenGameResult{}, opErr(protocol.CodeUnknownPlaythrough, "this game has no playthrough %q", wanted)
	}
	req = OpenGameRequest{Adapter: a.ID, TitleID: key.TitleID, Playthrough: wanted}
	if o.justOpened(a.Program()) {
		if last := o.opened[a.Program()]; last.req == req {
			return last.res, nil // pressed twice
		}
		return res(OpenEmulatorOpen)
	}
	if o.updateLeft("") {
		return res(OpenFailed)
	}
	running := o.isRunning(a)
	if running == nil {
		return res(OpenNoProgram)
	}
	switch on, err := running(); {
	case err != nil:
		return res(OpenFailed) // nothing tells that it is closed
	case on:
		return res(OpenEmulatorOpen)
	}
	if len(o.shelf.roots) == 0 {
		// The first pass of this process comes with the prepare below.
		o.shelf.read = false
	}
	if p, _ := o.launcherOf(st, a); p == "" && o.shelf.read {
		return res(OpenNoProgram)
	}
	postponed := false
	if sv := saveState(st, o.keyWith(a, b.TitleID, b.SlotID)); sv != nil {
		postponed = sv.Postponed
	}

	name, ids := a.ID, []string{a.ID}
	if group := processGroup(o.cat, o.cfg.GOOS, a.Processes[o.cfg.GOOS][0]); len(group) > 1 {
		// The Adapters of one program close together: one session (OKR-3).
		name, ids = executableName(a.Processes[o.cfg.GOOS][0]), nil
		for _, g := range group {
			ids = append(ids, g.ID)
		}
	}
	prepare := func() error {
		o.sessionName = groupName(name, ids)
		_, err := o.run(ctx, ids, modePrepare, o.cfg.Clock.Now())
		o.sessionName = ""
		if err == nil {
			st, err = state.Load(o.cfg.StateDir)
		}
		return err
	}
	opened := false
	defer func() {
		if !opened {
			o.dropSession(cmp.Or(groupName(name, ids), a.ID))
		}
	}()

	if wanted != active {
		// What the folder holds leaves first: the choice, which every device
		// follows, is not made before the folder can take it.
		if err := prepare(); err != nil {
			return OpenGameResult{}, err
		}
		b := o.bindingOf(st, a, key)
		if b == nil {
			return res(OpenFailed)
		}
		if b.SlotID != slotID(profile, wanted) {
			if outcome := o.stuck(st, a, b); outcome != "" {
				return res(outcome)
			}
		}
		lib, err := c.PutActive(ctx, protocol.ActivePlaythrough{ProfileID: profile, Key: key, PlaythroughID: wanted})
		err = keepLibrary(st, lib, err)
		if err := o.save(st); err != nil {
			return OpenGameResult{}, err
		}
		var oe *OpError
		if errors.As(err, &oe) && oe.Code == CodeServiceUnreachable {
			return res(OpenOffline)
		} else if err != nil {
			return OpenGameResult{}, err
		}
	}
	if err := prepare(); err != nil {
		return OpenGameResult{}, err
	}
	if b = o.bindingOf(st, a, key); b == nil {
		return res(OpenFailed)
	}
	if outcome := o.mayOpen(st, a, b, slotID(profile, wanted), wanted != active, postponed); outcome != "" {
		return res(outcome)
	}
	if err := ctx.Err(); err != nil {
		return OpenGameResult{}, err // nobody waits for the game any more
	}
	// The player may have opened the emulator meanwhile.
	if on, err := running(); err != nil {
		return res(OpenFailed)
	} else if on {
		return res(OpenEmulatorOpen)
	}
	launcher, direct := o.launcherOf(st, a)
	if launcher == "" {
		return res(OpenNoProgram)
	}
	var args []string
	if game := o.shelf.games[gameOf{a.ID, b.TitleID}]; direct && exists(o.cfg.FS, game.File) && (game.Core == "" || exists(o.cfg.FS, game.Core)) {
		args = openArgs(a, game)
	}
	out := OpenGameResult{Outcome: OpenedGame, Emulator: a.Program()}
	if args == nil {
		out.Outcome = OpenedEmulator
	}
	ended, err := o.cfg.Start(launcher, args)
	if err != nil {
		// The error names a path: it is not logged.
		o.cfg.Logger.Warn("the emulator could not be started", "adapter", a.ID)
		return res(OpenFailed)
	}
	if o.opened == nil {
		o.opened = map[string]openedGame{}
	}
	o.opened[a.Program()] = openedGame{req: req, res: out, at: o.cfg.Clock.Now(), ended: ended}
	opened = true
	return out, nil
}

func exists(fsys savefs.FS, p string) bool {
	if p == "" {
		return false
	}
	_, err := savefs.Or(fsys).Stat(p)
	return !errors.Is(err, fs.ErrNotExist) && err == nil
}

// bindingOf returns the Binding of an emulator for the game of key.
func (o *Ops) bindingOf(st *state.State, a *adapters.Adapter, key protocol.SaveKey) *state.Binding {
	for i := range st.Bindings {
		if b := &st.Bindings[i]; b.Adapter == a.ID && o.keyWith(a, b.TitleID, "") == key {
			return b
		}
	}
	return nil
}

// stuck tells why what the folder of b holds cannot give its place to another
// playthrough now, "" when it can (INV-3, INV-4).
func (o *Ops) stuck(st *state.State, a *adapters.Adapter, b *state.Binding) string {
	switch {
	case o.offline:
		return OpenOffline
	case b.State == StateConflict, inConflict(saveState(st, o.keyWith(a, b.TitleID, b.SlotID))):
		return OpenConflict
	case b.Cause == CauseEmulatorRunning:
		return OpenEmulatorOpen
	case b.LocalVersionID != nil && !sameID(b.LocalVersionID, b.BaseVersionID),
		slices.ContainsFunc(st.Queue, func(e state.QueueEntry) bool {
			return !e.Detached && e.Adapter == b.Adapter && e.ProfileID == b.ProfileID && e.TitleID == b.TitleID
		}):
		return OpenNotSent
	case b.State == StateFailed:
		return OpenFailed
	}
	return ""
}

// mayOpen tells why the game of b may not open, "" when it may: its folder holds
// the playthrough slot, as far along as this device can know. changed: the
// player asked for another playthrough than the one in place.
func (o *Ops) mayOpen(st *state.State, a *adapters.Adapter, b *state.Binding, slot string, changed, postponed bool) string {
	if b.SlotID != slot {
		return cmp.Or(o.stuck(st, a, b), OpenFailed)
	}
	switch b.State {
	case StateUpToDate, StateLocalChanges, StateUploadPending:
		return ""
	case StateConflict:
		if postponed {
			return "" // decided for later: the version in place is the one to play (INV-18)
		}
		return OpenConflict
	case StateUnverified:
		if o.offline && !changed {
			return ""
		}
		// Another device went further, and that did not arrive.
		key := o.keyWith(a, b.TitleID, b.SlotID)
		if head := knownHead(st, key, false); head == nil || sameID(head, b.BaseVersionID) || sameID(head, b.LocalVersionID) {
			return ""
		}
		if o.offline {
			return OpenOffline
		}
		return OpenFailed
	case StateFailed:
		switch b.Cause {
		case CauseSaveAbsent, CauseShrinkUnconfirmed, CauseUnstable, CauseFolderDenied, CauseReadError, CauseWriteError,
			CauseInvalidPath, CauseNonPortablePath, CauseUnknownAdapter, CauseFamilyIncompatible:
			return OpenFailed
		}
		if changed {
			return OpenFailed
		}
		return "" // the Service answers with an error: the same as no answer
	}
	if b.Cause == CauseEmulatorRunning {
		return OpenEmulatorOpen
	}
	return OpenFailed
}

// dropSession forgets the session that a prepare opened for a game that did not
// open (OKR-3).
func (o *Ops) dropSession(key string) {
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return
	}
	if _, open := st.OpenSessions[key]; open {
		delete(st.OpenSessions, key)
		delete(o.sessionStarts, key)
		_ = o.save(st)
	}
}
