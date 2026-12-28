package daemon

import (
	"context"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// AccountState is the link of this Device to its account and its licence,
// without any emulator nor Save (story 10.3): the Android application shows
// it before the player authorises a folder.
type AccountState struct {
	// Linked is true while this Device holds a device token.
	Linked bool
	// Removed is true when the Service no longer knows that token: the
	// Device was removed from its account, and may create or join another.
	Removed bool
	// DeviceName is the name the Service gives this Device, "" while it was
	// not asked.
	DeviceName string
	Licence    LicenceStatus
}

// AccountState reads the state of this Device, without any network call.
func (o *Ops) AccountState(_ context.Context) (AccountState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return AccountState{}, err
	}
	return o.accountState(st), nil
}

func (o *Ops) accountState(st *state.State) AccountState {
	return AccountState{Linked: st.Enrolled(), Licence: o.licenceStatus(st)}
}

// RefreshAccount asks the Service for this Device and renews its licence
// token. It reads no emulator folder and is not a synchronisation: it
// completes no measure of the first one (OKR-5). A Service out of reach
// changes nothing (service_unreachable).
func (o *Ops) RefreshAccount(ctx context.Context) (AccountState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return AccountState{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return AccountState{}, err
	}
	dev, err := c.Device(ctx)
	if service.IsCode(err, protocol.CodeInvalidDeviceToken) {
		out := o.accountState(st)
		out.Removed = true
		return out, nil
	}
	if err != nil {
		return AccountState{}, accountError(err, "describe this device")
	}
	// The Service answered: what renewLicence asks for.
	o.fresh = true
	o.renewLicence(ctx, c, st)
	o.fresh = false
	if err := o.save(st); err != nil {
		return AccountState{}, err
	}
	out := o.accountState(st)
	out.DeviceName = dev.Name
	return out, nil
}
