import { describe, expect, it } from 'vitest';

import { Controller } from '../controller';
import { createTranslator } from '../i18n';
import { simplePressKey, type KeyValueStore } from '../settings';
import {
  FakeBackend,
  FakeScreen,
  FakeSteam,
  ManualTimers,
  conflictEntry,
  deferred,
  flush,
  gameKey,
  sevenSaves,
  threeVersions,
} from '../testing';
import type { SyncCounts, Outcome, PairResult, RestoreResult } from '../backend';
import { laterGuardMs } from './conflicts';
import type { Button } from './gamepad';
import { holdMs } from './hold';
import { joinPollMs } from './pairing';
import { PanelState, type RowKind } from './panelstate';

const en = createTranslator('en');

function memory(): KeyValueStore & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
}

async function rig(backend = new FakeBackend(), store = memory()) {
  const timers = new ManualTimers();
  const screen = new FakeScreen();
  const controller = new Controller({ backend, steam: new FakeSteam(), screen, timers });
  await controller.start();
  const panel = new PanelState({
    backend,
    timers,
    lang: () => 'en',
    decide: (entries) => controller.decide(entries, 'panel'),
    store,
  });
  /** A button pressed then released, as the Deck sends it. */
  const tap = async (button: Button) => {
    panel.button({ button, down: true });
    panel.button({ button, down: false });
    await flush();
  };
  /** Moves the focus with the D-pad to the first row of kind. */
  const focusOn = async (kind: RowKind, nth = 0) => {
    const rows = panel.view().rows;
    const target = rows.map((r, i) => [r.kind, i] as const).filter(([k]) => k === kind)[nth]?.[1];
    if (target === undefined) throw new Error(`no row ${kind}`);
    while (panel.view().focus !== target) await tap(panel.view().focus < target ? 'down' : 'up');
  };
  return { backend, timers, screen, controller, panel, tap, focusOn, store };
}

