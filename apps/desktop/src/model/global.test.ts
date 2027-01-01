// E04-REQ-07, E04-REQ-16: the global state by priority, and the offline
// state seen from the status of the Daemon.
import { describe, expect, it } from 'vitest';
import type { StatusResult } from '../api/client';
import { createTranslator } from '../i18n';
import { binding, save, statusOf, titleA, titleB } from '../test/fixtures';
import { buildRows } from './games';
import { conflictCount, globalState, isOffline, type GlobalInput } from './global';

const t = createTranslator('en');

function input(status: StatusResult | null, extra: Partial<GlobalInput> = {}): GlobalInput {
  return {
    unreachable: false,
    status,
    rows: status ? buildRows(status, t, 'en') : [],
    syncInFlight: false,
    problems: 0,
    ...extra,
  };
}

const upToDate = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);

describe('isOffline', () => {
  it('is false without a status, and when the offline field is absent or false', () => {
    expect(isOffline(null)).toBe(false);
    expect('offline' in upToDate).toBe(false);
    expect(isOffline(upToDate)).toBe(false);
    expect(isOffline({ ...upToDate, offline: false })).toBe(false);
  });

  it('is true when the last synchronisation could not reach the Service', () => {
    expect(isOffline({ ...upToDate, offline: true })).toBe(true);
  });

  it('is true for a version waiting to be sent, or a state not verified offline', () => {
    expect(isOffline(statusOf([save(titleA, [binding('eden', 'upload_pending')])]))).toBe(true);
    expect(isOffline(statusOf([save(titleA, [binding('eden', 'unverified', { cause: 'offline' })])]))).toBe(true);
    expect(isOffline(statusOf([save(titleA, [binding('eden', 'unverified')])]))).toBe(true);
    expect(isOffline(statusOf([save(titleA, [binding('eden', 'unverified', { cause: 'head_unknown' })])]))).toBe(false);
  });
});

describe('globalState', () => {
  it('says the synchronisation is stopped when the Daemon does not answer, above all', () => {
    const g = globalState(input(upToDate, { unreachable: true, problems: 3, syncInFlight: true }));
    expect(g).toMatchObject({ icon: 'error', textKey: 'desktop.status.stopped', animated: false });
  });

  it('counts the problems when no synchronisation is in flight', () => {
    const g = globalState(input(upToDate, { problems: 2 }));
    expect(g).toMatchObject({ icon: 'error', textKey: 'desktop.problems_count', textArgs: { n: 2 }, animated: false });
  });

  // E04-REQ-11: a retry from Problems shows "Syncing…" until it answers.
  it('says a synchronisation runs, above the problems', () => {
    const g = globalState(input(upToDate, { problems: 2, syncInFlight: true }));
    expect(g).toMatchObject({ icon: 'syncing', textKey: 'state.syncing', animated: true });
  });

  it('moves only while a synchronisation asked by the player runs', () => {
    const conflicted = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    expect(globalState(input(conflicted, { syncInFlight: true }))).toMatchObject({
      icon: 'syncing',
      textKey: 'state.syncing',
      animated: true,
    });
    const others = [
      globalState(input(conflicted)),
      globalState(input(upToDate)),
      globalState(input(statusOf([save(titleA, [binding('eden', 'local_changes')])]))),
    ];
    expect(others.every((g) => !g.animated)).toBe(true);
  });

  it('asks for a choice when a save is in conflict, above offline', () => {
    const s = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'conflict')])], { offline: true });
    expect(globalState(input(s))).toMatchObject({ icon: 'attention', textKey: 'desktop.conflicts', textArgs: { n: 2 }, offline: true });
  });

  it('says offline, above pending saves', () => {
    const s = statusOf([save(titleA, [binding('eden', 'local_changes')])], { offline: true });
    expect(globalState(input(s))).toMatchObject({ icon: 'offline', textKey: 'desktop.status.offline', offline: true });
    const pending = statusOf([save(titleA, [binding('eden', 'upload_pending')])]);
    expect(globalState(input(pending)).icon).toBe('offline');
  });

  it('counts the saves to synchronise, without moving', () => {
    const s = statusOf([save(titleA, [binding('eden', 'local_changes')]), save(titleB, [binding('eden', 'behind')])]);
    expect(globalState(input(s))).toMatchObject({
      icon: 'syncing',
      textKey: 'desktop.status.pending',
      textArgs: { n: 2 },
      animated: false,
    });
  });

  it('is up to date when the only save left was deleted from this device', () => {
    const s = statusOf([save(titleA, [binding('eden', 'behind', { cause: 'save_removed' })])]);
    expect(globalState(input(s))).toMatchObject({ icon: 'ok', textKey: 'desktop.status.ok' });
  });

  it('is up to date, or empty without a save', () => {
    expect(globalState(input(upToDate))).toMatchObject({ icon: 'ok', textKey: 'desktop.status.ok', offline: false });
    expect(globalState(input(statusOf([])))).toMatchObject({ icon: 'ok', textKey: 'desktop.status.empty' });
    // Before the first status: loading, never "up to date".
    expect(globalState(input(null))).toMatchObject({ icon: 'syncing', textKey: 'desktop.games.loading', loading: true, animated: false });
    expect(globalState(input(null, { problems: 1 }))).toMatchObject({ icon: 'error', textKey: 'desktop.problems_count' });
    expect(globalState(input(upToDate)).loading).toBeUndefined();
  });

  it('keeps the offline flag under a state of higher priority', () => {
    const s = { ...upToDate, offline: true };
    expect(globalState(input(s, { problems: 1 })).offline).toBe(true);
    expect(globalState(input(s, { syncInFlight: true })).offline).toBe(true);
  });

  it('uses each of the five icons', () => {
    const icons = new Set([
      globalState(input(upToDate)).icon,
      globalState(input(upToDate, { syncInFlight: true })).icon,
      globalState(input(statusOf([save(titleA, [binding('eden', 'conflict')])]))).icon,
      globalState(input(upToDate, { problems: 1 })).icon,
      globalState(input({ ...upToDate, offline: true })).icon,
    ]);
    expect([...icons].sort()).toEqual(['attention', 'error', 'offline', 'ok', 'syncing']);
  });
});

describe('conflictCount', () => {
  it('shows the count of the banner when the open Conflicts are known, even for a game absent from this device', () => {
    const s = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    expect(globalState({ ...input(s), conflicts: 1 })).toMatchObject({ icon: 'attention', textKey: 'desktop.conflicts', textArgs: { n: 1 } });
  });

  it('counts the rows in conflict', () => {
    const s = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'up_to_date')])]);
    expect(conflictCount(buildRows(s, t, 'en'))).toBe(1);
  });
});
