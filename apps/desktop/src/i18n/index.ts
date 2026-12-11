// Messages of the interface, read from the shared catalogue i18n/ (AD-22,
// INV-13): common.json (product.name), desktop.json, and the conflict.*
// messages that landing.json already defines for the page (a key is defined
// in one file only); for the setup of story 4.5, account.start and
// account.join of console.json, account.no_password of account.json and the
// catalog.* messages of catalog.json; for story 4.6, the licence key and
// licence messages of account.json. {name} arguments are replaced; {product} is always
// product.name; a key with _one/_other forms is chosen by Intl.PluralRules
// on the argument n.
import enAccount from '../../../../i18n/en/account.json';
import enCatalog from '../../../../i18n/en/catalog.json';
import enCommon from '../../../../i18n/en/common.json';
import enConsole from '../../../../i18n/en/console.json';
import enDesktop from '../../../../i18n/en/desktop.json';
import enLanding from '../../../../i18n/en/landing.json';
import esAccount from '../../../../i18n/es/account.json';
import esCatalog from '../../../../i18n/es/catalog.json';
import esCommon from '../../../../i18n/es/common.json';
import esConsole from '../../../../i18n/es/console.json';
import esDesktop from '../../../../i18n/es/desktop.json';
import esLanding from '../../../../i18n/es/landing.json';
import frAccount from '../../../../i18n/fr/account.json';
import frCatalog from '../../../../i18n/fr/catalog.json';
import frCommon from '../../../../i18n/fr/common.json';
import frConsole from '../../../../i18n/fr/console.json';
import frDesktop from '../../../../i18n/fr/desktop.json';
import frLanding from '../../../../i18n/fr/landing.json';

export const languages = ['en', 'fr', 'es'] as const;
export type Lang = (typeof languages)[number];
export const defaultLanguage: Lang = 'en';
export const storageKey = 'syncsave.lang';
const productKey = 'product.name';

type Messages = Readonly<Record<string, string>>;

/** The prefix of the page messages the interface shares (conflict cards). */
export const sharedPagePrefix = 'conflict.';

function shared(page: Messages): Messages {
  return Object.fromEntries(Object.entries(page).filter(([key]) => key.startsWith(sharedPagePrefix)));
}

/** The conflict.* messages of landing.json, as the interface uses them. */
export const pageConflictMessages: Readonly<Record<Lang, Messages>> = {
  en: shared(enLanding),
  fr: shared(frLanding),
  es: shared(esLanding),
};

/** The keys of other files the setup shows (story 4.5): defined there, shared as they are. */
export const sharedSetupKeys: readonly string[] = [
  'account.start',
  'account.join',
  'account.no_password',
  // Story 4.6: the licence key and the licence of account.json (ECR-10, ECR-26, ECR-27).
  'licence.key_invalid',
  'account.key_title',
  'account.key_label',
  'account.key_action',
  'account.key_limit',
  'account.key_other_account',
  'account.done_key_attached',
  'account.done_key_already',
  'account.licence_title',
  'account.licence_trial',
  'account.licence_trial_ended',
  'account.licence_preordered',
  'account.licence_active',
  'account.licence_refunded',
  'account.trial_days_left',
  'account.trial_day_left',
  'licence.paused',
];
/** The prefix of the catalogue messages the setup shares (a game to confirm). */
export const sharedCatalogPrefix = 'catalog.';

function setupShared(...files: Messages[]): Messages {
  const out: Record<string, string> = {};
  for (const file of files) {
    for (const [key, msg] of Object.entries(file)) {
      if (sharedSetupKeys.includes(key) || key.startsWith(sharedCatalogPrefix)) out[key] = msg;
    }
  }
  return out;
}

/** The messages of console.json, account.json and catalog.json the setup shares. */
export const setupSharedMessages: Readonly<Record<Lang, Messages>> = {
  en: setupShared(enConsole, enAccount, enCatalog),
  fr: setupShared(frConsole, frAccount, frCatalog),
  es: setupShared(esConsole, esAccount, esCatalog),
};

export const catalog: Readonly<Record<Lang, Messages>> = {
  en: { ...enCommon, ...pageConflictMessages.en, ...setupSharedMessages.en, ...enDesktop },
  fr: { ...frCommon, ...pageConflictMessages.fr, ...setupSharedMessages.fr, ...frDesktop },
  es: { ...esCommon, ...pageConflictMessages.es, ...setupSharedMessages.es, ...esDesktop },
};

/** The desktop messages of each language, as in desktop.json. */
export const desktopMessages: Readonly<Record<Lang, Messages>> = { en: enDesktop, fr: frDesktop, es: esDesktop };

export type Args = Readonly<Record<string, string | number>>;
export type Translate = (key: string, args?: Args) => string;

export function isLang(value: unknown): value is Lang {
  return typeof value === 'string' && (languages as readonly string[]).includes(value);
}

/** Returns the translator of lang. An unknown key returns the key itself. */
export function createTranslator(lang: Lang, messages: Readonly<Record<Lang, Messages>> = catalog): Translate {
  const own = messages[lang];
  const fallback = messages[defaultLanguage];
  const plural = new Intl.PluralRules(lang);
  const lookup = (key: string): string | undefined => own[key] ?? fallback[key];
  return (key, args = {}) => {
    let msg: string | undefined;
    const n = args.n;
    if (typeof n === 'number') {
      msg = lookup(`${key}_${plural.select(n)}`) ?? lookup(`${key}_other`);
    }
    msg ??= lookup(key);
    if (msg === undefined) return key;
    const values: Record<string, string> = { product: own[productKey] ?? fallback[productKey] ?? '' };
    for (const [k, v] of Object.entries(args)) {
      values[k] = typeof v === 'number' ? new Intl.NumberFormat(lang).format(v) : v;
    }
    return msg.replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (whole, name: string) => values[name] ?? whole);
  };
}

/**
 * Picks the language (E04-REQ-19): the stored choice; else the first
 * language of the system when its base language is supported, which is then
 * stored; else English. Only the first system language counts: a Japanese
 * system that also lists French gets English.
 */
export function chooseLanguage(stored: string | null, systemLanguages: readonly string[]): { lang: Lang; store: boolean } {
  if (isLang(stored)) return { lang: stored, store: false };
  const base = systemLanguages[0]?.split('-')[0]?.toLowerCase();
  if (isLang(base)) return { lang: base, store: true };
  return { lang: defaultLanguage, store: false };
}

/** Reads, and on first start records, the language of this window. */
export function initialLanguage(): Lang {
  let stored: string | null = null;
  try {
    stored = localStorage.getItem(storageKey);
  } catch {
    // Storage unavailable: use the system language for this session.
  }
  const nav = typeof navigator === 'undefined' ? [] : navigator.languages?.length ? navigator.languages : [navigator.language];
  const { lang, store } = chooseLanguage(stored, nav);
  if (store) {
    try {
      localStorage.setItem(storageKey, lang);
    } catch {
      // Not recorded: chosen again at the next start.
    }
  }
  return lang;
}
