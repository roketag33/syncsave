// The seven states of a Binding (localapi-v1.yaml State, EXPERIENCE.md
// "Vocabulaire des états"), each with its translated label and a text icon:
// never a colour alone (INV-9). The priority of the states is the one of the
// desktop window; the global state of the panel reads them all.
import type { StatusBinding, StatusResult } from '../backend';
import type { Translate } from '../i18n';

export const stateCodes = ['up_to_date', 'local_changes', 'behind', 'conflict', 'unverified', 'upload_pending', 'failed'] as const;
export type StateCode = (typeof stateCodes)[number];

export type Tone = 'ok' | 'sync' | 'attention' | 'error' | 'neutral';

export interface StateLook {
  labelKey: string;
  /** A text glyph: the panel ships no icon font. */
  icon: string;
  tone: Tone;
}

export const stateLooks: Readonly<Record<StateCode, StateLook>> = {
  up_to_date: { labelKey: 'state.ok', icon: '✓', tone: 'ok' },
  local_changes: { labelKey: 'state.to_upload', icon: '↑', tone: 'sync' },
  behind: { labelKey: 'state.to_download', icon: '↓', tone: 'sync' },
  conflict: { labelKey: 'state.conflict', icon: '⧉', tone: 'attention' },
  unverified: { labelKey: 'state.unverified', icon: '⊘', tone: 'neutral' },
  upload_pending: { labelKey: 'state.pending_offline', icon: '◷', tone: 'neutral' },
  failed: { labelKey: 'state.failed', icon: '⚠', tone: 'error' },
};

export function isStateCode(value: unknown): value is StateCode {
  return typeof value === 'string' && (stateCodes as readonly string[]).includes(value);
}

/** Row states by priority (apps/desktop model/games.ts): the first one a Binding holds wins. */
export const statePriority: readonly StateCode[] = [
  'failed',
  'conflict',
  'local_changes',
  'behind',
  'upload_pending',
  'unverified',
  'up_to_date',
];

/** A save the player deleted from this device: nothing failed, nothing waits. */
export function isRemoved(b: StatusBinding): boolean {
  return b.state === 'behind' && b.cause === 'save_removed';
}

/** The look of a Save deleted from every emulator of this Deck. */
export const removedLook: StateLook = { labelKey: 'decky.removed', icon: '−', tone: 'neutral' };

/** The state of a Save: the first of its Bindings by priority; an open Conflict is a conflict. */
export function saveState(bindings: readonly StatusBinding[], conflict: boolean): StateCode {
  let best = statePriority.length - 1;
  for (const b of bindings) {
    const i = statePriority.indexOf(b.state as StateCode);
    if (i >= 0 && i < best) best = i;
  }
  const state = statePriority[best] ?? 'up_to_date';
  if (conflict && statePriority.indexOf(state) > statePriority.indexOf('conflict')) return 'conflict';
  return state;
}

/** The causes of a failed Save that have their own text (decky.cause.<cause>). */
export const knownCauses = [
  'save_absent',
  'format_family_incompatible',
  'shrink_unconfirmed',
  'unstable',
  'emulator_running',
  'fetch_unavailable',
  'fetch_invalid',
  'fetch_failed',
  'storage_error',
  'non_portable_path',
  'unknown_adapter',
  'invalid_path',
  'read_error',
  'write_error',
  'invalid_device_token',
  'sync_disabled',
  'storage_unavailable',
  'storage_auth_failed',
  'storage_refused',
  'storage_kind_unsupported',
  'game_not_launched',
  'save_removed',
] as const;

/** The short text of every licence code (licence_*): the upload waits, the save stays (story 5.3). */
export const licenceCauseKey = 'decky.licence.cause_paused';

export function causeKey(cause: string | undefined): string {
  if (typeof cause === 'string' && cause.startsWith('licence_')) return licenceCauseKey;
  return cause !== undefined && (knownCauses as readonly string[]).includes(cause) ? `decky.cause.${cause}` : 'decky.cause.other';
}

export type GlobalCode = 'failed' | 'conflict' | 'syncing' | 'waiting' | 'offline' | 'ok';

export interface GlobalState {
  code: GlobalCode;
  icon: string;
  label: string;
  tone: Tone;
}

const globalLooks: Readonly<Record<GlobalCode, { key: string; icon: string; tone: Tone }>> = {
  failed: { key: 'decky.global.failed', icon: '⚠', tone: 'error' },
  conflict: { key: 'decky.global.conflict', icon: '⧉', tone: 'attention' },
  syncing: { key: 'decky.global.syncing', icon: '↻', tone: 'sync' },
  waiting: { key: 'decky.global.waiting', icon: '↑', tone: 'sync' },
  offline: { key: 'decky.global.offline', icon: '⊘', tone: 'neutral' },
  ok: { key: 'decky.global.ok', icon: '✓', tone: 'ok' },
};

/**
 * The global state of the panel (E05-REQ-33): failed > conflict > syncing or
 * waiting to sync > offline > up to date, with an icon and a word.
 * openConflicts counts the Conflicts GET /v1/conflicts gave; syncing is a
 * synchronisation the panel started and is waiting for.
 */
export function globalState(status: StatusResult, openConflicts: number, syncing: boolean, t: Translate): GlobalState {
  const states = new Set<StateCode>();
  for (const save of status.saves ?? []) {
    // A game that never ran here is not late: it waits for the player. A save
    // deleted from here waits for nothing.
    for (const b of save.bindings ?? []) if (isStateCode(b.state) && b.cause !== 'game_not_launched' && !isRemoved(b)) states.add(b.state);
    if (save.conflict) states.add('conflict');
  }
  let code: GlobalCode = 'ok';
  if (states.has('failed')) code = 'failed';
  else if (states.has('conflict') || openConflicts > 0) code = 'conflict';
  else if (syncing) code = 'syncing';
  else if (states.has('local_changes') || states.has('behind')) code = 'waiting';
  else if (status.offline === true || states.has('unverified') || states.has('upload_pending')) code = 'offline';
  const look = globalLooks[code];
  return { code, icon: look.icon, label: t(look.key), tone: look.tone };
}
