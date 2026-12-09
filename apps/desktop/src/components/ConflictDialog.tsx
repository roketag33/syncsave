// The Conflict dialog (ECR-18): two cards or more of the same weight, none
// selected (INV-4, INV-5); "Continue with this version" stays inactive
// until the player selects one; "Later" and Escape keep the Conflict open
// (INV-18). The choice goes to the Daemon, which writes the Version (INV-7).
import { useId, useMemo, useState, type KeyboardEvent } from 'react';
import type { ConflictEntry } from '../api/client';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { buildCards, resolveErrorKey } from '../model/conflicts';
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
  onLater,
  onResolve,
}: {
  entry: ConflictEntry;
  offline: boolean;
  t: Translate;
  lang: string;
  names: ReadonlyMap<string, string>;
  /** Names of the games the Daemon knows (GET /v1/games). */
  gameNames?: GameNames;
  onLater: () => void;
  onResolve: (versionId: string) => Promise<Outcome<unknown>>;
}) {
  const titleId = useId();
  const cards = useMemo(() => buildCards(entry.versions, { t, lang, names }), [entry.versions, t, lang, names]);
  const [selected, setSelected] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const select = (versionId: string) => {
    setSelected(versionId);
    setError(null);
  };

  // Arrows move the selection between the cards, as in a radio group.
  const onKeyDown = (index: number) => (e: KeyboardEvent<HTMLInputElement>) => {
    const step = nextKeys[e.key];
    if (step === undefined) return;
    e.preventDefault();
    const target = (index + step + cards.length) % cards.length;
    const next = cards[target];
    if (!next) return;
    select(next.versionId);
    const group = e.currentTarget.closest('[role="radiogroup"]');
    group?.querySelectorAll<HTMLInputElement>('input[type="radio"]')[target]?.focus();
  };

  const submit = async () => {
    if (selected === null || busy || offline) return;
    setBusy(true);
    setError(null);
    const outcome = await onResolve(selected);
    // On success the dialog closes.
    if (!outcome.ok) {
      setError(outcome.code);
      setBusy(false);
    }
  };

  // While the choice is being applied, neither Later nor Escape may close
  // the dialog: a postponement would race the resolution.
  const later = () => {
    if (!busy) onLater();
  };

  return (
    <Modal labelledBy={titleId} onEscape={later} testId="conflict-dialog">
      <h2 id={titleId} className="modal__title">
        {t('conflict.title', { game: gameLabel(gameNames, entry.key, t) })}
      </h2>
      <p>{t('conflict.body')}</p>
      {offline ? <p className="modal__note">{t('desktop.conflict.offline')}</p> : null}
      <div className="version-cards" role="radiogroup" aria-labelledby={titleId}>
        {cards.map((card, i) => (
          <VersionCard
            key={card.versionId}
            card={card}
            t={t}
            radio={{
              name: 'conflict-version',
              checked: selected === card.versionId,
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
        <button type="button" className="button button--secondary" onClick={later} disabled={busy}>
          {t('conflict.later')}
        </button>
        <button
          type="button"
          className="button button--primary"
          disabled={selected === null || offline || busy}
          onClick={() => void submit()}
        >
          {t('conflict.continue')}
        </button>
      </div>
    </Modal>
  );
}
