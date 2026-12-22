// Package blobtargets is what every client of the storage of a Player has in
// common (E08): the interface the Daemon, the web account space and the
// pruning use, and the errors with their stable codes. The clients live in
// its sub-packages: webdav (Nextcloud included) and gdrive.
package blobtargets

import (
	"context"
	"errors"
	"io"

	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
)

// Store is the storage of a Player: a blob.Store that also tells whether a
// key already held a blob, and tests a connection.
type Store interface {
	blob.Store
	// Upload is Put that also reports whether key already held a blob, which
	// stays in place (existed true): size is then the size of that blob,
	// whose content the caller should check before trusting it (another
	// device, or anyone with access to the storage, wrote it).
	Upload(ctx context.Context, key string, r io.Reader) (size int64, existed bool, err error)
	// CheckAccount returns ErrOtherAccount when the storage holds archives or
	// a folder of other SyncSave accounts and nothing of the Player (story
	// 8.6). It only reads; a storage it cannot list gives an error, never an
	// approval.
	CheckAccount(ctx context.Context, playerID string) error
	// Test writes a small random file for the Player by the path of every
	// archive, reads it back, compares it and deletes it; the folder of the
	// Player stays (AccountFolder). A refused
	// credential gives ErrUnauthorized, a storage out of reach
	// ErrUnavailable, a refused request ErrRefused, a different content
	// ErrTestFailed.
	Test(ctx context.Context, playerID string) error
}

// Stable error codes of the storage of the Player (E08); the codes of a
// refused address are protocol.CodeStorageURLInsecure and
// protocol.CodeStorageURLInvalid.
const (
	// CodeAuthFailed: the storage refused the credential.
	CodeAuthFailed = protocol.CodeStorageAuthFailed
	// CodeUnavailable: the storage did not answer, or answered an error that
	// passes.
	CodeUnavailable = protocol.CodeStorageUnavailable
	// CodeRefused: the storage refused the request itself (a full quota, a
	// folder without the right to write): trying again at once would meet
	// the same answer.
	CodeRefused = "storage_refused"
	// CodeTestFailed: any other failure, among them a connection test that
	// read back something else than it wrote.
	CodeTestFailed = "storage_test_failed"
	// CodeAddressForbidden: the address of the storage resolves to a
	// loopback, private or link-local address, which the Service refuses to
	// reach (E08-REQ-31).
	CodeAddressForbidden = "storage_address_forbidden"
	// CodeOtherAccount: the storage already keeps the saves of another
	// SyncSave account (story 8.6).
	CodeOtherAccount = "storage_other_account"
)

// Errors of the storage. Their text holds neither an address, a user name
// nor a secret.
var (
	// ErrUnauthorized: the storage refused the credential.
	ErrUnauthorized = errors.New("storage refused the credential")
	// ErrUnavailable: network error, time limit, canceled or expired
	// context during a request, or an answer that passes.
	ErrUnavailable = errors.New("storage unavailable")
	// ErrRefused: the storage refused the request itself.
	ErrRefused = errors.New("storage refused the request")
	// ErrTestFailed: the connection test read back something else than it
	// wrote.
	ErrTestFailed = errors.New("storage did not give back what was written")
	// ErrAddressForbidden: the guarded client refused to connect because the
	// host of the storage resolves to an internal address.
	ErrAddressForbidden = errors.New("storage address resolves to an internal address")
	// ErrOtherAccount: the storage keeps the saves of other SyncSave accounts
	// and nothing of this one.
	ErrOtherAccount = errors.New("storage keeps the saves of another account")
)

// Code maps an error of a storage client to its stable code: "" for nil.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrAddressForbidden):
		// First: a refused address is also wrapped in ErrUnavailable.
		return CodeAddressForbidden
	case errors.Is(err, ErrOtherAccount):
		return CodeOtherAccount
	case errors.Is(err, ErrUnauthorized):
		return CodeAuthFailed
	case errors.Is(err, ErrUnavailable):
		return CodeUnavailable
	case errors.Is(err, ErrRefused):
		return CodeRefused
	case errors.Is(err, protocol.ErrStorageURLInsecure):
		return protocol.CodeStorageURLInsecure
	case errors.Is(err, protocol.ErrStorageURLInvalid):
		return protocol.CodeStorageURLInvalid
	default:
		return CodeTestFailed
	}
}
