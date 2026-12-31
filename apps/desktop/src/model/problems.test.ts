// E04-REQ-12, E04-REQ-13, INV-9: one entry per game and cause of the failed
// Bindings, each with a cause, a consequence and an action; the failure of
// a request has its entry too.
import { describe, expect, it } from 'vitest';
import { catalog, createTranslator } from '../i18n';
import { binding, keylessSave, save, statusOf, titleA, titleB } from '../test/fixtures';
import { buildRows } from './games';
import {
  allProblems,
  bindingProblems,
  causeKey,
  isSettled,
  knownCauses,
  knownUpdateCodes,
  requestProblem,
  requestProblemId,
  stillWaits,
  updateCauseKey,
  updateProblem,
  updateProblemId,
  withActiveProblem,
} from './problems';

const t = createTranslator('fr');

describe('bindingProblems', () => {
  it('gives one entry per game and cause, in the order of the rows', () => {
    const rows = buildRows(
      statusOf([
        save(titleB, [binding('eden', 'failed', { cause: 'read_error' })]),
        save(titleA, [
          binding('eden', 'failed', { cause: 'storage_error' }),
          binding('lichii', 'failed', { cause: 'storage_error' }),
          binding('lichii', 'failed', { cause: 'save_absent', profile_id: 'B'.repeat(32) }),
          binding('eden', 'up_to_date', { profile_id: 'C'.repeat(32) }),
        ]),
      ]),
      t,
      'fr',
    );
    const problems = bindingProblems(rows);
    expect(problems.map((p) => p.id)).toEqual([
      `switch/${titleA}:storage_error`,
      `switch/${titleA}:save_absent`,
      `switch/${titleB}:read_error`,
    ]);
    expect(problems[0]).toMatchObject({
      game: t('desktop.games.unnamed', { title_id: titleA }),
      cause: 'storage_error',
      causeKey: 'desktop.cause.storage_error',
      consequenceKey: 'desktop.problems.consequence_kept',
      action: { kind: 'retry' },
    });
  });

  // INV-9: a full, silent or withdrawn storage tells its own cause.
  it.each(['storage_auth_failed', 'storage_unavailable', 'storage_refused', 'storage_kind_unsupported'])('names the cause %s of the storage of the player', (cause) => {
    expect(causeKey(cause)).toBe(`desktop.cause.${cause}`);
  });

  it('asks before sending a much smaller save', () => {
    const rows = buildRows(
      statusOf([
        save(titleA, [
          binding('eden', 'failed', { cause: 'shrink_unconfirmed' }),
          binding('lichii', 'failed', { cause: 'shrink_unconfirmed' }),
        ]),
      ]),
      t,
      'fr',
    );
    expect(bindingProblems(rows)).toEqual([
      {
        id: `switch/${titleA}:shrink_unconfirmed`,
        game: t('desktop.games.unnamed', { title_id: titleA }),
        cause: 'shrink_unconfirmed',
        causeKey: 'desktop.cause.shrink_unconfirmed',
        consequenceKey: 'desktop.problems.consequence_not_sent',
        action: {
          kind: 'send_anyway',
          targets: [
            { adapter: 'eden', title_id: titleA },
            { adapter: 'lichii', title_id: titleA },
          ],
        },
      },
    ]);
  });

  it('uses the generic cause for an unknown or missing code, and keeps the code', () => {
    const rows = buildRows(
      statusOf([save(titleA, [binding('eden', 'failed', { cause: 'version_mismatch' }), binding('lichii', 'failed')])]),
      t,
      'fr',
    );
    const problems = bindingProblems(rows);
    expect(problems.map((p) => [p.cause, p.causeKey])).toEqual([
      ['version_mismatch', 'desktop.cause.generic'],
      ['generic', 'desktop.cause.generic'],
    ]);
  });

  it('lists the Bindings of an emulator no longer in the catalogue', () => {
    const rows = buildRows(statusOf([keylessSave([binding('gone', 'failed', { cause: 'unknown_adapter' })])]), t, 'fr');
    expect(bindingProblems(rows)).toMatchObject([{ cause: 'unknown_adapter', causeKey: 'desktop.cause.unknown_adapter' }]);
  });

  it('has no entry without a failed Binding', () => {
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'conflict'), binding('lichii', 'upload_pending')])]), t, 'fr');
    expect(bindingProblems(rows)).toEqual([]);
  });
});

describe('request problems', () => {
  it('name the cause of a failed request, else a failure of the synchronisation', () => {
    expect(requestProblem('storage_error')).toEqual({
      id: requestProblemId,
      cause: 'storage_error',
      causeKey: 'desktop.cause.storage_error',
      consequenceKey: 'desktop.problems.consequence_kept',
      action: { kind: 'retry' },
    });
    expect(requestProblem('http_502').causeKey).toBe('desktop.cause.daemon_error');
  });

  it('come first, before the Bindings', () => {
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'failed', { cause: 'read_error' })])]), t, 'fr');
    expect(allProblems(rows, 'daemon_error').map((p) => p.id)).toEqual([requestProblemId, `switch/${titleA}:read_error`]);
    expect(allProblems(rows, null).map((p) => p.id)).toEqual([`switch/${titleA}:read_error`]);
  });
});

