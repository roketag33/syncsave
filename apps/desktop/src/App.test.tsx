// Component tests of the window against an in-memory Daemon: the Games list
// (E04-REQ-09, E04-REQ-10, E04-REQ-15, E04-REQ-16), Sync now (E04-REQ-11),
// Problems and toasts (E04-REQ-12 to E04-REQ-14, INV-9), the stopped
// Daemon (E04-REQ-05) and the keyboard (E04-REQ-20).
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import { createTranslator } from './i18n';
import { pills } from './model/games';
import { pollDelay, pollHiddenMs, pollMaxMs, pollVisibleMs } from './hooks/useDaemon';
import { allStates, binding, deferred, FakeTransport, game, keylessSave, save, statusOf, titleA, titleB } from './test/fixtures';

const t = createTranslator('fr');
const slow = { timeout: 4_000 };

function start(fake: FakeTransport) {
  return render(<App transport={fake} lang="fr" />);
}

/** Polls the status again now, as when the window comes back to the front. */
async function repoll() {
  await act(async () => {
    document.dispatchEvent(new Event('visibilitychange'));
  });
}

async function rows() {
  return screen.findAllByTestId('game-row');
}

/** Moves the focus with Tab only until it reaches the element. */
async function tabTo(user: UserEvent, el: HTMLElement, max = 15) {
  for (let i = 0; i < max && document.activeElement !== el; i++) await user.tab();
  expect(el).toHaveFocus();
}

describe('Games window', () => {
  it('says how a save appears when there is none', async () => {
    const fake = new FakeTransport();
    start(fake);
    expect(await screen.findByTestId('games-empty')).toHaveTextContent(t('desktop.games.empty'));
    expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.status.empty'));
  });

  it('shows one row per game with its emulators, and a pill with an icon and a word for each of the seven states', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf(
      allStates.map((s, i) =>
        save(`01000000000${i}0000`, i === 0 ? [binding('eden', s), binding('lichii', s)] : [binding('eden', s)]),
      ),
    );
    start(fake);
    const list = await rows();
    expect(list).toHaveLength(allStates.length);
    expect(list.map((r) => r.dataset.state).sort()).toEqual([...allStates].sort());
    for (const row of list) {
      const state = row.dataset.state as keyof typeof pills;
      const pill = row.querySelector('.pill');
      expect(pill).not.toBeNull();
      expect(pill?.querySelector('svg')).not.toBeNull();
      expect(pill).toHaveTextContent(t(pills[state].labelKey));
    }
    const first = list.find((r) => r.textContent?.includes('Lichii'));
    expect(first).toHaveTextContent('Eden, Lichii');
    expect(first).toHaveTextContent(t('desktop.activity.none'));
  });

  it('lists the Bindings of an emulator no longer in the catalogue on a failed row', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([keylessSave([binding('gone', 'failed', { cause: 'unknown_adapter', display_name: undefined })])]);
    start(fake);
    const [row] = await rows();
    expect(row).toHaveAttribute('data-state', 'failed');
    expect(row).toHaveTextContent(t('desktop.games.unknown_emulator'));
  });

  it('stays usable offline: offline status, every game listed, no modal', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('lichii', 'local_changes')])], {
      offline: true,
    });
    start(fake);
    expect(await rows()).toHaveLength(2);
    expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.status.offline'));
    expect(screen.getByText(t('desktop.offline.hint'))).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByRole('button', { name: t('desktop.action.sync_now') })).toBeEnabled();
  });

  it('names the window and builds the notification menu from the catalogue', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    start(fake);
    await rows();
    expect(fake.titles.at(-1)).toBe(t('product.name'));
    await waitFor(() => expect(fake.trays.at(-1)?.icon).toBe('attention'));
    expect(fake.trays.at(-1)?.items.map((i) => i.id)).toEqual(['status', 'sync_now', 'open', 'conflicts', 'quit']);
    expect(screen.getByTestId('banner-conflicts')).toHaveTextContent(t('desktop.conflicts', { n: 1 }));
  });
});

