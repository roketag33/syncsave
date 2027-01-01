package covers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"
)

const (
	// maxKept and maxKeptBytes bound the covers kept, maxCover one of them,
	// maxList the games removed or without a cover, and maxIndex their list.
	maxKept      = 2000
	maxKeptBytes = 256 << 20
	maxCover     = 1 << 20
	maxList      = 4000
	maxIndex     = 4 << 20

	indexName = "index.json"

	// pause is between two requests for one game; firstRetry and lastRetry
	// bound the wait after a failure, doubled each time.
	pause      = time.Second
	firstRetry = 5 * time.Minute
	lastRetry  = 6 * time.Hour
	// offlineRetry bounds it when nothing answered: most often, the device has no
	// network for now.
	offlineRetry = 15 * time.Minute
)

// Ref names a game on this device; it never leaves it.
type Ref struct {
	System string `json:"system"`
	Title  string `json:"title"`
}

// Kept is a downloaded cover: ID is the hash of the PNG, Source the id of where
// it comes from.
type Kept struct {
	Ref
	ID     string `json:"id"`
	Source string `json:"source"`
	Size   int64  `json:"size"`
}

// missed is a game without a cover: Key sums up what it was looked for with.
type missed struct {
	Ref
	Key string `json:"key"`
}

// index is what the device keeps.
type index struct {
	Allowed  bool     `json:"allowed"`
	Answered bool     `json:"answered"`
	Shown    bool     `json:"shown"`
	Language string   `json:"language,omitempty"`
	Removed  []Ref    `json:"removed,omitempty"`
	Kept     []Kept   `json:"kept,omitempty"`
	Missed   []missed `json:"missed,omitempty"`
}

// Settings are the answer of the player and what the shelf shows.
type Settings struct {
	Allowed, Answered, Shown bool
	// Language is the one of the player, two letters, "" when unknown.
	Language string
}

// Store keeps the covers of a device in a folder, with the answer of the player.
// It is safe for concurrent use; no request holds its lock.
type Store struct {
	dir    string
	client *Client
	// now is a monotonic clock, and sleep waits on it.
	now   func() time.Duration
	sleep func(context.Context, time.Duration) error

	mu     sync.Mutex
	loaded bool
	index
	// stop cancels the requests in progress; asked counts the changes of the
	// answer, so that none of an earlier one is kept.
	stop  context.CancelFunc
	asked int
	// waits are, by source, when it may be asked again, and fails its failures
	// in a row.
	waits map[string]time.Duration
	fails map[string]int
}

// Open returns the store of the folder dir, which is made when a cover is kept.
func Open(dir string, client *Client, now func() time.Duration, sleep func(context.Context, time.Duration) error) *Store {
	return &Store{dir: dir, client: client, now: now, sleep: sleep, waits: map[string]time.Duration{}, fails: map[string]int{}}
}

var idForm = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidLanguage reports whether s is a language of two letters.
func ValidLanguage(s string) bool {
	return len(s) == 2 && s[0] >= 'a' && s[0] <= 'z' && s[1] >= 'a' && s[1] <= 'z'
}

// load reads the list once. One that cannot be read starts from nothing: the
// player has not agreed. Called with mu held.
func (s *Store) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	raw, err := readBounded(filepath.Join(s.dir, indexName), maxIndex)
	if err != nil {
		return
	}
	var in index
	if json.Unmarshal(raw, &in) != nil {
		return
	}
	in.Kept = slices.DeleteFunc(in.Kept, func(k Kept) bool { return !idForm.MatchString(k.ID) || k.Size < 0 || k.Size > maxCover })
	in.Kept = in.Kept[:min(len(in.Kept), maxKept)]
	if !ValidLanguage(in.Language) {
		in.Language = ""
	}
	s.index = in
}

