// The shelf: the games of the player as what their consoles read, then the
// saves of the game chosen and "Play" (asked by the user on 2027-01-01).
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { LibraryGame, LibraryPlaythrough, OpenGameResult } from './api/client';
import { LocalApiError } from './api/transport';
import { App } from './App';
import { coversEveryMs, coversPatience } from './hooks/useCovers';
import { playPress } from './hooks/useGamepad';
import { createTranslator } from './i18n';
import { binding, conflictEntry, deferred, FakeTransport, game as named, keylessSave, save, statusOf } from './test/fixtures';

const t = createTranslator('fr');
const second = 'abcd2345';
const open = '/v1/games/open';
const image = 'a'.repeat(64);

interface Spec {
  system: string;
  name: string;
  /** Days since its last progress. */
  days?: number;
  extra?: Partial<LibraryGame>;
}

const idOf = (i: number) => `01000000000${String(i).padStart(5, '0')}`;
const day = 24 * 60 * 60_000;

function fakeOf(specs: Spec[]): FakeTransport {
  const fake = new FakeTransport();
  const key = (s: Spec, i: number) => ({ system: s.system, title_id: idOf(i), format_family: 'synthetic', slot: 'account' });
  fake.status = statusOf(specs.map((s, i) => save(idOf(i), [binding('eden', 'up_to_date')], { key: key(s, i) })));
  fake.games = specs.map((s, i) => named(idOf(i), s.name, { system: s.system, key: key(s, i) }));
  fake.library = {
    profile: 'main',
    profiles: [{ id: 'main', name: 'Léo', rank: 0 }],
    games: specs.map((s, i) => ({
      system: s.system,
      title_id: idOf(i),
      adapter: 'eden',
      format_family: 'synthetic',
      opens_game: true,
      playthroughs: [{ id: 'main', active: true, here: true, started: true, ...(s.days === undefined ? {} : { last_saved_at: new Date(Date.now() - s.days * day).toISOString() }) }],
      ...s.extra,
    })),
  };
  return fake;
}

const few: Spec[] = [
  { system: 'nds', name: 'Alpha', days: 9 },
  { system: 'nds', name: 'Bravo', days: 1 },
  { system: 'switch', name: 'Charlie', days: 4 },
];
const many = (n: number): Spec[] => Array.from({ length: n }, (_, i) => ({ system: ['nds', 'gba', 'gc'][i % 3] as string, name: `Jeu ${String(i).padStart(3, '0')}`, days: i + 1 }));

const saves = (extra: Partial<LibraryPlaythrough> = {}): LibraryPlaythrough[] => [
  { id: 'main', name: 'Sans mourir', active: true, here: true, started: true },
  { id: second, name: '100 %', active: false, here: false, started: true, ...extra },
];

async function start(fake: FakeTransport, user: UserEvent = userEvent.setup()): Promise<UserEvent> {
  render(<App transport={fake} lang="fr" />);
  await screen.findByTestId('who');
  await user.keyboard('{Enter}');
  await screen.findByTestId('shelf');
  return user;
}

