package daemon

import (
	"context"
	"slices"

	"github.com/roketag33/syncsave/internal/client/state"
)

// The setup of the desktop application (story 4.5, ECR-10 to ECR-15): the
// account (story 7.1), the storage, the detection and the first upload. The
// Daemon keeps what must outlive the window in state.json: the agreement to
// the anonymous reports, the storage chosen, the setup still to end. It
// writes no save: the first upload is a synchronisation (POST /v1/sync) and
// the Conflicts it finds are decided by the player (INV-3, INV-4, INV-5,
// INV-17).

// StorageService is the storage kind of the archives kept by the Service.
const StorageService = "service"

// offeredStorages are the storages this Daemon offers during the setup.
// Assumption, to be confirmed by the user: until the connection screen of
// WebDAV and Nextcloud exists (E08, story 4.6), only the Service is offered.
var offeredStorages = []string{StorageService}

// SetupState is the setup of this Device as the Daemon keeps it. It never
// holds a token nor a path.
type SetupState struct {
	// Enrolled: this Device is linked to an account.
	Enrolled bool `json:"enrolled"`
	// SetupPending: the account was created or joined through this Daemon
	// and the player has not ended the setup yet.
	SetupPending bool `json:"setup_pending"`
	// ReportsConsent: the player agreed to the anonymous reports; false by
	// default (INV-19).
	ReportsConsent bool `json:"reports_consent"`
	// StorageKinds are the storages this Daemon offers.
	StorageKinds []string `json:"storage_kinds"`
	// StorageChosen: the storage was chosen and tested, or taken over from
	// the account by a Device linked by a code.
	StorageChosen bool `json:"storage_chosen"`
	// StorageNeeded: the setup waits for the choice of the storage.
	StorageNeeded bool `json:"storage_needed"`
	// FirstLaunchRecorded: the first launch of the application is recorded,
	// the start of the measure of the first synchronisation (OKR-5).
	FirstLaunchRecorded bool `json:"first_launch_recorded"`
	// FirstSyncDone: a synchronisation of this Device reached the Service.
	FirstSyncDone bool `json:"first_sync_done"`
	// FirstSyncDurationMS is the time from the first launch to the first
	// synchronisation that reached the Service, on the monotonic clock
	// (INV-16); nil when it is not measured.
	FirstSyncDurationMS *int64 `json:"first_sync_duration_ms"`
	// FirstSyncInterrupted: the device restarted during the measure.
	FirstSyncInterrupted bool `json:"first_sync_interrupted"`
	// FirstSyncReported: the relay of the Service accepted the event.
	FirstSyncReported bool `json:"first_sync_reported"`
}

// SetupExecutor runs the operations of the setup, in process (Ops) or
// through the local API (localapi.Client).
type SetupExecutor interface {
	// Setup gives the setup of this Device.
	Setup(ctx context.Context) (SetupState, error)
	// SetReportsConsent records the agreement of the player to the
	// anonymous reports, or its withdrawal (E04-REQ-61).
	SetReportsConsent(ctx context.Context, consent bool) (SetupState, error)
	// ChooseStorage tests and keeps a storage the Daemon offers
	// (E04-REQ-64, E04-REQ-67).
	ChooseStorage(ctx context.Context, kind string) (SetupState, error)
	// RecordFirstLaunch records the first launch of the application, the
	// start of the measure of the first synchronisation (E04-REQ-74).
	RecordFirstLaunch(ctx context.Context) (SetupState, error)
	// FinishSetup ends the setup (E04-REQ-80).
	FinishSetup(ctx context.Context) (SetupState, error)
}

var _ SetupExecutor = (*Ops)(nil)

// setupOf describes the setup kept in st.
func setupOf(st *state.State) SetupState {
	enrolled := st.Enrolled()
	s := SetupState{
		Enrolled:             enrolled,
		SetupPending:         enrolled && st.SetupPending,
		ReportsConsent:       st.ReportsConsent,
		StorageKinds:         slices.Clone(offeredStorages),
		StorageChosen:        st.StorageChosen,
		FirstLaunchRecorded:  st.FirstLaunch != nil,
		FirstSyncInterrupted: st.FirstSyncInterrupted,
		FirstSyncReported:    st.FirstSyncReported,
	}
	s.StorageNeeded = s.SetupPending && !st.StorageChosen
	if st.FirstSyncDurationMS != nil {
		d := *st.FirstSyncDurationMS
		s.FirstSyncDurationMS = &d
	}
	// A synchronisation reached the Service: the first one was measured or
	// interrupted, or the changes feed of the Service listed the account.
	s.FirstSyncDone = enrolled && (st.FirstSyncDurationMS != nil || st.FirstSyncInterrupted || st.AccountSavesListed)
	return s
}

// Setup gives the setup of this Device, without asking the Service.
func (o *Ops) Setup(_ context.Context) (SetupState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return SetupState{}, err
	}
	return setupOf(st), nil
}

// SetReportsConsent records the agreement to the anonymous reports, or its
// withdrawal: without it, no request goes to the telemetry relay (INV-19).
func (o *Ops) SetReportsConsent(_ context.Context, consent bool) (SetupState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return SetupState{}, err
	}
	if st.ReportsConsent != consent {
		st.ReportsConsent = consent
		if err := o.save(st); err != nil {
			return SetupState{}, err
		}
		o.cfg.Logger.Info("anonymous reports agreement recorded", "consent", consent)
	}
	return setupOf(st), nil
}

// ChooseStorage keeps the storage kind of the account after a test. The
// Service ("service") is tested by an authenticated call; a failure keeps
// nothing and answers the error of the Service as it is (E04-REQ-67). A
// kind this Daemon does not offer answers storage_not_offered.
func (o *Ops) ChooseStorage(ctx context.Context, kind string) (SetupState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !slices.Contains(offeredStorages, kind) {
		return SetupState{}, opErr(CodeStorageNotOffered, "this daemon does not offer the storage %q; it offers: %v", kind, offeredStorages)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return SetupState{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return SetupState{}, err
	}
	if _, err := c.Device(ctx); err != nil {
		return SetupState{}, accountError(err, "test the storage of the account")
	}
	if !st.StorageChosen {
		st.StorageChosen = true
		if err := o.save(st); err != nil {
			return SetupState{}, err
		}
	}
	o.cfg.Logger.Info("storage of the account chosen", "kind", kind)
	return setupOf(st), nil
}

// RecordFirstLaunch records the first launch of the application, once, on a
// device without an account (MarkFirstLaunch), and gives the setup.
func (o *Ops) RecordFirstLaunch(ctx context.Context) (SetupState, error) {
	if err := o.MarkFirstLaunch(ctx); err != nil {
		return SetupState{}, err
	}
	return o.Setup(ctx)
}

// FinishSetup ends the setup of a linked Device: the application then
// opens its main window. It writes no save.
func (o *Ops) FinishSetup(_ context.Context) (SetupState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return SetupState{}, err
	}
	if !st.Enrolled() {
		return SetupState{}, opErr(CodeNotEnrolled, "this device is not linked to an account: create one or join yours first")
	}
	if st.SetupPending {
		st.SetupPending = false
		if err := o.save(st); err != nil {
			return SetupState{}, err
		}
		o.cfg.Logger.Info("setup ended")
	}
	return setupOf(st), nil
}
