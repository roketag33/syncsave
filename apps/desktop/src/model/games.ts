// The Games window model (ECR-16): one row per game, whatever the number of
// emulators that hold its save (E04-REQ-09), each in one of the seven states
// (E04-REQ-10), sorted by displayed name, never by a date (E04-REQ-17,
// INV-16).
import type { SaveKey, StateCode, StatusBinding, StatusResult } from '../api/client';
import type { components } from '../api/generated/schema';
import type { Translate } from '../i18n';

/** A Game of GET /v1/games (story 3.3): its name, from the catalogue or the player. */
export type GameInfo = components['schemas']['GameResult'];

/** Names of the games the Daemon knows, by row id (system and title id). */
export type GameNames = ReadonlyMap<string, string>;

export const noNames: GameNames = new Map();

/** The id of the row of a game: its system and its title id in upper case. */
export function gameRowId(system: string, titleId: string): string {
  return `${system}/${titleId.toUpperCase()}`;
}

/**
 * The names GET /v1/games gives (ECR-16), by row id: the key of the Save
 * when it has one, else its system and ref (for Switch, the TitleID). A
 * game without a name keeps the generic label; the first name wins.
 */
export function gameNames(games: readonly GameInfo[]): GameNames {
  const names = new Map<string, string>();
  for (const g of games) {
    const name = g.name?.trim() ?? '';
    if (name === '') continue;
    const id = g.key ? gameRowId(g.key.system, g.key.title_id) : gameRowId(g.system, g.ref);
    if (!names.has(id)) names.set(id, name);
  }
  return names;
}

/** The name of a game: the one the Daemon knows, else "Game {title_id}". */
export function gameLabel(names: GameNames, key: { system: string; title_id: string }, t: Translate): string {
  return names.get(gameRowId(key.system, key.title_id)) ?? t('desktop.games.unnamed', { title_id: key.title_id });
}

/** What asks for the names again: the set of games of the status. */
export function gamesSignature(status: StatusResult): string {
  const ids = new Set<string>();
  for (const s of status.saves) if (s.key) ids.add(gameRowId(s.key.system, s.key.title_id));
  return [...ids].sort().join('\n');
}

/** Row states by priority: the first one held by a Binding of the game wins. */
export const statePriority: readonly StateCode[] = [
  'failed',
  'conflict',
  'local_changes',
  'behind',
  'upload_pending',
  'unverified',
  'up_to_date',
];

export interface GameRow {
  /** Stable id of the row: system and title id, or "unknown" for Bindings without a key. */
  id: string;
  system: string;
  titleId: string;
  name: string;
  /** Display names of the emulators, without duplicates, in the order of the status. */
  emulators: string[];
  state: StateCode;
  /** Emulator whose open process delays the writing of a received version. */
  emulatorRunning?: string;
  /** The game never ran on this device: its save comes after the first launch. */
  notLaunched: boolean;
  /** The player deleted its save from every emulator of this device: the account keeps it. */
  removed: boolean;
  /** Bindings whose Adapter is no longer in the catalogue (no key). */
  keyless: boolean;
  bindings: StatusBinding[];
  /** The Saves of the game, each with the emulator of its first Binding, to read its history (ECR-17). */
  saves: RowSave[];
}

export interface RowSave {
  key: SaveKey;
  adapter: string;
}

export const unknownRowId = 'unknown';

/**
 * The program an Adapter reads, as the player knows it: "Dolphin (GameCube,
 * GCI)" and "Dolphin (Wii)" are both Dolphin.
 */
export function programName(displayName: string): string {
  return displayName.replace(/\s*\(.*\)$/, '') || displayName;
}

function emulatorName(b: StatusBinding): string {
  return b.display_name && b.display_name.trim() !== '' ? programName(b.display_name) : b.adapter;
}

/** A save the player deleted from this device: nothing failed, nothing waits. */
export function isRemoved(b: { state: StateCode; cause?: string }): boolean {
  return b.state === 'behind' && b.cause === 'save_removed';
}

export function rowState(bindings: readonly StatusBinding[], conflict: boolean): StateCode {
  let best = statePriority.length - 1;
  for (const b of bindings) {
    const i = statePriority.indexOf(b.state);
    if (i >= 0 && i < best) best = i;
  }
  const state = statePriority[best] ?? 'up_to_date';
  // An open Conflict of the Save is a conflict even before its Bindings say so.
  if (conflict && statePriority.indexOf(state) > statePriority.indexOf('conflict')) return 'conflict';
  return state;
}

/**
 * Builds the rows of the Games window from GET /v1/status, named from
 * GET /v1/games when the Daemon knows the name, else "Game {title_id}".
 */
