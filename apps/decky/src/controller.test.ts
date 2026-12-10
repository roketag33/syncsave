import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Controller } from './controller';
import { catalog, createTranslator } from './i18n';
import { createSteamPort, type SteamClientLike } from './steam';
import { FakeBackend, FakeScreen, FakeSteam, deferred, globalTimers, linked, notLinked, ok } from './testing';
import type { Outcome, SyncResult } from './backend';

const en = createTranslator('en');
/** A non-Steam shortcut: app id 1234, low half 0x02000000. */
const GAME = String((1234n << 32n) | 0x02000000n);
const conflictToast = en('decky.toast.conflict_next_launch', { game: en('decky.game_fallback') });

interface Rig {
  steam: FakeSteam;
  backend: FakeBackend;
  screen: FakeScreen;
  controller: Controller;
}

async function rig(steam = new FakeSteam(), backend = new FakeBackend()): Promise<Rig> {
  const screen = new FakeScreen();
  const controller = new Controller({ backend, steam, screen, timers: globalTimers });
  await controller.start();
  return { steam, backend, screen, controller };
}

/** Lets pending promises and the timers due within ms run. */
async function advance(ms = 0): Promise<void> {
  await vi.advanceTimersByTimeAsync(ms);
}

function after<T>(ms: number, value: T): Promise<T> {
  return new Promise((resolve) => setTimeout(() => resolve(value), ms));
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('gate at launch', () => {
  it('E05-REQ-06/07: an unreachable Daemon gives a toast and the game starts at once', async () => {
    const r = await rig();
    r.backend.link = () => ({ ok: false, code: 'unreachable' });
    r.steam.launch(GAME, 7);
    await advance();
    expect(r.steam.calls).toEqual(['cancel:7', `run:${GAME}`]);
    expect(r.screen.toasts).toEqual([en('decky.toast.daemon_unreachable')]);
    expect(r.backend.calls).toEqual([`link:${GAME}`]);
  });

  it('E05-REQ-06/07: a backend that throws never blocks the game', async () => {
    const r = await rig();
    r.backend.link = () => {
      throw new Error('boom');
    };
    r.steam.launch(GAME);
    await advance();
    expect(r.steam.calls).toContain(`run:${GAME}`);
    expect(r.screen.toasts).toEqual([en('decky.toast.daemon_unreachable')]);
  });

  it('E05-REQ-09: the language of Steam picks the messages, unknown gives English', async () => {
    const texts: string[] = [];
    for (const steamLang of ['spanish', 'german']) {
      const client: SteamClientLike = { Settings: { GetCurrentLanguage: async () => steamLang } };
      const port = createSteamPort(() => client);
      const steam = new FakeSteam();
      steam.language = () => port.language();
      const r = await rig(steam);
      r.backend.link = () => ({ ok: false, code: 'unreachable' });
      r.steam.launch(GAME);
      await advance();
      texts.push(...r.screen.toasts);
      r.controller.stop();
    }
    expect(texts).toEqual([
      createTranslator('es')('decky.toast.daemon_unreachable'),
      en('decky.toast.daemon_unreachable'),
    ]);
    expect(texts[0]).toContain(catalog.es['product.name']);
    expect(texts[0]).not.toEqual(texts[1]);
  });

  it('E05-REQ-12: a game that is not linked starts at once, without prepare', async () => {
    const r = await rig();
    r.backend.link = (gameId) => ({ ok: true, result: notLinked(gameId) });
    r.steam.launch(GAME);
    await advance();
    expect(r.backend.calls).toEqual([`link:${GAME}`]);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.screen.modals).toEqual([]);
    expect(r.screen.toasts).toEqual([]);
  });

  it('E05-REQ-12: a Steam game (not a shortcut): no cancel, no backend call, no toast', async () => {
    const r = await rig();
    r.backend.link = () => ({ ok: false, code: 'unreachable' });
    r.steam.launch('570', 4);
    r.steam.launch(String((570n << 32n) | 0x01000000n), 5);
    await advance(20_000);
    expect(r.steam.calls).toEqual([]);
    expect(r.backend.calls).toEqual([]);
    expect(r.screen.toasts).toEqual([]);
    expect(r.screen.modals).toEqual([]);
  });

  it('the prepare request gets the time left before the cap, 0.5 s earlier; under 0.2 s none is sent', async () => {
    const r = await rig();
    r.backend.link = (gameId) => after(2_000, { ok: true as const, result: linked(gameId, 'dolphin-emu') });
    r.steam.launch(GAME);
    await advance(2_000);
    expect(r.backend.prepareTimeouts).toEqual([7.5]);
    r.steam.terminate(GAME);
    await advance();

    const edge = String((4320n << 32n) | 0x02000000n);
    r.backend.link = (gameId) => after(9_300, { ok: true as const, result: linked(gameId, 'dolphin-emu') });
    r.steam.launch(edge, 8);
    await advance(9_300);
    expect(r.backend.prepareTimeouts).toEqual([7.5, 0.2]);

    // Followup review, INV-3: 0.1 s left: no prepare, the game starts at once.
    const late = String((4321n << 32n) | 0x02000000n);
    r.backend.link = (gameId) => after(9_400, { ok: true as const, result: linked(gameId, 'dolphin-emu') });
    r.steam.launch(late, 9);
    await advance(9_400);
    expect(r.backend.prepareTimeouts).toEqual([7.5, 0.2]);
    expect(r.steam.calls).toContain(`run:${late}`);
    expect(r.backend.calls.filter((c) => c === 'prepare:dolphin-emu')).toHaveLength(2);
  });

  it('INV-3: a link answered after the cap sends no prepare under the running game; the exit still finishes', async () => {
    const r = await rig();
    r.backend.link = (gameId) => after(12_000, { ok: true as const, result: linked(gameId, 'dolphin-emu') });
    r.steam.launch(GAME);
    await advance(10_000);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    await advance(2_000);
    expect(r.backend.calls).toEqual([`link:${GAME}`]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'finish:dolphin-emu']);
  });

  it('INV-3: Play pressed again while the gate holds the game is held too', async () => {
    const r = await rig();
    const prepared = deferred<Outcome<SyncResult>>();
    r.backend.prepareAnswer = () => prepared.promise;
    r.steam.launch(GAME, 1);
    await advance(3_000);
    r.steam.launch(GAME, 2);
    expect(r.steam.calls).toEqual(['cancel:1', 'cancel:2']);
    prepared.resolve(ok([{ state: 'up_to_date' }]));
    await advance();
    // Our own relaunch passes, and the game runs once.
    expect(r.steam.calls).toEqual(['cancel:1', 'cancel:2', `run:${GAME}`]);
    expect(r.backend.calls.filter((c) => c.startsWith('prepare:'))).toHaveLength(1);
  });

  it('the conflict toast names the game as Steam shows it', async () => {
    const r = await rig();
    r.steam.names.set(GAME, 'Invented Game');
    r.backend.prepareAnswer = () => ok([{ state: 'conflict' }]);
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.conflict_next_launch', { game: 'Invented Game' })]);
    expect(r.screen.toasts[0]).toContain('Invented Game');
  });

  it('E05-REQ-13/15: prepare answering in 300 ms: no gate, no toast, the game runs', async () => {
    const r = await rig();
    r.backend.link = (gameId) => ({ ok: true, result: linked(gameId, 'dolphin-emu') });
    r.backend.prepareAnswer = () => after(300, ok([{ state: 'up_to_date' }]));
    r.steam.launch(GAME);
    await advance(299);
    expect(r.steam.calls).toEqual(['cancel:1']);
    await advance(1);
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin-emu']);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    await advance(20_000);
    expect(r.screen.modals).toEqual([]);
    expect(r.screen.toasts).toEqual([]);
  });

  it('E05-REQ-14/16: prepare that never answers: gate at 1 s, game at 10 s', async () => {
    const r = await rig();
    r.backend.prepareAnswer = () => new Promise<Outcome<SyncResult>>(() => {});
    r.steam.launch(GAME);
    await advance(999);
    expect(r.screen.modals).toEqual([]);
    await advance(1);
    expect(r.screen.modals).toEqual([en('gate.fetching')]);
    expect(r.screen.open).toBe(1);
    await advance(8_999);
    expect(r.steam.calls).toEqual(['cancel:1']);
    await advance(1);
    expect(r.screen.open).toBe(0);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
  });

  it('E05-REQ-14/16: a link call that hangs still starts the game at 10 s', async () => {
    const r = await rig();
    r.backend.link = () => new Promise(() => {});
    r.steam.launch(GAME);
    await advance(10_000);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.screen.open).toBe(0);
  });

  it('E05-REQ-17: offline at the gate: toast gate.offline, the game runs', async () => {
    const r = await rig();
    r.backend.prepareAnswer = () => ok([{ state: 'unverified', cause: 'offline' }]);
    r.steam.launch(GAME);
    await advance();
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.screen.toasts).toEqual([en('gate.offline')]);
  });

  it('E05-REQ-18: a conflict at the gate: the game runs, the toast comes at exit', async () => {
    const r = await rig();
    r.backend.prepareAnswer = () => ok([{ state: 'conflict' }]);
    r.steam.launch(GAME);
    await advance();
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.screen.toasts).toEqual([]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([conflictToast]);
  });

  it('our own relaunch signal passes untouched; a second launch is held by the same gate, then ignored', async () => {
    const r = await rig();
    r.steam.launch(GAME, 1);
    r.steam.launch(GAME, 2);
    await advance();
    r.steam.launch(GAME, 3);
    await advance();
    expect(r.steam.calls).toEqual(['cancel:1', 'cancel:2', `run:${GAME}`]);
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin']);
  });

  it('E05-REQ-20: without CancelGameAction/RunGame, prepare runs without holding the game', async () => {
    const r = await rig(new FakeSteam(false));
    r.backend.prepareAnswer = () => ok([{ state: 'conflict' }]);
    r.steam.launch(GAME);
    await advance(20_000);
    expect(r.steam.calls).toEqual([]);
    expect(r.screen.modals).toEqual([]);
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin']);
    r.steam.terminate(GAME);
    await advance();
    expect(r.backend.calls).toContain('finish:dolphin');
    expect(r.screen.toasts).toEqual([conflictToast]);
  });
});

