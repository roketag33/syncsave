package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/gdrive"
	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
)

// Google Drive as the storage of the Player (story 8.2, AD-13). The player
// connects it in the web account space; the Service keeps the refresh token
// and gives this Device access tokens of about one hour, asked again by
// themselves (E08-REQ-54).

const (
	// CodeStorageKindUnsupported: the Service announces a kind of storage
	// this version of the Daemon does not know: SyncSave must be updated. The
	// Versions stay on this Device and in the queue (E08-REQ-61, INV-3).
	CodeStorageKindUnsupported = "storage_kind_unsupported"
	// CodeStorageAccessExpired: an export without the Service has no valid
	// access token of the storage left (E08-REQ-60).
	CodeStorageAccessExpired = "storage_access_expired"
)

// accessTokenMargin is the validity below which an access token is asked
// again before it is used.
const accessTokenMargin = 5 * time.Minute

var (
	// errAccessWithdrawn: the player withdrew the access to their storage at
	// its provider; only a new connection repairs it.
	errAccessWithdrawn = fmt.Errorf("the access to the storage of the player was withdrawn: %w", blobtargets.ErrUnauthorized)
	// errProviderDown: the Service answers, but the provider gives it no
	// access token for now.
	errProviderDown = fmt.Errorf("the provider of the storage gives no access token now: %w", blobtargets.ErrUnavailable)
	// errStorageMoved: the Service keeps another storage now; the next use
	// takes it.
	errStorageMoved = fmt.Errorf("the storage of the player changed: %w", blobtargets.ErrUnavailable)
	// errAccessExpired: no valid access token without the Service.
	errAccessExpired = fmt.Errorf("the access token of the storage expired and the Service does not answer: %w", blobtargets.ErrUnavailable)
	// errUnknownStorageKind: a kind of storage this Daemon does not know.
	errUnknownStorageKind = errors.New("unknown kind of storage: update SyncSave")
)

// accessToken is the last access token the Service gave, with the end of
// its validity on the monotonic clock of this process (INV-16). It is in
// memory only: after a restart the token of state.json has no known end, so
// another one is asked, and the old one only serves while the Service does
// not answer.
type accessToken struct {
	account string
	token   string
	until   time.Duration
}

// keepAccessToken records the token of a credential the Service just gave.
func (o *Ops) keepAccessToken(cred protocol.StorageCredential) {
	valid := time.Duration(min(cred.ExpiresInSeconds, int64(24*time.Hour/time.Second))) * time.Second
	o.accessToken = &accessToken{account: cred.Username, token: cred.AccessToken, until: o.cfg.Clock.Now() + valid}
}

// validToken is a token of the account of sto that stays valid for margin
// at least, "" without one.
func (o *Ops) validToken(sto *state.StorageState, margin time.Duration) string {
	if t := o.accessToken; t != nil && t.account == sto.Username && t.until-o.cfg.Clock.Now() > margin {
		return t.token
	}
	return ""
}

// lastToken is a token worth trying while no other can be had: one that is
// still valid, or the one of state.json, whose end is unknown after a
// restart; "" without one.
func (o *Ops) lastToken(sto *state.StorageState) string {
	if t := o.validToken(sto, 0); t != "" {
		return t
	}
	if o.accessToken == nil || o.accessToken.account != sto.Username {
		return sto.AccessToken
	}
	return ""
}

func sameStorageState(a, b *state.StorageState) bool {
	return a.Kind == b.Kind && a.URL == b.URL && a.Username == b.Username
}

// askStorage asks the Service for the credential of the storage of the
// Player. Its errors are those of adoptStorage, sorted: errAccessWithdrawn,
// errProviderDown, errUnknownStorageKind, errInvalidCredential, or
// errStorageCredential when the Service gave none.
func (o *Ops) askStorage(ctx context.Context, c *service.Client) (*state.StorageState, error) {
	cred, err := c.GetStorage(ctx)
	switch {
	case service.IsCode(err, protocol.CodeStorageAuthFailed):
		return nil, errAccessWithdrawn
	case service.IsCode(err, protocol.CodeStorageUnavailable):
		return nil, errProviderDown
	case err != nil:
		return nil, fmt.Errorf("%w: %w", errStorageCredential, err)
	}
	return o.credentialState(cred)
}

// readyStorage makes sure st.Storage can be used now: for a storage reached
// by OAuth, that this Device holds an access token valid for a while. The
// Service may answer another storage than the one of st, which then takes
// its place. A storage with a password is always ready. The caller saves st.
func (o *Ops) readyStorage(ctx context.Context, c *service.Client, st *state.State) error {
	sto := st.Storage
	if !protocol.OAuthStorageKind(sto.Kind) {
		return nil
	}
	if t := o.validToken(sto, accessTokenMargin); t != "" {
		sto.AccessToken = t
		return nil
	}
	fresh, err := o.askStorage(ctx, c)
	if err != nil {
		if errors.Is(err, errProviderDown) || errors.Is(err, errStorageCredential) {
			if t := o.lastToken(sto); t != "" {
				// The token in hand may still do; a refusal ends its use.
				o.accessToken = &accessToken{account: sto.Username, token: t, until: o.cfg.Clock.Now() + accessTokenMargin + time.Minute}
				sto.AccessToken = t
				return nil
			}
		}
		return err
	}
	if sameStorageState(sto, fresh) {
		sto.AccessToken, sto.AccountLabel = fresh.AccessToken, fresh.AccountLabel
		return nil
	}
	o.cfg.Logger.Info("another storage of the player was received from the Service", "kind", fresh.Kind)
	st.Storage = fresh
	return nil
}

