// Story 5.2 at the gate of story 5.1: a conflict found before the game opens
// the conflict modal; the game starts once the player chose or pressed B.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { Outcome, SyncResult } from './backend';
import { Controller, gateLimitMs } from './controller';
import { createTranslator } from './i18n';
import { laterGuardMs } from './model/conflicts';
import { holdMs } from './model/hold';
import { FakeBackend, FakeScreen, FakeSteam, conflictEntry, deferred, gameKey, globalTimers, sevenSaves } from './testing';

const en = createTranslator('en');
const GAME = String((1234n << 32n) | 0x02000000n);
const conflictToast = en('decky.toast.conflict_next_launch', { game: 'Invented Game' });

async function rig(steam = new FakeSteam(), backend = new FakeBackend()) {
  const screen = new FakeScreen();
  steam.names.set(GAME, 'Invented Game');
  const controller = new Controller({ backend, steam, screen, timers: globalTimers });
  await controller.start();
  return { steam, backend, screen, controller };
}

async function advance(ms = 0): Promise<void> {
  await vi.advanceTimersByTimeAsync(ms);
}

/** prepare answers a conflict on the Save of entry, and GET /v1/conflicts gives entry. */
function withConflict(backend: FakeBackend, entries = [conflictEntry()], byKey = false): void {
  backend.prepareAnswer = () => ({
    ok: true,
    result: {
      items: entries.map((e) => ({
        adapter: 'dolphin',
        state: 'conflict',
        action: 'conflict',
        key: e.key,
        ...(byKey ? {} : { conflict_id: e.conflict_id }),
      })),
    },
  });
  backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: entries, offline: false } });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('conflict at the gate', () => {
  it('E05-REQ-48 to E05-REQ-52: the modal opens before the game, the gate message closed first, two cards, nothing chosen', async () => {
    const r = await rig();
    withConflict(r.backend);
    const prepared = deferred<Outcome<SyncResult>>();
    const answer = r.backend.prepareAnswer;
    r.backend.prepareAnswer = (a) => prepared.promise.then(() => answer(a) as Outcome<SyncResult>);
    r.steam.launch(GAME);
    await advance(1_500);
    expect(r.screen.modals).toEqual([en('gate.fetching')]);
    prepared.resolve({ ok: true, result: { items: [] } });
    await advance();
    expect(r.screen.flows).toHaveLength(1);
    expect(r.screen.maxOpen).toBe(1); // never a modal over a modal
    expect(r.steam.calls).toEqual(['cancel:1']);
    const view = r.screen.flows[0]!.view();
    expect(view.title).toBe(en('conflict.title', { game: 'Invented Game' }));
    expect(view.cards).toHaveLength(2);
    expect(view.cards.some((c) => c.focused)).toBe(false);
    expect(view.cards[1]?.rows.find((x) => x.id === 'saved')?.warning).toBe(en('conflict.clock_warning'));
    expect(view.reassure).toBe(en('conflict.reassure'));
    // The modal suspends the 10 s cap: the game waits for the player.
    await advance(gateLimitMs * 3);
    expect(r.steam.calls).toEqual(['cancel:1']);
  });

  it('E05-REQ-53, E05-REQ-56, INV-7: A held 800 ms on the other device: resolve, conflict.done, then the game', async () => {
    const r = await rig();
    const entry = conflictEntry();
    withConflict(r.backend, [entry], true);
    r.screen.onConflicts = (flow) => {
      flow.focusCard(1);
      flow.button({ button: 'A', down: true });
    };
    r.steam.launch(GAME);
    await advance(holdMs);
    expect(r.backend.calls).toContain(`resolve:${entry.versions[0]?.version_id}`);
    expect(r.screen.toasts).toEqual([en('conflict.done', { device: 'Living room PC' })]);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    // Chosen: no conflict toast at the exit.
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).not.toContain(conflictToast);
  });

  it('E05-REQ-53: the game waits for the answer of resolve; a refusal is said, the game starts on the Deck, the Conflict stays', async () => {
    const r = await rig();
    withConflict(r.backend);
    const resolved = deferred<Outcome<never>>();
    r.backend.resolveAnswer = () => resolved.promise;
    r.screen.onConflicts = (flow) => {
      flow.focusCard(1);
      flow.button({ button: 'A', down: true });
    };
    r.steam.launch(GAME);
    await advance(holdMs + 30_000);
    expect(r.steam.calls).toEqual(['cancel:1']);
    resolved.resolve({ ok: false, code: 'service_unreachable' });
    await advance();
    expect(r.screen.toasts).toEqual([en('decky.error.service_unreachable')]);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toContain(conflictToast);
  });

  it('E05-REQ-54: A released at 500 ms chooses nothing', async () => {
    const r = await rig();
    withConflict(r.backend);
    r.steam.launch(GAME);
    await advance();
    const flow = r.screen.flows[0]!;
    flow.focusCard(1);
    flow.button({ button: 'A', down: true });
    await advance(500);
    flow.button({ button: 'A', down: false });
    await advance(5_000);
    expect(r.backend.calls.some((c) => c.startsWith('resolve:'))).toBe(false);
    expect(flow.view().cards[1]?.progress).toBe(0);
    expect(r.steam.calls).toEqual(['cancel:1']);
  });

  it('E05-REQ-55, INV-18: B postpones, the game starts on the Deck, no resolve, the Conflict stays', async () => {
    const r = await rig();
    const entry = conflictEntry();
    withConflict(r.backend, [entry]);
    r.backend.laterAnswer = () => ({ ok: false, code: 'unreachable' });
    r.steam.launch(GAME);
    await advance(laterGuardMs);
    r.screen.flows[0]!.button({ button: 'B', down: true });
    await advance();
    expect(r.backend.calls).toContain(`later:${entry.conflict_id}`);
    expect(r.backend.calls.some((c) => c.startsWith('resolve:'))).toBe(false);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([conflictToast]);
  });

  it('a conflict item no shown entry named keeps the conflict of the session after a choice', async () => {
    const r = await rig();
    const shown = conflictEntry({}, 1);
    const unshown = conflictEntry({ key: gameKey('GAME02') }, 2);
    withConflict(r.backend, [shown, unshown]);
    r.backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [shown], offline: false } });
    r.screen.onConflicts = (flow) => {
      flow.focusCard(1);
      flow.button({ button: 'A', down: true });
    };
    r.steam.launch(GAME);
    await advance(holdMs);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toContain(conflictToast);
  });

  it('INV-3: "To decide" from the panel opens nothing while a game is at its gate', async () => {
    const r = await rig();
    const prepared = deferred<Outcome<SyncResult>>();
    r.backend.prepareAnswer = () => prepared.promise;
    r.steam.launch(GAME);
    await advance(100);
    expect(await r.controller.decide([conflictEntry()], 'panel')).toBeNull();
    expect(r.screen.flows).toHaveLength(0);
    prepared.resolve({ ok: true, result: { items: [] } });
    await advance();
    const decided = r.controller.decide([conflictEntry()], 'panel');
    await advance();
    expect(r.screen.flows).toHaveLength(1);
    r.screen.flows[0]!.close();
    expect(await decided).toEqual({ resolved: 0, open: 1 });
  });

  it('the cards name the emulator even before the panel read the status', async () => {
    const r = await rig();
    r.backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    withConflict(r.backend);
    r.steam.launch(GAME);
    await advance();
    const texts = r.screen.flows[0]!.view().cards.flatMap((c) => c.rows.filter((x) => x.id === 'emulator').map((x) => x.text));
    expect(texts.some((t) => t.includes('Dolphin'))).toBe(true);
    expect(r.backend.calls.filter((c) => c === 'status')).toHaveLength(1);
  });

  it('followup review: the read of the emulator names stays under the 10 s cap', async () => {
    const r = await rig();
    withConflict(r.backend);
    const status = deferred<Outcome<never>>();
    r.backend.statusAnswer = () => status.promise;
    r.steam.launch(GAME);
    await advance(gateLimitMs - 1);
    expect(r.steam.calls).toEqual(['cancel:1']);
    await advance(1);
    // The cap started the game: no modal opens over it, the Conflict stays open.
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    status.resolve({ ok: false, code: 'unreachable' });
    await advance();
    expect(r.screen.flows).toEqual([]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([conflictToast]);
  });

  it('followup review: names that cannot be read are not asked again once the cap is suspended', async () => {
    const r = await rig();
    withConflict(r.backend);
    r.backend.statusAnswer = () => ({ ok: false, code: 'unreachable' });
    r.steam.launch(GAME);
    await advance();
    expect(r.screen.flows).toHaveLength(1);
    expect(r.backend.calls.filter((c) => c === 'status')).toHaveLength(1);
  });

  it('E05-REQ-57: three Conflicts of the game, one per screen, then the game', async () => {
    const r = await rig();
    const entries = [conflictEntry({}, 1), conflictEntry({ key: gameKey('G2') }, 2), conflictEntry({ key: gameKey('G3') }, 3)];
    withConflict(r.backend, entries);
    r.steam.launch(GAME);
    await advance();
    const flow = r.screen.flows[0]!;
    for (let i = 0; i < 3; i++) {
      expect(flow.current).toBe(entries[i]);
      expect(r.steam.calls).toEqual(['cancel:1']);
      await advance(laterGuardMs);
      flow.button({ button: 'B', down: true });
      await advance();
    }
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    expect(r.screen.flows).toHaveLength(1);
  });

  it('GET /v1/conflicts failing: no modal, the game starts on the Deck, the Conflict stays open', async () => {
    const r = await rig();
    withConflict(r.backend);
    r.backend.conflictsAnswer = () => ({ ok: false, code: 'unreachable' });
    r.steam.launch(GAME);
    await advance();
    expect(r.screen.flows).toEqual([]);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.toasts).toEqual([conflictToast]);
  });

  it('the 10 s cap still bounds the read of the Conflicts: past it, no modal and no write', async () => {
    const r = await rig();
    withConflict(r.backend);
    r.backend.prepareAnswer = () =>
      new Promise((resolve) =>
        setTimeout(() => resolve({ ok: true, result: { items: [{ adapter: 'dolphin', state: 'conflict', key: gameKey() }] } }), 9_000),
      );
    r.backend.conflictsAnswer = () => new Promise((resolve) => setTimeout(() => resolve({ ok: true, result: { conflicts: [conflictEntry()], offline: false } }), 2_000));
    r.steam.launch(GAME);
    await advance(gateLimitMs);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
    await advance(5_000);
    expect(r.screen.flows).toEqual([]);
  });

  it('stop() during the modal closes it and starts the game', async () => {
    const r = await rig();
    withConflict(r.backend);
    r.steam.launch(GAME);
    await advance();
    r.controller.stop();
    await advance();
    expect(r.screen.flows[0]?.isClosed).toBe(true);
    expect(r.steam.calls).toEqual(['cancel:1', `run:${GAME}`]);
  });
});

