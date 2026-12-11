import { describe, expect, it } from 'vitest';

import type { Outcome, ResolveResult } from '../backend';
import { createTranslator } from '../i18n';
import { FakeBackend, ManualTimers, conflictEntry, deferred, flush, gameKey } from '../testing';
import { ConflictFlow, buildCards, cardRows, laterGuardMs, laterRef, matchConflicts, resolvable } from './conflicts';
import { formatDate } from './format';
import { holdMs } from './hold';

const en = createTranslator('en');
const ctx = { t: en, lang: 'en', names: new Map([['dolphin', 'Dolphin']]) };

function flowRig(entries = [conflictEntry()], simplePress = false) {
  const backend = new FakeBackend();
  const timers = new ManualTimers();
  const toasts: string[] = [];
  const flow = new ConflictFlow(entries, 'gate', { backend, timers, t: en, lang: 'en', names: ctx.names, toast: (s) => toasts.push(s), simplePress });
  timers.advance(laterGuardMs);
  return { backend, timers, toasts, flow };
}

describe('version cards', () => {
  it('E05-REQ-49, E05-REQ-50, E05-REQ-51, INV-5: this Deck first, six lines, the clock warning beside the date, nothing selected', () => {
    const entry = conflictEntry();
    const cards = buildCards(entry.versions, ctx);
    expect(cards.map((c) => c.thisDevice)).toEqual([true, false]);
    for (const card of cards) {
      expect(card.rows.map((r) => r.id)).toEqual(cardRows);
      expect(Object.keys(card).sort()).toEqual(['rows', 'thisDevice', 'versionId']);
    }
    const [deck, pc] = cards;
    expect(deck?.rows.map((r) => r.text)).toEqual([
      en('conflict.this_device'),
      'Dolphin',
      en('conflict.session', { duration: '40 min' }),
      en('decky.card.not_sent'),
      en('decky.card.saved_on', { date: formatDate('2026-12-10T08:00:00Z', 'en') ?? '' }),
      '30 kB',
    ]);
    expect(deck?.rows[4]?.warning).toBeUndefined();
    expect(pc?.rows[0]?.text).toBe('From Living room PC');
    expect(pc?.rows[1]?.text).toBe(en('decky.card.emulator_unknown'));
    expect(pc?.rows[2]?.text).toBe(en('conflict.session', { duration: '1 hr 55 min' }));
    expect(pc?.rows[3]?.text).toBe(en('decky.card.sent', { date: formatDate('2026-12-09T21:14:00Z', 'en') ?? '' }));
    expect(pc?.rows[4]?.warning).toBe(en('conflict.clock_warning'));
  });

  it('an unknown value says so', () => {
    const [card] = buildCards(
      [{ version_id: 'v', this_device: false, adapter: '', device_name: '', session_duration_ms: null, received_at: null, size_bytes: null }],
      ctx,
    );
    expect(card?.rows.map((r) => r.text)).toEqual([
      en('conflict.from_device', { device: en('decky.card.other_device') }),
      en('decky.card.emulator_unknown'),
      en('decky.card.session_unknown'),
      en('decky.card.not_sent'),
      en('decky.card.date_unknown'),
      en('decky.card.size_unknown'),
    ]);
  });

  it('the items of a prepare find their Conflicts by conflict_id, else by key', () => {
    const a = conflictEntry({}, 1);
    const b = conflictEntry({ key: gameKey('OTHER1') }, 2);
    expect(matchConflicts([{ adapter: 'dolphin', state: 'conflict', conflict_id: b.conflict_id }], [a, b])).toEqual([b]);
    expect(matchConflicts([{ adapter: 'dolphin', state: 'conflict', key: gameKey('gale01') }], [a, b])).toEqual([a]);
    expect(matchConflicts([{ adapter: 'dolphin', state: 'up_to_date', key: gameKey() }], [a, b])).toEqual([]);
    expect(matchConflicts([{ adapter: 'dolphin', state: 'conflict', key: { ...gameKey(), slot: '2' } }], [a, b])).toEqual([]);
  });

  it('later names the Conflict, else the Version of this Deck, else nothing; a Conflict not sent cannot be decided', () => {
    const e = conflictEntry();
    expect(laterRef(e)).toBe(e.conflict_id);
    expect(laterRef({ ...e, conflict_id: '' })).toBe(e.versions[1]?.version_id);
    expect(laterRef({ ...e, known_here: false })).toBeNull();
    expect(resolvable({ ...e, conflict_id: '' })).toBe(false);
  });
});

