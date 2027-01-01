package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/roketag33/syncsave/internal/client/covers"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

// The shelf (E04, asked by the user on 2027-01-01): the player takes a game
// among theirs, then a playthrough, and "Play" opens that very game.

// CodeUnknownImage: this device has no picture of that id (any more).
const CodeUnknownImage = "unknown_image"

// Outcomes of OpenGame. Nothing opened but with the first two.
const (
	// OpenedGame: the game starts on the playthrough asked.
	OpenedGame = "opened_game"
	// OpenedEmulator: the playthrough is in place, and the emulator starts on
	// its list of games: no recipe is proven for it, or nothing tells for sure
	// which file is the game.
	OpenedEmulator = "opened_emulator"
	// OpenEmulatorOpen: the emulator runs already.
	OpenEmulatorOpen = "emulator_open"
	// OpenOffline: the Service does not answer, and the folder holds another
	// playthrough.
	OpenOffline = "offline"
	// OpenNotSent: the last progress did not leave: nothing replaces it.
	OpenNotSent = "not_sent"
	// OpenConflict: the player has a choice to make first.
	OpenConflict = "conflict"
	// OpenNoProgram: this device never saw the emulator run.
	OpenNoProgram = "no_program"
	// OpenFailed: anything else.
	OpenFailed = "failed"
)

// ShelfExecutor serves the shelf. It stands apart from Executor, as
// PlayExecutor: an executor without it answers 404 not_found.
type ShelfExecutor interface {
	// GameImage gives a picture of the library, a PNG, by its id.
	GameImage(ctx context.Context, id string) (GameImage, error)
	// OpenGame puts a playthrough in place, then opens its game.
	OpenGame(ctx context.Context, req OpenGameRequest) (OpenGameResult, error)
}

// GameImage is the answer of GET /v1/game-images; PNG travels in base64.
type GameImage struct {
	PNG []byte `json:"png"`
}

// OpenGameRequest names a game of the library, and its playthrough: the active
// one when empty.
type OpenGameRequest struct {
	Adapter     string `json:"adapter"`
	TitleID     string `json:"title_id"`
	Playthrough string `json:"playthrough,omitempty"`
}

// OpenGameResult is the answer of POST /v1/games/open; Emulator is the name of
// the emulator as the player knows it.
type OpenGameResult struct {
	Outcome  string `json:"outcome"`
	Emulator string `json:"emulator"`
}

// systemNames are the names of the consoles as their makers write them, the
// same in every language. The catalogue cannot hold them: the versions 0.3.0
// and 0.4.0 refuse a catalogue with a field they do not know.
var systemNames = map[string]string{
	"gb":     "Game Boy",
	"gba":    "Game Boy Advance",
	"gc":     "GameCube",
	"md":     "Mega Drive",
	"n3ds":   "Nintendo 3DS",
	"n64":    "Nintendo 64",
	"nds":    "Nintendo DS",
	"nes":    "NES",
	"pce":    "PC Engine",
	"ps2":    "PlayStation 2",
	"ps3":    "PlayStation 3",
	"ps4":    "PlayStation 4",
	"psp":    "PSP",
	"psvita": "PlayStation Vita",
	"psx":    "PlayStation",
	"saturn": "Saturn",
	"snes":   "Super Nintendo",
	"switch": "Nintendo Switch",
	"vb":     "Virtual Boy",
	"wii":    "Wii",
	"wiiu":   "Wii U",
	"ws":     "WonderSwan",
}

const (
	imagesDir = "images"
	// maxImages and maxImagesBytes bound the pictures kept, maxImageBytes one of
	// them, and maxImageIndex their list.
	maxImages      = 4000 // two a game
	maxImagesBytes = 128 << 20
	maxImageBytes  = 1 << 20
	maxImageIndex  = 2 << 20
	// imagesTime bounds the pictures read in one pass: the next one goes on.
	imagesTime = 2 * time.Second
)

// gameOf names a game of an emulator.
type gameOf struct{ adapter, title string }

// shelf is what this device knows of its games for the shelf, in memory, and
// their pictures, in the folder images of the state.
type shelf struct {
	// read: the game files were looked for since this process started.
	read  bool
	finds detect.GameFiles
	// games are the files of the games, roots the data of the emulators, and
	// opens the games that OpenGame opens by their file.
	games map[gameOf]detect.GameFile
	roots map[string]string
	opens map[gameOf]bool
	// found is what ScanFolders found last, for ReadPictures.
	found *detect.Result
	// wanted are the games that have no cover of the player (covers.go).
	wanted []wantedCover

	mu sync.Mutex
	// pictures are the ones kept, nil before the list is read; none are the
	// places, as sourceOf sums them up, that hold no picture.
	pictures []keptPicture
	loaded   bool
	none     map[string]bool
}