describe('panel state', () => {
  it('E05-REQ-41: pairing, conflict, history, played by controller events alone', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: { enrolled: false, saves: [] } });
    const r = await rig(backend);
    await r.panel.load();

    // E05-REQ-43: two ways only, the focus on joining.
    expect(r.panel.view().rows.map((x) => x.kind)).toEqual(['join', 'start']);
    expect(r.panel.view().focus).toBe(0);
    expect(r.panel.view().note).toBe(en('account.no_password'));
    await r.tap('A');
    expect(r.panel.view().code?.code).toBe('7K4M-Q2XD');
    expect(r.panel.view().code?.prompt).toBe(en('pairing.show', { url: 'sync.example.test/pair' }));

    // The other device approves: the Deck is linked, the panel reads it again.
    const first = conflictEntry({}, 1);
    const second = conflictEntry({ key: gameKey('GAME02') }, 2);
    let open = [first, second];
    backend.joinStatusAnswer = () => ({ ok: true, result: { state: 'linked', expires_in_ms: 0 } });
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: open, offline: false } });
    backend.historyAnswer = (_a, titleId) => ({ ok: true, result: { key: gameKey(titleId), versions: threeVersions() } });
    r.timers.advance(joinPollMs);
    await flush(20);
    expect(r.panel.view().global?.code).toBe('failed');
    expect(r.panel.view().rows.find((x) => x.kind === 'to_decide')?.label).toBe('To decide (2)');

    // "To decide (2)": one Conflict per screen, chosen by holding A, then B.
    await r.focusOn('to_decide');
    await r.tap('A');
    const flow = r.screen.flows[0];
    expect(flow?.mode).toBe('panel');
    r.timers.advance(laterGuardMs);
    flow?.button({ button: 'right', down: true });
    flow?.button({ button: 'right', down: true });
    flow?.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    flow?.button({ button: 'A', down: false });
    await flush();
    open = [second];
    r.timers.advance(laterGuardMs);
    flow?.button({ button: 'B', down: true });
    await flush(20);
    expect(backend.calls).toContain(`resolve:${first.versions[0]?.version_id}`);
    expect(backend.calls).toContain(`later:${second.conflict_id}`);
    expect(r.screen.toasts).toContain(en('conflict.done', { device: 'Living room PC' }));
    // The postponed Conflict stays to decide (INV-18).
    expect(r.panel.view().rows.find((x) => x.kind === 'to_decide')?.label).toBe('To decide (1)');

    // History of a game (level 2), a Version restored by holding A.
    await r.focusOn('history_games');
    await r.tap('A');
    expect(r.panel.view().depth).toBe(1);
    await r.tap('A');
    expect(r.panel.view().depth).toBe(2);
    expect(r.panel.view().rows.map((x) => x.id)).toEqual(threeVersions().map((v) => v.version_id));
    await r.tap('down');
    r.panel.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    r.panel.button({ button: 'A', down: false });
    await flush(20);
    expect(backend.calls).toContain(`restore:dolphin:GAME01:${threeVersions()[1]?.version_id}`);
    expect(r.panel.view().message).toBe(en('decky.history.restored'));

    // B, B: back to the panel; B there does nothing.
    await r.tap('B');
    await r.tap('B');
    expect(r.panel.view().depth).toBe(0);
    expect(r.panel.back()).toBe(false);
    // Every call came from a button of the Deck.
    expect(backend.calls.filter((c) => c.startsWith('pair:'))).toEqual([]);
  });

  it('E05-REQ-33: an unreachable Daemon gives a message in the panel, no crash', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: false, code: 'unreachable' });
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().message).toBe(en('decky.toast.daemon_unreachable'));
    expect(r.panel.view().rows).toEqual([]);
    await r.tap('A');
    await r.tap('X');
  });

  it('E05-REQ-35, E05-REQ-38: "All games" lists the 7 Saves, the failed one with its cause', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().rows.filter((x) => x.kind === 'game')).toHaveLength(5);
    await r.focusOn('all_games');
    await r.tap('A');
    const rows = r.panel.view().rows;
    expect(rows).toHaveLength(7);
    expect(rows.find((x) => x.stateLabel === en('state.failed'))?.cause).toBe(en('decky.cause.write_error'));
  });

  it('E05-REQ-36: X or A on "Sync now" starts one sync, never a second while it runs; a failure is said', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const pending = deferred<Outcome<SyncCounts>>();
    backend.syncAnswer = () => pending.promise;
    const r = await rig(backend);
    await r.panel.load();
    await r.tap('X');
    await r.tap('A'); // the focus is on "Sync now"
    expect(r.panel.view().rows[0]?.label).toBe(en('state.syncing'));
    expect(r.panel.view().global?.code).toBe('failed');
    pending.resolve({ ok: false, code: 'service_unreachable' });
    await flush(20);
    expect(backend.calls.filter((c) => c === 'sync')).toHaveLength(1);
    expect(r.panel.view().message).toBe(en('decky.error.service_unreachable'));
  });

  it('E05-REQ-47: a linked Deck asks for no pairing; "Device and account" only adds a device', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().rows.some((x) => x.kind === 'join' || x.kind === 'start')).toBe(false);
    await r.focusOn('device');
    await r.tap('A');
    // Story 5.3 adds "Account space", a link to the web, not a pairing.
    expect(r.panel.view().rows.map((x) => x.kind)).toEqual(['simple_press', 'pair_code', 'pair_send', 'account_space']);
    expect(backend.calls).not.toContain('startJoin');
  });

  it('E05-REQ-46: the code typed with the Steam keyboard goes to the Daemon as typed; refusals are said', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('device');
    await r.tap('A');
    r.panel.setPairText('ab cd-2345');
    await r.focusOn('pair_send');
    await r.tap('A');
    expect(backend.calls).toContain('pair:ab cd-2345');
    expect(r.panel.view().message).toBe(en('decky.device.paired', { device: 'Living room PC' }));
    backend.pairAnswer = () => ({ ok: false, code: 'pairing_code_expired' });
    r.panel.setPairText('XXXX-XXXX');
    await r.tap('A');
    expect(r.panel.view().message).toBe(en('decky.error.pairing_code_expired'));
  });

  it('E05-REQ-58: the simple press is set from "Device and account", kept, and restores at the first press', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.historyAnswer = (_a, titleId) => ({ ok: true, result: { key: gameKey(titleId), versions: threeVersions() } });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('device');
    await r.tap('A');
    await r.tap('A'); // the focus is on the setting
    expect(r.store.data.get(simplePressKey)).toBe('true');
    await r.tap('B');
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    await r.tap('down');
    r.panel.button({ button: 'A', down: true });
    await flush(20);
    expect(backend.calls.filter((c) => c.startsWith('restore:'))).toHaveLength(1);
  });

  it('E05-REQ-60: the Head has nothing to restore; conflict_open and version_gone are said', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.historyAnswer = (_a, titleId) => ({ ok: true, result: { key: gameKey(titleId), versions: threeVersions() } });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    r.panel.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    r.panel.button({ button: 'A', down: false });
    await flush();
    expect(r.panel.view().message).toBe(en('decky.history.nothing_to_restore'));
    expect(backend.calls.filter((c) => c.startsWith('restore:'))).toEqual([]);
    for (const code of ['conflict_open', 'version_gone']) {
      backend.restoreAnswer = () => ({ ok: false, code });
      await r.focusOn('version', 1);
      r.panel.button({ button: 'A', down: true });
      r.timers.advance(holdMs);
      r.panel.button({ button: 'A', down: false });
      await flush(20);
      expect(r.panel.view().message).toBe(en(`decky.error.${code}`));
    }
  });

  it('E05-REQ-54: on a Version, A released at 500 ms restores nothing', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.historyAnswer = (_a, titleId) => ({ ok: true, result: { key: gameKey(titleId), versions: threeVersions() } });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    await r.focusOn('version', 2);
    r.panel.button({ button: 'A', down: true });
    r.timers.advance(500);
    expect(r.panel.view().rows[2]?.progress).toBeCloseTo(500 / holdMs);
    r.panel.button({ button: 'A', down: false });
    r.timers.advance(2_000);
    await flush();
    expect(backend.calls.filter((c) => c.startsWith('restore:'))).toEqual([]);
    expect(r.panel.view().rows[2]?.progress).toBe(0);
  });

  it('E05-REQ-59: a history that cannot be read says so', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.historyAnswer = () => ({ ok: false, code: 'service_unreachable' });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    expect(r.panel.view().message).toBe(en('decky.error.service_unreachable'));
  });

  it('E05-REQ-39: a held A (repeat) opens no screen after another; no third level', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('all_games');
    r.panel.button({ button: 'A', down: true });
    r.panel.button({ button: 'A', down: true, repeat: true });
    r.panel.button({ button: 'A', down: true, repeat: true });
    await flush();
    expect(r.panel.view().depth).toBe(1);
    await r.tap('A');
    expect(r.panel.view().depth).toBe(2);
    await r.tap('A');
    expect(r.panel.view().depth).toBe(2);
  });

  it('E05-REQ-37: the "To decide" entry goes once no Conflict is open', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [conflictEntry({}, 1), conflictEntry({}, 2)], offline: false } });
    const r = await rig(backend);
    await r.panel.load();
    expect(r.panel.view().rows.filter((x) => x.kind === 'to_decide')).toHaveLength(1);
    backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [], offline: false } });
    await r.panel.load();
    expect(r.panel.view().rows.filter((x) => x.kind === 'to_decide')).toHaveLength(0);
  });

  /** Holds A on the second Version of the first history, with restore answering result. */
  async function restoreWith(result: RestoreResult) {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.historyAnswer = (_a, titleId) => ({ ok: true, result: { key: gameKey(titleId), versions: threeVersions() } });
    backend.restoreAnswer = () => ({ ok: true, result });
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('history_games');
    await r.tap('A');
    await r.tap('A');
    await r.focusOn('version', 1);
    r.panel.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    r.panel.button({ button: 'A', down: false });
    await flush(20);
    return r;
  }

  it('INV-3: a restoration kept beside another Head is said kept in a conflict, not done', async () => {
    const r = await restoreWith({ version_id: 'sha256:' + 'b'.repeat(64), head: 'sha256:' + 'c'.repeat(64) });
    expect(r.panel.view().message).toBe(en('decky.history.kept_in_conflict'));
  });

  it('INV-3: a restoration whose sync met a Version not sent is said kept in a conflict', async () => {
    const id = 'sha256:' + 'b'.repeat(64);
    const r = await restoreWith({ version_id: id, head: id, sync: { items: [{ adapter: 'dolphin', state: 'conflict', action: 'conflict' }] } });
    expect(r.panel.view().message).toBe(en('decky.history.kept_in_conflict'));
  });

  it('a restoration while the emulator runs is said written when it closes', async () => {
    const id = 'sha256:' + 'b'.repeat(64);
    const r = await restoreWith({ version_id: id, head: id, sync: { items: [{ adapter: 'dolphin', state: 'behind', cause: 'emulator_running' }] } });
    expect(r.panel.view().message).toBe(en('decky.history.restore_on_close', { emulator: 'Dolphin' }));
  });

  it('offline, "To decide" says the Service cannot be reached and opens no modal', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [conflictEntry({}, 1)], offline: true } });
    const r = await rig(backend);
    await r.panel.load();
    await r.panel.decide();
    expect(r.screen.flows).toHaveLength(0);
    expect(r.panel.view().message).toBe(en('decky.error.service_unreachable'));
  });

  it('a second press while a pairing request is pending sends nothing', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const pending = deferred<Outcome<PairResult>>();
    backend.pairAnswer = () => pending.promise;
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('device');
    await r.tap('A');
    r.panel.setPairText('ABCD-2345');
    await r.focusOn('pair_send');
    await r.tap('A');
    await r.tap('A');
    expect(backend.calls.filter((c) => c.startsWith('pair:'))).toHaveLength(1);
    pending.resolve({ ok: true, result: { device_name: 'Living room PC', device_type: 'pc' } });
    await flush();
    expect(r.panel.view().message).toBe(en('decky.device.paired', { device: 'Living room PC' }));
  });

  it('E05-REQ-45: a join started before the menu closed shows its code again and goes on polling', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: { enrolled: false, saves: [] } });
    backend.joinStarted = true;
    const r = await rig(backend);
    await r.panel.load();
    await flush();
    expect(r.panel.view().code?.code).toBe('7K4M-Q2XD');
    expect(backend.calls).not.toContain('startJoin');
    backend.joinStatusAnswer = () => ({ ok: true, result: { state: 'linked', expires_in_ms: 0 } });
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    r.timers.advance(joinPollMs);
    await flush(20);
    expect(r.panel.view().rows.some((x) => x.kind === 'join')).toBe(false);
  });

  it('a join approved while the menu was closed links the Deck at the next opening', async () => {
    const backend = new FakeBackend();
    let enrolled = false;
    backend.statusAnswer = () => ({ ok: true, result: enrolled ? sevenSaves() : { enrolled: false, saves: [] } });
    backend.joinStatusAnswer = () => {
      enrolled = true;
      return { ok: true, result: { state: 'linked', expires_in_ms: 0 } };
    };
    const r = await rig(backend);
    await r.panel.load();
    await flush(20);
    expect(r.panel.view().rows.some((x) => x.kind === 'join' || x.kind === 'start')).toBe(false);
  });
});

