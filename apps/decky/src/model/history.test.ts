import { describe, expect, it } from 'vitest';

import { createTranslator } from '../i18n';
import { threeVersions } from '../testing';
import { formatDate } from './format';
import { historyLines, restoreBlocked, restoreRefusal } from './history';

const en = createTranslator('en');
const ctx = { t: en, lang: 'en', names: new Map<string, string>() };

describe('history', () => {
  it('E05-REQ-59, INV-16: the order of the answer is kept, never sorted by the date of a device', () => {
    const versions = threeVersions();
    const lines = historyLines(versions, ctx);
    expect(lines.map((l) => l.versionId)).toEqual(versions.map((v) => v.version_id));
    // The device dates are out of order; the lines are not sorted by them.
    const saved = versions.map((v) => v.device_saved_at ?? '');
    expect([...saved].sort()).not.toEqual(saved);
    expect(lines[0]).toMatchObject({ head: true, mark: en('decky.history.current') });
    expect(lines[1]?.mark).toBeUndefined();
    expect(lines[1]?.confirm).toBe(en('restore.confirm', { date: formatDate(versions[1]?.received_at, 'en') ?? '' }));
  });

  it('E05-REQ-60: the Head has nothing to restore; an open Conflict blocks every restoration', () => {
    const versions = threeVersions();
    const lines = historyLines(versions, ctx);
    expect(restoreRefusal(lines[0]!, lines)).toBe('decky.history.nothing_to_restore');
    expect(restoreRefusal(lines[1]!, lines)).toBeUndefined();
    const blocked = versions.map((v, i) => ({ ...v, in_open_conflict: i === 2 }));
    const blockedLines = historyLines(blocked, ctx);
    expect(restoreBlocked(blocked)).toBe(true);
    expect(restoreRefusal(blockedLines[1]!, blockedLines)).toBe('decky.history.conflict_first');
  });
});
