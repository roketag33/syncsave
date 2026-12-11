// The history of a Save on the Deck (ECR-34): its Versions in the order of
// GET /v1/history, which is the order the Service received them, never
// sorted by a date of a Device (E05-REQ-59, INV-16). The Head is marked and
// has nothing to restore; while a Version is in an open Conflict, no
// restoration is possible until the Conflict is decided. A restoration goes
// through POST /v1/restorations, which archives before it writes (INV-7).
import type { HistoryEntry, RestoreResult, SaveKey } from '../backend';
import { buildCards, sameKey, type CardContext, type CardRow } from './conflicts';
import { formatDate } from './format';

export interface HistoryLine {
  versionId: string;
  head: boolean;
  inOpenConflict: boolean;
  /** decky.history.current on the Head. */
  mark?: string;
  /** Origin, emulator, session, upload, date of the Device, size. */
  rows: CardRow[];
  /** restore.confirm with the date the Service received it, shown while A is held. */
  confirm: string;
}

export function historyLines(versions: readonly HistoryEntry[] | null | undefined, ctx: CardContext): HistoryLine[] {
  const list = Array.isArray(versions) ? versions : [];
  return list.map((entry) => {
    // One Version at a time: buildCards never reorders a single card.
    const rows = buildCards([entry], ctx)[0]?.rows ?? [];
    const date = formatDate(entry.received_at, ctx.lang) ?? ctx.t('decky.card.date_unknown');
    return {
      versionId: entry.version_id,
      head: entry.head === true,
      inOpenConflict: entry.in_open_conflict === true,
      mark: entry.head === true ? ctx.t('decky.history.current') : undefined,
      rows,
      confirm: ctx.t('restore.confirm', { date }),
    };
  });
}

/** A Version of an open Conflict blocks every restoration of the Save. */
export function restoreBlocked(versions: readonly HistoryEntry[] | null | undefined): boolean {
  return (Array.isArray(versions) ? versions : []).some((v) => v.in_open_conflict === true);
}

export interface RestoreMessage {
  key: string;
  args?: Readonly<Record<string, string>>;
}

/**
 * The message of a restoration the Daemon accepted, as on the desktop: kept
 * in a Conflict when the Service kept it beside another Head, or when the
 * synchronisation that followed met a Version of this Deck not sent yet
 * (INV-3); written when the emulator closes when it is open; else done.
 */
export function restoreOutcome(result: RestoreResult | null | undefined, key: SaveKey | undefined, names: ReadonlyMap<string, string>): RestoreMessage {
  const items = (Array.isArray(result?.sync?.items) ? result.sync.items : []).filter(
    (item) => item && (!item.key || !key || sameKey(item.key, key)),
  );
  if (!result || result.head !== result.version_id || items.some((i) => i.action === 'conflict' || i.state === 'conflict')) {
    return { key: 'decky.history.kept_in_conflict' };
  }
  const running = items.find((i) => i.cause === 'emulator_running');
  if (running) return { key: 'decky.history.restore_on_close', args: { emulator: names.get(running.adapter) ?? running.adapter } };
  return { key: 'decky.history.restored' };
}

/** Why a line cannot be restored, as a message key; undefined when it can. */
export function restoreRefusal(line: HistoryLine, lines: readonly HistoryLine[]): string | undefined {
  if (line.head) return 'decky.history.nothing_to_restore';
  if (lines.some((l) => l.inOpenConflict)) return 'decky.history.conflict_first';
  return undefined;
}
