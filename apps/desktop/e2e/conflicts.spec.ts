// End-to-end test of the Conflicts at the desktop (CI only): a real Service
// behind a test gateway, the Daemon of this PC, a second Device of the same
// player synchronised from the command line, Chromium.
// E04-REQ-45, E04-REQ-46, E04-REQ-48, E04-REQ-50 to E04-REQ-52, INV-4,
// INV-5, INV-18. Every save and Device is synthetic.

import { existsSync } from 'node:fs';
import path from 'node:path';
import { expect, test, type Page, type Request } from '@playwright/test';
import { enterAsLastPlayer, frenchMessages, Harness, prerequisites, titleId } from './harness';

const fr = frenchMessages();
const prereq = prerequisites();
const required = process.env.SYNCSAVE_E2E_REQUIRED === '1';

// The save may wait for its stability window (10 s) and for the retry of
// the Daemon loop (30 s): allow for both.
const settle = { timeout: 90_000 };
const deviceName = 'E2E Deck';

/** A French message of the catalogue with its arguments. */
function msg(key: string, args: Readonly<Record<string, string>> = {}): string {
  const text = fr[key];
  if (text === undefined) throw new Error(`no French message ${key}`);
  return text.replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (whole, name: string) => args[name] ?? whole);
}

/** Matches a POST of the browser to a route of the local API. */
function post(route: string): (req: Request) => boolean {
  return (req) => req.method() === 'POST' && new URL(req.url()).pathname === `/localapi${route}`;
}

