// The saves to decide (ECR-19, E04-REQ-38, E04-REQ-39): one entry per
// Conflict, each with its single action "Decide"; no control decides or
// postpones several Conflicts at once.
import { useEffect, useRef } from 'react';
import type { ConflictsResult, ConflictEntry } from '../api/client';
import type { Translate } from '../i18n';
import { saveKeyId } from '../model/conflicts';
import { gameLabel, noNames, type GameNames } from '../model/games';

export function ConflictList({
  conflicts,
  error,
  loading,
  t,
  gameNames = noNames,
  onBack,
  onRetry,
  onDecide,
}: {
  conflicts: ConflictsResult | null;
  error: string | null;
  loading: boolean;
  t: Translate;
  /** Names of the games the Daemon knows (GET /v1/games). */
  gameNames?: GameNames;
  /** Back to the previous view; without it, no Back button. */
  onBack?: () => void;
  onRetry: () => void;
  onDecide: (entry: ConflictEntry) => void;
}) {
  const title = useRef<HTMLHeadingElement>(null);
  // An entry decided or closed leaves the list with its button: the focus,
  // fallen on the page, goes to the title of the view.
  useEffect(() => {
    const active = document.activeElement;
    if (active === null || active === document.body) title.current?.focus();
  }, [conflicts]);
  const entries = conflicts?.conflicts ?? [];
  let content;
  if (conflicts === null && error !== null) {
    content = (
      <div className="conflicts__error" data-testid="conflicts-error">
        <p>{t('desktop.conflicts.error')}</p>
        <button type="button" className="button button--secondary" onClick={onRetry} disabled={loading}>
          {t('desktop.action.retry')}
        </button>
      </div>
    );
  } else if (conflicts === null) {
    content = (
      <p className="conflicts__message" role="status">
        {t('desktop.games.loading')}
      </p>
    );
  } else if (entries.length === 0) {
    content = (
      <p className="conflicts__message" data-testid="conflicts-empty">
        {t('desktop.conflicts.empty')}
      </p>
    );
  } else {
    content = (
      <ul className="conflicts__list">
        {entries.map((entry) => (
          <li key={entry.conflict_id || saveKeyId(entry.key)} className="conflict-entry" data-testid="conflict-entry">
            <span className="conflict-entry__game">{gameLabel(gameNames, entry.key, t)}</span>
            {entry.postponed ? <span className="conflict-entry__note">{t('desktop.conflicts.postponed')}</span> : null}
            <button type="button" className="button button--secondary" onClick={() => onDecide(entry)}>
              {t('desktop.action.decide')}
            </button>
          </li>
        ))}
      </ul>
    );
  }
  return (
    <section className="conflicts" aria-labelledby="conflicts-title">
      <div className="problems__head">
        {onBack ? (
          <button type="button" className="button button--secondary" onClick={onBack}>
            {t('desktop.action.back')}
          </button>
        ) : null}
        <h2 id="conflicts-title" tabIndex={-1} ref={title} data-view-title>{t('desktop.conflicts.title')}</h2>
      </div>
      <p className="conflicts__reassure">{t('conflict.reassure')}</p>
      {content}
    </section>
  );
}
