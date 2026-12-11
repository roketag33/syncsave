// INV-13: the messages of the plugin exist in en, fr and es with the same
// variables; every key the code uses is in the catalogue. Doubles locally the
// Check() of i18n/i18n.go, which runs in the CI.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

import { catalog, languages } from './i18n';
import { errorCodes } from './model/errors';
import { licenceCauseKeys, otherCauseKey } from './model/licence';
import { knownCauses, stateLooks } from './model/states';

const here = fileURLToPath(new URL('.', import.meta.url));
const i18nDir = join(here, '..', '..', '..', 'i18n');

function read(lang: string, file: string): Record<string, string> {
  return JSON.parse(readFileSync(join(i18nDir, lang, file), 'utf-8')) as Record<string, string>;
}

function placeholders(msg: string): string[] {
  return [...new Set([...msg.matchAll(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g)].map((m) => m[1] ?? ''))].sort();
}

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return sources(path);
    return /\.(ts|tsx)$/.test(name) && !/\.test\.ts$/.test(name) && name !== 'testing.ts' ? [path] : [];
  });
}

/** Keys the code names as string literals. */
function keysInCode(): string[] {
  const keys = new Set<string>();
  const pattern = /'((?:decky|state|conflict|restore|account|pairing|gate|product|licence|hosting)\.[a-z_.]+[a-z_])'/g;
  for (const file of sources(here)) {
    for (const m of readFileSync(file, 'utf-8').matchAll(pattern)) keys.add(m[1] ?? '');
  }
  return [...keys];
}

const has = (lang: (typeof languages)[number], key: string) =>
  catalog[lang][key] !== undefined || catalog[lang][`${key}_other`] !== undefined;

describe('i18n', () => {
  it('INV-13: every decky.* key is in en, fr and es with the same variables', () => {
    const files = Object.fromEntries(languages.map((l) => [l, read(l, 'decky.json')]));
    const all = new Set(languages.flatMap((l) => Object.keys(files[l] ?? {})));
    for (const key of all) {
      expect(key.startsWith('decky.'), key).toBe(true);
      const reference = placeholders(files.en?.[key] ?? '');
      for (const lang of languages) {
        const msg = files[lang]?.[key];
        expect(msg, `${lang} ${key}`).toBeDefined();
        expect(msg?.trim(), `${lang} ${key}`).not.toBe('');
        expect(placeholders(msg ?? ''), `${lang} ${key}`).toEqual(reference);
      }
    }
  });

  it('every key the code uses is in the catalogue of each language', () => {
    const keys = [
      ...keysInCode(),
      ...knownCauses.map((c) => `decky.cause.${c}`),
      ...errorCodes.map((c) => `decky.error.${c}`),
      ...Object.values(stateLooks).map((s) => s.labelKey),
    ];
    expect(keys.length).toBeGreaterThan(60);
    for (const lang of languages) {
      for (const key of keys) expect(has(lang, key), `${lang} ${key}`).toBe(true);
    }
  });

  it('story 5.3, INV-13: the licence texts are in en, fr and es with the same variables; the UX texts are reused, not copied', () => {
    const keys = [
      ...Object.values(licenceCauseKeys),
      otherCauseKey,
      'hosting.ended',
      'account.trial_days_left',
      'account.trial_day_left',
      'decky.licence.cause_paused',
    ];
    for (const key of keys) {
      const reference = placeholders(catalog.en[key] ?? '');
      for (const lang of languages) {
        expect(catalog[lang][key], `${lang} ${key}`).toBeDefined();
        expect(placeholders(catalog[lang][key] ?? ''), `${lang} ${key}`).toEqual(reference);
      }
    }
    for (const lang of languages) {
      const account = read(lang, 'account.json');
      expect(placeholders(account['hosting.ended'] ?? ''), lang).toEqual(['date']);
      expect(account['licence.paused'], lang).toBeDefined();
    }
    expect(catalog.fr['licence.paused']).toBe(
      'Votre essai est terminé. La synchro est en pause, mais vos sauvegardes restent à vous : vous pouvez toujours les récupérer.',
    );
  });

  it('the reused keys stay in their own file: decky.json never copies them', () => {
    for (const lang of languages) {
      const decky = read(lang, 'decky.json');
      for (const file of ['common.json', 'console.json', 'desktop.json', 'landing.json', 'account.json']) {
        const other = read(lang, file);
        for (const key of Object.keys(decky)) expect(other[key], `${lang} ${key} in ${file}`).toBeUndefined();
      }
    }
  });

  it('vous in French, tú in Spanish, no forbidden brand word in decky.json', () => {
    const words = (msg: string) => msg.toLowerCase().split(/[^\p{L}\p{N}]+/u);
    for (const msg of Object.values(read('fr', 'decky.json'))) {
      for (const w of words(msg)) expect(['tu', 'toi', 'ton', 'ta', 'tes']).not.toContain(w);
    }
    for (const msg of Object.values(read('es', 'decky.json'))) {
      for (const w of words(msg)) expect(['usted', 'ustedes', 'vosotros', 'vosotras', 'vuestro', 'vuestra']).not.toContain(w);
    }
    const banned = ['nintendo', 'switch', 'gamecube', 'wii', 'game boy', 'gameboy', 'mario', 'zelda', 'pokémon', 'pokemon'];
    for (const lang of languages) {
      for (const msg of Object.values(read(lang, 'decky.json'))) {
        for (const word of banned) expect(msg.toLowerCase()).not.toContain(word);
      }
    }
  });
});
