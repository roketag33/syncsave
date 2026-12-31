// The new version the Daemon found: one banner, one button, a game that
// postpones it, the notification once per version, the choice in Settings.
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import type { StatusResult } from './api/client';
import { installingMs } from './hooks/useAppUpdate';
import { createTranslator } from './i18n';
import { binding, deferred, FakeTransport, save, statusOf, titleA } from './test/fixtures';

const t = createTranslator('fr');
type Update = NonNullable<StatusResult['update']>;

function withUpdate(update: Partial<Update> = {}, extra: Partial<StatusResult> = {}): StatusResult {
  return statusOf([save(titleA, [binding('eden', 'up_to_date')])], {
    update: { available_version: '0.2.0', automatic: true, waiting: false, ready: false, ...update },
    ...extra,
  });
}

function fakeWith(status: StatusResult): FakeTransport {
  const fake = new FakeTransport();
  fake.status = status;
  return fake;
}

async function repoll() {
  await act(async () => {
    document.dispatchEvent(new Event('visibilitychange'));
  });
}

const applies = (fake: FakeTransport) => fake.callsTo('POST', '/v1/update/apply');

beforeEach(() => localStorage.clear());
afterEach(() => {
  vi.useRealTimers();
});

describe('the update banner', () => {
  it('says nothing without a new version, nor with a Daemon that does not know', async () => {
    const fake = fakeWith(statusOf([save(titleA, [binding('eden', 'up_to_date')])]));
    render(<App transport={fake} lang="fr" />);
    await screen.findAllByTestId('game-row');
    expect(screen.queryByTestId('banner-update')).toBeNull();
    fake.status = withUpdate({ available_version: undefined });
    await repoll();
    expect(screen.queryByTestId('banner-update')).toBeNull();
    expect(fake.notifications).toEqual([]);
  });

  it('installs with one press, and shows how far it is', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(withUpdate());
    const answer = deferred<unknown>();
    fake.onUpdateApply = () => answer.promise;
    render(<App transport={fake} lang="fr" />);
    const banner = await screen.findByTestId('banner-update');
    expect(banner).toHaveTextContent(t('desktop.update.available'));
    expect(within(banner).getAllByRole('button')).toHaveLength(1);
    await user.click(within(banner).getByRole('button', { name: t('desktop.update.apply') }));
    expect(screen.getByTestId('banner-update')).toHaveTextContent(t('desktop.update.preparing'));
    expect(within(screen.getByTestId('banner-update')).queryByRole('button')).toBeNull();

    fake.status = withUpdate({}, { update_progress: { version: '0.2.0', received_bytes: 25, size_bytes: 100 } });
    await repoll();
    const progress = await screen.findByRole('progressbar', { name: t('desktop.update.downloading') });
    expect(progress).toHaveAttribute('value', '25');
    expect(progress).toHaveAttribute('max', '100');

    fake.status = withUpdate();
    await repoll();
    await waitFor(() => expect(screen.getByTestId('banner-update')).toHaveAttribute('data-state', 'installing'));
    await act(async () => answer.resolve({ state: 'installed', restart_required: true }));
    expect(screen.getByTestId('banner-update')).toHaveTextContent(t('desktop.update.installing'));
    // What a player asks carries no option: the window comes back.
    expect(applies(fake).map((c) => c.options.body)).toEqual([undefined]);
  });

  it('gives the button back when nothing closed the application', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const fake = fakeWith(withUpdate());
    render(<App transport={fake} lang="fr" />);
    await user.click(await screen.findByRole('button', { name: t('desktop.update.apply') }));
    await waitFor(() => expect(screen.getByTestId('banner-update')).toHaveAttribute('data-state', 'installing'));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(installingMs);
    });
    expect(screen.getByRole('button', { name: t('desktop.update.apply') })).toBeInTheDocument();
  });

  it('waits for the end of a game, then goes on by itself, once', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(withUpdate());
    fake.onUpdateApply = async () => {
      fake.status = withUpdate({ waiting: true });
      return { state: 'postponed', code: 'update_game_running' };
    };
    render(<App transport={fake} lang="fr" />);
    await user.click(await screen.findByRole('button', { name: t('desktop.update.apply') }));
    await waitFor(() => expect(screen.getByTestId('banner-update')).toHaveTextContent(t('desktop.update.waiting')));
    await repoll();
    expect(applies(fake)).toHaveLength(1);

    fake.onUpdateApply = async () => ({ state: 'installed', restart_required: true });
    fake.status = withUpdate({ waiting: true, ready: true });
    await repoll();
    await waitFor(() => expect(applies(fake)).toHaveLength(2));
    await repoll();
    await repoll();
    expect(applies(fake)).toHaveLength(2);
  });

  it('never installs an automatic version under the eyes of the player', async () => {
    const fake = fakeWith(withUpdate({ ready: true }));
    render(<App transport={fake} lang="fr" />);
    await screen.findByTestId('banner-update');
    await repoll();
    await repoll();
    expect(applies(fake)).toEqual([]);
  });

  it('says why it did not work, with the button to try again', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(withUpdate());
    fake.onUpdateApply = async () => ({ state: 'refused', code: 'update_digest_mismatch' });
    render(<App transport={fake} lang="fr" />);
    await user.click(await screen.findByRole('button', { name: t('desktop.update.apply') }));
    await waitFor(() => expect(screen.getByTestId('banner-update')).toHaveTextContent(t('desktop.cause.update_corrupted')));
    // An answer that took too long is no failure: the Daemon goes on.
    fake.onUpdateApply = async () => {
      throw new LocalApiError(504, 'daemon_timeout');
    };
    await user.click(screen.getByRole('button', { name: t('desktop.update.apply') }));
    await waitFor(() => expect(screen.getByTestId('banner-update')).toHaveAttribute('data-state', 'available'));
  });
});