export function buildRows(status: StatusResult, t: Translate, lang: string, names: GameNames = noNames): GameRow[] {
  const groups = new Map<string, { system: string; titleId: string; bindings: StatusBinding[]; conflict: boolean; saves: RowSave[] }>();
  const keyless: StatusBinding[] = [];
  for (const save of status.saves) {
    if (!save.key) {
      keyless.push(...save.bindings);
      continue;
    }
    // A game is (system, title id): two format families or slots of one
    // game stay on one row.
    const id = gameRowId(save.key.system, save.key.title_id);
    let g = groups.get(id);
    if (!g) {
      g = { system: save.key.system, titleId: save.key.title_id, bindings: [], conflict: false, saves: [] };
      groups.set(id, g);
    }
    g.bindings.push(...save.bindings);
    const first = save.bindings[0];
    if (first) g.saves.push({ key: save.key, adapter: first.adapter });
    if (save.conflict) g.conflict = true;
  }
  const rows: GameRow[] = [];
  for (const [id, g] of groups) {
    // An emulator the save was deleted from says nothing of the game, unless it is the only one.
    const held = g.bindings.filter((b) => !isRemoved(b));
    const shown = held.length > 0 ? held : g.bindings;
    const emulators: string[] = [];
    for (const b of shown) {
      const name = emulatorName(b);
      if (!emulators.includes(name)) emulators.push(name);
    }
    const running = g.bindings.find((b) => b.state === 'behind' && b.cause === 'emulator_running');
    rows.push({
      id,
      system: g.system,
      titleId: g.titleId,
      name: names.get(id) ?? t('desktop.games.unnamed', { title_id: g.titleId }),
      emulators,
      state: rowState(shown, g.conflict),
      emulatorRunning: running ? emulatorName(running) : undefined,
      notLaunched: shown.every((b) => b.state === 'behind' && b.cause === 'game_not_launched'),
      removed: held.length === 0 && g.bindings.length > 0 && !g.conflict,
      keyless: false,
      bindings: g.bindings,
      saves: g.saves,
    });
  }
  const collator = new Intl.Collator(lang);
  rows.sort((a, b) => collator.compare(a.name, b.name) || (a.titleId < b.titleId ? -1 : a.titleId > b.titleId ? 1 : 0));
  if (keyless.length > 0) {
    const emulators: string[] = [];
    for (const b of keyless) if (!emulators.includes(b.adapter)) emulators.push(b.adapter);
    rows.push({
      id: unknownRowId,
      system: '',
      titleId: '',
      name: t('desktop.games.unknown_emulator'),
      emulators,
      state: 'failed',
      notLaunched: false,
      removed: false,
      keyless: true,
      bindings: keyless,
      saves: [],
    });
  }
  // What is no longer here comes last.
  return [...rows.filter((r) => !r.removed), ...rows.filter((r) => r.removed)];
}

/** What changes the "last activity" of a row: states, bases, pending writes. */
export function rowSignature(row: GameRow): string {
  return JSON.stringify(row.bindings.map((b) => [b.adapter, b.profile_id, b.state, b.cause ?? '', b.base_version_id, b.pending_write]));
}

/** Last activity of each row, on the monotonic clock of the page (INV-16). */
export interface Activity {
  signatures: ReadonlyMap<string, string>;
  changedAt: ReadonlyMap<string, number>;
  /** False until the first status was seen: nothing has changed yet. */
  primed: boolean;
}

export const emptyActivity: Activity = { signatures: new Map(), changedAt: new Map(), primed: false };

/** Records the rows whose signature changed since the previous status, at now (performance.now()). */
export function updateActivity(prev: Activity, rows: readonly GameRow[], now: number): Activity {
  const signatures = new Map<string, string>();
  const changedAt = new Map<string, number>();
  for (const row of rows) {
    const sig = rowSignature(row);
    signatures.set(row.id, sig);
    const before = prev.changedAt.get(row.id);
    if (prev.primed && prev.signatures.get(row.id) !== sig) changedAt.set(row.id, now);
    else if (before !== undefined) changedAt.set(row.id, before);
  }
  return { signatures, changedAt, primed: true };
}

/** The relative last activity, measured on the monotonic clock only. */
export function formatActivity(changedAt: number | undefined, now: number, t: Translate): string {
  if (changedAt === undefined) return t('desktop.activity.none');
  const minutes = Math.floor(Math.max(0, now - changedAt) / 60_000);
  if (minutes < 1) return t('desktop.activity.now');
  if (minutes < 60) return t('desktop.activity.minutes', { minutes });
  return t('desktop.activity.hours', { hours: Math.floor(minutes / 60) });
}

export type PillTone = 'ok' | 'sync' | 'attention' | 'error' | 'neutral';
export type PillIcon = 'check' | 'arrow-up' | 'arrow-down' | 'pages' | 'cloud-off' | 'clock' | 'triangle' | 'spinner' | 'minus';

/** The pill of a game that never ran on this device: nothing is late, nothing to do until the player plays. */
const notLaunchedPill = { labelKey: 'desktop.games.not_launched', icon: 'clock', tone: 'neutral' } as const;

/** The pill of a save deleted from this device. */
const removedPill = { labelKey: 'desktop.games.removed', icon: 'minus', tone: 'neutral' } as const;

/** The status pill of each state (EXPERIENCE, state vocabulary; DESIGN.md). */
export const pills: Readonly<Record<StateCode | 'syncing', { labelKey: string; icon: PillIcon; tone: PillTone }>> = {
  up_to_date: { labelKey: 'state.ok', icon: 'check', tone: 'ok' },
  local_changes: { labelKey: 'state.to_upload', icon: 'arrow-up', tone: 'sync' },
  behind: { labelKey: 'state.to_download', icon: 'arrow-down', tone: 'sync' },
  conflict: { labelKey: 'state.conflict', icon: 'pages', tone: 'attention' },
  unverified: { labelKey: 'state.unverified', icon: 'cloud-off', tone: 'neutral' },
  upload_pending: { labelKey: 'state.pending_offline', icon: 'clock', tone: 'neutral' },
  failed: { labelKey: 'state.failed', icon: 'triangle', tone: 'error' },
  syncing: { labelKey: 'state.syncing', icon: 'spinner', tone: 'sync' },
};

export function pillOf(row: GameRow): { labelKey: string; icon: PillIcon; tone: PillTone } {
  if (row.removed) return removedPill;
  return row.notLaunched ? notLaunchedPill : pills[row.state];
}
