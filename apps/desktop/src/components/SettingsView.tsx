// The Settings tab (story 4.6, ECR-26, E04-REQ-86 to E04-REQ-90,
// E04-REQ-93): language, start with the session, anonymous reports,
// account, licence, storage and about. Every state comes from the Daemon
// through the local API (the licence and its days left counted by the
// Service, INV-16); links open in the browser of the system through the
// shell; nothing is bought here (OQ-3). Not here: connecting the player's
// own storage (E08), linking this Device to another account.
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import type { LocalApi } from '../api/client';
import type { components } from '../api/generated/schema';
import { DaemonUnreachableError, type AutostartState, type Transport } from '../api/transport';
import { errorCode } from '../hooks/useDaemon';
import { googleDrive, googleOffered, useGoogleDrive, type StorageStatus } from '../hooks/useGoogleDrive';
import { languages, type Lang, type Translate } from '../i18n';
import { updateCauseKey } from '../model/problems';
import { InGameSettings } from './InGameSettings';
import { LicenceKeyForm } from './LicenceKeyForm';
import { languageNames, type SetupState } from './Onboarding';

type LicenceStatus = components['schemas']['LicenceStatus'];
type UpdateResult = components['schemas']['UpdateResult'];

/** Licence states with a text of account.json. */
export const licenceStates = ['trial', 'trial_ended', 'preordered', 'active', 'refunded'] as const;

export function licenceStateKey(state: string | undefined): string | null {
  return state !== undefined && (licenceStates as readonly string[]).includes(state) ? `account.licence_${state}` : null;
}

/** The line of the days of trial left, from the count of the Daemon (Service clock); null without one. */
export function trialDaysLine(t: Translate, licence: LicenceStatus | undefined): string | null {
  const days = licence?.trial_days_left;
  if (licence?.licence_state !== 'trial' || typeof days !== 'number') return null;
  return days === 1 ? t('account.trial_day_left') : t('account.trial_days_left', { days });
}

/** States of the storage with a text of their own. */
export const storageStates = ['connected', 'not_connected', 'waiting_login', 'error'] as const;

export function storageStateKey(state: string | null, code?: string): string {
  // No reconnection helps there: only an update of the application (E08-REQ-61).
  if (state === 'error' && code === 'storage_kind_unsupported') return 'desktop.cause.storage_kind_unsupported';
  return state !== null && (storageStates as readonly string[]).includes(state)
    ? `desktop.settings.storage_${state}`
    : 'desktop.settings.storage_unknown';
}

/** Refusals of the links (account space, purchase) with a message of their own. */
export const linkErrorCodes = ['purchase_unavailable', 'service_unreachable', 'not_enrolled'] as const;

export function linkErrorKey(code: string): string {
  if (code === 'purchase_unavailable') return 'desktop.licence.purchase_unavailable';
  if (code === 'service_unreachable') return 'desktop.setup.error.service_unreachable';
  if (code === 'not_enrolled') return 'desktop.devices.error.not_enrolled';
  return 'desktop.settings.link_error';
}

/** The message of an answer of the update check or apply. */
export function updateMessage(t: Translate, result: UpdateResult): string {
  switch (result.state) {
    case 'up_to_date':
      return t('desktop.settings.update_up_to_date');
    case 'available':
      return t('desktop.settings.update_available', { version: result.available_version ?? '' });
    case 'installed':
      return t('desktop.settings.update_installed');
    case 'disabled':
      return t('desktop.settings.update_disabled');
    case 'postponed':
      return t('desktop.update.waiting');
    default:
      return t(updateCauseKey(result.code ?? ''));
  }
}

