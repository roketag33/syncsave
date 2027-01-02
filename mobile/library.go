package mobile

import (
	"context"
	"encoding/json"

	"github.com/roketag33/syncsave/internal/client/daemon"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Problems of the profiles and playthroughs (AD-25): keys of the message
// catalogue.
const (
	ProblemTooManyProfiles     = "android.library.too_many_profiles"
	ProblemTooManyPlaythroughs = "android.library.too_many_playthroughs"
	ProblemNothingToCopy       = "android.library.nothing_to_copy"
	ProblemCopyLater           = "android.library.copy_later"
	ProblemConflictClosed      = "android.conflict.closed"
	ProblemUnsent              = "android.conflict.unsent"
)

// What an account and a game hold at most.
const (
	MaxProfiles     = protocol.MaxProfiles
	MaxPlaythroughs = protocol.MaxPlaythroughs
)

// Profiles is who plays on this console.
type Profiles struct {
	// List is a JSON array of {id, name}, the main one first; its name is ""
	// until the player gives one. Current is the id of the one of this console.
	List    string
	Current string
	Problem string
}

// Profiles lists the profiles of the account, as last read: it asks nothing of
// the Service.
func (a *App) Profiles() *Profiles { return profiles(a.ops.Library(context.Background())) }

func profiles(lib daemon.LibraryResult, err error) *Profiles {
	if err != nil {
		return &Profiles{List: "[]", Problem: problem(err)}
	}
	raw, err := json.Marshal(lib.Profiles)
	if err != nil {
		return &Profiles{List: "[]", Problem: ProblemGeneric}
	}
	return &Profiles{List: string(raw), Current: lib.Profile}
}

// NameProfile adds a profile to the account, or names the profile id.
func (a *App) NameProfile(id, name string) *Profiles {
	ctx, done := a.call()
	defer done()
	return profiles(a.ops.PutProfile(ctx, protocol.Profile{ID: id, Name: name}))
}

// UseProfile makes a profile the one of this console: its games take the
// playthroughs of that profile.
func (a *App) UseProfile(id string) *Synced {
	return a.changed(func(ctx context.Context) error {
		_, err := a.ops.UseProfile(ctx, id)
		return err
	})
}

// StartPlaythrough starts another playthrough of a game and makes it the
// current one: from nothing, or from a copy of the one played now, which stays
// in the account.
func (a *App) StartPlaythrough(adapter, title, name string, copied bool) *Synced {
	return a.playthrough(daemon.PlaythroughRequest{Adapter: adapter, TitleID: title, Name: name, Copy: copied, Use: true})
}

// UsePlaythrough makes a playthrough of a game the current one, on every
// device of the profile.
func (a *App) UsePlaythrough(adapter, title, id string) *Synced {
	return a.playthrough(daemon.PlaythroughRequest{Adapter: adapter, TitleID: title, ID: id, Use: true})
}

// Reasons why the emulator stays closed (Synced.Refused): the folder does not
// hold the last Version of the playthrough asked for.
const (
	// RefusedOpen: the emulator may be open, the player closes it first.
	RefusedOpen = "open"
	// RefusedConflict: two versions wait for a choice.
	RefusedConflict = "conflict"
	// RefusedUnsent: what the folder holds did not reach the account yet.
	RefusedUnsent = "unsent"
	// RefusedLicence: the same, and the licence holds it back.
	RefusedLicence = "licence"
	// RefusedOffline: the Service did not answer, and another playthrough is in
	// place.
	RefusedOffline = "offline"
	// RefusedFailed: the save was not written, or not received.
	RefusedFailed = "failed"
)

// PlayWith is Play with the playthrough id of a game: it becomes the current
// one first, when it is not. The emulator may open only when Refused is "".
// Nothing here forces a switch: the synchronisation makes it under its own
// rules (AD-25, INV-3 to INV-7), and this reads what the folder then holds.
func (a *App) PlayWith(app, adapter, title, id string) *Synced {
	offline := false
	out, views := a.syncedViews(func(ctx context.Context) (daemon.SyncResult, error) {
		var res daemon.SyncResult
		// Twice: another device may have made another one the current one,
		// which the first synchronisation tells.
		for range 2 {
			if !a.current(ctx, adapter, title, id) {
				_, err := a.ops.PutPlaythrough(ctx, daemon.PlaythroughRequest{Adapter: adapter, TitleID: title, ID: id, Use: true})
				if problem(err) == ProblemOffline {
					offline = true
					return res, nil
				}
				if err != nil {
					return res, err
				}
			}
			var err error
			if res, err = a.ops.Play(ctx, app, a.adaptersOf(app)); err != nil || a.current(ctx, adapter, title, id) {
				return res, err
			}
		}
		return res, nil
	}, false)
	out.Offline = out.Offline || offline
	if out.Problem == "" {
		out.Refused = refusal(views, app, adapter, title, id, out.Offline)
	}
	return out
}

// current reports whether id is the current playthrough of a game, as last
// read. Two emulators that do not share their saves each have their own main
// one: both must be it.
func (a *App) current(ctx context.Context, adapter, title, id string) bool {
	lib, err := a.ops.Library(ctx)
	ad, ok := a.ops.Adapter(adapter)
	if err != nil || !ok {
		return false
	}
	found := false
	for _, g := range lib.Games {
		for _, p := range g.Playthroughs {
			if g.System != ad.System || g.TitleID != title || p.ID != id {
				continue
			}
			if !p.Active {
				return false
			}
			found = true
		}
	}
	return found
}

// refusal tells why an emulator must not open on the playthrough id of a game,
// "" when its folder holds it.
func refusal(views []linkedView, app, adapter, title, id string, offline bool) string {
	for _, v := range views {
		if v.ID != app {
			continue
		}
		for _, g := range v.Games {
			if g.Adapter != adapter || g.Title != title {
				continue
			}
			active := false
			for _, p := range g.Playthroughs {
				active = active || p.ID == id && p.Active
			}
			placed := active && g.Holds == id
			switch {
			case !placed && offline:
				return RefusedOffline
			case g.Pending:
				return RefusedOpen
			case g.State == daemon.StateConflict:
				return RefusedConflict
			case placed && (g.State != daemon.StateBehind || g.Why == whyPrefix+"first_launch"):
				// What this console saved may still leave, and without the
				// Service the game opens on what is here (E10-REQ-36). A failure
				// of the write has its own screen.
				return ""
			case placed:
				return RefusedFailed
			case g.Why == whyPrefix+"licence":
				return RefusedLicence
			case g.State == daemon.StateLocalChanges || g.State == daemon.StateUploadPending:
				return RefusedUnsent
			}
			return RefusedFailed
		}
	}
	return RefusedFailed
}

// RenamePlaythrough names a playthrough of a game.
func (a *App) RenamePlaythrough(adapter, title, id, name string) *Synced {
	return a.playthrough(daemon.PlaythroughRequest{Adapter: adapter, TitleID: title, ID: id, Name: name})
}

func (a *App) playthrough(req daemon.PlaythroughRequest) *Synced {
	return a.changed(func(ctx context.Context) error {
		_, err := a.ops.PutPlaythrough(ctx, req)
		return err
	})
}

// changed runs a change of the library, then describes the games again: what
// the change wrote shows there. A save that waits for its emulator to be
// closed is pending, as after a synchronisation.
func (a *App) changed(do func(context.Context) error) *Synced {
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		return daemon.SyncResult{}, do(ctx)
	}, false)
}

