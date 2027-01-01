// A gamepad, with the habits of a launcher: the cross and the left stick are
// the arrows, the triggers change the console, the bottom button plays the game
// chosen and presses anything else, the right one goes back, the top one turns
// the shelf from cartridges to covers. Without a pad,
// or in a web view without navigator.getGamepads, nothing runs. Nothing is read
// either while another window has the focus: a game may be using the pad.
import { useEffect } from 'react';
import { tabStops } from '../components/Modal';

export const padReadMs = 33;
const holdMs = 380;
const repeatMs = 110;
const push = 0.5;

type Press = 'ArrowUp' | 'ArrowDown' | 'ArrowLeft' | 'ArrowRight' | 'PageUp' | 'PageDown' | 'v' | 'choose' | 'Escape';
const arrows: readonly Press[] = ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'];

/** What is held on a pad of the standard layout. */
export function pressesOf(pad: Pick<Gamepad, 'buttons' | 'axes'>): Set<Press> {
  const held = new Set<Press>();
  const button = (i: number) => pad.buttons[i]?.pressed === true;
  const axis = (i: number) => pad.axes[i] ?? 0;
  // The stick goes one way at a time: the one it leans to most.
  const [h, v] = [axis(0), axis(1)];
  if (Math.max(Math.abs(h), Math.abs(v)) >= push) {
    if (Math.abs(h) > Math.abs(v)) held.add(h > 0 ? 'ArrowRight' : 'ArrowLeft');
    else held.add(v > 0 ? 'ArrowDown' : 'ArrowUp');
  }
  if (button(12)) held.add('ArrowUp');
  if (button(13)) held.add('ArrowDown');
  if (button(14)) held.add('ArrowLeft');
  if (button(15)) held.add('ArrowRight');
  if (button(4) || button(6)) held.add('PageUp');
  if (button(5) || button(7)) held.add('PageDown');
  if (button(3)) held.add('v');
  if (button(0)) held.add('choose');
  if (button(1)) held.add('Escape');
  return held;
}

/** Plays one press in the page, as the keyboard would. */
export function playPress(press: Press): void {
  const root = document.querySelector<HTMLElement>('[role="dialog"]') ?? document.body;
  const stops = tabStops(root).filter((el) => el.tabIndex >= 0);
  const active = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
  if (press === 'choose') {
    const play = () => document.querySelector<HTMLElement>('[data-play]');
    if (!active) stops[0]?.focus();
    else if (active.matches('.shelf__cart[aria-current="true"]') && play()) play()?.click();
    else {
      active.click();
      // A save taken: the next press plays it.
      if (active.matches('.save[aria-pressed]')) setTimeout(() => play()?.focus());
    }
    return;
  }
  const key = new KeyboardEvent('keydown', { key: press, bubbles: true, cancelable: true });
  (active ?? root.querySelector('.shelf') ?? root).dispatchEvent(key);
  if (key.defaultPrevented || !arrows.includes(press)) return;
  // Nobody took the arrow: the focus goes to the next control, or the one before.
  const at = active ? stops.indexOf(active) : -1;
  const step = press === 'ArrowDown' || press === 'ArrowRight' ? 1 : -1;
  stops[Math.max(0, Math.min(stops.length - 1, at + step))]?.focus();
}

export function useGamepad(): void {
  useEffect(() => {
    if (typeof navigator.getGamepads !== 'function') return;
    let timer: ReturnType<typeof setInterval> | undefined;
    /** What is held, and when it plays again. */
    const held = new Map<Press, number>();
    let away = true;
    const read = () => {
      const pads = navigator.getGamepads().filter((p): p is Gamepad => p !== null && p.connected);
      if (pads.length === 0) {
        clearInterval(timer);
        timer = undefined;
        return;
      }
      const now = performance.now();
      const presses = new Set(pads.flatMap((p) => [...pressesOf(p)]));
      const here = document.visibilityState === 'visible' && document.hasFocus();
      for (const press of held.keys()) if (!presses.has(press)) held.delete(press);
      for (const press of presses) {
        const due = held.get(press);
        if (!here || away) held.set(press, Infinity); // held since another window: not for this one
        else if (due === undefined) {
          held.set(press, arrows.includes(press) ? now + holdMs : Infinity);
          playPress(press);
        } else if (now >= due) {
          held.set(press, now + repeatMs);
          playPress(press);
        }
      }
      away = !here;
    };
    const start = () => {
      timer ??= setInterval(read, padReadMs);
    };
    window.addEventListener('gamepadconnected', start);
    if (navigator.getGamepads().some((p) => p !== null)) start();
    return () => {
      window.removeEventListener('gamepadconnected', start);
      clearInterval(timer);
    };
  }, []);
}
