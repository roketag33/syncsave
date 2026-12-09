// The history of a Save (ECR-17): every Version the local API gives, in its
// order (INV-8, INV-16); the Versions the player did not take when deciding
// a Conflict here come first, marked "Not taken" (E04-REQ-50); and the toast
// of a restoration (E04-REQ-52, E04-REQ-53).
import type { HistoryEntry, RestoreResult, SaveKey, StateCode, StatusBinding } from '../api/client';
import { emulatorName, sameKey, saveKeyId } from './conflicts';

/**
 * The Versions not taken, by Save: { "<system>/<TITLE>/<format_family>/<slot>": [version_id...] }
 * [HYPOTHÈSE : the Service does not keep which Version lost a Conflict; the
 * window remembers it in its local storage, so a Conflict decided from the
 * command line or on another Device has no "Not taken" mark].
 */
export const notTakenStorageKey = 'syncsave.not_taken';

type NotTaken = Record<string, string[]>;

function storage(): Storage | null {
  try {
    return typeof window === 'undefined' ? null : window.localStorage;
  } catch {
    return null;
  }
}

/** Reads the Versions not taken; anything unreadable reads as none. */
export function loadNotTaken(): NotTaken {
  let raw: string | null;
  try {
    raw = storage()?.getItem(notTakenStorageKey) ?? null;
  } catch {
    return {};
  }
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return {};
    const out: NotTaken = {};
    for (const [key, ids] of Object.entries(parsed)) {
      if (Array.isArray(ids)) out[key] = ids.filter((id): id is string => typeof id === 'string');
    }
    return out;
  } catch {
    return {};
  }
}

export function notTakenFor(key: SaveKey): string[] {
  return loadNotTaken()[saveKeyId(key)] ?? [];
}

/** Records the Versions not taken by the last choice on this Save, in place of the previous ones. */
export function rememberNotTaken(key: SaveKey, versionIds: readonly string[]): void {
  const all = loadNotTaken();
  all[saveKeyId(key)] = [...versionIds];
  try {
    storage()?.setItem(notTakenStorageKey, JSON.stringify(all));
  } catch {
    // Not recorded: the history shows no "Not taken" mark for this choice.
  }
}

/**
 * Forgets a Version restored here: it is the player's choice now, so it is
 * no longer "Not taken" when a later Version becomes the Head [HYPOTHÈSE :
 * the mark stays as long as the Version is kept and not restored, even
 * after later Versions became the Head].
 */
export function forgetNotTaken(key: SaveKey, versionId: string): void {
  const all = loadNotTaken();
  const id = saveKeyId(key);
  const ids = all[id];
  if (!ids || !ids.includes(versionId)) return;
  all[id] = ids.filter((v) => v !== versionId);
  try {
    storage()?.setItem(notTakenStorageKey, JSON.stringify(all));
  } catch {
    // Not recorded: the mark stays.
  }
}

/** States of a Binding whose Version of this Device waits to be sent. */
const waitingStates: readonly StateCode[] = ['local_changes', 'upload_pending'];

/**
 * A Version of this Device not sent yet: a restoration ends in a Conflict
 * when it differs (INV-3), so the dialog says so beforehand.
 */
export function waitingUpload(bindings: readonly StatusBinding[]): boolean {
  return bindings.some((b) => waitingStates.includes(b.state));
}

export interface HistoryItem {
  entry: HistoryEntry;
  notTaken: boolean;
}

/**
 * The history in the order of the API, never sorted by a date: only the
 * Versions not taken, when not the Head, move to the top, in the order of
 * the API between them.
 */
export function historyItems(versions: readonly HistoryEntry[] | null, notTaken: readonly string[]): HistoryItem[] {
  const items = (versions ?? []).map((entry) => ({ entry, notTaken: !entry.head && notTaken.includes(entry.version_id) }));
  return [...items.filter((i) => i.notTaken), ...items.filter((i) => !i.notTaken)];
}

/** A Version of an open Conflict blocks every restoration of the Save until the Conflict is decided. */
export function restoreBlocked(versions: readonly HistoryEntry[] | null): boolean {
  return (versions ?? []).some((v) => v.in_open_conflict);
}

export interface ToastMessage {
  messageKey: string;
  args?: Readonly<Record<string, string | number>>;
}

/**
 * The restoration ended in a Conflict: the Service kept the Version beside
 * another Head, or the synchronisation that followed met a Version of this
 * Device not sent yet (INV-3: both are kept).
 */
export function restoreKeptInConflict(result: RestoreResult): boolean {
  if (result.head !== result.version_id) return true;
  return (result.sync?.items ?? []).some(
    (item) => (!item.key || sameKey(item.key, result.key)) && (item.action === 'conflict' || item.state === 'conflict'),
  );
}

/**
 * The toast of a restoration: kept in a Conflict when another Version was
 * there, else written when the emulator closes when it is open
 * (E04-REQ-53), else done.
 */
export function restoreToast(
  result: RestoreResult,
  names: ReadonlyMap<string, string>,
  dateLabel: string,
): ToastMessage {
  if (restoreKeptInConflict(result)) return { messageKey: 'desktop.restore.kept_in_conflict' };
  const running = (result.sync?.items ?? []).find(
    (item) => item.cause === 'emulator_running' && (!item.key || sameKey(item.key, result.key)),
  );
  if (running) return { messageKey: 'desktop.restore.on_close', args: { emulator: emulatorName(running.adapter, names) ?? running.adapter } };
  return { messageKey: 'desktop.restore.done', args: { date: dateLabel } };
}
