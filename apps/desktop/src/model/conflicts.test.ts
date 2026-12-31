// The Conflict cards (E04-REQ-40 to E04-REQ-43, INV-4, INV-5, INV-16): the
// order of the API with this Device first, the lines of a card with their
// unknown values, the written "differs" marker and the clock warning.
import { describe, expect, it } from 'vitest';
import { createTranslator } from '../i18n';
import {
  binding,
  conflictEntry,
  conflictVersion,
  conflictIdA,
  save,
  saveKey,
  statusOf,
  titleA,
  titleB,
  titleC,
  versionA,
  versionB,
  versionC,
} from '../test/fixtures';
import {
  buildCards,
  conflictRows,
  emulatorNames,
  findEntry,
  formatDate,
  formatDuration,
  formatSize,
  historyRows,
  isClosedRefusal,
  laterRef,
  newConflictKeys,
  orderCards,
  resolvable,
  resolveErrorKey,
  restoreErrorKey,
  saveKeyId,
  statusConflictKeys,
  versionsSignature,
} from './conflicts';

const t = createTranslator('fr');
const ctx = { t, lang: 'fr', names: new Map([['eden', 'Eden']]) };

function rowOf(card: ReturnType<typeof buildCards>[number] | undefined, id: string) {
  return card?.rows.find((r) => r.id === id);
}

describe('orderCards', () => {
  it('puts the Versions of this Device first, then keeps the order of the API, never a date or a size', () => {
    const remote1 = conflictVersion({ version_id: versionA, received_at: '2026-12-01T12:00:00Z', size_bytes: 10 });
    const mine = conflictVersion({ version_id: versionB, this_device: true, received_at: '2026-12-01T08:00:00Z', size_bytes: 99 });
    const remote2 = conflictVersion({ version_id: versionC, received_at: '2026-11-01T08:00:00Z', size_bytes: 1 });
    expect(orderCards([remote1, mine, remote2]).map((v) => v.version_id)).toEqual([versionB, versionA, versionC]);
  });
});