describe('Sync now', () => {
  it('sends exactly one POST /v1/sync and shows Syncing… until it answers', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    const answer = deferred<unknown>();
    fake.onSync = () => answer.promise;
    start(fake);
    const [row] = await rows();
    expect(row).toHaveTextContent(t('state.to_upload'));

    const button = screen.getByRole('button', { name: t('desktop.action.sync_now') });
    await user.click(button);
    await waitFor(() => expect(screen.getByTestId('global-status')).toHaveTextContent(t('state.syncing')));
    expect(screen.getByTestId('global-status').querySelector('.glyph--spin')).not.toBeNull();
    // Inoperative but still focusable (E04-REQ-20).
    expect(button).toHaveAttribute('aria-disabled', 'true');
    expect(button).not.toBeDisabled();
    // A second request from the menu while the first runs is not sent.
    act(() => fake.emitTray('sync_now'));
    await user.click(button);
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1);

    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    await act(async () => answer.resolve({ items: [] }));
    await waitFor(() => expect(screen.getByTestId('game-row')).toHaveAttribute('data-state', 'up_to_date'));
    expect(screen.getByTestId('game-row')).toHaveTextContent(t('state.ok'));
    expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.status.ok'));
    expect(screen.getByTestId('global-status').querySelector('.glyph--spin')).toBeNull();
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1);
    expect(screen.getByTestId('game-row')).toHaveTextContent(t('desktop.activity.now'));
  });

  it('runs from the notification menu', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    start(fake);
    await rows();
    await act(async () => fake.emitTray('sync_now'));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1));
  });

  it('lists a failed request in Problems as well as in its toast', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.onSync = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    start(fake);
    await rows();
    await user.click(screen.getByRole('button', { name: t('desktop.action.sync_now') }));

    const toast = await screen.findByTestId('toast');
    expect(toast).toHaveTextContent(t('desktop.toast.sync_failed'));
    expect(screen.getByTestId('banner-problems')).toHaveTextContent(t('desktop.problems_count', { n: 1 }));
    expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.problems_count', { n: 1 }));

    await user.click(within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));
    const entries = await screen.findAllByTestId('problem');
    for (const toastEl of screen.getAllByTestId('toast')) {
      expect(toastEl.dataset.problem).toBe('request');
    }
    expect(entries).toHaveLength(1);
    expect(entries[0]).toHaveTextContent(t('desktop.cause.daemon_error'));
    expect(entries[0]).toHaveTextContent(t('desktop.problems.consequence_kept'));

    // Dismissing the toast leaves the entry; a successful retry removes it.
    await user.click(within(toast).getByRole('button', { name: t('desktop.action.dismiss') }));
    expect(screen.queryByTestId('toast')).toBeNull();
    expect(screen.getAllByTestId('problem')).toHaveLength(1);
    fake.onSync = async () => ({ items: [] });
    await user.click(within(entries[0] as HTMLElement).getByRole('button', { name: t('desktop.action.retry') }));
    expect(await screen.findByTestId('problems-empty')).toHaveTextContent(t('desktop.problems.empty'));
    expect(screen.queryByTestId('banner-problems')).toBeNull();
  });

  it('drops a failed request, and its toast, once a later status shows nothing failed nor waiting (E04-REQ-13)', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.onSync = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    start(fake);
    await rows();
    await user.click(screen.getByRole('button', { name: t('desktop.action.sync_now') }));
    expect(await screen.findByTestId('toast')).toBeInTheDocument();
    // Work still waits: the entry stays.
    await repoll();
    expect(screen.getByTestId('banner-problems')).toBeInTheDocument();
    await waitFor(() => expect(fake.trays.at(-1)?.icon).toBe('error'));

    // The Daemon synchronised on its own: the entry and its toast leave.
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    await repoll();
    await waitFor(() => expect(screen.queryByTestId('banner-problems')).toBeNull());
    expect(screen.queryByTestId('toast')).toBeNull();
    expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.status.ok'));
    await waitFor(() => expect(fake.trays.at(-1)?.icon).toBe('ok'));
  });

  it('says a request that outlasted its wait still runs, without a failure toast', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.onSync = async () => {
      throw new LocalApiError(504, 'daemon_timeout');
    };
    start(fake);
    await rows();
    await user.click(screen.getByRole('button', { name: t('desktop.action.sync_now') }));
    const banner = await screen.findByTestId('banner-problems');
    expect(screen.queryByTestId('daemon-stopped')).toBeNull();
    expect(screen.queryByTestId('toast')).toBeNull();
    await user.click(within(banner).getByRole('button', { name: t('desktop.action.view_problems') }));
    const [entry] = await screen.findAllByTestId('problem');
    expect(entry).toHaveTextContent(t('desktop.cause.daemon_timeout'));
  });
});

