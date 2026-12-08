package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/roketag33/syncsave/internal/core/version"
	"github.com/roketag33/syncsave/internal/server/blob"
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
	if every <= 0 {
		every = DefaultPruneEvery
	}
	if ctx.Err() != nil {
		return
	}
	_ = Prune(ctx, st, blobs, log)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = Prune(ctx, st, blobs, log)
		}
	}
}
