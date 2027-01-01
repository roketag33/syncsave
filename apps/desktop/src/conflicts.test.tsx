// Component tests of the Conflicts, the history and the restoration against
// an in-memory Daemon (E04-REQ-38 to E04-REQ-53, INV-4, INV-5, INV-7, INV-8,
// INV-16, INV-18). Every Version, Device and date is synthetic.
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent, { type UserEvent } from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import type { ConflictVersions, HistoryEntry } from './api/client';
import { LocalApiError } from './api/transport';
import { createTranslator } from './i18n';
import { formatDate } from './model/conflicts';
import {
  binding,
  conflictEntry,
  conflictIdA,
  conflictVersion,
  deferred,
  FakeTransport,
  game as gameInfo,
  historyEntry,
  save,
  saveKey,
  statusOf,
  titleA,
  titleB,
  titleC,
  versionA,
  versionB,
  versionC,
} from './test/fixtures';

const t = createTranslator('fr');
const slow = { timeout: 4_000 };
const received = '2026-12-01T10:00:00Z';
const game = t('desktop.games.unnamed', { title_id: titleA });

/** The Version of this Device and the Version of another Device, in the order the Service received them. */
const remote = conflictVersion({
  version_id: versionB,
  device_name: 'Synthetic Deck',
  session_duration_ms: 9_600_000,
  size_bytes: 4096,
  received_at: received,
});
const local = conflictVersion({
  version_id: versionA,
  this_device: true,
  adapter: 'eden',
  device_name: 'Synthetic PC',
  session_duration_ms: 3_900_000,
  size_bytes: 2048,
  received_at: received,
});

function conflictFake(versions: ConflictVersions[] = [remote, local]): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
  fake.conflicts = { conflicts: [conflictEntry(titleA, versions)], offline: false };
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

async function openList(user: UserEvent) {
  const banner = await screen.findByTestId('banner-conflicts');
  await user.click(within(banner).getByRole('button', { name: t('desktop.action.view_conflicts') }));
  return screen.findAllByTestId('conflict-entry');
}

async function openDialog(user: UserEvent, fake: FakeTransport) {
  start(fake);
  const [entry] = await openList(user);
  await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.decide') }));
  return screen.findByRole('dialog');
}

function continueButton(dialog: HTMLElement) {
  return within(dialog).getByRole('button', { name: t('conflict.continue') });
}

async function openGame(user: UserEvent) {
  await user.click(await screen.findByRole('button', { name: game }));
  return screen.findByTestId('game-detail');
}

describe('saves to decide (E04-REQ-38, E04-REQ-39, E04-REQ-47)', () => {
  it('counts the open Conflicts and lists each one with its single action', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.conflicts = {
      conflicts: [conflictEntry(titleA, [remote, local]), conflictEntry(titleB, [remote, local], { postponed: true }), conflictEntry(titleC, [remote])],
      offline: false,
    };
    start(fake);
    await waitFor(() => expect(screen.getByTestId('banner-conflicts')).toHaveTextContent(t('desktop.conflicts', { n: 3 })));
    await waitFor(() => expect(fake.trays.at(-1)?.items.find((i) => i.id === 'conflicts')?.label).toBe(t('desktop.action.conflicts', { n: 3 })));

    const entries = await openList(user);
    expect(entries).toHaveLength(3);
    for (const entry of entries) {
      expect(within(entry).getAllByRole('button').map((b) => b.textContent)).toEqual([t('desktop.action.decide')]);
    }
    expect(entries[1]).toHaveTextContent(t('desktop.conflicts.postponed'));
    expect(screen.getByText(t('conflict.reassure'))).toBeInTheDocument();
    // No control acts on several Conflicts.
    const list = screen.getByRole('region', { name: t('desktop.conflicts.title') });
    expect(within(list).getAllByRole('button').map((b) => b.textContent)).toEqual([
      t('desktop.action.back'),
      t('desktop.action.decide'),
      t('desktop.action.decide'),
      t('desktop.action.decide'),
    ]);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('reads the Conflicts when they may have changed, never at every poll', async () => {
    const fake = conflictFake();
    start(fake);
    await screen.findByTestId('banner-conflicts');
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1));
    await repoll();
    await repoll();
    expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1);
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'conflict')])]);
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(2));
  });

  it('counts from the status and says so in the list when the Conflicts cannot be read', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.conflictsFailure = new LocalApiError(502, 'service_error');
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts').length).toBeGreaterThan(0));
    expect(screen.getByTestId('banner-conflicts')).toHaveTextContent(t('desktop.conflicts', { n: 1 }));
    await user.click(within(screen.getByTestId('banner-conflicts')).getByRole('button', { name: t('desktop.action.view_conflicts') }));
    const error = await screen.findByTestId('conflicts-error');
    expect(error).toHaveTextContent(t('desktop.conflicts.error'));

    fake.conflictsFailure = null;
    await user.click(within(error).getByRole('button', { name: t('desktop.action.retry') }));
    expect(await screen.findAllByTestId('conflict-entry')).toHaveLength(1);
  });

  it('opens the list from the notification menu', async () => {
    const fake = conflictFake();
    start(fake);
    await screen.findByTestId('banner-conflicts');
    await act(async () => fake.emitTray('conflicts'));
    expect(await screen.findAllByTestId('conflict-entry')).toHaveLength(1);
  });

  it('says when no save needs a choice', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    start(fake);
    await openList(user);
    fake.conflicts = { conflicts: null, offline: false };
    await act(async () => fake.emitTray('conflicts'));
    expect(await screen.findByTestId('conflicts-empty')).toHaveTextContent(t('desktop.conflicts.empty'));
  });
});

