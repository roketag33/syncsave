package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/roketag33/syncsave/internal/client/state"
)

// The first synchronisation of a device (story 6.1, OKR-5, E06-REQ-31):
// the time between the first launch of the application on a device without
// an account and its first synchronisation that reached the Service, on the
// monotonic clock of the system (CLOCK_BOOTTIME on Linux), never on a date
// (INV-16). It is kept in state.json, and sent once to the telemetry relay
// of the Service only when the player agreed to the anonymous reports
// (story 4.5, telemetry.go, INV-19). A reboot in between makes the two
// readings incomparable: the measure is then marked interrupted, never
// completed.

// processBootID draws an id for the boot when the system gives none.
func processBootID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// MarkFirstLaunch records the first launch of the application: the boot id
// and the time since boot, once, on a device without an account. It does
// nothing once recorded, once linked, or when the boot clock cannot be read.
func (o *Ops) MarkFirstLaunch(_ context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return err
	}
	if st.Enrolled() || st.FirstLaunch != nil {
		return nil
	}
	since, err := o.cfg.BootTime()
	if err != nil {
		o.cfg.Logger.Warn("the boot clock cannot be read: the first synchronisation is not measured")
		return nil
	}
	st.FirstLaunch = &state.FirstLaunch{BootID: o.cfg.BootID(), SinceBootMS: since.Milliseconds()}
	return o.save(st)
}

// measureFirstSync completes the measure of the first synchronisation after
// a run that reached the Service: the duration when the boot is the one of
// the first launch, else the measure is interrupted.
func (o *Ops) measureFirstSync(st *state.State) {
	fl := st.FirstLaunch
	if fl == nil || !st.Enrolled() || st.FirstSyncDurationMS != nil || st.FirstSyncInterrupted {
		return
	}
	since, err := o.cfg.BootTime()
	if err != nil || o.cfg.BootID() != fl.BootID || since.Milliseconds() < fl.SinceBootMS {
		st.FirstSyncInterrupted = true
		return
	}
	d := since.Milliseconds() - fl.SinceBootMS
	st.FirstSyncDurationMS = &d
	o.cfg.Logger.Info("first synchronisation measured", "first_sync_duration_ms", d)
}