describe('isSettled', () => {
  it('holds only without a failed Binding nor waiting work', () => {
    expect(isSettled(statusOf([]))).toBe(true);
    expect(isSettled(statusOf([save(titleA, [binding('eden', 'up_to_date'), binding('lichii', 'conflict')])]))).toBe(true);
    expect(isSettled(statusOf([save(titleA, [binding('eden', 'unverified')])]))).toBe(true);
    for (const state of ['failed', 'local_changes', 'behind', 'upload_pending'] as const) {
      expect(isSettled(statusOf([save(titleA, [binding('eden', 'up_to_date'), binding('lichii', state)])])), state).toBe(false);
    }
    expect(isSettled(statusOf([save(titleA, [binding('eden', 'up_to_date')])], { queue_length: 1 }))).toBe(false);
  });

  it('a save deleted from this device is no problem, and nothing waits for it', () => {
    const s = statusOf([save(titleA, [binding('eden', 'behind', { cause: 'save_removed' })])]);
    expect(allProblems(buildRows(s, t, 'fr'), null)).toEqual([]);
    expect(isSettled(s)).toBe(true);
    expect(stillWaits(s)).toBe(false);
    expect(stillWaits(statusOf([save(titleA, [binding('eden', 'behind')])]))).toBe(true);
  });
});

describe('withActiveProblem', () => {
  it('keeps only the toasts whose entry is still in Problems (E04-REQ-14)', () => {
    const toasts = [
      { id: 1, problemId: requestProblemId },
      { id: 2, problemId: `switch/${titleA}:read_error` },
    ];
    expect(withActiveProblem(toasts, [requestProblem('daemon_error')]).map((x) => x.id)).toEqual([1]);
    expect(withActiveProblem(toasts, [])).toEqual([]);
  });

  it('keeps an information toast, which points to no problem', () => {
    const toasts: { id: number; problemId?: string }[] = [{ id: 1, problemId: requestProblemId }, { id: 2 }];
    expect(withActiveProblem(toasts, []).map((x) => x.id)).toEqual([2]);
  });
});

describe('causes', () => {
  it('each have a message in the three languages', () => {
    for (const cause of knownCauses) {
      for (const lang of ['en', 'fr', 'es'] as const) expect(catalog[lang][causeKey(cause)]).toBeTruthy();
    }
    expect(causeKey('something_else')).toBe('desktop.cause.generic');
  });
});

// Story 4.1, E04-REQ-32, INV-9: while GET /v1/status carries update_failure,
// Problems lists it with its cause, the version kept, and a new check.
describe('update problems', () => {
  it('name the refusal, keep the code, and offer a new check', () => {
    expect(updateProblem({ code: 'update_invalid_signature', version: '0.3.0' })).toEqual({
      id: updateProblemId,
      cause: 'update_invalid_signature',
      causeKey: 'desktop.cause.update_not_authentic',
      consequenceKey: 'desktop.problems.consequence_update_kept',
      action: { kind: 'check_update' },
    });
    expect(updateCauseKey('update_digest_mismatch')).toBe('desktop.cause.update_corrupted');
    expect(updateCauseKey('update_size_mismatch')).toBe('desktop.cause.update_corrupted');
    expect(updateCauseKey('update_downgrade')).toBe('desktop.cause.update_downgrade');
    expect(updateCauseKey('update_something_new')).toBe('desktop.cause.update_refused');
    expect(updateCauseKey('constructor')).toBe('desktop.cause.update_refused');
  });

  it('come after the failed request and before the Bindings, only while reported', () => {
    const rows = buildRows(statusOf([save(titleA, [binding('eden', 'failed', { cause: 'read_error' })])]), t, 'fr');
    expect(allProblems(rows, 'daemon_error', { code: 'update_downgrade' }).map((p) => p.id)).toEqual([
      requestProblemId,
      updateProblemId,
      `switch/${titleA}:read_error`,
    ]);
    expect(allProblems(rows, null, null).map((p) => p.id)).toEqual([`switch/${titleA}:read_error`]);
    expect(allProblems([], null, undefined)).toEqual([]);
  });

  it('each have a message in the three languages, with the action and the consequence', () => {
    const keys = [
      ...knownUpdateCodes.map(updateCauseKey),
      updateCauseKey('unknown'),
      'desktop.problems.consequence_update_kept',
      'desktop.action.check_update',
    ];
    for (const key of keys) {
      for (const lang of ['en', 'fr', 'es'] as const) expect(catalog[lang][key], `${lang} ${key}`).toBeTruthy();
    }
    expect(createTranslator('fr')('desktop.cause.update_not_authentic')).not.toContain('{product}');
  });
});
