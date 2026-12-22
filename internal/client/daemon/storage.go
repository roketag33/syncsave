package daemon

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// Codes of the storage of the Player (story 8.1). The codes of the Service
// pass as they are.
const (
	CodeStorageNotConnected          = protocol.CodeStorageNotConnected
	CodeStorageURLInsecure           = protocol.CodeStorageURLInsecure
	CodeStorageURLInvalid            = protocol.CodeStorageURLInvalid
	CodeStorageEncryptionUnavailable = protocol.CodeStorageEncryptionUnavailable
	CodeStorageAuthFailed            = blobtargets.CodeAuthFailed
	CodeStorageUnavailable           = blobtargets.CodeUnavailable
	CodeStorageTestFailed            = blobtargets.CodeTestFailed
	CodeStorageRefused               = blobtargets.CodeRefused
	CodeStorageChangeUnsupported     = protocol.CodeStorageChangeUnsupported
	// CodeStorageLoginExpired: the Nextcloud login was not approved in
	// time (storageLoginTimeout).
	CodeStorageLoginExpired = "storage_login_expired"
)

// Causes of a failed Binding when the storage of the Player does not take
// a Version: the Version stays in the queue and on disk (INV-3).
const (
	// CauseStorageUnavailable: the storage did not answer; the next tick
	// tries again (E08-REQ-21, E08-REQ-22).
	CauseStorageUnavailable = blobtargets.CodeUnavailable
	// CauseStorageAuthFailed: the storage refused the credential; it is not
	// contacted again until a reconnection (E08-REQ-23).
	CauseStorageAuthFailed = blobtargets.CodeAuthFailed
	// CauseStorageRefused: the storage refused the write by itself (507
	// quota full, 403 read-only folder…); the archives are not sent again
	// before storageRefusedRetry, or a reconnection (follow-up review of
	// story 8.1).
	CauseStorageRefused = blobtargets.CodeRefused
	// CauseStorageBlobInvalid: the storage already holds a file under the
	// key of the Version, which is not its archive; the Version is not
	// committed and stays queued (follow-up review of story 8.1).
	CauseStorageBlobInvalid = "storage_blob_invalid"
)

// storageRefusedRetry is the delay before archives are sent again to a
// storage that refused a write by itself.
const storageRefusedRetry = 15 * time.Minute

// States of the storage of the Player (StorageStatus.State).
const (
	StorageNotConnected = "not_connected"
	StorageWaitingLogin = "waiting_login"
	StorageConnected    = "connected"
	StorageError        = "error"
)

// storageLoginTimeout bounds the wait for the approval of a Nextcloud
// login, as Nextcloud does with its tokens.
const storageLoginTimeout = 20 * time.Minute

