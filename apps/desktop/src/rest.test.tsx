// The application at rest: a window nobody looks at goes, and a window opened
// hidden tells what happened since, once.
import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { notifyStorageKey, pollHiddenMs, pollMaxMs, pollVisibleMs, waitsRestMs } from './hooks/useDaemon';
import { createTranslator } from './i18n';
import { stoppedNotifyMs } from './model/notifications';
import { FakeTransport, binding, conflictEntry, conflictVersion, game, save, setupState, statusOf, titleA, titleB, versionA, versionB } from './test/fixtures';

const t = createTranslator('fr');

function quietFake(): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
  fake.games = [game(titleA, 'Synthetic Quest'), game(titleB, 'Second Quest')];
  return fake;
}

const conflicted = () => statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'conflict')])]);

/** Lets the time go. */
async function advance(ms: number) {
  const step = 30_000;
  for (let left = ms; left > 0; left -= step) {
    // In steps: one act renders once, whatever the polls it holds.
    await act(async () => {
      await vi.advanceTimersByTimeAsync(Math.min(step, left));
    });
  }
}

/** One more poll. */
async function poll() {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(pollVisibleMs + 100);
  });
}

/** Polls until the application asks to rest: each act renders one step only. */
async function rested(fake: FakeTransport) {
  for (let i = 0; i < 6 && fake.rests.length === 0; i++) await poll();
  expect(fake.rests.length).toBeGreaterThan(0);
}

beforeEach(() => {
  localStorage.clear();
  vi.useFakeTimers({ shouldAdvanceTime: true });
});
afterEach(() => {
  vi.useRealTimers();
});

