// The history of a Save (E04-REQ-49, E04-REQ-50, E04-REQ-52, E04-REQ-53,
// INV-8, INV-16): the order of the API whatever the dates of the Devices,
// the Versions not taken first, a tolerant memory, and the restoration toast.
import { describe, expect, it } from 'vitest';
import type { RestoreResult } from '../api/client';
import { historyEntry, saveKey, titleA, titleB, versionA, versionB, versionC } from '../test/fixtures';
import { saveKeyId } from './conflicts';
import { historyItems, loadNotTaken, notTakenFor, notTakenStorageKey, rememberNotTaken, restoreBlocked, restoreToast } from './history';

const names = new Map([['eden', 'Eden']]);

describe('historyItems', () => {
  it('keeps the order of the API even when the dates of the Devices say otherwise', () => {
    const versions = [
      historyEntry({ version_id: versionA, head: true, received_at: '2026-12-03T10:00:00Z', device_saved_at: '2026-12-01T10:00:00Z' }),
      historyEntry({ version_id: versionB, received_at: '2026-12-02T10:00:00Z', device_saved_at: '2026-12-02T10:00:00Z' }),
      historyEntry({ version_id: versionC, received_at: '2026-12-01T10:00:00Z', device_saved_at: '2026-12-03T10:00:00Z' }),
    ];
    expect(historyItems(versions, []).map((i) => i.entry.version_id)).toEqual([versionA, versionB, versionC]);
    expect(historyItems(null, [])).toEqual([]);
  });

  it('puts the Versions not taken first, in the order of the API, never the Head', () => {
    const versions = [
      historyEntry({ version_id: versionA, head: true }),
      historyEntry({ version_id: versionB }),
      historyEntry({ version_id: versionC }),
    ];
    const items = historyItems(versions, [versionC, versionA]);
    expect(items.map((i) => [i.entry.version_id, i.notTaken])).toEqual([
      [versionC, true],
      [versionA, false],
      [versionB, false],
    ]);
  });

  it('blocks every restoration while a Version is in an open Conflict', () => {
    expect(restoreBlocked([historyEntry(), historyEntry({ version_id: versionB, in_open_conflict: true })])).toBe(true);
    expect(restoreBlocked([historyEntry()])).toBe(false);
    expect(restoreBlocked(null)).toBe(false);
  });
});

describe('memory of the Versions not taken', () => {
  it('replaces the Versions of a Save at each choice and keeps those of the others', () => {
    rememberNotTaken(saveKey(titleA), [versionA]);
    rememberNotTaken(saveKey(titleB), [versionB]);
    rememberNotTaken(saveKey(titleA), [versionC]);
    expect(notTakenFor(saveKey(titleA))).toEqual([versionC]);
    expect(notTakenFor(saveKey(titleB))).toEqual([versionB]);
    expect(JSON.parse(localStorage.getItem(notTakenStorageKey) ?? '{}')).toEqual({
      [saveKeyId(saveKey(titleA))]: [versionC],
      [saveKeyId(saveKey(titleB))]: [versionB],
    });
  });

  it('reads an invalid memory as empty', () => {
    localStorage.setItem(notTakenStorageKey, '{not json');
    expect(loadNotTaken()).toEqual({});
    localStorage.setItem(notTakenStorageKey, '["a"]');
    expect(loadNotTaken()).toEqual({});
    localStorage.setItem(notTakenStorageKey, JSON.stringify({ k: [versionA, 3], j: 'x' }));
    expect(loadNotTaken()).toEqual({ k: [versionA] });
    expect(notTakenFor(saveKey(titleA))).toEqual([]);
  });
});

describe('restoreToast', () => {
  const result = (extra: Partial<RestoreResult> = {}): RestoreResult => ({
    key: saveKey(titleA),
    version_id: versionB,
    head: versionB,
    sync: { items: [] },
    ...extra,
  });

  it('says the Version is restored', () => {
    expect(restoreToast(result(), names, '1 déc.')).toEqual({ messageKey: 'desktop.restore.done', args: { date: '1 déc.' } });
  });

  it('says the Version waits for the emulator to close (E04-REQ-53)', () => {
    const running = result({
      sync: {
        items: [
          {
            key: saveKey(titleA),
            adapter: 'eden',
            profile_id: 'p',
            state: 'behind',
            cause: 'emulator_running',
            action: 'fetch',
            written: false,
            excluded_files: 0,
          },
        ],
      },
    });
    expect(restoreToast(running, names, 'x')).toEqual({ messageKey: 'desktop.restore.on_close', args: { emulator: 'Eden' } });
  });

  it('says the Version was kept in a Conflict when the Head is another one', () => {
    expect(restoreToast(result({ head: versionC }), names, 'x')).toEqual({ messageKey: 'desktop.restore.kept_in_conflict' });
    expect(restoreToast(result({ head: '' }), names, 'x')).toEqual({ messageKey: 'desktop.restore.kept_in_conflict' });
  });
});
