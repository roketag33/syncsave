// E04-REQ-09, E04-REQ-10, E04-REQ-17, INV-16: one row per game, its
// emulators by name, one of the seven states, sorted by name and never by a
// date; the last activity on the monotonic clock only.
import { describe, expect, it } from 'vitest';
import type { StatusBinding } from '../api/client';
import { catalog, createTranslator } from '../i18n';
import {
  allStates,
  binding,
  game,
  keylessSave,
  profileB,
  save,
  statusOf,
  titleA,
  titleB,
  titleC,
  versionA,
  versionB,
} from '../test/fixtures';
import {
  type GameRow,
  pillOf,
  buildRows,
  emptyActivity,
  formatActivity,
  gameNames,
  gameRowId,
  gamesSignature,
  pills,
  rowState,
  statePriority,
  unknownRowId,
  updateActivity,
} from './games';

const t = createTranslator('fr');
const name = (titleId: string) => t('desktop.games.unnamed', { title_id: titleId });

describe('buildRows', () => {
  it('puts Eden and Lichii on one row for one game, by display name', () => {
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'up_to_date'), binding('lichii', 'up_to_date')])]), t, 'fr');
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ name: name(titleA), emulators: ['Eden', 'Lichii'], state: 'up_to_date', keyless: false });
  });

  it('keeps two format families of one game on one row', () => {
    const other = save(titleA.toLowerCase(), [binding('lichii', 'local_changes')]);
    if (other.key) other.key.format_family = 'other-family';
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'up_to_date')]), other]), t, 'fr');
    expect(rows).toHaveLength(1);
    expect(rows[0]?.emulators).toEqual(['Eden', 'Lichii']);
    expect(rows[0]?.state).toBe('local_changes');
  });

  it('names an emulator by its id when the catalogue gives no name, without duplicates', () => {
    const rows = buildRows(
      statusOf([
        save(titleA, [
          binding('eden', 'up_to_date'),
          binding('eden', 'up_to_date', { profile_id: profileB }),
          binding('newemu', 'up_to_date', { display_name: undefined }),
          binding('blank', 'up_to_date', { display_name: '  ' }),
        ]),
      ]),
      t,
      'fr',
    );
    expect(rows[0]?.emulators).toEqual(['Eden', 'newemu', 'blank']);
  });

  it('gives the row the state of highest priority among its Bindings', () => {
    for (let i = 0; i < statePriority.length; i++) {
      const held = statePriority.slice(i);
      const state = statePriority[i];
      const bindings = [...held].reverse().map((s, j) => binding(`emu${j}`, s));
      expect(rowState(bindings, false)).toBe(state);
    }
  });

  it('shows each of the seven states', () => {
    const saves = allStates.map((s, i) => save(`01000000000${i}0000`, [binding('eden', s)]));
    const rows = buildRows(statusOf(saves), t, 'fr');
    expect(rows.map((r) => r.state).sort()).toEqual([...allStates].sort());
  });

  it('makes an open Conflict a conflict, except for a failure', () => {
    const conflict = { versions: [{ version_id: versionA, adapter: 'eden' }] };
    expect(rowState([binding('eden', 'local_changes')], true)).toBe('conflict');
    expect(rowState([binding('eden', 'failed')], true)).toBe('failed');
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'up_to_date')], { conflict })]), t, 'fr');
    expect(rows[0]?.state).toBe('conflict');
  });

  it('lists the Bindings without a key on a row of their own, failed, last', () => {
    const rows = buildRows(
      statusOf([
        keylessSave([binding('gone', 'failed', { cause: 'unknown_adapter', display_name: undefined })]),
        save(titleA, [binding('eden', 'up_to_date')]),
      ]),
      t,
      'fr',
    );
    expect(rows.map((r) => r.id)).toEqual([`switch/${titleA}`, unknownRowId]);
    expect(rows[1]).toMatchObject({
      name: t('desktop.games.unknown_emulator'),
      emulators: ['gone'],
      state: 'failed',
      keyless: true,
    });
  });

  it('names the emulator whose open process delays a received version', () => {
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'behind', { cause: 'emulator_running' })])]), t, 'fr');
    expect(rows[0]?.emulatorRunning).toBe('Eden');
    const quiet = buildRows(statusOf([save(titleA, [binding('eden', 'behind')])]), t, 'fr');
    expect(quiet[0]?.emulatorRunning).toBeUndefined();
  });

  it('puts a save deleted from this device last, with a neutral pill', () => {
    const removed = binding('eden', 'behind', { cause: 'save_removed' });
    const rows = buildRows(
      statusOf([
        save(titleA, [removed]),
        save(titleB, [binding('eden', 'up_to_date'), binding('lichii', 'behind', { cause: 'save_removed' })]),
        keylessSave([binding('gone', 'failed', { cause: 'unknown_adapter' })]),
      ]),
      t,
      'fr',
    );
    expect(rows.map((r) => [r.id, r.removed])).toEqual([
      [`switch/${titleB}`, false],
      [unknownRowId, false],
      [`switch/${titleA}`, true],
    ]);
    expect(pillOf(rows[2] as GameRow)).toEqual({ labelKey: 'desktop.games.removed', icon: 'minus', tone: 'neutral' });
    // Another emulator still has it: the row is the one of that emulator.
    expect(rows[0]).toMatchObject({ state: 'up_to_date', emulators: ['Eden'] });
    // A choice to make stays one.
    const conflict = { versions: [{ version_id: versionA, adapter: 'eden' }] };
    expect(buildRows(statusOf([save(titleA, [removed], { conflict })]), t, 'fr')[0]).toMatchObject({ state: 'conflict', removed: false });
  });

  it('sorts by displayed name, then title id, whatever the dates say (INV-16)', () => {
    // Fields with dates of the devices, reversed between the two games.
    const dated = (b: StatusBinding, at: string) => ({ ...b, modified_at: at, last_sync_at: at, device_time: at }) as StatusBinding;
    const older = save(titleA, [dated(binding('eden', 'up_to_date'), '2020-01-01T00:00:00Z')]);
    const newer = save(titleB, [dated(binding('eden', 'up_to_date'), '2030-01-01T00:00:00Z')]);
    const third = save(titleC, [dated(binding('lichii', 'local_changes'), '2025-01-01T00:00:00Z')]);
    const want = [titleA, titleB, titleC];
    for (const saves of [
      [older, newer, third],
      [third, newer, older],
      [newer, third, older],
    ]) {
      const sessions = [
        { adapter: 'eden', fetch: 'ok' as const, upload: 'sent' as const, duration_ms: 5, unattended: true },
        { adapter: 'lichii', fetch: 'ok' as const, upload: 'sent' as const, duration_ms: 1, unattended: true },
      ];
      expect(buildRows(statusOf(saves, { sessions }), t, 'fr').map((r) => r.titleId)).toEqual(want);
    }
  });

  it('breaks a tie of names by title id', () => {
    const same = () => 'Same name';
    const rows = buildRows(statusOf([save(titleC, [binding('eden', 'up_to_date')]), save(titleA, [binding('eden', 'up_to_date')])]), same, 'en');
    expect(rows.map((r) => r.titleId)).toEqual([titleA, titleC]);
  });

  it('builds no row without a save', () => {
    expect(buildRows(statusOf([]), t, 'fr')).toEqual([]);
  });
});

