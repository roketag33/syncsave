// Component tests of ECR-27 (story 4.6, E04-REQ-91 to E04-REQ-93, INV-15)
// against an in-memory Daemon: the screen opens once for each cause of
// suspension, in the variant of its cause, and again from Settings >
// Licence; "Download my saves" synchronises, "Export to a folder" writes
// into the folder picked, "Buy the licence" opens the page of the Daemon's
// link, "Enter a licence key" leads to the key field. Synthetic data only.
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import { licenceSeenStorageKey } from './components/LicencePaused';
import { createTranslator } from './i18n';
import { binding, FakeTransport, licence, purchaseLinkUrl, save, statusOf, titleA } from './test/fixtures';

const t = createTranslator('fr');

type Licence = ReturnType<typeof licence>;

function suspended(cause: string, extra: Partial<Licence> = {}) {
  return statusOf([save(titleA, [binding('eden', 'local_changes', { cause })])], {
    licence: licence({
      upload_suspended: true,
      cause: cause as Licence['cause'],
      licence_state: 'trial_ended',
      trial_days_left: null,
      upload_until: null,
      ...extra,
    }),
  });
}

function start(fake: FakeTransport) {
  const user = userEvent.setup();
  const view = render(<App transport={fake} lang="fr" />);
  return { user, view };
}

describe('ECR-27, the licence suspends the upload', () => {
  it('shows licence.paused once for the end of the trial, then from Settings > Licence (E04-REQ-91)', async () => {
    const fake = new FakeTransport();
    fake.status = suspended('licence_trial_ended');
    const { user, view } = start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    expect(within(dialog).getByTestId('licence-paused-body')).toHaveTextContent(t('licence.paused'));
    expect(within(dialog).getByTestId('licence-paused-body')).toHaveAttribute('data-variant', 'trial_ended');
    await user.click(within(dialog).getByRole('button', { name: t('desktop.action.close') }));
    await waitFor(() => expect(screen.queryByTestId('licence-paused')).toBeNull());
    expect(localStorage.getItem(licenceSeenStorageKey)).toBe('licence_trial_ended');

    // The next statuses, and a new launch, do not show it again.
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(1), { timeout: 4_000 });
    expect(screen.queryByTestId('licence-paused')).toBeNull();
    view.unmount();
    const again = start(fake);
    await screen.findByRole('button', { name: t('desktop.tab.settings') });
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(2));
    expect(screen.queryByTestId('licence-paused')).toBeNull();

    // Settings > Licence opens it again.
    await again.user.click(screen.getByRole('button', { name: t('desktop.tab.settings') }));
    expect(screen.getByTestId('settings-licence-state')).toHaveTextContent(t('account.licence_trial_ended'));
    await again.user.click(screen.getByTestId('settings-show-licence'));
    expect(await screen.findByTestId('licence-paused')).toBeInTheDocument();
  });

  it('shows the screen again for a new cause, in its variant', async () => {
    const fake = new FakeTransport();
    localStorage.setItem(licenceSeenStorageKey, 'licence_trial_ended');
    fake.status = suspended('licence_expired', { licence_state: 'active' });
    start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    expect(within(dialog).getByTestId('licence-paused-body')).toHaveTextContent(t('desktop.licence.unverifiable'));
    // Buying cannot help a device that cannot reach the Service.
    expect(within(dialog).queryByTestId('licence-buy')).toBeNull();
  });

  it.each([
    ['licence_refunded', 'desktop.licence.refunded'],
    ['licence_invalid', 'desktop.licence.unverifiable'],
    ['licence_device_limit', 'desktop.licence.generic'],
    ['licence_no_upload', 'desktop.licence.generic'],
  ])('shows the variant of %s', async (cause, key) => {
    const fake = new FakeTransport();
    fake.status = suspended(cause);
    start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    expect(within(dialog).getByTestId('licence-paused-body')).toHaveTextContent(t(key));
  });

  it('keeps "Download my saves" and the export open (E04-REQ-92, INV-15)', async () => {
    const fake = new FakeTransport();
    fake.status = suspended('licence_trial_ended');
    fake.pickedFolder = '/synthetic/empty-folder';
    const { user } = start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    const syncs = fake.callsTo('POST', '/v1/sync').length;
    await user.click(within(dialog).getByTestId('licence-recover'));
    await waitFor(() => expect(within(dialog).getByTestId('licence-notice')).toHaveTextContent(t('desktop.licence.recover_done')));
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(syncs + 1);

    await user.click(within(dialog).getByTestId('licence-archive'));
    await waitFor(() =>
      expect(within(dialog).getByTestId('licence-notice')).toHaveTextContent(t('desktop.licence.archive_done', { n: 1 })),
    );
    expect(fake.folderPicks).toBe(1);
    expect(fake.callsTo('POST', '/v1/exports').map((c) => c.options.body)).toEqual([{ out: '/synthetic/empty-folder' }]);

    // A folder that holds something: the export says so, nothing else is blocked.
    fake.onExport = async () => {
      throw new LocalApiError(409, 'export_target_not_empty');
    };
    await user.click(within(dialog).getByTestId('licence-archive'));
    expect(await within(dialog).findByTestId('licence-error')).toHaveTextContent(t('desktop.licence.archive_not_empty'));
    expect(within(dialog).getByTestId('licence-recover')).toBeEnabled();

    // A cancelled picker exports nothing.
    fake.pickedFolder = null;
    const exports = fake.callsTo('POST', '/v1/exports').length;
    await user.click(within(dialog).getByTestId('licence-archive'));
    await waitFor(() => expect(fake.folderPicks).toBe(3));
    expect(fake.callsTo('POST', '/v1/exports')).toHaveLength(exports);

    // The games and their history stay reachable once the screen is closed.
    await user.click(within(dialog).getByRole('button', { name: t('desktop.action.close') }));
    expect(await screen.findByRole('button', { name: t('desktop.tab.games') })).toBeInTheDocument();
  });

  it('opens the purchase page of the Daemon (E04-REQ-93)', async () => {
    const fake = new FakeTransport();
    fake.status = suspended('licence_trial_ended');
    const { user } = start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    await user.click(within(dialog).getByTestId('licence-buy'));
    await waitFor(() => expect(fake.opened).toEqual([purchaseLinkUrl]));
  });

  it('leads "Enter a licence key" to the key field of Settings', async () => {
    const fake = new FakeTransport();
    fake.status = suspended('licence_trial_ended');
    const { user } = start(fake);
    const dialog = await screen.findByTestId('licence-paused');
    await user.click(within(dialog).getByTestId('licence-enter-key'));
    await waitFor(() => expect(screen.queryByTestId('licence-paused')).toBeNull());
    expect(await screen.findByTestId('settings-view')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId('licence-key-input')).toHaveFocus());
  });

  it('shows nothing while the upload goes on', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence() });
    start(fake);
    await screen.findByRole('button', { name: t('desktop.tab.settings') });
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(0));
    expect(screen.queryByTestId('licence-paused')).toBeNull();
  });
});