describe('the Conflict dialog (E04-REQ-40 to E04-REQ-44)', () => {
  it('opens on the dialog itself, two cards of the same weight, none selected, this Device first', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const dialog = await openDialog(user, fake);
    expect(dialog).toHaveFocus();
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(within(dialog).getByRole('heading', { name: t('conflict.title', { game }) })).toBeInTheDocument();
    expect(dialog).toHaveTextContent(t('conflict.body'));
    expect(dialog).toHaveTextContent(t('conflict.reassure'));

    const radios = within(dialog).getAllByRole('radio');
    expect(radios).toHaveLength(2);
    for (const radio of radios) expect(radio).not.toBeChecked();
    expect(radios.map((r) => r.getAttribute('value'))).toEqual([versionA, versionB]);
    expect(radios[0]).toHaveAccessibleName(t('conflict.this_device'));
    expect(radios[1]).toHaveAccessibleName(t('conflict.from_device', { device: 'Synthetic Deck' }));
    const cards = within(dialog).getAllByTestId('version-card');
    expect(new Set(cards.map((c) => c.className)).size).toBe(1);
    expect(continueButton(dialog)).toBeDisabled();
    expect(within(dialog).getByRole('button', { name: t('conflict.later') })).not.toHaveFocus();

    // Enter decides nothing.
    await user.keyboard('{Enter}');
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
    expect(screen.getByRole('dialog')).toBeInTheDocument();

    // A click selects a card.
    await user.click(cards[1] as HTMLElement);
    expect(radios[1]).toBeChecked();
    expect(continueButton(dialog)).toBeEnabled();
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
  });

  it('shows the lines a card knows and marks in words only those that differ', async () => {
    const user = userEvent.setup();
    const dialog = await openDialog(user, conflictFake());
    const cards = within(dialog).getAllByTestId('version-card');
    for (const card of cards) {
      expect([...card.querySelectorAll('[data-row]')].map((r) => r.getAttribute('data-row'))).toEqual([
        'emulator',
        'session',
        'upload',
        'size',
      ]);
      const differs = [...card.querySelectorAll('[data-differs="true"]')];
      expect(differs.map((r) => r.getAttribute('data-row'))).toEqual(['session', 'size']);
      for (const row of differs) expect(row).toHaveTextContent(t('desktop.card.differs'));
      // No card knows these two: they help no choice.
      expect(card).not.toHaveTextContent(t('desktop.card.saved_unknown'));
      expect(card).not.toHaveTextContent(t('desktop.card.files_unknown'));
    }
    expect(cards[0]).toHaveTextContent('Eden');
    expect(cards[1]).toHaveTextContent(t('desktop.card.emulator_unknown'));
    expect(cards[0]).toHaveTextContent(t('conflict.session', { duration: t('desktop.duration.hours_minutes', { hours: 1, minutes: '05' }) }));
    expect(cards[1]).toHaveTextContent(t('conflict.session', { duration: t('desktop.duration.hours_minutes', { hours: 2, minutes: '40' }) }));
    expect(cards[0]).toHaveTextContent(t('desktop.card.sent', { date: formatDate(received, 'fr') ?? '' }));
  });

  it('warns about the clock next to the date of the doubtful card only (E04-REQ-43)', async () => {
    const user = userEvent.setup();
    const dialog = await openDialog(
      user,
      conflictFake([
        { ...remote, device_saved_at: '2026-12-01T09:30:00Z', clock_doubtful: false },
        { ...local, device_saved_at: '2026-12-01T09:00:00Z', clock_doubtful: true },
      ]),
    );
    const [mine, theirs] = within(dialog).getAllByTestId('version-card');
    expect(mine?.querySelector('[data-row="saved"]')).toHaveTextContent(t('conflict.clock_warning'));
    expect(theirs?.querySelector('[data-row="saved"]')).not.toHaveTextContent(t('conflict.clock_warning'));
    expect(theirs).toHaveTextContent(t('desktop.card.saved_on', { date: formatDate('2026-12-01T09:30:00Z', 'fr') ?? '' }));
  });

  it('keeps the choice inactive offline and says why', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local])], offline: true };
    const dialog = await openDialog(user, fake);
    expect(dialog).toHaveTextContent(t('desktop.conflict.offline'));
    await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
    expect(continueButton(dialog)).toBeDisabled();
  });

  it('is driven by the keyboard: Tab reaches the cards without selecting, arrows select, Enter decides nothing, Escape is Later', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const dialog = await openDialog(user, fake);
    const radios = within(dialog).getAllByRole('radio');
    const later = within(dialog).getByRole('button', { name: t('conflict.later') });

    await user.tab();
    expect(radios[0]).toHaveFocus();
    expect(radios[0]).not.toBeChecked();
    // Tab stays in the dialog (the inactive button is skipped).
    await user.tab();
    expect(later).toHaveFocus();
    await user.tab();
    expect(radios[0]).toHaveFocus();
    await user.tab({ shift: true });
    expect(later).toHaveFocus();
    await user.tab();

    await user.keyboard('{ArrowRight}');
    expect(radios[1]).toBeChecked();
    expect(radios[1]).toHaveFocus();
    await user.keyboard('{ArrowLeft}');
    expect(radios[0]).toBeChecked();
    expect(radios[1]).not.toBeChecked();
    await user.keyboard('{Enter}');
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
    await user.tab();
    await user.tab();
    expect(within(dialog).getByRole('button', { name: t('desktop.conflict.keep_both') })).toHaveFocus();
    await user.tab();
    expect(continueButton(dialog)).toHaveFocus();

    await user.keyboard('{Escape}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/postponements')[0]?.options.body).toEqual({ ref: conflictIdA });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
  });

  it('opens no second dialog over the first one', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local]), conflictEntry(titleB, [remote, local])], offline: false };
    const dialog = await openDialog(user, fake);
    const second = screen.getAllByTestId('conflict-entry')[1] as HTMLElement;
    // The darkened background takes the clicks in a browser; the window refuses them anyway.
    await act(async () => within(second).getByRole('button', { name: t('desktop.action.decide') }).click());
    expect(screen.getAllByRole('dialog')).toHaveLength(1);
    expect(screen.getByRole('dialog')).toBe(dialog);
    expect(dialog).toHaveTextContent(t('conflict.title', { game }));
  });
});