const row = () => screen.getAllByTestId('game-row').map((r) => r.querySelector('[id^="game-"]')?.textContent);
const look = (name: string) => within(screen.getByRole('group', { name: t('desktop.shelf.look') })).getByRole('button', { name });
const shapes = () => screen.getAllByTestId('game-row').map((r) => r.querySelector<HTMLElement>('.cart')?.dataset.shape);
const chosen = () => document.querySelector('.shelf__cart[aria-current="true"]');
const cart = (name: string) => screen.getByRole('button', { name });
const panel = () => within(screen.getByTestId('game-panel'));
const play = () => screen.getByTestId('play');
const opens = (fake: FakeTransport) => fake.callsTo('POST', open).map((c) => c.options.body);

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('the shelf', () => {
  it('opens on the last game played, first of the row, and "Play" is two presses of Enter away', async () => {
    const fake = fakeOf(few);
    const user = await start(fake);
    expect(row()).toEqual(['Bravo', 'Alpha', 'Charlie']);
    expect(cart('Bravo')).toHaveFocus();
    expect(cart('Bravo')).toHaveAccessibleDescription('Nintendo DS, À jour, 1 sauvegarde');
    expect(panel().getByRole('heading', { name: 'Bravo' })).toBeInTheDocument();
    await user.keyboard('{Enter}');
    expect(play()).toHaveFocus();
    expect(opens(fake)).toEqual([]);
    await user.keyboard('{Enter}');
    await waitFor(() => expect(opens(fake)).toEqual([{ adapter: 'eden', title_id: idOf(1), playthrough: 'main' }]));
    expect(await screen.findByText(t('desktop.play.opened_game'))).toBeInTheDocument();
  });

  it('is one stop of Tab; the arrows, Home and End go along it', async () => {
    const user = await start(fakeOf(few));
    await user.keyboard('{ArrowRight}');
    expect(cart('Alpha')).toHaveFocus();
    expect(panel().getByRole('heading', { name: 'Alpha' })).toBeInTheDocument();
    expect(document.querySelectorAll('.shelf__cart[tabindex="0"]')).toHaveLength(1);
    await user.keyboard('{End}');
    expect(cart(t('desktop.games.missing'))).toHaveFocus();
    await user.keyboard('{Home}');
    expect(cart('Bravo')).toHaveFocus();
    await user.keyboard('{ArrowDown}');
    expect(play()).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(cart('Bravo')).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(await screen.findByTestId('who')).toBeInTheDocument();
  });

  it('keeps its order while the saves move, and the game chosen after another page', async () => {
    const fake = fakeOf(few);
    const user = await start(fake);
    await user.click(cart('Charlie'));
    const played = fake.library?.games[2]?.playthroughs[0];
    if (played) played.last_saved_at = new Date().toISOString();
    fake.status = statusOf(fake.status.saves.map((s, i) => (i === 2 ? { ...s, bindings: [binding('eden', 'local_changes')] } : s)));
    await act(async () => void document.dispatchEvent(new Event('visibilitychange')));
    await waitFor(() => expect(cart('Charlie')).toHaveAccessibleDescription(/À envoyer/));
    expect(row()).toEqual(['Bravo', 'Alpha', 'Charlie']);
    await user.click(screen.getByTestId('tab-settings'));
    await user.click(screen.getByRole('button', { name: t('desktop.tab.games') }));
    expect(chosen()).toHaveAttribute('data-game', `switch/${idOf(2)}`);
  });

  it('shows the consoles of the player, "Tous" first, and one console alone', async () => {
    const user = await start(fakeOf(few));
    const group = within(screen.getByRole('group', { name: 'Consoles' }));
    expect(group.getAllByRole('button').map((b) => b.textContent)).toEqual(['Tous', 'DS', 'Switch']);
    await user.click(group.getByRole('button', { name: 'Nintendo Switch' }));
    expect(row()).toEqual(['Charlie']);
    expect(panel().getByRole('heading', { name: 'Charlie' })).toBeInTheDocument();
    await user.click(group.getByRole('button', { name: 'Tous' }));
    expect(row()).toHaveLength(3);
  });

  it('turns the consoles with Page Down and Page Up, as the triggers do, without leaving the shelf', async () => {
    const user = await start(fakeOf(few));
    const pressed = () => within(screen.getByRole('group', { name: 'Consoles' })).getByRole('button', { pressed: true }).textContent;
    await user.keyboard('{PageDown}');
    expect(pressed()).toBe('DS');
    await user.keyboard('{PageDown}');
    expect(pressed()).toBe('Switch');
    expect(cart('Charlie')).toHaveFocus();
    await user.keyboard('{PageDown}');
    expect(pressed()).toBe('Tous');
    await user.keyboard('{PageUp}');
    expect(pressed()).toBe('Switch');
  });

  it('asks nothing useless of a player with one game', async () => {
    await start(fakeOf(few.slice(0, 1)));
    expect(screen.queryByRole('group', { name: 'Consoles' })).toBeNull();
    expect(screen.queryByRole('textbox')).toBeNull();
  });

  it('searches by name once there are many games', async () => {
    const user = await start(fakeOf(many(40)));
    const search = screen.getByRole('textbox', { name: t('desktop.shelf.search') });
    await user.type(search, '017');
    expect(row()).toEqual(['Jeu 017']);
    await user.type(search, 'x');
    expect(screen.getByText('Aucun jeu ne s\'appelle « 017x ».')).toBeInTheDocument();
    await user.clear(search);
    expect(row()).toHaveLength(40);
  });

  it('gives each console its shape, and each game without a picture a label with its name', async () => {
    await start(fakeOf(few));
    const carts = screen.getAllByTestId('game-row').map((r) => r.querySelector<HTMLElement>('.cart'));
    expect(carts.map((c) => c?.dataset.shape)).toEqual(['nds', 'nds', 'switch']);
    expect(carts.map((c) => c?.querySelector('.cart__name')?.textContent)).toEqual(['Bravo', 'Alpha', 'Charlie']);
  });

  it('tells what to do with an emulator no longer supported, without a button', async () => {
    const fake = fakeOf([]);
    fake.status = statusOf([keylessSave([binding('gone', 'failed', { cause: 'unknown_adapter', display_name: undefined })])]);
    await start(fake);
    expect(panel().getByRole('heading', { name: t('desktop.games.unknown_emulator') })).toBeInTheDocument();
    expect(panel().queryByRole('button')).toBeNull();
  });
});