// tokenSource gives the access tokens of sto to the Google Drive client. A
// token refused, or that ends within accessTokenMargin, is asked again from
// the Service c, in the middle of an upload included (E08-REQ-54). Without
// c (an export while the Service does not answer), only the token in hand
// serves, then errAccessExpired.
func (o *Ops) tokenSource(c *service.Client, sto *state.StorageState) gdrive.TokenSource {
	return func(ctx context.Context, refused string) (string, error) {
		if refused != "" && o.accessToken != nil && o.accessToken.token == refused {
			o.accessToken.until = 0
		}
		if t := o.validToken(sto, accessTokenMargin); t != "" && t != refused {
			sto.AccessToken = t
			return t, nil
		}
		if c == nil {
			if t := o.lastToken(sto); t != "" && t != refused {
				return t, nil
			}
			return "", errAccessExpired
		}
		fresh, err := o.askStorage(ctx, c)
		if err != nil {
			if t := o.lastToken(sto); refused == "" && t != "" && !errors.Is(err, blobtargets.ErrUnauthorized) {
				return t, nil
			}
			return "", err
		}
		if !sameStorageState(sto, fresh) {
			return "", errStorageMoved
		}
		sto.AccessToken = fresh.AccessToken
		return fresh.AccessToken, nil
	}
}

// startGoogleConnect opens the way to connect Google Drive: a single-use
// link to the web account space of the Service (story 7.3), where the player
// approves SyncSave (E08-REQ-62). This Device never talks to the OAuth
// server: it then follows the storage at the Service.
func (o *Ops) startGoogleConnect(ctx context.Context, c *service.Client, st *state.State) (StorageStatus, error) {
	o.storageLogin = nil
	kinds, err := c.StorageKinds(ctx)
	if err != nil && !serviceLacks(err) {
		return StorageStatus{}, storageServiceError(err, "tell which storages it offers")
	}
	if !slices.Contains(kinds, protocol.StorageKindGoogleDrive) {
		return StorageStatus{}, opErr(CodeStorageNotOffered, "this Service does not offer Google Drive")
	}
	link, err := o.accountLink(ctx, c, st)
	if err != nil {
		return StorageStatus{}, err
	}
	o.storageLogin = &storageLogin{google: true, link: link.URL, started: o.cfg.Clock.Now(), replaces: st.Storage != nil}
	o.cfg.Logger.Info("google drive connection started in the web account space")
	return StorageStatus{State: StorageWaitingLogin, Kind: protocol.StorageKindGoogleDrive, LoginURL: link.URL}, nil
}

// serviceLacks reports an older Service without the route asked.
func serviceLacks(err error) bool {
	var pe *service.ProblemError
	return errors.As(err, &pe) && pe.Status == 404
}

// pollGoogleConnect asks the Service once whether Google Drive is connected
// now.
func (o *Ops) pollGoogleConnect(ctx context.Context, st *state.State) (StorageStatus, error) {
	l := o.storageLogin
	waiting := StorageStatus{State: StorageWaitingLogin, Kind: protocol.StorageKindGoogleDrive, LoginURL: l.link}
	if o.cfg.Clock.Now()-l.started > storageLoginTimeout {
		o.storageLogin = nil
		return StorageStatus{}, opErr(CodeStorageLoginExpired, "Google Drive was not connected within 20 minutes: start again")
	}
	c, err := o.client(st)
	if err != nil {
		return StorageStatus{}, err
	}
	sto, err := o.askStorage(ctx, c)
	var pe *service.ProblemError
	switch {
	case service.IsCode(err, protocol.CodeStorageNotConnected), errors.Is(err, errAccessWithdrawn):
		return waiting, nil
	case errors.Is(err, errProviderDown):
		waiting.Code = CodeStorageUnavailable
		return waiting, nil
	case errors.As(err, &pe) && pe.Status < 500:
		o.storageLogin = nil
		return StorageStatus{}, storageServiceError(err, "give the access to the storage")
	case errors.Is(err, errStorageCredential):
		waiting.Code = CodeServiceUnreachable
		return waiting, nil
	case err != nil:
		o.storageLogin = nil
		return StorageStatus{}, storageError(err)
	case sto.Kind != protocol.StorageKindGoogleDrive:
		return waiting, nil
	}
	st.Storage = sto
	st.StorageChosen = true
	o.storageRefusedAt = nil
	if err := o.save(st); err != nil {
		return StorageStatus{}, err
	}
	o.storageLogin = nil
	o.cfg.Logger.Info("storage of the player connected", "kind", sto.Kind)
	return storageStatusOf(sto), nil
}

// offeredKinds are the kinds of storage the Service lets the player connect
// on the web, for the window; nil when it does not tell.
func (o *Ops) offeredKinds(ctx context.Context, c *service.Client) []string {
	kinds, err := c.StorageKinds(ctx)
	if err != nil {
		return nil
	}
	known := kinds[:0]
	for _, k := range kinds {
		if k == protocol.StorageKindWebDAV || k == protocol.StorageKindGoogleDrive {
			known = append(known, k)
		}
	}
	return known
}

// accessExpiredError names, for an export without the Service, where the
// player finds the archive of the Version id (E08-REQ-60).
func accessExpiredError(playerID, id string) error {
	name, err := version.BlobKey(playerID, id)
	if err != nil {
		name = shortVersion(id)
	}
	return opErr(CodeStorageAccessExpired, "the Service cannot be reached and the access to your Google Drive has expired; the archive of the Head %s is in the folder %s of your Google Drive, under the name %s",
		shortVersion(id), gdrive.FolderName, name)
}
