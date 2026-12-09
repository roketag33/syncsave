// Messages of the interface, read from the shared catalogue i18n/ (AD-22,
// INV-13): common.json (product.name), desktop.json, and the conflict.*
// messages that landing.json already defines for the page (a key is defined
// in one file only). {name} arguments are replaced; {product} is always
// product.name; a key with _one/_other forms is chosen by Intl.PluralRules
// on the argument n.
import enCommon from '../../../../i18n/en/common.json';
import enDesktop from '../../../../i18n/en/desktop.json';
import enLanding from '../../../../i18n/en/landing.json';
import esCommon from '../../../../i18n/es/common.json';
import esDesktop from '../../../../i18n/es/desktop.json';
import esLanding from '../../../../i18n/es/landing.json';
import frCommon from '../../../../i18n/fr/common.json';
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

export const catalog: Readonly<Record<Lang, Messages>> = {
  en: { ...enCommon, ...pageConflictMessages.en, ...enDesktop },
  fr: { ...frCommon, ...pageConflictMessages.fr, ...frDesktop },
  es: { ...esCommon, ...pageConflictMessages.es, ...esDesktop },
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
