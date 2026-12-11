package console

import (
	"context"
	"time"

	"github.com/roketag33/syncsave/internal/client/daemon"
)

// API is what the application needs from the Daemon, through its local API
// (AD-03); *localapi.Client satisfies it.
type API interface {
	Status(ctx context.Context) (daemon.StatusResult, error)
	Games(ctx context.Context) (daemon.GamesResult, error)
	Sync(ctx context.Context) (daemon.SyncResult, error)
	StartJoin(ctx context.Context, req daemon.AccountRequest) (daemon.JoinStatus, error)
	JoinStatus(ctx context.Context) (daemon.JoinStatus, error)
	CancelJoin(ctx context.Context) (daemon.JoinStatus, error)
	CreateAccount(ctx context.Context, req daemon.AccountRequest) (daemon.AccountResult, error)
	// Story 6.2: the Conflicts of ECR-43, chosen by a hold of A (Resolve)
	// or postponed by B (Later).
	Conflicts(ctx context.Context) (daemon.ConflictsResult, error)
	Resolve(ctx context.Context, ref string) (daemon.ResolveResult, error)
	Later(ctx context.Context, ref string) (daemon.LaterResult, error)
	// Story 6.3: the history of a game and the restoration of a Version
	// (ECR-44), "Get my saves" of ECR-27, the links of the web account
	// space and of the purchase page, and the unpairing of ECR-46.
	History(ctx context.Context, adapter, titleID string) (daemon.HistoryResult, error)
	Restore(ctx context.Context, adapter, titleID, ref string) (daemon.RestoreResult, error)
	Export(ctx context.Context, out string) (daemon.ExportResult, error)
	AccountLink(ctx context.Context) (daemon.AccountLink, error)
	PurchaseLink(ctx context.Context) (daemon.PurchaseLink, error)
	Unpair(ctx context.Context) (daemon.UnpairResult, error)
}

// Clock is a monotonic clock (INV-16): Now is the time elapsed since a
// fixed start, never a wall-clock date. Tests pass a simulated clock whose
// Sleep moves time forward.
type Clock interface {
	Now() time.Duration
	Sleep(ctx context.Context, d time.Duration) error
}

type systemClock struct{ start time.Time }

// SystemClock is the monotonic clock of the process.
func SystemClock() Clock { return systemClock{start: time.Now()} }

// Now uses the monotonic reading of time.Now, which wall-clock changes do
// not move.
func (c systemClock) Now() time.Duration { return time.Since(c.start) }

func (systemClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
