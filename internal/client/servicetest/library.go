package servicetest

import (
	"cmp"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"

	"github.com/roketag33/syncsave/internal/protocol"
)

// libraryState is the libraries of the fake Service (AD-25), per Player id,
// with the failures a test asked for.
type libraryState struct {
	players map[string]*protocol.Library
	// reads and writes count the requests that reached the handlers.
	reads, writes int
	// failNext is the answer of the next write; refuse the one of every
	// request while set; loseNext applies the next write without its answer.
	failNext *failure
	refuse   *failure
	loseNext bool
}

// Library returns the library of a Player, as GET /v1/library serves it;
// its lists are never nil.
func (s *Service) Library(player string) protocol.Library {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneLibrary(s.libraryOf(player))
}

// ActivePlaythrough returns the id of the active Playthrough of a Game in a
// Profile, protocol.MainID when none was chosen.
func (s *Service) ActivePlaythrough(player, profileID string, key protocol.SaveKey) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return activeIn(s.libraryOf(player), profileID, key)
}

// LibraryReads returns the number of GET /v1/library received with a valid
// token, whatever the answer.
func (s *Service) LibraryReads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.library.reads
}

// LibraryWrites returns the number of writes to a library (profiles,
// playthroughs, active) received with a valid token, whatever the answer.
func (s *Service) LibraryWrites() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.library.writes
}

// FailNextLibraryWrite makes the next write to a library answer status with
// a problem of code; nothing is kept.
func (s *Service) FailNextLibraryWrite(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.library.failNext = &failure{status: status, code: code}
}

// LoseNextLibraryWrite makes the next write to a library be applied, then
// closes the connection without its answer.
func (s *Service) LoseNextLibraryWrite() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.library.loseNext = true
}

// RefuseLibrary makes every request on /v1/library answer status with a
// problem of code, as a Service older than AD-25 answers 404 not_found;
// status 0 undoes it.
func (s *Service) RefuseLibrary(status int, code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.library.refuse = nil
	if status != 0 {
		s.library.refuse = &failure{status: status, code: code}
	}
}

// libraryOf returns the library of a Player, created empty; s.mu is held.
func (s *Service) libraryOf(player string) *protocol.Library {
	if s.library.players == nil {
		s.library.players = map[string]*protocol.Library{}
	}
	lib := s.library.players[player]
	if lib == nil {
		lib = &protocol.Library{}
		s.library.players[player] = lib
	}
	return lib
}

func cloneLibrary(l *protocol.Library) protocol.Library {
	return protocol.Library{
		Revision:     l.Revision,
		Profiles:     append([]protocol.Profile{}, l.Profiles...),
		Playthroughs: append([]protocol.Playthrough{}, l.Playthroughs...),
		Active:       append([]protocol.ActivePlaythrough{}, l.Active...),
	}
}