describe('the notification of a new version', () => {
  it('comes once per version, across windows', async () => {
    const fake = fakeWith(withUpdate());
    const first = render(<App transport={fake} lang="fr" />);
    await waitFor(() => expect(fake.notifications.map((n) => n.body)).toEqual([t('desktop.notify.update_auto')]));
    await repoll();
    first.unmount();
    const second = render(<App transport={fake} lang="fr" background />);
    await screen.findByTestId('banner-update');
    await repoll();
    expect(fake.notifications).toHaveLength(1);
    second.unmount();

    fake.status = withUpdate({ available_version: '0.3.0', automatic: false });
    render(<App transport={fake} lang="fr" background />);
    await waitFor(() => expect(fake.notifications.map((n) => n.body)).toEqual([t('desktop.notify.update_auto'), t('desktop.notify.update')]));
  });
});

describe('the choice in Settings', () => {
  it('is on by default and goes to the Daemon', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(withUpdate({ available_version: undefined }));
    render(<App transport={fake} lang="fr" />);
    await screen.findAllByTestId('game-row');
    await user.click(screen.getByTestId('tab-settings'));
    const box = await screen.findByRole('checkbox', { name: t('desktop.settings.update_auto') });
    expect(box).toBeChecked();
    await user.click(box);
    await waitFor(() => expect(box).not.toBeChecked());
    expect(fake.callsTo('POST', '/v1/update/settings').map((c) => c.options.body)).toEqual([{ automatic: false }]);
    fake.onUpdateSettings = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    await user.click(box);
    expect(await screen.findByText(t('desktop.settings.update_auto_error'))).toBeInTheDocument();
    expect(box).not.toBeChecked();
  });

  it('is not offered by a Daemon that does not know', async () => {
    const user = userEvent.setup();
    const fake = fakeWith(statusOf([save(titleA, [binding('eden', 'up_to_date')])]));
    render(<App transport={fake} lang="fr" />);
    await screen.findAllByTestId('game-row');
    await user.click(screen.getByTestId('tab-settings'));
    await screen.findByTestId('settings-about');
    expect(screen.queryByTestId('settings-auto-update')).toBeNull();
  });
});
