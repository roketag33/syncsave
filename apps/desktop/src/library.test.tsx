// Who plays, their games, the saves of each game (AD-25): in this order, and
// changed one at a time, by the Daemon.
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { LibraryPlaythrough, LibraryResult, SaveKey } from './api/client';
import { LocalApiError } from './api/transport';
import { App } from './App';
import { createTranslator } from './i18n';
import { FakeTransport, binding, conflictEntry, conflictVersion, deferred, game, save, setupState, statusOf, titleA, versionA, versionB } from './test/fixtures';

const t = createTranslator('fr');
const second = 'abcd2345';

function playthrough(id: string, extra: Partial<LibraryPlaythrough> = {}): LibraryPlaythrough {
  return { id, active: false, here: false, started: true, ...extra };
}

function library(playthroughs: LibraryPlaythrough[], extra: Partial<LibraryResult> = {}): LibraryResult {
  return {
    profile: 'main',
    profiles: [{ id: 'main', rank: 0 }],
    games: [{ system: 'switch', title_id: titleA, adapter: 'eden', format_family: 'switch-save-fs', playthroughs }],
    ...extra,
  };
}

const one = library([playthrough('main', { active: true, here: true })]);
const two = library([playthrough('main'), playthrough(second, { name: 'Deuxième', active: true, here: true, started: false })]);

const putSave = '/v1/library/playthroughs';
const putPlayer = '/v1/library/profiles';
const usePlayer = '/v1/library/profile';
const bodies = (fake: FakeTransport, path: string) => fake.callsTo('POST', path).map((c) => c.options.body);

function fakeWith(lib: LibraryResult | null): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
  fake.games = [game(titleA, 'Synthetic Quest')];
  fake.library = lib;
  return fake;
}

/** The window on the games of the player who already plays. */
async function start(lib: LibraryResult, user = userEvent.setup()): Promise<FakeTransport> {
  const fake = fakeWith(lib);
  render(<App transport={fake} lang="fr" />);
  await screen.findByTestId('who');
  await user.keyboard('{Enter}');
  await screen.findByTestId('change-player');
  return fake;
}

async function openGame(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Synthetic Quest' }));
  return screen.findByTestId('playthroughs');
}

const choose = (name: string) => t('desktop.playthroughs.use_label', { name });

