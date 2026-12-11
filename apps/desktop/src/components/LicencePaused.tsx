// ECR-27 (story 4.6, E04-REQ-91 to E04-REQ-93, INV-15): the licence
// suspends the upload; the saves stay the player's. "Download my saves" is
// a synchronisation (the Daemon keeps fetching while the upload is
// suspended, never replaces a Version of this Device not sent, and keeps
// both Versions of a Conflict: INV-3, INV-4, INV-5); "Export to a folder"
// writes the latest Version of every Save into an empty folder the player
// picks. "Buy the licence" opens the page of the site in the browser,
// nothing is bought here (OQ-3). The restoration of the history stays open
// in the Games tab: nothing here blocks it.
//
// [HYPOTHÈSE : « Récupérer mes sauvegardes » = synchro (récupération) +
// export en archive, sans nouvelle opération]
// [HYPOTHÈSE : variantes ECR-27 Remboursée et Non vérifiable avec des textes
// provisoires de la 4.6, faute de run ux-epic E07]
import { useEffect, useId, useRef, useState } from 'react';
import type { LocalApi } from '../api/client';
import { DaemonUnreachableError, type Transport } from '../api/transport';
import { errorCode } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { linkErrorKey } from './SettingsView';
import { Modal } from './Modal';

/** Where the last cause shown is kept: ECR-27 shows once for each new cause. */
export const licenceSeenStorageKey = 'syncsave.licence_seen';

export type LicenceVariant = 'trial_ended' | 'refunded' | 'unverifiable' | 'generic';

/** The variant of ECR-27 for a cause of suspension. */
export function licenceVariant(cause: string | undefined): LicenceVariant {
  switch (cause) {
    case 'licence_trial_ended':
      return 'trial_ended';
    case 'licence_refunded':
      return 'refunded';
    case 'licence_expired':
    case 'licence_invalid':
      return 'unverifiable';
    default:
      return 'generic';
  }
}

export const licenceBodyKeys: Readonly<Record<LicenceVariant, string>> = {
  trial_ended: 'licence.paused',
  refunded: 'desktop.licence.refunded',
  unverifiable: 'desktop.licence.unverifiable',
  generic: 'desktop.licence.generic',
};

/** The cause of ECR-27 already shown, if any. */
export function seenLicenceCause(): string | null {
  try {
    return localStorage.getItem(licenceSeenStorageKey);
  } catch {
    return null;
  }
}

export function rememberLicenceCause(cause: string): void {
  try {
    localStorage.setItem(licenceSeenStorageKey, cause);
  } catch {
    // Not kept: the screen may show once more at the next launch.
  }
}

/** Refusals of the export with a message of their own. */
export const exportErrorCodes = ['export_target_not_empty', 'invalid_path', 'service_unreachable'] as const;

export function exportErrorKey(code: string): string {
  if (code === 'export_target_not_empty') return 'desktop.licence.archive_not_empty';
  if (code === 'invalid_path') return 'desktop.setup.error.invalid_path';
  if (code === 'service_unreachable') return 'desktop.setup.error.service_unreachable';
  return 'desktop.licence.error';
}

export function LicencePaused({
  api,
  transport,
  t,
  cause,
  live,
  onClose,
  onEnterKey,
  onUnreachable,
  onSynced,
}: {
  api: LocalApi;
  transport: Transport;
  t: Translate;
  cause: string | undefined;
  live?: string;
  onClose: () => void;
  /** Opens Settings > Licence, where the key field takes the focus. */
  onEnterKey: () => void;
  onUnreachable: () => void;
  /** After a synchronisation or an export: a new status is read. */
  onSynced: () => void;
}) {
  const titleId = useId();
  const bodyId = useId();
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const variant = licenceVariant(cause);

  const run = async (call: () => Promise<string | null>, errorKey: (code: string) => string) => {
    if (busy) return;
    setBusy(true);
    setNotice(null);
    setError(null);
    try {
      const message = await call();
      if (mounted.current) setNotice(message);
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(t(errorKey(errorCode(err))));
    } finally {
      if (mounted.current) setBusy(false);
    }
  };

  const buy = () =>
    run(async () => {
      const { url } = await api.purchaseLink();
      await transport.openUrl(url);
      return null;
    }, linkErrorKey);

  const recover = () =>
    run(async () => {
      await api.sync();
      onSynced();
      return t('desktop.licence.recover_done');
    }, () => 'desktop.licence.error');

  const exportSaves = () =>
    run(async () => {
      const out = await transport.pickFolder();
      if (out === null) return null;
      const result = await api.export({ out });
      onSynced();
      const done = t('desktop.licence.archive_done', { n: result.saves.length });
      return result.missing.length > 0 ? `${done} ${t('desktop.licence.archive_partial', { n: result.missing.length })}` : done;
    }, exportErrorKey);

  const close = () => {
    if (!busy) onClose();
  };

  return (
    <Modal labelledBy={titleId} describedBy={bodyId} onEscape={close} testId="licence-paused" live={live}>
      <h2 id={titleId} className="modal__title">
        {t('desktop.licence.paused_title')}
      </h2>
      <p id={bodyId} data-testid="licence-paused-body" data-variant={variant}>
        {t(licenceBodyKeys[variant])}
      </p>
      <p className="modal__note">{t('desktop.licence.recover_body')}</p>
      <div className="modal__actions">
        <button type="button" className="button button--primary" disabled={busy} onClick={() => void recover()} data-testid="licence-recover">
          {t('desktop.licence.recover')}
        </button>
        <button type="button" className="button button--secondary" disabled={busy} onClick={() => void exportSaves()} data-testid="licence-archive">
          {t('desktop.licence.archive')}
        </button>
      </div>
      <div className="modal__actions">
        {variant !== 'unverifiable' ? (
          <button type="button" className="button button--secondary" disabled={busy} onClick={() => void buy()} data-testid="licence-buy">
            {t('desktop.licence.buy')}
          </button>
        ) : null}
        <button type="button" className="button button--ghost" disabled={busy} onClick={onEnterKey} data-testid="licence-enter-key">
          {t('desktop.licence.enter_key')}
        </button>
        <button type="button" className="button button--ghost" disabled={busy} onClick={close}>
          {t('desktop.action.close')}
        </button>
      </div>
      <p role="status" data-testid="licence-notice">
        {busy ? t('desktop.setup.working') : (notice ?? '')}
      </p>
      {error !== null ? (
        <p className="modal__error" role="alert" data-testid="licence-error">
          {error}
        </p>
      ) : null}
    </Modal>
  );
}
