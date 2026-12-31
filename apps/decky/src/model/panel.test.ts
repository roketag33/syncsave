import { describe, expect, it } from 'vitest';

import { createTranslator } from '../i18n';
import { sevenSaves } from '../testing';
import { Navigation, maxDepth } from './navigation';
import { buildPanel, recentCount } from './panel';

const en = createTranslator('en');

describe('panel', () => {
  it('E05-REQ-33, E05-REQ-34, E05-REQ-35, E05-REQ-38: global state, 5 recent, all 7, the cause of the failed one', () => {
    const view = buildPanel(sevenSaves(), 0, false, en);
    expect(view.global.code).toBe('failed');
    expect(view.global.icon).toBe('⚠');
    expect(view.global.label).toBe(en('decky.global.failed'));
    expect(view.all).toHaveLength(7);
    expect(view.recent).toHaveLength(recentCount);
    const failed = view.all.find((l) => l.state === 'failed');
    expect(failed?.cause).toBe(en('decky.cause.write_error'));
    expect(failed?.stateLabel).toBe(en('state.failed'));
    // Each line: its state by its word and its icon.
    for (const line of view.all) {
      expect(line.stateLabel).not.toMatch(/^state\./);
      expect(line.icon).not.toBe('');
    }
    // The name: the emulator name of the catalogue, else the title id.
    expect(view.all[0]).toMatchObject({ name: 'Dolphin', detail: 'GAME01' });
    expect(view.all[1]).toMatchObject({ name: 'GAME02' });
  });

  it('E05-REQ-34, INV-16: the recent games follow the last sessions, then the order of the status', () => {
    const view = buildPanel(sevenSaves(), 0, false, en);
    expect(view.recent.map((l) => l.key?.title_id)).toEqual(['GAME05', 'GAME07', 'GAME01', 'GAME02', 'GAME03']);
  });

  it('a save deleted from this Deck comes last, without a failure nor a wait', () => {
    const save = (title: string, ...bindings: { adapter: string; state: string; cause?: string }[]) => ({
      key: { system: 'nds', title_id: title, format_family: 'f', slot: '' },
      bindings,
    });
    const gone = { adapter: 'melonds', state: 'behind', cause: 'save_removed' };
    const view = buildPanel(
      { enrolled: true, sessions: [{ adapter: 'melonds' }], saves: [save('A', gone), save('B', gone, { adapter: 'x', state: 'up_to_date' })] },
      0,
      false,
      en,
    );
    expect(view.global.code).toBe('ok');
    expect(view.all.map((l) => l.key?.title_id)).toEqual(['B', 'A']);
    expect(view.recent.map((l) => l.key?.title_id)).toEqual(['B', 'A']);
    expect(view.all[0]).toMatchObject({ state: 'up_to_date', removed: false, cause: undefined });
    expect(view.all[1]).toMatchObject({ tone: 'neutral', stateLabel: 'Deleted', cause: 'Deleted from this device. It stays in your account.' });
  });

  it('E05-REQ-37: "To decide (2)" with two open Conflicts, then nothing', () => {
    expect(buildPanel(sevenSaves(), 2, false, en).toDecide).toBe('To decide (2)');
    expect(buildPanel(sevenSaves(), 0, false, en).toDecide).toBeUndefined();
    expect(createTranslator('fr')('decky.panel.to_decide', { n: 2 })).toBe('À trancher (2)');
  });

  it('Bindings of an Adapter out of the catalogue: one failed line, no history', () => {
    const view = buildPanel({ enrolled: true, saves: [{ bindings: [{ adapter: 'gone', state: 'failed', cause: 'unknown_adapter' }] }] }, 0, false, en);
    expect(view.all[0]).toMatchObject({ name: 'gone', state: 'failed', cause: en('decky.cause.unknown_adapter'), key: undefined });
  });
});

describe('navigation', () => {
  it('E05-REQ-39, E05-REQ-40: at most two levels, B goes up, nothing on the panel', () => {
    const nav = new Navigation<string>();
    expect(nav.back()).toBe(false);
    expect(nav.push('all_games')).toBe(true);
    expect(nav.push('history')).toBe(true);
    expect(nav.depth).toBe(maxDepth);
    expect(nav.push('third')).toBe(false);
    expect(nav.top).toBe('history');
    expect(nav.back()).toBe(true);
    expect(nav.back()).toBe(true);
    expect(nav.depth).toBe(0);
    expect(nav.back()).toBe(false);
  });
});