// keptPicture is the picture of a game: ID is the hash of the PNG, Source what
// it was read from (sourceOf).
type keptPicture struct {
	System string `json:"system"`
	Title  string `json:"title"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Size   int64  `json:"size"`
}

// Kinds of a picture.
const (
	ImageCover = "cover"
	ImageIcon  = "icon"
)

// gameImages are the ids of the pictures of a game, "" for none: cover and icon,
// then the one shown first and its kind; source is the name of the site a
// downloaded cover came from.
type gameImages struct{ cover, icon, image, kind, source string }

// imagesOf gives the pictures of a game: the cover of the player, else the one
// downloaded, else the icon.
func (o *Ops) imagesOf(system, title string) gameImages {
	s := &o.shelf
	s.mu.Lock()
	defer s.mu.Unlock()
	o.loadPictures()
	var g gameImages
	if i := s.find(system, title, ImageIcon); i >= 0 {
		g.icon = s.pictures[i].ID
		g.image, g.kind = g.icon, ImageIcon
	}
	if i := s.find(system, title, ImageCover); i >= 0 {
		g.cover = s.pictures[i].ID
	} else if k, ok := o.covers.Of(covers.Ref{System: system, Title: title}); ok {
		if src := covers.Sources([]string{k.Source}); len(src) > 0 {
			g.cover, g.source = k.ID, src[0].Name
		}
	}
	if g.cover != "" {
		g.image, g.kind = g.cover, ImageCover
	}
	return g
}

func (s *shelf) find(system, title, kind string) int {
	return slices.IndexFunc(s.pictures, func(p keptPicture) bool { return p.System == system && p.Title == title && p.Kind == kind })
}

// refreshShelf looks for the files and the pictures of the games after a
// synchronisation. Nothing is read while a game runs, nor before one: a prepare
// looks for the files only, and only when this process never did. Called with
// mu held.
func (o *Ops) refreshShelf(st *state.State, found detect.Result, md mode) {
	starts := md == modePrepare
	if o.driven() || o.updateKind() == releasesign.KindMuOS || md == modePlaying || md == modeStarted || starts && o.shelf.read || o.gameRunning() {
		return
	}
	s, env := &o.shelf, o.detectEnv(st)
	if s.games == nil {
		s.games = map[gameOf]detect.GameFile{}
	}
	s.read, s.roots, s.opens = true, map[string]string{}, map[gameOf]bool{}
	for _, emu := range found.Emulators {
		id := emu.Adapter.ID
		s.roots[id] = emu.Root
		files, err := s.finds.Find(emu, env)
		maps.DeleteFunc(s.games, func(g gameOf, _ detect.GameFile) bool { return g.adapter == id })
		if err != nil {
			continue // the next pass goes on from there
		}
		for title, f := range files {
			s.games[gameOf{id, title}] = f
		}
		if _, direct := o.launcherOf(st, emu.Adapter); direct {
			for title, f := range files {
				s.opens[gameOf{id, title}] = openArgs(emu.Adapter, f) != nil
			}
		}
	}
	if !starts {
		o.refreshPictures(context.Background(), st, found, env, imagesTime)
	}
}

// ReadPictures reads, for at most about span, the pictures of the games that the
// last ScanFolders found, and reports whether some are still to be read. It is
// refreshShelf for a device whose folders are reached through a driver: reading
// them is slow there, so that it never goes with a synchronisation. Once ctx
// ends, it stops and forgets nothing.
func (o *Ops) ReadPictures(ctx context.Context, span time.Duration) (more bool, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.driven() || o.shelf.found == nil || o.mayPlay() {
		return false, nil
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return false, err
	}
	s, found := &o.shelf, *o.shelf.found
	s.games, s.roots = map[gameOf]detect.GameFile{}, map[string]string{}
	for _, emu := range found.Emulators {
		id := emu.Adapter.ID
		s.roots[id] = emu.Root
		twice := map[string]bool{}
		for _, sv := range emu.Saves {
			if g := (gameOf{id, sv.TitleID}); twice[sv.TitleID] {
				delete(s.games, g)
			} else if sv.ROM != "" && !sv.ROMArchived {
				s.games[g] = detect.GameFile{File: sv.ROM}
			}
			twice[sv.TitleID] = true
		}
	}
	return !o.refreshPictures(ctx, st, found, o.detectEnv(st), span) && ctx.Err() == nil, nil
}

// refreshPictures reads the pictures of the games this device follows, when what
// holds them changed, for at most about span, and reports whether all were looked
// for.
func (o *Ops) refreshPictures(ctx context.Context, st *state.State, found detect.Result, env detect.Env, span time.Duration) bool {
	s := &o.shelf
	s.mu.Lock()
	defer s.mu.Unlock()
	o.loadPictures()
	until, all := time.Now().Add(span), true
	type one struct {
		game gameOf
		kind string
	}
	changed, whole, done := false, true, map[one]bool{}
	total := int64(0)
	for _, p := range s.pictures {
		total += p.Size
	}
	var retro []string
	for id, root := range s.roots {
		if a, ok := o.cat.Lookup(id); ok && a.InRetroArch() {
			retro = append(retro, root)
		}
	}
	slices.Sort(retro)
	roots := detect.FindCoverRoots(env, slices.Compact(retro))
	// The covers first: what is left of the time goes to the icons.
	type look struct {
		emu  detect.Emulator
		kind string
		of   func(detect.Emulator, detect.Save) []detect.Picture
	}
	var looks []look
	for _, emu := range found.Emulators {
		looks = append(looks, look{emu, ImageCover, func(e detect.Emulator, sv detect.Save) []detect.Picture {
			return roots.Covers(e.Adapter, sv, s.games[gameOf{e.Adapter.ID, sv.TitleID}])
		}})
	}
	for _, emu := range found.Emulators {
		looks = append(looks, look{emu, ImageIcon, func(e detect.Emulator, sv detect.Save) []detect.Picture {
			return s.finds.Pictures(e, sv, s.games[gameOf{e.Adapter.ID, sv.TitleID}], env)
		}})
	}
pass:
	for _, l := range looks {
		a := l.emu.Adapter
		for _, sv := range l.emu.Saves {
			game := one{gameOf{a.System, sv.TitleID}, l.kind}
			if done[game] {
				continue
			}
			for _, place := range l.of(l.emu, sv) {
				source := sourceOf(env.FS, place)
				if source == "" || s.none[source] {
					continue
				}
				i := s.find(a.System, sv.TitleID, l.kind)
				if i >= 0 && s.pictures[i].Source == source {
					done[game] = true
					break
				}
				if time.Now().After(until) {
					all = false
					whole = whole && l.kind != ImageCover // all the covers were looked for
					break pass
				}
				data, err := place.Load(env.FS)
				if ctx.Err() != nil {
					break pass // what was not read is no answer
				}
				if errors.Is(err, gameicon.ErrNone) || err == nil && len(data) > maxImageBytes {
					if s.none == nil || len(s.none) > maxImages {
						s.none = map[string]bool{}
					}
					s.none[source] = true
					continue
				}
				size := int64(len(data))
				if err != nil || i < 0 && len(s.pictures) >= maxImages || total+size > maxImagesBytes {
					continue
				}
				sum := sha256.Sum256(data)
				p := keptPicture{System: a.System, Title: sv.TitleID, ID: hex.EncodeToString(sum[:]), Kind: l.kind, Source: source, Size: size}
				if !o.keepPicture(p.ID, data) {
					continue
				}
				if i >= 0 {
					total -= s.pictures[i].Size
					s.pictures[i] = p
				} else {
					s.pictures = append(s.pictures, p)
				}
				total, changed, done[game] = total+size, true, true
				break
			}
		}
	}
	if ctx.Err() != nil {
		all, whole = false, false
	}
	// there are the games whose file is on the device now.
	there := map[gameOf]bool{}
	for _, emu := range found.Emulators {
		for _, sv := range emu.Saves {
			if g := s.games[gameOf{emu.Adapter.ID, sv.TitleID}]; g.File != "" && s.find(emu.Adapter.System, sv.TitleID, ImageCover) >= 0 {
				if _, err := savefs.Or(env.FS).Stat(g.File); err == nil {
					there[gameOf{emu.Adapter.System, sv.TitleID}] = true
				}
			}
		}
	}
	// The pictures of the games that left this device go.
	before := len(s.pictures)
	s.pictures = slices.DeleteFunc(s.pictures, func(p keptPicture) bool {
		if !o.follows(st, p.System, p.Title) {
			return true
		}
		// A cover the player took away, and not one on a disk that is not there.
		game := gameOf{p.System, p.Title}
		return p.Kind == ImageCover && whole && !done[one{game, ImageCover}] && (done[one{game, ImageIcon}] || there[game])
	})
	if changed || len(s.pictures) != before {
		o.savePictures()
	}
	o.wantCovers(st, found, whole, func(r covers.Ref) bool { return s.find(r.System, r.Title, ImageCover) >= 0 })
	return all
}

// sourceOf sums up what a picture is read from: a changed source is read again.
// It never tells the path, and no decision on a save depends on it (INV-6).
func sourceOf(fsys savefs.FS, p detect.Picture) string {
	info, err := savefs.Or(fsys).Stat(p.Path)
	if err != nil {
		return ""
	}
	date := info.ModTime().UnixNano()
	if given, ok := info.Sys().(int64); ok {
		date = given // a driver shows its date there, and nowhere else
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d\x00%d\x00%d", p.Path, p.Off, p.Len, info.Size(), date))
	return hex.EncodeToString(sum[:16])
}

func (o *Ops) imagePath(name string) string {
	return filepath.Join(o.cfg.StateDir, imagesDir, name)
}

const imageIndex = "index.json"

var imageName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// loadPictures reads the list of the pictures kept, once. A list that cannot be
// read starts again from nothing. Called with the lock of the pictures held.
func (o *Ops) loadPictures() {
	s := &o.shelf
	if s.loaded {
		return
	}
	s.loaded = true
	raw, err := readFileBounded(o.imagePath(imageIndex), maxImageIndex)
	if err != nil {
		return
	}
	var list []keptPicture
	if json.Unmarshal(raw, &list) != nil || len(list) > maxImages {
		return
	}
	s.pictures = slices.DeleteFunc(list, func(p keptPicture) bool {
		return !imageName.MatchString(p.ID) || p.Kind != ImageCover && p.Kind != ImageIcon || p.Size < 0 || p.Size > maxImageBytes
	})
}

func (o *Ops) keepPicture(id string, data []byte) bool {
	p := o.imagePath(id + ".png")
	if info, err := os.Stat(p); err == nil && info.Size() == int64(len(data)) {
		return true
	}
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil {
		return false
	}
	return writeWhole(p, data) == nil
}

// savePictures writes the list and removes the pictures it does not name.
func (o *Ops) savePictures() {
	s := &o.shelf
	raw, err := json.Marshal(s.pictures)
	if err == nil {
		if err = os.MkdirAll(o.imagePath(""), 0o700); err == nil {
			err = writeWhole(o.imagePath(imageIndex), raw)
		}
	}
	if err != nil {
		o.cfg.Logger.Warn("the pictures of the games could not be kept")
		return
	}
	named := map[string]bool{imageIndex: true}
	for _, p := range s.pictures {
		named[p.ID+".png"] = true
	}
	entries, _ := os.ReadDir(o.imagePath(""))
	for _, e := range entries {
		if !named[e.Name()] && !e.IsDir() {
			_ = os.Remove(o.imagePath(e.Name()))
		}
	}
}

// writeWhole writes a file under another name first: a reader sees all of it.
func writeWhole(p string, data []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func readFileBounded(p string, limit int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("the file is too large")
	}
	return data, err
}

// GameImage gives a picture kept, by its id. It does not wait for a
// synchronisation in progress.
func (o *Ops) GameImage(_ context.Context, id string) (GameImage, error) {
	unknown := opErr(CodeUnknownImage, "this device has no such picture")
	s := &o.shelf
	s.mu.Lock()
	o.loadPictures()
	known := slices.ContainsFunc(s.pictures, func(p keptPicture) bool { return p.ID == id })
	s.mu.Unlock()
	if data, ok := o.covers.Read(id); ok {
		return GameImage{PNG: data}, nil
	}
	if !known || !imageName.MatchString(id) {
		return GameImage{}, unknown
	}
	data, err := readFileBounded(o.imagePath(id+".png"), maxImageBytes)
	if sum := sha256.Sum256(data); err != nil || hex.EncodeToString(sum[:]) != id {
		return GameImage{}, unknown
	}
	return GameImage{PNG: data}, nil
}
