import { describe, expect, it } from 'vitest';

import { FakeBackend } from '../testing';
import { FirstLaunch } from './firstlaunch';

describe('first launch', () => {
  it('E05-REQ-61, OKR-5: without an account, POST /v1/setup/launch once per load', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: true, result: { enrolled: false, saves: [] } });
    const first = new FirstLaunch(backend);
    await first.atLoad();
    await first.atLoad();
    await first.onStatus({ enrolled: false, saves: [] });
    expect(backend.calls).toEqual(['status', 'markFirstLaunch']);
  });

  it('a linked Deck records nothing; a failure is ignored in silence', async () => {
    const linked = new FakeBackend();
    await new FirstLaunch(linked).atLoad();
    expect(linked.calls).toEqual(['status']);

    const failing = new FakeBackend();
    failing.firstLaunchAnswer = () => {
      throw new Error('boom');
    };
    await expect(new FirstLaunch(failing).onStatus({ enrolled: false, saves: [] })).resolves.toBeUndefined();
  });

  it('an unreachable Daemon at the load: the next status read decides', async () => {
    const backend = new FakeBackend();
    backend.statusAnswer = () => ({ ok: false, code: 'unreachable' });
    const first = new FirstLaunch(backend);
    await first.atLoad();
    await first.onStatus({ enrolled: false, saves: [] });
    expect(backend.calls).toEqual(['status', 'markFirstLaunch']);
  });
});