test.describe.serial('Conflicts, history and restoration', () => {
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

  test('a Conflict born from an upload is decided at the desktop, then an older Version is restored', async ({ page }) => {
    test.setTimeout(300_000);
    const h = harness!;
    const game = msg('desktop.games.unnamed', { title_id: titleId });
    let resolutions = 0;
    page.on('request', (req) => {
      if (post('/v1/resolutions')(req)) resolutions++;
    });

    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    // The catch-up sync of the Daemon sends the first content.
    await expect(row(page)).toHaveAttribute('data-state', 'up_to_date', settle);

    // A second Device of the player with the same content: a common base.
    await h.addDevice(deviceName);
    await h.syncDevice();

    // The second Device plays and sends its Version: the sync of the
    // command waits for the stability window itself before it measures.
    h.editDeviceSave();
    await h.syncDevice();

    // This PC plays too, then syncs: the Service opens a Conflict. A toast
    // and the banner tell it; no dialog opens (E04-REQ-48).
    h.editSave();
    await expect(row(page)).toHaveAttribute('data-state', 'local_changes', settle);
    await expect(row(page)).toContainText(msg('state.to_upload'));
    await page.getByRole('button', { name: msg('desktop.action.sync_now') }).click();
    await expect(page.getByTestId('toast').filter({ hasText: msg('desktop.toast.conflict_new', { game }) })).toBeVisible(settle);
    const banner = page.getByTestId('banner-conflicts');
    await expect(banner).toBeVisible();
    const dialog = page.locator('[role=dialog]');
    await expect(dialog).toHaveCount(0);

    // The list: one entry, and no other action than "Decide" (E04-REQ-39).
    await banner.getByRole('button', { name: msg('desktop.action.view_conflicts') }).click();
    const entry = page.getByTestId('conflict-entry');
    await expect(entry).toHaveCount(1, settle);
    await expect(entry).toContainText(game);
    await expect(entry.getByRole('button')).toHaveText([msg('desktop.action.decide')]);
    const decide = entry.getByRole('button', { name: msg('desktop.action.decide') });

    // Two cards, none selected, the choice inactive; Enter decides nothing (INV-4, INV-5).
    await decide.click();
    await expect(dialog).toHaveCount(1);
    await expect(dialog).toBeFocused();
    const radios = dialog.getByRole('radio');
    await expect(radios).toHaveCount(2);
    for (const radio of await radios.all()) await expect(radio).not.toBeChecked();
    const keep = dialog.getByRole('button', { name: msg('conflict.continue') });
    await expect(keep).toBeDisabled();
    // Enter on a checked card decides nothing: only the button decides.
    const first = radios.first();
    await first.check();
    await expect(first).toBeFocused();
    await expect(first).toBeChecked();
    await expect(keep).toBeEnabled();
    await page.keyboard.press('Enter');
    await page.waitForTimeout(500);
    expect(resolutions).toBe(0);
    await expect(dialog).toHaveCount(1);
    await expect(first).toBeChecked();

    // "Later": one postponement, the Conflict stays listed (INV-18).
    const postponed = page.waitForRequest(post('/v1/postponements'));
    await dialog.getByRole('button', { name: msg('conflict.later') }).click();
    await postponed;
    await expect(dialog).toHaveCount(0);
    await expect(entry).toHaveCount(1);

    // Escape: the same.
    await decide.click();
    await expect(dialog).toBeFocused();
    const escaped = page.waitForRequest(post('/v1/postponements'));
    await page.keyboard.press('Escape');
    await escaped;
    await expect(dialog).toHaveCount(0);
    await expect(entry).toHaveCount(1);

    // The player keeps the Version of the second Device.
    await decide.click();
    await dialog.getByRole('radio', { name: msg('conflict.from_device', { device: deviceName }) }).check();
    await expect(keep).toBeEnabled();
    const resolved = page.waitForRequest(post('/v1/resolutions'));
    await keep.click();
    await resolved;
    await expect(dialog).toHaveCount(0, settle);
    await expect(page.getByTestId('toast').filter({ hasText: msg('conflict.done', { device: deviceName }) })).toBeVisible();
    expect(resolutions).toBe(1);

    // The history of the game: the Version not taken comes first (E04-REQ-50).
    await page.getByRole('button', { name: msg('desktop.action.back') }).click();
    await page.getByRole('button', { name: game, exact: true }).click();
    const named = msg('desktop.history.go_back', { name: msg('desktop.playthroughs.main') });
    await page.getByTestId('game-panel').getByRole('button', { name: named }).click();
    const items = page.getByTestId('history-item');
    await expect(items.first()).toContainText(msg('desktop.history.not_taken'), settle);

    // Restore the oldest Version: the dialog has the focus, not its button (E04-REQ-51, E04-REQ-52).
    const oldest = items.last();
    const version = await oldest.getAttribute('data-version');
    expect(version).toBeTruthy();
    await oldest.getByRole('button', { name: msg('conflict.continue') }).click();
    await expect(dialog).toHaveCount(1);
    await expect(dialog.getByRole('heading')).toContainText(msg('restore.confirm').split('{date}')[0] ?? '');
    const confirm = dialog.getByRole('button', { name: msg('conflict.continue') });
    await expect(dialog).toBeFocused();
    await expect(confirm).not.toBeFocused();
    const restored = page.waitForRequest(post('/v1/restorations'));
    await confirm.click();
    expect((await restored).postDataJSON()).toEqual({ adapter: 'eden', title_id: titleId, version });
    await expect(dialog).toHaveCount(0, settle);
    await expect(page.locator(`[data-testid="history-item"][data-version="${version}"]`)).toContainText(
      msg('desktop.history.current'),
      settle,
    );
  });

  // Story 4.3, E04-REQ-103, E04-REQ-104, INV-18: a game started by
  // `syncsave run` while a Conflict is open waits for the choice in the
  // window; "Later" lets it start with the save of this Device and the
  // Conflict stays open.
  test('a game started by syncsave run waits for the choice, then starts on "Later"', async ({ page }) => {
    test.setTimeout(300_000);
    const h = harness!;
    const game = msg('desktop.games.unnamed', { title_id: titleId });
    const witness = path.join(h.dir, 'game-started');

    await page.goto(h.appUrl);
    await enterAsLastPlayer(page);
    await expect(row(page)).toHaveAttribute('data-state', 'up_to_date', settle);

    // A new Conflict: the second Device catches up, plays and sends; this PC plays and syncs.
    await h.syncDevice();
    h.editDeviceSave();
    await h.syncDevice();
    h.editSave();
    await expect(row(page)).toHaveAttribute('data-state', 'local_changes', settle);
    await page.getByRole('button', { name: msg('desktop.action.sync_now') }).click();
    const banner = page.getByTestId('banner-conflicts');
    await expect(banner).toBeVisible(settle);
    const dialog = page.locator('[role=dialog]');
    await expect(dialog).toHaveCount(0);

    // The launcher starts the game: the dialog of the Conflict opens by
    // itself, and the game has not started.
    const ended = h.runGame(witness);
    await expect(dialog).toHaveCount(1, settle);
    await expect(dialog).toContainText(game);
    expect(existsSync(witness)).toBe(false);

    // "Later": one postponement, the game starts, the Conflict stays listed.
    const postponed = page.waitForRequest(post('/v1/postponements'));
    await dialog.getByRole('button', { name: msg('conflict.later') }).click();
    await postponed;
    await expect(dialog).toHaveCount(0);
    const { code, stderr } = await ended;
    expect(code, stderr).toBe(0);
    expect(existsSync(witness)).toBe(true);
    await banner.getByRole('button', { name: msg('desktop.action.view_conflicts') }).click();
    await expect(page.getByTestId('conflict-entry')).toHaveCount(1, settle);
    await expect(dialog).toHaveCount(0);
  });
});
