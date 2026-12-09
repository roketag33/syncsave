// The restoration dialog (ECR-20): the date the Service received the
// Version, its card, "Continue with this version" and "Cancel", no button
// focused (E04-REQ-44). The Daemon restores the Version (INV-7); Escape and
// Cancel call nothing.
import { useId, useMemo, useState } from 'react';
import type { HistoryEntry } from '../api/client';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { buildCards, conflictRows, formatDate, restoreErrorKey } from '../model/conflicts';
import { Modal } from './Modal';
import { VersionCard } from './VersionCard';

export function RestoreDialog({
  entry,
  t,
  lang,
  names,
  waiting = false,
  live,
  onCancel,
  onConfirm,
}: {
  entry: HistoryEntry;
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
  /** A Version of this Device waits to be sent: the restoration may end in a Conflict (INV-3). */
  waiting?: boolean;
  /** The toasts announced while the dialog is open. */
  live?: string;
  onCancel: () => void;
  onConfirm: () => Promise<Outcome<unknown>>;
}) {
  const titleId = useId();
  const noteId = useId();
  const card = useMemo(() => buildCards([entry], { t, lang, names }, conflictRows, false)[0], [entry, t, lang, names]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const date = formatDate(entry.received_at, lang) ?? t('desktop.card.date_unknown');

  const confirm = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    const outcome = await onConfirm();
    // On success the dialog closes.
    if (!outcome.ok) {
      setError(outcome.code);
      setBusy(false);
    }
  };

  // While the restoration runs, Cancel and Escape cannot pretend to stop it.
  const cancel = () => {
    if (!busy) onCancel();
  };

  return (
    <Modal
      labelledBy={titleId}
      describedBy={waiting ? noteId : undefined}
      onEscape={cancel}
      testId="restore-dialog"
      live={live}
    >
      <h2 id={titleId} className="modal__title">
        {t('restore.confirm', { date })}
      </h2>
      {waiting ? (
        <p id={noteId} className="modal__note" data-testid="restore-waiting">
          {t('desktop.restore.waiting_upload')}
        </p>
      ) : null}
      {card ? <VersionCard card={card} t={t} /> : null}
      {error ? (
        <p className="modal__error" role="alert">
          {t(restoreErrorKey(error))}
        </p>
      ) : null}
      <div className="modal__actions">
        <button type="button" className="button button--secondary" onClick={cancel} disabled={busy}>
          {t('desktop.action.cancel')}
        </button>
        <button type="button" className="button button--primary" disabled={busy} onClick={() => void confirm()}>
          {t('conflict.continue')}
        </button>
      </div>
    </Modal>
  );
}
