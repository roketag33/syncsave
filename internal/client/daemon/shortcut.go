package daemon

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/internal/client/steam"
	"github.com/roketag33/syncsave/internal/core/adapters"
)

// Shortcuts of the Steam Deck (story 5.1, E05-REQ-10, E05-REQ-12).
//
// The plugin of the game mode knows the 64-bit game id of a non-Steam
// shortcut, not the emulator it runs. ResolveShortcut reads, and only
// reads, the shortcuts.vdf of the Steam users of the device, finds the
// shortcut of that game id, and compares its command with the catalogue in
// use: the base name of each word against the processes of the Adapters for
// Linux, or a Flatpak id against the folder .var/app/<id>/ of their roots.
// Assumption, to be confirmed by the player: the name of several Adapters
// is their common process name (dolphin-emu) or the alias retroarch; no
// field nor alias is added to the catalogue.

// ShortcutExecutor links a shortcut to an Adapter, in process (Ops) or
// through the local API (localapi.Client). It stands apart from Executor:
// an executor without it answers 404 not_found on the local API.
type ShortcutExecutor interface {
	ResolveShortcut(ctx context.Context, gameID string) (ShortcutResult, error)
}

var _ ShortcutExecutor = (*Ops)(nil)

// ShortcutResult is the emulator a shortcut runs. Linked is false when the
// shortcut is not found or runs no emulator of the catalogue: the plugin
// then lets the game start without a gate. Name is what prepare and finish
// take (an Adapter id, the alias retroarch or a process name such as
// dolphin-emu); Adapter is the Adapter id when Name covers one only;
// Adapters are every Adapter Name covers.
type ShortcutResult struct {
	GameID   string   `json:"game_id"`
	Linked   bool     `json:"linked"`
	Adapter  string   `json:"adapter"`
	Adapters []string `json:"adapters"`
	Name     string   `json:"name"`
}

// ResolveShortcut links the shortcut of gameID (decimal, 64 bits) to the
// Adapters of the catalogue in use. It does not wait for a synchronisation
// in progress: it reads the catalogue without the lock of the operations.
// Outside Linux, no shortcut is linked.
func (o *Ops) ResolveShortcut(_ context.Context, gameID string) (ShortcutResult, error) {
	gameID = strings.TrimSpace(gameID)
	id, err := strconv.ParseUint(gameID, 10, 64)
	if err != nil {
		return ShortcutResult{}, opErr(CodeInvalidRequest, "the game id must be a decimal number of 64 bits")
	}
	out := ShortcutResult{GameID: strconv.FormatUint(id, 10), Adapters: []string{}}
	home := o.cfg.Getenv("HOME")
	if o.cfg.GOOS != "linux" || home == "" {
		return out, nil
	}
	sc, found, err := steam.Find(home, id)
	if err != nil {
		// The path of the file is never logged.
		o.cfg.Logger.Warn("a shortcuts file of Steam could not be read; the shortcut is not linked")
	}
	if !found {
		return out, nil
	}
	cat := o.catView.Load()
	if cat == nil {
		return out, nil
	}
	group := linkCommand(cat, steam.Tokens(sc.Exe, sc.LaunchOptions))
	name := groupLinkName(group)
	if name == "" {
		return out, nil
	}
	out.Linked, out.Name = true, name
	for _, a := range group {
		out.Adapters = append(out.Adapters, a.ID)
	}
	if len(group) == 1 {
		out.Adapter = group[0].ID
	}
	return out, nil
}

// linkCommand returns the Adapters of the first word of the command that
// names some: by the base name of an executable (without .exe, .sh or
// .appimage, case ignored; the value of a --command= option of flatpak
// counts too), or by a Flatpak id found as .var/app/<id>/ in their Linux
// roots.
func linkCommand(cat *adapters.Catalog, tokens []string) []*adapters.Adapter {
	for _, tok := range tokens {
		words := []string{tok}
		if v, ok := strings.CutPrefix(tok, "--command="); ok {
			words = append(words, v)
		}
		for _, w := range words {
			if g := processGroup(cat, "linux", launcherName(w)); len(g) > 0 {
				return g
			}
			if g := flatpakGroup(cat, w); len(g) > 0 {
				return g
			}
		}
	}
	return nil
}

// launcherName is the base name of a word of a command without the suffix
// of a launcher script or an AppImage.
func launcherName(word string) string {
	name := executableName(word)
	for _, suffix := range []string{".sh", ".appimage"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// flatpakGroup returns the Adapters whose Linux roots hold the folder of the
// Flatpak id (case ignored).
func flatpakGroup(cat *adapters.Catalog, id string) []*adapters.Adapter {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Count(id, ".") < 2 {
		return nil
	}
	seg := "/.var/app/" + strings.ToLower(id) + "/"
	var out []*adapters.Adapter
	for i := range cat.Adapters {
		a := &cat.Adapters[i]
		if slices.ContainsFunc(a.Roots["linux"], func(r string) bool {
			return strings.Contains(strings.ToLower(path.Clean(r))+"/", seg)
		}) {
			out = append(out, a)
		}
	}
	return out
}

// groupLinkName is the name prepare and finish take for group: the id of a
// lone Adapter, retroarch when every Adapter is a core of RetroArch, else
// the process name they all declare for Linux; "" when none fits.
func groupLinkName(group []*adapters.Adapter) string {
	switch len(group) {
	case 0:
		return ""
	case 1:
		return group[0].ID
	}
	if !slices.ContainsFunc(group, func(a *adapters.Adapter) bool {
		return a.TranslationStrategy != adapters.StrategyRetroArchROM
	}) {
		return adapters.RetroArchGroup
	}
	for _, p := range group[0].Processes["linux"] {
		n := executableName(p)
		if !slices.ContainsFunc(group, func(a *adapters.Adapter) bool {
			return !slices.ContainsFunc(a.Processes["linux"], func(q string) bool { return executableName(q) == n })
		}) {
			return n
		}
	}
	return ""
}