describe('buildCards', () => {
  it('shows the lines a card knows, in order, and the origin of each Version', () => {
    const cards = buildCards(
      [
        conflictVersion({ version_id: versionA, device_name: 'Synthetic Deck', received_at: '2026-12-01T10:00:00Z' }),
        conflictVersion({ version_id: versionB, this_device: true, adapter: 'eden' }),
      ],
      ctx,
    );
    expect(cards.map((c) => c.versionId)).toEqual([versionB, versionA]);
    expect(cards.map((c) => c.origin)).toEqual([t('conflict.this_device'), t('conflict.from_device', { device: 'Synthetic Deck' })]);
    // What no card knows helps no choice: session, date, size and files are left out.
    for (const card of cards) expect(card.rows.map((r) => r.id)).toEqual(['emulator', 'upload']);
    expect(rowOf(cards[0], 'emulator')?.value).toBe('Eden');
    expect(rowOf(cards[0], 'upload')?.value).toBe(t('desktop.card.not_sent'));
    expect(rowOf(cards[1], 'upload')?.value).toBe(t('desktop.card.sent', { date: formatDate('2026-12-01T10:00:00Z', 'fr') ?? '' }));
  });

  it('says a value is unknown when the field is absent or null', () => {
    const [card] = buildCards([conflictVersion()], ctx, conflictRows, false);
    expect(card?.rows.map((r) => [r.id, r.known, r.value])).toEqual([
      ['emulator', false, t('desktop.card.emulator_unknown')],
      ['session', false, t('desktop.card.session_unknown')],
      ['upload', true, t('desktop.card.not_sent')],
      ['saved', false, t('desktop.card.saved_unknown')],
      ['size', false, t('desktop.card.size_unknown')],
      ['files', false, t('desktop.card.files_unknown')],
    ]);
    expect(card?.origin).toBe(t('conflict.from_device', { device: t('desktop.card.other_device') }));
  });

  it('marks in words the lines that differ, here the session and the size only', () => {
    const received = '2026-12-01T10:00:00Z';
    const cards = buildCards(
      [
        conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden', session_duration_ms: 3_900_000, size_bytes: 2048, received_at: received }),
        conflictVersion({ version_id: versionB, adapter: 'eden', device_name: 'Synthetic Deck', session_duration_ms: 9_600_000, size_bytes: 4096, received_at: received }),
      ],
      ctx,
    );
    for (const card of cards) {
      expect(card.rows.filter((r) => r.differs).map((r) => r.id)).toEqual(['session', 'size']);
    }
    expect(rowOf(cards[0], 'session')?.value).toBe(t('conflict.session', { duration: t('desktop.duration.hours_minutes', { hours: 1, minutes: '05' }) }));
    expect(rowOf(cards[1], 'session')?.value).toBe(t('conflict.session', { duration: t('desktop.duration.hours_minutes', { hours: 2, minutes: '40' }) }));
  });

  it('marks "not sent yet" against a sent Version as a difference', () => {
    const cards = buildCards(
      [
        conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden' }),
        conflictVersion({ version_id: versionB, adapter: 'eden', received_at: '2026-12-01T10:00:00Z' }),
      ],
      ctx,
    );
    for (const card of cards) expect(rowOf(card, 'upload')?.differs).toBe(true);
  });

  it('never counts an unknown value as a difference [HYPOTHÈSE]', () => {
    const cards = buildCards(
      [conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden', size_bytes: 10 }), conflictVersion({ version_id: versionB })],
      ctx,
    );
    for (const card of cards) expect(card.rows.some((r) => r.differs)).toBe(false);
  });

  it('puts the clock warning next to the date of the doubtful card only', () => {
    const cards = buildCards(
      [
        conflictVersion({ version_id: versionA, this_device: true, device_saved_at: '2026-12-01T09:00:00Z', clock_doubtful: true }),
        conflictVersion({ version_id: versionB, device_saved_at: '2026-12-01T09:30:00Z', clock_doubtful: false }),
      ],
      ctx,
    );
    expect(rowOf(cards[0], 'saved')?.warning).toBe(t('conflict.clock_warning'));
    expect(rowOf(cards[0], 'saved')?.value).toBe(t('desktop.card.saved_on', { date: formatDate('2026-12-01T09:00:00Z', 'fr') ?? '' }));
    expect(rowOf(cards[1], 'saved')?.warning).toBeUndefined();
  });

  it('names the emulator in the origin when both Versions are on this PC', () => {
    const cards = buildCards(
      [
        conflictVersion({ version_id: versionA, this_device: true, adapter: 'eden' }),
        conflictVersion({ version_id: versionB, this_device: true, adapter: 'lichii' }),
      ],
      ctx,
    );
    expect(cards.map((c) => c.origin)).toEqual([
      t('desktop.card.emulator_here', { emulator: 'Eden' }),
      t('desktop.card.emulator_here', { emulator: 'lichii' }),
    ]);
  });

  it('shows the changed files when the Service gives them', () => {
    const [card] = buildCards([conflictVersion({ files_changed: 2, files_total: 5 })], ctx, conflictRows, false);
    expect(rowOf(card, 'files')?.value).toBe(t('desktop.card.files_changed', { changed: 2, total: 5 }));
  });

  it('builds the compact card of the history', () => {
    const [card] = buildCards([conflictVersion({ size_bytes: 512 })], ctx, historyRows, false);
    expect(card?.rows.map((r) => r.id)).toEqual(['session', 'upload', 'size']);
  });
});

describe('formats', () => {
  it('formats a duration in hours and minutes, in minutes, or below a minute', () => {
    expect(formatDuration(30_000, t)).toBe(t('desktop.duration.under_minute'));
    expect(formatDuration(25 * 60_000, t)).toBe(t('desktop.duration.minutes', { minutes: 25 }));
    expect(formatDuration(3_900_000, t)).toBe(t('desktop.duration.hours_minutes', { hours: 1, minutes: '05' }));
    expect(formatDuration(null, t)).toBeNull();
    expect(formatDuration(undefined, t)).toBeNull();
  });

  it('formats a size in base 1024 with one decimal at most', () => {
    expect(formatSize(512, t, 'fr')).toBe(t('desktop.size.bytes', { value: 512 }));
    expect(formatSize(1536, t, 'en')).toBe(t('desktop.size.kb', { value: '1.5' }));
    expect(formatSize(1024 * 1024 * 3.25, t, 'en')).toBe(t('desktop.size.mb', { value: '3.3' }));
    expect(formatSize(null, t, 'fr')).toBeNull();
  });

  it('formats an absolute date, and nothing for a missing or invalid one', () => {
    expect(formatDate('2026-12-01T10:00:00Z', 'fr')).toBe(
      new Intl.DateTimeFormat('fr', { dateStyle: 'medium', timeStyle: 'short' }).format(new Date('2026-12-01T10:00:00Z')),
    );
    expect(formatDate(null, 'fr')).toBeNull();
    expect(formatDate('not a date', 'fr')).toBeNull();
  });
});

describe('status and postponement', () => {
  it('lists the Saves in conflict of a status, by their key', () => {
    const status = statusOf([
      save(titleA, [binding('eden', 'conflict')]),
      save(titleB, [binding('eden', 'up_to_date')], { conflict: { conflict_id: conflictIdA, versions: [] } }),
      save('0100000000030000', [binding('eden', 'up_to_date')]),
    ]);
    expect(statusConflictKeys(status)).toEqual([saveKeyId(saveKey(titleA)), saveKeyId(saveKey(titleB))]);
    expect(saveKeyId({ ...saveKey(titleA), title_id: titleA.toLowerCase() })).toBe(saveKeyId(saveKey(titleA)));
  });

  it('finds the keys that entered conflict, none at the first status', () => {
    expect(newConflictKeys(null, ['a'])).toEqual([]);
    expect(newConflictKeys(['a'], ['a', 'b'])).toEqual(['b']);
    expect(newConflictKeys(['a', 'b'], ['a'])).toEqual([]);
  });

  it('postpones by the Conflict id, else by the Version of this Device, else not at all', () => {
    const mine = conflictVersion({ version_id: versionB, this_device: true });
    expect(laterRef(conflictEntry(titleA, [mine]))).toBe(conflictIdA);
    expect(laterRef(conflictEntry(titleA, [conflictVersion(), mine], { conflict_id: '' }))).toBe(versionB);
    expect(laterRef(conflictEntry(titleA, [mine], { known_here: false }))).toBeNull();
    expect(laterRef(conflictEntry(titleA, [conflictVersion()], { conflict_id: '' }))).toBeNull();
  });

  it('maps the refusals to their message, and any other code to the generic one', () => {
    expect(resolveErrorKey('unsent_version')).toBe('desktop.conflict.error.unsent_version');
    expect(resolveErrorKey('internal_error')).toBe('desktop.conflict.error.generic');
    expect(restoreErrorKey('version_gone')).toBe('desktop.restore.error.version_gone');
    expect(restoreErrorKey('http_500')).toBe('desktop.restore.error.generic');
  });

  it('reads unknown_version as a Conflict decided elsewhere, like conflict_closed', () => {
    expect(resolveErrorKey('unknown_version')).toBe('desktop.conflict.error.conflict_closed');
    expect(resolveErrorKey('conflict_closed')).toBe('desktop.conflict.error.conflict_closed');
    expect(isClosedRefusal('unknown_version')).toBe(true);
    expect(isClosedRefusal('unsent_version')).toBe(false);
    expect(isClosedRefusal(null)).toBe(false);
  });

  it('decides from the window only a Conflict the Service knows [HYPOTHÈSE]', () => {
    expect(resolvable(conflictEntry(titleA, []))).toBe(true);
    expect(resolvable(conflictEntry(titleA, [], { conflict_id: '' }))).toBe(false);
  });

  it('tells when the Versions of a Conflict change, whatever their order, and finds the entry of a Save', () => {
    const a = conflictVersion({ version_id: versionA });
    const b = conflictVersion({ version_id: versionB });
    const c = conflictVersion({ version_id: versionC });
    expect(versionsSignature(conflictEntry(titleA, [a, b]))).toBe(versionsSignature(conflictEntry(titleA, [b, a])));
    expect(versionsSignature(conflictEntry(titleA, [a, b]))).not.toBe(versionsSignature(conflictEntry(titleA, [a, b, c])));
    const list = [conflictEntry(titleA, [a]), conflictEntry(titleB, [b])];
    expect(findEntry(list, { ...saveKey(titleB), title_id: titleB.toLowerCase() })?.versions).toEqual([b]);
    expect(findEntry(list, saveKey(titleC))).toBeUndefined();
    expect(findEntry(null, saveKey(titleA))).toBeUndefined();
  });

  it('takes the display names of the emulators from the status', () => {
    const names = emulatorNames(statusOf([save(titleA, [binding('eden', 'up_to_date'), binding('gone', 'failed', { display_name: undefined })])]));
    expect([...names]).toEqual([['eden', 'Eden']]);
    expect(emulatorNames(null).size).toBe(0);
  });
});
