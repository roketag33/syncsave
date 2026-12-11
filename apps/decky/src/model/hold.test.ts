import { describe, expect, it } from 'vitest';

import { ManualTimers } from '../testing';
import { Hold, holdMs } from './hold';

function rig(simple = false) {
  const timers = new ManualTimers();
  let confirmed = 0;
  const hold = new Hold(timers, () => confirmed++, simple);
  return { timers, hold, confirmed: () => confirmed };
}

describe('hold to confirm', () => {
  it('E05-REQ-53: A held 800 ms confirms once, the gauge going from 0 to 1', () => {
    const r = rig();
    expect(holdMs).toBe(800);
    r.hold.press();
    r.timers.advance(400);
    expect(r.hold.progress()).toBeCloseTo(0.5);
    expect(r.confirmed()).toBe(0);
    r.timers.advance(400);
    expect(r.confirmed()).toBe(1);
    expect(r.hold.progress()).toBe(1);
    r.timers.advance(5_000);
    r.hold.press(true);
    expect(r.confirmed()).toBe(1);
  });

  it('E05-REQ-54: released at 500 ms, nothing is confirmed and the gauge empties', () => {
    const r = rig();
    r.hold.press();
    r.timers.advance(500);
    r.hold.release();
    expect(r.hold.progress()).toBe(0);
    r.timers.advance(1_000);
    expect(r.confirmed()).toBe(0);
    expect(r.timers.pending()).toBe(0);
  });

  it('a repeated key event is not a new press', () => {
    const r = rig();
    r.hold.press(true);
    r.timers.advance(1_000);
    expect(r.confirmed()).toBe(0);
  });

  it('E05-REQ-58: with the simple press, the first press confirms', () => {
    const r = rig(true);
    r.hold.press();
    expect(r.confirmed()).toBe(1);
    r.hold.press();
    expect(r.confirmed()).toBe(1);
    r.hold.release();
    r.hold.press();
    expect(r.confirmed()).toBe(2);
  });
});