// Sides are the versions of a game among which the player chooses.
type Sides struct {
	// List is a JSON array of sideView.
	List    string
	Problem string
}

// sideView is a version of a game in conflict, for the player to recognise it.
// No date tells which one is the right one (INV-16).
type sideView struct {
	Version string `json:"version"`
	// Here: this console sent it.
	Here   bool   `json:"here"`
	Device string `json:"device"`
	// Played is the length of its session in milliseconds, 0 when unknown.
	Played int64 `json:"played"`
	// Received is when the Service received it, in milliseconds since 1970, 0
	// when unknown.
	Received int64 `json:"received"`
	Size     int64 `json:"size"`
}

// Sides lists the versions in conflict of the Save key (gameView.Key).
func (a *App) Sides(key string) *Sides {
	ctx, done := a.call()
	defer done()
	out := &Sides{List: "[]"}
	res, err := a.ops.Conflicts(ctx)
	switch {
	case err != nil:
		out.Problem = problem(err)
		return out
	case res.Offline:
		out.Problem = ProblemOffline
		return out
	}
	for _, c := range res.Conflicts {
		if keyText(c.Key) != key {
			continue
		}
		list := []sideView{}
		for _, v := range c.Versions {
			s := sideView{Version: v.VersionID, Here: v.ThisDevice, Device: v.DeviceName}
			if v.SessionDurationMS != nil {
				s.Played = *v.SessionDurationMS
			}
			if v.ReceivedAt != nil {
				s.Received = v.ReceivedAt.UnixMilli()
			}
			if v.SizeBytes != nil {
				s.Size = *v.SizeBytes
			}
			list = append(list, s)
		}
		raw, err := json.Marshal(list)
		if err != nil {
			out.Problem = ProblemGeneric
			return out
		}
		out.List = string(raw)
		return out
	}
	out.Problem = ProblemConflictClosed
	return out
}

// Decide goes on with a version of a game in conflict (INV-4). With both, each
// other one becomes a playthrough of its own.
func (a *App) Decide(version string, both bool) *Synced {
	return a.synced(func(ctx context.Context) (daemon.SyncResult, error) {
		decide := a.ops.Resolve
		if both {
			decide = a.ops.ResolveKeepBoth
		}
		res, err := decide(ctx, version)
		return res.Sync, err
	}, false)
}
