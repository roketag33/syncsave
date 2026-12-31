// E04-REQ-18, E04-REQ-19, INV-13: every text of the interface comes from the
// catalogue, in English, French and Spanish; the language is the stored
// choice, else the system language when supported, else English.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, describe, expect, it } from 'vitest';
import { knownCauses, knownUpdateCodes, updateCauseKey } from '../model/problems';
import { pills } from '../model/games';
import { resolveErrorCodes, resolveErrorKey, restoreErrorCodes, restoreErrorKey, rowLabelKeys } from '../model/conflicts';
import { setupErrorCodes, setupErrorKey } from '../components/setupErrors';
import { deviceErrorCodes, deviceErrorKey, deviceTypeKey, deviceTypes } from '../components/DevicesView';
import { licenceKeyErrorCodes, licenceKeyErrorKey } from '../components/LicenceKeyForm';
import { exportErrorCodes, exportErrorKey, licenceBodyKeys } from '../components/LicencePaused';
import { licenceStateKey, licenceStates, linkErrorCodes, linkErrorKey, storageStateKey, storageStates } from '../components/SettingsView';
import {
  catalog,
  chooseLanguage,
  createTranslator,
  desktopMessages,
  initialLanguage,
  languages,
  pageConflictMessages,
  setupSharedMessages,
  sharedPagePrefix,
  sharedSetupKeys,
  storageKey,
} from '.';

const srcDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');

function placeholders(msg: string): string[] {
  return [...new Set([...msg.matchAll(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g)].map((m) => m[1] ?? ''))].sort();
}

function setSystemLanguages(list: string[] | undefined) {
  if (list === undefined) {
    delete (navigator as unknown as Record<string, unknown>).languages;
    return;
  }
  Object.defineProperty(navigator, 'languages', { value: list, configurable: true });
}

describe('chooseLanguage', () => {
  it('keeps the stored language', () => {
    expect(chooseLanguage('fr', ['es-ES', 'en-US'])).toEqual({ lang: 'fr', store: false });
  });

  it('takes the first supported system language and stores it', () => {
    expect(chooseLanguage(null, ['es-ES'])).toEqual({ lang: 'es', store: true });
    expect(chooseLanguage(null, ['fr-CA', 'en-US'])).toEqual({ lang: 'fr', store: true });
    // Only the first system language counts (E04-REQ-19).
    expect(chooseLanguage(null, ['ja-JP', 'fr-CA', 'en-US'])).toEqual({ lang: 'en', store: false });
    expect(chooseLanguage('de', ['EN-gb'])).toEqual({ lang: 'en', store: true });
  });

  it('falls back to English without storing it', () => {
    expect(chooseLanguage(null, ['ja-JP'])).toEqual({ lang: 'en', store: false });
    expect(chooseLanguage(null, [])).toEqual({ lang: 'en', store: false });
  });
});

describe('initialLanguage', () => {
  afterEach(() => {
    setSystemLanguages(undefined);
    localStorage.clear();
  });

  it('uses and records a Spanish system at first start', () => {
    setSystemLanguages(['es-ES']);
    expect(initialLanguage()).toBe('es');
    expect(localStorage.getItem(storageKey)).toBe('es');
  });

  it('uses English for an unsupported system language, without recording it', () => {
    setSystemLanguages(['ja-JP']);
    expect(initialLanguage()).toBe('en');
    expect(localStorage.getItem(storageKey)).toBeNull();
  });

  it('keeps the recorded language whatever the system says', () => {
    localStorage.setItem(storageKey, 'fr');
    setSystemLanguages(['es-ES']);
    expect(initialLanguage()).toBe('fr');
    expect(localStorage.getItem(storageKey)).toBe('fr');
  });
});