describe('the saves of a game', () => {
  it('shows the one the game opens, and the way to start another, even with a single save', async () => {
    const user = userEvent.setup();
    await start(one, user);
    const section = await openGame(user);
    expect(screen.getByRole('heading', { name: 'Quelle sauvegarde ?' })).toBeInTheDocument();
    const only = within(section).getByTestId('playthrough');
    expect(only).toHaveTextContent('Sauvegarde 1');
    expect(only).toHaveTextContent('Le jeu ouvre celle-ci');
    expect(within(only).queryByRole('button', { name: choose('Sauvegarde 1') })).toBeNull();
    expect(within(section).getByRole('button', { name: 'Nouvelle sauvegarde' })).toBeInTheDocument();
  });

  it('says when and where each one was made, and that one is not started', async () => {
    const user = userEvent.setup();
    const at = new Date();
    at.setHours(0, 5, 0, 0);
    const saves = [
      playthrough('main', { name: 'Sans mourir', active: true, here: true, last_saved_at: at.toISOString(), last_device_name: 'Retroid' }),
      playthrough(second, { name: 'Ailleurs', last_saved_at: '2020-12-03T12:00:00Z', last_device_name: 'PC', last_on_this_device: true }),
      playthrough('efgh2345', { name: 'Avec les enfants', started: false }),
    ];
    const fake = await start(library(saves), user);
    const row = within(screen.getByTestId('game-row'));
    expect(row.getByText('3 sauvegardes')).toBeInTheDocument();
    expect(row.getByTestId('current-save')).toHaveTextContent(/Sans mourir.*0\sh\s05, sur Retroid/);
    const section = await openGame(user);
    const slots = within(section).getAllByTestId('playthrough');
    expect(slots[0]).toHaveTextContent("aujourd\u2019hui, 0 h 05, sur Retroid");
    expect(slots[1]).toHaveTextContent(/3 décembre 2020, .* sur cet appareil/);
    expect(slots[2]).toHaveTextContent('Pas encore commencée');
    // Looking around changed nothing.
    expect(fake.calls.filter((c) => c.method === 'POST')).toEqual([]);
  });

  it('opens another one, with one change for two quick presses', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    const section = await openGame(user);
    const answer = deferred<LibraryResult>();
    fake.onLibrary = () => answer.promise;
    await user.dblClick(within(section).getByRole('button', { name: choose('Sauvegarde 1') }));
    expect(bodies(fake, putSave)).toEqual([{ adapter: 'eden', title_id: titleA, id: 'main', use: true }]);
    expect(within(section).getByText(t('desktop.playthroughs.busy'))).toBeInTheDocument();
    answer.resolve(library([playthrough('main', { active: true, here: true }), playthrough(second, { name: 'Deuxième' })]));
    expect(await screen.findByText(t('desktop.playthroughs.opened', { name: 'Sauvegarde 1' }))).toBeInTheDocument();
    // Its button is gone: the focus is on the title, not lost.
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Quelle sauvegarde ?' })).toHaveFocus());
  });

  it('says that the change waits for the emulator to be closed', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    const section = await openGame(user);
    const waits = library([playthrough('main', { active: true }), playthrough(second, { name: 'Deuxième', here: true })]);
    fake.onLibrary = async () => {
      fake.status = statusOf([save(titleA, [binding('eden', 'behind', { cause: 'emulator_running' })])]);
      return waits;
    };
    await user.click(within(section).getByRole('button', { name: choose('Sauvegarde 1') }));
    expect(await within(section).findByText('Fermez Eden : le jeu ouvrira celle-ci ensuite.')).toBeInTheDocument();
    expect(screen.queryByText(t('desktop.playthroughs.opened', { name: 'Sauvegarde 1' }))).toBeNull();
  });

  it('says that the change waits for the network', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    const section = await openGame(user);
    fake.onLibrary = async () => {
      fake.status = { ...statusOf([save(titleA, [binding('eden', 'behind', { cause: 'playthrough_waiting' })])]), offline: true };
      return library([playthrough('main', { active: true }), playthrough(second, { name: 'Deuxième', here: true })]);
    };
    await user.click(within(section).getByRole('button', { name: choose('Sauvegarde 1') }));
    expect(await within(section).findByText(t('desktop.playthroughs.waiting_offline'))).toBeInTheDocument();
  });

  it('shares the save of a memory card, which holds several games', async () => {
    const user = userEvent.setup();
    await start({ ...one, games: one.games.map((g) => ({ ...g, shared: true })) }, user);
    const section = await openGame(user);
    expect(within(section).getByText(t('desktop.playthroughs.shared'))).toBeInTheDocument();
    expect(within(section).queryByRole('button', { name: t('desktop.playthroughs.add') })).toBeNull();
  });

  it('offers no twenty-first save', async () => {
    const user = userEvent.setup();
    const all = Array.from({ length: 20 }, (_, i) => playthrough(i === 0 ? 'main' : `aaaaaa${'abcdefghijklmnopqrst'[i]}a`, { name: `N${i}`, active: i === 0, here: i === 0 }));
    await start(library(all), user);
    const section = await openGame(user);
    expect(within(section).getAllByTestId('playthrough')).toHaveLength(20);
    expect(within(section).queryByRole('button', { name: t('desktop.playthroughs.add') })).toBeNull();
    expect(within(section).getByText(t('desktop.library.error.too_many_playthroughs'))).toBeInTheDocument();
  });

  it('renames a save, never with an empty name', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    const section = await openGame(user);
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.rename_button', { name: 'Sauvegarde 1' }) }));
    expect(within(section).getByRole('button', { name: t('desktop.devices.save') })).toBeDisabled();
    await user.type(within(section).getByLabelText(t('desktop.playthroughs.rename_label')), 'Calme{Enter}');
    await waitFor(() => expect(bodies(fake, putSave)).toEqual([{ adapter: 'eden', title_id: titleA, id: 'main', name: 'Calme' }]));
    await waitFor(() => expect(within(section).queryByRole('textbox')).toBeNull());
  });

  it('tells why a change failed, in place, and that nothing is lost', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    const section = await openGame(user);
    fake.onLibrary = async () => {
      throw new LocalApiError(503, 'service_unreachable');
    };
    await user.click(within(section).getByRole('button', { name: choose('Sauvegarde 1') }));
    expect(await within(section).findByTestId('playthrough-error')).toHaveTextContent(t('desktop.library.error.service_unreachable'));
  });

  it('keeps the versions under a link, read only when it opens', async () => {
    const user = userEvent.setup();
    const fake = await start(two, user);
    await openGame(user);
    expect(fake.callsTo('GET', '/v1/history')).toEqual([]);
    const link = screen.getByRole('button', { name: 'Revenir en arrière dans « Deuxième »' });
    expect(link).toHaveAttribute('aria-expanded', 'false');
    await user.click(link);
    expect(await screen.findByTestId('history')).toBeInTheDocument();
    expect(fake.callsTo('GET', '/v1/history')).toHaveLength(1);
  });
});

