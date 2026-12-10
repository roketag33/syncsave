package daemon

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/catalogsign"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Origins of the catalogue in use (CatalogResult.Origin).
const (
	// OriginEmbedded: the catalogue of the binary (or of Config.Catalog).
	OriginEmbedded = "embedded"
	// OriginReceived: a signed catalogue received from the Service.
	OriginReceived = "received"
)

// CatalogFile is the signed catalogue the Daemon keeps in its state folder,
// as received: its signature is checked again at every start (E03-REQ-14,
// E03-REQ-15). Assumption, to be confirmed by the user: kept apart from
// state.json and checked again at each opening.
const CatalogFile = "catalog.signed.json"

// DefaultCatalogEvery is the period of the catalogue check (E03-REQ-07).
const DefaultCatalogEvery = 24 * time.Hour

// catalogRetry is the wait after a failed check, when shorter than
// CatalogEvery. Assumption, to be confirmed by the user: 1 h.
const catalogRetry = time.Hour

// Codes of the catalogue checks of the Daemon, besides those of
// internal/core/catalogsign.
const (
	// CodeCatalogChangesKeys: the received catalogue changes the key fields
	// of an Adapter of the catalogue in use, which would rename its Saves
	// (AD-09).
	CodeCatalogChangesKeys = "catalog_changes_keys"
	// CodeCatalogNotNewer: the received catalogue is not newer than the one
	// in use (E03-REQ-12).
	CodeCatalogNotNewer = protocol.CodeCatalogNotNewer
)

// CatalogResult describes the catalogue of Adapters in use (E03-REQ-16).
type CatalogResult struct {
	// Version is the catalog_version in use.
	Version int `json:"version"`
	// Origin is "embedded" or "received".
	Origin string `json:"origin"`
	// EmbeddedVersion is the catalog_version of the catalogue of the binary.
	EmbeddedVersion int `json:"embedded_version"`
	// NewEmulators are the emulators the catalogue in use made the Daemon
	// find when it was accepted, which the catalogue before did not
	// (E03-REQ-17); never null.
	NewEmulators []NewEmulator `json:"new_emulators"`
	// LastCheck is the outcome of the last check; absent before the first.
	LastCheck *state.CatalogCheck `json:"last_check,omitempty"`
}

// NewEmulator is an emulator found thanks to an accepted catalogue.
type NewEmulator struct {
	Adapter        string `json:"adapter"`
	DisplayName    string `json:"display_name"`
	CatalogVersion int    `json:"catalog_version"`
}

// loadCatalog sets the catalogue in use at start: the signed catalogue kept
// in the state folder when it is still valid and newer than the embedded
// one, otherwise the embedded one.
func (o *Ops) loadCatalog() {
	o.embedded = o.cfg.Catalog
	o.cat, o.origin = o.embedded, OriginEmbedded
	o.catView.Store(o.cat)
	raw, err := os.ReadFile(filepath.Join(o.cfg.StateDir, CatalogFile))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		o.cfg.Logger.Warn("stored catalogue unreadable: the embedded catalogue stays in use")
		return
	}
	checked, err := catalogsign.Check(raw, o.cfg.TrustedKeys, o.cfg.DaemonVersion)
	if err != nil {
		o.cfg.Logger.Warn("stored catalogue discarded", "code", catalogsign.CodeOf(err))
		return
	}
	v := checked.Catalog.CatalogVersion
	if v <= o.embedded.CatalogVersion {
		// A normal state after an update of the binary: Debug, so that each
		// CLI command running the operations in its own process stays quiet.
		o.cfg.Logger.Debug("stored catalogue not newer than the embedded one", "catalog_version", v, "embedded_version", o.embedded.CatalogVersion)
		return
	}
	if err := checked.Catalog.KeepsKeysOf(o.embedded); err != nil {
		o.cfg.Logger.Warn("stored catalogue discarded", "code", CodeCatalogChangesKeys, "catalog_version", v)
		return
	}
	o.cat, o.origin = checked.Catalog, OriginReceived
	o.catView.Store(o.cat)
}

// Catalog describes the catalogue in use (E03-REQ-16, E03-REQ-17).
func (o *Ops) Catalog(_ context.Context) (CatalogResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return CatalogResult{}, err
	}
	return o.catalogResult(st), nil
}

func (o *Ops) catalogResult(st *state.State) CatalogResult {
	res := CatalogResult{
		Version: o.cat.CatalogVersion, Origin: o.origin, EmbeddedVersion: o.embedded.CatalogVersion,
		NewEmulators: []NewEmulator{},
	}
	if st.Catalog == nil {
		return res
	}
	if c := st.Catalog.LastCheck; c != nil {
		check := *c
		res.LastCheck = &check
	}
	// Only the emulators of the catalogue in use: a stored catalogue
	// discarded since does not name them any more.
	for _, e := range st.Catalog.NewEmulators {
		if e.CatalogVersion != o.cat.CatalogVersion {
			continue
		}
		if a, ok := o.cat.Lookup(e.Adapter); ok {
			res.NewEmulators = append(res.NewEmulators, NewEmulator{Adapter: a.ID, DisplayName: a.DisplayName, CatalogVersion: e.CatalogVersion})
		}
	}
	return res
}