describe('deciding (E04-REQ-45, E04-REQ-46, E04-REQ-50)', () => {
  it('keeps the chosen Version through the Daemon, says so, and marks the other one "Not taken" in the history', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const dialog = await openDialog(user, fake);
    await user.click(within(dialog).getByRole('radio', { name: t('conflict.from_device', { device: 'Synthetic Deck' }) }));

    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    fake.conflicts = { conflicts: [], offline: false };
    await user.click(continueButton(dialog));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(fake.callsTo('POST', '/v1/resolutions').map((c) => c.options.body)).toEqual([{ version: versionB }]);
    const toast = await screen.findByText(t('conflict.done', { device: 'Synthetic Deck' }));
    expect(toast.closest('[data-testid="toast"]')).not.toHaveAttribute('data-problem');
    await waitFor(() => expect(screen.queryByTestId('banner-conflicts')).toBeNull(), slow);

    // The history: the Version not taken first, then the order of the API.
    fake.onHistory = async () => ({
      key: saveKey(titleA),
      save_id: 'synthetic',
      versions: [
        historyEntry({ version_id: versionB, head: true, device_name: 'Synthetic Deck', received_at: received }),
        historyEntry({ version_id: versionC, received_at: '2026-11-30T10:00:00Z' }),
        historyEntry({ version_id: versionA, this_device: true, received_at: '2026-12-01T11:00:00Z' }),
      ],
    });
    await user.click(screen.getByRole('button', { name: t('desktop.action.back') }));
    const detail = await openGame(user);
    const items = await within(detail).findAllByTestId('history-item');
    expect(items.map((i) => i.dataset.version)).toEqual([versionA, versionB, versionC]);
    expect(items[0]).toHaveTextContent(t('desktop.history.not_taken'));
    expect(items[1]).toHaveTextContent(t('desktop.history.current'));
    expect(within(items[1] as HTMLElement).queryByRole('button')).toBeNull();
    expect(fake.callsTo('GET', '/v1/history').map((c) => c.options.query)).toEqual([{ adapter: 'eden', title_id: titleA }]);
  });

  it('names this Device in the toast when its Version has no name', async () => {
    const user = userEvent.setup();
    const dialog = await openDialog(user, conflictFake([remote, { ...local, device_name: '' }]));
    await user.click(within(dialog).getByRole('radio', { name: t('conflict.this_device') }));
    await user.click(continueButton(dialog));
    expect(await screen.findByText(t('conflict.done', { device: t('desktop.card.this_device_name') }))).toBeInTheDocument();
  });

  for (const [status, code] of [
    [409, 'conflict_closed'],
    [404, 'unknown_version'],
  ] as const) {
    it(`says a Conflict decided elsewhere is closed and only offers "Close" (${status} ${code})`, async () => {
      const user = userEvent.setup();
      const fake = conflictFake();
      fake.onResolve = async () => {
        throw new LocalApiError(status, code);
      };
      const dialog = await openDialog(user, fake);
      await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
      await user.click(continueButton(dialog));
      expect(await within(dialog).findByRole('alert')).toHaveTextContent(t('desktop.conflict.error.conflict_closed'));
      expect(within(dialog).queryByRole('button', { name: t('conflict.later') })).toBeNull();
      expect(continueButton(dialog)).toBeDisabled();
      await user.click(within(dialog).getByRole('button', { name: t('desktop.action.close') }));
      expect(screen.queryByRole('dialog')).toBeNull();
      // Closing postpones nothing: the Conflict is no longer open.
      expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(0);
    });
  }

  it('does not decide from the window a Conflict found here and not sent yet [HYPOTHÈSE]', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local], { conflict_id: '' })], offline: false };
    const dialog = await openDialog(user, fake);
    expect(dialog).toHaveTextContent(t('desktop.conflict.unsent_first'));
    await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
    expect(continueButton(dialog)).toBeDisabled();
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
    // Later still postpones it, by the Version of this Device.
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements').map((c) => c.options.body)).toEqual([{ ref: versionA }]));
  });

  it('freezes the cards while the choice is applied', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const pending = deferred<unknown>();
    fake.onResolve = () => pending.promise;
    const dialog = await openDialog(user, fake);
    const radios = within(dialog).getAllByRole('radio');
    await user.click(radios[1] as HTMLElement);
    await user.click(continueButton(dialog));
    for (const radio of radios) expect(radio).toBeDisabled();
    await act(async () => pending.reject(new LocalApiError(502, 'service_error')));
    await within(dialog).findByRole('alert');
    for (const radio of radios) expect(radio).toBeEnabled();
    expect(radios[1]).toBeChecked();
  });

  for (const [status, code, key] of [
    [409, 'unsent_version', 'desktop.conflict.error.unsent_version'],
    [503, 'service_unreachable', 'desktop.conflict.error.service_unreachable'],
    [502, 'service_error', 'desktop.conflict.error.generic'],
  ] as const) {
    it(`keeps the dialog and the Conflict open when the choice is refused (${status} ${code})`, async () => {
      const user = userEvent.setup();
      const fake = conflictFake();
      fake.onResolve = async () => {
        throw new LocalApiError(status, code);
      };
      const dialog = await openDialog(user, fake);
      await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
      await user.click(continueButton(dialog));
      expect(await within(dialog).findByRole('alert')).toHaveTextContent(t(key));
      expect(screen.getByRole('dialog')).toBe(dialog);
      expect(screen.getAllByTestId('conflict-entry')).toHaveLength(1);
      expect(screen.queryByText(t('conflict.done', { device: 'Synthetic Deck' }))).toBeNull();
    });
  }

  it('postpones with Later, then with Escape, and the Conflict stays listed (INV-18)', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    let dialog = await openDialog(user, fake);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getAllByTestId('conflict-entry')).toHaveLength(1);

    await user.click(within(screen.getAllByTestId('conflict-entry')[0] as HTMLElement).getByRole('button', { name: t('desktop.action.decide') }));
    dialog = await screen.findByRole('dialog');
    expect(within(dialog).getAllByRole('radio').every((r) => !(r as HTMLInputElement).checked)).toBe(true);
    await user.keyboard('{Escape}');
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(2));
    expect(fake.callsTo('POST', '/v1/postponements').map((c) => c.options.body)).toEqual([{ ref: conflictIdA }, { ref: conflictIdA }]);
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getAllByTestId('conflict-entry')).toHaveLength(1);
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
  });

  it('neither counts nor lists the Conflict of a game this Device cannot name', async () => {
    const fake = conflictFake();
    fake.conflicts = { conflicts: [conflictEntry('0100FFFFFFFFF000', [remote, local], { known_here: false })], offline: false };
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts').length).toBeGreaterThan(0));
    await waitFor(() => expect(fake.trays.at(-1)).toBeDefined());
    expect(fake.trays.at(-1)?.items.some((i) => i.id === 'conflicts')).toBe(false);
  });

  it('closes without any call a Conflict this Device does not know', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local], { known_here: false })], offline: false };
    const dialog = await openDialog(user, fake);
    // "Later: play with this device's save" means nothing here: "Close".
    expect(within(dialog).queryByRole('button', { name: t('conflict.later') })).toBeNull();
    await user.click(within(dialog).getByRole('button', { name: t('desktop.action.close') }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(0);
  });

  it('keeps a Conflict whose postponement failed in "To decide", without a synchronisation problem', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.onLater = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    const dialog = await openDialog(user, fake);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    const toast = (await screen.findByText(t('desktop.toast.later_failed'))).closest('[data-testid="toast"]');
    expect(toast).not.toHaveAttribute('data-problem');
    expect(screen.getByTestId('banner-conflicts')).toBeInTheDocument();
    expect(screen.queryByTestId('banner-problems')).toBeNull();
  });

  it('says nothing when the Conflict was closed before its postponement', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.onLater = async () => {
      throw new LocalApiError(404, 'unknown_version');
    };
    const dialog = await openDialog(user, fake);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1));
    expect(screen.queryByText(t('desktop.toast.later_failed'))).toBeNull();
    expect(screen.queryByTestId('banner-problems')).toBeNull();
  });
});