describe('a new save', () => {
  async function openNew(lib: LibraryResult) {
    const user = userEvent.setup();
    const fake = await start(lib, user);
    const section = await openGame(user);
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.add') }));
    return { user, fake, form: within(await screen.findByTestId('playthrough-new')) };
  }

  it('asks for the name first, and is not created without one', async () => {
    const { user, fake, form } = await openNew(one);
    const name = form.getByLabelText('Quel nom lui donner ?');
    const create = form.getByRole('button', { name: 'Créer' });
    expect(name).toHaveFocus();
    expect(create).toBeDisabled();
    await user.type(name, '   {Enter}');
    expect(create).toBeDisabled();
    expect(bodies(fake, putSave)).toEqual([]);
    fake.onLibrary = async () => two;
    await user.type(name, 'Deuxième');
    expect(form.getByText('« Sauvegarde 1 » est gardée : vous y revenez quand vous voulez.')).toBeInTheDocument();
    await user.dblClick(create);
    expect(bodies(fake, putSave)).toEqual([{ adapter: 'eden', title_id: titleA, name: 'Deuxième', use: true }]);
    // Back on the saves, with the new one.
    const slots = await screen.findAllByTestId('playthrough');
    expect(slots[1]).toHaveTextContent('Deuxième');
    expect(slots[1]).toHaveTextContent('Le jeu ouvre celle-ci');
  });

  it('starts as the current one when the player says so, and keeps the name after a refusal', async () => {
    const { user, fake, form } = await openNew(one);
    await user.type(form.getByLabelText('Quel nom lui donner ?'), ' Essai ');
    expect(form.getByRole('radio', { name: /Depuis le début/ })).toBeChecked();
    await user.click(form.getByRole('radio', { name: /Comme « Sauvegarde 1 »/ }));
    fake.onLibrary = async () => {
      throw new LocalApiError(409, 'emulator_open');
    };
    await user.click(form.getByRole('button', { name: 'Créer' }));
    expect(await form.findByTestId('playthrough-error')).toHaveTextContent(t('desktop.library.error.emulator_open'));
    expect(form.getByLabelText('Quel nom lui donner ?')).toHaveValue(' Essai ');
    expect(bodies(fake, putSave)).toEqual([{ adapter: 'eden', title_id: titleA, name: 'Essai', use: true, copy: true }]);
  });

  it('comes back to the saves without creating anything', async () => {
    const { user, fake } = await openNew(one);
    await user.click(screen.getByRole('button', { name: t('desktop.action.back') }));
    expect(await screen.findByTestId('playthroughs')).toBeInTheDocument();
    expect(bodies(fake, putSave)).toEqual([]);
  });
});

