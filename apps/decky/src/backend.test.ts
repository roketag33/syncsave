import { describe, expect, it } from 'vitest';

import { createBackend } from './backend';

describe('backend', () => {
  it('INV-3: prepare sends the time left and the same moment on the system clock', async () => {
    const calls: Array<{ route: string; args: unknown[] }> = [];
    const callable = (route: string) =>
      (...args: unknown[]) => {
        calls.push({ route, args });
        return Promise.resolve({ ok: true, result: { items: [] } });
      };
    const backend = createBackend(callable as Parameters<typeof createBackend>[0], () => 1_700_000_000_000);
    await backend.prepare('dolphin-emu', 7.5);
    expect(calls).toEqual([{ route: 'prepare', args: ['dolphin-emu', 7.5, 1_700_000_007_500] }]);
  });

  it('story 5.2: each operation calls its route of main.py with its arguments', async () => {
    const calls: Array<{ route: string; args: unknown[] }> = [];
    const callable = (route: string) =>
      (...args: unknown[]) => {
        calls.push({ route, args });
        return Promise.resolve({ ok: true, result: null });
      };
    const b = createBackend(callable as Parameters<typeof createBackend>[0]);
    await b.status();
    await b.conflicts();
    await b.resolve('v1');
    await b.later('c1');
    await b.history('dolphin', 'GALE01');
    await b.restore('dolphin', 'GALE01', 'v2');
    await b.createAccount();
    await b.startJoin();
    await b.joinStatus();
    await b.cancelJoin();
    await b.pair('ab cd-2345');
    await b.markFirstLaunch();
    expect(calls).toEqual([
      { route: 'status', args: [] },
      { route: 'conflicts', args: [] },
      { route: 'resolve', args: ['v1'] },
      { route: 'later', args: ['c1'] },
      { route: 'history', args: ['dolphin', 'GALE01'] },
      { route: 'restore', args: ['dolphin', 'GALE01', 'v2'] },
      { route: 'create_account', args: [] },
      { route: 'start_join', args: [] },
      { route: 'join_status', args: [] },
      { route: 'cancel_join', args: [] },
      { route: 'pair', args: ['ab cd-2345'] },
      { route: 'mark_first_launch', args: [] },
    ]);
  });

  it('a backend answer not shaped as an outcome, or a rejection, is unreachable', async () => {
    const backend = createBackend(((route: string) => () =>
      route === 'sync' ? Promise.reject(new Error('gone')) : Promise.resolve('odd')) as Parameters<typeof createBackend>[0]);
    expect(await backend.finish('x')).toEqual({ ok: false, code: 'unreachable' });
    expect(await backend.sync()).toEqual({ ok: false, code: 'unreachable' });
  });
});
