import { describe, expect, it } from 'vitest';

import { createTranslator } from '../i18n';
import { FakeBackend, ManualTimers, flush } from '../testing';
import { PairingFlow, formatCountdown, joinPollMs, pairDevice, pairUrlOf } from './pairing';

const en = createTranslator('en');

function rig() {
  const backend = new FakeBackend();
  const timers = new ManualTimers();
  let linked = 0;
  const flow = new PairingFlow(backend, timers, () => {}, () => linked++);
  return { backend, timers, flow, linked: () => linked };
}

describe('pairing', () => {
  it('E05-REQ-43: two choices only, the focus on joining', () => {
    const r = rig();
    expect(r.flow.state).toEqual({ step: 'choices', focus: 'join' });
  });

  it('E05-REQ-44: joining shows the code XXXX-XXXX, asks every second, shows a new code, ends linked', async () => {
    const r = rig();
    await r.flow.join();
    expect(r.backend.calls).toEqual(['startJoin']);
    expect(r.flow.state).toMatchObject({ step: 'joining', code: '7K4M-Q2XD', pairUrl: 'sync.example.test/pair' });
    expect(r.flow.state.code).toMatch(/^[2-9A-HJKMNP-Z]{4}-[2-9A-HJKMNP-Z]{4}$/);
    expect(r.flow.countdown()).toBe('10:00');
    r.timers.advance(joinPollMs - 1);
    expect(r.backend.calls).toEqual(['startJoin']);
    r.timers.advance(1);
    await flush();
    expect(r.backend.calls).toEqual(['startJoin', 'joinStatus']);
    r.backend.joinStatusAnswer = () => ({ ok: true, result: { state: 'waiting', pairing_code: 'ABCD-EFGH', expires_in_ms: 600_000 } });
    r.timers.advance(joinPollMs);
    await flush();
    expect(r.flow.state.code).toBe('ABCD-EFGH');
    r.backend.joinStatusAnswer = () => ({ ok: false, code: 'service_unreachable' });
    r.timers.advance(joinPollMs);
    await flush();
    expect(r.flow.state.step).toBe('joining');
    r.backend.joinStatusAnswer = () => ({ ok: true, result: { state: 'linked', expires_in_ms: 0 } });
    r.timers.advance(joinPollMs);
    await flush();
    expect(r.flow.state.step).toBe('linked');
    expect(r.linked()).toBe(1);
    const polls = r.backend.calls.length;
    r.timers.advance(10 * joinPollMs);
    await flush();
    expect(r.backend.calls).toHaveLength(polls);
    expect(r.backend.calls.filter((c) => c !== 'startJoin' && c !== 'joinStatus')).toEqual([]);
  });

  it('E05-REQ-44: B while the code shows cancels the pairing and goes back to the choices', async () => {
    const r = rig();
    await r.flow.join();
    expect(r.flow.back()).toBe(true);
    await flush();
    expect(r.backend.calls).toEqual(['startJoin', 'cancelJoin']);
    expect(r.flow.state).toEqual({ step: 'choices', focus: 'join' });
    r.timers.advance(5 * joinPollMs);
    await flush();
    expect(r.backend.calls).toEqual(['startJoin', 'cancelJoin']);
  });

  it('a pairing that ends at the Daemon (none) goes back to the choices', async () => {
    const r = rig();
    await r.flow.join();
    r.backend.joinStatusAnswer = () => ({ ok: true, result: { state: 'none', expires_in_ms: 0 } });
    r.timers.advance(joinPollMs);
    await flush();
    expect(r.flow.state.step).toBe('choices');
  });

  it('E05-REQ-45, INV-20: starting creates the account without any input', async () => {
    const r = rig();
    await r.flow.start();
    expect(r.backend.calls).toEqual(['createAccount']);
    expect(r.flow.state.step).toBe('linked');
    expect(r.linked()).toBe(1);
  });

  it('too_many_accounts, too_many_pairings or an unreachable Daemon: a message, back to the two choices', async () => {
    for (const [code, key, step] of [
      ['too_many_accounts', 'decky.error.too_many_accounts', 'start'],
      ['unreachable', 'decky.toast.daemon_unreachable', 'start'],
      ['too_many_pairings', 'decky.error.too_many_pairings', 'join'],
      ['unreachable', 'decky.toast.daemon_unreachable', 'join'],
    ] as const) {
      const r = rig();
      r.backend.accountAnswer = () => ({ ok: false, code });
      r.backend.startJoinAnswer = () => ({ ok: false, code });
      await (step === 'start' ? r.flow.start() : r.flow.join());
      expect(r.flow.state).toMatchObject({ step: 'choices', errorKey: key });
    }
  });

  it('E05-REQ-46: a linked Deck sends the typed code as is; each refusal has its own text', async () => {
    const backend = new FakeBackend();
    expect(await pairDevice(backend, 'ab cd-2345', en)).toEqual({ ok: true, deviceName: 'Living room PC' });
    expect(backend.calls).toEqual(['pair:ab cd-2345']);
    const codes = ['pairing_code_invalid', 'pairing_code_expired', 'pairing_code_used', 'too_many_code_attempts', 'too_many_pairings'];
    const keys = new Set<string>();
    for (const code of codes) {
      backend.pairAnswer = () => ({ ok: false, code });
      const out = await pairDevice(backend, 'XXXX-XXXX', en);
      expect(out).toEqual({ ok: false, errorKey: `decky.error.${code}` });
      if (!out.ok) keys.add(en(out.errorKey));
    }
    expect(keys.size).toBe(codes.length);
  });

  it('the address and the countdown', () => {
    expect(pairUrlOf('https://sync.example.test/')).toBe('sync.example.test/pair');
    expect(pairUrlOf('')).toBeUndefined();
    expect(formatCountdown(61_001)).toBe('1:02');
  });
});
