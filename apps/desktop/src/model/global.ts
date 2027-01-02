// The global state (EXPERIENCE, global states; ECR-22): one line of status
// and one notification icon among five (E04-REQ-07).
import type { StatusResult } from '../api/client';
import type { TrayIcon } from '../api/transport';
import type { GameRow } from './games';

export interface GlobalInput {
  /** The local API does not answer (E04-REQ-05). */
  unreachable: boolean;
  status: StatusResult | null;
  rows: readonly GameRow[];
  /** A synchronisation asked by the player is in flight (E04-REQ-11). */
  syncInFlight: boolean;
  /** Number of active problems (failed Bindings and failed requests). */
  problems: number;
  /** Number of open Conflicts as the banner shows it; the rows in conflict when absent. */
  conflicts?: number;
}

export interface GlobalState {
  icon: TrayIcon;
  textKey: string;
  textArgs?: Readonly<Record<string, number>>;
  /** Only "Syncing…" moves, and only while a synchronisation runs. */
  animated: boolean;
  offline: boolean;
  /** No status yet: a neutral pill, never "up to date" before the Daemon said so. */
  loading?: boolean;
}

export function isOffline(status: StatusResult | null): boolean {
  if (!status) return false;
  if (status.offline === true) return true;
  return status.saves.some((s) =>
    s.bindings.some((b) => b.state === 'upload_pending' || (b.state === 'unverified' && (b.cause ?? 'offline') === 'offline')),
  );
}

export function conflictCount(rows: readonly GameRow[]): number {
  return rows.filter((r) => r.state === 'conflict').length;
}

/** The global state, by priority. */
export function globalState(input: GlobalInput): GlobalState {
  const offline = isOffline(input.status);
  if (input.unreachable) {
    return { icon: 'error', textKey: 'desktop.status.stopped', animated: false, offline: false };
  }
  // E04-REQ-11: "Syncing…" shows until the request answers, even over
  // active problems (a retry from Problems is a synchronisation too).
  if (input.syncInFlight) {
    return { icon: 'syncing', textKey: 'state.syncing', animated: true, offline };
  }
  if (input.problems > 0) {
    return { icon: 'error', textKey: 'desktop.problems_count', textArgs: { n: input.problems }, animated: false, offline };
  }
  // Nothing is read before the player answers macOS: never "up to date".
  if (input.status?.folder_access === 'waiting') {
    return { icon: 'attention', textKey: 'desktop.status.folder_waiting', animated: false, offline };
  }
  // Before the first status, nothing is known: neither "up to date" nor a
  // problem. The notification area has no neutral icon: it keeps the
  // static "syncing" one, with the loading text.
  if (!input.status) {
    return { icon: 'syncing', textKey: 'desktop.games.loading', animated: false, offline, loading: true };
  }
  const conflicts = input.conflicts ?? conflictCount(input.rows);
  if (conflicts > 0) {
    return { icon: 'attention', textKey: 'desktop.conflicts', textArgs: { n: conflicts }, animated: false, offline };
  }
  if (offline) {
    return { icon: 'offline', textKey: 'desktop.status.offline', animated: false, offline };
  }
  const pending = input.rows.filter((r) => r.state === 'local_changes' || (r.state === 'behind' && !r.notLaunched && !r.removed)).length;
  if (pending > 0) {
    return { icon: 'syncing', textKey: 'desktop.status.pending', textArgs: { n: pending }, animated: false, offline };
  }
  const empty = input.status.saves.length === 0;
  return { icon: 'ok', textKey: empty ? 'desktop.status.empty' : 'desktop.status.ok', animated: false, offline };
}