describe('a Conflict born while the window is open (E04-REQ-48)', () => {
  it('shows a toast and the banner, and opens no dialog', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.conflicts = { conflicts: [], offline: false };
    start(fake);
    await screen.findByTestId('game-row');
    expect(screen.queryByTestId('toast')).toBeNull();

    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local])], offline: false };
    await repoll();
    const toast = await screen.findByText(t('desktop.toast.conflict_new', { game }));
    expect(toast.closest('[data-testid="toast"]')).not.toHaveAttribute('data-problem');
    await waitFor(() => expect(screen.getByTestId('banner-conflicts')).toHaveTextContent(t('desktop.conflicts', { n: 1 })));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('says nothing for a Conflict already open at the first status', async () => {
    start(conflictFake());
    await screen.findByTestId('banner-conflicts');
    expect(screen.queryByText(t('desktop.toast.conflict_new', { game }))).toBeNull();
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('names the game the Daemon knows in the toast, the list and the dialog', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.conflicts = { conflicts: [], offline: false };
    fake.games = [gameInfo(titleA, 'Synthetic Quest')];
    start(fake);
    await waitFor(() => expect(screen.getByTestId('game-row')).toHaveTextContent('Synthetic Quest'));

    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local])], offline: false };
    await repoll();
    await screen.findByText(t('desktop.toast.conflict_new', { game: 'Synthetic Quest' }));
    const [entry] = await openList(user);
    expect(entry).toHaveTextContent('Synthetic Quest');
    await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.decide') }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent(t('conflict.title', { game: 'Synthetic Quest' }));
  });

  it('reads the games and the Conflicts after the status, never beside another request', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.conflicts = { conflicts: [], offline: false };
    fake.games = [gameInfo(titleA, 'Synthetic Quest')];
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
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(1));
    // The poll ends with other reads (the launches of story 4.3): a repoll
    // while one is in flight is dropped, so wait for the poll to settle.
    await waitFor(() => expect(inFlight).toBe(0));
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local])], offline: false };
    await repoll();
    await waitFor(() => expect(fake.callsTo('GET', '/v1/conflicts')).toHaveLength(2));
    expect(fake.calls.filter((c) => c.path !== '/v1/setup').slice(0, 4).map((c) => c.path)).toEqual(['/v1/status', '/v1/games', '/v1/library', '/v1/conflicts']);
    expect(most).toBe(1);
  });
});

