package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/roketag33/syncsave/internal/client/blobtargets"
	"github.com/roketag33/syncsave/internal/client/blobtargets/webdav"
	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/protocol"
	"github.com/roketag33/syncsave/internal/server/blob"
	"github.com/roketag33/syncsave/internal/server/credentials"
	"github.com/roketag33/syncsave/internal/server/storageoauth"
	"github.com/roketag33/syncsave/internal/server/store"
)

// BlobGrace is how long the archive of a pruned Version outlives the row of
// its last Version (AD-20, assumption of a one-day delay): the nightly copy
// dumps the database before the archives, so every Version of a dump keeps
// its archive in the same copy.
const BlobGrace = 24 * time.Hour

// DefaultPruneEvery is the pause between two pruning passes when RunPruner
// is given none. Assumption, to be confirmed by the user: hourly pruning.
const DefaultPruneEvery = time.Hour

// PruneStore is the part of the database the pruner uses.
type PruneStore interface {
	PruneHistory(ctx context.Context) (store.PruneStats, error)
	SweepBlobs(ctx context.Context, grace time.Duration) ([]store.SweptBlob, error)
}

// Prune runs one pruning pass: it removes the Versions the Service no
// longer keeps (store.PruneHistory: the 10 latest, those younger than 30
// days, the Head and the Versions of open Conflicts stay; AD-04, INV-8),
// then deletes the records of the archives unreferenced for BlobGrace and
// their files. A file already missing is not an error. Failures are logged
// with counts and Version ids, never a path, and returned joined; the sweep
// runs even when the history pruning failed.
func Prune(ctx context.Context, st PruneStore, blobs blob.Store, log *slog.Logger) error {
	if st == nil || blobs == nil {
		return errors.New("api: pruning needs a store and a blob store")
	}
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	log = log.With("component", "pruner")
	level := func() slog.Level {
		if ctx.Err() != nil {
			return slog.LevelWarn // the Service is stopping
		}
		return slog.LevelError
	}

	var errs []error
	stats, err := st.PruneHistory(ctx)
	if err != nil {
		errs = append(errs, err)
		log.LogAttrs(ctx, level(), "history pruning failed",
			slog.Int("saves", stats.Saves),
			slog.Int("versions", stats.Versions),
			slog.String("error", errorWithoutPath(err)),
		)
	}

	swept, err := st.SweepBlobs(ctx, BlobGrace)
	if err != nil {
		errs = append(errs, err)
		log.LogAttrs(ctx, level(), "archive sweep failed", slog.String("error", errorWithoutPath(err)))
	}
	failed := 0
	for _, b := range swept {
		key, err := version.BlobKey(b.PlayerID, b.VersionID)
		if err == nil {
			err = blobs.Delete(ctx, key)
		}
		if err != nil && !errors.Is(err, blob.ErrNotFound) {
			failed++
			errs = append(errs, err)
			// The record is gone: the file stays until an operator removes
			// it. The Version id lets them find it; no path is logged.
			log.LogAttrs(ctx, level(), "archive file not deleted",
				slog.String("version_id", b.VersionID),
				slog.String("error", errorWithoutPath(err)),
			)
		}
	}

	log.LogAttrs(ctx, slog.LevelInfo, "pruning pass done",
		slog.Int("saves", stats.Saves),
		slog.Int("versions", stats.Versions),
		slog.Int("archives_swept", len(swept)),
		slog.Int("archive_files_failed", failed),
	)
	return errors.Join(errs...)
}

// RunPruner runs a pruning pass at once, then one every every (0 or less
// means DefaultPruneEvery), until ctx ends. A failed pass is logged by Prune
// and never stops the Service; the next pass tries again.
func RunPruner(ctx context.Context, st PruneStore, blobs blob.Store, log *slog.Logger, every time.Duration) {
	RunPrunerWith(ctx, st, blobs, nil, log, every)
}

// RunPrunerWith is RunPruner that also deletes, at every pass, the archives
// of pruned Versions kept in the storage of their Player
// (PrunePlayerStorage), when player is not nil.
func RunPrunerWith(ctx context.Context, st PruneStore, blobs blob.Store, player *PlayerStorage, log *slog.Logger, every time.Duration) {
	if every <= 0 {
		every = DefaultPruneEvery
	}
	if ctx.Err() != nil {
		return
	}
	pass := func() {
		_ = Prune(ctx, st, blobs, log)
		if player != nil && ctx.Err() == nil {
			_ = PrunePlayerStorage(ctx, *player, log)
		}
	}
	pass()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pass()
		}
	}
}

