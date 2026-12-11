// The buttons of the Steam Deck the plugin answers (EXPERIENCE.md,
// "Primitives d'interaction"): the D-pad moves the focus, A acts (held to
// confirm), B goes back, X syncs, Y shows the details. The models take
// these events only: no touch event is ever needed (E05-REQ-41).

export type Button = 'A' | 'B' | 'X' | 'Y' | 'up' | 'down' | 'left' | 'right';

export interface PadEvent {
  button: Button;
  /** true when pressed, false when released. */
  down: boolean;
  /** A repeat of a key held down (GamepadEventDetail.is_repeat). */
  repeat?: boolean;
}

/** GamepadButton of @decky/ui, by value, to keep the models free of it. */
const byCode: Readonly<Record<number, Button>> = {
  1: 'A',
  2: 'B',
  3: 'X',
  4: 'Y',
  9: 'up',
  10: 'down',
  11: 'left',
  12: 'right',
};

export function buttonOf(code: number): Button | undefined {
  return byCode[code];
}

export interface HelpItem {
  /** The glyph of the button, or "A (hold)". */
  button: string;
  label: string;
}
