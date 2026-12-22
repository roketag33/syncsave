package daemon

import (
	"context"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Codes of the licence key (story 7.3). The codes of the Service pass as
// they are.
const (
	// CodeLicenceKeyInvalid: no licence nor preorder has this key, or its
	// purchase was refunded before it was attached to an account.
	CodeLicenceKeyInvalid = protocol.CodeLicenceKeyInvalid
	// CodeLicenceKeyOtherAccount: the key belongs to a licence attached to
	// another account; nothing was changed.
	CodeLicenceKeyOtherAccount = protocol.CodeLicenceKeyOtherAccount
	// CodeTooManyKeyAttempts: too many unknown keys from this network; the
	// Service refuses it for a while.
	CodeTooManyKeyAttempts = protocol.CodeTooManyKeyAttempts
)

// AccountLink is a single-use access link to the web account space of the
// Player of this Device. ExpiresAt is RFC 3339 in UTC, by the Service clock
// (INV-16): the Daemon passes it on and never decides on it.
type AccountLink struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at"`
}

// LicenceKeyRequest gives a licence key on this Device. ServerURL,
// DeviceName and DeviceType serve only when the Device has no account (or
// was removed from it): an empty ServerURL is then the Service the Device
// knows; DeviceName and DeviceType default as for AccountRequest.
type LicenceKeyRequest struct {
	ServerURL  string `json:"server_url"`
	DeviceName string `json:"device_name"`
	DeviceType string `json:"device_type"`
	LicenceKey string `json:"licence_key"`
}

// LicenceKeyResult is the outcome of a licence key: attached or
// already_attached for a linked Device; joined or created for a Device
// that had no account, which is now linked, with its Service, Player and
// Device.
type LicenceKeyResult struct {
	Outcome      string `json:"outcome"`
	LicenceState string `json:"licence_state"`
	ServerURL    string `json:"server_url,omitempty"`
	PlayerID     string `json:"player_id,omitempty"`
	DeviceID     string `json:"device_id,omitempty"`
	DeviceName   string `json:"device_name,omitempty"`
	DeviceType   string `json:"device_type,omitempty"`
}

// AccountLink asks the Service for a single-use access link to the web
// account space (POST /v1/account-links) and joins its path to the address
// of the Service the Device is linked to, which may hold a path prefix. A
// path that would leave the Service is refused (service_error). It needs
// the Device to be linked; it changes nothing on this device.
func (o *Ops) AccountLink(ctx context.Context) (AccountLink, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return AccountLink{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return AccountLink{}, err
	}
	return o.accountLink(ctx, c, st)
}

// accountLink is AccountLink with the state and the client at hand. Call it
// with o.mu held.
func (o *Ops) accountLink(ctx context.Context, c *service.Client, st *state.State) (AccountLink, error) {
	resp, err := c.AccountLink(ctx)
	if err != nil {
		return AccountLink{}, serviceError(err, "give an access link to the account space")
	}
	link, err := purchaseURL(st.ServerURL, resp.Path)
	if err != nil {
		return AccountLink{}, opErr(CodeServiceError, "the Service gave an access link that cannot be used: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, resp.ExpiresAt); err != nil {
		return AccountLink{}, opErr(CodeServiceError, "the Service gave an access link without a valid expiry")
	}
	return AccountLink{URL: link, ExpiresAt: resp.ExpiresAt}, nil
}

// EnterLicenceKey gives a licence key (E07-REQ-69 to E07-REQ-75). A linked
// Device attaches it to its account. A Device without an account, or
// removed from its account, joins the account the key is attached to, or
// gets a new account whose licence is active, without a trial; its device
// token is kept as by CreateAccount. The key never goes into a message nor
// a log.
func (o *Ops) EnterLicenceKey(ctx context.Context, req LicenceKeyRequest) (LicenceKeyResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	key := strings.TrimSpace(req.LicenceKey)
	if key == "" || len(key) > protocol.MaxLicenceKeyLength {
		return LicenceKeyResult{}, opErr(CodeInvalidRequest, "give the licence key from the seller's email: 1 to %d characters", protocol.MaxLicenceKeyLength)
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return LicenceKeyResult{}, err
	}
	if st.Enrolled() {
		c, err := o.client(st)
		if err != nil {
			return LicenceKeyResult{}, err
		}
		resp, err := c.EnterLicenceKey(ctx, key)
		switch {
		case err == nil:
			o.cfg.Logger.Info("licence key taken", "outcome", resp.Outcome)
			return LicenceKeyResult{
				Outcome: resp.Outcome, LicenceState: resp.LicenceState,
				ServerURL: st.ServerURL, PlayerID: st.PlayerID, DeviceID: st.DeviceID,
			}, nil
		case service.IsCode(err, protocol.CodeInvalidDeviceToken):
			// A removed Device has no account any more: the key links it
			// again, as a Device without an account.
		default:
			return LicenceKeyResult{}, accountError(err, "take the licence key")
		}
	}
	return o.recoverByKey(ctx, st, req, key)
}

// recoverByKey links this Device, without an account, by the licence key.
// Call it with o.mu held.
func (o *Ops) recoverByKey(ctx context.Context, st *state.State, req LicenceKeyRequest, key string) (LicenceKeyResult, error) {
	server := req.ServerURL
	if strings.TrimSpace(server) == "" {
		server = st.ServerURL
	}
	base, name, typ, err := o.deviceDefaults(AccountRequest{ServerURL: server, DeviceName: req.DeviceName, DeviceType: req.DeviceType})
	if err != nil {
		return LicenceKeyResult{}, err
	}
	c, err := o.anonymous(base)
	if err != nil {
		return LicenceKeyResult{}, err
	}
	resp, err := c.RecoverByKey(ctx, protocol.KeyRecoveryRequest{LicenceKey: key, DeviceName: name, DeviceType: typ})
	if err != nil {
		return LicenceKeyResult{}, accountError(err, "take the licence key")
	}
	if !service.ValidToken(resp.DeviceToken) || resp.DeviceID == "" || resp.PlayerID == "" ||
		(resp.Outcome != protocol.KeyJoined && resp.Outcome != protocol.KeyCreated) {
		return LicenceKeyResult{}, opErr(CodeServiceError, "the Service answered the licence key without a valid device token")
	}
	adopt(st, base, resp.DeviceToken, resp.DeviceID, resp.PlayerID)
	// The setup goes on: a new account chooses its storage, a joined one
	// takes the storage of the account over (as createAccount and join).
	st.SetupPending = true
	st.StorageChosen = resp.Outcome == protocol.KeyJoined
	if err := o.save(st); err != nil {
		return LicenceKeyResult{}, err
	}
	o.join = nil
	o.forgetStorageLogin()
	o.cfg.Logger.Info("account recovered by a licence key", "outcome", resp.Outcome)
	return LicenceKeyResult{
		Outcome: resp.Outcome, LicenceState: resp.LicenceState, ServerURL: base,
		PlayerID: resp.PlayerID, DeviceID: resp.DeviceID, DeviceName: resp.DeviceName, DeviceType: resp.DeviceType,
	}, nil
}