// PlayerDeleteTimeout bounds the deletion of one archive from the storage
// of a Player.
const PlayerDeleteTimeout = time.Minute

// PlayerPruneStore is the part of the database the pruning of the storage
// of the Players uses.
type PlayerPruneStore interface {
	SweepPlayerBlobs(ctx context.Context, grace time.Duration, del func(context.Context, store.SweptBlob) error) (store.PlayerSweepStats, error)
	StorageConnection(ctx context.Context, playerID string) (store.StorageConnection, error)
	// MarkStorageError records that the storage refused the credential
	// sealed as sealed (story 8.4).
	MarkStorageError(ctx context.Context, playerID, code string, sealed []byte) (bool, error)
}

// PlayerStorage is what the Service needs to delete archives from the
// storage of the Players: the records and the sealed credentials, the key
// that opens them, and the HTTP client that reaches the storage (nil means
// webdav.NewGuardedHTTPClient with no option: no loopback, private nor
// link-local address, E08-REQ-31).
type PlayerStorage struct {
	Store      PlayerPruneStore
	Sealer     *credentials.Sealer
	HTTPClient *http.Client
	// Google reaches the Google Drive of the Players (story 8.2); nil: their
	// archives wait, with the code storage_unavailable.
	Google *storageoauth.Google
}

// Errors of the opening of the storage of a Player during pruning.
var (
	errPruneSealOpen   = errors.New("api: the storage credential cannot be unsealed")
	errPruneStorageBad = errors.New("api: the storage credential cannot be used")
)

// pruneCode is the stable code of a failed deletion in the storage of a
// Player, for the log.
func pruneCode(err error) string {
	switch {
	case errors.Is(err, store.ErrStorageNotConnected):
		return protocol.CodeStorageNotConnected
	case errors.Is(err, errPruneSealOpen):
		return protocol.CodeStorageEncryptionUnavailable
	case errors.Is(err, errPruneStorageBad):
		return protocol.CodeStorageURLInvalid
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return webdav.CodeUnavailable
	}
	return webdav.Code(err)
}

// pruneError is a failed deletion in the storage of a Player, as
// PrunePlayerStorage logs and returns it: its text is only its stable code,
// since the error of a transport may name the host of the storage (a TLS
// certificate valid for another name, follow-up review of story 8.3); its
// cause stays reachable by errors.Is and errors.As.
type pruneError struct {
	code string
	err  error
}

func (e *pruneError) Error() string { return "player storage: " + e.code }
func (e *pruneError) Unwrap() error { return e.err }

// openGoogleDrive opens the Google Drive of conn with the refresh token the
// Service keeps. An access already known as withdrawn is not tried again
// until the player connects it again (E08-REQ-52).
func openGoogleDrive(ps PlayerStorage, conn store.StorageConnection) (blobtargets.Store, error) {
	if ps.Google == nil {
		return nil, fmt.Errorf("api: Google Drive is not configured: %w", blobtargets.ErrUnavailable)
	}
	if conn.ErrorCode == store.StorageErrorAuthFailed {
		return nil, fmt.Errorf("api: the access to the storage was withdrawn: %w", blobtargets.ErrUnauthorized)
	}
	plain, err := ps.Sealer.Open(conn.PasswordSealed, credentials.OAuthStorageAAD(conn.PlayerID, conn.Kind, conn.Username))
	if err != nil {
		return nil, errPruneSealOpen
	}
	refresh := string(plain)
	clear(plain)
	return ps.Google.Drive(ps.Google.Source(refresh))
}

// refusedAccess reports whether a failed deletion tells that the player
// must connect their storage again: a refused password, or for an OAuth
// storage the provider telling that the access was withdrawn, not a mere
// refused access token (E08-REQ-52).
func refusedAccess(kind string, err error) bool {
	if protocol.OAuthStorageKind(kind) {
		return errors.Is(err, storageoauth.ErrInvalidGrant)
	}
	return pruneCode(err) == webdav.CodeAuthFailed
}

