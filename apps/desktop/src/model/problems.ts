// Problems (ECR-24, INV-9): one entry per game and cause of the failed
// Bindings, kept while GET /v1/status reports them (E04-REQ-12,
// E04-REQ-13), plus the failure of a synchronisation request, kept until the
// next one succeeds. Each entry has a cause, a consequence and an action.
import type { StateCode, StatusResult } from '../api/client';
import { isRemoved, programName, type GameRow } from './games';

export type ProblemAction =
  | { kind: 'retry' }
  | { kind: 'send_anyway'; targets: { adapter: string; title_id: string }[] }
  | { kind: 'check_update' };

/** The system does not let the application read the folder of a save (macOS). */
export const deniedCause = 'folder_access_denied';

/** The answer of an operation while macOS waits for the player: it did nothing, and comes by itself after. */
export const folderWaitingCode = 'folder_access_waiting';

export interface Problem {
  id: string;
  /** Name of the game, absent for a failed request. */
  game?: string;
  cause: string;
  causeKey: string;
  /** The emulator a message names. */
  emulator?: string;
  consequenceKey: string;
  action: ProblemAction;
}

/** Causes with a message of their own in desktop.json. */
export const knownCauses: readonly string[] = [
  'save_absent',
  'format_family_incompatible',
  'shrink_unconfirmed',
  'storage_error',
  // The storage of the player: refused, silent, full, or of a kind this version does not know (story 8.2).
  'storage_auth_failed',
  'storage_unavailable',
  'storage_refused',
  'storage_kind_unsupported',
  'non_portable_path',
  'unknown_adapter',
  'invalid_path',
  'read_error',
  deniedCause,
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

/** One entry per emulator whose folders the system does not show, whatever its number of games. */
export function deniedProblems(emulators: readonly string[]): Problem[] {
  return emulators.map((emulator) => ({
    id: `denied:${emulator}`,
    cause: deniedCause,
    causeKey: 'desktop.problems.access_denied',
    emulator,
    consequenceKey: 'desktop.problems.access_how',
    action: { kind: 'retry' },
  }));
}

/**
 * The entries of the failed Bindings of the rows, in the order of the rows;
 * those of an emulator of denied have theirs already.
 */
export function bindingProblems(rows: readonly GameRow[], denied: readonly string[] = []): Problem[] {
  const out: Problem[] = [];
  for (const row of rows) {
    const byCause = new Map<string, { adapter: string; title_id: string }[]>();
    for (const b of row.bindings) {
      if (b.state !== 'failed' || (b.cause === deniedCause && denied.includes(programName(b.display_name ?? '')))) continue;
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
        consequenceKey: shrink
          ? 'desktop.problems.consequence_not_sent'
          : cause === deniedCause
            ? 'desktop.problems.access_how'
            : 'desktop.problems.consequence_kept',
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

/**
 * Every active problem: the failed request first, then the refused update,
 * the emulators the system does not show, then the Bindings.
 */
export function allProblems(
  rows: readonly GameRow[],
  requestError: string | null,
  updateFailure?: UpdateFailure | null,
  denied: readonly string[] = [],
): Problem[] {
  return [
    ...(requestError ? [requestProblem(requestError)] : []),
    ...(updateFailure ? [updateProblem(updateFailure)] : []),
    ...deniedProblems(denied),
    ...bindingProblems(rows, denied),
  ];
}

// Story 4.1, INV-9: the last refused update of the client, kept while
// GET /v1/status reports it in update_failure (until a check or an apply
// succeeds). The version in place is kept: the action checks again.

/** update_failure of GET /v1/status. */
export interface UpdateFailure {
  code: string;
  version?: string;
}

export const updateProblemId = 'update';

/** The message of each code of a refused update, by kind of refusal. */
const updateCauses = new Map<string, string>([
  ['update_invalid_manifest', 'update_not_authentic'],
  ['update_untrusted_key', 'update_not_authentic'],
  ['update_invalid_signature', 'update_not_authentic'],
  ['update_size_mismatch', 'update_corrupted'],
  ['update_digest_mismatch', 'update_corrupted'],
  ['update_downgrade', 'update_downgrade'],
  ['update_no_file', 'update_no_file'],
  ['update_unreachable', 'update_unreachable'],
  ['update_install_failed', 'update_install_failed'],
]);

/** The codes of a refused update with a message of their own. */
export const knownUpdateCodes: readonly string[] = [...updateCauses.keys()];

export function updateCauseKey(code: string): string {
  return `desktop.cause.${updateCauses.get(code) ?? 'update_refused'}`;
}

/** The entry of a refused update. */
export function updateProblem(failure: UpdateFailure): Problem {
  return {
    id: updateProblemId,
    cause: failure.code,
    causeKey: updateCauseKey(failure.code),
    consequenceKey: 'desktop.problems.consequence_update_kept',
    action: { kind: 'check_update' },
  };
}

/**
 * Whether a status leaves nothing for a failed request to stand for: no
 * failed Binding and no work waiting (nothing queued, nothing to send or to
 * receive). The entry of the failed request then leaves (E04-REQ-13, ECR-24).
 */
export function isSettled(status: StatusResult): boolean {
  if ((status.queue_length ?? 0) > 0) return false;
  const waiting: readonly StateCode[] = ['failed', 'local_changes', 'behind', 'upload_pending'];
  return status.saves.every((s) => s.bindings.every((b) => !waiting.includes(b.state) || isRemoved(b)));
}

/** What waits for the player only, or for nothing: a game to launch here, the end of the one they play, a save they deleted. */
const waitsForThePlayer = ['game_not_launched', 'emulator_running', 'save_removed'];

/**
 * Whether the notification area says that something waits, or that there is no
 * network: it changes again when that ends, a few seconds or days later.
 */
export function stillWaits(status: StatusResult): boolean {
  if (status.offline === true || (status.queue_length ?? 0) > 0) return true;
  const waiting: readonly StateCode[] = ['local_changes', 'behind', 'upload_pending', 'unverified'];
  return status.saves.some((s) => s.bindings.some((b) => waiting.includes(b.state) && !waitsForThePlayer.includes(b.cause ?? '')));
}

/** What the notification area and the notifications read in a status. */
export function toldSignature(status: StatusResult): string {
  return JSON.stringify([
    status.offline,
    status.queue_length,
    status.licence,
    status.update_failure,
    status.denied_emulators,
    status.update?.available_version,
    status.saves.map((s) => [s.key, s.conflict?.conflict_id, s.bindings.map((b) => [b.adapter, b.state, b.cause])]),
  ]);
}

/**
 * The toasts to show: a toast of a failure only while its entry is still in
 * Problems, never longer (E04-REQ-14); an information toast, without a
 * problem, until its time is over.
 */
export function withActiveProblem<T extends { problemId?: string }>(toasts: readonly T[], problems: readonly Problem[]): T[] {
  return toasts.filter((toast) => toast.problemId === undefined || problems.some((p) => p.id === toast.problemId));
}
