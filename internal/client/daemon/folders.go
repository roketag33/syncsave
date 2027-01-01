package daemon

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
)

// LinkFolders links the root of the saves of the Adapters of one emulator, a
// folder the player authorised (story 10.4). It reads nothing: ScanFolders
// does. replaced tells that another folder took the place of the one linked
// before under the same path: the Games recorded for its files
// (recordFiles) are forgotten, since a file of the same name may be of
// another Game, and so are the bases of its Saves: a different content opens
// a Conflict instead of passing for what follows them (story 10.2, INV-17).
// Its Versions that wait to be sent still leave (INV-3).
func (o *Ops) LinkFolders(_ context.Context, ids []string, root string, replaced bool) error {
	return o.link(ids, func(st *state.State, id string) {
		st.ManualRoots[id] = root
		if replaced {
			st.RetroArchFiles = slices.DeleteFunc(st.RetroArchFiles, func(f state.RetroArchFile) bool { return f.Adapter == id })
			forgetBases(st, id)
		}
	})
}

// forgetBases makes the Bindings of an Adapter those of a folder never
// synchronised; only the vault of each one stays.
func forgetBases(st *state.State, id string) {
	of := func(b state.Binding) bool { return b.Adapter == id }
	st.KeptBases = slices.DeleteFunc(st.KeptBases, of)
	st.Bindings = slices.DeleteFunc(st.Bindings, func(b state.Binding) bool { return of(b) && len(b.Vault) == 0 })
	for i := range st.Bindings {
		if b := &st.Bindings[i]; of(*b) {
			startAgain(st, b)
			b.At = nil
		}
	}
	for i := range st.Queue {
		if st.Queue[i].Adapter == id {
			st.Queue[i].Detached = true
		}
	}
}

// LinkContent links the folders of their ROMs, read for their hash only.
func (o *Ops) LinkContent(_ context.Context, ids, folders []string) error {
	return o.link(ids, func(st *state.State, id string) {
		if st.ContentRoots == nil {
			st.ContentRoots = map[string][]string{}
		}
		st.ContentRoots[id] = slices.Clone(folders)
	})
}

func (o *Ops) link(ids []string, set func(*state.State, string)) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := o.cat.Lookup(id); !ok {
			return o.unknownAdapter(id)
		}
		set(st, id)
	}
	return o.save(st)
}

// AndroidApps are the emulators of Android of the catalogue in use.
func (o *Ops) AndroidApps() []adapters.AndroidApp {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.cat.AndroidApps)
}

// Adapter returns an Adapter of the catalogue in use.
func (o *Ops) Adapter(id string) (*adapters.Adapter, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.cat.Lookup(id)
}

// FolderEmulator is what ScanFolders found for one Adapter linked to a folder.
type FolderEmulator struct {
	Adapter string
	// Root is the folder linked; Content are those of its ROMs.
	Root    string
	Content []string
	// Unread: the folder is gone, or cannot be read. Its Bindings stay as
	// they were: nothing is deduced from it.
	Unread bool
	// Profiles are the profiles found with their number of saves; Profile is
	// the one in use, "" while the player must choose.
	Profiles []FolderProfile
	Profile  string
	Games    []FolderGame
}

// FolderProfile is a profile of an emulator.
type FolderProfile struct {
	ID    string
	Saves int
}

// FolderGame is a Game with the names of its save files on this device,
// without their extension; none for a save folder. These names never leave
// the device.
type FolderGame struct {
	GameResult
	Files []string
	// Paths are the saves of this Game, a file or a folder.
	Paths []string
	// State and Cause are those of the last synchronisation, "" before the
	// first one; Pending: a received Version waits for the emulator to close.
	State, Cause string
	Pending      bool
	// ROM is the file of its ROM, or of the archive that holds it when
	// ROMArchived; "" when it is not known for sure (detect.Save.ROM).
	ROM         string
	ROMArchived bool
	// Nameless: the Save is held only because its ROM is not found.
	Nameless bool
}