describe('history (E04-REQ-49, INV-8, INV-16)', () => {
  function historyFake(versions: HistoryEntry[] | null) {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    fake.onHistory = async () => ({ key: saveKey(titleA), save_id: 'synthetic', versions });
    return fake;
  }

  it('shows the Versions in the order of the API, whatever the dates of the Devices', async () => {
    const user = userEvent.setup();
    start(
      historyFake([
        historyEntry({ version_id: versionA, head: true, received_at: '2026-12-03T10:00:00Z', device_saved_at: '2026-12-01T10:00:00Z' }),
        historyEntry({ version_id: versionB, received_at: '2026-12-02T10:00:00Z', device_saved_at: '2026-12-02T10:00:00Z' }),
        historyEntry({ version_id: versionC, received_at: '2026-12-01T10:00:00Z', device_saved_at: '2026-12-03T10:00:00Z' }),
      ]),
    );
    const detail = await openGame(user);
    expect(detail).toHaveTextContent('Eden');
    const items = await within(detail).findAllByTestId('history-item');
    expect(items.map((i) => i.dataset.version)).toEqual([versionA, versionB, versionC]);
    expect(within(items[1] as HTMLElement).getByRole('button', { name: t('conflict.continue') })).toBeEnabled();
  });

  for (const [code, key] of [
    ['service_unreachable', 'desktop.history.offline'],
    ['unknown_save', 'desktop.history.empty'],
    ['internal_error', 'desktop.history.error'],
  ] as const) {
    it(`says why the history is not shown (${code})`, async () => {
      const user = userEvent.setup();
      const fake = historyFake(null);
      fake.onHistory = async () => {
        throw new LocalApiError(code === 'unknown_save' ? 404 : code === 'service_unreachable' ? 503 : 500, code);
      };
      start(fake);
      const detail = await openGame(user);
      expect(await within(detail).findByTestId('history-error')).toHaveTextContent(t(key));
    });
  }

  it('says the history is empty', async () => {
    const user = userEvent.setup();
    start(historyFake(null));
    const detail = await openGame(user);
    expect(await within(detail).findByTestId('history-empty')).toHaveTextContent(t('desktop.history.empty'));
  });

  it('blocks restoring while a Version is in an open Conflict', async () => {
    const user = userEvent.setup();
    start(
      historyFake([
        historyEntry({ version_id: versionA, head: true, in_open_conflict: true }),
        historyEntry({ version_id: versionB, in_open_conflict: true }),
        historyEntry({ version_id: versionC }),
      ]),
    );
    const detail = await openGame(user);
    await within(detail).findAllByTestId('history-item');
    expect(detail).toHaveTextContent(t('desktop.history.conflict_first'));
    for (const button of within(detail).getAllByRole('button', { name: t('conflict.continue') })) expect(button).toBeDisabled();
  });

  it('has no detail for the row of an emulator no longer supported', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([{ bindings: [binding('gone', 'failed', { cause: 'unknown_adapter', display_name: undefined })] }]);
    start(fake);
    const row = await screen.findByTestId('game-row');
    expect(within(row).queryByRole('button')).toBeNull();
  });
});

