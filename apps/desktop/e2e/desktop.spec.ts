// End-to-end tests of the desktop interface in the browser mode (CI only):
// a real Daemon, a real Service behind a test gateway, Chromium.
// E04-REQ-05, E04-REQ-11 to E04-REQ-14, INV-9, OKR-3.

import { existsSync, readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { enterAsLastPlayer, frenchMessages, Harness, prerequisites, titleId } from './harness';

const fr = frenchMessages();
const prereq = prerequisites();
const required = process.env.SYNCSAVE_E2E_REQUIRED === '1';

// The save may wait for its stability window (10 s) and for the retry of
// the Daemon loop (30 s): allow for both.
const settle = { timeout: 90_000 };

test.describe.serial('desktop interface', () => {
  test.skip('missing' in prereq && !required, 'needs SYNCSAVE_DAEMON_BIN, SYNCSAVE_SERVER_BIN and SYNCSAVE_E2E_DATABASE_URL');
  let harness: Harness | undefined;

  test.beforeAll(async () => {
    if ('missing' in prereq) {
      if (required) throw new Error(`end-to-end prerequisites missing: ${prereq.missing.join(', ')}`);
      return;
    }
    harness = new Harness(prereq);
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

  function row(page: Page) {
    return page.getByTestId('game-row').filter({ hasText: titleId });
  }

  async function expectUpToDate(page: Page) {
    await expect(row(page)).toHaveAttribute('data-state', 'up_to_date', settle);
    await expect(page.getByTestId('global-status')).toContainText(fr['desktop.status.ok'] ?? 'desktop.status.ok', settle);
  }

  test('Sync now sends a changed save (E04-REQ-11)', async ({ page }) => {
    const h = harness!;
    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    await expect(page).toHaveTitle(fr['product.name'] ?? '');
    // The catch-up sync of the Daemon sends the first content.
    await expectUpToDate(page);

    h.editSave();
    await expect(row(page)).toHaveAttribute('data-state', 'local_changes', settle);
    await expect(row(page)).toContainText(fr['state.to_upload'] ?? 'state.to_upload');

    const syncs: string[] = [];
    page.on('request', (req) => {
      if (req.method() === 'POST' && new URL(req.url()).pathname === '/localapi/v1/sync') syncs.push(req.url());
    });
    await page.getByRole('button', { name: fr['desktop.action.sync_now'] }).click();
    await expectUpToDate(page);
    expect(syncs.length).toBeGreaterThanOrEqual(1);
  });

  test('a failure stays in Problems until it passes (E04-REQ-12 to 14, INV-9)', async ({ page }) => {
    const h = harness!;
    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    await expectUpToDate(page);

    // The Service stops; its gateway answers 502, as Traefik would.
    await h.stopService();
    h.editSave();
    await expect(row(page)).toHaveAttribute('data-state', 'local_changes', settle);
    await page.getByRole('button', { name: fr['desktop.action.sync_now'] }).click();

    const banner = page.getByTestId('banner-problems');
    await expect(banner).toBeVisible(settle);
    await banner.getByRole('button', { name: fr['desktop.action.view_problems'] }).click();
    const entry = page.locator('[data-testid="problem"][data-cause="storage_error"]');
    await expect(entry).toBeVisible();
    await expect(entry).toContainText(fr['desktop.cause.storage_error'] ?? 'desktop.cause.storage_error');
    await expect(entry).toContainText(fr['desktop.problems.consequence_kept'] ?? 'desktop.problems.consequence_kept');
    const retry = entry.getByRole('button', { name: fr['desktop.action.retry'] });
    await expect(retry).toBeVisible();

    // A toast never carries a failure alone: each one has its entry (an
    // information toast has none).
    for (const toast of await page.locator('[data-testid="toast"][data-problem]').all()) {
      const id = await toast.getAttribute('data-problem');
      await expect(page.locator(`[data-testid="problem"][data-problem-id="${id}"]`)).toHaveCount(1);
    }

    // The Service comes back; the player retries. The Daemon may also retry
    // on its own (every 30 s): the entry goes either way.
    await h.startService();
    await retry.click({ timeout: 5_000 }).catch(() => undefined);
    await expect(page.locator('[data-testid="problem"][data-cause="storage_error"]')).toHaveCount(0, settle);
    await expect(page.getByTestId('problems-empty')).toBeVisible();
    await page.getByRole('button', { name: fr['desktop.action.back'] }).click();
    await expectUpToDate(page);
  });

  // AD-25: the player, then the game, then the save, which is named first.
  test('a player is added, then a save with a name, and the first one comes back', async ({ page }) => {
    const h = harness!;
    const first = readFileSync(h.saveFile);
    const slot = (name: string) => page.getByTestId('playthrough').filter({ hasText: name });
    const active = fr['desktop.playthroughs.active'] ?? '';
    await page.goto(h.appUrl);

    // A second player: added, not chosen.
    await expect(page.getByTestId('who')).toBeVisible();
    await page.getByRole('button', { name: fr['desktop.profiles.add'] }).click();
    await page.keyboard.type('Zoé');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('player').filter({ hasText: 'Zoé' })).toBeFocused(settle);
    await page.getByTestId('player').first().click();
    await expect(page.getByTestId('change-player')).toContainText(fr['desktop.profiles.main'] ?? '');

    // Its game is chosen on the shelf; under it, its save says when and where it was made.
    await expectUpToDate(page);
    await expect(row(page).getByRole('button')).toHaveAttribute('aria-current', 'true');
    await expect(slot(fr['desktop.playthroughs.main'] ?? '')).toContainText(fr['desktop.playthroughs.here'] ?? '', settle);
    await expect(slot(fr['desktop.playthroughs.main'] ?? '')).toContainText(active);

    // A new one, from the beginning: no name, no save.
    await page.getByRole('button', { name: fr['desktop.playthroughs.add'] }).click();
    const create = page.getByRole('button', { name: fr['desktop.playthroughs.create'] });
    await expect(create).toBeDisabled();
    await page.keyboard.type('Sans mourir');
    await create.click();
    await expect(slot('Sans mourir')).toContainText(active, settle);
    expect(existsSync(h.saveFile)).toBe(false);

    // The first one is back, byte for byte.
    await slot(fr['desktop.playthroughs.main'] ?? '').getByRole('button').click();
    await page
      .getByTestId('game-panel')
      .getByRole('button', { name: fr['desktop.play.use_only'] })
      .click();
    await expect(slot(fr['desktop.playthroughs.main'] ?? '')).toContainText(active, settle);
    expect(readFileSync(h.saveFile).equals(first)).toBe(true);
  });

  // The shelf: the player, the game, another save, "Play", with a fake
  // emulator. Nothing tells which file is the game: the emulator opens on its list.
  test('"Play" puts another save in place, then opens the emulator this device saw run', async ({ page }) => {
    test.setTimeout(300_000);
    const h = harness!;
    const first = readFileSync(h.saveFile);
    const starts = () => (existsSync(h.emulatorStarts) ? readFileSync(h.emulatorStarts, 'utf8').split('\n').length - 1 : 0);
    const slot = (name: string) => page.getByTestId('playthrough').filter({ hasText: name });
    const outcome = page.getByTestId('play-outcome');
    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    await expectUpToDate(page);

    // The emulator never ran here: the window says what to do, and nothing opens.
    await expect(page.getByTestId('play')).toHaveText((fr['desktop.play.open_emulator'] ?? '').replace('{emulator}', 'Eden'), settle);
    await page.getByTestId('play').click();
    await expect(outcome).toHaveAttribute('data-outcome', 'no_program', settle);
    await expect(page.getByTestId('play')).toHaveCount(0);
    expect(starts()).toBe(0);

    // The player opens it once: from then on, this device knows.
    await h.playOnceInEmulator();
    expect(starts()).toBe(1);
    await slot('Sans mourir').getByRole('button').click();
    await expect(slot('Sans mourir').getByRole('button')).toHaveAttribute('aria-pressed', 'true');
    expect(readFileSync(h.saveFile).equals(first)).toBe(true);
    await page.getByTestId('play').click();
    await expect(outcome).toHaveAttribute('data-outcome', 'opened_emulator', settle);
    await expect.poll(starts, settle).toBe(2);
    await expect(slot('Sans mourir')).toHaveAttribute('aria-current', 'true', settle);
    expect(existsSync(h.saveFile)).toBe(false);

    // While it runs, no second one opens and no save changes place.
    const main = fr['desktop.playthroughs.main'] ?? '';
    await slot(main).getByRole('button').click();
    await page.getByTestId('play').click();
    await expect(outcome).toHaveAttribute('data-outcome', 'emulator_open', settle);
    expect(starts()).toBe(2);
    expect(existsSync(h.saveFile)).toBe(false);

    // The first save comes back, byte for byte, once the emulator is closed.
    await expect(async () => {
      await page.getByTestId('play').click();
      await expect(outcome).toHaveAttribute('data-outcome', 'opened_emulator', { timeout: 10_000 });
    }).toPass(settle);
    await expect(slot(main)).toHaveAttribute('aria-current', 'true', settle);
    expect(readFileSync(h.saveFile).equals(first)).toBe(true);
  });

  test('the player restarts a stopped Daemon (E04-REQ-05)', async ({ page }) => {
    const h = harness!;
    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    await expectUpToDate(page);

    await h.stopDaemon();
    const stopped = page.getByTestId('daemon-stopped');
    await expect(stopped).toBeVisible();
    await expect(stopped).toContainText(fr['desktop.stopped.title'] ?? 'desktop.stopped.title');

    await stopped.getByRole('button', { name: fr['desktop.action.restart_daemon'] }).click();
    await expect(stopped).toBeHidden();
    await expectUpToDate(page);
  });
});
