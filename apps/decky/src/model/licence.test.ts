import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

import type { LicenceStatus } from '../backend';
import { createTranslator, languages } from '../i18n';
import { formatServiceDay, hasLicenceCause, licenceCauseKeys, licenceNotice, linkErrorKey, otherCauseKey, trialLine } from './licence';

const en = createTranslator('en');
const fr = createTranslator('fr');
const here = fileURLToPath(new URL('.', import.meta.url));

const suspended = (cause: string): LicenceStatus => ({
  checked: true,
  upload_suspended: true,
  cause,
  expires_at: null,
  upload_until: null,
  hosting_until: null,
});

describe('licence', () => {
  it('E05-REQ-62: each cause of a suspended upload has its text; an unknown one the generic text', () => {
    expect(licenceNotice(suspended('licence_trial_ended'), en, 'en')).toMatchObject({ key: 'licence.paused', variant: 'paused', buy: true });
    expect(licenceNotice(suspended('licence_trial_ended'), fr, 'fr')?.text).toBe(fr('licence.paused'));
    expect(licenceNotice(suspended('licence_refunded'), en, 'en')?.key).toBe('account.licence_refunded');
    expect(licenceNotice(suspended('licence_expired'), en, 'en')).toMatchObject({ key: 'decky.licence.unverifiable', buy: false });
    expect(licenceNotice(suspended('licence_invalid'), en, 'en')).toMatchObject({ key: 'decky.licence.unverifiable', buy: false });
    expect(licenceNotice(suspended('licence_device_limit'), en, 'en')?.key).toBe('decky.licence.device_limit');
    expect(licenceNotice(suspended('licence_no_upload'), en, 'en')?.key).toBe('decky.licence.no_upload');
    expect(licenceNotice(suspended('licence_of_tomorrow'), en, 'en')?.key).toBe(otherCauseKey);
    expect(en('decky.licence.unverifiable')).toContain('Reconnect this device to the Internet');
    for (const lang of languages) {
      const t = createTranslator(lang);
      for (const key of [...Object.values(licenceCauseKeys), otherCauseKey]) expect(t(key), `${lang} ${key}`).not.toBe(key);
    }
  });

  it('E05-REQ-62: the hosted option ended, with the date of the Daemon in UTC, never a date made up', () => {
    const ended: LicenceStatus = { checked: true, upload_suspended: false, hosting_ended: true, hosting_kept_until: '2027-03-01T00:00:00Z' };
    const notice = licenceNotice(ended, en, 'en');
    expect(notice).toMatchObject({ variant: 'hosting', key: 'hosting.ended', buy: true, buyKey: 'decky.licence.renew' });
    expect(notice?.text).toBe(en('hosting.ended', { date: 'March 1, 2027' }));
    expect(licenceNotice(ended, fr, 'fr')?.text).toContain('1 mars 2027');
    // Midnight UTC stays the same day whatever the time zone of the Deck.
    expect(formatServiceDay('2027-03-01T00:00:00Z', 'en')).toBe('March 1, 2027');
    const noDate = licenceNotice({ ...ended, hosting_kept_until: null }, en, 'en');
    expect(noDate?.key).toBe('decky.licence.hosting_ended_nodate');
    expect(licenceNotice({ ...ended, hosting_kept_until: 'soon' }, en, 'en')?.key).toBe('decky.licence.hosting_ended_nodate');
    // A suspended upload comes first.
    expect(licenceNotice({ ...ended, upload_suspended: true, cause: 'licence_trial_ended' }, en, 'en')?.key).toBe('licence.paused');
  });

  it('E05-REQ-63: a token valid offline, or no licence in the status, says nothing', () => {
    const valid: LicenceStatus = {
      checked: true,
      upload_suspended: false,
      licence_state: 'active',
      expires_at: '2026-12-21T12:00:00Z',
      upload_until: '2026-12-21T12:00:00Z',
      hosting_until: null,
      hosting_ended: false,
    };
    expect(licenceNotice(valid, en, 'en')).toBeUndefined();
    expect(licenceNotice(undefined, en, 'en')).toBeUndefined();
    expect(licenceNotice(null, en, 'en')).toBeUndefined();
  });

  it('E05-REQ-68: the days of trial left are those of the Daemon', () => {
    expect(trialLine({ licence_state: 'trial', trial_days_left: 4 }, en)).toBe('4 trial days left');
    expect(trialLine({ licence_state: 'trial', trial_days_left: 4 }, fr)).toBe("4 jours d'essai restants");
    expect(trialLine({ licence_state: 'trial', trial_days_left: 1 }, en)).toBe(en('account.trial_day_left'));
    expect(trialLine({ licence_state: 'trial', trial_days_left: null }, en)).toBeUndefined();
    expect(trialLine({ licence_state: 'trial' }, en)).toBeUndefined();
    expect(trialLine({ licence_state: 'active', trial_days_left: 4 }, en)).toBeUndefined();
    expect(trialLine(undefined, en)).toBeUndefined();
  });

  it('the exit knows an item that waits for the licence', () => {
    expect(hasLicenceCause([{ adapter: 'dolphin', state: 'local_changes', cause: 'licence_trial_ended' }])).toBe(true);
    expect(hasLicenceCause([{ adapter: 'dolphin', state: 'up_to_date' }])).toBe(false);
  });

  it('a link that could not be had has a message of its own', () => {
    expect(linkErrorKey('purchase_unavailable')).toBe('decky.licence.purchase_unavailable');
    expect(linkErrorKey('invalid_device_token')).toBe('decky.cause.invalid_device_token');
    expect(linkErrorKey('service_unreachable')).toBe('decky.error.service_unreachable');
    expect(linkErrorKey('not_enrolled')).toBe('decky.error.not_enrolled');
    expect(linkErrorKey('unreachable')).toBe('decky.toast.daemon_unreachable');
    expect(linkErrorKey('service_error')).toBe('decky.licence.link_failed');
  });

  it('INV-16: no clock of the Deck in the licence screen, the QR code or the panel', () => {
    for (const file of ['licence.ts', 'qr.ts', 'panelstate.ts']) {
      const src = readFileSync(join(here, file), 'utf-8');
      expect(src, file).not.toMatch(/Date\.now\s*\(/);
      expect(src, file).not.toMatch(/new\s+Date\s*\(\s*\)/);
      expect(src, file).not.toMatch(/performance\.now|getTimezoneOffset/);
    }
  });
});