describe('restoring (E04-REQ-51 to E04-REQ-53)', () => {
  const older = historyEntry({ version_id: versionC, device_name: 'Synthetic Deck', received_at: '2026-11-30T10:00:00Z', size_bytes: 512 });

  function restoreFake() {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    let head = versionB;
    fake.onHistory = async () => ({
      key: saveKey(titleA),
      save_id: 'synthetic',
      versions: [historyEntry({ version_id: versionB, head: head === versionB, received_at: received }), { ...older, head: head === versionC }],
    });
    fake.onRestore = async (body) => {
      head = (body as { version: string }).version;
      return { key: saveKey(titleA), version_id: head, head, sync: { items: [] } };
    };
    return fake;
  }

  async function openRestore(user: UserEvent) {
    const detail = screen.queryByTestId('game-detail') ?? (await openGame(user));
    const items = await within(detail).findAllByTestId('history-item');
    const item = items.find((i) => i.dataset.version === versionC) as HTMLElement;
    await user.click(within(item).getByRole('button', { name: t('conflict.continue') }));
    return screen.findByRole('dialog');
  }

  it('asks to confirm on the dialog itself, and Escape or Cancel call nothing', async () => {
    const user = userEvent.setup();
    const fake = restoreFake();
    start(fake);
    let dialog = await openRestore(user);
    expect(dialog).toHaveFocus();
    expect(within(dialog).getByRole('heading', { name: t('restore.confirm', { date: formatDate(older.received_at, 'fr') ?? '' }) })).toBeInTheDocument();
    expect(within(dialog).getByTestId('version-card')).toHaveTextContent(t('conflict.from_device', { device: 'Synthetic Deck' }));
    expect(within(dialog).getByRole('button', { name: t('conflict.continue') })).not.toHaveFocus();
    await user.keyboard('{Enter}');
    expect(fake.callsTo('POST', '/v1/restorations')).toHaveLength(0);

    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).toBeNull();
    dialog = await openRestore(user);
    await user.click(within(dialog).getByRole('button', { name: t('desktop.action.cancel') }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.callsTo('POST', '/v1/restorations')).toHaveLength(0);
  });

  it('restores through the Daemon, reads the history again and marks the Version current', async () => {
    const user = userEvent.setup();
    const fake = restoreFake();
    start(fake);
    const dialog = await openRestore(user);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(fake.callsTo('POST', '/v1/restorations').map((c) => c.options.body)).toEqual([
      { adapter: 'eden', title_id: titleA, version: versionC },
    ]);
    expect(await screen.findByText(t('desktop.restore.done', { date: formatDate(older.received_at, 'fr') ?? '' }))).toBeInTheDocument();
    await waitFor(() => {
      const item = screen.getAllByTestId('history-item').find((i) => i.dataset.version === versionC);
      expect(item).toHaveTextContent(t('desktop.history.current'));
    });
    expect(fake.callsTo('GET', '/v1/history')).toHaveLength(2);
  });

  it('says the Version is written when the emulator closes (E04-REQ-53)', async () => {
    const user = userEvent.setup();
    const fake = restoreFake();
    fake.onRestore = async () => ({
      key: saveKey(titleA),
      version_id: versionC,
      head: versionC,
      sync: {
        items: [
          {
            key: saveKey(titleA),
            adapter: 'eden',
            profile_id: 'synthetic',
            state: 'behind',
            cause: 'emulator_running',
            action: 'fetch',
            written: false,
            excluded_files: 0,
          },
        ],
      },
    });
    start(fake);
    const dialog = await openRestore(user);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    expect(await screen.findByText(t('desktop.restore.on_close', { emulator: 'Eden' }))).toBeInTheDocument();
    expect(screen.queryByText(t('desktop.restore.done', { date: formatDate(older.received_at, 'fr') ?? '' }))).toBeNull();
  });

  it('says the Version was kept in a Conflict when another one arrived', async () => {
    const user = userEvent.setup();
    const fake = restoreFake();
    fake.onRestore = async () => ({ key: saveKey(titleA), version_id: versionC, head: versionA, sync: { items: [] } });
    start(fake);
    const dialog = await openRestore(user);
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    expect(await screen.findByText(t('desktop.restore.kept_in_conflict'))).toBeInTheDocument();
  });

  for (const [status, code, key] of [
    [409, 'conflict_open', 'desktop.restore.error.conflict_open'],
    [410, 'version_gone', 'desktop.restore.error.version_gone'],
    [503, 'service_unreachable', 'desktop.restore.error.service_unreachable'],
    [500, 'internal_error', 'desktop.restore.error.generic'],
  ] as const) {
    it(`keeps the dialog open and says why the restoration is refused (${status} ${code})`, async () => {
      const user = userEvent.setup();
      const fake = restoreFake();
      fake.onRestore = async () => {
        throw new LocalApiError(status, code);
      };
      start(fake);
      const dialog = await openRestore(user);
      await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
      expect(await within(dialog).findByRole('alert')).toHaveTextContent(t(key));
      expect(screen.getByRole('dialog')).toBe(dialog);
    });
  }
});