// CatalogTick checks the signed catalogue when it is due: at the first call
// of the process, then every CatalogEvery on Config.CatalogClock, or 1 h
// after a failed check (E03-REQ-07, INV-16). It asks nothing before the
// Device is enrolled. A Service that does not answer is an outcome kept in
// state.json, not an error; errors are local failures.
func (o *Ops) CatalogTick(ctx context.Context) error {
	req, _, err := o.beginCatalogCheck(false)
	if err != nil || req == nil {
		return err
	}
	_, err = o.endCatalogCheck(req.fetch(ctx))
	return err
}

// CheckCatalog asks the Service for a newer signed catalogue now and applies
// it when it is valid (E03-REQ-08 to E03-REQ-13). Before enrolment it asks
// nothing.
func (o *Ops) CheckCatalog(ctx context.Context) (CatalogResult, error) {
	req, res, err := o.beginCatalogCheck(true)
	if err != nil || req == nil {
		return res, err
	}
	return o.endCatalogCheck(req.fetch(ctx))
}

// catalogRequest is a check of the catalogue begun under o.mu: the client
// of the Service and the version in use when it began. The request itself
// runs without o.mu, so that a slow Service (up to the call timeout) never
// delays a prepare of the launcher nor any other operation.
type catalogRequest struct {
	client  *service.Client
	version int
}

// catalogAnswer is what the Service answered.
type catalogAnswer struct {
	raw         []byte
	notModified bool
	err         error
}

func (r *catalogRequest) fetch(ctx context.Context) catalogAnswer {
	raw, notModified, err := r.client.Catalog(ctx, `"`+strconv.Itoa(r.version)+`"`)
	return catalogAnswer{raw: raw, notModified: notModified, err: err}
}

// beginCatalogCheck, under o.mu, decides whether to ask the Service: when
// the check is due (or force) and the Device is enrolled. It then records
// the moment of the request and returns it; otherwise req is nil and res
// describes the catalogue in use.
func (o *Ops) beginCatalogCheck(force bool) (req *catalogRequest, res CatalogResult, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !force && o.catChecked {
		every := o.cfg.CatalogEvery
		if o.catFailed && every > catalogRetry {
			every = catalogRetry
		}
		if o.cfg.CatalogClock.Now()-o.catLast < every {
			return nil, CatalogResult{}, nil
		}
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return nil, CatalogResult{}, err
	}
	if !st.Enrolled() {
		return nil, o.catalogResult(st), nil
	}
	o.catChecked, o.catLast, o.catFailed = true, o.cfg.CatalogClock.Now(), false
	c, err := o.client(st)
	if err != nil {
		o.catFailed = true
		return nil, o.catalogResult(st), err
	}
	return &catalogRequest{client: c, version: o.cat.CatalogVersion}, CatalogResult{}, nil
}

// endCatalogCheck, under o.mu again, reads the state anew (another
// operation may have saved it during the request), judges the answer
// against the catalogue in use now, which a concurrent check may have
// raised, applies it, records the outcome and saves the state.
func (o *Ops) endCatalogCheck(ans catalogAnswer) (CatalogResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		o.catFailed = true
		return CatalogResult{}, err
	}
	if !st.Enrolled() {
		// The Device left its account during the request: nothing is kept.
		return o.catalogResult(st), nil
	}
	err = o.checkCatalog(st, ans)
	return o.catalogResult(st), err
}

// checkCatalog judges an answer of the Service, records the outcome in st
// and saves it. A 304 names the version in use when the request began: the
// catalogue in use now is that one or a newer one.
func (o *Ops) checkCatalog(st *state.State, ans catalogAnswer) error {
	raw, notModified, err := ans.raw, ans.notModified, ans.err
	var (
		check    state.CatalogCheck
		accepted []state.NewEmulator
		applied  bool
		failure  error
	)
	var pe *service.ProblemError
	switch {
	case err == nil && notModified:
		check = state.CatalogCheck{Outcome: state.CatalogIgnored, Code: CodeCatalogNotNewer}
	case err == nil:
		check, accepted, applied, failure = o.receiveCatalog(st, raw)
	case errors.As(err, &pe) && pe.Status == 404:
		// catalog_not_found, or a Service older than the catalogues.
		check = state.CatalogCheck{Outcome: state.CatalogNonePublished}
	case errors.As(err, &pe):
		check = state.CatalogCheck{Outcome: state.CatalogServiceError, Code: pe.Problem.Code}
		o.catFailed = true
	default:
		check = state.CatalogCheck{Outcome: state.CatalogUnreachable, Code: CodeServiceUnreachable}
		o.catFailed = true
	}
	if failure != nil {
		o.catFailed = true
		return failure
	}
	if st.Catalog == nil {
		st.Catalog = &state.CatalogState{}
	}
	st.Catalog.LastCheck = &check
	if applied {
		// Replaced at each accepted catalogue. Assumption, to be confirmed by
		// the user: the list names what the last accepted catalogue brought.
		st.Catalog.NewEmulators = accepted
	}
	return o.save(st)
}