describe('a conflict', () => {
  it('keeps both sides of a conflict when the player asks for it', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.games = [game(titleA, 'Synthetic Quest')];
    fake.conflicts = {
      conflicts: [
        conflictEntry(titleA, [conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden' }), conflictVersion({ version_id: versionB })]),
      ],
      offline: false,
    };
    render(<App transport={fake} lang="fr" />);
    await user.click(await screen.findByRole('button', { name: t('desktop.action.view_conflicts') }));
    await user.click(await screen.findByRole('button', { name: t('desktop.action.decide') }));
    const dialog = await screen.findByRole('dialog');
    const both = within(dialog).getByRole('button', { name: t('desktop.conflict.keep_both') });
    expect(both).toBeDisabled();
    await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
    await user.click(both);
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/resolutions').map((c) => c.options.body)).toEqual([{ version: versionB, keep_both: true }]),
    );
    expect(await screen.findByText(t('desktop.conflict.kept_both'))).toBeInTheDocument();
  });
});

describe("who's playing", () => {
  const zoe = { id: second, name: 'Zoé', rank: 1 };
  const family = { ...one, profiles: [{ id: 'main', name: 'Léo', rank: 0 }, zoe] };
  const open = (fake: FakeTransport, extra: { background?: boolean } = {}) => render(<App transport={fake} lang="fr" {...extra} />);
  const player = (name: string) => screen.getByRole('button', { name });

  it('opens first even with a single player without a name: Enter is enough and changes nothing', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(one);
    fake.status = { ...fake.status, offline: true };
    open(fake);
    expect(await screen.findByRole('heading', { name: 'Qui joue ?' })).toBeInTheDocument();
    expect(player('Joueur 1')).toHaveFocus();
    expect(player('Nouveau joueur')).toBeInTheDocument();
    expect(screen.queryByTestId('game-row')).toBeNull();
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('heading', { name: 'Les jeux de Joueur 1' })).toBeInTheDocument();
    expect(fake.calls.filter((c) => c.method === 'POST')).toEqual([]);
  });

  it('gives a name to the first player, who keeps the focus', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(one);
    fake.onLibrary = async () => ({ ...one, profiles: [{ id: 'main', name: 'Ana', rank: 0 }] });
    open(fake);
    await user.click(await screen.findByRole('button', { name: 'Donner un nom' }));
    expect(screen.getByRole('textbox', { name: "Comment s'appelle ce joueur ?" })).toHaveFocus();
    expect(screen.getByRole('button', { name: t('desktop.devices.save') })).toBeDisabled();
    await user.keyboard('Ana{Enter}');
    await waitFor(() => expect(player('Ana')).toHaveFocus());
    expect(bodies(fake, putPlayer)).toEqual([{ id: 'main', name: 'Ana' }]);
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('heading', { name: "Les jeux d'Ana" })).toBeInTheDocument();
    expect(bodies(fake, usePlayer)).toEqual([]);
  });

  it('adds a player, who plays only once chosen', async () => {
    const user = userEvent.setup();
    const fake = fakeWith({ ...one, profiles: [{ id: 'main', name: 'Léo', rank: 0 }] });
    fake.onLibrary = async (path) => ({ ...family, profile: path === usePlayer ? second : 'main' });
    open(fake);
    await user.click(await screen.findByRole('button', { name: 'Nouveau joueur' }));
    await user.keyboard('Zoé{Enter}');
    await waitFor(() => expect(player('Zoé')).toHaveFocus());
    expect(bodies(fake, putPlayer)).toEqual([{ name: 'Zoé' }]);
    expect(bodies(fake, usePlayer)).toEqual([]);
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('heading', { name: 'Les jeux de Zoé' })).toBeInTheDocument();
    expect(bodies(fake, usePlayer)).toEqual([{ id: second }]);
  });

  it('takes one change for two quick presses, and says why it failed', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(family);
    const answer = deferred<LibraryResult>();
    fake.onLibrary = () => answer.promise;
    open(fake);
    await screen.findByTestId('who');
    await user.dblClick(player('Zoé'));
    expect(screen.getByText('Un instant, Zoé…')).toBeInTheDocument();
    await user.click(player('Léo'));
    expect(bodies(fake, usePlayer)).toEqual([{ id: second }]);
    answer.reject(new LocalApiError(503, 'service_unreachable'));
    expect(await screen.findByTestId('who-error')).toHaveTextContent(t('desktop.library.error.service_unreachable'));
    expect(screen.getByTestId('who')).toBeInTheDocument();
  });

  it('goes around the fire with the arrows, and leaves with Escape without a change', async () => {
    const user = userEvent.setup();
    const fake = fakeWith({ ...family, profile: second });
    open(fake);
    await waitFor(() => expect(player('Zoé')).toHaveFocus());
    await user.keyboard('{ArrowRight}');
    expect(player('Nouveau joueur')).toHaveFocus();
    await user.keyboard('{ArrowRight}');
    expect(player('Léo')).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(await screen.findByRole('heading', { name: 'Les jeux de Zoé' })).toBeInTheDocument();
    expect(bodies(fake, usePlayer)).toEqual([]);
  });

  it('comes back from the games, by the name at the top left', async () => {
    const user = userEvent.setup();
    await start(family, user);
    await user.click(screen.getByTestId('change-player'));
    await waitFor(() => expect(player('Léo')).toHaveFocus());
  });

  it('shows eight players, each with a cape of their own, and no ninth', async () => {
    const profiles = Array.from({ length: 8 }, (_, i) => ({ id: i === 0 ? 'main' : `aaaaaaa${'abcdefgh'[i]}`, name: `J${i}`, rank: i }));
    open(fakeWith({ ...one, profiles }));
    await screen.findByTestId('who');
    const shown = screen.getAllByTestId('player');
    expect(shown.map((p) => p.querySelector<HTMLElement>('.traveller')?.dataset.cape)).toEqual(['0', '1', '2', '3', '4', '5', '6', '7']);
    expect(screen.queryByRole('button', { name: 'Nouveau joueur' })).toBeNull();
  });

  it('never stands before a conflict', async () => {
    const fake = fakeWith(family);
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    open(fake);
    expect(await screen.findByTestId('banner-conflicts')).toBeInTheDocument();
    expect(screen.queryByTestId('who')).toBeNull();
  });

  it('never stands before a game on hold', async () => {
    const fake = fakeWith(family);
    fake.conflicts = { conflicts: [conflictEntry(titleA, [conflictVersion({ version_id: versionA }), conflictVersion({ version_id: versionB })])], offline: false };
    fake.launches = [{ launch_id: 'aaaaaaaaaaaaaaaa', waiting: true, conflicts: [save(titleA, []).key as SaveKey] }];
    open(fake);
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.queryByTestId('who')).toBeNull();
  });

  it('waits for somebody to look at a window opened hidden', async () => {
    const fake = fakeWith(family);
    open(fake, { background: true });
    expect(await screen.findByTestId('game-row')).toBeInTheDocument();
    expect(screen.queryByTestId('who')).toBeNull();
    window.dispatchEvent(new Event('focus'));
    expect(await screen.findByTestId('who')).toBeInTheDocument();
  });

  it('never shows during the guided setup', async () => {
    const fake = fakeWith(family);
    fake.setup = setupState({ setup_pending: true });
    open(fake);
    expect(await screen.findByTestId('setup-progress')).toBeInTheDocument();
    expect(screen.queryByTestId('who')).toBeNull();
  });

  it('leaves the games alone with an older Daemon, which knows no player', async () => {
    open(fakeWith(null));
    expect(await screen.findByTestId('game-row')).toBeInTheDocument();
    expect(screen.queryByTestId('who')).toBeNull();
    expect(screen.queryByTestId('change-player')).toBeNull();
  });
});