describe('follow-up review of story 4.2', () => {
  const handheld = conflictVersion({ version_id: versionC, device_name: 'Synthetic Handheld', received_at: received });
  const reads = (fake: FakeTransport) => fake.callsTo('GET', '/v1/conflicts').length;

  it('reads the Conflicts again on "Choose" and shows the cards of that read', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    start(fake);
    const [entry] = await openList(user);
    await waitFor(() => expect(reads(fake)).toBe(2));
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local, handheld])], offline: false };
    await user.click(within(entry as HTMLElement).getByRole('button', { name: t('desktop.action.decide') }));
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(within(dialog).getAllByRole('radio')).toHaveLength(3));
    expect(reads(fake)).toBe(3);
  });

  it('shows the new cards and clears the selection when the Versions of the open Conflict change', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const dialog = await openDialog(user, fake);
    await waitFor(() => expect(reads(fake)).toBe(3));
    await user.click(within(dialog).getAllByRole('radio')[1] as HTMLElement);
    expect(continueButton(dialog)).toBeEnabled();

    // A Version joins the Conflict; another Save enters conflict, so the list is read again.
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'conflict')])]);
    fake.conflicts = {
      conflicts: [conflictEntry(titleA, [remote, local, handheld]), conflictEntry(titleB, [remote, local])],
      offline: false,
    };
    await repoll();
    await waitFor(() => expect(within(dialog).getAllByRole('radio')).toHaveLength(3));
    expect(within(dialog).getAllByRole('radio').every((r) => !(r as HTMLInputElement).checked)).toBe(true);
    expect(continueButton(dialog)).toBeDisabled();
    expect(dialog).toHaveTextContent(t('desktop.conflict.changed'));
  });

  it('closes the dialog when the Daemon stops, and does not bring it back after the restart', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    await openDialog(user, fake);
    fake.unreachable = true;
    await repoll();
    await screen.findByTestId('daemon-stopped');
    expect(screen.queryByRole('dialog')).toBeNull();
    await user.click(screen.getByRole('button', { name: t('desktop.action.restart_daemon') }));
    await screen.findByTestId('banner-conflicts');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(0);
  });

  it('gives the two "View" buttons distinct names, describes the dialog by its text, and puts no list in a card label', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.status = statusOf([
      save(titleA, [binding('eden', 'conflict')]),
      save(titleB, [binding('eden', 'failed', { cause: 'storage_error' })]),
    ]);
    start(fake);
    await screen.findByTestId('banner-problems');
    const names = [screen.getByTestId('banner-conflicts'), screen.getByTestId('banner-problems')].map((b) =>
      within(b).getByRole('button').getAttribute('aria-label'),
    );
    expect(names).toEqual([t('desktop.action.view_conflicts'), t('desktop.action.view_problems')]);
    expect(names[0]).not.toBe(names[1]);

    await openList(user);
    await user.click(screen.getAllByRole('button', { name: t('desktop.action.decide') })[0] as HTMLElement);
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveAccessibleDescription(t('conflict.body'));
    expect(dialog.querySelector('label dl, label div, label dt, label dd')).toBeNull();
  });

  it('says two emulators, not two devices, when both versions are of this device', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict'), binding('lichii', 'conflict')])]);
    fake.conflicts = {
      conflicts: [
        conflictEntry(titleA, [
          conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden', size_bytes: 1024 }),
          conflictVersion({ version_id: versionB, this_device: true, adapter: 'lichii', size_bytes: 4096 }),
        ]),
      ],
      offline: false,
    };
    const dialog = await openDialog(user, fake);
    expect(dialog).toHaveAccessibleDescription(t('desktop.conflict.body_same_device'));
    const cards = within(dialog).getAllByTestId('version-card');
    expect(cards[0]).toHaveTextContent(t('desktop.card.emulator_here', { emulator: 'Eden' }));
    // The name of the card says it already.
    expect(cards[0]?.querySelector('[data-row="emulator"]')).toBeNull();
  });

  it('announces inside the open dialog a toast that comes meanwhile', async () => {
    const user = userEvent.setup();
    const fake = conflictFake();
    const dialog = await openDialog(user, fake);
    expect(within(dialog).getByTestId('modal-live')).toHaveTextContent('');
    const gameB = t('desktop.games.unnamed', { title_id: titleB });
    fake.status = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('eden', 'conflict')])]);
    fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local]), conflictEntry(titleB, [remote, local])], offline: false };
    await repoll();
    await waitFor(() =>
      expect(within(dialog).getByTestId('modal-live')).toHaveTextContent(t('desktop.toast.conflict_new', { game: gameB })),
    );
  });
});

