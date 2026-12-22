// Story 5.4: SyncSave updated from the panel, played by the buttons of the
// Deck against a fake backend.
import { describe, expect, it } from 'vitest';

import type { Outcome, UpdateResult } from './backend';
import { createBackend } from './backend';
import { catalog, createTranslator, languages, type Lang } from './i18n';
import { PanelState } from './model/panelstate';
import { checkEveryMs, isNewer, progressPollMs, updateCauseKey, updateTextKeys } from './model/update';
import { FakeBackend, ManualTimers, conflictEntry, decodeQr, deferred, flush, sevenSaves } from './testing';

const en = createTranslator('en');
const page = 'https://sync.example.test/download';

const published = (over: Partial<UpdateResult> = {}): Outcome<UpdateResult> => ({
  ok: true,
  result: {
    state: 'available',
    current_version: '0.1.0',
    available_version: '0.2.0',
    kind: 'daemon',
    download_url: page,
    plugin_version: '0.2.0',
    ...over,
  },
});

async function rig(check: Outcome<UpdateResult> = published(), lang: Lang = 'en') {
  const backend = new FakeBackend();
  backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
  backend.updateCheckAnswer = () => check;
  const timers = new ManualTimers();
  let renders = 0;
  const panel = new PanelState({ backend, timers, lang: () => lang, decide: () => Promise.resolve(null), store: null });
  const open = async () => {
    panel.attach(() => renders++);
    await flush(30);
  };
  await open();
  const press = async (kind: string) => {
    const index = panel.view().rows.findIndex((r) => r.kind === kind);
    if (index < 0) throw new Error(`no row ${kind}`);
    panel.setFocus(index);
    panel.button({ button: 'A', down: true });
    panel.button({ button: 'A', down: false });
    await flush(30);
  };
  const row = () => panel.view().rows.find((r) => r.kind === 'update');
  const count = (call: string) => backend.calls.filter((c) => c === call).length;
  return { backend, timers, panel, open, press, row, count, renders: () => renders };
}

