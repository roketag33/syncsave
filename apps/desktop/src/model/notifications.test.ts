// E04-REQ-94, E04-REQ-95 (ECR-23): the rule of the system notifications.
// One notification for a new Conflict, for problems that last more than 15
// minutes without a break (once per run), for a storage that goes away
// (once each time) and for a trial about to end (once per end of trial);
// none for a successful upload. Monotonic times only (INV-16).
import { describe, expect, it } from 'vitest';
import { binding, licence, save, statusOf, titleA, titleB } from '../test/fixtures';
import { failureNotifyMs, initialNotifyState, nextNotifications, type NotifyState } from './notifications';

const minute = 60_000;

function kinds(result: { notifications: { kind: string }[] }): string[] {
  return result.notifications.map((n) => n.kind);
}

describe('nextNotifications', () => {
  it('tells a new Conflict, a failure of 16 minutes, and nothing for a successful upload', () => {
    const upToDate = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    let state: NotifyState = initialNotifyState();
    let r = nextNotifications(state, { status: upToDate, problems: 0 }, 0);
    expect(r.notifications).toEqual([]);
    state = r.state;

    // A Conflict is detected.
    const conflict = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    r = nextNotifications(state, { status: conflict, problems: 0 }, 2_000);
    expect(r.notifications).toEqual([{ kind: 'conflict', bodyKey: 'desktop.notify.conflict', args: { n: 1 } }]);
    state = r.state;
    // The same Conflict at the next status: nothing more.
    r = nextNotifications(state, { status: conflict, problems: 0 }, 4_000);
    expect(r.notifications).toEqual([]);
    state = r.state;

    // A failure that lasts 16 minutes, without a break.
    const failed = statusOf([save(titleB, [binding('eden', 'failed', { cause: 'write_error' })])]);
    const start = 10 * minute;
    for (let at = start; at <= start + 15 * minute; at += minute) {
      r = nextNotifications(state, { status: failed, problems: 1 }, at);
      expect(r.notifications, `at ${at - start} ms`).toEqual([]);
      state = r.state;
    }
    r = nextNotifications(state, { status: failed, problems: 1 }, start + 16 * minute);
    expect(r.notifications).toEqual([{ kind: 'failure', bodyKey: 'desktop.notify.failure' }]);
    state = r.state;
    // Once per run: it goes on, nothing more.
    r = nextNotifications(state, { status: failed, problems: 1 }, start + 40 * minute);
    expect(r.notifications).toEqual([]);
    state = r.state;

    // A successful upload (the save is up to date again): no notification.
    const sent = statusOf([save(titleA, [binding('eden', 'up_to_date')]), save(titleB, [binding('eden', 'up_to_date')])]);
    r = nextNotifications(state, { status: sent, problems: 0 }, start + 41 * minute);
    expect(r.notifications).toEqual([]);
    state = r.state;
    const pending = statusOf([save(titleA, [binding('eden', 'upload_pending')])], { queue_length: 1 });
    r = nextNotifications(state, { status: pending, problems: 0 }, start + 42 * minute);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: sent, problems: 0 }, start + 43 * minute);
    expect(r.notifications).toEqual([]);
  });

  it('starts a new run of problems after a break', () => {
    const failed = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'write_error' })])]);
    const ok = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    let r = nextNotifications(initialNotifyState(), { status: failed, problems: 1 }, 0);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 10 * minute);
    // A break: the run starts again.
    r = nextNotifications(r.state, { status: ok, problems: 0 }, 11 * minute);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 12 * minute);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 12 * minute + failureNotifyMs);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 12 * minute + failureNotifyMs + 1);
    expect(kinds(r)).toEqual(['failure']);
    // Told once, then a break and a new run of 16 minutes: told again.
    r = nextNotifications(r.state, { status: ok, problems: 0 }, 40 * minute);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 41 * minute);
    r = nextNotifications(r.state, { status: failed, problems: 1 }, 57 * minute);
    expect(kinds(r)).toEqual(['failure']);
  });

  it('says nothing for the Conflicts already open at the first status, and counts the new ones together', () => {
    const open = statusOf([save(titleA, [binding('eden', 'conflict')])]);
    let r = nextNotifications(initialNotifyState(), { status: open, problems: 0 }, 0);
    expect(r.notifications).toEqual([]);
    const two = statusOf([save(titleA, [binding('eden', 'conflict')]), save(titleB, [binding('lichii', 'conflict')])]);
    r = nextNotifications(r.state, { status: two, problems: 0 }, 2_000);
    expect(r.notifications).toEqual([{ kind: 'conflict', bodyKey: 'desktop.notify.conflict', args: { n: 1 } }]);
  });

  it('tells a storage that went away once each time it goes', () => {
    const away = statusOf([
      save(titleA, [binding('eden', 'failed', { cause: 'storage_error' })]),
      save(titleB, [binding('eden', 'failed', { cause: 'storage_not_connected' })]),
    ]);
    const back = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
    let r = nextNotifications(initialNotifyState(), { status: back, problems: 0 }, 0);
    r = nextNotifications(r.state, { status: away, problems: 2 }, 2_000);
    expect(kinds(r)).toEqual(['storage']);
    r = nextNotifications(r.state, { status: away, problems: 2 }, 4_000);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: back, problems: 0 }, 6_000);
    r = nextNotifications(r.state, { status: away, problems: 2 }, 8_000);
    expect(kinds(r)).toEqual(['storage']);
    // A storage already away at the first status is not told (each launch).
    r = nextNotifications(initialNotifyState(), { status: away, problems: 2 }, 0);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: away, problems: 2 }, 2_000);
    expect(r.notifications).toEqual([]);
    // Another failure is no storage that went away.
    const other = statusOf([save(titleA, [binding('eden', 'failed', { cause: 'write_error' })])]);
    r = nextNotifications(initialNotifyState(), { status: other, problems: 1 }, 0);
    expect(r.notifications).toEqual([]);
  });

  it('tells a trial about to end once per end of trial, with the days of the Service', () => {
    const until = '2026-12-15T12:00:00Z';
    const days = (n: number | null, extra = {}) => statusOf([], { licence: licence({ trial_days_left: n, upload_until: until, ...extra }) });
    let r = nextNotifications(initialNotifyState(), { status: days(4), problems: 0 }, 0);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: days(3), problems: 0 }, 2_000);
    expect(r.notifications).toEqual([{ kind: 'trial', bodyKey: 'desktop.notify.trial', args: { n: 3 } }]);
    expect(r.state.trialTold).toBe(until);
    r = nextNotifications(r.state, { status: days(2), problems: 0 }, 4_000);
    expect(r.notifications).toEqual([]);
    // Remembered across launches by the caller.
    r = nextNotifications(initialNotifyState(until), { status: days(1), problems: 0 }, 0);
    expect(r.notifications).toEqual([]);
    // No count, no day left, or not a trial: nothing.
    for (const status of [days(null), days(0), days(2, { licence_state: 'active' })]) {
      expect(nextNotifications(initialNotifyState(), { status, problems: 0 }, 0).notifications).toEqual([]);
    }
  });

  it('tells a new version once, after the game', () => {
    const offer = (version: string, automatic: boolean) =>
      statusOf([], { update: { available_version: version, automatic, waiting: false, ready: false } });
    let r = nextNotifications(initialNotifyState(), { status: offer('0.2.0', true), problems: 0, playing: true }, 0);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: offer('0.2.0', true), problems: 0 }, 2_000);
    expect(r.notifications).toEqual([{ kind: 'update', bodyKey: 'desktop.notify.update_auto' }]);
    r = nextNotifications(r.state, { status: offer('0.2.0', false), problems: 0 }, 4_000);
    expect(r.notifications).toEqual([]);
    r = nextNotifications(r.state, { status: offer('0.3.0', false), problems: 0 }, 6_000);
    expect(r.notifications).toEqual([{ kind: 'update', bodyKey: 'desktop.notify.update' }]);
    expect(nextNotifications(initialNotifyState(null, '0.3.0'), { status: offer('0.3.0', true), problems: 0 }, 0).notifications).toEqual([]);
  });
});