describe('conflict modal', () => {
  it('E05-REQ-49, E05-REQ-52, INV-5: two cards, none focused nor selected, the reassurance, no default action on A', async () => {
    const r = flowRig();
    const view = r.flow.view();
    expect(view.cards).toHaveLength(2);
    expect(view.cards.every((c) => !c.focused && c.progress === 0)).toBe(true);
    expect(view.reassure).toBe(en('conflict.reassure'));
    expect(view.title).toBe(en('conflict.title', { game: 'GALE01' }));
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(2_000);
    await flush();
    expect(r.backend.calls).toEqual([]);
  });

  it('E05-REQ-53, E05-REQ-56, INV-7: A held 800 ms on the other device keeps its Version, then conflict.done', async () => {
    const r = flowRig();
    const entry = r.flow.entries[0];
    r.flow.button({ button: 'right', down: true });
    r.flow.button({ button: 'right', down: true });
    expect(r.flow.focus).toBe(1);
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    await flush();
    expect(r.backend.calls).toEqual([`resolve:${entry?.versions[0]?.version_id}`]);
    expect(r.toasts).toEqual([en('conflict.done', { device: 'Living room PC' })]);
    expect(await r.flow.finished).toEqual({ resolved: 1, open: 0 });
  });

  it('E05-REQ-54: released at 500 ms, nothing is chosen and the gauge goes back to 0', async () => {
    const r = flowRig();
    r.flow.button({ button: 'left', down: true });
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(500);
    expect(r.flow.view().cards[0]?.progress).toBeCloseTo(500 / holdMs);
    r.flow.button({ button: 'A', down: false });
    expect(r.flow.view().cards[0]?.progress).toBe(0);
    r.timers.advance(2_000);
    await flush();
    expect(r.backend.calls).toEqual([]);
  });

  it('E05-REQ-55, INV-18: B postpones by its ref, chooses nothing; a refused postponement goes on anyway', async () => {
    const r = flowRig();
    r.backend.laterAnswer = () => ({ ok: false, code: 'unreachable' });
    r.flow.button({ button: 'B', down: true });
    await flush();
    expect(r.backend.calls).toEqual([`later:${r.flow.entries[0]?.conflict_id}`]);
    expect(await r.flow.finished).toEqual({ resolved: 0, open: 1 });
  });

  it('E05-REQ-57: three Conflicts, one per screen, the next after a choice or B, no action on all', async () => {
    const entries = [conflictEntry({}, 1), conflictEntry({ key: gameKey('G2') }, 2), conflictEntry({ key: gameKey('G3') }, 3)];
    const r = flowRig(entries);
    expect(r.flow.view().position).toBe('Conflict 1 of 3');
    r.flow.button({ button: 'B', down: true });
    await flush();
    expect(r.flow.current).toBe(entries[1]);
    // A B pressed for the previous Conflict never skips this one.
    r.flow.button({ button: 'B', down: true });
    await flush();
    expect(r.flow.current).toBe(entries[1]);
    r.timers.advance(laterGuardMs);
    r.flow.button({ button: 'right', down: true });
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    await flush();
    expect(r.flow.current).toBe(entries[2]);
    expect(r.flow.focus).toBeNull();
    r.timers.advance(laterGuardMs);
    r.flow.button({ button: 'B', down: true, repeat: true });
    await flush();
    expect(r.flow.current).toBe(entries[2]);
    r.flow.button({ button: 'B', down: true });
    await flush();
    expect(r.backend.calls.filter((c) => c.startsWith('later:')).every((c) => c !== 'later:')).toBe(true);
    expect(await r.flow.finished).toEqual({ resolved: 1, open: 2 });
  });

  it('E05-REQ-58: with the simple press, a short press on A chooses', async () => {
    const r = flowRig([conflictEntry()], true);
    r.flow.focusCard(0);
    r.flow.button({ button: 'A', down: true });
    await flush();
    expect(r.backend.calls).toEqual([`resolve:${r.flow.entries[0]?.versions[1]?.version_id}`]);
    expect(r.toasts).toEqual([en('conflict.done', { device: 'Steam Deck' })]);
  });

  it('a refused choice says why and leaves the Conflict open', async () => {
    const r = flowRig();
    r.backend.resolveAnswer = () => ({ ok: false, code: 'unsent_version' });
    r.flow.focusCard(1);
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    await flush();
    expect(r.toasts).toEqual([en('decky.error.unsent_version')]);
    expect(await r.flow.finished).toEqual({ resolved: 0, open: 1 });
  });

  it('INV-3: closed during a pending resolve, the flow ends only once resolve answered, with conflict.done', async () => {
    const r = flowRig();
    const pending = deferred<Outcome<ResolveResult>>();
    r.backend.resolveAnswer = () => pending.promise;
    r.flow.focusCard(1);
    r.flow.button({ button: 'A', down: true });
    r.timers.advance(holdMs);
    await flush();
    let settled = false;
    void r.flow.finished.then(() => (settled = true));
    r.flow.close();
    await flush();
    expect(settled).toBe(false);
    expect(r.flow.isClosed).toBe(false);
    const id = r.flow.entries[0]?.versions[0]?.version_id ?? '';
    pending.resolve({ ok: true, result: { chosen: id, head: id } });
    expect(await r.flow.finished).toEqual({ resolved: 1, open: 0 });
    expect(r.toasts).toEqual([en('conflict.done', { device: 'Living room PC' })]);
  });

  it('E05-REQ-58: the help names a single press when the simple press is on', () => {
    expect(flowRig([conflictEntry()], true).flow.view().help[0]?.button).toBe(en('decky.help.press_a'));
    expect(flowRig().flow.view().help[0]?.button).toBe(en('decky.help.hold_a'));
  });

  it('Y shows the details and chooses nothing', () => {
    const r = flowRig();
    r.flow.button({ button: 'Y', down: true });
    expect(r.flow.view().details).toBe(true);
    expect(r.backend.calls).toEqual([]);
  });
});
