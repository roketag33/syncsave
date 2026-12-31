// The view of the Decky panel (ECR-30) from GET /v1/status and the number of
// open Conflicts: the global state, one line per Save with its state and,
// when it failed, its cause (INV-9), the 5 recent games and the "To decide
// (n)" entry. Nothing is ordered by a date of the Device (INV-16).
import type { SaveKey, StatusResult, StatusSave } from '../backend';
import type { Translate } from '../i18n';
import { causeKey, globalState, isRemoved, removedLook, saveState, stateLooks, type GlobalState, type StateCode, type Tone } from './states';

/** How many recent games the panel lists (E05-REQ-34). */
export const recentCount = 5;

export interface GameLine {
  id: string;
  /** The emulator name the catalogue gives, else the title id. */
  name: string;
  /** The title id, shown beside a name taken from the catalogue. */
  detail?: string;
  state: StateCode;
  icon: string;
  stateLabel: string;
  tone: Tone;
  /** The text of the cause of a failed Save (E05-REQ-38). */
  cause?: string;
  /** Its save was deleted from this Deck: the line comes last. */
  removed: boolean;
  /** What the history needs; absent for Bindings of an Adapter left out of the catalogue. */
  key?: SaveKey;
  adapter?: string;
}

export interface PanelView {
  global: GlobalState;
  recent: GameLine[];
  all: GameLine[];
  /** "To decide (n)", absent without an open Conflict (E05-REQ-37). */
  toDecide?: string;
  enrolled: boolean;
}

function keyId(key: SaveKey): string {
  return `${key.system}/${key.title_id.toUpperCase()}/${key.format_family}/${key.slot}`;
}

function lineOf(save: StatusSave, index: number, t: Translate): GameLine {
  const bindings = Array.isArray(save.bindings) ? save.bindings : [];
  // An emulator the save was deleted from says nothing of the game, unless it is the only one.
  const held = bindings.filter((b) => !isRemoved(b));
  const removed = bindings.length > 0 && held.length === 0 && !save.conflict;
  const state = save.key ? saveState(removed ? bindings : held, Boolean(save.conflict)) : 'failed';
  const look = removed ? removedLook : stateLooks[state];
  const first = bindings[0];
  const displayName = bindings.find((b) => typeof b.display_name === 'string' && b.display_name.trim() !== '')?.display_name;
  let name: string;
  let detail: string | undefined;
  if (save.key) {
    name = displayName ?? save.key.title_id;
    detail = displayName !== undefined ? save.key.title_id : undefined;
  } else {
    name = first?.adapter ?? t('decky.game_fallback');
  }
  let cause: string | undefined;
  if (state === 'failed') {
    const failed = bindings.find((b) => b.state === 'failed');
    cause = t(causeKey(save.key ? failed?.cause : (failed?.cause ?? 'unknown_adapter')));
  } else if (removed) {
    cause = t(causeKey('save_removed'));
  } else if (state === 'behind' && held.every((b) => b.cause === 'game_not_launched')) {
    cause = t(causeKey('game_not_launched'));
  }
  return {
    id: save.key ? keyId(save.key) : `keyless/${index}`,
    name,
    detail,
    state,
    icon: look.icon,
    stateLabel: t(look.labelKey),
    tone: look.tone,
    cause,
    removed,
    key: save.key,
    adapter: save.key ? first?.adapter : undefined,
  };
}

function removedLast(lines: readonly GameLine[]): GameLine[] {
  return [...lines.filter((l) => !l.removed), ...lines.filter((l) => l.removed)];
}

/**
 * The recent games: the Saves of the Adapters of the last sessions, the most
 * recent session first, then the other Saves in the order of the status
 * [HYPOTHÈSE : StatusResult has no date of play; the order of the sessions
 * the Daemon recorded stands for it, never a date of the Device].
 */
export function recentLines(status: StatusResult, all: readonly GameLine[]): GameLine[] {
  const sessions = Array.isArray(status.sessions) ? status.sessions : [];
  const out: GameLine[] = [];
  const saves = status.saves ?? [];
  for (let i = sessions.length - 1; i >= 0 && out.length < recentCount; i--) {
    const adapter = sessions[i]?.adapter;
    if (!adapter) continue;
    saves.forEach((save, j) => {
      const line = all[j];
      if (!line || line.removed || out.length >= recentCount || out.includes(line)) return;
      if ((save.bindings ?? []).some((b) => b.adapter === adapter)) out.push(line);
    });
  }
  for (const line of removedLast(all)) {
    if (out.length >= recentCount) break;
    if (!out.includes(line)) out.push(line);
  }
  return out;
}

export function buildPanel(status: StatusResult, openConflicts: number, syncing: boolean, t: Translate): PanelView {
  const all = (status.saves ?? []).map((save, i) => lineOf(save, i, t));
  return {
    global: globalState(status, openConflicts, syncing, t),
    recent: recentLines(status, all),
    all: removedLast(all),
    toDecide: openConflicts > 0 ? t('decky.panel.to_decide', { n: openConflicts }) : undefined,
    enrolled: status.enrolled === true,
  };
}