describe('names of the games (ECR-16)', () => {
  it('shows the name the Daemon knows, else the generic label, and sorts by the name shown', () => {
    const status = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'up_to_date')]), save(titleC, [binding('eden', 'up_to_date')])]);
    const names = gameNames([game(titleA, 'Zelda-like Quest'), game(titleB, 'Another Adventure'), game(titleC)]);
    const rows = buildRows(status, t, 'fr', names);
    expect(rows.map((r) => r.name)).toEqual(['Another Adventure', name(titleC), 'Zelda-like Quest'].sort((a, b) => new Intl.Collator('fr').compare(a, b)));
    expect(rows.find((r) => r.titleId === titleA)?.name).toBe('Zelda-like Quest');
    expect(rows.find((r) => r.titleId === titleC)?.name).toBe(name(titleC));
    // Without names, the generic label as before.
    expect(buildRows(status, t, 'fr').map((r) => r.name)).toEqual([titleA, titleB, titleC].map(name));
  });

  it('reads a name by the key of the save, or by system and ref, in any letter case, first name first', () => {
    const lower = titleA.toLowerCase().replace('0100', '01ab');
    const names = gameNames([
      game(lower, 'By key'),
      game(titleB, 'Player name', { key: undefined, ref: titleB, name_source: 'player' }),
      game(titleB, 'Second name'),
      game(titleC, '   '),
    ]);
    expect(names.get(gameRowId('switch', lower.toUpperCase()))).toBe('By key');
    expect(names.get(gameRowId('switch', titleB))).toBe('Player name');
    expect(names.has(gameRowId('switch', titleC))).toBe(false);
  });

  it('asks again only when the set of games changes', () => {
    const one = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    const sameGames = statusOf([save(titleA, [binding('eden', 'local_changes'), binding('lichii', 'behind')])]);
    const two = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'up_to_date')])]);
    expect(gamesSignature(one)).toBe(gamesSignature(sameGames));
    expect(gamesSignature(two)).not.toBe(gamesSignature(one));
    expect(gamesSignature(statusOf([keylessSave([binding('gone', 'failed')])]))).toBe('');
  });
});

