// Status pill (DESIGN.md status-pill-*): always an icon and a word; only
// "Syncing…" moves, and not when the system asks for reduced motion.
import type { PillIcon, PillTone } from '../model/games';

// Drawings of 9 by 9 pixels, as those of the site: a # is a pixel.
const drawings: Record<PillIcon, readonly string[]> = {
  check: [
    '........#',
    '.......##',
    '......##.',
    '#....##..',
    '##..##...',
    '.####....',
    '..##.....',
    '.........',
    '.........',
  ],
  'arrow-up': [
    '....#....',
    '...###...',
    '..#####..',
    '.#######.',
    '...###...',
    '...###...',
    '...###...',
    '...###...',
    '.........',
  ],
  'arrow-down': [
    '...###...',
    '...###...',
    '...###...',
    '...###...',
    '.#######.',
    '..#####..',
    '...###...',
    '....#....',
    '.........',
  ],
  pages: [
    '..######.',
    '..#....#.',
    '###.##.#.',
    '#.#....#.',
    '#.#.##.#.',
    '#.#....#.',
    '#.######.',
    '#....#...',
    '######...',
  ],
  'cloud-off': [
    '#..###...',
    '.##...#..',
    '.##....#.',
    '#..#....#',
    '#...#...#',
    '#....#..#',
    '.#####.#.',
    '......#..',
    '.......#.',
  ],
  clock: [
    '..#####..',
    '.#.....#.',
    '#...#...#',
    '#...#...#',
    '#...###.#',
    '#.......#',
    '#.......#',
    '.#.....#.',
    '..#####..',
  ],
  triangle: [
    '....#....',
    '...###...',
    '...#.#...',
    '..##.##..',
    '..##.##..',
    '.###.###.',
    '.#######.',
    '####.####',
    '#########',
  ],
  spinner: [
    '..####...',
    '.#....#..',
    '#......#.',
    '#.....###',
    '#......#.',
    '#........',
    '.#....#..',
    '..####...',
    '.........',
  ],
  chevron: [
    '..##.....',
    '...##....',
    '....##...',
    '.....##..',
    '....##...',
    '...##....',
    '..##.....',
    '.........',
    '.........',
  ],
  plus: [
    '...###...',
    '...###...',
    '...###...',
    '#########',
    '#########',
    '#########',
    '...###...',
    '...###...',
    '...###...',
  ],
  minus: [
    '.........',
    '.........',
    '.........',
    '.#######.',
    '.#######.',
    '.........',
    '.........',
    '.........',
    '.........',
  ],
};

/** The squares of a drawing, as one path. */
function squares(rows: readonly string[]): string {
  return rows.flatMap((row, y) => [...row].map((c, x) => (c === '#' ? `M${x} ${y}h1v1h-1z` : ''))).join('');
}

const paths = Object.fromEntries(Object.entries(drawings).map(([icon, rows]) => [icon, squares(rows)])) as Record<PillIcon, string>;

export function PillGlyph({ icon, animated = false }: { icon: PillIcon; animated?: boolean }) {
  return (
    <svg
      className={animated ? 'glyph glyph--spin' : 'glyph'}
      viewBox="0 0 9 9"
      width="18"
      height="18"
      shapeRendering="crispEdges"
      aria-hidden="true"
      focusable="false"
    >
      <path d={paths[icon]} fill="currentColor" />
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
