// The visual tokens of the plugin, from DESIGN.md: no text under 16 px on
// the Deck (E05-REQ-42, typography.deck-body), the pairing code in 28 px
// (pairing-code), the focus ring of the controller (focus-ring-controller:
// 4 px #ECEEF2 on #22324F), the gauge of the hold (hold-to-confirm: #8AB4FF
// on #2C313A) and the colours of the states, never alone: each state also
// has an icon and a word.
import type { CSSProperties } from 'react';

import type { Tone } from './model/states';

/** The smallest text the plugin draws. */
export const minFontPx = 16;

/** Every font size the plugin declares, in px. */
export const fontSizes = {
  body: 16,
  detail: 16,
  help: 16,
  cardRow: 16,
  title: 20,
  code: 28,
} as const;

export const colors = {
  surface: '#1A1D23',
  sunken: '#000000',
  border: '#2C313A',
  ink: '#ECEEF2',
  inkSecondary: '#A9B0BC',
  accent: '#8AB4FF',
  accentDim: '#22324F',
  focusRing: '#ECEEF2',
} as const;

export const toneColors: Readonly<Record<Tone, string>> = {
  ok: '#4FC98B',
  sync: '#8AB4FF',
  attention: '#F2B84B',
  error: '#FF7A7A',
  neutral: '#A9B0BC',
};

/** focus-ring-controller: 4 px ring on the accent-dim background. */
export const focusRing = { width: 4, color: colors.focusRing, background: colors.accentDim } as const;

/** hold-to-confirm: the gauge fills in 800 ms. */
export const holdGauge = { fill: colors.accent, track: colors.border, height: 8 } as const;

export const text = {
  body: { fontSize: fontSizes.body, color: colors.ink } satisfies CSSProperties,
  detail: { fontSize: fontSizes.detail, color: colors.inkSecondary } satisfies CSSProperties,
  help: { fontSize: fontSizes.help, color: colors.inkSecondary } satisfies CSSProperties,
  title: { fontSize: fontSizes.title, fontWeight: 600, color: colors.ink } satisfies CSSProperties,
  code: {
    fontSize: fontSizes.code,
    fontWeight: 700,
    letterSpacing: '0.15em',
    fontFamily: 'ui-monospace, "DejaVu Sans Mono", monospace',
    color: colors.ink,
    background: colors.sunken,
    borderRadius: 8,
    padding: '8px 12px',
    textAlign: 'center',
  } satisfies CSSProperties,
} as const;

/** A row of a list: the focused one takes the ring and the background (DESIGN.md list-row). */
export function rowStyle(focused: boolean): CSSProperties {
  return {
    fontSize: fontSizes.body,
    color: colors.ink,
    minHeight: 44,
    padding: '6px 8px',
    borderRadius: 8,
    outline: focused ? `${focusRing.width}px solid ${focusRing.color}` : 'none',
    background: focused ? focusRing.background : 'transparent',
  };
}

/** The QR code of a link (story 5.3): dark on light, about 200 px, read by a phone. */
export const qrStyle = { size: 200, dark: '#000000', light: '#FFFFFF' } as const;

/** The class of the focus ring of @decky/ui Focusables, drawn from the same tokens. */
export const focusClass = 'syncsave-focus';

export const css = `
.${focusClass} { outline: ${focusRing.width}px solid ${focusRing.color}; background: ${focusRing.background}; border-radius: 8px; }
`;
