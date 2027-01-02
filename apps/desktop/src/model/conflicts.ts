// The Conflict cards (ECR-18, EXPERIENCE "version card"): every Version of a
// Conflict as a card of the same weight (INV-4, INV-5), in the order the
// local API gives (INV-16), with the lines the player compares and a written
// "differs" marker. Nothing here orders, marks or recommends a Version.
import type { ConflictEntry, ConflictVersions, SaveKey, StatusResult } from '../api/client';
import type { Translate } from '../i18n';
import { gameRowId } from './games';

/** Id of a logical Save, the same whatever the case of its title id. */
export function saveKeyId(key: SaveKey): string {
  return `${key.system}/${key.title_id.toUpperCase()}/${key.format_family}/${key.slot}`;
}

export function sameKey(a: SaveKey, b: SaveKey): boolean {
  return saveKeyId(a) === saveKeyId(b);
}

/** The Saves the status says are in conflict, sorted (a Save in conflict, or one of its Bindings). */
export function statusConflictKeys(status: StatusResult): string[] {
  const keys = new Set<string>();
  for (const save of status.saves) {
    if (!save.key) continue;
    if (save.conflict || save.bindings.some((b) => b.state === 'conflict')) keys.add(saveKeyId(save.key));
  }
  return [...keys].sort();
}

/** The keys that entered conflict since the previous status; none at the first status. */
export function newConflictKeys(previous: readonly string[] | null, next: readonly string[]): string[] {
  if (previous === null) return [];
  return next.filter((key) => !previous.includes(key));
}

/**
 * What "Later" postpones (INV-18): the Conflict by its id when this Device
 * knows it, else its Version of this Device; nothing when this Device does
 * not know the Conflict (the local API could only postpone every Conflict).
 */
export function laterRef(entry: ConflictEntry): string | null {
  if (!entry.known_here) return null;
  if (entry.conflict_id) return entry.conflict_id;
  return entry.versions.find((v) => v.this_device)?.version_id ?? null;
}

/**
 * Whether the player can decide this Conflict here: this Device knows it, or has
 * its game (`games`: the row ids of the games it has or can name). A new device
 * lists the Conflicts of the account too; those of games it has never seen are
 * decided where the games are.
 */
export function concernsHere(entry: ConflictEntry, games: { has(id: string): boolean }): boolean {
  return entry.known_here || games.has(gameRowId(entry.key.system, entry.key.title_id));
}

/** Codes of a refused choice that have their own message. */
export const resolveErrorCodes = ['unsent_version', 'conflict_closed', 'service_unreachable'] as const;
/** Codes of a refused restoration that have their own message. */
export const restoreErrorCodes = ['conflict_open', 'version_gone', 'service_unreachable'] as const;

/**
 * Refusals that say the Conflict is no longer open: `conflict_closed`, and
 * `unknown_version`, which the Daemon answers for a Conflict decided on
 * another Device (its Versions left the open Conflicts it knows).
 */
export const closedResolveCodes = ['conflict_closed', 'unknown_version'] as const;

export function isClosedRefusal(code: string | null): boolean {
  return code !== null && (closedResolveCodes as readonly string[]).includes(code);
}

export function resolveErrorKey(code: string): string {
  if (isClosedRefusal(code)) return 'desktop.conflict.error.conflict_closed';
  const known = (resolveErrorCodes as readonly string[]).includes(code);
  return `desktop.conflict.error.${known ? code : 'generic'}`;
}

/**
 * A Conflict found here and not sent yet has no id at the Service: it is
 * decided once a synchronisation sent it [HYPOTHÈSE : a Conflict not sent
 * yet is not decided from the window].
 */
export function resolvable(entry: ConflictEntry): boolean {
  return entry.conflict_id !== '';
}

/** The set of Versions of a Conflict, to tell when it changed. */
export function versionsSignature(entry: ConflictEntry): string {
  return entry.versions
    .map((v) => v.version_id)
    .sort()
    .join('|');
}

/** The entry of the same Save in a list of Conflicts, if it is still there. */
export function findEntry(entries: readonly ConflictEntry[] | null | undefined, key: SaveKey): ConflictEntry | undefined {
  return (entries ?? []).find((e) => sameKey(e.key, key));
}

export function restoreErrorKey(code: string): string {
  const known = (restoreErrorCodes as readonly string[]).includes(code);
  return `desktop.restore.error.${known ? code : 'generic'}`;
}

/** The cards in their order: the Versions of this Device first, then the others, each group in the order of the API. */
export function orderCards<T extends ConflictVersions>(versions: readonly T[]): T[] {
  return [...versions.filter((v) => v.this_device), ...versions.filter((v) => !v.this_device)];
}

/** Display names of the emulators of this Device, from the Bindings of the status. */
export function emulatorNames(status: StatusResult | null): ReadonlyMap<string, string> {
  const names = new Map<string, string>();
  for (const save of status?.saves ?? []) {
    for (const b of save.bindings) {
      if (b.display_name && b.display_name.trim() !== '' && !names.has(b.adapter)) names.set(b.adapter, b.display_name);
    }
  }
  return names;
}

export function emulatorName(adapter: string, names: ReadonlyMap<string, string>): string | null {
  if (adapter === '') return null;
  return names.get(adapter) ?? adapter;
}

/** An absolute date and time in the language of the window (never "yesterday" from the Device clock). */
export function formatDate(iso: string | null | undefined, lang: string): string | null {
  if (!iso) return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' }).format(d);
}

