// Story 5.3: without a valid licence, the player gets the saves back with
// the controller. One test per line of the matrix of the plan, played by
// controller events alone against the fake backend.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { LicenceStatus, Outcome, RecoverCounts, StatusResult } from './backend';
import { Controller } from './controller';
import { createTranslator } from './i18n';
import type { Button } from './model/gamepad';
import { PanelState, type RowKind } from './model/panelstate';
import {
  FakeBackend,
  FakeScreen,
  FakeSteam,
  ManualTimers,
  accountUrl,
  decodeQr,
  deferred,
  flush,
  globalTimers,
  ok,
  purchaseUrl,
  sevenSaves,
  threeVersions,
} from './testing';

const en = createTranslator('en');
const here = fileURLToPath(new URL('.', import.meta.url));
/** A non-Steam shortcut: app id 1234, low half 0x02000000. */
const GAME = String((1234n << 32n) | 0x02000000n);

function withLicence(licence: LicenceStatus | undefined): StatusResult {
  return { ...sevenSaves(), licence };
}

const suspended = (cause: string): LicenceStatus => ({
  checked: true,
  upload_suspended: true,
  cause,
  licence_state: cause === 'licence_refunded' ? 'refunded' : 'trial_ended',
  expires_at: '2027-01-10T12:00:00Z',
  upload_until: null,
  hosting_until: null,
  trial_days_left: null,
  hosting_ended: false,
  hosting_kept_until: null,
});

async function rig(backend = new FakeBackend()) {
  const timers = new ManualTimers();
  const screen = new FakeScreen();
  const controller = new Controller({ backend, steam: new FakeSteam(), screen, timers });
  await controller.start();
  const panel = new PanelState({ backend, timers, lang: () => 'en', decide: (entries) => controller.decide(entries, 'panel') });
  const tap = async (button: Button) => {
    panel.button({ button, down: true });
    panel.button({ button, down: false });
    await flush();
  };
  const focusOn = async (kind: RowKind) => {
    const target = panel.view().rows.findIndex((r) => r.kind === kind);
    if (target < 0) throw new Error(`no row ${kind}`);
    while (panel.view().focus !== target) await tap(panel.view().focus < target ? 'down' : 'up');
  };
  return { backend, timers, screen, controller, panel, tap, focusOn };
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('licence screen', () => {
  it('E05-REQ-62: trial ended, then refunded: the licence screen heads the panel with the text of the cause', async () => {
    const backend = new FakeBackend();
    let licence = suspended('licence_trial_ended');
    backend.statusAnswer = () => ({ ok: true, result: withLicence(licence) });
    const r = await rig(backend);
    await r.panel.load();
    let view = r.panel.view();
    expect(view.licence).toEqual({ title: en('decky.licence.title'), text: en('licence.paused'), tone: 'attention' });
    expect(view.rows.slice(0, 3).map((x) => x.kind)).toEqual(['recover', 'buy', 'sync']);
    expect(view.rows[0]?.label).toBe(en('decky.licence.recover'));
    expect(view.rows[1]?.label).toBe(en('decky.licence.buy'));
    expect(view.focus).toBe(0);

    licence = suspended('licence_refunded');
    await r.panel.load();
    expect(r.panel.view().licence?.text).toBe(en('account.licence_refunded'));

    licence = suspended('licence_expired');
    await r.panel.load();
    view = r.panel.view();
    expect(view.licence?.text).toBe(en('decky.licence.unverifiable'));
    // Buying does not lift a token that cannot be checked: reconnecting does.
    expect(view.rows.map((x) => x.kind)).not.toContain('buy');

    licence = suspended('licence_of_tomorrow');
    await r.panel.load();
    expect(r.panel.view().licence?.text).toBe(en('decky.licence.paused_other'));
  });

  it('E05-REQ-62: the hosted option ended: its variant with the date, without a suspended upload', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({
      ok: true,
      result: withLicence({ checked: true, upload_suspended: false, licence_state: 'active', hosting_ended: true, hosting_kept_until: '2027-03-01T00:00:00Z' }),
    });
    const r = await rig(backend);
    await r.panel.load();
    const view = r.panel.view();
    expect(view.licence?.text).toBe(en('hosting.ended', { date: 'March 1, 2027' }));
    expect(view.rows.slice(0, 2).map((x) => x.label)).toEqual([en('decky.licence.recover'), en('decky.licence.renew')]);
    // The purchase screen says what its row said.
    await r.focusOn('buy');
    await r.tap('A');
    expect(r.panel.view().title).toBe(en('decky.licence.renew'));
    expect(r.panel.view().link?.url).toBe(purchaseUrl);
    await r.tap('B');
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    await r.panel.load();
    await r.focusOn('buy');
    await r.tap('A');
    expect(r.panel.view().title).toBe(en('decky.licence.buy_title'));
  });

  it('E05-REQ-63: a token valid offline shows no licence screen, and no licence toast at the gate nor at the exit', async () => {
    vi.useFakeTimers();
    const backend = new FakeBackend();
    const valid: LicenceStatus = {
      checked: true,
      upload_suspended: false,
      licence_state: 'active',
      expires_at: '2026-12-21T12:00:00Z',
      upload_until: '2026-12-21T12:00:00Z',
      hosting_until: null,
      trial_days_left: null,
      hosting_ended: false,
      hosting_kept_until: null,
    };
    backend.statusAnswer = () => ({ ok: true, result: { ...withLicence(valid), offline: true } });
    backend.finishAnswer = () => ok([{ state: 'upload_pending' }]);
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().licence).toBeUndefined();
    expect(r.panel.view().rows.map((x) => x.kind)).not.toContain('recover');

    // No licence in the status at all: nothing either.
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    await r.panel.load();
    expect(r.panel.view().licence).toBeUndefined();

    const steam = new FakeSteam();
    const screen = new FakeScreen();
    const controller = new Controller({ backend, steam, screen, timers: globalTimers });
    await controller.start();
    steam.launch(GAME);
    await vi.advanceTimersByTimeAsync(0);
    steam.terminate(GAME);
    await vi.advanceTimersByTimeAsync(0);
    expect(screen.toasts).toEqual([en('decky.toast.upload_pending')]);
    expect(screen.toasts.join(' ')).not.toMatch(/licen/i);
    controller.stop();
  });
});