// ScanFolders detects the emulators linked by hand and binds their Saves, as
// Scan does, and lists their Games by Adapter. Once ctx ends it changes
// nothing: a detection cut short tells nothing of the saves.
func (o *Ops) ScanFolders(ctx context.Context) ([]FolderEmulator, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil, err
	}
	if len(st.ManualRoots) == 0 {
		return nil, nil
	}
	raw, err := o.detectRaw(st)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	unread := o.unread
	known := o.identify(st, raw)
	o.bind(st, known)
	if err := o.save(st); err != nil {
		return nil, err
	}
	o.shelf.found = &known
	var out []FolderEmulator
	for i := range o.cat.Adapters {
		id := o.cat.Adapters[i].ID
		root, linked := st.ManualRoots[id]
		if !linked {
			continue
		}
		e := FolderEmulator{Adapter: id, Root: root, Content: st.ContentRoots[id], Unread: true}
		for _, emu := range raw.Emulators {
			if emu.Adapter.ID == id && emu.Root == filepath.Clean(root) && !unread[id] {
				e.Unread = false
				o.describeFolder(st, emu, &e)
			}
		}
		out = append(out, e)
	}
	return out, nil
}

func (o *Ops) describeFolder(st *state.State, emu detect.Emulator, e *FolderEmulator) {
	e.Profile = chooseProfile(st, emu)
	for _, p := range emu.Profiles {
		e.Profiles = append(e.Profiles, FolderProfile{ID: p, Saves: len(emu.SavesOf(p))})
	}
	held := map[string]bool{}
	for _, x := range o.identities(st, emu) {
		if x.id.Held && !x.collision && !x.coreUnknown && !x.duplicate && !x.s.Compressed {
			held[x.ev.Ref.Ref] = true
		}
	}
	emptied := o.emptied(st, emu)
	for _, g := range o.games(st, detect.Result{Emulators: []detect.Emulator{emu}}) {
		fg := FolderGame{GameResult: g.res, Nameless: held[g.res.Ref]}
		for _, s := range append(emu.SavesOf(e.Profile), emptied...) {
			if s.TitleID != g.res.Ref || s.ProfileID != e.Profile {
				continue
			}
			fg.Paths = append(fg.Paths, filepath.Join(s.Dir, s.File))
			if fg.ROM, fg.ROMArchived = s.ROM, s.ROMArchived; len(fg.Paths) > 1 {
				fg.ROM, fg.ROMArchived = "", false
			}
			if s.File != "" {
				fg.Files = append(fg.Files, strings.TrimSuffix(s.File, filepath.Ext(s.File)))
			}
		}
		if g.res.Key != nil {
			k := bindingKey{emu.Adapter.ID, e.Profile, g.res.Key.TitleID}
			if i := slices.IndexFunc(st.Bindings, func(b state.Binding) bool { return keyOf(b) == k }); i >= 0 {
				b := st.Bindings[i]
				// A change of Playthrough waits for the emulator too, even towards
				// one without a Version.
				fg.State, fg.Cause, fg.Pending = b.State, b.Cause, b.PendingWrite != nil || b.Cause == CauseEmulatorRunning
				if b.Cause == CauseSaveRemoved {
					// It is back: the next synchronisation tells its state.
					fg.State, fg.Cause = "", ""
				}
				// The Save of the Playthrough that the folder holds.
				key := o.keyWith(emu.Adapter, b.TitleID, b.SlotID)
				fg.Key = &key
			}
		}
		e.Games = append(e.Games, fg)
	}
}

// Play fetches the Heads before a game in an emulator of Android, whose
// Adapters are ids: it is Prepare, by the emulator the player touches.
// AfterPlay is Finish, when the player comes back.
func (o *Ops) Play(ctx context.Context, app string, ids []string) (SyncResult, error) {
	return o.around(ctx, app, ids, modePrepare)
}

// AfterPlay sends what the player saved in the emulator app.
func (o *Ops) AfterPlay(ctx context.Context, app string, ids []string) (SyncResult, error) {
	return o.around(ctx, app, ids, modeFinish)
}

func (o *Ops) around(ctx context.Context, app string, ids []string, md mode) (SyncResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sessionName = groupName(app, ids)
	defer func() { o.sessionName = "" }()
	return o.run(ctx, ids, md, o.cfg.Clock.Now())
}

// Offline reports whether the last synchronisation of this process could not
// reach the Service.
func (o *Ops) Offline() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.offline
}