describe('the pictures of the games', () => {
  class Sight {
    static all: Sight[] = [];
    seen: Element[] = [];
    constructor(readonly tell: (entries: { isIntersecting: boolean }[]) => void) {
      Sight.all.push(this);
    }
    observe(el: Element) {
      this.seen.push(el);
    }
    disconnect() {
      this.seen = [];
    }
  }

  it('are read once in sight only', async () => {
    Sight.all = [];
    vi.stubGlobal('IntersectionObserver', Sight);
    const fake = fakeOf(many(300).map((s, i) => ({ ...s, extra: { image_id: String(i).padStart(64, '0') } })));
    fake.onGameImage = async () => ({ png: 'AAAA' });
    await start(fake);
    expect(fake.callsTo('GET', '/v1/game-images')).toEqual([]);
    const near = Sight.all.filter((s) => s.seen.length > 0).slice(0, 4);
    await act(async () => near.forEach((s) => s.tell([{ isIntersecting: true }])));
    await waitFor(() => expect(document.querySelectorAll('.cart__picture img')).toHaveLength(4));
    expect(fake.callsTo('GET', '/v1/game-images')).toHaveLength(4);
    // Far away again, they leave the page; back, they are still kept.
    await act(async () => near.forEach((s) => s.tell([{ isIntersecting: false }])));
    expect(document.querySelectorAll('.cart__picture img')).toHaveLength(0);
    await act(async () => near.forEach((s) => s.tell([{ isIntersecting: true }])));
    expect(document.querySelectorAll('.cart__picture img')).toHaveLength(4);
    expect(fake.callsTo('GET', '/v1/game-images')).toHaveLength(4);
  });

  it('make a box of a cover, and the label of a cartridge of an icon', async () => {
    const fake = fakeOf([
      { ...few[0]!, extra: { image_id: image, image_kind: 'cover' } },
      { ...few[2]!, extra: { image_id: 'b'.repeat(64), image_kind: 'icon' } },
    ]);
    fake.onGameImage = async () => ({ png: 'AAAA' });
    const user = await start(fake);
    await user.click(look('Jaquettes'));
    await waitFor(() => expect(document.querySelectorAll('.cart img')).toHaveLength(2));
    expect(shapes()).toEqual(['switch', 'box']);
    // A cover that cannot be shown: the cartridge, with the name.
    fireEvent.error(document.querySelector('.cart--box img') as Element);
    expect(shapes()).toEqual(['switch', 'nds']);
    expect(document.querySelector('[data-shape="nds"] .cart__name')).toHaveTextContent('Alpha');
  });

  it('give the box the proportions of its cover', async () => {
    const fake = fakeOf([{ ...few[0]!, extra: { image_id: 'c'.repeat(64), image_kind: 'cover' } }]);
    fake.onGameImage = async () => ({ png: 'AAAA' });
    const user = await start(fake);
    await user.click(look('Jaquettes'));
    await waitFor(() => expect(document.querySelector('.cart img')).not.toBeNull());
    const cover = document.querySelector('.cart img') as HTMLImageElement;
    Object.defineProperties(cover, { naturalWidth: { value: 300 }, naturalHeight: { value: 500 } });
    fireEvent.load(cover);
    const style = (document.querySelector('.cart') as HTMLElement).style;
    expect(Number(style.getPropertyValue('--lw')) / Number(style.getPropertyValue('--lh'))).toBeCloseTo(0.6, 1);
  });

  it('give way to the drawn label when this device has none any more', async () => {
    const fake = fakeOf([{ ...few[0]!, extra: { image_id: image } }]);
    await start(fake);
    await waitFor(() => expect(document.querySelector('.cart__name')).toHaveTextContent('Alpha'));
    expect(document.querySelector('.cart img')).toBeNull();
  });
});