func (s *Service) getLibrary(w http.ResponseWriter, r *http.Request, d device) {
	s.mu.Lock()
	s.library.reads++
	refuse, lib := s.library.refuse, cloneLibrary(s.libraryOf(d.player))
	s.mu.Unlock()
	if refuse != nil {
		problem(w, refuse.status, refuse.code)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	if values, ok := query["revision"]; ok {
		known, err := strconv.ParseUint(values[0], 10, 63)
		if err != nil || len(values) != 1 {
			problem(w, http.StatusBadRequest, protocol.CodeInvalidRequest)
			return
		}
		if int64(known) == lib.Revision {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	writeJSON(w, http.StatusOK, lib)
}

func (s *Service) putProfile(w http.ResponseWriter, r *http.Request, d device) {
	writeLibrary(s, w, r, d, applyProfile)
}

func (s *Service) putPlaythrough(w http.ResponseWriter, r *http.Request, d device) {
	writeLibrary(s, w, r, d, applyPlaythrough)
}

func (s *Service) putActive(w http.ResponseWriter, r *http.Request, d device) {
	writeLibrary(s, w, r, d, applyActive)
}

// writeLibrary is a write to the library of the Player of the token, with
// the rules of the Service: strict JSON, Validate, then apply, which changes
// the library or gives the refusal. The revision grows only on a change.
// The fake Service has no cap on the archived entries.
func writeLibrary[T interface{ Validate() error }](s *Service, w http.ResponseWriter, r *http.Request, d device,
	apply func(*protocol.Library, T) (changed bool, refusal *failure)) {
	s.mu.Lock()
	s.library.writes++
	fail, lose := s.library.refuse, false
	if fail == nil {
		fail, lose = s.library.failNext, s.library.loseNext
		s.library.failNext, s.library.loseNext = nil, false
	}
	s.mu.Unlock()
	if fail != nil {
		problem(w, fail.status, fail.code)
		return
	}
	answer := w
	if lose {
		answer = httptest.NewRecorder()
		defer func() { panic(http.ErrAbortHandler) }() // closes the connection
	}
	var in T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Validate() != nil {
		problem(answer, http.StatusBadRequest, protocol.CodeInvalidRequest)
		return
	}
	s.mu.Lock()
	lib := s.libraryOf(d.player)
	changed, refusal := apply(lib, in)
	if changed {
		lib.Revision++
	}
	out := cloneLibrary(lib)
	s.mu.Unlock()
	if refusal != nil {
		problem(answer, refusal.status, refusal.code)
		return
	}
	writeJSON(answer, http.StatusOK, out)
}

func applyProfile(lib *protocol.Library, p protocol.Profile) (bool, *failure) {
	if p.ID == protocol.MainID && p.Archived {
		return false, &failure{http.StatusConflict, protocol.CodeMainProfile}
	}
	i := slices.IndexFunc(lib.Profiles, func(o protocol.Profile) bool { return o.ID == p.ID })
	if i >= 0 && lib.Profiles[i] == p {
		return false, nil
	}
	if p.ID != protocol.MainID {
		if i < 0 && slices.ContainsFunc(lib.Playthroughs, func(o protocol.Playthrough) bool { return o.ID == p.ID }) {
			return false, &failure{http.StatusConflict, protocol.CodeLibraryIDTaken}
		}
		shown := 1 // main
		for _, o := range lib.Profiles {
			if o.ID != protocol.MainID && !o.Archived {
				shown++
			}
		}
		if !p.Archived && (i < 0 || lib.Profiles[i].Archived) && shown >= protocol.MaxProfiles {
			return false, &failure{http.StatusConflict, protocol.CodeTooManyProfiles}
		}
	}
	if i < 0 {
		lib.Profiles = append(lib.Profiles, p)
	} else {
		lib.Profiles[i] = p
	}
	return true, nil
}

func applyPlaythrough(lib *protocol.Library, p protocol.Playthrough) (bool, *failure) {
	if !hasProfile(lib, p.ProfileID) {
		return false, &failure{http.StatusNotFound, protocol.CodeUnknownProfile}
	}
	sameGame := func(o protocol.Playthrough) bool { return o.ProfileID == p.ProfileID && o.Key == p.Key }
	i := slices.IndexFunc(lib.Playthroughs, func(o protocol.Playthrough) bool {
		return o.ID == p.ID && (p.ID != protocol.MainID || sameGame(o))
	})
	if i >= 0 && !sameGame(lib.Playthroughs[i]) ||
		p.ID != protocol.MainID && hasProfile(lib, p.ID) {
		return false, &failure{http.StatusConflict, protocol.CodeLibraryIDTaken}
	}
	if i >= 0 && lib.Playthroughs[i] == p {
		return false, nil
	}
	wasShown := p.ID == protocol.MainID
	if i >= 0 {
		wasShown = !lib.Playthroughs[i].Archived
	}
	if !p.Archived && !wasShown {
		shown := 1 // main, unless its entry is archived
		for _, o := range lib.Playthroughs {
			switch {
			case !sameGame(o):
			case o.ID == protocol.MainID && o.Archived:
				shown--
			case o.ID != protocol.MainID && !o.Archived:
				shown++
			}
		}
		if shown >= protocol.MaxPlaythroughs {
			return false, &failure{http.StatusConflict, protocol.CodeTooManyPlaythroughs}
		}
	}
	if i < 0 {
		lib.Playthroughs = append(lib.Playthroughs, p)
	} else {
		lib.Playthroughs[i] = p
	}
	if p.Archived && wasShown && activeIn(lib, p.ProfileID, p.Key) == p.ID {
		// Main, or the oldest Playthrough left when main is archived, or
		// main all the same when none is left.
		next := protocol.MainID
		if slices.ContainsFunc(lib.Playthroughs, func(o protocol.Playthrough) bool {
			return sameGame(o) && o.ID == protocol.MainID && o.Archived
		}) {
			if j := slices.IndexFunc(lib.Playthroughs, func(o protocol.Playthrough) bool { return sameGame(o) && !o.Archived }); j >= 0 {
				next = lib.Playthroughs[j].ID
			}
		}
		setActiveIn(lib, protocol.ActivePlaythrough{ProfileID: p.ProfileID, Key: p.Key, PlaythroughID: next})
	}
	return true, nil
}

func applyActive(lib *protocol.Library, a protocol.ActivePlaythrough) (bool, *failure) {
	if !hasProfile(lib, a.ProfileID) {
		return false, &failure{http.StatusNotFound, protocol.CodeUnknownProfile}
	}
	i := slices.IndexFunc(lib.Playthroughs, func(o protocol.Playthrough) bool {
		return o.ID == a.PlaythroughID && o.ProfileID == a.ProfileID && o.Key == a.Key
	})
	if i < 0 && a.PlaythroughID != protocol.MainID || i >= 0 && lib.Playthroughs[i].Archived {
		return false, &failure{http.StatusNotFound, protocol.CodeUnknownPlaythrough}
	}
	return setActiveIn(lib, a), nil
}

func hasProfile(lib *protocol.Library, id string) bool {
	return id == protocol.MainID || slices.ContainsFunc(lib.Profiles, func(o protocol.Profile) bool { return o.ID == id })
}

func activeIn(lib *protocol.Library, profileID string, key protocol.SaveKey) string {
	for _, a := range lib.Active {
		if a.ProfileID == profileID && a.Key == key {
			return a.PlaythroughID
		}
	}
	return protocol.MainID
}

// setActiveIn writes the active Playthrough of a Game, in the order of the
// Service, and reports whether it changed.
func setActiveIn(lib *protocol.Library, a protocol.ActivePlaythrough) bool {
	if activeIn(lib, a.ProfileID, a.Key) == a.PlaythroughID {
		return false
	}
	lib.Active = slices.DeleteFunc(lib.Active, func(o protocol.ActivePlaythrough) bool {
		return o.ProfileID == a.ProfileID && o.Key == a.Key
	})
	lib.Active = append(lib.Active, a)
	slices.SortFunc(lib.Active, func(x, y protocol.ActivePlaythrough) int {
		return cmp.Or(cmp.Compare(x.ProfileID, y.ProfileID), cmp.Compare(x.Key.System, y.Key.System),
			cmp.Compare(x.Key.TitleID, y.Key.TitleID), cmp.Compare(x.Key.FormatFamily, y.Key.FormatFamily),
			cmp.Compare(x.Key.Slot, y.Key.Slot))
	})
	return true
}