describe('players in the Settings', () => {
  it('adds a player, then changes who plays here', async () => {
    const user = userEvent.setup();
    const fake = await start(one, user);
    await user.click(screen.getByTestId('tab-settings'));
    const section = await screen.findByTestId('settings-profiles');
    expect(within(section).queryByTestId('profile')).toBeNull();
    fake.onLibrary = async (path) => ({
      ...one,
      profile: path === usePlayer ? second : 'main',
      profiles: [{ id: 'main', rank: 0 }, { id: second, name: 'Zoé', rank: 1 }],
    });
    await user.click(within(section).getByRole('button', { name: t('desktop.profiles.add') }));
    await user.type(within(section).getByLabelText(t('desktop.profiles.name_label')), 'Zoé{Enter}');
    await waitFor(() => expect(bodies(fake, putPlayer)).toEqual([{ name: 'Zoé' }]));
    await user.click(await within(section).findByRole('button', { name: t('desktop.profiles.use') }));
    await waitFor(() => expect(bodies(fake, usePlayer)).toEqual([{ id: second }]));
    expect(await screen.findByText(t('desktop.profiles.opened', { name: 'Zoé' }))).toBeInTheDocument();
    expect(screen.getByTestId('change-player')).toHaveTextContent('Zoé');
  });

  it('names the main player', async () => {
    const user = userEvent.setup();
    const fake = await start({ ...one, profiles: [{ id: 'main', rank: 0 }, { id: second, name: 'Zoé', rank: 1 }] }, user);
    await user.click(screen.getByTestId('tab-settings'));
    const rows = await screen.findAllByTestId('profile');
    await user.click(within(rows[0] as HTMLElement).getByRole('button', { name: t('desktop.devices.rename') }));
    await user.type(screen.getByLabelText(t('desktop.profiles.name_label')), 'Alex');
    await user.click(screen.getByRole('button', { name: t('desktop.devices.save') }));
    await waitFor(() => expect(bodies(fake, putPlayer)).toEqual([{ id: 'main', name: 'Alex' }]));
  });
});