// save writes the list, then removes the covers it does not name. Called with mu
// held.
func (s *Store) save() error {
	raw, err := json.Marshal(s.index)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := writeWhole(filepath.Join(s.dir, indexName), raw); err != nil {
		return err
	}
	named := map[string]bool{indexName: true}
	for _, k := range s.Kept {
		named[k.ID+".png"] = true
	}
	entries, _ := os.ReadDir(s.dir)
	for _, e := range entries {
		if !named[e.Name()] && !e.IsDir() {
			_ = os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
	return nil
}

// Settings gives what the player chose.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return Settings{s.Allowed, s.Answered, s.Shown, s.Language}
}

// Set keeps what the player chose; nil leaves a choice as it is. Without their
// agreement, the covers downloaded go, with the memory of those not found; the
// ones they removed stay removed. Nothing in progress survives a no, nor the
// cartridges.
func (s *Store) Set(allowed, shown *bool, language string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	before := s.index
	if allowed != nil {
		s.Allowed, s.Answered = *allowed, true
		if !*allowed {
			s.Kept, s.Missed = nil, nil
		}
	}
	if shown != nil {
		s.Shown = *shown
	}
	if ValidLanguage(language) {
		s.Language = language
	}
	if !s.Allowed || !s.Shown {
		s.asked++
		if s.stop != nil {
			s.stop()
		}
	}
	if err := s.save(); err != nil {
		if allowed == nil || *allowed {
			s.index = before
		} // a no holds in memory even when the disk refuses it
		return err
	}
	return nil
}

// Of gives the downloaded cover of a game.
func (s *Store) Of(r Ref) (Kept, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if i := s.find(r); i >= 0 {
		return s.Kept[i], true
	}
	return Kept{}, false
}

func (s *Store) find(r Ref) int {
	return slices.IndexFunc(s.Kept, func(k Kept) bool { return k.Ref == r })
}

// Read gives a downloaded cover by its id; false when there is none, or when the
// file is not what its name says.
func (s *Store) Read(id string) ([]byte, bool) {
	s.mu.Lock()
	s.load()
	known := slices.ContainsFunc(s.Kept, func(k Kept) bool { return k.ID == id })
	s.mu.Unlock()
	if !known {
		return nil, false
	}
	data, err := readBounded(filepath.Join(s.dir, id+".png"), maxCover)
	if sum := sha256.Sum256(data); err != nil || hex.EncodeToString(sum[:]) != id {
		return nil, false
	}
	return data, true
}

// Remove removes the cover of a game for good; false when it has none.
func (s *Store) Remove(r Ref) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	i := s.find(r)
	if i < 0 {
		return false, nil
	}
	s.Kept = slices.Delete(s.Kept, i, i+1)
	s.Removed = append(s.Removed, r)
	s.Removed = s.Removed[max(0, len(s.Removed)-maxList):]
	return true, s.save()
}

// Keep drops the covers of the games that stays says no to.
func (s *Store) Keep(stays func(Ref) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	n := len(s.Kept)
	s.Kept = slices.DeleteFunc(s.Kept, func(k Kept) bool { return !stays(k.Ref) })
	if len(s.Kept) == n {
		return nil
	}
	return s.save()
}

