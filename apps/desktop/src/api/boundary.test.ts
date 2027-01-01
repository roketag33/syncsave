// E04-REQ-01, AD-03: the interface reaches the outside of the web view only
// through src/api/transport.ts, never with a Tauri plugin (fs, http,
// shell...), and never names the product outside the catalogue.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const srcDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const appDir = resolve(srcDir, '..');

/** Source files of the interface, tests and test helpers excluded. */
function sources(dir: string): string[] {
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) {
      if (full === join(srcDir, 'test')) continue;
      out.push(...sources(full));
    } else if (/\.(ts|tsx)$/.test(name) && !/\.test\.(ts|tsx)$/.test(name)) {
      out.push(full);
    }
  }
  return out;
}

/** The code without its comments, so that a comment may name what the code may not use. */
function code(text: string): string {
  return text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:'"`])\/\/.*$/gm, '$1');
}

const files = sources(srcDir).map((file) => ({
  file,
  name: relative(srcDir, file).split(sep).join('/'),
  text: readFileSync(file, 'utf8'),
}));

describe('boundary of the web view', () => {
  it('scans the sources of the interface', () => {
    const names = files.map((f) => f.name);
    expect(names).toContain('api/transport.ts');
    expect(names).toContain('App.tsx');
    expect(names.some((n) => n.startsWith('test/'))).toBe(false);
  });

  it('opens no network channel outside the transport', () => {
    const banned = [/\bfetch\s*\(/, /\bXMLHttpRequest\b/, /\bWebSocket\b/, /\bEventSource\b/, /\bsendBeacon\b/, /\bimportScripts\b/];
    const found: string[] = [];
    for (const f of files) {
      if (f.name === 'api/transport.ts') continue;
      const body = code(f.text);
      for (const re of banned) if (re.test(body)) found.push(`${f.name}: ${re}`);
    }
    expect(found).toEqual([]);
  });

  it('imports the Tauri API only in the transport, and no Tauri plugin', () => {
    const found: string[] = [];
    for (const f of files) {
      const imports = [...code(f.text).matchAll(/(?:from\s+|import\s*\(\s*|import\s+)['"]([^'"]+)['"]/g)].map((m) => m[1] ?? '');
      for (const spec of imports) {
        if (spec.startsWith('@tauri-apps/plugin-')) found.push(`${f.name}: ${spec}`);
        if (spec.startsWith('@tauri-apps/') && f.name !== 'api/transport.ts') found.push(`${f.name}: ${spec}`);
      }
    }
    expect(found).toEqual([]);
  });

  it('depends on no Tauri plugin', () => {
    const pkg = JSON.parse(readFileSync(join(appDir, 'package.json'), 'utf8')) as Record<string, Record<string, string> | undefined>;
    const deps = Object.keys({ ...pkg.dependencies, ...pkg.devDependencies });
    expect(deps.filter((d) => d.startsWith('@tauri-apps/plugin-'))).toEqual([]);
  });

  it('never names the product: the name comes from product.name', () => {
    // The generated files copy the contract, which names the commands; the
    // keys of the local storage are not shown.
    const found = files
      .filter((f) => !f.name.startsWith('api/generated/'))
      .filter((f) => /syncsave/i.test(code(f.text).replace(/['"]syncsave\.(?:lang|not_taken|notified_trial|notified_update|notify_state|licence_seen|ingame|shelf_look|back_to_shelf)['"]/g, '')))
      .map((f) => f.name);
    expect(found).toEqual([]);
  });
});