// receiveCatalog checks a received envelope and, when it is valid, newer and
// keeps the keys of the catalogue in use, keeps it in the state folder,
// switches to it and detects and binds again in this process (E03-REQ-13).
// applied tells whether the catalogue in use changed; failure is a local
// error, after which the catalogue in use did not change.
func (o *Ops) receiveCatalog(st *state.State, raw []byte) (check state.CatalogCheck, accepted []state.NewEmulator, applied bool, failure error) {
	checked, err := catalogsign.Check(raw, o.cfg.TrustedKeys, o.cfg.DaemonVersion)
	if err != nil {
		code := catalogsign.CodeOf(err)
		check = state.CatalogCheck{Outcome: state.CatalogRefused, Code: code}
		attrs := []any{"code", code}
		// The version is read only once the signature is verified.
		if opened, oerr := catalogsign.Open(raw, o.cfg.TrustedKeys); oerr == nil {
			if h, herr := adapters.ReadHeader(opened.Catalog); herr == nil {
				check.CatalogVersion = h.CatalogVersion
				attrs = append(attrs, "catalog_version", h.CatalogVersion)
			}
		}
		o.cfg.Logger.Warn("received catalogue refused", attrs...)
		return check, nil, false, nil
	}
	next := checked.Catalog
	v := next.CatalogVersion
	if v <= o.cat.CatalogVersion {
		return state.CatalogCheck{Outcome: state.CatalogIgnored, Code: CodeCatalogNotNewer, CatalogVersion: v}, nil, false, nil
	}
	// The keys of the Saves stay stable (AD-09): against the catalogue in
	// use, and against the embedded one that a discarded stored catalogue
	// falls back to.
	if next.KeepsKeysOf(o.cat) != nil || next.KeepsKeysOf(o.embedded) != nil {
		o.cfg.Logger.Warn("received catalogue refused", "code", CodeCatalogChangesKeys, "catalog_version", v)
		return state.CatalogCheck{Outcome: state.CatalogRefused, Code: CodeCatalogChangesKeys, CatalogVersion: v}, nil, false, nil
	}

	// What the catalogue in use finds now.
	before, err := o.detect(st)
	if err != nil {
		return check, nil, false, errors.New("the emulators cannot be detected: the received catalogue is not applied")
	}
	if err := os.MkdirAll(o.cfg.StateDir, 0o700); err != nil {
		return check, nil, false, errors.New("the state folder cannot be created: the received catalogue is not applied")
	}
	if err := state.WriteFileAtomic(filepath.Join(o.cfg.StateDir, CatalogFile), raw); err != nil {
		return check, nil, false, errors.New("the received catalogue cannot be kept in the state folder: it is not applied")
	}
	o.cat, o.origin = next, OriginReceived
	o.catView.Store(o.cat)
	o.cfg.Logger.Info("received catalogue accepted", "catalog_version", v, "key_id", checked.KeyID)
	check = state.CatalogCheck{Outcome: state.CatalogAccepted, CatalogVersion: v}
	accepted = []state.NewEmulator{}

	after, err := o.detectRecovered(st)
	if err != nil {
		// The catalogue is valid and kept: it stays in use; the next scan
		// detects again.
		o.cfg.Logger.Warn("the emulators cannot be detected with the received catalogue", "catalog_version", v)
		return check, accepted, true, nil
	}
	o.bind(st, after)
	found := map[string]bool{}
	for _, emu := range before.Emulators {
		found[emu.Adapter.ID] = true
	}
	for _, emu := range after.Emulators {
		if id := emu.Adapter.ID; !found[id] {
			accepted = append(accepted, state.NewEmulator{Adapter: id, CatalogVersion: v})
		}
	}
	slices.SortFunc(accepted, func(a, b state.NewEmulator) int { return strings.Compare(a.Adapter, b.Adapter) })
	for _, e := range accepted {
		o.cfg.Logger.Info("new emulator supported by the received catalogue", "adapter", e.Adapter, "catalog_version", v)
	}
	return check, accepted, true, nil
}
