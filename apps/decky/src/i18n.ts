// Messages of the plugin, read from the shared catalogue i18n/ (AD-22,
// INV-13): decky.json, plus the keys it shares with the other surfaces
// (product.name, the gate.* messages of the consoles, the state and conflict
// vocabulary, the two ways without an account). {name} arguments are
// replaced; {product} is always product.name; a key with _one/_other forms
// is chosen by Intl.PluralRules on the argument n. Modelled on apps/desktop.
import enAccount from '../../../i18n/en/account.json';
import enCommon from '../../../i18n/en/common.json';
import enConsole from '../../../i18n/en/console.json';
import enDecky from '../../../i18n/en/decky.json';
import enDesktop from '../../../i18n/en/desktop.json';
import enLanding from '../../../i18n/en/landing.json';
import esAccount from '../../../i18n/es/account.json';
import esCommon from '../../../i18n/es/common.json';
import esConsole from '../../../i18n/es/console.json';
import esDecky from '../../../i18n/es/decky.json';
import esDesktop from '../../../i18n/es/desktop.json';
import esLanding from '../../../i18n/es/landing.json';
import frAccount from '../../../i18n/fr/account.json';
import frCommon from '../../../i18n/fr/common.json';
import frConsole from '../../../i18n/fr/console.json';
import frDecky from '../../../i18n/fr/decky.json';
import frDesktop from '../../../i18n/fr/desktop.json';
import frLanding from '../../../i18n/fr/landing.json';

export const languages = ['en', 'fr', 'es'] as const;
export type Lang = (typeof languages)[number];
export const defaultLanguage: Lang = 'en';
const productKey = 'product.name';

type Messages = Readonly<Record<string, string>>;

/**
 * The messages the plugin reuses from the other files of the catalogue
 * (story 5.2): a key lives in one file per language (i18n.go Check), so it
 * is filtered in here, never copied into decky.json.
 */
const reused = {
  common: [productKey],
  console: ['gate.', 'account.join', 'account.start', 'pairing.show'],
  desktop: [
    'state.',
    'conflict.clock_warning',
    'conflict.continue',
    'conflict.later',
    'conflict.done',
    'restore.confirm',
    // Story 5.4: why an update was refused, in the words of the application.
    'desktop.cause.update_not_authentic',
    'desktop.cause.update_corrupted',
    'desktop.cause.update_downgrade',
    'desktop.cause.update_no_file',
    'desktop.cause.update_unreachable',
    'desktop.cause.update_install_failed',
    'desktop.cause.update_refused',
  ],
  landing: ['conflict.title', 'conflict.body', 'conflict.reassure', 'conflict.this_device', 'conflict.from_device', 'conflict.session'],
  account: [
    'account.no_password',
    // Story 5.3: the licence screen and the days of trial left.
    'account.licence_refunded',
    'account.trial_days_left',
    'account.trial_day_left',
    'licence.paused',
    'hosting.ended',
  ],
} as const;

/** The messages of a file whose key is one of keys, or starts with one ending in a dot. */
function pick(messages: Messages, keys: readonly string[]): Messages {
  return Object.fromEntries(
    Object.entries(messages).filter(([key]) => keys.some((k) => (k.endsWith('.') ? key.startsWith(k) : key === k))),
  );
}

function build(common: Messages, console: Messages, desktop: Messages, landing: Messages, account: Messages, decky: Messages): Messages {
  return {
    ...pick(common, reused.common),
    ...pick(console, reused.console),
    ...pick(desktop, reused.desktop),
    ...pick(landing, reused.landing),
    ...pick(account, reused.account),
    ...decky,
  };
}

export const catalog: Readonly<Record<Lang, Messages>> = {
  en: build(enCommon, enConsole, enDesktop, enLanding, enAccount, enDecky),
  fr: build(frCommon, frConsole, frDesktop, frLanding, frAccount, frDecky),
  es: build(esCommon, esConsole, esDesktop, esLanding, esAccount, esDecky),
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