describe('names of the games', () => {
  it('shows the name the Daemon knows, else Game {title_id} (ECR-16)', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'up_to_date')])]);
    fake.games = [game(titleA, 'Synthetic Quest'), game(titleB)];
    start(fake);
    // Sorted by the name shown: "Jeu 0100…" before "Synthetic Quest".
    await waitFor(() => expect(screen.getAllByTestId('game-row')[1]).toHaveTextContent('Synthetic Quest'));
    const list = await rows();
    expect(list[0]).toHaveTextContent(t('desktop.games.unnamed', { title_id: titleB }));
    // Asked once for this set of games, not at every poll.
    await repoll();
    await repoll();
    expect(fake.callsTo('GET', '/v1/games')).toHaveLength(1);
  });

  it('keeps the generic label when the names cannot be read', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    const call = fake.call.bind(fake);
    fake.call = async (method, path, options) => {
      if (path === '/v1/games') throw new LocalApiError(404, 'not_found');
      return call(method, path, options);
    };
    start(fake);
    const [row] = await rows();
    expect(row).toHaveTextContent(t('desktop.games.unnamed', { title_id: titleA }));
    expect(screen.queryByTestId('banner-problems')).toBeNull();
  });
});

describe('Problems', () => {
  it('lists a failed Binding with its cause, consequence and Retry, until the Daemon no longer reports it', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'storage_error' })])]);
    start(fake);
    await rows();
    await user.click(within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));

    const [entry] = await screen.findAllByTestId('problem');
    expect(entry).toHaveAttribute('data-cause', 'storage_error');
    expect(entry).toHaveTextContent(t('desktop.games.unnamed', { title_id: titleA }));
    expect(entry).toHaveTextContent(t('desktop.cause.storage_error'));
    expect(entry).toHaveTextContent(t('desktop.problems.consequence_kept'));

    // Retry runs a synchronisation; the entry stays while status reports it.
    await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.retry') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1));
    await repoll();
    expect(screen.getAllByTestId('problem')).toHaveLength(1);

    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    await repoll();
    expect(await screen.findByTestId('problems-empty', {}, slow)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('desktop.action.back') }));
    expect(await screen.findByTestId('game-row')).toHaveAttribute('data-state', 'up_to_date');
  });

  it('sends a much smaller save only after Send anyway', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'shrink_unconfirmed' })])]);
    start(fake);
    await rows();
    expect(fake.callsTo('POST', '/v1/confirmations')).toHaveLength(0);
    await user.click(within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));
    const [entry] = await screen.findAllByTestId('problem');
    expect(entry).toHaveTextContent(t('desktop.cause.shrink_unconfirmed'));
    expect(entry).toHaveTextContent(t('desktop.problems.consequence_not_sent'));

    await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.send_anyway') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/confirmations').map((c) => c.options.body)).toEqual([{ adapter: 'eden', title_id: titleA }]);
  });
});