describe('fallback mode', () => {
  it('E05-REQ-20: without CancelGameAction, a conflict opens the modal at the exit (B closes it, the Conflict stays)', async () => {
    const r = await rig(new FakeSteam(false));
    const entry = conflictEntry();
    withConflict(r.backend, [entry]);
    r.steam.launch(GAME);
    await advance(20_000);
    expect(r.screen.flows).toEqual([]);
    r.steam.terminate(GAME);
    await advance();
    const flow = r.screen.flows[0];
    expect(flow?.mode).toBe('exit');
    await advance(laterGuardMs);
    flow?.button({ button: 'B', down: true });
    await advance();
    expect(flow?.isClosed).toBe(true);
    expect(r.backend.calls).toContain(`later:${entry.conflict_id}`);
    expect(r.screen.toasts).toEqual([]);
  });

  it('E05-REQ-20: a conflict the finish finds opens the same modal; none found gives the toast of 5.1', async () => {
    const r = await rig(new FakeSteam(false));
    const entry = conflictEntry();
    r.backend.finishAnswer = () => ({ ok: true, result: { items: [{ adapter: 'dolphin', state: 'conflict', conflict_id: entry.conflict_id }] } });
    r.backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [entry], offline: false } });
    r.steam.launch(GAME);
    await advance();
    r.steam.terminate(GAME);
    await advance();
    expect(r.screen.flows).toHaveLength(1);
    r.screen.flows[0]?.close();
    await advance();

    const other = await rig(new FakeSteam(false));
    other.backend.finishAnswer = () => ({ ok: true, result: { items: [{ adapter: 'dolphin', state: 'conflict' }] } });
    other.steam.launch(GAME);
    await advance();
    other.steam.terminate(GAME);
    await advance();
    expect(other.screen.flows).toEqual([]);
    expect(other.screen.toasts).toEqual([conflictToast]);
  });
});