describe('end of session', () => {
  it('E05-REQ-11: the session follows the 64-bit gameID, not unAppID', async () => {
    const gameId = String((0xabcdef12n << 32n) | 0x02000000n);
    const other = String((99n << 32n) | 0x02000000n);
    const appId = Number(BigInt(gameId) >> 32n);
    const r = await rig();
    r.backend.link = (id) => ({ ok: true, result: linked(id, 'retroarch') });
    r.steam.launch(gameId);
    // A second session, so that the exit cannot fall back on the only one.
    r.steam.launch(other);
    await advance();
    r.steam.exit(appId);
    await advance();
    expect(r.backend.calls.filter((c) => c.startsWith('link:'))).toEqual([`link:${gameId}`, `link:${other}`]);
    expect(r.backend.calls.filter((c) => c.startsWith('finish:'))).toEqual(['finish:retroarch']);
  });

  it('E05-REQ-11: unAppID 0 at the exit finishes the only session; another app id is ignored', async () => {
    const r = await rig();
    r.steam.launch(GAME);
    await advance();
    r.steam.exit(4242);
    await advance();
    expect(r.backend.calls.filter((c) => c.startsWith('finish:'))).toEqual([]);
    r.steam.exit(0);
    await advance();
    expect(r.backend.calls.filter((c) => c.startsWith('finish:'))).toEqual(['finish:dolphin']);
  });

  it('E05-REQ-21/22: lifetime exit then TerminateApp exit: one finish each, duplicates ignored', async () => {
    const a = String((101n << 32n) | 0x02000000n);
    const b = String((202n << 32n) | 0x02000000n);
    const r = await rig();
    r.backend.link = (id) => ({ ok: true, result: linked(id, id === a ? 'dolphin-emu' : 'retroarch') });
    r.steam.launch(a);
    r.steam.launch(b);
    await advance();
    r.steam.exit(101);
    r.steam.exit(101);
    await advance();
    r.steam.terminate(b);
    r.steam.terminate(b);
    r.steam.exit(202);
    r.steam.exit(101);
    await advance();
    expect(r.backend.calls.filter((c) => c.startsWith('finish:'))).toEqual(['finish:dolphin-emu', 'finish:retroarch']);
  });

  it('exit while prepare is pending: finish waits for it and runs exactly once', async () => {
    const r = await rig(new FakeSteam(false));
    const prepared = deferred<Outcome<SyncResult>>();
    r.backend.prepareAnswer = () => prepared.promise;
    r.steam.launch(GAME);
    await advance(2_000);
    r.steam.terminate(GAME);
    r.steam.terminate(GAME);
    r.steam.exit(1234);
    await advance(1_000);
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin']);
    prepared.resolve(ok([{ state: 'up_to_date' }]));
    await advance();
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin', 'finish:dolphin']);
    await advance(30_000);
    expect(r.backend.calls.filter((c) => c === 'finish:dolphin')).toHaveLength(1);
  });

  it('exit signals of a game still held by the gate are not its own', async () => {
    const r = await rig();
    const prepared = deferred<Outcome<SyncResult>>();
    r.backend.prepareAnswer = () => prepared.promise;
    r.steam.launch(GAME);
    await advance(500);
    r.steam.terminate(GAME);
    r.steam.exit(77);
    prepared.resolve(ok([{ state: 'up_to_date' }]));
    await advance();
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.backend.calls).not.toContain('finish:dolphin');
    r.steam.terminate(GAME);
    await advance();
    expect(r.backend.calls.filter((c) => c === 'finish:dolphin')).toHaveLength(1);
  });

  it('exit while prepare hangs: finish runs at the 10 s cap', async () => {
    const r = await rig(new FakeSteam(false));
    r.backend.prepareAnswer = () => new Promise(() => {});
    r.steam.launch(GAME);
    await advance(500);
    r.steam.terminate(GAME);
    await advance(9_499);
    expect(r.backend.calls).not.toContain('finish:dolphin');
    await advance(1);
    expect(r.backend.calls).toContain('finish:dolphin');
  });

  it('held game started by the cap: its exit finishes at once, prepare still pending', async () => {
    const r = await rig();
    r.backend.prepareAnswer = () => new Promise(() => {});
    r.steam.launch(GAME);
    await advance(10_000);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    await advance(2_000);
    r.steam.terminate(GAME);
    await advance();
    expect(r.backend.calls).toEqual([`link:${GAME}`, 'prepare:dolphin', 'finish:dolphin']);
  });

  it('E05-REQ-30/31: a failed finish then a conflict', async () => {
    const r = await rig();
    r.backend.finishAnswer = () => ok([{ state: 'failed' }]);
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.upload_failed')]);

    r.backend.finishAnswer = () => ok([{ state: 'conflict' }]);
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.upload_failed'), conflictToast]);
  });

  it('a problem from finish is a failure; upload_pending has its own toast', async () => {
    const r = await rig();
    r.backend.finishAnswer = () => ({ ok: false, code: 'internal' });
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    r.backend.finishAnswer = () => ok([{ state: 'upload_pending' }]);
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.upload_failed'), en('decky.toast.upload_pending')]);
  });

  it('E05-REQ-32: a finish in 5 s is silent, in 40 s it says synced', async () => {
    const r = await rig();
    r.backend.finishAnswer = () => after(5_000, ok([{ state: 'up_to_date' }]));
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance(5_000);
    expect(r.backend.calls).toContain('finish:dolphin');
    expect(r.screen.toasts).toEqual([]);

    r.backend.finishAnswer = () => after(40_000, ok([{ state: 'up_to_date' }]));
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance(40_000);
    expect(r.screen.toasts).toEqual([en('decky.toast.uploaded')]);
  });
});