// keyOf sums up what a game is looked for with.
func keyOf(src []Source, stamp, lang string) string {
	h := sha256.New()
	for _, s := range src {
		fmt.Fprintf(h, "%s\x00", s.ID)
	}
	fmt.Fprintf(h, "%s\x00%s", stamp, lang)
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Wants reports whether the cover of a game is still to be looked for, and may
// be now. stamp changes when what it is looked for with may have changed.
func (s *Store) Wants(r Ref, src []Source, stamp string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	return s.Allowed && s.Shown && len(s.ready(src)) > 0 && s.find(r) < 0 && !slices.Contains(s.Removed, r) &&
		!slices.Contains(s.Missed, missed{r, keyOf(src, stamp, s.Language)}) && len(s.Kept) < maxKept && s.size() < maxKeptBytes
}

func (s *Store) size() (n int64) {
	for _, k := range s.Kept {
		n += k.Size
	}
	return n
}

// ready are the sources that did not ask to wait. All are asked again together:
// a game is not given up before each one answered.
func (s *Store) ready(src []Source) []Source {
	for _, one := range src {
		if s.now() < s.waits[one.ID] {
			return nil
		}
	}
	return src
}

// Fetch looks for the cover of a game, one request at a time; mayAsk tells before
// each one whether it may leave (no game runs, the source is still allowed). It
// reports whether a request left. A failure is remembered, and never returned:
// it decides only when to ask again.
func (s *Store) Fetch(ctx context.Context, r Ref, stamp string, g Game, src []Source, mayAsk func() bool) (sent bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	s.load()
	if !s.Allowed || !s.Shown || s.stop != nil {
		s.mu.Unlock()
		return false
	}
	lang, asked := s.Language, s.asked
	s.stop = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.stop = nil
		s.mu.Unlock()
	}()

	for _, one := range src {
		for _, address := range one.Requests(g, lang) {
			if sent && s.sleep(ctx, pause) != nil {
				return sent
			}
			if !mayAsk() || !s.still(asked) {
				return sent
			}
			sent = true
			data, err := s.client.Get(ctx, address)
			switch {
			case err == nil && len(data) <= maxCover:
				s.answered(one)
				s.keep(r, one, data, asked)
				return sent
			case err == nil || errors.Is(err, ErrNone):
				s.answered(one)
			default:
				if ctx.Err() == nil {
					s.failed(one, err)
				}
				return sent
			}
		}
	}
	s.miss(r, keyOf(src, stamp, lang), asked, sent)
	return sent
}

// still reports whether the player did not change their answer since.
func (s *Store) still(asked int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked == asked && s.Allowed && s.Shown
}

func (s *Store) answered(src Source) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.fails, src.ID)
}

func (s *Store) failed(src Source, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wait := min(firstRetry<<min(s.fails[src.ID], 10), lastRetry)
	var asks *WaitError
	var status statusError
	if errors.As(err, &asks) {
		wait = asks.For
	} else if !errors.As(err, &status) {
		wait = min(wait, offlineRetry)
	}
	s.fails[src.ID]++
	s.waits[src.ID] = s.now() + wait
}

// miss remembers a game without a cover, on the disk only when it took requests.
func (s *Store) miss(r Ref, key string, asked int, keep bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked != asked || !s.Allowed {
		return
	}
	s.Missed = slices.DeleteFunc(s.Missed, func(m missed) bool { return m.Ref == r })
	s.Missed = append(s.Missed, missed{r, key})
	s.Missed = s.Missed[max(0, len(s.Missed)-maxList):]
	if keep {
		_ = s.save() // not written: asked once more after a restart, no sooner
	}
}

func (s *Store) keep(r Ref, src Source, data []byte, asked int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked != asked || !s.Allowed || slices.Contains(s.Removed, r) || s.find(r) >= 0 {
		return
	}
	// The name on the disk is the hash of the picture drawn again: nothing of it
	// comes from the network.
	sum := sha256.Sum256(data)
	k := Kept{Ref: r, ID: hex.EncodeToString(sum[:]), Source: src.ID, Size: int64(len(data))}
	err := os.MkdirAll(s.dir, 0o700)
	if err == nil {
		err = writeWhole(filepath.Join(s.dir, k.ID+".png"), data)
	}
	if err == nil {
		s.Kept = append(s.Kept, k)
		if err = s.save(); err != nil {
			s.Kept = s.Kept[:len(s.Kept)-1]
		}
	}
	if err != nil {
		// A disk that refuses: the site is not asked again for nothing.
		s.waits[src.ID] = s.now() + lastRetry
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

func readBounded(p string, limit int64) ([]byte, error) {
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
