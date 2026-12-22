// The single version of every published package (story 4.8, E04-REQ-127):
// the one of apps/desktop/src-tauri/tauri.conf.json, strictly X.Y.Z.
//
//   node packaging/version.mjs            check every other version, print it
//   node packaging/version.mjs --next     print the next patch version (update test)
//   node packaging/version.mjs --test     self-test: each divergence is refused
//
// It fails when another file that ends up in a package, or that a developer
// would edit with it, holds another version (E04-REQ-128). To release a new
// version, change every file listed in `versions` below.
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const source = 'apps/desktop/src-tauri/tauri.conf.json';
const strict = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/;

const json = (pick) => (text) => pick(JSON.parse(text));
// npm writes the version twice in a lock file.
const lock = json((v) => (v.version === v.packages[''].version ? v.version : undefined));
const versions = [
  [source, json((v) => v.version)],
  ['apps/desktop/package.json', json((v) => v.version)],
  ['apps/desktop/package-lock.json', lock],
  ['apps/desktop/src-tauri/Cargo.toml', (t) => /^\[package\][^[]*?^version = "([^"]*)"/m.exec(t)?.[1]],
  // Shown by Decky Loader for the installed plugin.
  ['apps/decky/package.json', json((v) => v.version)],
  ['apps/decky/package-lock.json', lock],
];

/** The version of the repository `root`; throws on any divergence. */
export function readVersion(root) {
  const found = versions.map(([file, read]) => [file, read(readFileSync(path.join(root, file), 'utf8'))]);
  const version = found[0][1];
  if (typeof version !== 'string' || !strict.test(version)) {
    throw new Error(`${source}: version ${JSON.stringify(version)} is not X.Y.Z`);
  }
  const wrong = found.filter(([, v]) => v !== version);
  if (wrong.length > 0) {
    throw new Error(
      `${source} says ${version}, but ${wrong.map(([f, v]) => `${f} says ${v ?? 'nothing'}`).join(', ')}`,
    );
  }
  return version;
}

function next(version) {
  const [major, minor, patch] = version.split('.').map(Number);
  return `${major}.${minor}.${patch + 1}`;
}

function selfTest(root) {
  const version = readVersion(root);
  const work = mkdtempSync(path.join(tmpdir(), 'syncsave-version-'));
  try {
    for (const [changed] of versions) {
      const copy = path.join(work, changed.replaceAll('/', '_'));
      for (const [file] of versions) {
        mkdirSync(path.dirname(path.join(copy, file)), { recursive: true });
        cpSync(path.join(root, file), path.join(copy, file));
      }
      if (readVersion(copy) !== version) throw new Error('the copy does not read as the repository');
      const file = path.join(copy, changed);
      const text = readFileSync(file, 'utf8');
      const at = text.indexOf(`"${version}"`);
      writeFileSync(file, `${text.slice(0, at)}"99.0.1"${text.slice(at + version.length + 2)}`);
      let refused = false;
      try {
        readVersion(copy);
      } catch {
        refused = true;
      }
      if (!refused) throw new Error(`a different version in ${changed} was accepted`);
    }
    for (const bad of ['1.2', 'v1.2.3', '1.2.3-dev', '01.2.3', '1.2.3\n']) {
      if (strict.test(bad)) throw new Error(`${JSON.stringify(bad)} was accepted`);
    }
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
  console.log(`version: ${version} everywhere; each divergence is refused`);
}

const root = fileURLToPath(new URL('..', import.meta.url));
try {
  switch (process.argv[2]) {
    case undefined:
      console.log(readVersion(root));
      break;
    case '--next':
      console.log(next(readVersion(root)));
      break;
    case '--test':
      selfTest(root);
      break;
    default:
      throw new Error('usage: node packaging/version.mjs [--next|--test]');
  }
} catch (err) {
  console.error(`::error::${err.message}`);
  process.exit(1);
}