describe('cartridges or covers', () => {
  const mixed = () => {
    const fake = fakeOf([
      { ...few[0]!, extra: { image_id: 'd'.repeat(64), image_kind: 'cover' } },
      { ...few[1]!, extra: { image_id: 'e'.repeat(64), image_kind: 'icon' } },
      few[2]!,
    ]);
    fake.onGameImage = async () => ({ png: 'AAAA' });
    return fake;
  };

  it('starts with the cartridges, which ask for no cover', async () => {
    const fake = mixed();
    await start(fake);
    expect(look('Cartouches')).toHaveAttribute('aria-pressed', 'true');
    expect(shapes()).toEqual(['nds', 'nds', 'switch']);
    await waitFor(() => expect(document.querySelectorAll('.cart img')).toHaveLength(1));
    expect(fake.callsTo('GET', '/v1/game-images').map((c) => c.options.query)).toEqual([{ image_id: 'e'.repeat(64) }]);
    // Its name, as for any game whose cartridge has no picture.
    expect(document.querySelectorAll('.cart__name')).toHaveLength(2);
  });

  it('turns in place, by a click, a key or the top button; the game chosen and the focus stay', async () => {
    const user = await start(mixed());
    await user.click(cart('Alpha'));
    await user.keyboard('v');
    expect(shapes()).toEqual(['nds', 'box', 'switch']);
    expect(cart('Alpha')).toHaveFocus();
    expect(chosen()).toHaveAttribute('data-game', `nds/${idOf(0)}`);
    act(() => playPress('v'));
    expect(shapes()).toEqual(['nds', 'nds', 'switch']);
    await user.click(look('Jaquettes'));
    expect(shapes()).toEqual(['nds', 'box', 'switch']);
    expect(chosen()).toHaveAttribute('data-game', `nds/${idOf(0)}`);
  });

  it('keeps the choice for the next time', async () => {
    const user = await start(mixed());
    await user.click(look('Jaquettes'));
    cleanup();
    await start(mixed(), user);
    expect(look('Jaquettes')).toHaveAttribute('aria-pressed', 'true');
    expect(shapes()).toContain('box');
  });

  it('leaves the letter alone in the search', async () => {
    const user = await start(fakeOf(many(40)));
    await user.type(screen.getByRole('textbox', { name: t('desktop.shelf.search') }), 'v');
    expect(look('Cartouches')).toHaveAttribute('aria-pressed', 'true');
  });
});