describe('restoring beside a Version not sent yet (follow-up review)', () => {
  const older = historyEntry({ version_id: versionC, device_name: 'Synthetic Deck', received_at: '2026-11-30T10:00:00Z' });
  const current = historyEntry({ version_id: versionB, head: true, received_at: received });

  function waitingFake() {
    const fake = new FakeTransport();
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes')])]);
    fake.conflicts = { conflicts: [], offline: false };
    fake.onHistory = async () => ({ key: saveKey(titleA), save_id: 'synthetic', versions: [current, older] });
    return fake;
  }

  async function openRestore(user: UserEvent) {
    await user.click(await screen.findByRole('button', { name: game }));
    const detail = await screen.findByTestId('game-detail');
    const items = await within(detail).findAllByTestId('history-item');
    const item = items.find((i) => i.dataset.version === versionC) as HTMLElement;
    await user.click(within(item).getByRole('button', { name: t('conflict.continue') }));
    return screen.findByRole('dialog');
  }

  it('says beforehand that a Version of this Device waits, then tells the Conflict once', async () => {
    const user = userEvent.setup();
    const fake = waitingFake();
    fake.onRestore = async () => {
      // The Daemon kept both Versions (INV-3): the next status shows the Conflict.
      fake.status = statusOf([save(titleA, [binding('eden', 'conflict')])]);
      fake.conflicts = { conflicts: [conflictEntry(titleA, [remote, local])], offline: false };
      return {
        key: saveKey(titleA),
        version_id: versionC,
        head: versionC,
        sync: {
          items: [
            { key: saveKey(titleA), adapter: 'eden', profile_id: 'synthetic', state: 'conflict', action: 'conflict', written: false, excluded_files: 0 },
          ],
        },
      };
    };
    start(fake);
    const dialog = await openRestore(user);
    expect(within(dialog).getByTestId('restore-waiting')).toHaveTextContent(t('desktop.restore.waiting_upload'));
    expect(dialog).toHaveAccessibleDescription(t('desktop.restore.waiting_upload'));
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    expect(await screen.findByText(t('desktop.restore.kept_in_conflict'))).toBeInTheDocument();
    expect(screen.queryByText(t('desktop.restore.done', { date: formatDate(older.received_at, 'fr') ?? '' }))).toBeNull();
    await screen.findByTestId('banner-conflicts', undefined, slow);
    await repoll();
    expect(screen.queryByText(t('desktop.toast.conflict_new', { game }))).toBeNull();
  });

  it('says nothing of a waiting Version when every Binding is up to date', async () => {
    const user = userEvent.setup();
    const fake = waitingFake();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    start(fake);
    const dialog = await openRestore(user);
    expect(within(dialog).queryByTestId('restore-waiting')).toBeNull();
  });

  it('keeps the history shown while it is read again, then puts the focus on the title of the game', async () => {
    const user = userEvent.setup();
    const fake = waitingFake();
    fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    start(fake);
    const dialog = await openRestore(user);
    const again = deferred<unknown>();
    fake.onHistory = () => again.promise;
    await user.click(within(dialog).getByRole('button', { name: t('conflict.continue') }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    await waitFor(() => expect(fake.callsTo('GET', '/v1/history')).toHaveLength(2));
    expect(screen.getAllByTestId('history-item')).toHaveLength(2);
    expect(screen.queryByText(t('desktop.history.loading'))).toBeNull();
    await act(async () =>
      again.resolve({ key: saveKey(titleA), save_id: 'synthetic', versions: [{ ...older, head: true }, { ...current, head: false }] }),
    );
    await waitFor(() => {
      const item = screen.getAllByTestId('history-item').find((i) => i.dataset.version === versionC);
      expect(item).toHaveTextContent(t('desktop.history.current'));
    });
    expect(screen.getByRole('heading', { name: game })).toHaveFocus();
  });
});