describe('buy and account space', () => {
  it('E05-REQ-64, E05-REQ-65: "Buy the licence" shows the address and its QR code, and nothing to pay with', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('buy');
    await r.tap('A');
    const view = r.panel.view();
    expect(view.depth).toBe(1);
    expect(view.title).toBe(en('decky.licence.buy_title'));
    expect(backend.calls.filter((c) => c === 'purchaseLink')).toHaveLength(1);
    expect(view.link?.url).toBe(purchaseUrl);
    expect(view.link?.prompt).toBe(en('decky.licence.buy_body'));
    expect(view.link?.expires).toMatch(/^Valid until /);
    expect(decodeQr(view.link?.modules ?? [])).toBe(purchaseUrl);
    // E05-REQ-65: no row, no field, no action of payment.
    expect(view.rows).toEqual([]);
    expect(view.help.map((h) => h.button)).toEqual(['B']);
    const shown = JSON.stringify({ ...view, link: { ...view.link, modules: [] } }).toLowerCase();
    for (const word of ['card', 'payment', 'pay ', 'cvc', 'iban', 'paypal']) expect(shown).not.toContain(word);
    const screen = readFileSync(join(here, 'ui', 'LinkScreen.tsx'), 'utf-8');
    expect(screen).not.toMatch(/TextField|<input|onChange/);

    // B forgets the address shown; opening again asks for a new one.
    await r.tap('B');
    expect(r.panel.view().depth).toBe(0);
    expect(r.panel.view().link).toBeUndefined();
    await r.focusOn('buy');
    await r.tap('A');
    expect(backend.calls.filter((c) => c === 'purchaseLink')).toHaveLength(2);
  });

  it('E05-REQ-64: a purchase that cannot be had says why, never with the address', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    for (const [code, key] of [
      ['purchase_unavailable', 'decky.licence.purchase_unavailable'],
      ['service_unreachable', 'decky.error.service_unreachable'],
      ['not_enrolled', 'decky.error.not_enrolled'],
      ['unreachable', 'decky.toast.daemon_unreachable'],
    ] as const) {
      backend.purchaseAnswer = () => ({ ok: false, code });
      await r.focusOn('buy');
      await r.tap('A');
      expect(r.panel.view().message, code).toBe(en(key));
      expect(r.panel.view().link).toBeUndefined();
      expect(r.panel.view().loading).toBe(false);
      await r.tap('B');
    }
    // An answer that is no address is no link either.
    backend.purchaseAnswer = () => ({ ok: true, result: { url: 'javascript:alert(1)', expires_at: null } });
    await r.focusOn('buy');
    await r.tap('A');
    expect(r.panel.view().message).toBe(en('decky.licence.link_failed'));
    expect(r.panel.view().link).toBeUndefined();
  });

  it('a link that arrives after B is dropped, never shown', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const late = deferred<Outcome<{ url: string; expires_at: string | null }>>();
    backend.purchaseAnswer = () => late.promise;
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('buy');
    await r.tap('A');
    expect(r.panel.view().loading).toBe(true);
    await r.tap('B');
    late.resolve({ ok: true, result: { url: purchaseUrl, expires_at: null } });
    await flush();
    expect(r.panel.view().link).toBeUndefined();
    expect(JSON.stringify(r.panel.view())).not.toContain('spr_');
  });

  it('E05-REQ-69: "Account space" in "Device and account" shows the single-use link and its QR code; B forgets it', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence({ checked: true, upload_suspended: false, licence_state: 'trial', trial_days_left: 4 }) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('device');
    await r.tap('A');
    await r.focusOn('account_space');
    await r.tap('A');
    let view = r.panel.view();
    expect(view.depth).toBe(2);
    expect(view.title).toBe(en('decky.licence.account_title'));
    expect(backend.calls).toContain('accountLink');
    expect(view.link?.url).toBe(accountUrl);
    expect(decodeQr(view.link?.modules ?? [])).toBe(accountUrl);
    expect(view.rows).toEqual([]);
    await r.tap('B');
    view = r.panel.view();
    expect(view.depth).toBe(1);
    expect(view.link).toBeUndefined();

    for (const [code, key] of [
      ['invalid_device_token', 'decky.cause.invalid_device_token'],
      ['service_unreachable', 'decky.error.service_unreachable'],
      ['unreachable', 'decky.toast.daemon_unreachable'],
    ] as const) {
      backend.accountLinkAnswer = () => ({ ok: false, code });
      await r.focusOn('account_space');
      await r.tap('A');
      expect(r.panel.view().message, code).toBe(en(key));
      await r.tap('B');
    }
  });

  it('story: no link reaches the console', async () => {
    const spies = (['log', 'info', 'warn', 'error', 'debug'] as const).map((m) => vi.spyOn(console, m).mockImplementation(() => {}));
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('buy');
    await r.tap('A');
    await r.tap('B');
    await r.focusOn('device');
    await r.tap('A');
    await r.focusOn('account_space');
    await r.tap('A');
    r.panel.dispose();
    for (const spy of spies) {
      for (const call of spy.mock.calls) expect(JSON.stringify(call)).not.toMatch(/spr_|sal_|sync\.example/);
    }
    // The sources of the plugin write no console line at all.
    for (const file of ['model/licence.ts', 'model/qr.ts', 'model/panelstate.ts', 'ui/LinkScreen.tsx', 'ui/QrCode.tsx', 'backend.ts']) {
      expect(readFileSync(join(here, file), 'utf-8'), file).not.toMatch(/console\./);
    }
  });
});