describe('the covers that are missing', () => {
  const source = { name: 'Synthetic Covers', url: 'https://covers.example/' };
  const withCovers = (extra = {}) => {
    const fake = fakeOf(few);
    fake.covers = { available: true, allowed: false, answered: false, shown: false, sources: [source], ...extra };
    return fake;
  };
  const sent = (fake: FakeTransport) => fake.callsTo('POST', '/v1/covers').map((c) => c.options.body);
  const question = () => screen.queryByTestId('covers-question');

  it('are asked for once, when the player turns to the covers, with the name of the site', async () => {
    const fake = withCovers();
    const user = await start(fake);
    expect(question()).toBeNull();
    await user.click(look('Jaquettes'));
    await waitFor(() => expect(sent(fake)).toEqual([{ shown: true, language: 'fr' }]));
    expect(question()).toHaveTextContent('est envoyé à Synthetic Covers, qui les fournit');
    const answers = within(question() as HTMLElement).getAllByRole('button');
    // Same weight: the same key for both.
    expect(new Set(answers.map((b) => b.className)).size).toBe(1);
    // Nothing waits for the answer.
    expect(play()).toBeEnabled();
    await user.click(answers[1] as HTMLElement);
    await waitFor(() => expect(question()).toBeNull());
    expect(sent(fake)).toEqual([{ shown: true, language: 'fr' }, { allowed: false }]);
    await user.click(look('Cartouches'));
    await user.click(look('Jaquettes'));
    expect(question()).toBeNull();
    expect(look('Jaquettes')).toHaveAttribute('aria-pressed', 'true');
  });

  it('are downloaded after a yes, which is kept', async () => {
    const fake = withCovers();
    const user = await start(fake);
    await user.click(look('Jaquettes'));
    await user.click(await screen.findByRole('button', { name: t('desktop.covers.yes') }));
    expect(await screen.findByText(t('desktop.covers.coming'))).toBeInTheDocument();
    expect(sent(fake).at(-1)).toEqual({ allowed: true, language: 'fr' });
    expect(question()).toBeNull();
  });

  it('keep the question when the answer could not be kept', async () => {
    const fake = withCovers();
    const user = await start(fake);
    await user.click(look('Jaquettes'));
    const yes = await screen.findByRole('button', { name: t('desktop.covers.yes') });
    fake.onCovers = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    await user.click(yes);
    expect(await screen.findByText(t('desktop.covers.failed'))).toBeInTheDocument();
    expect(question()).not.toBeNull();
  });

  it('are not asked for when every game has one, when no site gives any, nor with an older Daemon', async () => {
    for (const fake of [withCovers({ available: false }), fakeOf(few), withCovers()]) {
      if (fake.covers?.available) for (const g of fake.library?.games ?? []) Object.assign(g, { image_id: image, image_kind: 'cover', cover_id: image });
      const user = await start(fake);
      await user.click(look('Jaquettes'));
      expect(question()).toBeNull();
      cleanup();
      localStorage.clear();
    }
  });

  it('follow the choice made earlier, and tell the Daemon', async () => {
    const fake = withCovers({ shown: true, answered: true });
    await start(fake);
    await waitFor(() => expect(look('Jaquettes')).toHaveAttribute('aria-pressed', 'true'));
    expect(sent(fake)).toEqual([]);
    cleanup();
    localStorage.setItem('syncsave.shelf_look', 'carts');
    await start(fake);
    await waitFor(() => expect(sent(fake)).toEqual([{ shown: false }]));
  });

  it('are changed in the Settings, where the site has its link', async () => {
    const fake = withCovers({ answered: true });
    const user = await start(fake);
    await user.click(screen.getByTestId('tab-settings'));
    const box = await screen.findByTestId('settings-covers-on');
    expect(box).not.toBeChecked();
    await user.click(box);
    await waitFor(() => expect(box).toBeChecked());
    expect(sent(fake)).toEqual([{ allowed: true, language: 'fr' }]);
    await user.click(screen.getByRole('button', { name: source.name }));
    expect(fake.opened).toEqual([source.url]);
  });

  it('can be removed from a game when downloaded, after a word, and only then', async () => {
    const fake = withCovers({ answered: true, allowed: true, shown: true });
    const ids = { image_id: image, image_kind: 'cover' as const, cover_id: image };
    Object.assign(fake.library?.games[1] ?? {}, { ...ids, cover_source: source.name });
    Object.assign(fake.library?.games[0] ?? {}, ids);
    fake.onGameImage = async () => ({ png: 'AAAA' });
    const user = await start(fake);
    await waitFor(() => expect(shapes()).toEqual(['box', 'box', 'switch']));
    await user.click(panel().getByRole('button', { name: t('desktop.covers.remove') }));
    expect(fake.callsTo('POST', '/v1/covers/remove')).toEqual([]);
    await user.click(panel().getByRole('button', { name: t('desktop.covers.remove_yes') }));
    await waitFor(() => expect(shapes()).toEqual(['nds', 'box', 'switch']));
    expect(fake.callsTo('POST', '/v1/covers/remove').map((c) => c.options.body)).toEqual([{ adapter: 'eden', title_id: idOf(1) }]);
    // A cover that is a file of the player is not ours to remove.
    await user.click(cart('Alpha'));
    expect(panel().queryByRole('button', { name: t('desktop.covers.remove') })).toBeNull();
  });

  it('leave the icon of a game to its cartridge', async () => {
    const fake = withCovers({ answered: true });
    Object.assign(fake.library?.games[1] ?? {}, { image_id: image, image_kind: 'cover', cover_id: image, icon_id: 'f'.repeat(64) });
    fake.onGameImage = async () => ({ png: 'AAAA' });
    await start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/game-images').map((c) => c.options.query)).toEqual([{ image_id: 'f'.repeat(64) }]));
  });
});

