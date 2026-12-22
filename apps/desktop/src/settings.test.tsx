// Component tests of the Settings tab (story 4.6, ECR-26, E04-REQ-86 to
// E04-REQ-90, E04-REQ-93) against an in-memory Daemon: every section, the
// language changed without a restart, the reports withdrawn (INV-19), the
// licence with the days left counted by the Service (INV-16), the account
// space and the purchase page opened with the link the Daemon gave, the
// start with the session, the licence key that never stays anywhere
// (INV-20). Synthetic data only.
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import { createTranslator, storageKey, type Lang } from './i18n';
import { accountLinkUrl, FakeTransport, licence, purchaseLinkUrl, setupState, statusOf } from './test/fixtures';

const fr = createTranslator('fr');
const es = createTranslator('es');

async function openSettings(fake: FakeTransport, lang: Lang = 'fr') {
  const user = userEvent.setup();
  render(<App transport={fake} lang={lang} />);
  const t = createTranslator(lang);
  await user.click(await screen.findByRole('button', { name: t('desktop.tab.settings') }));
  await screen.findByTestId('settings-view');
  return user;
}

describe('Settings tab (ECR-26)', () => {
  it('shows the language, the start with the session, the reports, the account, the licence, the storage and about', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence() });
    await openSettings(fake);
    for (const id of ['language', 'startup', 'reports', 'account', 'licence', 'storage', 'about']) {
      expect(screen.getByTestId(`settings-${id}`)).toBeInTheDocument();
    }
    expect(screen.getByRole('heading', { name: fr('desktop.settings.title') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: fr('desktop.tab.settings') })).toHaveAttribute('aria-current', 'page');
    expect(await screen.findByTestId('settings-storage-state')).toHaveTextContent(fr('desktop.settings.storage_connected'));
    expect(await screen.findByTestId('settings-version')).toHaveTextContent(fr('desktop.settings.version', { version: '0.1.0' }));
  });

  // E08-REQ-47, E08-REQ-62: shown only when the Service offers it; the
  // browser opens, then the state follows without any input here.
  it('connects Google Drive from the settings', async () => {
    const fake = new FakeTransport();
    fake.onStorage = async () => ({ state: 'not_connected', offered_kinds: ['webdav', 'google_drive'] });
    const user = await openSettings(fake);
    await user.click(await screen.findByTestId('settings-connect-gdrive'));
    await waitFor(() => expect(fake.opened).toEqual([accountLinkUrl]));
    fake.onStorage = async () => ({ state: 'connected', kind: 'google_drive', account_label: 'player@example.test' });
    await waitFor(
      () => expect(screen.getByTestId('settings-storage-state')).toHaveTextContent(fr('desktop.settings.storage_gdrive_connected')),
      { timeout: 5000 },
    );
    expect(screen.getByTestId('settings-storage')).toHaveTextContent('player@example.test');
    expect(screen.queryByTestId('settings-connect-gdrive')).toBeNull();
  }, 10_000);

  it('hides Google Drive when the Service does not offer it, and offers to reconnect a withdrawn access', async () => {
    const fake = new FakeTransport();
    fake.onStorage = async () => ({ state: 'not_connected', offered_kinds: ['webdav'] });
    await openSettings(fake);
    expect(await screen.findByTestId('settings-storage-state')).toHaveTextContent(fr('desktop.settings.storage_not_connected'));
    expect(screen.queryByTestId('settings-connect-gdrive')).toBeNull();
    cleanup();
    const other = new FakeTransport();
    other.onStorage = async () => ({ state: 'error', code: 'storage_auth_failed', kind: 'google_drive', offered_kinds: ['google_drive'] });
    await openSettings(other);
    expect(await screen.findByTestId('settings-connect-gdrive')).toHaveTextContent(fr('desktop.settings.storage_gdrive_reconnect'));
  });

  it('asks for an update when the storage of the account is of an unknown kind (E08-REQ-61)', async () => {
    const fake = new FakeTransport();
    fake.onStorage = async () => ({ state: 'error', code: 'storage_kind_unsupported' });
    await openSettings(fake);
    expect(await screen.findByTestId('settings-storage-state')).toHaveTextContent(fr('desktop.cause.storage_kind_unsupported'));
    expect(screen.queryByTestId('settings-connect-gdrive')).toBeNull();
  });

  it('changes every text to French then Spanish, without a restart (E04-REQ-87)', async () => {
    const fake = new FakeTransport();
    const user = await openSettings(fake, 'en');
    const en = createTranslator('en');
    expect(screen.getByRole('heading', { name: en('desktop.settings.title') })).toBeInTheDocument();
    await user.selectOptions(screen.getByTestId('settings-language-select'), 'fr');
    expect(await screen.findByRole('heading', { name: fr('desktop.settings.section_account') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: fr('desktop.tab.games') })).toBeInTheDocument();
    await user.selectOptions(screen.getByTestId('settings-language-select'), 'es');
    expect(await screen.findByRole('heading', { name: es('desktop.settings.section_account') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: es('desktop.tab.settings') })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('button', { name: es('desktop.action.sync_now') })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('es');
    expect(localStorage.getItem(storageKey)).toBe('es');
    // The same window: the setup was read once, no restart.
    expect(fake.callsTo('GET', '/v1/setup')).toHaveLength(1);
  });

  it('withdraws the agreement to the reports (E04-REQ-88, INV-19)', async () => {
    const fake = new FakeTransport();
    fake.setup = setupState({ reports_consent: true });
    const user = await openSettings(fake);
    const box = screen.getByTestId('settings-consent');
    expect(box).toBeChecked();
    await user.click(box);
    await waitFor(() => expect(fake.callsTo('POST', '/v1/setup/consent').map((c) => c.options.body)).toEqual([{ consent: false }]));
    await waitFor(() => expect(screen.getByTestId('settings-consent')).not.toBeChecked());
  });

  it('keeps the box as the Daemon keeps it when the withdrawal fails', async () => {
    const fake = new FakeTransport();
    fake.setup = setupState({ reports_consent: true });
    fake.onConsent = async () => {
      throw new LocalApiError(500, 'internal_error');
    };
    const user = await openSettings(fake);
    await user.click(screen.getByTestId('settings-consent'));
    expect(await screen.findByTestId('settings-consent-error')).toHaveTextContent(fr('desktop.settings.reports_error'));
    expect(screen.getByTestId('settings-consent')).toBeChecked();
  });

  it('shows the licence state and the days of trial the Service counted (E04-REQ-89)', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence({ trial_days_left: 11 }) });
    await openSettings(fake);
    expect(await screen.findByTestId('settings-trial-days')).toHaveTextContent(fr('account.trial_days_left', { days: 11 }));
    expect(screen.getByTestId('settings-licence-state')).toHaveTextContent(fr('account.licence_trial'));
  });

  it('says only that the Service checks the licence when this Daemon does not', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], {
      licence: { checked: false, upload_suspended: false, expires_at: null, upload_until: null, hosting_until: null },
    });
    await openSettings(fake);
    expect(screen.getByTestId('settings-licence-state')).toHaveTextContent(fr('desktop.settings.licence_unknown'));
    expect(screen.queryByTestId('settings-trial-days')).toBeNull();
  });

  it('opens the account space and the purchase page with the links of the Daemon (E04-REQ-90, E04-REQ-93)', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence() });
    const user = await openSettings(fake);
    await user.click(screen.getByTestId('settings-open-account'));
    await waitFor(() => expect(fake.opened).toEqual([accountLinkUrl]));
    expect(fake.callsTo('POST', '/v1/account/link')).toHaveLength(1);
    await user.click(screen.getByTestId('settings-buy'));
    await waitFor(() => expect(fake.opened).toEqual([accountLinkUrl, purchaseLinkUrl]));
    expect(fake.callsTo('POST', '/v1/purchases')).toHaveLength(1);
  });

  it('offers the purchase only for a trial, an ended trial, a refund or a suspended upload', async () => {
    const cases: [Parameters<typeof licence>[0], boolean][] = [
      [{ licence_state: 'trial' }, true],
      [{ licence_state: 'trial_ended' }, true],
      [{ licence_state: 'refunded' }, true],
      [{ licence_state: 'active', upload_suspended: true }, true],
      [{ licence_state: 'active' }, false],
      [{ licence_state: 'preordered' }, false],
      [{ checked: false, licence_state: undefined }, false],
    ];
    for (const [extra, shown] of cases) {
      const fake = new FakeTransport();
      fake.status = statusOf([], { licence: licence(extra) });
      await openSettings(fake);
      expect(screen.queryByTestId('settings-buy') !== null).toBe(shown);
      cleanup();
    }
  });

  it('says when the Service sells nothing yet, and when the shell refuses a link', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence() });
    fake.onPurchaseLink = async () => {
      throw new LocalApiError(503, 'purchase_unavailable');
    };
    const user = await openSettings(fake);
    await user.click(screen.getByTestId('settings-buy'));
    expect(await screen.findByTestId('settings-link-error')).toHaveTextContent(fr('desktop.licence.purchase_unavailable'));
    expect(fake.opened).toEqual([]);
    fake.openUrlFailure = new LocalApiError(0, 'invalid_url');
    await user.click(screen.getByTestId('settings-open-account'));
    await waitFor(() => expect(screen.getByTestId('settings-link-error')).toHaveTextContent(fr('desktop.settings.link_error')));
  });

  it('turns the start with the session off, and hides it where the shell cannot set it', async () => {
    const fake = new FakeTransport();
    const user = await openSettings(fake);
    const box = await screen.findByTestId('settings-autostart');
    expect(box).toBeChecked();
    await user.click(box);
    await waitFor(() => expect(fake.autostartSets).toEqual([false]));
    await waitFor(() => expect(screen.getByTestId('settings-autostart')).not.toBeChecked());
  });

  it('has no start with the session where it is not supported', async () => {
    const fake = new FakeTransport();
    fake.autostartState = { supported: false, enabled: false };
    await openSettings(fake);
    await screen.findByTestId('settings-version');
    expect(screen.queryByTestId('settings-startup')).toBeNull();
  });

  it('attaches a licence key, then forgets it (INV-20)', async () => {
    const fake = new FakeTransport();
    fake.status = statusOf([], { licence: licence() });
    const user = await openSettings(fake);
    const form = screen.getByTestId('licence-key-form');
    const input = within(form).getByTestId('licence-key-input');
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('autocomplete', 'off');
    expect(input).toHaveAttribute('spellcheck', 'false');
    const key = 'SYNT-HETI-CKEY-0001';
    await user.type(input, key);
    await user.click(within(form).getByRole('button', { name: fr('account.key_action') }));
    expect(await screen.findByTestId('licence-key-done')).toHaveTextContent(fr('account.done_key_attached'));
    expect(fake.callsTo('POST', '/v1/licence/key').map((c) => c.options.body)).toEqual([{ licence_key: key }]);
    expect(input).toHaveValue('');
    // The key is nowhere else: no storage, no call of the shell, no other request.
    for (let i = 0; i < localStorage.length; i++) {
      expect(localStorage.getItem(localStorage.key(i) ?? '') ?? '').not.toContain(key);
    }
    expect(JSON.stringify([fake.opened, fake.notifications, fake.titles, fake.trays])).not.toContain(key);
    const others = fake.calls.filter((c) => c.path !== '/v1/licence/key');
    expect(JSON.stringify(others)).not.toContain(key);
    expect(document.body.textContent ?? '').not.toContain(key);
  });
});