export function SettingsView({
  api,
  transport,
  t,
  lang,
  onLang,
  setup,
  onSetup,
  licence,
  automaticUpdates,
  focusLicence = false,
  onShowLicence,
  onUnreachable,
  onRefresh,
  profiles = null,
}: {
  api: LocalApi;
  transport: Transport;
  t: Translate;
  lang: Lang;
  onLang: (lang: Lang) => void;
  /** The setup the Daemon keeps (the agreement to the reports); null when it could not be read. */
  setup: SetupState | null;
  onSetup: (setup: SetupState) => void;
  licence: LicenceStatus | undefined;
  /** Whether new versions install by themselves; undefined where the Daemon cannot say. */
  automaticUpdates?: boolean;
  /** Opened from ECR-27 "Enter a licence key": the key field takes the focus. */
  focusLicence?: boolean;
  /** Opens ECR-27 again while the licence suspends the upload. */
  onShowLicence: () => void;
  onUnreachable: () => void;
  /** Asks a new status (after a key or an update). */
  onRefresh: () => void;
  /** The profiles of the account (AD-25). */
  profiles?: ReactNode;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (!focusLicence) title.current?.focus();
  }, [focusLicence]);

  const fail = useCallback(
    (err: unknown, set: (code: string) => void) => {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) set(errorCode(err));
    },
    [onUnreachable],
  );

  // Start with the session: hidden where the shell cannot set it.
  const [autostart, setAutostartState] = useState<AutostartState | null>(null);
  const [autostartError, setAutostartError] = useState(false);
  useEffect(() => {
    let live = true;
    void transport.autostart().then((state) => {
      if (live) setAutostartState(state);
    });
    return () => {
      live = false;
    };
  }, [transport]);
  const changeAutostart = async (enabled: boolean) => {
    setAutostartError(false);
    try {
      const state = await transport.setAutostart(enabled);
      if (mounted.current) setAutostartState(state);
    } catch {
      if (mounted.current) setAutostartError(true);
    }
  };

  // Anonymous reports (INV-19): the agreement lives in the Daemon; a failed
  // call leaves the box as the Daemon keeps it.
  const [consentBusy, setConsentBusy] = useState(false);
  const [consentError, setConsentError] = useState(false);
  const changeConsent = async (consent: boolean) => {
    setConsentBusy(true);
    setConsentError(false);
    try {
      const next = await api.setReportsConsent({ consent });
      if (mounted.current) onSetup(next);
    } catch (err) {
      fail(err, () => setConsentError(true));
    } finally {
      if (mounted.current) setConsentBusy(false);
    }
  };

  // The links of the Service, opened in the browser of the system.
  const [linkBusy, setLinkBusy] = useState(false);
  const [linkError, setLinkError] = useState<string | null>(null);
  const openLink = async (get: () => Promise<{ url: string }>) => {
    if (linkBusy) return;
    setLinkBusy(true);
    setLinkError(null);
    try {
      const { url } = await get();
      await transport.openUrl(url);
    } catch (err) {
      fail(err, setLinkError);
    } finally {
      if (mounted.current) setLinkBusy(false);
    }
  };

  // The storage: its state, and Google Drive connected in the browser when
  // the Service offers it (story 8.2).
  const [storage, setStorage] = useState<StorageStatus | null>(null);
  const [storageRead, setStorageRead] = useState(false);
  useEffect(() => {
    let live = true;
    api.storageStatus().then(
      (next) => {
        if (!live) return;
        setStorage(next);
        setStorageRead(true);
      },
      (err: unknown) => {
        if (!live) return;
        if (err instanceof DaemonUnreachableError) onUnreachable();
        setStorageRead(true);
      },
    );
    return () => {
      live = false;
    };
  }, [api, onUnreachable]);
  const drive = useGoogleDrive({ api, transport, onConnected: setStorage, onUnreachable });
  // Offered to connect a first storage, or to reconnect a Google Drive whose
  // access was withdrawn.
  const driveAction =
    googleOffered(storage) &&
    (storage?.state === 'not_connected' || (storage?.state === 'error' && storage.code === 'storage_auth_failed' && storage.kind !== 'webdav'));

  // About: the version of the application and its updates (story 4.1).
  const [version, setVersion] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    void transport.appInfo().then((info) => {
      if (live && info) setVersion(info.version);
    });
    return () => {
      live = false;
    };
  }, [transport]);
  const [update, setUpdate] = useState<UpdateResult | null>(null);
  const [updateBusy, setUpdateBusy] = useState(false);
  const [updateError, setUpdateError] = useState(false);
  // The last choice made here, until the status says it too.
  const [autoUpdate, setAutoUpdate] = useState<boolean | null>(null);
  const [autoUpdateError, setAutoUpdateError] = useState(false);
  const changeAutoUpdate = async (automatic: boolean) => {
    setAutoUpdateError(false);
    try {
      const result = await api.updateSettings({ automatic });
      if (mounted.current) setAutoUpdate(result.automatic);
    } catch (err) {
      fail(err, () => setAutoUpdateError(true));
    }
    onRefresh();
  };
  const runUpdate = async (call: () => Promise<UpdateResult>) => {
    if (updateBusy) return;
    setUpdateBusy(true);
    setUpdateError(false);
    try {
      const result = await call();
      if (mounted.current) setUpdate(result);
    } catch (err) {
      fail(err, () => setUpdateError(true));
    } finally {
      if (mounted.current) setUpdateBusy(false);
      onRefresh();
    }
  };

  const stateKey = licence?.checked ? licenceStateKey(licence.licence_state) : null;
  const daysLine = licence?.checked ? trialDaysLine(t, licence) : null;
  const suspended = licence?.upload_suspended === true;
  // Buying makes sense for a trial, an ended trial, a refund or an upload
  // suspended; not for a licence paid (active, preordered) nor one this
  // Daemon does not know.
  const buyable = suspended || ['trial', 'trial_ended', 'refunded'].includes(licence?.licence_state ?? '');

  return (
    <section className="settings" aria-labelledby="settings-title" data-testid="settings-view">
      <h2 id="settings-title" tabIndex={-1} ref={title}>
        {t('desktop.settings.title')}
      </h2>

      <section className="settings__section" aria-labelledby="settings-language" data-testid="settings-language">
        <h3 id="settings-language">{t('desktop.setup.language')}</h3>
        <select
          value={lang}
          onChange={(e) => onLang(e.target.value as Lang)}
          aria-labelledby="settings-language"
          data-testid="settings-language-select"
        >
          {languages.map((l) => (
            <option key={l} value={l} lang={l}>
              {languageNames[l]}
            </option>
          ))}
        </select>
      </section>

      {autostart?.supported ? (
        <section className="settings__section" aria-labelledby="settings-startup" data-testid="settings-startup">
          <h3 id="settings-startup">{t('desktop.settings.section_startup')}</h3>
          <label className="setup__consent">
            <input
              type="checkbox"
              checked={autostart.enabled}
              onChange={(e) => void changeAutostart(e.target.checked)}
              data-testid="settings-autostart"
            />
            <span>{t('desktop.settings.autostart')}</span>
          </label>
          {autostartError ? (
            <p className="setup__error" role="alert">
              {t('desktop.settings.autostart_error')}
            </p>
          ) : null}
        </section>
      ) : null}

      <InGameSettings transport={transport} t={t} />

      <section className="settings__section" aria-labelledby="settings-reports" data-testid="settings-reports">
        <h3 id="settings-reports">{t('desktop.settings.section_reports')}</h3>
        <label className="setup__consent">
          <input
            type="checkbox"
            checked={setup?.reports_consent ?? false}
            disabled={consentBusy || setup === null}
            onChange={(e) => void changeConsent(e.target.checked)}
            data-testid="settings-consent"
          />
          <span>{t('desktop.setup.consent')}</span>
        </label>
        {consentError ? (
          <p className="setup__error" role="alert" data-testid="settings-consent-error">
            {t('desktop.settings.reports_error')}
          </p>
        ) : null}
      </section>

      {profiles}

      <section className="settings__section" aria-labelledby="settings-account" data-testid="settings-account">
        <h3 id="settings-account">{t('desktop.settings.section_account')}</h3>
        <p className="setup__secondary">{t('desktop.settings.account_body')}</p>
        <button
          type="button"
          className="button button--secondary"
          aria-disabled={linkBusy || undefined}
          onClick={() => void openLink(() => api.accountLink())}
          data-testid="settings-open-account"
        >
          {t('desktop.settings.open_account')}
        </button>
      </section>

      <section className="settings__section" aria-labelledby="settings-licence" data-testid="settings-licence">
        <h3 id="settings-licence">{t('account.licence_title')}</h3>
        <p data-testid="settings-licence-state">{stateKey ? t(stateKey) : t('desktop.settings.licence_unknown')}</p>
        {daysLine !== null ? <p data-testid="settings-trial-days">{daysLine}</p> : null}
        {suspended ? (
          <>
            {!stateKey ? <p>{t('desktop.settings.licence_suspended')}</p> : null}
            <button type="button" className="button button--ghost" onClick={onShowLicence} data-testid="settings-show-licence">
              {t('desktop.licence.view')}
            </button>
          </>
        ) : null}
        {buyable ? (
          <button
            type="button"
            className="button button--primary"
            aria-disabled={linkBusy || undefined}
            onClick={() => void openLink(() => api.purchaseLink())}
            data-testid="settings-buy"
          >
            {t('desktop.licence.buy')}
          </button>
        ) : null}
        <h4>{t('account.key_title')}</h4>
        <LicenceKeyForm api={api} t={t} focusOnMount={focusLicence} onUnreachable={onUnreachable} onDone={() => onRefresh()} />
      </section>

      {linkError !== null ? (
        <p className="setup__error" role="alert" data-testid="settings-link-error">
          {t(linkErrorKey(linkError))}
        </p>
      ) : null}

      <section className="settings__section" aria-labelledby="settings-storage" data-testid="settings-storage">
        <h3 id="settings-storage">{t('desktop.settings.section_storage')}</h3>
        {storageRead ? (
          <p data-testid="settings-storage-state">
            {storage?.state === 'connected' && storage.kind === googleDrive
              ? t('desktop.settings.storage_gdrive_connected')
              : t(storageStateKey(storage?.state ?? null, storage?.code))}
          </p>
        ) : (
          <p role="status">{t('desktop.games.loading')}</p>
        )}
        {storage?.state === 'connected' && storage.url ? <p className="setup__secondary">{storage.url}</p> : null}
        {storage?.kind === googleDrive && storage.account_label ? <p className="setup__secondary">{storage.account_label}</p> : null}
        {driveAction ? (
          <button
            type="button"
            className="button button--secondary"
            aria-disabled={drive.busy || undefined}
            onClick={() => {
              if (!drive.busy) void drive.start();
            }}
            data-testid="settings-connect-gdrive"
          >
            {drive.waiting
              ? t('desktop.setup.storage_gdrive_again')
              : storage?.state === 'error'
                ? t('desktop.settings.storage_gdrive_reconnect')
                : t('desktop.settings.storage_gdrive_connect')}
          </button>
        ) : null}
        {drive.waiting ? <p role="status">{t('desktop.setup.storage_gdrive_waiting')}</p> : null}
        {drive.error !== null ? (
          <p className="setup__error" role="alert" data-testid="settings-gdrive-error">
            {t('desktop.settings.storage_gdrive_error')}
          </p>
        ) : null}
      </section>

      <section className="settings__section" aria-labelledby="settings-about" data-testid="settings-about">
        <h3 id="settings-about">{t('desktop.settings.section_about')}</h3>
        {version !== null ? <p data-testid="settings-version">{t('desktop.settings.version', { version })}</p> : null}
        <div className="setup__actions">
          <button
            type="button"
            className="button button--secondary"
            aria-disabled={updateBusy || undefined}
            onClick={() => void runUpdate(() => api.updateCheck())}
            data-testid="settings-check-update"
          >
            {t('desktop.settings.check_update')}
          </button>
          {update?.state === 'available' ? (
            <button
              type="button"
              className="button button--primary"
              aria-disabled={updateBusy || undefined}
              onClick={() => void runUpdate(() => api.updateApply())}
              data-testid="settings-apply-update"
            >
              {t('desktop.settings.update_install')}
            </button>
          ) : null}
        </div>
        <p role="status" data-testid="settings-update">
          {updateBusy ? t('desktop.setup.working') : update ? updateMessage(t, update) : ''}
        </p>
        {updateError ? (
          <p className="setup__error" role="alert">
            {t('desktop.settings.update_error')}
          </p>
        ) : null}
        {automaticUpdates !== undefined ? (
          <>
            <label className="setup__consent">
              <input
                type="checkbox"
                checked={autoUpdate ?? automaticUpdates}
                onChange={(e) => void changeAutoUpdate(e.target.checked)}
                aria-describedby="settings-auto-update-when"
                data-testid="settings-auto-update"
              />
              <span>{t('desktop.settings.update_auto')}</span>
            </label>
            <p className="setup__secondary" id="settings-auto-update-when">
              {t('desktop.settings.update_auto_when')}
            </p>
            {autoUpdateError ? (
              <p className="setup__error" role="alert">
                {t('desktop.settings.update_auto_error')}
              </p>
            ) : null}
          </>
        ) : null}
      </section>
    </section>
  );
}