describe('followup review (2026-12-11): the menu closes while a request is in flight', () => {
  it('a pairing sent before the menu closed is not sent again, and its outcome shows at the next opening', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    const pending = deferred<Outcome<PairResult>>();
    backend.pairAnswer = () => pending.promise;
    const r = await rig(backend);
    r.panel.attach(() => {});
    await flush();
    await r.focusOn('device');
    await r.tap('A');
    r.panel.setPairText('ABCD-2345');
    await r.focusOn('pair_send');
    await r.tap('A');
    r.panel.detach();
    pending.resolve({ ok: true, result: { device_name: 'Living room PC', device_type: 'pc' } });
    await flush();
    r.panel.attach(() => {});
    await flush();
    // Back on the panel, with the outcome; "Device and account" again sends nothing twice.
    expect(r.panel.view().depth).toBe(0);
    expect(r.panel.view().message).toBe(en('decky.device.paired', { device: 'Living room PC' }));
    expect(backend.calls.filter((c) => c.startsWith('pair:'))).toHaveLength(1);
  });

  it('an account asked before the menu closed: no second request, no already_linked message', async () => {
    const backend = new FakeBackend();
    let enrolled = false;
    backend.statusAnswer = () => ({ ok: true, result: enrolled ? sevenSaves() : { enrolled: false, saves: [] } });
    const created = deferred<Outcome<never>>();
    backend.accountAnswer = () => created.promise;
    const r = await rig(backend);
    r.panel.attach(() => {});
    await flush();
    await r.focusOn('start');
    await r.tap('A');
    r.panel.detach();
    r.panel.attach(() => {});
    await flush();
    // The wait shows, not the two choices: nothing can be asked twice.
    expect(r.panel.view().rows.some((x) => x.kind === 'start')).toBe(false);
    expect(r.panel.view().note).toBe(en('decky.pairing.wait'));
    enrolled = true;
    created.resolve({ ok: true, result: { device_name: 'Steam Deck' } } as never);
    await flush(20);
    expect(backend.calls.filter((c) => c === 'createAccount')).toHaveLength(1);
    expect(r.panel.view().rows.some((x) => x.kind === 'sync')).toBe(true);
  });

  it('already_linked from the Daemon ends the pairing as linked, never as a failure', async () => {
    const backend = new FakeBackend();
    let enrolled = false;
    backend.statusAnswer = () => ({ ok: true, result: enrolled ? sevenSaves() : { enrolled: false, saves: [] } });
    backend.accountAnswer = () => {
      enrolled = true;
      return { ok: false, code: 'already_linked' };
    };
    const r = await rig(backend);
    await r.panel.load();
    await r.focusOn('start');
    await r.tap('A');
    await flush(20);
    expect(r.panel.view().message).toBeUndefined();
    expect(r.panel.view().rows.some((x) => x.kind === 'sync')).toBe(true);
  });

  it('a code shown when the menu closed: the poll stops while it is closed and goes on at the next opening', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: { enrolled: false, saves: [] } });
    const r = await rig(backend);
    r.panel.attach(() => {});
    await flush();
    await r.focusOn('join');
    await r.tap('A');
    await flush();
    expect(r.panel.view().code?.code).toBe('7K4M-Q2XD');
    const polls = () => backend.calls.filter((c) => c === 'joinStatus').length;
    const before = polls();
    r.panel.detach();
    r.timers.advance(5 * joinPollMs);
    await flush();
    expect(polls()).toBe(before);
    r.panel.attach(() => {});
    await flush();
    expect(r.panel.view().code?.code).toBe('7K4M-Q2XD');
    r.timers.advance(joinPollMs);
    await flush();
    expect(polls()).toBe(before + 1);
    expect(backend.calls.filter((c) => c === 'startJoin')).toHaveLength(1);
  });
});