describe('catalogue', () => {
  it('has every desktop key in the three languages, not empty, with the same arguments', () => {
    const keys = new Set(languages.flatMap((l) => Object.keys(desktopMessages[l])));
    expect(keys.size).toBeGreaterThan(0);
    const problems: string[] = [];
    for (const key of keys) {
      const reference = desktopMessages.en[key];
      for (const lang of languages) {
        const msg = desktopMessages[lang][key];
        if (msg === undefined) problems.push(`${lang}: missing ${key}`);
        else if (msg.trim() === '') problems.push(`${lang}: empty ${key}`);
        else if (reference !== undefined && placeholders(msg).join() !== placeholders(reference).join()) {
          problems.push(`${lang}: ${key} arguments ${placeholders(msg)} vs ${placeholders(reference)}`);
        }
      }
    }
    expect(problems).toEqual([]);
  });

  it('takes the conflict messages of the page as they are, in the three languages, with the same arguments', () => {
    const keys = Object.keys(pageConflictMessages.en);
    expect(keys).toEqual(expect.arrayContaining(['conflict.title', 'conflict.reassure', 'conflict.this_device', 'conflict.from_device']));
    for (const lang of languages) {
      expect(Object.keys(pageConflictMessages[lang]).sort()).toEqual([...keys].sort());
      for (const key of keys) {
        expect(key.startsWith(sharedPagePrefix)).toBe(true);
        expect(placeholders(pageConflictMessages[lang][key] ?? '')).toEqual(placeholders(pageConflictMessages.en[key] ?? ''));
        // One file defines a key: desktop.json does not define it again.
        expect(desktopMessages[lang][key]).toBeUndefined();
        expect(catalog[lang][key]).toBe(pageConflictMessages[lang][key]);
      }
    }
  });

  // Story 4.5: the setup shows messages of console.json, account.json and
  // catalog.json as they are; desktop.json does not define them again.
  it('shares the setup messages of the other files, in the three languages, with the same arguments', () => {
    for (const key of sharedSetupKeys) expect(setupSharedMessages.en[key]?.trim()).toBeTruthy();
    expect(setupSharedMessages.en['catalog.unknown_title']).toContain('{titleid}');
    const keys = Object.keys(setupSharedMessages.en).sort();
    for (const lang of languages) {
      expect(Object.keys(setupSharedMessages[lang]).sort()).toEqual(keys);
      for (const key of keys) {
        expect(placeholders(setupSharedMessages[lang][key] ?? '')).toEqual(placeholders(setupSharedMessages.en[key] ?? ''));
        expect(desktopMessages[lang][key]).toBeUndefined();
        expect(catalog[lang][key]).toBe(setupSharedMessages[lang][key]);
      }
    }
  });

  it('has the product name in common.json of each language', () => {
    for (const lang of languages) expect(catalog[lang]['product.name']?.trim()).toBeTruthy();
  });

  it('defines every key the interface uses', () => {
    const files: string[] = [];
    const walk = (dir: string) => {
      for (const name of readdirSync(dir)) {
        const full = join(dir, name);
        if (statSync(full).isDirectory()) walk(full);
        else if (/\.(ts|tsx)$/.test(name) && !/\.test\./.test(name) && !full.includes(join('src', 'test'))) files.push(full);
      }
    };
    walk(srcDir);
    const used = new Set<string>();
    for (const file of files) {
      for (const m of readFileSync(file, 'utf8').matchAll(/['"]((?:desktop|state|product|conflict|restore|account|licence)\.[a-z0-9_.]*[a-z0-9_])['"]/g)) {
        if (m[1]) used.add(m[1]);
      }
    }
    // Keys built at run time.
    for (const cause of knownCauses) used.add(`desktop.cause.${cause}`);
    for (const pill of Object.values(pills)) used.add(pill.labelKey);
    for (const code of [...resolveErrorCodes, 'other']) used.add(resolveErrorKey(code));
    for (const code of [...restoreErrorCodes, 'other']) used.add(restoreErrorKey(code));
    for (const key of Object.values(rowLabelKeys)) used.add(key);
    for (const code of [...setupErrorCodes, 'other']) used.add(setupErrorKey(code));
    for (const code of [...deviceErrorCodes, 'other']) used.add(deviceErrorKey(code));
    for (const type of [...deviceTypes, 'other']) used.add(deviceTypeKey(type));
    // Story 4.6: the licence, the storage, the links, the export and the updates.
    for (const code of [...licenceKeyErrorCodes, 'other']) used.add(licenceKeyErrorKey(code));
    for (const code of [...linkErrorCodes, 'other']) used.add(linkErrorKey(code));
    for (const code of [...exportErrorCodes, 'other']) used.add(exportErrorKey(code));
    for (const code of [...knownUpdateCodes, 'other']) used.add(updateCauseKey(code));
    for (const state of licenceStates) used.add(licenceStateKey(state) ?? '');
    for (const state of [...storageStates, null]) used.add(storageStateKey(state));
    for (const key of Object.values(licenceBodyKeys)) used.add(key);
    for (const kind of ['conflict', 'trial']) used.add(`desktop.notify.${kind}`);
    // The messages of the setup outside the desktop.* prefix.
    for (const key of ['account.trial_hint', 'storage.later', 'detection.never', 'detection.found', 'first_sync.done', ...sharedSetupKeys, 'catalog.unknown_title']) used.add(key);
    expect(used.size).toBeGreaterThan(20);
    const missing: string[] = [];
    for (const key of used) {
      for (const lang of languages) {
        const m = catalog[lang];
        const plural = m[`${key}_one`] !== undefined && m[`${key}_other`] !== undefined;
        if (m[key] === undefined && !plural) missing.push(`${lang}: ${key}`);
      }
    }
    expect(missing).toEqual([]);
  });
});

describe('createTranslator', () => {
  it('replaces the arguments and resolves {product}', () => {
    const t = createTranslator('fr');
    expect(t('desktop.games.unnamed', { title_id: '0100000000010000' })).toBe(
      catalog.fr['desktop.games.unnamed']?.replace('{title_id}', '0100000000010000'),
    );
    const meta = catalog.en['meta.title'] ?? '';
    expect(meta).toContain('{product}');
    expect(createTranslator('en')('meta.title')).toBe(meta.replace('{product}', catalog.en['product.name'] ?? ''));
  });

  it('chooses the plural form by Intl.PluralRules', () => {
    for (const lang of languages) {
      const t = createTranslator(lang);
      const one = catalog[lang]['desktop.problems_count_one'] ?? '';
      const other = catalog[lang]['desktop.problems_count_other'] ?? '';
      expect(t('desktop.problems_count', { n: 1 })).toBe(one.replace('{n}', '1'));
      expect(t('desktop.problems_count', { n: 3 })).toBe(other.replace('{n}', '3'));
    }
  });

  it('falls back to English, then to the key itself', () => {
    const messages = {
      en: { 'product.name': 'Product A', 'desktop.x': 'In English', 'desktop.y_other': '{n} things' },
      fr: { 'product.name': 'Product A' },
      es: { 'product.name': 'Product A' },
    };
    const t = createTranslator('fr', messages);
    expect(t('desktop.x')).toBe('In English');
    expect(t('desktop.y', { n: 1 })).toBe('1 things');
    expect(t('desktop.absent')).toBe('desktop.absent');
  });
});
