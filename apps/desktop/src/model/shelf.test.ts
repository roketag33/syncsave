// The order of the shelf, its consoles, its search and its drawn labels.
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import type { LibraryResult } from '../api/client';
import { createTranslator } from '../i18n';
import { boxOf, consolesOf, fitsBig, inOrder, labelOf, letterOf, lastOne, matches, playOf, shapeNames, shapes, shelfGames } from './shelf';
import type { GameRow } from './games';

const t = createTranslator('fr');

function row(system: string, titleId: string, name: string, extra: Partial<GameRow> = {}): GameRow {
  return { id: `${system}/${titleId}`, system, titleId, name, emulators: [], state: 'up_to_date', notLaunched: false, removed: false, keyless: false, bindings: [], saves: [], ...extra };
}

function library(dates: Record<string, string>): LibraryResult {
  return {
    profile: 'main',
    profiles: [{ id: 'main', rank: 0 }],
    games: Object.entries(dates).map(([id, last_saved_at]) => {
      const [system = '', title_id = ''] = id.split('/');
      return { system, title_id, adapter: 'a', format_family: 'f', playthroughs: [{ id: 'main', active: true, here: true, started: true, last_saved_at }] };
    }),
  };
}

const rows = [row('nds', 'A', 'Alpha'), row('switch', 'B', 'Bravo'), row('gba', 'C', 'Charlie'), row('nds', 'D', 'Delta'), row('switch', 'E', 'Écho')];
const order = (lib: LibraryResult | null, list = rows) => {
  const games = shelfGames(list, lib, t);
  return inOrder(games, lastOne(games), 'fr');
};

describe('the order of the shelf', () => {
  it('puts the last game played first, with its console, then the others by console and by name', () => {
    const games = order(library({ 'switch/E': '2026-12-31T10:00:00Z', 'nds/A': '2026-12-01T10:00:00Z' }));
    expect(games.map((g) => g.row.name)).toEqual(['Écho', 'Bravo', 'Charlie', 'Alpha', 'Delta']);
    expect(consolesOf(games).map((c) => c.short)).toEqual(['Switch', 'GBA', 'DS']);
  });

  it('goes by console and by name when nobody knows what was played', () => {
    expect(order(null).map((g) => g.row.name)).toEqual(['Charlie', 'Alpha', 'Delta', 'Bravo', 'Écho']);
  });

  it('never opens on a save deleted from this device, and keeps what has no console last', () => {
    const list = [row('nds', 'A', 'Alpha'), row('', '', 'Inconnu', { keyless: true }), row('gba', 'C', 'Charlie', { removed: true })];
    const games = order(library({ 'gba/C': '2026-12-31T10:00:00Z', 'nds/A': '2026-12-01T10:00:00Z' }), list);
    expect(games.map((g) => g.row.name)).toEqual(['Alpha', 'Charlie', 'Inconnu']);
    expect(consolesOf(games).map((c) => c.name)).toEqual(['Nintendo DS', 'Game Boy Advance']);
  });

  it('names a console as the local API does, and gives a neutral shape to one it does not know', () => {
    const lib = library({ 'zx/A': '2026-12-31T10:00:00Z' });
    (lib.games[0] as { system_name?: string }).system_name = 'Synthetic System';
    expect(shelfGames([row('zx', 'A', 'Alpha'), row('zy', 'B', 'Bravo')], lib, t).map((g) => [g.console, g.short, g.shape])).toEqual([
      ['Synthetic System', 'Synthetic System', 'card'],
      ['Autre console', 'Autre console', 'card'],
    ]);
  });
});

describe('the search', () => {
  it('finds every word, whatever the accents and the capitals', () => {
    expect(matches('La légende oubliée', 'OUBLI leg')).toBe(true);
    expect(matches('La légende oubliée', 'légende perdue')).toBe(false);
  });
});

describe('the drawn labels', () => {
  it('gives the same one to an id on every device, and spreads them', () => {
    // The same numbers are in DESIGN.md, for the Android application.
    expect(labelOf('switch/0100000000010000')).toEqual(labelOf('switch/0100000000010000'));
    const seen = new Set(Array.from({ length: 300 }, (_, i) => JSON.stringify(labelOf(`nds/${i}`))));
    expect(seen.size).toBe(32);
  });

  it('takes the pixel letters only for a name that fits', () => {
    expect(fitsBig('La montagne de lune', shapes.nds)).toBe(true);
    expect(fitsBig('Contrebandiers', shapes.switch)).toBe(false);
    expect(fitsBig('Les extraordinaires aventures du capitaine', shapes.nds)).toBe(false);
  });

  it('writes smaller rather than cut a long word, never too small to read', () => {
    expect(letterOf('La tour', shapes.switch)).toBe(5.4);
    expect(letterOf("The Watchman's Tower", shapes.switch)).toBeLessThan(5);
    expect(letterOf('Anticonstitutionnellement', shapes.switch)).toBe(4.2);
  });

  it('has the sizes of the drawing: a window in each shape, and a cell each in carts.png', () => {
    const png = readFileSync(resolve(import.meta.dirname, '../../../../web/landing/static/img/carts.png'));
    expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([56 * shapeNames.length, 50]);
    for (const name of shapeNames) {
      const { w, h, label } = shapes[name];
      expect(w <= 56 && h <= 50 && label[0] + label[2] < w && label[1] + label[3] < h, name).toBe(true);
    }
  });
});

describe('the boxes', () => {
  it('have the proportions of their cover, near the height of a cartridge, and never a side without end', () => {
    for (const ratio of [0.58, 0.71, 1, 1.12, 1.37]) {
      const { w, h, label } = boxOf(ratio);
      expect(Math.abs(label[2] / label[3] - ratio), `${ratio}`).toBeLessThan(0.03);
      expect(h >= 34 && h <= 50 && w <= 56, `${ratio}: ${w} x ${h}`).toBe(true);
    }
    // In a place already taken on the shelf, it does not push the others.
    expect(boxOf(1.37, 32).w).toBeLessThanOrEqual(32);
    expect(boxOf(30)).toEqual(boxOf(1.6));
    expect(boxOf(0.01)).toEqual(boxOf(0.5));
  });
});

describe('what Play does', () => {
  it('opens the game, or the emulator only, or nothing with an older Daemon', () => {
    const [game] = library({ 'nds/A': '2026-12-31T10:00:00Z' }).games;
    expect(playOf(undefined)).toBeNull();
    expect(playOf(game)).toBeNull();
    expect(playOf({ ...game!, opens_game: false })).toBe('emulator');
    expect(playOf({ ...game!, opens_game: true })).toBe('game');
  });
});
