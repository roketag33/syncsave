// End-to-end test of the setup (story 4.5, CI only): a real Daemon without
// an account that knows the Service by SYNCSAVE_SERVER_URL, a synthetic
// Eden folder where the Daemon looks by itself, a real Service behind a
// test gateway, Chromium. From the welcome to "Your saves are safe" without
// any field for a path, a password or an email address (E04-REQ-54 to
// E04-REQ-80, INV-20); then a second Daemon joins with a code typed in the
// Devices tab (E04-REQ-57, E04-REQ-83).

import { readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { frenchSetupMessages, Harness, prerequisites } from './harness';

const fr = frenchSetupMessages();
const prereq = prerequisites();
const required = process.env.SYNCSAVE_E2E_REQUIRED === '1';
const settle = { timeout: 90_000 };

function msg(key: string): string {
  return fr[key] ?? key;
}

/** No field of the page takes a password, an email address, a URL or a file. */
async function expectNoSecretField(page: Page) {
  await expect(page.locator('input[type="password"], input[type="email"], input[type="url"], input[type="file"]')).toHaveCount(0);
}

test.describe.serial('setup of the application', () => {
  test.skip('missing' in prereq && !required, 'needs SYNCSAVE_DAEMON_BIN, SYNCSAVE_SERVER_BIN and SYNCSAVE_E2E_DATABASE_URL');
  let harness: Harness | undefined;

  test.beforeAll(async () => {
    if ('missing' in prereq) {
      if (required) throw new Error(`end-to-end prerequisites missing: ${prereq.missing.join(', ')}`);
      return;
    }
    harness = new Harness(prereq, { fresh: true });
    try {
      await harness.start();
    } catch (err) {
      console.error(harness.logs());
      throw err;
    }
  });

  test.afterAll(async () => {
    await harness?.close();
  });

  // eslint-disable-next-line no-empty-pattern -- Playwright needs the fixtures pattern.
  test.afterEach(async ({}, testInfo) => {
    if (harness && testInfo.status !== testInfo.expectedStatus) {
      await testInfo.attach('logs', { body: harness.logs(), contentType: 'text/plain' });
    }
  });

  test('a new player goes from the welcome to the first upload, then links a second device by a code', async ({ page }) => {
    const h = harness!;
    await page.goto(h.appUrl);

    // ECR-10: the welcome only; the reports are off.
    await expect(page.getByRole('heading', { name: msg('desktop.setup.welcome_title').replace('{product}', msg('product.name')) })).toBeVisible(settle);
    await expect(page.getByRole('button', { name: msg('desktop.action.sync_now') })).toHaveCount(0);
    await expect(page.getByTestId('setup-consent')).not.toBeChecked();
    await expectNoSecretField(page);

    // Story 4.6, E04-REQ-85: a licence key the Service does not know is
    // refused with licence.key_invalid; the welcome stays, the field is
    // cleared. The choice closes again before the account is created.
    await page.getByTestId('setup-key').click();
    await page.getByTestId('licence-key-input').fill('SYNT-HETI-CUNK-NOWN');
    await page.getByRole('button', { name: msg('account.key_action') }).click();
    await expect(page.getByTestId('licence-key-error')).toHaveText(msg('licence.key_invalid'), settle);
    await expect(page.getByTestId('licence-key-input')).toHaveValue('');
    await page.getByTestId('setup-key').click();
    await expectNoSecretField(page);
    await page.getByRole('button', { name: msg('account.start') }).click();

    // ECR-11: the Service, tested.
    await page.getByTestId('storage-service').click();

    // ECR-12, ECR-13: the synthetic Eden folder is found by the Daemon.
    await expect(page.getByTestId('detection-emulators')).toContainText('Eden', settle);
    await expectNoSecretField(page);
    await page.getByRole('button', { name: msg('desktop.setup.continue') }).click();

    // ECR-15: success, then the Devices tab.
    const done = page.getByTestId('first-sync-done');
    await expect(done).toContainText(msg('first_sync.done'), settle);
    await expectNoSecretField(page);
    await done.getByRole('button', { name: msg('desktop.setup.add_device') }).click();
    await expect(page.getByTestId('devices-view')).toBeVisible();
    await expect(page.getByTestId('device-row')).toHaveCount(1);

    // A second Daemon, without an account, asks for a code (as its own window would).
    await h.startDeviceDaemon();
    const joined = await h.deviceLocalApi('POST', '/v1/join', {});
    expect(joined.status).toBe(200);
    const code = (joined.json as { pairing_code?: string }).pairing_code ?? '';
    expect(code).toMatch(/^[A-Z0-9]{4}-[A-Z0-9]{4}$/);
    await page.getByTestId('pairing-input').fill(code);
    await page.getByRole('button', { name: msg('desktop.devices.approve') }).click();
    await expect(page.getByTestId('devices-notice')).not.toBeEmpty();

    // The second Device collects its token and takes the storage of the account over.
    await expect
      .poll(async () => ((await h.deviceLocalApi('GET', '/v1/join')).json as { state?: string }).state, settle)
      .toBe('linked');
    const setup = (await h.deviceLocalApi('GET', '/v1/setup')).json as { enrolled: boolean; setup_pending: boolean; storage_needed: boolean };
    expect(setup).toMatchObject({ enrolled: true, setup_pending: true, storage_needed: false });

    // Both Devices in the list (exact names: "Voir mes jeux" also holds "jeux").
    await page.getByRole('button', { name: msg('desktop.tab.games'), exact: true }).click();
    await page.getByRole('button', { name: msg('desktop.tab.devices'), exact: true }).click();
    await expect(page.getByTestId('device-row')).toHaveCount(2, settle);
    // Without the agreement, no request reached the telemetry relay of the
    // Service, though the first upload was measured (INV-19, E04-REQ-62).
    const kept = JSON.parse(readFileSync(path.join(h.stateDir, 'state.json'), 'utf8')) as Record<string, unknown>;
    expect(kept.reports_consent ?? false).toBe(false);
    expect(kept.first_sync_reported ?? false).toBe(false);
    expect('first_sync_duration_ms' in kept || kept.first_sync_interrupted === true || kept.account_saves_listed === true).toBe(true);
    expect(h.telemetryRequests).toBe(0);
  });
});