describe('update from the panel', () => {
  it('E05-REQ-70, E05-REQ-71, E05-REQ-72: the panel says it, the player installs it, the progress and the new version show', async () => {
    const r = await rig();
    expect(r.row()?.label).toBe('Version 0.2.0 is available');
    await r.press('update');
    expect(r.panel.view().depth).toBe(1);
    expect(r.panel.view().lines).toEqual(['Version 0.2.0 is available', 'Installed on this device: 0.1.0']);
    expect(r.panel.view().rows.map((x) => [x.kind, x.label])).toEqual([['update_apply', 'Update']]);
    // Nothing without the press.
    r.timers.advance(checkEveryMs);
    await flush(20);
    expect(r.count('updateApply')).toBe(0);

    const pending = deferred<Outcome<UpdateResult>>();
    r.backend.updateApplyAnswer = () => pending.promise;
    await r.press('update_apply');
    expect(r.panel.view().rows).toEqual([]);
    expect(r.panel.view().lines?.[0]).toBe('Updating…');

    r.backend.statusAnswer = () => ({
      ok: true,
      result: { ...sevenSaves(), update_progress: { version: '0.2.0', received_bytes: 4_200, size_bytes: 10_000 } },
    });
    r.timers.advance(progressPollMs);
    await flush(20);
    expect(r.panel.view().lines?.[0]).toBe('Downloading: 42%');

    r.backend.statusAnswer = () => ({ ok: false, code: 'unreachable' });
    r.timers.advance(progressPollMs);
    await flush(20);
    expect(r.panel.view().lines?.[0]).toBe('SyncSave is restarting…');

    r.backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    pending.resolve({ ok: true, result: { state: 'installed', current_version: '0.2.0', available_version: '0.2.0', restarted: true } });
    await flush(30);
    expect(r.panel.view().lines).toEqual(['SyncSave 0.2.0 is installed and running.']);
    expect(r.panel.view().failure).toBeUndefined();
    expect(r.timers.pending()).toBe(0);
    r.panel.back();
    expect(r.row()).toBeUndefined();
    expect(r.count('updateApply')).toBe(1);
  });

  it('E05-REQ-74, INV-9: a refused signature shows its cause, on the panel too, and can be tried again', async () => {
    const r = await rig();
    r.backend.updateApplyAnswer = () => ({ ok: true, result: { state: 'refused', code: 'update_invalid_signature', current_version: '0.1.0' } });
    await r.press('update');
    await r.press('update_apply');
    const cause = "The offered update isn't signed by SyncSave, so it was refused.";
    expect(r.panel.view().failure).toBe(cause);
    expect(r.panel.view().rows.map((x) => x.label)).toEqual(['Try again']);
    r.panel.back();
    expect(r.row()?.cause).toBe(cause);

    // Refused by the check already: the cause, and nothing to press.
    const refused = await rig({ ok: true, result: { state: 'refused', code: 'update_invalid_signature', current_version: '0.1.0', plugin_version: '0.1.0' } });
    expect(refused.row()?.cause).toBe(cause);
    await refused.press('update');
    expect(refused.panel.view().rows).toEqual([]);
  });

  it.each([
    ['postponed', 'update_game_running', 'A game is running. Close it, then try again.'],
    ['rolled_back', undefined, "The new version didn't start, so the previous one is back. Your saves weren't changed."],
    ['refused', 'update_digest_mismatch', "The downloaded update doesn't match the signed version, so it was deleted."],
    ['refused', 'code_of_the_future', 'The update was refused.'],
    ['state_of_the_future', undefined, 'The update was refused.'],
    ['unsupported', undefined, "This version of SyncSave can't update from here. Install the latest plugin again in Decky."],
  ])('INV-9: %s (%s) is said', async (state, code, said) => {
    const r = await rig();
    r.backend.updateApplyAnswer = () => ({ ok: true, result: { state, ...(code ? { code } : {}) } });
    await r.press('update');
    await r.press('update_apply');
    expect(r.panel.view().failure).toBe(said);
  });

  it('INV-9: a Daemon that does not answer the update is said', async () => {
    const r = await rig();
    r.backend.updateApplyAnswer = () => ({ ok: false, code: 'unreachable' });
    await r.press('update');
    await r.press('update_apply');
    expect(r.panel.view().failure).toBe(en('decky.toast.daemon_unreachable'));
  });

  it('E05-REQ-72: one update at a time, kept when the menu closes, never beside a synchronisation', async () => {
    const r = await rig();
    const syncing = deferred<Outcome<{ sent: number; failed: number; pending: number }>>();
    r.backend.syncAnswer = () => syncing.promise;
    await r.press('sync');
    await r.press('update');
    await r.press('update_apply');
    expect(r.count('updateApply')).toBe(0);
    expect(r.panel.view().message).toBe('Syncing…');
    syncing.resolve({ ok: true, result: { sent: 0, failed: 0, pending: 0 } });
    await flush(30);

    const pending = deferred<Outcome<UpdateResult>>();
    r.backend.updateApplyAnswer = () => pending.promise;
    await r.press('update_apply');
    void r.panel.update.apply();
    r.panel.detach();
    await r.open();
    expect(r.row()?.label).toBe('Updating…');
    expect(r.count('updateApply')).toBe(1);
    pending.resolve({ ok: true, result: { state: 'rolled_back' } });
    await flush(30);
    expect(r.row()?.cause).toContain('previous one is back');
  });

  it('E05-REQ-78: a newer plugin gives the short address of the download page and its QR code; nothing installs it', async () => {
    const r = await rig(published({ state: 'up_to_date', current_version: '0.2.0', plugin_version: '0.1.0' }));
    expect(r.row()?.label).toBe('New plugin: version 0.2.0');
    await r.press('update');
    const view = r.panel.view();
    expect(view.rows).toEqual([]);
    expect(view.link?.url).toBe('sync.example.test/download');
    expect(decodeQr(view.link?.modules ?? [])).toBe(page);
    expect(view.lines).toEqual(['The plugin has a version 0.2.0 too. Download its ZIP file, then install it in Decky over the old one.']);

    // Both: the Daemon can be updated here, the plugin cannot.
    const both = await rig(published({ plugin_version: '0.1.0' }));
    await both.press('update');
    expect(both.panel.view().rows.map((x) => x.kind)).toEqual(['update_apply']);
    expect(both.panel.view().link?.url).toBe('sync.example.test/download');
  });

  it('E05-REQ-77: a Daemon of the plugin taken back when it was installed is said', async () => {
    const r = await rig(published({ setup: 'rolled_back' }));
    expect(r.row()?.cause).toContain("didn't start");
  });

  it('E05-REQ-79: an older Daemon, without the address, the progress or the operation', async () => {
    const r = await rig({ ok: true, result: { state: 'available', current_version: '0.1.0', available_version: '0.2.0', plugin_version: '0.1.0' } });
    await r.press('update');
    expect(r.panel.view().link).toBeUndefined();
    expect(r.panel.view().lines).toContain('The plugin has a version 0.2.0 too. Its ZIP file is on the SyncSave download page.');
    const pending = deferred<Outcome<UpdateResult>>();
    r.backend.updateApplyAnswer = () => pending.promise;
    await r.press('update_apply');
    r.timers.advance(progressPollMs);
    await flush(20);
    expect(r.panel.view().lines?.[0]).toBe('Updating…');

    const none = await rig({ ok: true, result: { state: 'unsupported', plugin_version: '0.2.0' } });
    expect(none.row()?.cause).toContain("can't update from here");
    await none.press('update');
    expect(none.panel.view().rows).toEqual([]);
  });

  it('E05-REQ-79: a newer Daemon with states and fields this plugin does not know', async () => {
    for (const result of [{ state: 'scheduled' }, { state: 'available', available_version: 'next', current_version: '0.1.0' }, null]) {
      const r = await rig({ ok: true, result: result as UpdateResult });
      expect(r.row()).toBeUndefined();
      expect(r.panel.view().rows.map((x) => x.kind)).toContain('sync');
    }
    const odd = await rig(published({ plugin_version: '0.1.0', download_url: 'javascript:alert(1)' }));
    await odd.press('update');
    expect(odd.panel.view().link).toBeUndefined();
  });

  it('E05-REQ-70: nothing is said when up to date, offline or without an account, and an opened panel asks once an hour', async () => {
    const r = await rig(published({ state: 'up_to_date', current_version: '0.2.0' }));
    expect(r.row()).toBeUndefined();
    r.panel.detach();
    await r.open();
    expect(r.count('updateCheck')).toBe(1);
    r.timers.advance(checkEveryMs);
    r.panel.detach();
    await r.open();
    expect(r.count('updateCheck')).toBe(2);

    const offline = await rig({ ok: true, result: { state: 'refused', code: 'update_unreachable', current_version: '0.1.0', plugin_version: '0.1.0' } });
    expect(offline.row()).toBeUndefined();
    offline.panel.detach();
    await offline.open();
    expect(offline.count('updateCheck')).toBe(2);

    const alone = await rig();
    alone.panel.detach();
    alone.backend.calls.length = 0;
    alone.backend.statusAnswer = () => ({ ok: true, result: { enrolled: false, saves: [] } });
    alone.timers.advance(checkEveryMs);
    await alone.open();
    expect(alone.count('updateCheck')).toBe(0);
  });

  it('E05-REQ-72: the row that appears never slides under the focus', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: sevenSaves() });
    backend.conflictsAnswer = () => ({ ok: true, result: { conflicts: [conflictEntry()], offline: false } });
    const pending = deferred<Outcome<UpdateResult>>();
    backend.updateCheckAnswer = () => pending.promise;
    const panel = new PanelState({ backend, timers: new ManualTimers(), lang: () => 'en', decide: () => Promise.resolve(null), store: null });
    panel.attach(() => {});
    await flush(30);
    panel.setFocus(3);
    const focused = panel.view().rows[3]?.id;
    pending.resolve(published());
    await flush(30);
    expect(panel.view().rows.some((x) => x.kind === 'update')).toBe(true);
    expect(panel.view().rows[panel.view().focus]?.id).toBe(focused);
  });

  it('versions are ordered as the Daemon orders them', () => {
    expect(isNewer('0.10.0', '0.9.9')).toBe(true);
    expect(isNewer('0.2.0', '0.2.0-dev')).toBe(true);
    for (const [a, b] of [['0.2.0', '0.2.0'], ['0.1.9', '0.2.0'], ['0.2.0-dev', '0.2.0'], ['x', '0.1.0'], [undefined, '0.1.0'], ['0.2.0', undefined]]) {
      expect(isNewer(a, b), `${a} ${b}`).toBe(false);
    }
  });

  it('INV-13: every text is in the three languages', () => {
    for (const lang of languages) for (const key of updateTextKeys) expect(catalog[lang][key], `${lang} ${key}`).toBeDefined();
    expect(updateCauseKey('constructor')).toBe('desktop.cause.update_refused');
  });

  it('the backend calls the routes of main.py', async () => {
    const routes: string[] = [];
    const backend = createBackend(((route: string) => () => {
      routes.push(route);
      return Promise.resolve({ ok: true, result: { state: 'up_to_date' } });
    }) as Parameters<typeof createBackend>[0]);
    await backend.updateCheck();
    await backend.updateApply();
    expect(routes).toEqual(['update_check', 'update_apply']);
  });
});