describe('stopped Daemon', () => {
  it('shows the stopped screen and restarts the synchronisation', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    start(fake);
    await rows();

    fake.unreachable = true;
    await repoll();
    const stopped = await screen.findByTestId('daemon-stopped');
    expect(stopped).toHaveTextContent(t('desktop.stopped.title'));
    expect(stopped).toHaveTextContent(t('desktop.stopped.body'));
    await waitFor(() => expect(fake.trays.at(-1)?.icon).toBe('error'));
    expect(fake.trays.at(-1)?.items.find((i) => i.id === 'sync_now')?.enabled).toBe(false);

    // A failed restart says so and keeps the button.
    fake.onRestart = async () => ({ state: 'unreachable', launched_by_app: false });
    await user.click(screen.getByRole('button', { name: t('desktop.action.restart_daemon') }));
    expect(await screen.findByText(t('desktop.stopped.failed'))).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('desktop.action.restart_daemon') })).toBeEnabled();

    fake.onRestart = async () => {
      fake.unreachable = false;
      return { state: 'connected', launched_by_app: true };
    };
    await user.click(screen.getByRole('button', { name: t('desktop.action.restart_daemon') }));
    expect(await screen.findByTestId('game-row')).toHaveAttribute('data-state', 'up_to_date');
    expect(screen.queryByTestId('daemon-stopped')).toBeNull();
    expect(fake.restarts).toBe(2);
  });

  it('waits for the Daemon the shell is starting before saying it is stopped', async () => {
    const fake = new FakeTransport();
    fake.unreachable = true;
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(0));
    expect(screen.queryByTestId('daemon-stopped')).toBeNull();
  });
});

describe('keyboard', () => {
  it('reaches and activates every action with Tab and Enter only', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'storage_error' })])]);
    start(fake);
    await rows();

    await tabTo(user, screen.getByRole('button', { name: t('desktop.action.sync_now') }));
    await user.keyboard('{Enter}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1));

    await tabTo(user, within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));
    await user.keyboard('{Enter}');
    const [entry] = await screen.findAllByTestId('problem');

    await tabTo(user, within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.retry') }));
    await user.keyboard('{Enter}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(2));

    await tabTo(user, screen.getByRole('button', { name: t('desktop.tab.games') }));
    await user.keyboard('{Enter}');
    expect(await screen.findByTestId('game-row')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('desktop.tab.games') })).toHaveAttribute('aria-current', 'page');

    await tabTo(user, within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));
    await user.keyboard('{Enter}');
    await screen.findAllByTestId('problem');
    await tabTo(user, screen.getByRole('button', { name: t('desktop.action.back') }));
    await user.keyboard('{Enter}');
    expect(await screen.findByTestId('game-row')).toBeInTheDocument();
  });

  it('moves the focus to the title of the view that opens, and keeps it on a busy button', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'storage_error' })])]);
    const answer = deferred<unknown>();
    fake.onSync = () => answer.promise;
    start(fake);
    await rows();

    await user.click(within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));
    await waitFor(() => expect(screen.getByRole('heading', { name: t('desktop.problems.title') })).toHaveFocus());

    // Retry: the busy button keeps the focus and does nothing more.
    const retry = screen.getByRole('button', { name: t('desktop.action.retry') });
    await tabTo(user, retry);
    await user.keyboard('{Enter}');
    await waitFor(() => expect(retry).toHaveAttribute('aria-disabled', 'true'));
    expect(retry).toHaveFocus();
    await user.keyboard('{Enter}');
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1);
    await act(async () => answer.resolve({ items: [] }));

    await user.click(screen.getByRole('button', { name: t('desktop.action.back') }));
    await waitFor(() => expect(screen.getByRole('button', { name: t('desktop.tab.games') })).toHaveFocus());

    fake.unreachable = true;
    await repoll();
    await screen.findByTestId('daemon-stopped');
    await waitFor(() => expect(screen.getByRole('heading', { name: t('desktop.stopped.title') })).toHaveFocus());
    fake.unreachable = false;
    await user.click(screen.getByRole('button', { name: t('desktop.action.restart_daemon') }));
    await waitFor(() => expect(screen.getByRole('button', { name: t('desktop.tab.games') })).toHaveFocus());
  });
});

