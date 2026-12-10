// Messages of the plugin, read from the shared catalogue i18n/ (AD-22,
// INV-13): common.json (product.name), console.json (the gate.* messages
// shared with the consoles) and decky.json. {name} arguments are replaced;
// {product} is always product.name; a key with _one/_other forms is chosen
// by Intl.PluralRules on the argument n. Modelled on apps/desktop.
import enCommon from '../../../i18n/en/common.json';
import enConsole from '../../../i18n/en/console.json';
import enDecky from '../../../i18n/en/decky.json';
import esCommon from '../../../i18n/es/common.json';
import esConsole from '../../../i18n/es/console.json';
import esDecky from '../../../i18n/es/decky.json';
import frCommon from '../../../i18n/fr/common.json';
import frConsole from '../../../i18n/fr/console.json';
import frDecky from '../../../i18n/fr/decky.json';

export const languages = ['en', 'fr', 'es'] as const;
export type Lang = (typeof languages)[number];
export const defaultLanguage: Lang = 'en';
const productKey = 'product.name';

type Messages = Readonly<Record<string, string>>;

/** The messages the plugin uses from console.json. */
const consolePrefix = 'gate.';

function gateOnly(messages: Messages): Messages {
  return Object.fromEntries(Object.entries(messages).filter(([key]) => key.startsWith(consolePrefix)));
}

function productOnly(messages: Messages): Messages {
  const name = messages[productKey];
  return name === undefined ? {} : { [productKey]: name };
}

export const catalog: Readonly<Record<Lang, Messages>> = {
  en: { ...productOnly(enCommon), ...gateOnly(enConsole), ...enDecky },
  fr: { ...productOnly(frCommon), ...gateOnly(frConsole), ...frDecky },
  es: { ...productOnly(esCommon), ...gateOnly(esConsole), ...esDecky },
};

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

/** The product name in lang, for the toast titles. */
export function productName(lang: Lang = defaultLanguage): string {
  return catalog[lang][productKey] ?? catalog[defaultLanguage][productKey] ?? '';
}