describe('a game that never ran on this device', () => {
  it('is no failure and no delay: the row says what to do', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'behind', { cause: 'game_not_launched' })])]);
    fake.games = [game(titleA, 'Synthetic Quest')];
    render(<App transport={fake} lang="fr" />);
    expect(await screen.findByText(t('desktop.games.not_launched'))).toBeInTheDocument();
    expect(screen.getByText(t('desktop.games.not_launched_body'))).toBeInTheDocument();
    expect(await screen.findByText(t('desktop.status.ok'))).toBeInTheDocument();
  });
});

describe('a save deleted from this device', () => {
  it('is no failure and no delay: the row says that the account keeps it', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'behind', { cause: 'save_removed' })])]);
    fake.games = [game(titleA, 'Synthetic Quest')];
    render(<App transport={fake} lang="fr" />);
    expect(await screen.findByText('Supprimée de cet appareil. Elle reste dans votre compte.')).toBeInTheDocument();
    expect(await screen.findByText(t('desktop.status.ok'))).toBeInTheDocument();
  });
});

describe('an emulator that was not found', () => {
  it('is shown by hand from the list of games, then its saves leave', async () => {
    const user = userEvent.setup();
    const fake = await start(one, user);
    await user.click(await screen.findByRole('button', { name: t('desktop.games.missing') }));
    const select = await screen.findByTestId('pick-emulator');
    await waitFor(() => expect(within(select).getByRole('option', { name: 'Cemu' })).toBeInTheDocument());
    await user.selectOptions(select, 'cemu');
    fake.pickedFolder = '/synthetic/Cemu';
    const cemu = { adapter: 'cemu', display_name: 'Cemu', method: 'manual' as const, root: '/synthetic/Cemu/portable', profiles: ['device'], profile: 'device' };
    // The wrong folder says so, and stays there to choose another one.
    fake.onLink = async () => ({ emulators: [cemu], saves: [], profile_choices: [] });
    await user.click(screen.getByRole('button', { name: t('desktop.setup.pick_folder') }));
    expect(await screen.findByTestId('link-error')).toHaveTextContent(t('desktop.setup.error.no_save'));
    fake.onLink = async () => ({
      emulators: [cemu],
      saves: [{ key: { system: 'wiiu', title_id: '101C9400', format_family: 'wiiu-savedata', slot: 'save' }, bindings: [{ adapter: 'cemu', profile_id: 'device', base_version_id: null }] }],
      profile_choices: [],
    });
    await user.click(screen.getByRole('button', { name: t('desktop.setup.pick_folder') }));
    await waitFor(() => expect(screen.queryByTestId('detection-picker')).toBeNull());
    expect(fake.callsTo('POST', '/v1/links').map((c) => c.options.body)).toEqual([
      { adapter: 'cemu', path: '/synthetic/Cemu' },
      { adapter: 'cemu', path: '/synthetic/Cemu' },
    ]);
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync').length).toBeGreaterThan(0));
  });
});
