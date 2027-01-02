// The values that the shelf of the PC and the one of Android must both give, as
// lines of contracts/shelf/shelf-values.tsv: a game has the same cartridge, the
// same label and the same box on every device. ShelfModelTest.kt checks that
// file on the side of Android.
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, it } from 'vitest';
import type { Translate } from '../i18n';
import type { GameRow } from './games';
import { boxOf, fitsBig, inOrder, labelOf, letterOf, shapeNames, shapes, shelfGames, type Shape } from './shelf';

const systems = [
  'nds', 'n3ds', 'switch', 'gba', 'gb', 'gbc', 'nes', 'snes', 'n64', 'md', 'gc', 'wii', 'wiiu', 'psx', 'ps2', 'ps3', 'ps4', 'psp', 'psvita', 'saturn', 'pce',
  'vb', 'ws', 'zx',
];
const ids = [
  'nds/A', 'switch/0100000000010000', 'snes/0F3A9C5E77B1D2468ACE0123456789ABCDEF0123', 'gc/GZZP01', 'psp/ULUS00000DATA00', 'n3ds/00FF3FF0', 'gba/ÉTÉ', 'zx/',
];
const names = [
  'La montagne de lune', 'Contrebandiers', 'Les extraordinaires aventures du capitaine', 'Île perdue', 'Go', 'Star Runner', 'Un deux trois quatre cinq six sept',
  'Anticonstitutionnellement', 'The Very Long Adventure of the Little Comet and its Friends',
];
const ratios = [0.3, 0.58, 0.62, 0.71, 0.9, 1, 1.12, 1.37, 1.6, 2.4];
const shelf = ['nds/A Alpha', 'switch/B Bravo', 'gba/C Charlie', 'nds/D Delta', 'switch/E Echo', 'psx/F Foxtrot'];

const sized = (s: Shape) => [s.w, s.h, ...s.label];

function row(text: string): GameRow {
  const [id = '', name = ''] = text.split(' ');
  const [system = '', titleId = ''] = id.split('/');
  return { id, system, titleId, name, emulators: [], state: 'up_to_date', notLaunched: false, removed: false, keyless: false, bindings: [], saves: [] };
}

function sharedValues(): string {
  const other: Translate = () => 'other';
  const lines: (string | number)[][] = [];
  for (const name of shapeNames) lines.push(['shape', name, ...sized(shapes[name]), shapes[name].round ? 'round' : 'flat']);
  for (const g of shelfGames(systems.map((s) => row(`${s}/X X`)), null, other)) lines.push(['console', g.row.system, g.shape, g.console, g.short, g.box]);
  for (const id of ids) lines.push(['label', id, labelOf(id).colour, labelOf(id).view]);
  for (let i = 0; i < 64; i++) lines.push(['label', `nds/${i}`, labelOf(`nds/${i}`).colour, labelOf(`nds/${i}`).view]);
  for (const shape of shapeNames) {
    for (const name of names) lines.push(['name', shape, name, letterOf(name, shapes[shape]), fitsBig(name, shapes[shape]) ? 'big' : 'small']);
  }
  for (const ratio of ratios) for (const most of [56, 44, 32]) lines.push(['box', ratio, most, ...sized(boxOf(ratio, most))]);
  const games = shelfGames(shelf.map(row), null, other);
  for (const first of ['', 'switch/E', 'nds/D', 'psx/F']) {
    lines.push(['order', first, shelf.join(','), inOrder(games, first === '' ? undefined : first, 'en').map((g) => g.id).join(',')]);
  }
  return lines.map((line) => line.join('\t')).join('\n') + '\n';
}

it('gives the values that the Android application gives too', () => {
  // Changed on purpose: write what sharedValues() gives in that file, and the
  // test of Android tells what must follow there.
  const file = readFileSync(resolve(import.meta.dirname, '../../../../contracts/shelf/shelf-values.tsv'), 'utf8');
  expect(sharedValues()).toBe(file.replace(/\r\n/g, '\n'));
});
