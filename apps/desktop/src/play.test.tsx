// The window gives its place to the game "Play" opens, then comes back on the
// shelf, on the same game.
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';
import { App } from './App';
import { catalog, createTranslator, languages } from './i18n';
import { backKey, keepBack, readBack } from './model/ingame';
import { FakeTransport, binding, deferred, game, save, statusOf, titleA, titleB } from './test/fixtures';

const t = createTranslator('fr');
const gameA = `switch/${titleA}`;
const gameB = `switch/${titleB}`;

function twoGames(): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'up_to_date')])]);
  fake.games = [game(titleA, 'Alpha'), game(titleB, 'Bravo')];
  fake.library = {
    profile: 'main',
    profiles: [{ id: 'main', name: 'Léo', rank: 0 }],
    games: [titleA, titleB].map((title_id) => ({
      system: 'switch',
      title_id,
      adapter: 'eden',
      format_family: 'synthetic',
      opens_game: true,
      playthroughs: [{ id: 'main', active: true, here: true, started: true }],
    })),
  };
  return fake;
}

async function start(fake: FakeTransport, user: UserEvent = userEvent.setup()): Promise<UserEvent> {
  render(<App transport={fake} lang="fr" />);
  await screen.findByTestId('who');
  await user.keyboard('{Enter}');
  await screen.findByTestId('shelf');
  return user;
}

const chosen = () => document.querySelector('.shelf__cart[aria-current="true"]');
const outcome = () => screen.queryByTestId('play-outcome')?.getAttribute('data-outcome');

beforeEach(() => localStorage.clear());

describe('"Play"', () => {
  it('lets the emulator come in front before the Daemon opens it, then leaves it the place', async () => {
    const fake = twoGames();
    const open = fake.onOpenGame;
    fake.onOpenGame = async (body) => {
      expect(fake.plays).toEqual(['coming']);
      return open(body);
    };
    const user = await start(fake);
    await user.click(screen.getByRole('button', { name: 'Bravo' }));
    await user.click(screen.getByTestId('play'));
    await waitFor(() => expect(fake.plays).toEqual(['coming', [gameB, true]]));
    expect(outcome()).toBe('opened_game');
  });

  it('leaves the window where it is when nothing opened', async () => {
    for (const refused of ['emulator_open', 'offline', 'not_sent', 'conflict', 'no_program', 'failed'] as const) {
      const fake = twoGames();
      fake.onOpenGame = async () => ({ outcome: refused, emulator: 'Eden' });
      const user = userEvent.setup();
      const { unmount } = render(<App transport={fake} lang="fr" />);
      await screen.findByTestId('who');
      await user.keyboard('{Enter}');
      await user.click(await screen.findByTestId('play'));
      await waitFor(() => expect(outcome()).toBe(refused));
      expect(fake.plays).toEqual(['coming']);
      unmount();
    }
  });

  it('says it simply when the emulator does not come, and "Play" stays', async () => {
    const fake = twoGames();
    const shows = deferred<boolean>();
    fake.onGameOpened = () => shows.promise;
    const user = await start(fake);
    await user.click(screen.getByTestId('play'));
    await waitFor(() => expect(outcome()).toBe('opened_game'));
    await act(async () => shows.resolve(false));
    expect(outcome()).toBe('not_seen');
    expect(screen.getByRole('alert')).toHaveTextContent(t('desktop.play.not_seen', { emulator: 'Eden' }));
    expect(screen.getByTestId('play')).toHaveTextContent(t('desktop.play.play'));
  });

  it('says nothing of an old press', async () => {
    const fake = twoGames();
    const first = deferred<boolean>();
    fake.onGameOpened = () => first.promise;
    const user = await start(fake);
    await user.click(screen.getByTestId('play'));
    await waitFor(() => expect(fake.plays).toHaveLength(2));
    fake.onGameOpened = async () => true;
    await user.click(screen.getByTestId('play'));
    await waitFor(() => expect(fake.plays).toHaveLength(4));
    await act(async () => first.resolve(false));
    expect(outcome()).toBe('opened_game');
  });
});

describe('the end of the game', () => {
  it('opens a new window on that game, with the focus, without asking who plays', async () => {
    const fake = twoGames();
    render(<App transport={fake} lang="fr" after={gameB} />);
    await waitFor(() => expect(chosen()).toHaveFocus());
    expect(chosen()).toHaveAttribute('data-game', gameB);
    expect(screen.queryByTestId('who')).toBeNull();
    // "Play" is as near as ever.
    await userEvent.setup().keyboard('{Enter}');
    expect(screen.getByTestId('play')).toHaveFocus();
  });

  it('brings the window that is still there back on that game, without what was said before', async () => {
    const fake = twoGames();
    const user = await start(fake);
    await user.click(screen.getByRole('button', { name: 'Bravo' }));
    await user.click(screen.getByTestId('play'));
    await waitFor(() => expect(outcome()).toBe('opened_game'));
    await user.click(screen.getByTestId('tab-settings'));
    const reads = fake.callsTo('GET', '/v1/status').length;
    act(() => fake.emitGameOver(gameB));
    await waitFor(() => expect(chosen()).toHaveFocus());
    expect(chosen()).toHaveAttribute('data-game', gameB);
    expect(outcome()).toBeUndefined();
    expect(screen.queryByTestId('who')).toBeNull();
    // The save is read again at once.
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(reads));
  });

  it('still asks who plays when the player opens the window', async () => {
    render(<App transport={twoGames()} lang="fr" after={null} />);
    expect(await screen.findByTestId('who')).toBeInTheDocument();
  });
});

describe('the setting', () => {
  it('is on at first, and the shell gets what the player chose', async () => {
    const fake = twoGames();
    const user = await start(fake);
    await user.click(screen.getByTestId('tab-settings'));
    // Where there is no mark over the game (Mac, Linux), it is alone.
    const section = await screen.findByTestId('settings-ingame');
    expect(section.querySelectorAll('input, select')).toHaveLength(1);
    expect(screen.getByRole('checkbox', { name: t('desktop.ingame.back') })).toBeChecked();
    await user.click(screen.getByTestId('settings-back'));
    expect(readBack()).toBe(false);
    await user.click(screen.getByRole('button', { name: t('desktop.tab.games') }));
    await user.click(await screen.findByTestId('play'));
    await waitFor(() => expect(fake.plays.at(-1)).toEqual([gameA, false]));
  });

  it('is kept, and a damaged one is as at first', () => {
    keepBack(false);
    expect(readBack()).toBe(false);
    keepBack(true);
    expect(readBack()).toBe(true);
    localStorage.setItem(backKey, 'other');
    expect(readBack()).toBe(true);
  });

  it('has its words in each language, without a long dash', () => {
    for (const lang of languages) {
      for (const key of ['desktop.ingame.back', 'desktop.play.not_seen']) {
        expect(catalog[lang][key]).toBeTruthy();
        expect(catalog[lang][key]).not.toMatch(/[\u2013\u2014]/);
      }
    }
  });
});
