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

  it('a backend answer not shaped as an outcome, or a rejection, is unreachable', async () => {
    const backend = createBackend(((route: string) => () =>
      route === 'sync' ? Promise.reject(new Error('gone')) : Promise.resolve('odd')) as Parameters<typeof createBackend>[0]);
    expect(await backend.finish('x')).toEqual({ ok: false, code: 'unreachable' });
    expect(await backend.sync()).toEqual({ ok: false, code: 'unreachable' });
  });
});
