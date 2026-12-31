// System notifications (ECR-23, E04-REQ-94, E04-REQ-95): only for a new
// Conflict, problems that last more than 15 minutes without a break, a
// storage that went away and a trial about to end; never for a successful
// upload. A pure rule: the hook gives it each status and the monotonic time
// of that status (INV-16), it gives back what to show and what it remembers.
//
// [HYPOTHÈSE : « échec » = au moins un problème actif sans interruption]
// [HYPOTHÈSE : « stockage déconnecté » = Binding en échec de cause
// storage_error ou storage_not_connected]
// [HYPOTHÈSE : seuil « essai bientôt terminé » = 3 jours, comptés par le Service]
import type { StatusResult } from '../api/client';
import { newConflictKeys, statusConflictKeys } from './conflicts';

/** Problems told once they last longer than this, on the monotonic clock. */
export const failureNotifyMs = 15 * 60_000;
/** A Daemon that does not answer for this long is told, once: the shell starts it again before. */
export const stoppedNotifyMs = 5 * 60_000;
/** A trial is about to end with this many days left or fewer (days counted by the Service). */
export const trialSoonDays = 3;
/** Causes of a failed Binding that mean the storage went away. */
export const storageCauses: readonly string[] = ['storage_error', 'storage_not_connected'];

export type NotificationKind = 'conflict' | 'failure' | 'storage' | 'trial' | 'update';

/** A notification to show: its body, a message of the catalogue with its arguments. */
export interface Notification {
  kind: NotificationKind;
  bodyKey: string;
  args?: Readonly<Record<string, number>>;
}

export interface NotifyState {
  /** The Saves in conflict at the previous status; null before the first one. */
  conflicts: readonly string[] | null;
  /** When the current run of problems started (monotonic); null while there is none. */
  problemsSince: number | null;
  /** The current run of problems was told. */
  problemsTold: boolean;
  /** The storage was away at the previous status; null before the first one (a storage already away at launch is not told). */
  storageAway: boolean | null;
  /** The upload_until of the trial already told; kept across launches by the caller. */
  trialTold: string | null;
  /** The new version already told; kept across launches by the caller. */
  updateTold: string | null;
}

export function initialNotifyState(trialTold: string | null = null, updateTold: string | null = null): NotifyState {
  return { conflicts: null, problemsSince: null, problemsTold: false, storageAway: null, trialTold, updateTold };
}

/** What a window opened in the background must know of the last one, which went. */
type Remembered = Pick<NotifyState, 'conflicts' | 'problemsTold' | 'storageAway'>;

export function remember(state: NotifyState): string {
  const kept: Remembered = { conflicts: state.conflicts, problemsTold: state.problemsTold, storageAway: state.storageAway };
  return JSON.stringify(kept);
}

/**
 * The state a window opened in the background goes on with. Nobody saw it
 * open: what was not told before is new, also when nothing was kept.
 */
export function recall(raw: string | null, trialTold: string | null, updateTold: string | null = null): NotifyState {
  const state: NotifyState = { ...initialNotifyState(trialTold, updateTold), conflicts: [], storageAway: false };
  try {
    const kept = JSON.parse(raw ?? '') as Partial<Remembered>;
    return {
      ...state,
      conflicts: Array.isArray(kept.conflicts) ? kept.conflicts.filter((k): k is string => typeof k === 'string') : [],
      problemsTold: kept.problemsTold === true,
      storageAway: kept.storageAway === true,
    };
  } catch {
    return state;
  }
}

export interface NotifyInput {
  status: StatusResult;
  /** The number of active problems (Problems, ECR-24) at this status. */
  problems: number;
  /** A game runs: a new version waits for its end to be told. */
  playing?: boolean;
}

/** Whether a failed Binding of the status says the storage went away. */
export function storageAway(status: StatusResult): boolean {
  return status.saves.some((s) => s.bindings.some((b) => b.state === 'failed' && storageCauses.includes(b.cause ?? '')));
}

/**
 * The notifications of one status, and the state to keep. A successful
 * upload is no input of this rule: it never gives a notification.
 */
export function nextNotifications(
  prev: NotifyState,
  input: NotifyInput,
  now: number,
): { state: NotifyState; notifications: Notification[] } {
  const out: Notification[] = [];

  // A new Conflict: one notification for the Saves that entered conflict
  // since the previous status; none for those already open at the first.
  const keys = statusConflictKeys(input.status);
  const fresh = newConflictKeys(prev.conflicts, keys);
  if (fresh.length > 0) out.push({ kind: 'conflict', bodyKey: 'desktop.notify.conflict', args: { n: fresh.length } });

  // Problems without a break for more than 15 minutes: once per run.
  let problemsSince = prev.problemsSince;
  let problemsTold = prev.problemsTold;
  if (input.problems > 0) {
    problemsSince ??= now;
    if (!problemsTold && now - problemsSince > failureNotifyMs) {
      problemsTold = true;
      out.push({ kind: 'failure', bodyKey: 'desktop.notify.failure' });
    }
  } else {
    problemsSince = null;
    problemsTold = false;
  }

  // The storage went away: once each time it goes.
  const away = storageAway(input.status);
  if (away && prev.storageAway === false) out.push({ kind: 'storage', bodyKey: 'desktop.notify.storage' });

  // A trial about to end: once per end of the trial the Service gives.
  let trialTold = prev.trialTold;
  const licence = input.status.licence;
  const days = licence?.trial_days_left;
  const until = licence?.upload_until ?? null;
  if (
    licence?.licence_state === 'trial' &&
    typeof days === 'number' &&
    days > 0 &&
    days <= trialSoonDays &&
    until !== null &&
    until !== trialTold
  ) {
    trialTold = until;
    out.push({ kind: 'trial', bodyKey: 'desktop.notify.trial', args: { n: days } });
  }

  // A new version: once per version, never during a game.
  let updateTold = prev.updateTold;
  const update = input.status.update;
  if (update?.available_version && update.available_version !== updateTold && !input.playing) {
    updateTold = update.available_version;
    out.push({ kind: 'update', bodyKey: update.automatic ? 'desktop.notify.update_auto' : 'desktop.notify.update' });
  }

  return {
    state: { conflicts: keys, problemsSince, problemsTold, storageAway: away, trialTold, updateTold },
    notifications: out,
  };
}
