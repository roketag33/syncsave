// A gamepad: the cross and the left stick as the arrows, the triggers for the
// consoles, the bottom button to choose, the right one to go back; nothing while another window has the focus.
import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { padReadMs, pressesOf, useGamepad } from './useGamepad';

type Pad = { connected: boolean; buttons: { pressed: boolean }[]; axes: number[] };
const pad = (held: number[] = [], axes: number[] = [0, 0, 0, 0]): Pad => ({
  connected: true,
  buttons: Array.from({ length: 16 }, (_, i) => ({ pressed: held.includes(i) })),
  axes,
});

let now: Pad[] = [];
let focused = true;
const wait = (ms = padReadMs) => act(() => vi.advanceTimersByTime(ms));
const press = (button: number) => {
  now = [pad([button])];
  wait();
  now = [pad()];
  wait();
};

function Page({ onKey, onClick }: { onKey: (key: string) => void; onClick: () => void }) {
  useGamepad();
  return (
    <div onKeyDown={(e) => onKey(e.key)}>
      <button onClick={onClick}>un</button>
      <button>deux</button>
      <button tabIndex={-1}>hors</button>
    </div>
  );
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'performance'] });
  now = [pad()];
  focused = true;
  Object.defineProperty(navigator, 'getGamepads', { value: () => now, configurable: true });
  vi.spyOn(document, 'hasFocus').mockImplementation(() => focused);
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  delete (navigator as unknown as Record<string, unknown>).getGamepads;
});

function start() {
  const keys: string[] = [];
  const clicks = vi.fn();
  render(<Page onKey={(k) => keys.push(k)} onClick={clicks} />);
  wait();
  return { keys, clicks };
}

describe('a gamepad', () => {
  it('reads the cross, the left stick one way at a time, and the triggers', () => {
    const read = (p: Pad) => [...pressesOf(p as unknown as Gamepad)];
    expect(read(pad([12]))).toEqual(['ArrowUp']);
    expect(read(pad([], [0.9, 0.6, 0, 0]))).toEqual(['ArrowRight']);
    expect(read(pad([], [0, 0, 0.1, -0.8]))).toEqual([]);
    expect(read(pad([4]))).toEqual(['PageUp']);
    expect(read(pad([7]))).toEqual(['PageDown']);
    expect(read(pad([3]))).toEqual(['v']);
    expect(read(pad([], [0.2, 0.2, 0, 0]))).toEqual([]);
    expect(read(pad([0, 1]))).toEqual(['choose', 'Escape']);
  });

  it('moves the focus, chooses and goes back', () => {
    const { keys, clicks } = start();
    press(13);
    expect(screen.getByText('un')).toHaveFocus();
    press(0);
    expect(clicks).toHaveBeenCalledTimes(1);
    press(15);
    expect(screen.getByText('deux')).toHaveFocus();
    // No further: the last one is out of the way of Tab too.
    press(15);
    expect(screen.getByText('deux')).toHaveFocus();
    press(1);
    expect(keys).toEqual(['ArrowRight', 'ArrowRight', 'Escape']);
  });

  it('repeats an arrow that is held, never the button that chooses', () => {
    const { keys, clicks } = start();
    act(() => screen.getByText('un').focus());
    now = [pad([0])];
    wait(1_000);
    expect(clicks).toHaveBeenCalledTimes(1);
    now = [pad([15])];
    wait(1_000);
    expect(keys.length).toBeGreaterThan(3);
  });

  it('leaves alone the presses made in another window, the game', () => {
    const { keys } = start();
    act(() => screen.getByText('un').focus());
    focused = false;
    now = [pad([15])];
    wait(1_000);
    focused = true;
    wait(1_000);
    expect(keys).toEqual([]);
    press(15);
    press(15);
    expect(keys.length).toBeGreaterThan(0);
  });

  it('changes nothing where the web view has no gamepad', () => {
    delete (navigator as unknown as Record<string, unknown>).getGamepads;
    const timer = vi.spyOn(globalThis, 'setInterval');
    render(<Page onKey={() => undefined} onClick={() => undefined} />);
    expect(timer).not.toHaveBeenCalled();
  });
});
