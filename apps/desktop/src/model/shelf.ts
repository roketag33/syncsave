// The shelf (ECR-16): each game stands on a plank, in the shape of what its
// console reads. The last one played comes first, with its console; the others
// by console, then by name, so that a game keeps its place (E04-REQ-17).
import type { LibraryGame, LibraryResult } from '../api/client';
import type { Translate } from '../i18n';
import type { GameRow } from './games';
import { libraryGame } from './library';

/** The shapes of carts.png (web/landing/art/draw.py, CARTS), in its order. */
export type ShapeName =
  | 'nds' | 'n3ds' | 'switch' | 'gba' | 'gb' | 'nes' | 'snes' | 'n64' | 'md' | 'gc' | 'wii' | 'wiiu' | 'ps' | 'umd' | 'card' | 'none';

/** In pixels of the drawing: the size, and where the label shows. */
export interface Shape {
  w: number;
  h: number;
  label: readonly [x: number, y: number, w: number, h: number];
  /** A disc: its label is a circle, and its name is on a strip of paper. */
  round?: boolean;
}

export const shapes: Readonly<Record<ShapeName, Shape>> = {
  nds: { w: 44, h: 46, label: [6, 7, 32, 32] },
  n3ds: { w: 46, h: 46, label: [6, 8, 32, 31] },
  switch: { w: 32, h: 46, label: [4, 7, 24, 29] },
  gba: { w: 56, h: 34, label: [8, 7, 40, 20] },
  gb: { w: 44, h: 50, label: [6, 13, 32, 30] },
  nes: { w: 50, h: 50, label: [17, 5, 28, 36] },
  snes: { w: 56, h: 42, label: [12, 8, 32, 23] },
  n64: { w: 54, h: 42, label: [10, 9, 34, 25] },
  md: { w: 54, h: 42, label: [9, 8, 36, 24] },
  gc: { w: 40, h: 40, label: [1, 1, 38, 38], round: true },
  wii: { w: 46, h: 46, label: [1, 1, 44, 44], round: true },
  wiiu: { w: 46, h: 46, label: [1, 1, 44, 44], round: true },
  ps: { w: 46, h: 46, label: [1, 1, 44, 44], round: true },
  umd: { w: 46, h: 46, label: [6, 5, 34, 34], round: true },
  card: { w: 38, h: 46, label: [4, 5, 30, 34] },
  none: { w: 38, h: 46, label: [4, 5, 30, 34] },
};

export const shapeNames = Object.keys(shapes) as ShapeName[];

/** What the shelf knows of a console: its shape, its name as the players say it, and the width of its boxes for a height of one. */
const consoles: Readonly<Record<string, { shape: ShapeName; name: string; short?: string; box?: number }>> = {
  nds: { shape: 'nds', name: 'Nintendo DS', short: 'DS', box: 1.12 },
  n3ds: { shape: 'n3ds', name: 'Nintendo 3DS', short: '3DS', box: 1.12 },
  switch: { shape: 'switch', name: 'Nintendo Switch', short: 'Switch', box: 0.62 },
  gba: { shape: 'gba', name: 'Game Boy Advance', short: 'GBA', box: 1 },
  gb: { shape: 'gb', name: 'Game Boy', box: 1 },
  gbc: { shape: 'gb', name: 'Game Boy Color', box: 1 },
  nes: { shape: 'nes', name: 'NES' },
  snes: { shape: 'snes', name: 'Super Nintendo', short: 'SNES', box: 1.37 },
  n64: { shape: 'n64', name: 'Nintendo 64', short: 'N64', box: 1.37 },
  md: { shape: 'md', name: 'Mega Drive' },
  gc: { shape: 'gc', name: 'GameCube' },
  wii: { shape: 'wii', name: 'Wii' },
  wiiu: { shape: 'wiiu', name: 'Wii U' },
  psx: { shape: 'ps', name: 'PlayStation', short: 'PS1', box: 1 },
  ps2: { shape: 'ps', name: 'PlayStation 2', short: 'PS2' },
  ps3: { shape: 'ps', name: 'PlayStation 3', short: 'PS3' },
  ps4: { shape: 'ps', name: 'PlayStation 4', short: 'PS4' },
  psp: { shape: 'umd', name: 'PSP', box: 0.58 },
  psvita: { shape: 'card', name: 'PlayStation Vita', short: 'PS Vita' },
  saturn: { shape: 'ps', name: 'Saturn' },
  pce: { shape: 'card', name: 'PC Engine' },
  vb: { shape: 'card', name: 'Virtual Boy' },
  ws: { shape: 'card', name: 'WonderSwan' },
};