export function formatDuration(ms: number | null | undefined, t: Translate): string | null {
  if (ms === null || ms === undefined || !Number.isFinite(ms) || ms < 0) return null;
  const minutes = Math.floor(ms / 60_000);
  if (minutes < 1) return t('desktop.duration.under_minute');
  const hours = Math.floor(minutes / 60);
  if (hours === 0) return t('desktop.duration.minutes', { minutes });
  return t('desktop.duration.hours_minutes', { hours, minutes: String(minutes % 60).padStart(2, '0') });
}

/** A size in bytes, then in KB and MB (base 1024) with one decimal at most. */
export function formatSize(bytes: number | null | undefined, t: Translate, lang: string): string | null {
  if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) return null;
  if (bytes < 1024) return t('desktop.size.bytes', { value: bytes });
  const oneDecimal = new Intl.NumberFormat(lang, { maximumFractionDigits: 1 });
  if (bytes < 1024 * 1024) return t('desktop.size.kb', { value: oneDecimal.format(bytes / 1024) });
  return t('desktop.size.mb', { value: oneDecimal.format(bytes / (1024 * 1024)) });
}

export type CardRowId = 'emulator' | 'session' | 'upload' | 'saved' | 'size' | 'files';

/** The lines of a card, in the order of EXPERIENCE. */
export const conflictRows: readonly CardRowId[] = ['emulator', 'session', 'upload', 'saved', 'size', 'files'];
/** The lines of a compact card of the history. */
export const historyRows: readonly CardRowId[] = ['session', 'upload', 'size'];

export const rowLabelKeys: Readonly<Record<CardRowId, string>> = {
  emulator: 'desktop.card.emulator',
  session: 'desktop.card.session',
  upload: 'desktop.card.upload',
  saved: 'desktop.card.saved',
  size: 'desktop.card.size',
  files: 'desktop.card.files',
};

export interface CardRow {
  id: CardRowId;
  labelKey: string;
  /** The text shown; an unknown value says so. */
  value: string;
  known: boolean;
  /** The clock warning next to a date the Device gave (CONF-4). */
  warning?: string;
  /** The value differs from that of another card of the Conflict. */
  differs: boolean;
}

export interface Card {
  versionId: string;
  thisDevice: boolean;
  origin: string;
  rows: CardRow[];
}

export interface CardContext {
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
}

function originOf(v: ConflictVersions, allThisDevice: boolean, ctx: CardContext): string {
  const { t } = ctx;
  if (v.this_device) {
    // Two emulators of this PC: the origin names the emulator.
    const emulator = emulatorName(v.adapter, ctx.names);
    if (allThisDevice && emulator) return t('desktop.card.emulator_here', { emulator });
    return t('conflict.this_device');
  }
  return t('conflict.from_device', { device: v.device_name.trim() !== '' ? v.device_name : t('desktop.card.other_device') });
}

function rowOf(id: CardRowId, v: ConflictVersions, ctx: CardContext): CardRow {
  const { t, lang } = ctx;
  const row = (value: string | null, unknownKey: string, extra: Partial<CardRow> = {}): CardRow => ({
    id,
    labelKey: rowLabelKeys[id],
    value: value ?? t(unknownKey),
    known: value !== null,
    differs: false,
    ...extra,
  });
  switch (id) {
    case 'emulator':
      return row(emulatorName(v.adapter, ctx.names), 'desktop.card.emulator_unknown');
    case 'session': {
      const duration = formatDuration(v.session_duration_ms, t);
      return row(duration === null ? null : t('conflict.session', { duration }), 'desktop.card.session_unknown');
    }
    case 'upload': {
      // A Version the Service has not received yet is a known state ("not
      // sent yet"), not an unknown value: it can differ from a sent one.
      const date = formatDate(v.received_at, lang);
      return row(date === null ? t('desktop.card.not_sent') : t('desktop.card.sent', { date }), 'desktop.card.not_sent');
    }
    case 'saved': {
      const date = formatDate(v.device_saved_at, lang);
      const warning = date !== null && v.clock_doubtful === true ? { warning: t('conflict.clock_warning') } : {};
      return row(date === null ? null : t('desktop.card.saved_on', { date }), 'desktop.card.saved_unknown', warning);
    }
    case 'size':
      return row(formatSize(v.size_bytes, t, lang), 'desktop.card.size_unknown');
    case 'files': {
      const known = typeof v.files_changed === 'number' && typeof v.files_total === 'number';
      return row(
        known ? t('desktop.card.files_changed', { changed: v.files_changed as number, total: v.files_total as number }) : null,
        'desktop.card.files_unknown',
      );
    }
  }
}

/**
 * The cards of the Versions, in their order. With compare, a line is marked
 * "differs" when two cards show different known values for it [HYPOTHÈSE :
 * an unknown value never counts as a difference]. The lines that help no
 * choice are left out: a value that no card knows, and the emulator when each
 * card already has its name.
 */
export function buildCards(
  versions: readonly ConflictVersions[],
  ctx: CardContext,
  rows: readonly CardRowId[] = conflictRows,
  compare = true,
): Card[] {
  const ordered = orderCards(versions);
  const allThisDevice = ordered.length > 1 && ordered.every((v) => v.this_device);
  const cards = ordered.map((v) => ({
    versionId: v.version_id,
    thisDevice: v.this_device,
    origin: originOf(v, allThisDevice, ctx),
    rows: rows.map((id) => rowOf(id, v, ctx)),
  }));
  if (compare && cards.length > 1) {
    rows.forEach((_, i) => {
      const known = cards.map((c) => c.rows[i]).filter((r): r is CardRow => r !== undefined && r.known);
      if (new Set(known.map((r) => r.value)).size > 1) for (const r of known) r.differs = true;
    });
    const useful = rows.map((id, i) => cards.some((c) => c.rows[i]?.known) && !(id === 'emulator' && allThisDevice));
    for (const c of cards) c.rows = c.rows.filter((_, i) => useful[i]);
  }
  return cards;
}
