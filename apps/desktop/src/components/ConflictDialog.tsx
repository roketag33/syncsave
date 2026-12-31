// The Conflict dialog (ECR-18): two cards or more of the same weight, none
// selected (INV-4, INV-5); "Continue with this version" stays inactive
// until the player selects one; "Later" and Escape keep the Conflict open
// (INV-18). The choice goes to the Daemon, which writes the Version (INV-7).
// When the Conflict is not this Device's to postpone (known elsewhere only,
// or already decided elsewhere), the dialog only offers "Close".
import { useId, useMemo, useState, type KeyboardEvent } from 'react';
import type { ConflictEntry } from '../api/client';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { buildCards, isClosedRefusal, resolvable, resolveErrorKey, versionsSignature } from '../model/conflicts';
import { gameLabel, noNames, type GameNames } from '../model/games';
import { Modal } from './Modal';
import { VersionCard } from './VersionCard';

const nextKeys: Readonly<Record<string, number>> = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 };

export function ConflictDialog({
  entry,
  offline,
  t,
  lang,
  names,
  gameNames = noNames,
  live,
  onLater,
  onClose,
  onResolve,
}: {
  /** The Conflict as last read: its cards follow a later read of the list. */
  entry: ConflictEntry;
  offline: boolean;
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
  /** Names of the games the Daemon knows (GET /v1/games). */
  gameNames?: GameNames;
  /** The toasts announced while the dialog is open. */
  live?: string;
  onLater: () => void;
  /** Closes without postponing anything. */
  onClose: () => void;
  /** keepBoth: the version not chosen becomes a playthrough of its own. */
  onResolve: (versionId: string, keepBoth: boolean) => Promise<Outcome<unknown>>;
}) {
  const titleId = useId();
  const bodyId = useId();
  const cards = useMemo(() => buildCards(entry.versions, { t, lang, names }), [entry.versions, t, lang, names]);
  // Two emulators of this device: "you played on two devices" would be false.
  const sameDevice = entry.versions.length > 1 && entry.versions.every((v) => v.this_device);
  const [selected, setSelected] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Other Versions joined the Conflict since the dialog opened: the player
  // chooses again among the new cards, nothing stays selected.
  const signature = versionsSignature(entry);
  const [shownSignature, setShownSignature] = useState(signature);
  const [changed, setChanged] = useState(false);
  if (signature !== shownSignature) {
    setShownSignature(signature);
    setSelected(null);
    setError(null);
    setChanged(true);
  }

  const unsent = !resolvable(entry);
  const closed = isClosedRefusal(error);
  // "Later: play with this device's save" means nothing for a Conflict this
  // Device does not know, nor for one already decided elsewhere.
  const closeOnly = !entry.known_here || closed;

  const select = (versionId: string) => {
    if (busy) return;
    setSelected(versionId);
    setError(null);
  };

  // Arrows move the selection between the cards, as in a radio group.
  const onKeyDown = (index: number) => (e: KeyboardEvent<HTMLInputElement>) => {
    const step = nextKeys[e.key];
    if (step === undefined) return;
    e.preventDefault();
    if (busy) return;
    const target = (index + step + cards.length) % cards.length;
    const next = cards[target];
    if (!next) return;
    select(next.versionId);
    const group = e.currentTarget.closest('[role="radiogroup"]');
    group?.querySelectorAll<HTMLInputElement>('input[type="radio"]')[target]?.focus();
  };

  const submit = async (keepBoth: boolean) => {
    if (selected === null || busy || offline || unsent || closed) return;
    setBusy(true);
    setError(null);
    setChanged(false);
    const outcome = await onResolve(selected, keepBoth);
    // On success the dialog closes.
    if (!outcome.ok) {
      setError(outcome.code);
      setBusy(false);
    }
  };

  // While the choice is being applied, neither Later nor Escape may close
  // the dialog: a postponement would race the resolution.
  const dismiss = () => {
    if (busy) return;
    if (closeOnly) onClose();
    else onLater();
  };

  return (
    <Modal labelledBy={titleId} describedBy={bodyId} onEscape={dismiss} testId="conflict-dialog" live={live}>
      <h2 id={titleId} className="modal__title">
        {t('conflict.title', { game: gameLabel(gameNames, entry.key, t) })}
      </h2>
      <p id={bodyId}>{t(sameDevice ? 'desktop.conflict.body_same_device' : 'conflict.body')}</p>
      {offline ? <p className="modal__note">{t('desktop.conflict.offline')}</p> : null}
      {unsent && !offline ? <p className="modal__note">{t('desktop.conflict.unsent_first')}</p> : null}
      {changed ? (
        <p className="modal__note" role="status">
          {t('desktop.conflict.changed')}
        </p>
      ) : null}
      <div className="version-cards" role="radiogroup" aria-labelledby={titleId}>
        {cards.map((card, i) => (
          <VersionCard
            key={card.versionId}
            card={card}
            t={t}
            radio={{
              name: 'conflict-version',
              checked: selected === card.versionId,
              disabled: busy,
              onChange: () => select(card.versionId),
              onKeyDown: onKeyDown(i),
            }}
          />
        ))}
      </div>
      <p className="modal__reassure">{t('conflict.reassure')}</p>
      {error ? (
        <p className="modal__error" role="alert">
          {t(resolveErrorKey(error))}
        </p>
      ) : null}
      <div className="modal__actions">
        <button type="button" className="button button--secondary" onClick={dismiss} disabled={busy}>
          {closeOnly ? t('desktop.action.close') : t('conflict.later')}
        </button>
        <button
          type="button"
          className="button button--secondary"
          disabled={selected === null || offline || busy || unsent || closed}
          onClick={() => void submit(true)}
        >
          {t('desktop.conflict.keep_both')}
        </button>
        <button
          type="button"
          className="button button--primary"
          disabled={selected === null || offline || busy || unsent || closed}
          onClick={() => void submit(false)}
        >
          {t('conflict.continue')}
        </button>
      </div>
    </Modal>
  );
}