/** Most boxes stand: the width of one for a height of one. */
const standing = 0.71;

/**
 * The box of a game whose picture is a cover, in pixels of the drawing: in the
 * proportions of the picture, as tall as a cartridge when it stands, lower when
 * it is as wide as it is high, so that none weighs more than another. A spine on
 * the left, an edge all around; no wider than `most` with them.
 */
export function boxOf(ratio: number, most = 56): Shape {
  const shown = Math.min(1.6, Math.max(0.5, ratio));
  const h = Math.round(Math.min(45, Math.sqrt(1700 / shown), (most - 4) / shown));
  const w = Math.round(h * shown);
  return { w: w + 4, h: h + 2, label: [3, 1, w, h] };
}

export interface ShelfGame {
  id: string;
  row: GameRow;
  /** Its saves and how it opens; undefined while the library is not known. */
  game?: LibraryGame;
  shape: ShapeName;
  /** The width of its box for a height of one, until its cover tells. */
  box: number;
  /** The console, as the local API names it, else as the shelf knows it. */
  console: string;
  /** Its name among the consoles of the player. */
  short: string;
}

/** When the account last received some progress of a game, whatever the save (clock of the Service, INV-16). */
export function lastPlayed(game: LibraryGame | undefined): number {
  return Math.max(0, ...(game?.playthroughs ?? []).map((p) => Date.parse(p.last_saved_at ?? '') || 0));
}

/** The game played last among these; undefined when nobody knows. */
export function lastOne(games: readonly ShelfGame[]): string | undefined {
  let best: ShelfGame | undefined;
  for (const g of games) {
    if (!g.row.removed && lastPlayed(g.game) > lastPlayed(best?.game)) best = g;
  }
  return best?.id;
}

export function shelfGames(rows: readonly GameRow[], library: LibraryResult | null, t: Translate): ShelfGame[] {
  return rows.map((row) => {
    const game = libraryGame(library, row.system, row.titleId);
    const known = consoles[row.system];
    const name = game?.system_name ?? known?.name ?? t('desktop.shelf.other_console');
    return { id: row.id, row, game, shape: known?.shape ?? 'card', box: known?.box ?? standing, console: name, short: known?.short ?? name };
  });
}

/** In the order of the shelf: `first` and its console, then by console; rows come sorted by name. */
export function inOrder(games: readonly ShelfGame[], first: string | undefined, lang: string): ShelfGame[] {
  const head = games.find((g) => g.id === first);
  const collator = new Intl.Collator(lang);
  // What has no console or is no longer here stays last.
  const rank = (g: ShelfGame) => (g === head ? 0 : g.row.keyless ? 3 : g.console === head?.console ? 1 : 2);
  return [...games].sort((a, b) => rank(a) - rank(b) || (rank(a) === 2 ? collator.compare(a.console, b.console) : 0));
}

/** The consoles of the player, in the order of the shelf. */
export function consolesOf(games: readonly ShelfGame[]): { name: string; short: string }[] {
  const seen = new Map<string, string>();
  for (const g of games) if (!g.row.keyless && !seen.has(g.console)) seen.set(g.console, g.short);
  return [...seen].map(([name, short]) => ({ name, short }));
}

/** From this many games on, a name is quicker to type than to look for. */
export const searchFrom = 13;