describe('Polling, status failures and Quit', () => {
  it('waits 2 s visible, 30 s hidden, and ten times a slow answer, at most 60 s', () => {
    expect(pollVisibleMs).toBe(2_000);
    expect(pollHiddenMs).toBeGreaterThanOrEqual(30_000);
    expect(pollDelay(false, 50)).toBe(pollVisibleMs);
    expect(pollDelay(true, 50)).toBe(pollHiddenMs);
    expect(pollDelay(false, 1_500)).toBe(15_000);
    expect(pollDelay(true, 4_000)).toBe(40_000);
    expect(pollDelay(false, 30_000)).toBe(pollMaxMs);
    expect(pollDelay(true, -5)).toBe(pollHiddenMs);
  });

  it('says it is loading before the first status, never up to date', async () => {
    const fake = new FakeTransport();
    const first = deferred<unknown>();
    const call = fake.call.bind(fake);
    let held = true;
    fake.call = async (method, path, options) => {
      if (held && path === '/v1/status') {
        await first.promise;
        held = false;
      }
      return call(method, path, options);
    };
    start(fake);
    await waitFor(() => expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.games.loading')));
    expect(screen.getByTestId('global-status')).not.toHaveTextContent(t('desktop.status.ok'));
    expect(screen.getByTestId('global-status').querySelector('[data-icon="clock"]')).not.toBeNull();
    await act(async () => first.resolve(undefined));
    await waitFor(() => expect(screen.getByTestId('global-status')).toHaveTextContent(t('desktop.status.empty')));
  });

  it('polls the status at its pace, not after every answer', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    start(fake);
    await rows();
    const first = fake.callsTo('GET', '/v1/status').length;
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 1_000));
    });
    // The next poll is 2 s after the first answer.
    expect(fake.callsTo('GET', '/v1/status').length - first).toBe(0);
  });

  it('lists a failure of status in Problems until status answers again (E04-REQ-12)', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.statusFailure = new LocalApiError(500, 'internal_error');
    start(fake);
    const banner = await screen.findByTestId('banner-problems', undefined, slow);
    await user.click(within(banner).getByRole('button', { name: t('desktop.action.view_problems') }));
    const [entry] = await screen.findAllByTestId('problem');
    expect(entry).toHaveTextContent(t('desktop.cause.daemon_error'));
    expect(entry).toHaveTextContent(t('desktop.problems.consequence_kept'));

    fake.statusFailure = null;
    await repoll();
    expect(await screen.findByTestId('problems-empty', undefined, slow)).toBeInTheDocument();
  });

  it('offers Quit in the window only when closing it only minimizes (E04-REQ-08)', async () => {
    const user = userEvent.setup();
    const withTray = new FakeTransport();
    const { unmount } = start(withTray);
    await screen.findByTestId('games-empty');
    expect(screen.queryByRole('button', { name: t('desktop.action.quit') })).toBeNull();
    unmount();

    const noTray = new FakeTransport();
    noTray.quitAvailable = true;
    start(noTray);
    await user.click(await screen.findByRole('button', { name: t('desktop.action.quit') }));
    expect(noTray.quits).toBe(1);
  });
});

// Story 4.1, E04-REQ-32, INV-9: a refused update reported by GET /v1/status
// is listed in Problems with its cause and the version kept, until a check
// succeeds; its action checks the Service again.
describe('refused update', () => {
  it('is listed in Problems while status reports it, and Check again asks the Daemon', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = { ...statusOf([]), update_failure: { code: 'update_invalid_signature' } };
    start(fake);
    await screen.findByTestId('games-empty');
    await user.click(within(screen.getByTestId('banner-problems')).getByRole('button', { name: t('desktop.action.view_problems') }));

    const [entry] = await screen.findAllByTestId('problem');
    expect(entry).toHaveAttribute('data-cause', 'update_invalid_signature');
    expect(entry).toHaveAttribute('data-problem-id', 'update');
    expect(entry).toHaveTextContent(t('desktop.cause.update_not_authentic'));
    expect(entry).toHaveTextContent(t('desktop.problems.consequence_update_kept'));

    await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.check_update') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/update/check')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(0);

    fake.status = statusOf([]);
    await repoll();
    expect(await screen.findByTestId('problems-empty', undefined, slow)).toBeInTheDocument();
  });
});
