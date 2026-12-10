// E05-REQ-06: the plugin never touches saves. No source file of the plugin
// may name an emulator or save folder; only the Daemon knows them.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const skippedDirs = new Set(['node_modules', 'dist', 'bin', '__pycache__', 'tests', '.git']);
const markers = ['.var/app', 'Emulation/saves', 'dolphin-emu/'];

function isTest(name: string): boolean {
  return /\.test\.tsx?$/.test(name);
}

function sources(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) {
      if (!skippedDirs.has(name)) out.push(...sources(path));
    } else if (!isTest(name) && name !== 'package-lock.json') {
      out.push(path);
    }
  }
  return out;
}

describe('E05-REQ-06: no save path in the plugin', () => {
  it('names no emulator or save folder in any source file', () => {
    const files = sources(root);
    expect(files.length).toBeGreaterThan(5);
    const found: string[] = [];
    for (const file of files) {
      const text = readFileSync(file, 'utf8').replaceAll('\\', '/');
      for (const marker of markers) {
        if (text.includes(marker)) found.push(`${relative(root, file)}: ${marker}`);
      }
    }
    expect(found).toEqual([]);
  });
});