const plain = (text: string) =>
  text
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase();

/** Every word typed is in the name, whatever the accents and the capitals. */
export function matches(name: string, query: string): boolean {
  const own = plain(name);
  return plain(query)
    .split(/\s+/)
    .every((word) => own.includes(word));
}

/** labels.png: eight colours, never yellow, which is the save; four views. */
export const labelColours = 8;
export const labelViews = 4;

/**
 * The drawn label of a game without a picture: from its id alone (FNV-1a, 32
 * bits), so that it is the same on every device and whatever its name.
 */
export function labelOf(id: string): { colour: number; view: number } {
  let hash = 0x811c9dc5;
  for (let i = 0; i < id.length; i++) hash = Math.imul(hash ^ id.charCodeAt(i), 0x01000193) >>> 0;
  return { colour: hash % labelColours, view: (hash >>> 8) % labelViews };
}

/** Whether the pixel face holds the name on the label of the game chosen; else the text face, smaller. */
export function fitsBig(name: string, shape: Shape): boolean {
  // At the smallest size of the game chosen: 4 screen pixels for one, 27px letters.
  const [width, height] = shape.round ? [shape.w - 4, 14] : [shape.label[2] - 2, shape.label[3]];
  const perLine = Math.floor((width * 4) / 12);
  let lines = 1;
  let used = 0;
  for (const word of name.split(/\s+/)) {
    if (word.length > perLine) return false;
    if (used > 0 && used + 1 + word.length > perLine) {
      lines++;
      used = word.length;
    } else used += (used > 0 ? 1 : 0) + word.length;
  }
  return lines * 25 <= height * 4;
}

/** The size of the letters on the shelf, in pixels of the drawing: smaller when a long word would be cut. */
export function letterOf(name: string, shape: Shape): number {
  const [width, most, least] = shape.round ? [shape.w - 4, 4.6, 3.8] : [shape.label[2] - 2, 5.4, 4.2];
  const longest = Math.max(1, ...name.split(/\s+/).map((word) => word.length));
  return Math.round(Math.min(most, Math.max(least, width / (longest * 0.54))) * 10) / 10;
}

/** How the games look: what their consoles read, or the boxes of those that have a cover. */
export type Look = 'carts' | 'covers';
export const looks: readonly Look[] = ['carts', 'covers'];
const lookStorageKey = 'syncsave.shelf_look';

/** The choice of the player in this window; null until there is one. */
export function readLook(): Look | null {
  try {
    return looks.find((look) => look === localStorage.getItem(lookStorageKey)) ?? null;
  } catch {
    return null;
  }
}

export function keepLook(look: Look): void {
  try {
    localStorage.setItem(lookStorageKey, look);
  } catch {
    // Not kept: the cartridges are back at the next start.
  }
}

/** The picture a game shows: a cover makes a box, an icon is for the label of a cartridge, which shows no cover. */
export function pictureOf(game: LibraryGame | undefined, look: Look): { image?: string; cover: boolean; coming?: boolean } {
  // An older Daemon gives one picture, and says which.
  const cover = game?.cover_id ?? (game?.image_kind === 'cover' ? game.image_id : undefined);
  const icon = game?.icon_id ?? (game?.image_kind === 'cover' ? undefined : game?.image_id);
  if (look === 'covers' && cover !== undefined) return { image: cover, cover: true };
  return look === 'covers' && game?.cover_coming === true ? { image: icon, cover: false, coming: true } : { image: icon, cover: false };
}

/** The room the shelf keeps above the plank, in pixels of the drawing: the tallest of its games. */
export function tallest(games: readonly ShelfGame[]): number {
  return Math.max(47, ...games.map((g) => shapes[g.shape].h));
}

/** What "Play" does for a game on this device. */
export type Play = 'game' | 'emulator' | null;

export function playOf(game: LibraryGame | undefined): Play {
  if (game?.opens_game === undefined) return null;
  return game.opens_game ? 'game' : 'emulator';
}
