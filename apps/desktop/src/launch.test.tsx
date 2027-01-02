// Component tests of the games held by syncsave run until the player
// chooses (story 4.3, E04-REQ-103 to E04-REQ-105, INV-18), against an
// in-memory Daemon. Every Version, Device and launch is synthetic.
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import { createTranslator } from './i18n';
import {
  binding,
  conflictEntry,
  conflictIdA,
  conflictVersion,
  FakeTransport,
  save,
  statusOf,
  titleA,
  titleB,
  versionA,
  versionB,
  waitingLaunch,
} from './test/fixtures';

const t = createTranslator('fr');
const slow = { timeout: 4_000 };
const launchA = '0123456789abcdef0123456789abcdef';
const versions = [
  conflictVersion({ version_id: versionB, device_name: 'Synthetic Deck' }),
  conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden', device_name: 'Synthetic PC' }),
];

/** A Daemon with a Conflict on titleA and a game started by syncsave run that waits for it. */
function launchFake(): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
  fake.conflicts = { conflicts: [conflictEntry(titleA, versions)], offline: false };
  fake.launches = [waitingLaunch(launchA, titleA)];
  return fake;
}

function start(fake: FakeTransport) {
  return render(<App transport={fake} lang="fr" />);
}

async function repoll() {
  await act(async () => {
    document.dispatchEvent(new Event('visibilitychange'));
  });
}

describe('a game waits for the choice (E04-REQ-103)', () => {
  it('shows the window once and opens the dialog of the Conflict without a click', async () => {
    const fake = launchFake();
    start(fake);
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent(t('conflict.title', { game: t('desktop.games.unnamed', { title_id: titleA }) }));
    expect(fake.windowShown).toBe(1);
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThanOrEqual(2));
    expect(fake.windowShown).toBe(1);
    expect(screen.getAllByRole('dialog')).toHaveLength(1);
  });

  it('lets the game start with "Later": the Conflict stays open and the dialog does not come back (INV-18)', async () => {
    const user = userEvent.setup();
    const fake = launchFake();
    // The Daemon releases the launch when the Conflict is postponed.
    fake.onLater = async () => {
      fake.launches = [];
      return { conflicts: [] };
    };
    start(fake);
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/postponements')[0]?.options.body).toEqual({ ref: conflictIdA });
    expect(screen.queryByRole('dialog')).toBeNull();
    // The launches are read again (the app may already have done it after
    // the postponement): the dialog still does not come back.
    const after = fake.callsTo('GET', '/v1/launches').length;
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThan(after));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
    expect(fake.callsTo('POST', '/v1/launches/release')).toHaveLength(0);
    expect(await screen.findByTestId('banner-conflicts')).toBeInTheDocument();
  });

  it('treats Escape as "Later"', async () => {
    const user = userEvent.setup();
    const fake = launchFake();
    start(fake);
    await screen.findByRole('dialog');
    await user.keyboard('{Escape}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1));
    expect(screen.queryByRole('dialog')).toBeNull();
    await repoll();
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('keeps the chosen Version through the Daemon, then reads the launches again', async () => {
    const user = userEvent.setup();
    const fake = launchFake();
    fake.onResolve = async (body) => {
      fake.launches = [];
      fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
      fake.conflicts = { conflicts: [], offline: false };
      const version = (body as { version: string }).version;
      return { key: conflictEntry(titleA, []).key, conflict_id: conflictIdA, chosen: version, head: version, sync: { items: [] } };
    };
    start(fake);
    const dialog = await screen.findByRole('dialog');
    const before = fake.callsTo('GET', '/v1/launches').length;
    await user.click(within(dialog).getByRole('radio', { name: t('conflict.from_device', { device: 'Synthetic Deck' }) }));
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(fake.callsTo('POST', '/v1/resolutions').map((c) => c.options.body)).toEqual([{ version: versionB }]);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThan(before));
    expect(fake.callsTo('POST', '/v1/launches/release')).toHaveLength(0);
  });

  it('opens nothing over a dialog already open, and opens the launch once it closes', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, versions), conflictEntry(titleB, versions)], offline: false };
    start(fake);
    const banner = await screen.findByTestId('banner-conflicts');
    await user.click(within(banner).getByRole('button', { name: t('desktop.action.view_conflicts') }));
    const [, second] = await screen.findAllByTestId('conflict-entry');
    await user.click(within(second as HTMLElement).getByRole('button', { name: t('desktop.action.decide') }));
    const dialog = await screen.findByRole('dialog');
    const titleOfB = t('conflict.title', { game: t('desktop.games.unnamed', { title_id: titleB }) });
    expect(dialog).toHaveTextContent(titleOfB);

    fake.launches = [waitingLaunch(launchA, titleA)];
    await repoll();
    await waitFor(() => expect(fake.windowShown).toBe(1));
    expect(screen.getAllByRole('dialog')).toHaveLength(1);
    expect(screen.getByRole('dialog')).toHaveTextContent(titleOfB);

    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    const next = await screen.findByRole('dialog', {}, slow);
    expect(next).toHaveTextContent(t('conflict.title', { game: t('desktop.games.unnamed', { title_id: titleA }) }));
  });
});

describe('a game that cannot wait (E04-REQ-105)', () => {
  it('releases a launch whose Conflict is not in the list read without error', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    fake.conflicts = { conflicts: [], offline: false };
    fake.launches = [waitingLaunch(launchA, titleA)];
    start(fake);
    await waitFor(() => expect(fake.callsTo('POST', '/v1/launches/release')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/launches/release')[0]?.options.body).toEqual({ launch_id: launchA });
    // The key missing from the list read the Conflicts again before the release.
    expect(fake.callsTo('GET', '/v1/conflicts').length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('releases nothing while the Conflicts cannot be read', async () => {
    const fake = launchFake();
    fake.conflictsFailure = new LocalApiError(502, 'service_unreachable');
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThanOrEqual(1));
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts').length).toBeGreaterThanOrEqual(1));
    expect(fake.callsTo('POST', '/v1/launches/release')).toHaveLength(0);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('says nothing when the Daemon does not know the launches (404 of an older Daemon)', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    fake.conflicts = { conflicts: [], offline: false };
    fake.launchesFailure = new LocalApiError(404, 'not_found');
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThanOrEqual(1));
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/launches').length).toBeGreaterThanOrEqual(2));
    expect(screen.queryByTestId('toast')).toBeNull();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.windowShown).toBe(0);
  });

  it('reads the launches after the status, the games and the Conflicts, one request at a time', async () => {
    const fake = launchFake();
    let inFlight = 0;
    let most = 0;
    const call = fake.call.bind(fake);
    fake.call = async (method, path, options) => {
      inFlight++;
      most = Math.max(most, inFlight);
      try {
        await new Promise((resolve) => setTimeout(resolve, 5));
        return await call(method, path, options);
      } finally {
        inFlight--;
      }
    };
    start(fake);
    await screen.findByRole('dialog', {}, slow);
    expect(fake.calls.filter((c) => c.path !== '/v1/setup').slice(0, 5).map((c) => c.path)).toEqual(['/v1/status', '/v1/games', '/v1/library', '/v1/conflicts', '/v1/launches']);
    expect(most).toBe(1);
  });
});