// StorageRequest connects the storage of the Player: an address, a user
// name and an app password, or the address of a Nextcloud server whose
// Login Flow gives them (Nextcloud), or the kind google_drive alone, whose
// connection goes through the web account space (story 8.2).
type StorageRequest struct {
	Kind      string `json:"kind,omitempty"`
	URL       string `json:"url,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Nextcloud string `json:"nextcloud,omitempty"`
}

// String never shows the password.
func (r StorageRequest) String() string {
	return "StorageRequest{kind: " + r.Kind + ", url: " + r.URL + ", username: " + r.Username + ", nextcloud: " + r.Nextcloud + "}"
}

// GoString never shows the password.
func (r StorageRequest) GoString() string { return r.String() }

// StorageStatus is the state of the storage of the Player on this Device.
// It never holds the password.
type StorageStatus struct {
	// State is not_connected, waiting_login, connected or error.
	State string `json:"state"`
	// Code explains error (storage_auth_failed, storage_unavailable,
	// storage_refused), or a not_connected that could not ask the Service
	// (service_unreachable).
	Code     string `json:"code,omitempty"`
	Kind     string `json:"kind,omitempty"`
	URL      string `json:"url,omitempty"`
	Username string `json:"username,omitempty"`
	// LoginURL is the address to open in a browser while waiting_login.
	LoginURL string `json:"login_url,omitempty"`
	// AccountLabel names the account of a Google Drive, for display only;
	// URL and Username are then empty.
	AccountLabel string `json:"account_label,omitempty"`
	// OfferedKinds are the kinds of storage the player can connect at this
	// Service, given with not_connected and error; a provider that is not
	// configured there is left out (E08-REQ-47).
	OfferedKinds []string `json:"offered_kinds,omitempty"`
}

// StorageExecutor runs the operations of the storage of the Player, in
// process (Ops) or through the local API (localapi.Client).
type StorageExecutor interface {
	// ConnectStorage tests the storage, hands its credential to the Service
	// and keeps it (E08-REQ-01); with Nextcloud, it starts a Login Flow and
	// answers waiting_login (E08-REQ-04).
	ConnectStorage(ctx context.Context, req StorageRequest) (StorageStatus, error)
	// StorageStatus gives the state of the storage; a Device without it
	// asks the Service for the credential of its Player (E08-REQ-09). While
	// a Nextcloud login waits, it asks Nextcloud once.
	StorageStatus(ctx context.Context) (StorageStatus, error)
	// ReconnectStorage tests the credential again, from the Service or a
	// new one, and clears the error (E08-REQ-23).
	ReconnectStorage(ctx context.Context, req StorageRequest) (StorageStatus, error)
}

var _ StorageExecutor = (*Ops)(nil)

// storageLogin is a Nextcloud Login Flow in progress, in memory only: its
// poll token never goes to disk, and a restart starts the login again.
type storageLogin struct {
	login   *webdav.Login
	started time.Duration
	// cred is the credential Nextcloud delivered, kept while its connection
	// fails for a passing reason; never written to disk.
	cred *webdav.Credentials
	// replaces is true for a login started while a storage was connected
	// on this Device (a reconnection): a storage kept meanwhile does not end
	// it.
	replaces bool
	// google is true for a connection to Google Drive in the web account
	// space, opened by link; login and cred are then nil.
	google bool
	link   string
}

// forgetStorageLogin drops a Nextcloud login in progress: this Device was
// enrolled again, perhaps for another Player (follow-up review of story
// 8.1).
func (o *Ops) forgetStorageLogin() {
	o.storageLogin = nil
	o.storageRefusedAt = nil
	o.accessToken = nil
}

// ConnectStorage connects the storage of the Player. Any failure keeps
// nothing, neither at the Service nor in state.json.
func (o *Ops) ConnectStorage(ctx context.Context, req StorageRequest) (StorageStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return StorageStatus{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return StorageStatus{}, err
	}
	if google, err := googleRequest(req); err != nil {
		return StorageStatus{}, err
	} else if google {
		return o.startGoogleConnect(ctx, c, st)
	}
	if req.Nextcloud != "" {
		if req.URL != "" || req.Username != "" || req.Password != "" {
			return StorageStatus{}, opErr(CodeInvalidRequest, "give either the address of a Nextcloud server or an address, a user name and an app password")
		}
		return o.startStorageLogin(ctx, req.Nextcloud, st.Storage != nil)
	}
	o.storageLogin = nil
	if req.URL == "" || req.Username == "" || req.Password == "" {
		return StorageStatus{}, opErr(CodeInvalidRequest, "the address, the user name and the app password of the storage are required")
	}
	return o.connectStorage(ctx, c, st, req.URL, req.Username, req.Password)
}

// googleRequest reports whether req asks for Google Drive, which takes no
// other field. An unknown kind is refused.
func googleRequest(req StorageRequest) (bool, error) {
	switch req.Kind {
	case "", protocol.StorageKindWebDAV:
		return false, nil
	case protocol.StorageKindGoogleDrive:
		if req.URL != "" || req.Username != "" || req.Password != "" || req.Nextcloud != "" {
			return false, opErr(CodeInvalidRequest, "Google Drive is connected in the browser: give no address, user name nor password")
		}
		return true, nil
	}
	return false, opErr(CodeStorageNotOffered, "this daemon does not know this kind of storage")
}

// startStorageLogin starts a Nextcloud Login Flow and keeps it in memory;
// replaces tells a storage is connected on this Device already.
func (o *Ops) startStorageLogin(ctx context.Context, server string, replaces bool) (StorageStatus, error) {
	o.storageLogin = nil
	l, err := webdav.StartLogin(ctx, o.cfg.StorageHTTPClient, server)
	if err != nil {
		return StorageStatus{}, storageError(err)
	}
	o.storageLogin = &storageLogin{login: l, started: o.cfg.Clock.Now(), replaces: replaces}
	o.cfg.Logger.Info("nextcloud login started")
	return StorageStatus{State: StorageWaitingLogin, Kind: protocol.StorageKindWebDAV, LoginURL: l.URL}, nil
}

// connectStorage tests the credential on the storage (E08-REQ-02), hands
// it to the Service, then keeps it in state.json.
func (o *Ops) connectStorage(ctx context.Context, c *service.Client, st *state.State, rawURL, username, password string) (StorageStatus, error) {
	base, err := protocol.ValidateStorageURL(rawURL)
	if err != nil {
		return StorageStatus{}, storageError(err)
	}
	sto := &state.StorageState{Kind: protocol.StorageKindWebDAV, URL: base, Username: username, Password: password}
	if err := o.testStorage(ctx, c, st, sto); err != nil {
		return StorageStatus{}, err
	}
	if _, err := c.PutStorage(ctx, protocol.StorageConnectRequest{
		Kind: protocol.StorageKindWebDAV, URL: base, Username: username, Password: password,
	}); err != nil {
		return StorageStatus{}, storageServiceError(err, "keep the credential of the storage")
	}
	st.Storage = sto
	if err := o.save(st); err != nil {
		return StorageStatus{}, err
	}
	o.cfg.Logger.Info("storage of the player connected", "kind", protocol.StorageKindWebDAV)
	return storageStatusOf(st.Storage), nil
}

// testStorage writes, reads back and removes a test file in the folder of
// the Player on the storage.
func (o *Ops) testStorage(ctx context.Context, c *service.Client, st *state.State, sto *state.StorageState) error {
	if st.PlayerID == "" {
		return opErr(CodeNotEnrolled, "this device does not know its account: link it again")
	}
	s, err := o.storageStore(c, sto)
	if err != nil {
		return storageError(err)
	}
	if err := s.Test(ctx, st.PlayerID); err != nil {
		return storageError(err)
	}
	return nil
}

// StorageStatus gives the state of the storage of the Player.
func (o *Ops) StorageStatus(ctx context.Context) (StorageStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return StorageStatus{}, err
	}
	if o.storageLogin != nil {
		if st.Storage == nil || o.storageLogin.replaces {
			if o.storageLogin.google {
				return o.pollGoogleConnect(ctx, st)
			}
			return o.pollStorageLogin(ctx)
		}
		// A storage was connected meanwhile (taken from the Service when
		// another Device connected it): the login started without one no
		// longer waits (follow-up review of story 8.1).
		o.storageLogin = nil
	}
	if st.Storage != nil {
		if st.SetupPending && !st.StorageChosen {
			// The Service gave this storage during a synchronisation: the
			// setup no longer waits for a choice.
			st.StorageChosen = true
			if err := o.save(st); err != nil {
				return StorageStatus{}, err
			}
		}
		if st.Storage.Error == "" {
			return storageStatusOf(st.Storage), nil
		}
		c, err := o.client(st)
		if err != nil {
			return storageStatusOf(st.Storage), nil
		}
		if protocol.OAuthStorageKind(st.Storage.Kind) && st.Storage.Error == CauseStorageAuthFailed {
			// Connected again on the web meanwhile: the Service gives an access
			// token again, without asking the provider otherwise.
			old := st.Storage
			if err := o.refreshStorage(ctx, c, st); err != nil {
				return StorageStatus{State: StorageError, Code: CodeStorageKindUnsupported}, nil
			}
			if st.Storage != old {
				if err := o.save(st); err != nil {
					return StorageStatus{}, err
				}
			}
		}
		out := storageStatusOf(st.Storage)
		if out.State == StorageError {
			out.OfferedKinds = o.offeredKinds(ctx, c)
		}
		return out, nil
	}
	c, err := o.client(st)
	if err != nil {
		return StorageStatus{}, err
	}
	err = o.adoptStorage(ctx, c, st)
	var pe *service.ProblemError
	switch {
	case err == nil:
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return StorageStatus{}, opErr(CodeInvalidDeviceToken, "the Service no longer knows the device token of this device: create an account or join one again")
	case service.IsCode(err, protocol.CodeStorageNotConnected):
		return StorageStatus{State: StorageNotConnected, OfferedKinds: o.offeredKinds(ctx, c)}, nil
	case service.IsCode(err, protocol.CodeStorageAuthFailed):
		// The player withdrew the access before this Device ever used it.
		return StorageStatus{State: StorageError, Code: CodeStorageAuthFailed, OfferedKinds: o.offeredKinds(ctx, c)}, nil
	case service.IsCode(err, protocol.CodeStorageUnavailable):
		return StorageStatus{State: StorageError, Code: CodeStorageUnavailable}, nil
	case errors.Is(err, errUnknownStorageKind):
		return StorageStatus{State: StorageError, Code: CodeStorageKindUnsupported}, nil
	case errors.As(err, &pe) && pe.Problem.Code == protocol.CodeStorageEncryptionUnavailable:
		return StorageStatus{State: StorageNotConnected, Code: CodeStorageEncryptionUnavailable}, nil
	case errors.Is(err, errInvalidCredential):
		return StorageStatus{}, opErr(CodeServiceError, "the Service gave an invalid storage credential")
	default:
		return StorageStatus{State: StorageNotConnected, Code: CodeServiceUnreachable}, nil
	}
	if st.SetupPending {
		st.StorageChosen = true
	}
	if err := o.save(st); err != nil {
		return StorageStatus{}, err
	}
	o.cfg.Logger.Info("storage of the player received from the Service", "kind", st.Storage.Kind)
	return storageStatusOf(st.Storage), nil
}

// pollStorageLogin asks Nextcloud once whether the login was approved; an
// approved login is connected as by ConnectStorage.
func (o *Ops) pollStorageLogin(ctx context.Context) (StorageStatus, error) {
	l := o.storageLogin
	waiting := StorageStatus{State: StorageWaitingLogin, Kind: protocol.StorageKindWebDAV, LoginURL: l.login.URL}
	if o.cfg.Clock.Now()-l.started > storageLoginTimeout {
		o.storageLogin = nil
		return StorageStatus{}, opErr(CodeStorageLoginExpired, "the Nextcloud login was not approved within 20 minutes: start it again")
	}
	if l.cred == nil {
		cred, done, err := l.login.Poll(ctx, o.cfg.StorageHTTPClient)
		switch {
		case errors.Is(err, blobtargets.ErrUnavailable):
			// Nextcloud out of reach for now: the wait goes on.
			waiting.Code = CodeStorageUnavailable
			return waiting, nil
		case err != nil:
			o.storageLogin = nil
			return StorageStatus{}, storageError(err)
		case !done:
			return waiting, nil
		}
		// Nextcloud gives the app password once: it is kept in memory until
		// the connection succeeds or fails for good.
		l.cred = &cred
	}
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return StorageStatus{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return StorageStatus{}, err
	}
	status, err := o.connectStorage(ctx, c, st, l.cred.URL, l.cred.Username, l.cred.Password)
	var oe *OpError
	if err != nil && errors.As(err, &oe) && (oe.Code == CodeStorageUnavailable || oe.Code == CodeServiceUnreachable) {
		// A passing failure: the next poll tries the same credential again.
		waiting.Code = oe.Code
		return waiting, nil
	}
	o.storageLogin = nil
	return status, err
}

// ReconnectStorage tests the storage again and clears its error. Without
// a password, the credential is the one the Service keeps; with one, the
// missing address and user name are those already known.
func (o *Ops) ReconnectStorage(ctx context.Context, req StorageRequest) (StorageStatus, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	st, err := state.Load(o.cfg.StateDir)
	if err != nil {
		return StorageStatus{}, err
	}
	c, err := o.client(st)
	if err != nil {
		return StorageStatus{}, err
	}
	if google, err := googleRequest(req); err != nil {
		return StorageStatus{}, err
	} else if google {
		return o.startGoogleConnect(ctx, c, st)
	}
	if req.Nextcloud != "" {
		if req.URL != "" || req.Username != "" || req.Password != "" {
			return StorageStatus{}, opErr(CodeInvalidRequest, "give either the address of a Nextcloud server or an address, a user name and an app password")
		}
		return o.startStorageLogin(ctx, req.Nextcloud, st.Storage != nil)
	}
	o.storageLogin = nil
	if req.Password != "" {
		if st.Storage != nil && st.Storage.Kind == protocol.StorageKindWebDAV {
			if req.URL == "" {
				req.URL = st.Storage.URL
			}
			if req.Username == "" {
				req.Username = st.Storage.Username
			}
		}
		if req.URL == "" || req.Username == "" {
			return StorageStatus{}, opErr(CodeInvalidRequest, "the address and the user name of the storage are required")
		}
		return o.connectStorage(ctx, c, st, req.URL, req.Username, req.Password)
	}
	if req.URL != "" || req.Username != "" {
		return StorageStatus{}, opErr(CodeInvalidRequest, "a new address or user name needs the app password")
	}
	cred, err := c.GetStorage(ctx)
	if err != nil {
		return StorageStatus{}, storageServiceError(err, "give the credential of the storage")
	}
	sto, err := o.credentialState(cred)
	if errors.Is(err, errUnknownStorageKind) {
		return StorageStatus{}, storageError(err)
	}
	if err != nil {
		return StorageStatus{}, opErr(CodeServiceError, "the Service gave an invalid storage credential")
	}
	if err := o.testStorage(ctx, c, st, sto); err != nil {
		return StorageStatus{}, err
	}
	st.Storage = sto
	if err := o.save(st); err != nil {
		return StorageStatus{}, err
	}
	o.cfg.Logger.Info("storage of the player reconnected", "kind", sto.Kind)
	return storageStatusOf(st.Storage), nil
}

// storageStatusOf describes a kept storage, without its password.
func storageStatusOf(sto *state.StorageState) StorageStatus {
	out := StorageStatus{State: StorageConnected, Kind: sto.Kind, URL: sto.URL, Username: sto.Username}
	if protocol.OAuthStorageKind(sto.Kind) {
		out.URL, out.Username, out.AccountLabel = "", "", sto.AccountLabel
	}
	if sto.Error != "" {
		out.State, out.Code = StorageError, sto.Error
	}
	return out
}

// errInvalidCredential is a credential of the Service this Device cannot
// use.
var errInvalidCredential = errors.New("invalid storage credential")

// credentialState checks a credential given by the Service. The validity of
// an access token is counted from now. A kind this Daemon does not know is
// errUnknownStorageKind: no request goes to that storage (E08-REQ-61).
func (o *Ops) credentialState(cred protocol.StorageCredential) (*state.StorageState, error) {
	switch cred.Kind {
	case protocol.StorageKindWebDAV:
	case protocol.StorageKindGoogleDrive:
		if cred.URL != protocol.GoogleDriveStorageURL || cred.Username == "" || cred.AccessToken == "" || cred.ExpiresInSeconds <= 0 {
			return nil, errInvalidCredential
		}
		o.keepAccessToken(cred)
		return &state.StorageState{Kind: cred.Kind, URL: cred.URL, Username: cred.Username,
			AccessToken: cred.AccessToken, AccountLabel: cred.AccountLabel}, nil
	default:
		return nil, errUnknownStorageKind
	}
	if cred.Username == "" || cred.Password == "" {
		return nil, errInvalidCredential
	}
	base, err := protocol.ValidateStorageURL(cred.URL)
	if err != nil {
		return nil, errInvalidCredential
	}
	return &state.StorageState{Kind: cred.Kind, URL: base, Username: cred.Username, Password: cred.Password}, nil
}

// adoptStorage asks the Service for the credential of the storage of the
// Player and keeps it in st (the caller saves st). Its errors are those of
// the Service, errInvalidCredential or errUnknownStorageKind.
func (o *Ops) adoptStorage(ctx context.Context, c *service.Client, st *state.State) error {
	cred, err := c.GetStorage(ctx)
	if err != nil {
		return err
	}
	sto, err := o.credentialState(cred)
	if err != nil {
		return err
	}
	st.Storage = sto
	return nil
}

// refreshStorage asks the Service again for the credential of a storage
// that refused the one this Device keeps, or lacks an archive the Service
// says it holds: a reconnection on another Device may have replaced it
// there (E08-REQ-09, E08-REQ-23). A different credential replaces st.Storage
// (a new pointer, without error) and is tried; the same one, or no answer,
// leaves st.Storage as it is, and the storage is not contacted again. The
// caller saves st. Its only error is errUnknownStorageKind: the storage was
// replaced by one of a kind this Daemon does not know, and only an update of
// SyncSave helps, not a reconnection (E08-REQ-61).
func (o *Ops) refreshStorage(ctx context.Context, c *service.Client, st *state.State) error {
	cred, err := c.GetStorage(ctx)
	if err != nil {
		return nil
	}
	sto, err := o.credentialState(cred)
	if errors.Is(err, errUnknownStorageKind) {
		return err
	}
	if err != nil {
		return nil
	}
	old := st.Storage
	if !protocol.OAuthStorageKind(sto.Kind) && sameStorageState(sto, old) && sto.Password == old.Password {
		return nil
	}
	// An access token is always a new one: the Service gives none once the
	// player withdrew the access.
	o.cfg.Logger.Info("a new credential of the storage of the player was received from the Service", "kind", sto.Kind)
	st.Storage = sto
	return nil
}

// storageStore opens the storage kept in sto. The access tokens of an OAuth
// storage come from c; nil: only the one in hand serves.
func (o *Ops) storageStore(c *service.Client, sto *state.StorageState) (blobtargets.Store, error) {
	switch sto.Kind {
	case protocol.StorageKindGoogleDrive:
		return gdrive.New(gdrive.Config{Token: o.tokenSource(c, sto), HTTPClient: o.cfg.StorageHTTPClient,
			Endpoints: o.cfg.GoogleDrive, Sleep: o.cfg.Clock.Sleep, Written: &o.driveWritten})
	case protocol.StorageKindWebDAV, "":
	default:
		// Kept by a later version of the Daemon.
		return nil, errUnknownStorageKind
	}
	return webdav.New(webdav.Config{URL: sto.URL, Username: sto.Username, Password: sto.Password, HTTPClient: o.cfg.StorageHTTPClient})
}

// storageError tells the player why the storage refused; the text never
// holds the address, the user name nor the password.
func storageError(err error) error {
	var oe *OpError
	if errors.As(err, &oe) {
		return oe
	}
	switch {
	case errors.Is(err, errUnknownStorageKind):
		return opErr(CodeStorageKindUnsupported, "the account keeps its saves in a kind of storage this version does not know: update SyncSave; your saves stay on this device")
	case errors.Is(err, errAccessWithdrawn):
		return opErr(CodeStorageAuthFailed, "the access to your Google Drive was withdrawn: connect it again in your account space (syncsave storage reconnect --google)")
	}
	switch code := blobtargets.Code(err); code {
	case CodeStorageAuthFailed:
		return opErr(code, "the storage refused the user name or the app password")
	case CodeStorageUnavailable:
		return opErr(code, "the storage cannot be reached now; try again when it is reachable")
	case CodeStorageRefused:
		return opErr(code, "the storage refused to write (a full quota or a folder without the right to write, for instance): free space or fix its rights, then try again")
	case CodeStorageURLInsecure:
		return opErr(code, "plain http is accepted only towards this computer: use the https address of the storage")
	case CodeStorageURLInvalid:
		return opErr(code, "the address of the storage is not a valid https address")
	default:
		return opErr(CodeStorageTestFailed, "the storage answered in an unexpected way: check its address (the WebDAV folder, or the address of the Nextcloud server)")
	}
}

// storageServiceError passes the codes of the Service on the storage as
// they are.
func storageServiceError(err error, what string) error {
	var pe *service.ProblemError
	switch {
	case service.IsCode(err, protocol.CodeInvalidDeviceToken):
		return opErr(CodeInvalidDeviceToken, "the Service no longer knows the device token of this device: create an account or join one again")
	case errors.As(err, &pe):
		switch code := pe.Problem.Code; code {
		case CodeStorageNotConnected:
			return opErr(code, "no storage is connected to this account: run syncsave storage connect")
		case CodeStorageEncryptionUnavailable:
			return opErr(code, "the Service has no key to protect the credential of the storage: its administrator must configure SYNCSAVE_STORAGE_KEY_FILE")
		case CodeStorageURLInsecure:
			return opErr(code, "the Service refused plain http: use the https address of the storage")
		case CodeStorageURLInvalid:
			return opErr(code, "the Service refused the address of the storage")
		case CodeStorageAuthFailed:
			return storageError(errAccessWithdrawn)
		case CodeStorageUnavailable:
			return opErr(code, "the provider of the storage does not answer the Service now; try again later")
		case CodeStorageChangeUnsupported:
			return opErr(code, "your saves are kept in the storage already connected: only its app password can change (give the same address and user name); moving them to another storage is not possible yet")
		case CodeInvalidRequest:
			return opErr(code, "the Service refused to %s: invalid request", what)
		}
		if pe.Status >= 500 {
			return opErr(CodeServiceUnreachable, "the Service cannot answer now, so it cannot %s; try again when it is reachable", what)
		}
		return opErr(CodeServiceError, "the Service refused to %s (%s)", what, pe.Problem.Code)
	default:
		return opErr(CodeServiceUnreachable, "the Service cannot be reached, so it cannot %s now; try again when it is reachable", what)
	}
}

// storageCauses are the causes of a Binding that the storage of the Player
// gives.
var storageCauses = map[string]bool{
	CauseStorageUnavailable:          true,
	CauseStorageAuthFailed:           true,
	CauseStorageRefused:              true,
	CauseStorageBlobInvalid:          true,
	CodeStorageURLInvalid:            true,
	CodeStorageEncryptionUnavailable: true,
	protocol.CodeStorageChanged:      true,
	CodeStorageKindUnsupported:       true,
}

// sendAdopted handles a PutBlob refused because the Player keeps the
// archives in their own storage (409 player_storage_connected): it asks
// the Service for the credential and keeps it in st. ok is false when the
// entry must wait. The caller opens the archive again: the transport of the
// refused PutBlob may still read the file it was given.
func (o *Ops) sendAdopted(ctx context.Context, c *service.Client, st *state.State) (ok bool, outcome sendOutcome, cause string) {
	err := o.adoptStorage(ctx, c, st)
	var pe *service.ProblemError
	switch {
	case err == nil:
	case errors.Is(err, errUnknownStorageKind):
		return false, sendKeepError, CodeStorageKindUnsupported
	case errors.Is(err, errInvalidCredential):
		return false, sendKeepError, CodeStorageURLInvalid
	case errors.As(err, &pe):
		// The entry waits: the Service knows a storage of the Player
		// (INV-3).
		return false, sendKeepError, causeOf(pe)
	default:
		return false, sendOffline, ""
	}
	o.cfg.Logger.Info("storage of the player received from the Service", "kind", st.Storage.Kind)
	return true, sentOK, ""
}

// storageRefusedHold reports whether the storage refused a write by itself
// less than storageRefusedRetry ago: the archives wait without contacting
// it.
func (o *Ops) storageRefusedHold(sto *state.StorageState) bool {
	return sto.Error == CauseStorageRefused && o.storageRefusedAt != nil &&
		o.cfg.Clock.Now()-*o.storageRefusedAt < storageRefusedRetry
}

// putPlayerBlob writes the archive f of entry e to the storage of the
// Player under its key, reads its size back (E08-REQ-16) and returns what
// the commit declares (E08-REQ-17). A nil blob means the entry does not go
// further now: outcome and cause tell why. Errors of the storage are kept
// in st.Storage.Error (the caller saves st).
func (o *Ops) putPlayerBlob(ctx context.Context, c *service.Client, st *state.State, e state.QueueEntry, f *os.File, size int64) (*protocol.CommitBlob, sendOutcome, string) {
	sto := st.Storage
	if sto.Error == CauseStorageAuthFailed {
		// The credential was refused: the storage is not contacted again
		// until a reconnection (anti brute force of Nextcloud).
		return nil, sendKeepError, CauseStorageAuthFailed
	}
	if o.storageRefusedHold(sto) {
		// A full quota or a read-only folder does not pass by itself: the
		// archive is not sent again at every retry (follow-up review of
		// story 8.1).
		return nil, sendKeepError, CauseStorageRefused
	}
	if err := o.readyStorage(ctx, c, st); err != nil {
		var pe *service.ProblemError
		if errors.As(err, &pe) {
			// The Service answers, and tells why it gives nothing.
			return nil, sendKeepError, causeOf(pe)
		}
		if errors.Is(err, errStorageCredential) {
			// The Service does not answer: the commit would not go either.
			return nil, sendOffline, ""
		}
		outcome, cause := o.storageFailed(sto, err)
		return nil, outcome, cause
	}
	sto = st.Storage
	info, err := version.VerifyArchive(f, e.VersionID, maxVersionBytes)
	if err != nil {
		if errors.Is(err, version.ErrTooLarge) {
			return nil, sendDropError, protocol.CodeVersionTooLarge
		}
		return nil, sendDropError, CauseArchiveMissing
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, sendDropError, CauseArchiveMissing
	}
	key, err := version.BlobKey(st.PlayerID, e.VersionID)
	if err != nil {
		return nil, sendDropError, CauseArchiveMissing
	}
	s, err := o.storageStore(c, sto)
	if errors.Is(err, errUnknownStorageKind) {
		return nil, sendKeepError, CodeStorageKindUnsupported
	}
	if err != nil {
		return nil, sendKeepError, CodeStorageURLInvalid
	}
	// put is the size Upload reports for the blob under key: the size sent,
	// or the size of a blob of this Version already there, which stays in
	// place (E08-REQ-15; another device may have compressed the same
	// Version into other bytes).
	put, existed, err := s.Upload(ctx, key, f)
	if err != nil {
		outcome, cause := o.storageFailed(sto, err)
		return nil, outcome, cause
	}
	if existed {
		// A file already under the key: anyone with access to the storage
		// may have written it, so its content is checked against the id
		// before the commit declares it (follow-up review of story 8.1).
		if outcome, cause := o.verifyStoredBlob(ctx, s, sto, key, e.VersionID); cause != "" {
			return nil, outcome, cause
		}
	}
	stored, err := s.Stat(ctx, key)
	if err != nil {
		outcome, cause := o.storageFailed(sto, err)
		return nil, outcome, cause
	}
	if stored != put {
		o.cfg.Logger.Warn("the archive kept in the storage of the player does not have the size just written; it is not committed", "version_id", e.VersionID)
		return nil, sendKeepError, CauseStorageUnavailable
	}
	if sto.Error == CauseStorageUnavailable || sto.Error == CauseStorageRefused {
		sto.Error = ""
		o.storageRefusedAt = nil
	}
	// The commit names the storage the archive went to: the Service refuses
	// it (storage_changed) when the storage of the Player changed meanwhile
	// (story 8.4).
	return &protocol.CommitBlob{CompressedBytes: stored, SizeBytes: info.SizeBytes, FileCount: info.FileCount,
		StorageURL: sto.URL, StorageUsername: sto.Username}, sentOK, ""
}

// refusalReportTimeout bounds the report of a refused credential to the
// Service: it is made at best, and never holds the queue long.
const refusalReportTimeout = 10 * time.Second

// putStorageBlob is putPlayerBlob that, when the storage refuses the
// credential this Device keeps (the passage to CauseStorageAuthFailed),
// reports it to the Service at best (POST /v1/storage/refusal), so that the
// web account space shows the storage in error (story 8.4, E08-REQ-36). A
// credential already refused is not tried again, so the report is made
// once per refused credential, hence at most once per pass; its failure is
// ignored. The Service learns itself, from the provider, that the access to
// an OAuth storage was withdrawn: nothing is reported then (story 8.2).
func (o *Ops) putStorageBlob(ctx context.Context, c *service.Client, st *state.State, e state.QueueEntry, f *os.File, size int64) (*protocol.CommitBlob, sendOutcome, string) {
	sto := st.Storage
	before := sto.Error
	blob, outcome, cause := o.putPlayerBlob(ctx, c, st, e, f, size)
	if !protocol.OAuthStorageKind(sto.Kind) && before != CauseStorageAuthFailed && sto.Error == CauseStorageAuthFailed {
		digest := protocol.StorageCredentialDigest(sto.Kind, sto.URL, sto.Username, sto.Password)
		rctx, cancel := context.WithTimeout(ctx, refusalReportTimeout)
		if err := c.ReportStorageRefusal(rctx, digest); err != nil {
			o.cfg.Logger.Info("the refusal of the storage could not be reported to the Service; the account space does not show it yet")
		}
		cancel()
	}
	return blob, outcome, cause
}

// verifyStoredBlob reads the blob already under key, bounded to
// maxArchiveBytes, and checks it is the archive of Version id. A blob that
// is not answers CauseStorageBlobInvalid: the entry stays queued and
// nothing is committed (INV-3). A failure to read it is a failure of the
// storage.
func (o *Ops) verifyStoredBlob(ctx context.Context, s blobtargets.Store, sto *state.StorageState, key, id string) (sendOutcome, string) {
	rc, err := s.Get(ctx, key)
	if err != nil {
		return o.storageFailed(sto, err)
	}
	defer rc.Close()
	rec := &readRecorder{r: &cappedBody{rc: rc, left: maxArchiveBytes}}
	if _, err := version.VerifyArchive(rec, id, maxVersionBytes); err != nil {
		if rec.err != nil && !errors.Is(rec.err, service.ErrBlobTooLarge) {
			// The connection broke: tried again at the next tick.
			return o.storageFailed(sto, blobtargets.ErrUnavailable)
		}
		o.cfg.Logger.Warn("the storage of the player holds a file under the key of this version that is not its archive; the version is not committed and stays queued", "version_id", id)
		return sendKeepError, CauseStorageBlobInvalid
	}
	return sentOK, ""
}

// storageFailed records a failure of the storage: a refused credential
// stops every use of the storage until a reconnection, a write the storage
// refused by itself (a full quota) waits storageRefusedRetry, anything else
// is tried again at the next tick.
func (o *Ops) storageFailed(sto *state.StorageState, err error) (sendOutcome, string) {
	switch {
	case errors.Is(err, errUnknownStorageKind):
		return sendKeepError, CodeStorageKindUnsupported
	case protocol.OAuthStorageKind(sto.Kind) && errors.Is(err, blobtargets.ErrUnauthorized) && !errors.Is(err, errAccessWithdrawn):
		// An access token refused although the Service just gave it: only the
		// Service knows whether the access was withdrawn (E08-REQ-52).
		o.accessToken = nil
	case errors.Is(err, blobtargets.ErrUnauthorized):
		if sto.Error != CauseStorageAuthFailed {
			o.cfg.Logger.Warn("the storage of the player refused its credential; it is not contacted again until syncsave storage reconnect")
		}
		sto.Error = CauseStorageAuthFailed
		return sendKeepError, CauseStorageAuthFailed
	case errors.Is(err, blobtargets.ErrRefused):
		if sto.Error != CauseStorageRefused {
			o.cfg.Logger.Warn("the storage of the player refused to write (a full quota or a read-only folder); the archives wait 15 minutes, or syncsave storage reconnect")
		}
		sto.Error = CauseStorageRefused
		now := o.cfg.Clock.Now()
		o.storageRefusedAt = &now
		return sendKeepError, CauseStorageRefused
	}
	sto.Error = CauseStorageUnavailable
	return sendKeepError, CauseStorageUnavailable
}

// errStorageBlocked is a read refused on this Device because the storage
// refused its credential earlier.
var errStorageBlocked = errors.New("the storage of the player refused its credential")

// errStorageCredential is a credential the Service could not give.
var errStorageCredential = errors.New("the credential of the storage could not be read from the Service")

// adoptError is the failure of a read whose credential the Service did not
// give, sorted for the player.
func adoptError(err error) error {
	switch {
	case errors.Is(err, errUnknownStorageKind):
		return err
	case service.IsCode(err, protocol.CodeStorageAuthFailed):
		return errAccessWithdrawn
	case service.IsCode(err, protocol.CodeStorageUnavailable):
		return errProviderDown
	}
	return errStorageCredential
}

// playerBlob opens the archive of Version id in the storage of the Player,
// bounded to maxArchiveBytes (E08-REQ-20). A refused credential is kept in
// st.Storage.Error (the caller saves st). When the storage refuses the
// credential, or has no such archive, the credential is asked again from
// the Service: another Device may have reconnected the storage with a new
// app password, or this Device may keep a credential the Service replaced;
// a different one is tried once (follow-up review of story 8.1).
func (o *Ops) playerBlob(ctx context.Context, c *service.Client, st *state.State, id string) (io.ReadCloser, error) {
	if st.Storage == nil {
		if err := o.adoptStorage(ctx, c, st); err != nil {
			return nil, adoptError(err)
		}
	}
	key, err := version.BlobKey(st.PlayerID, id)
	if err != nil {
		return nil, err
	}
	if st.Storage.Error == CauseStorageAuthFailed {
		if err := o.refreshStorage(ctx, c, st); err != nil {
			return nil, err
		}
		if st.Storage.Error == CauseStorageAuthFailed {
			return nil, errStorageBlocked
		}
	}
	if err := o.readyStorage(ctx, c, st); err != nil {
		if errors.Is(err, errAccessWithdrawn) {
			o.storageFailed(st.Storage, err)
		}
		return nil, err
	}
	rc, err := o.readPlayerBlob(ctx, c, st.Storage, key)
	if errors.Is(err, blobtargets.ErrUnauthorized) || errors.Is(err, blob.ErrNotFound) {
		old := st.Storage
		if err := o.refreshStorage(ctx, c, st); err != nil {
			return nil, err
		}
		if st.Storage != old {
			rc, err = o.readPlayerBlob(ctx, c, st.Storage, key)
		}
	}
	if err != nil {
		return nil, err
	}
	return &cappedBody{rc: rc, left: maxArchiveBytes}, nil
}

// readPlayerBlob opens key in the storage sto; a refused credential is kept
// in sto.Error. c gives the access tokens; nil while the Service does not
// answer.
func (o *Ops) readPlayerBlob(ctx context.Context, c *service.Client, sto *state.StorageState, key string) (io.ReadCloser, error) {
	s, err := o.storageStore(c, sto)
	if err != nil {
		return nil, err
	}
	rc, err := s.Get(ctx, key)
	if errors.Is(err, blobtargets.ErrUnauthorized) {
		o.storageFailed(sto, err)
	}
	return rc, err
}

// recheckPlayerBlob runs once the Service validated the Version of entry e
// (made it the Head, or kept it in a Conflict), whose archive f this Device
// wrote to the storage of the Player: it checks that the archive is still
// under its key and writes it again if not (follow-up review of story
// 8.3). The Service deletes from that storage the archive of a Version it
// pruned a day earlier (api.PrunePlayerStorage); when the same content
// comes back meanwhile, putPlayerBlob may find the archive just before that
// deletion, and the commit, arriving just after it, records the archive
// again: the Head would name a missing file. Once the commit is done, a
// Version row names the archive and no deletion by the Service is pending,
// so one check now is enough. A failure is logged with the Version id and a
// stable code, and changes nothing: the commit stands.
func (o *Ops) recheckPlayerBlob(ctx context.Context, c *service.Client, st *state.State, e state.QueueEntry, f *os.File) {
	sto := st.Storage
	if sto == nil {
		return
	}
	key, err := version.BlobKey(st.PlayerID, e.VersionID)
	if err != nil {
		return
	}
	s, err := o.storageStore(c, sto)
	if err != nil {
		return
	}
	_, err = s.Stat(ctx, key)
	if err == nil {
		return
	}
	if !errors.Is(err, blob.ErrNotFound) {
		o.cfg.Logger.Warn("the archive of a version just committed could not be checked in the storage of the player",
			"version_id", e.VersionID, "code", blobtargets.Code(err))
		return
	}
	if _, err = f.Seek(0, io.SeekStart); err == nil {
		_, _, err = s.Upload(ctx, key, f)
	}
	if err != nil {
		o.cfg.Logger.Warn("the archive of a version just committed is missing from the storage of the player and could not be written again",
			"version_id", e.VersionID, "code", blobtargets.Code(err))
		return
	}
	o.cfg.Logger.Warn("the archive of a version just committed was missing from the storage of the player; it was written again",
		"version_id", e.VersionID)
}

// checkPlayerBlob checks that the archive of Version id is in the storage
// of the Player, before a restoration commits it (E08-REQ-32): an error
// that wraps blob.ErrNotFound when it is missing. The credential is read
// again from the Service as by playerBlob; a refused credential is kept in
// st.Storage.Error (the caller saves st).
func (o *Ops) checkPlayerBlob(ctx context.Context, c *service.Client, st *state.State, id string) error {
	if st.Storage == nil {
		if err := o.adoptStorage(ctx, c, st); err != nil {
			return adoptError(err)
		}
	}
	key, err := version.BlobKey(st.PlayerID, id)
	if err != nil {
		return err
	}
	if st.Storage.Error == CauseStorageAuthFailed {
		if err := o.refreshStorage(ctx, c, st); err != nil {
			return err
		}
		if st.Storage.Error == CauseStorageAuthFailed {
			return errStorageBlocked
		}
	}
	if err := o.readyStorage(ctx, c, st); err != nil {
		if errors.Is(err, errAccessWithdrawn) {
			o.storageFailed(st.Storage, err)
		}
		return err
	}
	err = o.statPlayerBlob(ctx, c, st.Storage, key)
	if errors.Is(err, blobtargets.ErrUnauthorized) || errors.Is(err, blob.ErrNotFound) {
		old := st.Storage
		if err := o.refreshStorage(ctx, c, st); err != nil {
			return err
		}
		if st.Storage != old {
			err = o.statPlayerBlob(ctx, c, st.Storage, key)
		}
	}
	return err
}

// statPlayerBlob asks the storage sto whether key holds a file; a refused
// credential is kept in sto.Error.
func (o *Ops) statPlayerBlob(ctx context.Context, c *service.Client, sto *state.StorageState, key string) error {
	s, err := o.storageStore(c, sto)
	if err != nil {
		return err
	}
	_, err = s.Stat(ctx, key)
	if errors.Is(err, blobtargets.ErrUnauthorized) {
		o.storageFailed(sto, err)
	}
	return err
}

// cappedBody reads at most left bytes, then fails with
// service.ErrBlobTooLarge if more remain.
type cappedBody struct {
	rc   io.ReadCloser
	left int64
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		var one [1]byte
		n, err := b.rc.Read(one[:])
		if n > 0 {
			return 0, service.ErrBlobTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *cappedBody) Close() error { return b.rc.Close() }
