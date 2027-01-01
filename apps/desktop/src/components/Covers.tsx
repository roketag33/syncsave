// The covers that are missing (GET /v1/covers): the question, once, when the
// player first asks for covers; then the setting. Nothing is downloaded before
// a yes, and both answers weigh the same.
import { useState } from 'react';
import type { Covers } from '../api/client';
import type { CoversView } from '../hooks/useCovers';
import type { Translate } from '../i18n';

/** The sites, as a sentence names them. */
function sourcesOf(covers: Covers, lang: string): string {
  return new Intl.ListFormat(lang, { type: 'conjunction' }).format(covers.sources.map((s) => s.name));
}

export function CoversQuestion({
  covers,
  t,
  lang,
  onAnswer,
  onYes,
}: {
  covers: Covers;
  t: Translate;
  lang: string;
  onAnswer: CoversView['answer'];
  onYes: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const answer = async (allowed: boolean) => {
    if (busy) return;
    setBusy(true);
    setFailed(false);
    const outcome = await onAnswer(allowed);
    setBusy(false);
    if (!outcome.ok) setFailed(true);
    else if (allowed) onYes();
  };
  return (
    <section className="covers-ask" aria-labelledby="covers-ask" data-testid="covers-question">
      <h3 id="covers-ask">{t('desktop.covers.ask')}</h3>
      <p id="covers-ask-body">{t('desktop.covers.ask_body', { source: sourcesOf(covers, lang) })}</p>
      <div className="covers-ask__answers">
        {([true, false] as const).map((allowed) => (
          <button key={String(allowed)} type="button" className="button button--secondary" aria-disabled={busy || undefined} aria-describedby="covers-ask covers-ask-body" onClick={() => void answer(allowed)}>
            {t(allowed ? 'desktop.covers.yes' : 'desktop.covers.no')}
          </button>
        ))}
      </div>
      {failed ? (
        <p className="setup__error" role="alert">
          {t('desktop.covers.failed')}
        </p>
      ) : null}
    </section>
  );
}

export function CoversSection({ covers, t, onAnswer, onOpen }: { covers: Covers; t: Translate; onAnswer: CoversView['answer']; onOpen: (url: string) => void }) {
  const [failed, setFailed] = useState(false);
  return (
    <section className="settings__section" aria-labelledby="settings-covers" data-testid="settings-covers">
      <h3 id="settings-covers">{t('desktop.covers.section')}</h3>
      <label className="setup__consent">
        <input
          type="checkbox"
          checked={covers.allowed}
          disabled={!covers.available && !covers.allowed}
          onChange={(e) => {
            setFailed(false);
            void onAnswer(e.target.checked).then((outcome) => setFailed(!outcome.ok));
          }}
          data-testid="settings-covers-on"
        />
        <span>{t('desktop.covers.setting')}</span>
      </label>
      <p className="setup__secondary">{t('desktop.covers.setting_body')}</p>
      {covers.sources.length > 0 ? (
        <p className="setup__secondary">
          {t('desktop.covers.source')}{' '}
          {covers.sources.map((s, i) => (
            <span key={s.url}>
              {i > 0 ? ', ' : ''}
              <button type="button" className="link-button" onClick={() => onOpen(s.url)}>
                {s.name}
              </button>
            </span>
          ))}
        </p>
      ) : null}
      {failed ? (
        <p className="setup__error" role="alert">
          {t('desktop.covers.failed')}
        </p>
      ) : null}
    </section>
  );
}