describe('the covers on their way', () => {
  it('take their place as they arrive, and nothing is asked again once nothing comes', async () => {
    const fake = fakeOf(few);
    fake.covers = { available: true, allowed: true, answered: true, shown: true, sources: [] };
    fake.onGameImage = async () => ({ png: 'AAAA' });
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    try {
      render(<App transport={fake} lang="fr" />);
      await screen.findByTestId('who');
      act(() => playPress('choose'));
      await waitFor(() => expect(look('Jaquettes')).toHaveAttribute('aria-pressed', 'true'));
      const reads = () => fake.callsTo('GET', '/v1/library').length;
      const before = reads();
      Object.assign(fake.library?.games[1] ?? {}, { image_id: image, image_kind: 'cover', cover_id: image, cover_source: 'Synthetic' });
      await act(async () => void vi.advanceTimersByTime(coversEveryMs));
      expect(reads()).toBe(before + 1);
      await waitFor(() => expect(document.querySelectorAll('.cart img')).toHaveLength(1));
      // The cartridge stays until the cover is there, then gives it its place.
      expect(shapes()).toEqual(['nds', 'nds', 'switch']);
      const cover = document.querySelector('.cart img') as HTMLImageElement;
      Object.defineProperties(cover, { naturalWidth: { value: 448 }, naturalHeight: { value: 400 } });
      fireEvent.load(cover);
      expect(shapes()).toEqual(['box', 'nds', 'switch']);
      await act(async () => void vi.advanceTimersByTime(coversEveryMs * coversPatience * 3));
      expect(reads()).toBeLessThanOrEqual(before + 1 + coversPatience);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('the wait for a cover', () => {
  const waits = () => screen.queryAllByTestId('cover-coming').length;

  it('shows on the games whose cover is to come, and ends with it or without it', async () => {
    const fake = fakeOf(few);
    fake.covers = { available: true, allowed: true, answered: true, shown: true, sources: [] };
    fake.onGameImage = async () => ({ png: 'AAAA' });
    const games = fake.library?.games ?? [];
    Object.assign(games[0] ?? {}, { cover_coming: true });
    Object.assign(games[1] ?? {}, { cover_coming: true });
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    try {
      render(<App transport={fake} lang="fr" />);
      await screen.findByTestId('who');
      act(() => playPress('choose'));
      await waitFor(() => expect(waits()).toBe(2));
      expect(screen.getAllByText(new RegExp(t('desktop.covers.loading')))).toHaveLength(2);
      // One comes: it waits until its picture shows.
      Object.assign(games[1] ?? {}, { image_id: image, image_kind: 'cover', cover_id: image, cover_source: 'Synthetic', cover_coming: undefined });
      // No site has the other.
      Object.assign(games[0] ?? {}, { cover_coming: undefined });
      await act(async () => void vi.advanceTimersByTime(coversEveryMs));
      await waitFor(() => expect(document.querySelectorAll('.cart img')).toHaveLength(1));
      expect(waits()).toBe(1);
      const cover = document.querySelector('.cart img') as HTMLImageElement;
      Object.defineProperties(cover, { naturalWidth: { value: 448 }, naturalHeight: { value: 400 } });
      fireEvent.load(cover);
      expect(waits()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it('is given up when nothing comes for long, and never shows on the cartridges', async () => {
    const fake = fakeOf(few);
    fake.covers = { available: true, allowed: true, answered: true, shown: true, sources: [] };
    for (const g of fake.library?.games ?? []) Object.assign(g, { cover_coming: true });
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    try {
      render(<App transport={fake} lang="fr" />);
      await screen.findByTestId('who');
      act(() => playPress('choose'));
      await waitFor(() => expect(waits()).toBe(3));
      fireEvent.click(look('Cartouches'));
      expect(waits()).toBe(0);
      fireEvent.click(look('Jaquettes'));
      await waitFor(() => expect(waits()).toBe(3));
      await act(async () => void vi.advanceTimersByTime(coversEveryMs * (coversPatience + 2)));
      expect(waits()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('a gamepad on the shelf', () => {
  it('plays the game chosen with the bottom button, and a save with two presses', async () => {
    const fake = fakeOf([{ system: 'switch', name: 'Quête', extra: { playthroughs: saves() } }]);
    await start(fake);
    act(() => playPress('choose'));
    await waitFor(() => expect(opens(fake)).toEqual([{ adapter: 'eden', title_id: idOf(0), playthrough: 'main' }]));
    await waitFor(() => expect(play()).toHaveTextContent('Jouer'));
    act(() => panel().getByRole('button', { name: /^100 %/ }).focus());
    act(() => playPress('choose'));
    await waitFor(() => expect(play()).toHaveFocus());
    act(() => playPress('choose'));
    await waitFor(() => expect(opens(fake)).toHaveLength(2));
    expect(opens(fake)[1]).toMatchObject({ playthrough: second });
  });
});

describe('Play', () => {
  const withTwo = (extra: Partial<LibraryGame> = {}) => fakeOf([{ system: 'switch', name: 'Quête', extra: { playthroughs: saves(), ...extra } }]);
  const take = (user: UserEvent, name: string) => user.click(panel().getByRole('button', { name: new RegExp(`^${name}`) }));

  it('puts the save taken in place, then opens the game', async () => {
    const fake = withTwo();
    const user = await start(fake);
    await take(user, '100 %');
    expect(panel().getByText('Le jeu ouvrira « 100 % ». « Sans mourir » est gardée.')).toBeInTheDocument();
    expect(fake.calls.filter((c) => c.method === 'POST')).toEqual([]);
    await user.click(play());
    await waitFor(() => expect(opens(fake)).toEqual([{ adapter: 'eden', title_id: idOf(0), playthrough: second }]));
    // What the Daemon did shows at once.
    await waitFor(() => expect(document.querySelector(`[data-id="${second}"]`)).toHaveAttribute('aria-current', 'true'));
  });

  it('takes one request for two quick presses, and says that it is on its way', async () => {
    const fake = withTwo();
    const answer = deferred<OpenGameResult>();
    fake.onOpenGame = () => answer.promise;
    const user = await start(fake);
    await user.dblClick(play());
    expect(opens(fake)).toHaveLength(1);
    expect(play()).toHaveTextContent(t('desktop.play.opening'));
    await act(async () => answer.resolve({ outcome: 'opened_game', emulator: 'Eden' }));
    expect(await screen.findByTestId('play-outcome')).toHaveAttribute('data-outcome', 'opened_game');
  });

  it('says "Ouvrir Eden" and which game to choose there when only the emulator opens', async () => {
    const fake = withTwo({ opens_game: false });
    const user = await start(fake);
    expect(play()).toHaveTextContent('Ouvrir Eden');
    expect(play()).toHaveAccessibleDescription("Eden s'ouvre sur sa liste : choisissez-y « Quête ».");
    await user.click(play());
    expect(await screen.findByTestId('play-outcome')).toHaveTextContent('Choisissez-y « Quête »');
  });

  it('can choose a save without playing', async () => {
    const fake = withTwo();
    const user = await start(fake);
    await take(user, '100 %');
    await user.click(panel().getByRole('button', { name: t('desktop.play.use_only') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/library/playthroughs').map((c) => c.options.body)).toEqual([{ adapter: 'eden', title_id: idOf(0), id: second, use: true }]),
    );
    expect(opens(fake)).toEqual([]);
  });

  async function refused(outcome: OpenGameResult['outcome'], taken?: string) {
    const fake = withTwo();
    fake.onOpenGame = async () => ({ outcome, emulator: 'Eden' });
    const user = await start(fake);
    if (taken) await take(user, taken);
    await user.click(play());
    const told = await screen.findByTestId('play-outcome');
    expect(told).toHaveAttribute('role', 'alert');
    return { fake, user, told };
  }

  it('asks to close an emulator already open; "Play" stays', async () => {
    const { told } = await refused('emulator_open');
    expect(told).toHaveTextContent('Eden est déjà ouvert. Fermez-le, puis recommencez.');
    expect(play()).toHaveTextContent('Jouer');
  });

  it('offers the save of this device when there is no network', async () => {
    const { user, told, fake } = await refused('offline', '100 %');
    expect(told).toHaveTextContent('« 100 % » n\'est pas sur cet appareil');
    await user.click(within(told).getByRole('button', { name: 'Prendre « Sans mourir »' }));
    expect(play()).toHaveFocus();
    await user.click(play());
    expect(opens(fake).at(-1)).toMatchObject({ playthrough: 'main' });
  });

  it('offers to sync what was not sent', async () => {
    const { user, told, fake } = await refused('not_sent');
    await user.click(within(told).getByRole('button', { name: t('desktop.action.sync_now') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1));
  });

  it('leads to the choice between two versions', async () => {
    const { user, told, fake } = await refused('conflict');
    fake.conflicts = { conflicts: [conflictEntry(idOf(0), [])], offline: false };
    await user.click(within(told).getByRole('button', { name: t('desktop.action.decide') }));
    expect(await screen.findByTestId('conflict-entry')).toBeInTheDocument();
  });

  it('leaves no button that does nothing when the emulator is not known, and tries again', async () => {
    const { user, told, fake } = await refused('no_program');
    expect(told).toHaveTextContent('Ouvrez Eden une fois vous-même, puis revenez');
    expect(screen.queryByTestId('play')).toBeNull();
    expect(panel().getAllByTestId('playthrough')).toHaveLength(2);
    fake.onOpenGame = async () => ({ outcome: 'opened_game', emulator: 'Eden' });
    await user.click(within(told).getByRole('button', { name: t('desktop.action.retry') }));
    await waitFor(() => expect(play()).toBeInTheDocument());
  });

  it('says that the saves are safe when anything else fails', async () => {
    const { told } = await refused('failed');
    expect(told).toHaveTextContent('Réessayez dans un instant : vos sauvegardes sont à l\'abri');
  });

  it('says the same when the Daemon refuses the request', async () => {
    const fake = withTwo();
    fake.onOpenGame = async () => {
      throw new LocalApiError(404, 'unknown_game');
    };
    const user = await start(fake);
    await user.click(play());
    expect(await screen.findByTestId('play-outcome')).toHaveAttribute('data-outcome', 'failed');
  });

  it('is not there with an older Daemon: the save can still be chosen', async () => {
    const fake = withTwo({ opens_game: undefined });
    const user = await start(fake);
    expect(screen.queryByTestId('play')).toBeNull();
    expect(panel().getByText("Lancez ce jeu comme d'habitude : il ouvrira « Sans mourir ».")).toBeInTheDocument();
    await take(user, '100 %');
    expect(panel().getByRole('button', { name: t('desktop.playthroughs.use') })).toBeInTheDocument();
  });
});
