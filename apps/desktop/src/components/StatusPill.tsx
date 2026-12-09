// Status pill (DESIGN.md status-pill-*): always an icon and a word; only
// "Syncing…" moves, and not when the system asks for reduced motion.
import type { PillIcon, PillTone } from '../model/games';

const paths: Record<PillIcon, string> = {
  check: 'M3.5 8.5l3 3 6-7',
  'arrow-up': 'M8 13V3M4 7l4-4 4 4',
  'arrow-down': 'M8 3v10M4 9l4 4 4-4',
  pages: 'M5 2.5h6v8H5zM3 5v8.5h6',
  'cloud-off': 'M4.5 12h7a2.5 2.5 0 0 0 .4-5A3.5 3.5 0 0 0 5 6.5 2.75 2.75 0 0 0 4.5 12zM2.5 2.5l11 11',
  clock: 'M8 2.5a5.5 5.5 0 1 1 0 11 5.5 5.5 0 0 1 0-11zM8 5v3.2l2 1.3',
  triangle: 'M8 2.5l6 10.5H2zM8 6.5v3M8 11.2v.3',
  spinner: 'M13.5 8A5.5 5.5 0 1 1 8 2.5',
};

export function PillGlyph({ icon, animated = false }: { icon: PillIcon; animated?: boolean }) {
  return (
    <svg
      className={animated ? 'glyph glyph--spin' : 'glyph'}
      viewBox="0 0 16 16"
      width="14"
      height="14"
      aria-hidden="true"
      focusable="false"
    >
      <path d={paths[icon]} fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

export function StatusPill({
  icon,
  tone,
  label,
  animated = false,
}: {
  icon: PillIcon;
  tone: PillTone;
  label: string;
  animated?: boolean;
}) {
  return (
    <span className={`pill pill--${tone}`} data-icon={icon}>
      <PillGlyph icon={icon} animated={animated} />
      <span className="pill__label">{label}</span>
    </span>
  );
}