describe('resume', () => {
  it('E05-REQ-25/29: resume syncs and says how many saves were sent', async () => {
    const r = await rig();
    r.backend.syncAnswer = () => ({ ok: true, result: { sent: 1, failed: 0, pending: 0 } });
    r.steam.resume();
    await advance();
    expect(r.backend.calls).toEqual(['sync']);
    expect(r.screen.toasts).toEqual(['1 save sent']);
  });

  it('resume: failures and an unreachable Daemon have their toasts, nothing sent is silent', async () => {
    const r = await rig();
    r.backend.syncAnswer = () => ({ ok: true, result: { sent: 0, failed: 0, pending: 0 } });
    r.steam.resume();
    await advance();
    r.backend.syncAnswer = () => ({ ok: true, result: { sent: 0, failed: 2, pending: 0 } });
    r.steam.resume();
    await advance();
    r.backend.syncAnswer = () => ({ ok: false, code: 'unreachable' });
    r.steam.resume();
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.catchup_failed'), en('decky.toast.daemon_unreachable')]);
  });

  it('E05-REQ-30, INV-9: a catch-up refused by the Daemon is said', async () => {
    const r = await rig();
    r.backend.syncAnswer = () => ({ ok: false, code: 'internal_error' });
    r.steam.resume();
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.toast.catchup_failed')]);
  });
});

describe('stop', () => {
  it('unsubscribes everything', async () => {
    const r = await rig();
    expect(r.steam.subscribed()).toBe(4);
    r.controller.stop();
    expect(r.steam.subscribed()).toBe(0);
  });

  it('a game held by the gate starts at once when the plugin stops', async () => {
    const r = await rig();
    r.backend.prepareAnswer = () => new Promise(() => {});
    r.steam.launch(GAME);
    await advance(2_000);
    expect(r.steam.calls).toEqual(['cancel:1']);
    r.controller.stop();
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    await advance(20_000);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
  });
});
