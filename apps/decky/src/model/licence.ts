// The licence screen of the panel (ECR-27, story 5.3): the text of the cause
// that suspends the upload, or of the end of the hosted option, and the days
// of trial left of "Device and account". Every number of days and every date
// comes from the Daemon, which counts them on the latest time of the Service
// seen (INV-16): nothing here reads the clock of the Deck.
import type { LicenceStatus, SyncItem } from '../backend';
import { unreachable } from '../backend';
import type { Translate } from '../i18n';
import { errorKey } from './errors';

/** The text of each licence code that suspends the upload (localapi-v1.yaml LicenceStatus.cause). */
export const licenceCauseKeys: Readonly<Record<string, string>> = {
  licence_trial_ended: 'licence.paused',
  licence_refunded: 'account.licence_refunded',
  licence_expired: 'decky.licence.unverifiable',
  licence_invalid: 'decky.licence.unverifiable',
  licence_device_limit: 'decky.licence.device_limit',
  licence_no_upload: 'decky.licence.no_upload',
};

/** A cause unknown to this version of the plugin. */
export const otherCauseKey = 'decky.licence.paused_other';

/**
 * Causes a purchase cannot lift: the token held could not be checked (no
 * Service seen for 30 days, or an altered token). Reconnecting is the way,
 * so "Buy the licence" is not offered.
 */
const unverifiable = new Set(['licence_expired', 'licence_invalid']);

export function isLicenceCause(cause: unknown): boolean {
  return typeof cause === 'string' && cause.startsWith('licence_');
}

/** True when an item of a synchronisation waits for the licence (local_changes with a licence cause). */
export function hasLicenceCause(items: readonly SyncItem[]): boolean {
  return items.some((item) => isLicenceCause(item?.cause));
}

export type LicenceVariant = 'paused' | 'hosting';

export interface LicenceNotice {
  variant: LicenceVariant;
  key: string;
  text: string;
  /** "Buy the licence" (or "Renew the hosted option") is offered. */
  buy: boolean;
  /** The label of the purchase row. */
  buyKey: string;
}

/** A date of the Service, in UTC, as a day in lang (Intl); null when it does not read. */
export function formatServiceDay(iso: string | null | undefined, lang: string): string | null {
  if (typeof iso !== 'string' || iso === '') return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return new Intl.DateTimeFormat(lang, { dateStyle: 'long', timeZone: 'UTC' }).format(d);
}

/**
 * The licence screen of the panel, or undefined when nothing is to be said:
 * a token valid offline says nothing (E05-REQ-63). A suspended upload comes
 * first (E05-REQ-62); then the end of the hosted option, whose date is never
 * made up when the Daemon gives none.
 */
export function licenceNotice(licence: LicenceStatus | null | undefined, t: Translate, lang: string): LicenceNotice | undefined {
  if (!licence || typeof licence !== 'object') return undefined;
  const cause = typeof licence.cause === 'string' ? licence.cause : '';
  if (licence.upload_suspended === true || cause !== '') {
    const key = licenceCauseKeys[cause] ?? otherCauseKey;
    // [HYPOTHÈSE : « Acheter la licence » reste proposé pour licence_device_limit et licence_no_upload ; à confirmer par l'utilisateur]
    return { variant: 'paused', key, text: t(key), buy: !unverifiable.has(cause), buyKey: 'decky.licence.buy' };
  }
  if (licence.hosting_ended === true) {
    const date = formatServiceDay(licence.hosting_kept_until, lang);
    const key = date === null ? 'decky.licence.hosting_ended_nodate' : 'hosting.ended';
    return { variant: 'hosting', key, text: date === null ? t(key) : t(key, { date }), buy: true, buyKey: 'decky.licence.renew' };
  }
  return undefined;
}

/** "4 days of trial left" in "Device and account" (E05-REQ-68); undefined without a count from the Daemon. */
export function trialLine(licence: LicenceStatus | null | undefined, t: Translate): string | undefined {
  const days = licence?.trial_days_left;
  if (typeof days !== 'number' || !Number.isInteger(days) || days < 0) return undefined;
  if (licence?.licence_state !== undefined && licence.licence_state !== 'trial') return undefined;
  return days === 1 ? t('account.trial_day_left') : t('account.trial_days_left', { days });
}

/** The message of a link that could not be had; never the link itself. */
export function linkErrorKey(code: string): string {
  if (code === 'purchase_unavailable') return 'decky.licence.purchase_unavailable';
  if (code === 'invalid_device_token') return 'decky.cause.invalid_device_token';
  if (code === unreachable) return 'decky.toast.daemon_unreachable';
  return errorKey(code, 'decky.licence.link_failed');
}