describe('activity', () => {
  const rowsWith = (state: 'up_to_date' | 'local_changes', base: string | null = null) =>
    buildRows(statusOf([save(titleA, [binding('eden', state, { base_version_id: base })]), save(titleB, [binding('lichii', 'up_to_date')])]), t, 'fr');

  it('records nothing before the first status, then the rows that change', () => {
    const first = updateActivity(emptyActivity, rowsWith('up_to_date'), 1_000);
    expect(first.primed).toBe(true);
    expect(first.changedAt.size).toBe(0);

    const second = updateActivity(first, rowsWith('local_changes'), 5_000);
    expect(second.changedAt.get(`switch/${titleA}`)).toBe(5_000);
    expect(second.changedAt.has(`switch/${titleB}`)).toBe(false);

    const third = updateActivity(second, rowsWith('local_changes'), 9_000);
    expect(third.changedAt.get(`switch/${titleA}`)).toBe(5_000);

    const fourth = updateActivity(third, rowsWith('local_changes', versionB), 12_000);
    expect(fourth.changedAt.get(`switch/${titleA}`)).toBe(12_000);
  });

  it('forgets a row that left the status', () => {
    const a = updateActivity(updateActivity(emptyActivity, rowsWith('up_to_date'), 0), rowsWith('local_changes'), 10);
    const gone = updateActivity(a, buildRows(statusOf([save(titleB, [binding('lichii', 'up_to_date')])]), t, 'fr'), 20);
    expect(gone.changedAt.has(`switch/${titleA}`)).toBe(false);
  });

  it('says the activity relative to the monotonic clock', () => {
    expect(formatActivity(undefined, 50_000, t)).toBe(t('desktop.activity.none'));
    expect(formatActivity(10_000, 40_000, t)).toBe(t('desktop.activity.now'));
    expect(formatActivity(0, 5 * 60_000 + 1, t)).toBe(t('desktop.activity.minutes', { minutes: 5 }));
    expect(formatActivity(0, 125 * 60_000, t)).toBe(t('desktop.activity.hours', { hours: 2 }));
    expect(formatActivity(10_000, 0, t)).toBe(t('desktop.activity.now'));
  });
});

describe('pills', () => {
  it('give each state an icon and a word of the catalogue; only syncing moves', () => {
    const icons = new Set<string>();
    for (const state of [...allStates, 'syncing' as const]) {
      const pill = pills[state];
      expect(catalog.fr[pill.labelKey]).toBeTruthy();
      icons.add(pill.icon);
    }
    expect(icons.size).toBe(allStates.length + 1);
    expect(Object.entries(pills).filter(([, p]) => p.icon === 'spinner').map(([s]) => s)).toEqual(['syncing']);
    expect(pills.conflict.tone).toBe('attention');
    expect(pills.failed.tone).toBe('error');
  });
});
