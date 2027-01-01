// Problems (ECR-24, INV-9): each active failure with its cause in plain
// words, its consequence and its action; an entry leaves when the Daemon no
// longer reports it (E04-REQ-12, E04-REQ-13).
import { useEffect, useRef } from 'react';
import type { Translate } from '../i18n';
import type { Problem } from '../model/problems';

export function ProblemsView({
  problems,
  t,
  onBack,
  onRetry,
  onSendAnyway,
  busy,
  onCheckUpdate,
}: {
  problems: readonly Problem[];
  t: Translate;
  onBack: () => void;
  onRetry: () => void;
  onSendAnyway: (targets: { adapter: string; title_id: string }[]) => void;
  busy: boolean;
  /** Checks the Service for an update again (story 4.1). */
  onCheckUpdate?: () => void;
}) {
  // The keyboard focus follows the view that opens (E04-REQ-20).
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  // aria-disabled, not disabled: a busy button keeps the focus.
  const unlessBusy = (action: () => void) => () => {
    if (!busy) action();
  };
  return (
    <section className="problems" aria-labelledby="problems-title">
      <div className="problems__head">
        <button type="button" className="button button--secondary" onClick={onBack}>
          {t('desktop.action.back')}
        </button>
        <h2 id="problems-title" tabIndex={-1} ref={title} data-view-title>
          {t('desktop.problems.title')}
        </h2>
      </div>
      {problems.length === 0 ? (
        <p className="problems__empty" data-testid="problems-empty">
          {t('desktop.problems.empty')}
        </p>
      ) : (
        <ul className="problems__list">
          {problems.map((p) => (
            <li key={p.id} className="problem" data-testid="problem" data-cause={p.cause} data-problem-id={p.id}>
              {p.game ? <p className="problem__game">{p.game}</p> : null}
              <p className="problem__cause">{t(p.causeKey, p.emulator ? { name: p.emulator } : undefined)}</p>
              <p className="problem__consequence">{t(p.consequenceKey)}</p>
              {p.action.kind === 'retry' ? (
                <button
                  type="button"
                  className="button button--secondary"
                  onClick={unlessBusy(onRetry)}
                  aria-disabled={busy || undefined}
                >
                  {t('desktop.action.retry')}
                </button>
              ) : p.action.kind === 'check_update' ? (
                <button
                  type="button"
                  className="button button--secondary"
                  onClick={onCheckUpdate}
                  disabled={busy || !onCheckUpdate}
                >
                  {t('desktop.action.check_update')}
                </button>
              ) : (
                <button
                  type="button"
                  className="button button--secondary"
                  onClick={unlessBusy(() => {
                    if (p.action.kind === 'send_anyway') onSendAnyway(p.action.targets);
                  })}
                  aria-disabled={busy || undefined}
                >
                  {t('desktop.action.send_anyway')}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