describe('the application at rest', () => {
  it('asks to rest with the mark it read, once nothing is left to tell', async () => {
    const fake = quietFake();
    fake.attention = 'ab12';
    render(<App transport={fake} lang="fr" />);
    await screen.findByRole('button', { name: 'Synthetic Quest' });
    await poll();
    await poll();
    await waitFor(() => expect(fake.rests).toContain('ab12'));
  });

  it('stays while the player has a dialog open, or a problem is not told yet', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const fake = quietFake();
    fake.status = conflicted();
    fake.conflicts = {
      conflicts: [conflictEntry(titleB, [conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden' }), conflictVersion({ version_id: versionB })])],
      offline: false,
    };
    render(<App transport={fake} lang="fr" />);
    await user.click(await screen.findByRole('button', { name: t('desktop.action.view_conflicts') }));
    await user.click(await screen.findByRole('button', { name: t('desktop.action.decide') }));
    await screen.findByRole('dialog');
    fake.rests = [];
    await poll();
    await poll();
    expect(fake.rests).toEqual([]);

    const failing = quietFake();
    failing.status = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'read_error' })])]);
    render(<App transport={failing} lang="fr" />);
    await poll();
    await poll();
    expect(failing.rests).toEqual([]);
  });

  it('opened hidden, tells the choice that appeared since the last window, and nothing it told before', async () => {
    const first = quietFake();
    const view = render(<App transport={first} lang="fr" />);
    await rested(first);
    expect(localStorage.getItem(notifyStorageKey)).not.toBeNull();
    view.unmount();

    const second = quietFake();
    second.status = conflicted();
    const woken = render(<App transport={second} lang="fr" background />);
    await waitFor(() => expect(second.notifications).toHaveLength(1));
    expect(second.notifications[0]?.body).toBe(t('desktop.notify.conflict', { n: 1 }));
    await rested(second);
    woken.unmount();

    const third = quietFake();
    third.status = conflicted();
    render(<App transport={third} lang="fr" background />);
    await rested(third);
    expect(third.notifications).toHaveLength(0);
  });

  it('started with the session, tells a choice that was open already, once', async () => {
    const fake = quietFake();
    fake.status = conflicted();
    const boot = render(<App transport={fake} lang="fr" background />);
    await waitFor(() => expect(fake.notifications).toHaveLength(1));
    expect(fake.notifications[0]?.body).toBe(t('desktop.notify.conflict', { n: 1 }));
    await poll();
    boot.unmount();
    const next = quietFake();
    next.status = conflicted();
    render(<App transport={next} lang="fr" background />);
    await rested(next);
    expect(next.notifications).toHaveLength(0);
  });

  it('tells once a Daemon that stays silent, and not one that comes back', async () => {
    const fake = quietFake();
    render(<App transport={fake} lang="fr" background />);
    await poll();
    fake.unreachable = true;
    await poll();
    await advance(stoppedNotifyMs / 2);
    fake.unreachable = false;
    await advance(pollMaxMs);
    fake.unreachable = true;
    await advance(stoppedNotifyMs / 2);
    expect(fake.notifications).toHaveLength(0);
    await advance(stoppedNotifyMs + pollMaxMs);
    expect(fake.notifications.map((n) => n.body)).toEqual([t('desktop.notify.stopped')]);
    await advance(stoppedNotifyMs * 2);
    expect(fake.notifications).toHaveLength(1);
  });

  it('stays while something waits, until the mark counts it', async () => {
    const fake = quietFake();
    fake.status = { ...statusOf([save(titleA, [binding('eden', 'upload_pending')])]), queue_length: 1 };
    render(<App transport={fake} lang="fr" />);
    await advance(waitsRestMs / 2);
    expect(fake.rests).toEqual([]);
    await advance(waitsRestMs);
    expect(fake.rests.length).toBeGreaterThan(0);
  });

  it('goes during a game that holds its save, once the mark it read counts it', async () => {
    const fake = quietFake();
    render(<App transport={fake} lang="fr" />);
    await poll();
    await poll();
    fake.rests = [];
    fake.status = statusOf([save(titleA, [binding('eden', 'local_changes', { cause: 'emulator_running' })])]);
    fake.attention = 'held';
    await rested(fake);
    expect(new Set(fake.rests)).toEqual(new Set(['held']));
  });

  it('stays while a game waits for the choice', async () => {
    const fake = quietFake();
    fake.status = conflicted();
    const entry = conflictEntry(titleB, [conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden' }), conflictVersion({ version_id: versionB })]);
    fake.conflicts = { conflicts: [entry], offline: false };
    fake.launches = [{ launch_id: 'one', waiting: true, conflicts: [entry.key] }];
    render(<App transport={fake} lang="fr" />);
    await screen.findByRole('dialog');
    fake.rests = [];
    await poll();
    await poll();
    expect(fake.rests).toEqual([]);
  });

  it('with a setup left unfinished, tells and goes as well; the setup is back when somebody looks', async () => {
    const fake = quietFake();
    fake.setup = setupState({ setup_pending: true });
    fake.status = conflicted();
    render(<App transport={fake} lang="fr" background />);
    await rested(fake);
    expect(fake.notifications.map((n) => n.body)).toEqual([t('desktop.notify.conflict', { n: 1 })]);
    expect(screen.queryByTestId('onboarding')).toBeNull();
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(await screen.findByTestId('onboarding')).toBeInTheDocument();
  });

  it('goes from a setup whose window was closed, but not before there is an account', async () => {
    const fake = quietFake();
    fake.attention = 'ab12';
    fake.setup = setupState({ setup_pending: true });
    const linked = render(<App transport={fake} lang="fr" />);
    await screen.findByTestId('onboarding');
    await advance(pollHiddenMs * 2);
    expect(fake.rests).toContain('ab12');
    linked.unmount();

    const fresh = quietFake();
    fresh.setup = setupState({ enrolled: false, setup_pending: true });
    render(<App transport={fresh} lang="fr" background />);
    await screen.findByTestId('onboarding');
    await advance(pollHiddenMs * 4);
    expect(fresh.rests).toEqual([]);
  });
});
