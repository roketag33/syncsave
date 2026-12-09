// Problems (ECR-24, INV-9): one entry per game and cause of the failed
// Bindings, kept while GET /v1/status reports them (E04-REQ-12,
// E04-REQ-13), plus the failure of a synchronisation request, kept until the
// next one succeeds. Each entry has a cause, a consequence and an action.
import type { StateCode, StatusResult } from '../api/client';
import type { GameRow } from './games';

export type ProblemAction =
  | { kind: 'retry' }
  | { kind: 'send_anyway'; targets: { adapter: string; title_id: string }[] };

export interface Problem {
  id: string;
  /** Name of the game, absent for a failed request. */
  game?: string;
  cause: string;
  causeKey: string;
  consequenceKey: string;
  action: ProblemAction;
}

/** Causes with a message of their own in desktop.json. */
export const knownCauses: readonly string[] = [
  'save_absent',
  'format_family_incompatible',
  'shrink_unconfirmed',
  'storage_error',
  'non_portable_path',
  'unknown_adapter',
  'invalid_path',
  'read_error',
  'write_error',
  'invalid_device_token',
  'sync_disabled',
  'not_enrolled',
  // A request that outlasted its wait while the Daemon still answers.
  'daemon_timeout',
];

export function causeKey(cause: string): string {
  return knownCauses.includes(cause) ? `desktop.cause.${cause}` : 'desktop.cause.generic';
}

/** The entries of the failed Bindings of the rows, in the order of the rows. */
export function bindingProblems(rows: readonly GameRow[]): Problem[] {
  const out: Problem[] = [];
  for (const row of rows) {
    const byCause = new Map<string, { adapter: string; title_id: string }[]>();
    for (const b of row.bindings) {
      if (b.state !== 'failed') continue;
      const cause = b.cause && b.cause !== '' ? b.cause : 'generic';
      const targets = byCause.get(cause) ?? [];
      if (!targets.some((x) => x.adapter === b.adapter)) targets.push({ adapter: b.adapter, title_id: row.titleId });
      byCause.set(cause, targets);
    }
    for (const [cause, targets] of byCause) {
      const shrink = cause === 'shrink_unconfirmed';
      out.push({
        id: `${row.id}:${cause}`,
        game: row.name,
        cause,
        causeKey: causeKey(cause),
        consequenceKey: shrink ? 'desktop.problems.consequence_not_sent' : 'desktop.problems.consequence_kept',
        action: shrink ? { kind: 'send_anyway', targets } : { kind: 'retry' },
      });
    }
  }
  return out;
}

export const requestProblemId = 'request';

/** The entry of a synchronisation request that failed with code. */
export function requestProblem(code: string): Problem {
  return {
    id: requestProblemId,
    cause: code,
    causeKey: knownCauses.includes(code) ? `desktop.cause.${code}` : 'desktop.cause.daemon_error',
    consequenceKey: 'desktop.problems.consequence_kept',
    action: { kind: 'retry' },
  };
}

/** Every active problem: the failed request first, then the Bindings. */
export function allProblems(rows: readonly GameRow[], requestError: string | null): Problem[] {
  return [...(requestError ? [requestProblem(requestError)] : []), ...bindingProblems(rows)];
}

/**
 * Whether a status leaves nothing for a failed request to stand for: no
 * failed Binding and no work waiting (nothing queued, nothing to send or to
 * receive). The entry of the failed request then leaves (E04-REQ-13, ECR-24).
 */
export function isSettled(status: StatusResult): boolean {
  if ((status.queue_length ?? 0) > 0) return false;
  const waiting: readonly StateCode[] = ['failed', 'local_changes', 'behind', 'upload_pending'];
  return status.saves.every((s) => s.bindings.every((b) => !waiting.includes(b.state)));
}

/**
 * The toasts to show: a toast of a failure only while its entry is still in
 * Problems, never longer (E04-REQ-14); an information toast, without a
 * problem, until its time is over.
 */
export function withActiveProblem<T extends { problemId?: string }>(toasts: readonly T[], problems: readonly Problem[]): T[] {
  return toasts.filter((toast) => toast.problemId === undefined || problems.some((p) => p.id === toast.problemId));
}
