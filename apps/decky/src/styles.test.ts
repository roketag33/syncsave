// E05-REQ-42: no text under 16 px. The table of the font sizes, and every
// font size written in the sources of the plugin.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

import { focusRing, fontSizes, holdGauge, minFontPx, qrStyle, text } from './styles';

const here = fileURLToPath(new URL('.', import.meta.url));

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return sources(path);
    return /\.(ts|tsx)$/.test(name) && !/\.test\.ts$/.test(name) ? [path] : [];
  });
}

describe('styles', () => {
  it('E05-REQ-42: every font size of the table is 16 px or more, the pairing code 28 px', () => {
    expect(minFontPx).toBe(16);
    for (const [name, size] of Object.entries(fontSizes)) expect(size, name).toBeGreaterThanOrEqual(16);
    for (const [name, style] of Object.entries(text)) expect(style.fontSize, name).toBeGreaterThanOrEqual(16);
    expect(fontSizes.code).toBe(28);
  });

  it('E05-REQ-42: no source declares a font size under 16 px, nor one outside the table', () => {
    const found: string[] = [];
    for (const file of sources(here)) {
      const src = readFileSync(file, 'utf-8');
      for (const m of src.matchAll(/font-?size\s*:\s*['"]?(\d+(?:\.\d+)?)\s*(px|rem|em|pt)?/gi)) {
        const value = Number(m[1]);
        const unit = (m[2] ?? 'px').toLowerCase();
        const px = unit === 'px' ? value : unit === 'pt' ? (value * 4) / 3 : value * 16;
        if (px < 16) found.push(`${file}: ${m[0]}`);
      }
      // A literal size in a component would escape the table.
      if (file.endsWith('.tsx')) {
        for (const m of src.matchAll(/fontSize\s*:\s*(\d+)/g)) found.push(`${file}: ${m[0]}`);
      }
    }
    expect(found).toEqual([]);
  });

  it('story 5.3: the QR code is dark on light, about 200 px', () => {
    expect(qrStyle).toEqual({ size: 200, dark: '#000000', light: '#FFFFFF' });
  });

  it('the focus ring and the gauge follow DESIGN.md', () => {
    expect(focusRing).toEqual({ width: 4, color: '#ECEEF2', background: '#22324F' });
    expect(holdGauge.fill).toBe('#8AB4FF');
    expect(holdGauge.track).toBe('#2C313A');
  });
});
