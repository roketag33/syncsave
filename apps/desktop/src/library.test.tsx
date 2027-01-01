// The playthroughs of a game and the profiles of the account (AD-25): shown
// only once there is a second one, changed one at a time, by the Daemon.
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { LibraryPlaythrough, LibraryResult } from './api/client';
import { LocalApiError } from './api/transport';
import { App } from './App';
import { createTranslator } from './i18n';
import { FakeTransport, binding, conflictEntry, conflictVersion, deferred, game, save, statusOf, titleA, versionA, versionB } from './test/fixtures';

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

function start(lib: LibraryResult): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
  fake.games = [game(titleA, 'Synthetic Quest')];
  fake.library = lib;
  render(<App transport={fake} lang="fr" />);
  return fake;
}

async function openGame(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Synthetic Quest' }));
  return screen.findByTestId('playthroughs');
}

describe('playthroughs', () => {
  it('says nothing about playthroughs while a game has one, but how to start another', async () => {
    const user = userEvent.setup();
    const fake = start(one);
    const section = await openGame(user);
    expect(within(section).queryByTestId('playthrough')).toBeNull();
    expect(screen.queryByText(t('desktop.playthroughs.title'))).toBeNull();
    expect(screen.queryByTestId('profile-picker')).toBeNull();
    fake.onLibrary = async () => two;
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.add') }));
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.from_zero') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/library/playthroughs').map((c) => c.options.body)).toEqual([
        { adapter: 'eden', title_id: titleA, name: t('desktop.playthroughs.next', { n: 2 }), use: true },
      ]),
    );
    const cards = await within(section).findAllByTestId('playthrough');
    expect(cards.map((c) => c.dataset.id)).toEqual(['main', second]);
    expect(cards[1]).toHaveTextContent(t('desktop.playthroughs.active'));
    expect(within(cards[1] as HTMLElement).queryByRole('button', { name: t('desktop.playthroughs.use') })).toBeNull();
    expect(await screen.findByText(t('desktop.playthroughs.opened', { name: t('desktop.playthroughs.next', { n: 2 }) }))).toBeInTheDocument();
  });

  it('goes back to another playthrough, one change at a time, and copies the current one', async () => {
    const user = userEvent.setup();
    const fake = start(two);
    const section = await openGame(user);
    const answer = deferred<LibraryResult>();
    fake.onLibrary = () => answer.promise;
    const back = within(section).getByRole('button', { name: t('desktop.playthroughs.use') });
    await user.click(back);
    await user.click(back);
    expect(fake.callsTo('POST', '/v1/library/playthroughs').map((c) => c.options.body)).toEqual([
      { adapter: 'eden', title_id: titleA, id: 'main', use: true },
    ]);
    expect(within(section).getByRole('status')).toHaveTextContent(t('desktop.playthroughs.busy'));
    answer.resolve(library([playthrough('main', { active: true }), playthrough(second, { name: 'Deuxième', here: true })]));
    // The emulator still runs: the folder follows when it closes.
    expect(await within(section).findByText(t('desktop.playthroughs.waiting'))).toBeInTheDocument();
    fake.onLibrary = async () => two;
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.add') }));
    await user.type(within(section).getByLabelText(t('desktop.playthroughs.name_label')), ' Sans mourir ');
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.from_copy') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/library/playthroughs')[1]?.options.body).toEqual({
        adapter: 'eden',
        title_id: titleA,
        name: 'Sans mourir',
        use: true,
        copy: true,
      }),
    );
  });

  it('starts no playthrough on a memory card, which holds several games', async () => {
    const user = userEvent.setup();
    const fake = start({ ...one, games: one.games.map((g) => ({ ...g, shared: true })) });
    await user.click(await screen.findByRole('button', { name: 'Synthetic Quest' }));
    await waitFor(() => expect(fake.callsTo('GET', '/v1/library').length).toBeGreaterThan(0));
    await screen.findByText(t('desktop.history.title'));
    expect(screen.queryByTestId('playthroughs')).toBeNull();
  });

  it('renames a playthrough', async () => {
    const user = userEvent.setup();
    const fake = start(two);
    const section = await openGame(user);
    const first = within(section).getAllByTestId('playthrough')[0] as HTMLElement;
    await user.click(within(first).getByRole('button', { name: t('desktop.devices.rename') }));
    await user.type(within(first).getByLabelText(t('desktop.playthroughs.rename_label')), 'Calme{Enter}');
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/library/playthroughs').map((c) => c.options.body)).toEqual([
        { adapter: 'eden', title_id: titleA, id: 'main', name: 'Calme' },
      ]),
    );
    await waitFor(() => expect(within(first).queryByRole('textbox')).toBeNull());
  });

  it('tells why a change failed, in place, and that nothing is lost', async () => {
    const user = userEvent.setup();
    const fake = start(two);
    const section = await openGame(user);
    fake.onLibrary = async () => {
      throw new LocalApiError(503, 'service_unreachable');
    };
    await user.click(within(section).getByRole('button', { name: t('desktop.playthroughs.use') }));
    expect(await within(section).findByTestId('playthrough-error')).toHaveTextContent(t('desktop.library.error.service_unreachable'));
  });

  it('shows the current playthrough beside the name of a game that has several', async () => {
    start(two);
    expect(await screen.findByText('Deuxième')).toBeInTheDocument();
  });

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

describe('profiles', () => {
  it('adds a profile from the Settings, then asks who is playing in the header', async () => {
    const user = userEvent.setup();
    const fake = start(one);
    await user.click(await screen.findByTestId('tab-settings'));
    const section = await screen.findByTestId('settings-profiles');
    expect(within(section).queryByTestId('profile')).toBeNull();
    fake.onLibrary = async (path) => ({
      ...one,
      profile: path === '/v1/library/profile' ? second : 'main',
      profiles: [{ id: 'main', rank: 0 }, { id: second, name: 'Zoé', rank: 1 }],
    });
    await user.click(within(section).getByRole('button', { name: t('desktop.profiles.add') }));
    await user.type(within(section).getByLabelText(t('desktop.profiles.name_label')), 'Zoé{Enter}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/library/profiles').map((c) => c.options.body)).toEqual([{ name: 'Zoé' }]));
    const picker = within(await screen.findByTestId('profile-picker')).getByRole('combobox');
    expect(picker).toHaveValue('main');
    await user.selectOptions(picker, 'Zoé');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/library/profile').map((c) => c.options.body)).toEqual([{ id: second }]));
    await waitFor(() => expect(picker).toHaveValue(second));
    expect(await screen.findByText(t('desktop.profiles.opened', { name: 'Zoé' }))).toBeInTheDocument();
  });

  it('names the main profile', async () => {
    const user = userEvent.setup();
    const fake = start({ ...one, profiles: [{ id: 'main', rank: 0 }, { id: second, name: 'Zoé', rank: 1 }] });
    await user.click(await screen.findByTestId('tab-settings'));
    const rows = await screen.findAllByTestId('profile');
    await user.click(within(rows[0] as HTMLElement).getByRole('button', { name: t('desktop.devices.rename') }));
    await user.type(screen.getByLabelText(t('desktop.profiles.name_label')), 'Alex');
    await user.click(screen.getByRole('button', { name: t('desktop.devices.save') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/library/profiles').map((c) => c.options.body)).toEqual([{ id: 'main', name: 'Alex' }]));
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
    const fake = start(one);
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
