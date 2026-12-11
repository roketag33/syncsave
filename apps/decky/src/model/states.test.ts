import { describe, expect, it } from 'vitest';

import { catalog, createTranslator, languages } from '../i18n';
import { causeKey, globalState, knownCauses, saveState, stateCodes, stateLooks } from './states';

const en = createTranslator('en');

describe('states', () => {
  it('story: each of the seven states has a translated label and an icon, in en, fr and es', () => {
    expect(stateCodes).toHaveLength(7);
    for (const lang of languages) {
      const t = createTranslator(lang);
      for (const code of stateCodes) {
        const look = stateLooks[code];
        expect(catalog[lang][look.labelKey], `${lang} ${code}`).toBeDefined();
        expect(t(look.labelKey)).not.toBe(look.labelKey);
        expect(look.icon.trim()).not.toBe('');
      }
    }
    // Never a colour alone: two states never share both icon and word.
    const pairs = new Set(stateCodes.map((c) => `${stateLooks[c].icon}|${stateLooks[c].labelKey}`));
    expect(pairs.size).toBe(7);
  });

  it('the state of a Save follows the priority of the desktop; an open Conflict is a conflict', () => {
    const b = (state: string) => ({ adapter: 'x', state });
    expect(saveState([b('up_to_date'), b('failed'), b('conflict')], false)).toBe('failed');
    expect(saveState([b('upload_pending'), b('local_changes')], false)).toBe('local_changes');
    expect(saveState([b('up_to_date')], true)).toBe('conflict');
    expect(saveState([b('odd')], false)).toBe('up_to_date');
  });

  it('E05-REQ-33: the global state is failed > conflict > syncing > waiting > offline > up to date, icon and word', () => {
    const status = (states: string[], offline = false) => ({
      enrolled: true,
      offline,
      saves: states.map((state) => ({ key: { system: 'gc', title_id: state, format_family: 'gci', slot: '' }, bindings: [{ adapter: 'd', state }] })),
    });
    expect(globalState(status(['conflict', 'failed']), 1, true, en).code).toBe('failed');
    expect(globalState(status(['up_to_date']), 2, true, en).code).toBe('conflict');
    expect(globalState(status(['local_changes']), 0, true, en).code).toBe('syncing');
    expect(globalState(status(['behind', 'unverified']), 0, false, en).code).toBe('waiting');
    expect(globalState(status(['upload_pending']), 0, false, en).code).toBe('offline');
    expect(globalState(status(['up_to_date'], true), 0, false, en).code).toBe('offline');
    const ok = globalState(status(['up_to_date']), 0, false, en);
    expect(ok).toEqual({ code: 'ok', icon: '✓', label: en('decky.global.ok'), tone: 'ok' });
  });

  it('E05-REQ-38: a known cause has its own text, any other the generic one', () => {
    for (const cause of knownCauses) expect(causeKey(cause)).toBe(`decky.cause.${cause}`);
    // Story 5.3: every licence code has the short licence text, not the generic one.
    for (const cause of ['licence_trial_ended', 'licence_refunded', 'licence_expired', 'licence_new_code']) {
      expect(causeKey(cause)).toBe('decky.licence.cause_paused');
    }
    expect(causeKey('a_cause_of_tomorrow')).toBe('decky.cause.other');
    expect(causeKey(undefined)).toBe('decky.cause.other');
  });
});