describe('download my saves', () => {
  it('E05-REQ-66, INV-3: one recovery at a time; the save written is counted, the unsent version kept', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const pending = deferred<Outcome<RecoverCounts>>();
    backend.recoverAnswer = () => pending.promise;
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('recover');
    await r.tap('A');
    await r.tap('A');
    await r.tap('X');
    expect(backend.calls.filter((c) => c === 'recover')).toHaveLength(1);
    expect(backend.calls).not.toContain('sync');
    expect(r.panel.view().rows[0]?.label).toBe(en('decky.global.syncing'));
    pending.resolve({ ok: true, result: { written: 1, kept: 1, conflict: 0, failed: 0 } });
    await flush(30);
    expect(r.panel.view().message).toBe(`${en('decky.licence.recovered', { n: 1 })} ${en('decky.licence.recover_kept')}`);
    expect(r.panel.view().message).toContain('1 save downloaded.');
    expect(r.panel.view().rows[0]?.label).toBe(en('decky.licence.recover'));
  });

  it('E05-REQ-66: nothing new, a failure and an unreachable Daemon each have their message', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('recover');
    backend.recoverAnswer = () => ({ ok: true, result: { written: 0, kept: 0, conflict: 0, failed: 0 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recover_nothing'));
    backend.recoverAnswer = () => ({ ok: true, result: { written: 2, kept: 0, conflict: 0, failed: 0 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe('2 saves downloaded.');
    backend.recoverAnswer = () => ({ ok: false, code: 'service_error' });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recover_failed'));
    backend.recoverAnswer = () => ({ ok: false, code: 'unreachable' });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.toast.daemon_unreachable'));
    backend.recoverAnswer = () => ({ ok: true, result: { written: 0, kept: 0, conflict: 0, failed: 1 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.panel.sync_failed'));
  });

  it('INV-3, INV-4/5: a kept version or a Conflict is never "already the latest"', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('recover');
    backend.recoverAnswer = () => ({ ok: true, result: { written: 0, kept: 1, conflict: 0, failed: 0 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recover_kept'));
    backend.recoverAnswer = () => ({ ok: true, result: { written: 0, kept: 0, conflict: 1, failed: 0 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recover_conflict'));
    expect(r.panel.view().message).not.toContain(en('decky.licence.recover_nothing'));
  });

  it('followup review, INV-3: an open emulator or a save still behind is never "already the latest"', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('recover');
    backend.recoverAnswer = () => ({ ok: true, result: { written: 0, kept: 0, conflict: 0, failed: 0, waiting: 1, missed: 0 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recover_on_close'));
    backend.recoverAnswer = () => ({ ok: true, result: { written: 1, kept: 0, conflict: 0, failed: 0, waiting: 0, missed: 2 } });
    await r.tap('A');
    await flush(30);
    expect(r.panel.view().message).toBe(`${en('decky.licence.recovered', { n: 1 })} ${en('decky.licence.recover_later')}`);
  });

  it('a recovery still running when the menu closes is not sent again; its outcome shows at the next opening', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const pending = deferred<Outcome<RecoverCounts>>();
    backend.recoverAnswer = () => pending.promise;
    const r = await rig(backend);
    r.panel.attach(() => {});
    await flush();
    await r.focusOn('recover');
    await r.tap('A');
    r.panel.detach();
    r.panel.attach(() => {});
    await flush();
    await r.focusOn('recover');
    await r.tap('A');
    await r.focusOn('sync');
    await r.tap('A');
    expect(backend.calls.filter((c) => c === 'recover' || c === 'sync')).toEqual(['recover']);
    pending.resolve({ ok: true, result: { written: 1, kept: 0, conflict: 0, failed: 0 } });
    await flush(30);
    expect(r.panel.view().message).toBe(en('decky.licence.recovered', { n: 1 }));
  });

  it('a link too long for a QR code is refused, never a wait without end', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    backend.purchaseAnswer = () => ({ ok: true, result: { url: `https://sync.example/buy?ref=${'x'.repeat(4000)}`, expires_at: null } });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('buy');
    await r.tap('A');
    await flush(10);
    expect(r.panel.view().link).toBeUndefined();
    expect(r.panel.view().loading).toBe(false);
    expect(r.panel.view().message).toBe(en('decky.licence.link_failed'));
  });

  it('a recovery that ends on another screen says nothing there', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    const pending = deferred<Outcome<RecoverCounts>>();
    backend.recoverAnswer = () => pending.promise;
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('recover');
    await r.tap('A');
    await r.focusOn('buy');
    await r.tap('A');
    expect(r.panel.view().depth).toBe(1);
    pending.resolve({ ok: true, result: { written: 1, kept: 0, conflict: 0, failed: 0 } });
    await flush(30);
    const view = r.panel.view();
    expect(view.message).toBeUndefined();
    expect(view.link?.url).toBe(purchaseUrl);
    expect(view.loading).toBe(false);
  });
});

describe('games stay playable', () => {
  it('E05-REQ-67, INV-15: suspended, a launch passes the gate, the history and the restoration stay, the exit says nothing false', async () => {
    vi.useFakeTimers();
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: withLicence(suspended('licence_trial_ended')) });
    // The exit: the Version waits for the licence (local_changes with its cause), after more than 30 s.
    backend.finishAnswer = () =>
      new Promise((resolve) => setTimeout(() => resolve(ok([{ state: 'local_changes', cause: 'licence_trial_ended' }])), 40_000));
    const steam = new FakeSteam();
    const screen = new FakeScreen();
    const controller = new Controller({ backend, steam, screen, timers: globalTimers });
    await controller.start();
    steam.launch(GAME, 7);
    await vi.advanceTimersByTimeAsync(0);
    expect(backend.calls).toContain('prepare:dolphin');
    expect(steam.calls).toEqual(['cancel:7', `run:${GAME}`]);
    steam.terminate(GAME);
    await vi.advanceTimersByTimeAsync(40_000);
    expect(backend.calls).toContain('finish:dolphin');
    expect(screen.toasts).toEqual([]);
    controller.stop();
    vi.useRealTimers();

    // The history and the restoration of the panel.
    backend.historyAnswer = (_a, titleId) => ({
      ok: true,
      result: { key: { system: 'gc', title_id: titleId, format_family: 'gci', slot: '' }, versions: threeVersions() },
    });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    expect(r.panel.view().depth).toBe(2);
    expect(backend.calls.some((c) => c.startsWith('history:'))).toBe(true);
    expect(r.panel.view().rows.filter((x) => x.hold)).toHaveLength(2);
  });

  it('5.1 must not change: a slow exit without a licence cause still says synced', async () => {
    vi.useFakeTimers();
    const backend = new FakeBackend();
    backend.finishAnswer = () => new Promise((resolve) => setTimeout(() => resolve(ok([{ state: 'up_to_date' }])), 40_000));
    const steam = new FakeSteam();
    const screen = new FakeScreen();
    const controller = new Controller({ backend, steam, screen, timers: globalTimers });
    await controller.start();
    steam.launch(GAME);
    await vi.advanceTimersByTimeAsync(0);
    steam.terminate(GAME);
    await vi.advanceTimersByTimeAsync(40_000);
    expect(screen.toasts).toEqual([en('decky.toast.uploaded')]);
    controller.stop();
  });
});

describe('days of trial', () => {
  it('E05-REQ-68, INV-16: "4 trial days left" from the Daemon, with the clock of the Deck a year off', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2027-12-11T12:00:00Z'));
    const backend = new FakeBackend();
    let days: number | null = 4;
    backend.statusAnswer = () => ({
      ok: true,
      result: withLicence({ checked: true, upload_suspended: false, licence_state: 'trial', trial_days_left: days, upload_until: '2026-12-15T12:00:00Z' }),
    });
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().licence).toBeUndefined();
    await r.focusOn('device');
    await r.tap('A');
    expect(r.panel.view().trial).toBe('4 trial days left');
    vi.setSystemTime(new Date('1970-01-02T00:00:00Z'));
    expect(r.panel.view().trial).toBe('4 trial days left');
    days = 1;
    await r.panel.load();
    expect(r.panel.view().trial).toBe(en('account.trial_day_left'));
    days = null;
    await r.panel.load();
    expect(r.panel.view().trial).toBeUndefined();
  });
});