// PrunePlayerStorage runs one pass over the storage of the Players
// (E08-REQ-27 to E08-REQ-31): every archive of a pruned Version kept in the
// storage of its Player and unreferenced for BlobGrace is deleted there,
// with the credential the Service keeps, by store.SweepPlayerBlobs, which
// removes its record only once the deletion succeeded or the file was
// already missing. Only version.BlobKey(player, version) of such a record
// is deleted: never a file of another Player nor another file. A Store is
// opened once per Player and pass; after a failure of the storage of a
// Player, the other archives of that Player fail in this pass without a
// request, and are tried again at the next one with the others (E08-REQ-29).
// The log holds counts, Version ids and stable codes: never an address, a
// user name, a password nor a path.
func PrunePlayerStorage(ctx context.Context, ps PlayerStorage, log *slog.Logger) error {
	if ps.Store == nil || ps.Sealer == nil {
		return errors.New("api: pruning the storage of the players needs a store and a sealer")
	}
	if log == nil {
		log = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	log = log.With("component", "pruner")
	level := func() slog.Level {
		if ctx.Err() != nil {
			return slog.LevelWarn // the Service is stopping
		}
		return slog.LevelError
	}
	hc := ps.HTTPClient
	if hc == nil {
		hc = webdav.NewGuardedHTTPClient(webdav.GuardOptions{})
	}
	stores := map[string]blobtargets.Store{}
	broken := map[string]error{}
	// sealed is the sealed credential each Player's Store was opened with;
	// refused, the Players whose storage refused it in this pass.
	sealed := map[string][]byte{}
	sealedKind := map[string]string{}
	var refused []string
	open := func(ctx context.Context, playerID string) (blobtargets.Store, error) {
		conn, err := ps.Store.StorageConnection(ctx, playerID)
		if err != nil {
			return nil, err
		}
		sealed[playerID], sealedKind[playerID] = conn.PasswordSealed, conn.Kind
		if conn.Kind == protocol.StorageKindGoogleDrive {
			return openGoogleDrive(ps, conn)
		}
		if conn.Kind != protocol.StorageKindWebDAV {
			return nil, errPruneStorageBad
		}
		plain, err := ps.Sealer.Open(conn.PasswordSealed, credentials.StorageAAD(playerID, conn.Kind, conn.URL, conn.Username))
		if err != nil {
			return nil, errPruneSealOpen
		}
		password := string(plain)
		clear(plain)
		s, err := webdav.New(webdav.Config{URL: conn.URL, Username: conn.Username, Password: password, HTTPClient: hc})
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errPruneStorageBad, err)
		}
		return s, nil
	}
	del := func(ctx context.Context, b store.SweptBlob) (err error) {
		defer func() {
			if err != nil {
				code := pruneCode(err)
				log.LogAttrs(ctx, level(), "player archive not deleted",
					slog.String("version_id", b.VersionID),
					slog.String("code", code),
				)
				err = &pruneError{code: code, err: err}
			}
		}()
		if err, ok := broken[b.PlayerID]; ok {
			return err
		}
		s, ok := stores[b.PlayerID]
		if !ok {
			s, err = open(ctx, b.PlayerID)
			if err != nil {
				broken[b.PlayerID] = err
				return err
			}
			stores[b.PlayerID] = s
		}
		key, err := version.BlobKey(b.PlayerID, b.VersionID)
		if err != nil {
			return err
		}
		dctx, cancel := context.WithTimeout(ctx, PlayerDeleteTimeout)
		defer cancel()
		if err := s.Delete(dctx, key); err != nil {
			// The storage of this Player failed: its other archives wait for
			// the next pass.
			broken[b.PlayerID] = err
			if refusedAccess(sealedKind[b.PlayerID], err) {
				refused = append(refused, b.PlayerID)
			}
			return err
		}
		return nil
	}
	stats, err := ps.Store.SweepPlayerBlobs(ctx, BlobGrace, del)
	if err != nil {
		log.LogAttrs(ctx, level(), "player archive sweep failed", slog.String("error", errorWithoutPath(err)))
	}
	// A storage that refused its credential is shown in error in the web
	// account space (story 8.4), once per Player and pass, after the sweep
	// so that no transaction of the sweep is held meanwhile. Only the
	// credential the pass used is marked: a reconnection in between is
	// left alone.
	for _, player := range refused {
		if _, merr := ps.Store.MarkStorageError(ctx, player, store.StorageErrorAuthFailed, sealed[player]); merr != nil {
			log.LogAttrs(ctx, level(), "player storage error not recorded", slog.String("error", errorWithoutPath(merr)))
			err = errors.Join(err, merr)
		}
	}
	log.LogAttrs(ctx, slog.LevelInfo, "player storage pruning pass done",
		slog.Int("player_archives_deleted", stats.Deleted),
		slog.Int("player_archives_failed", stats.Failed),
	)
	return err
}
