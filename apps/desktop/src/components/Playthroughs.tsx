// A new save of a game (AD-25): its name first, then how it starts. The Daemon
// decides everything; nothing changes before "Create".
import { useRef, useState } from 'react';
import type { LibraryGame } from '../api/client';
import type { LibraryChange } from '../hooks/useLibrary';
import type { Translate } from '../i18n';
import { currentSave, libraryErrorKey, playthroughName } from '../model/library';

export function ErrorLine({ code, t }: { code: string | null; t: Translate }) {
  if (code === null) return null;
  return (
    <p className="setup__error" role="alert" data-testid="playthrough-error">
      {t(libraryErrorKey(code))}
    </p>
  );
}

export function NewSave({
  game,
  busy,
  t,
  onChange,
  onCreated,
}: {
  game: LibraryGame;
  busy: boolean;
  t: Translate;
  onChange: LibraryChange;
  onCreated: (name: string, here: boolean) => void;
}) {
  const [name, setName] = useState('');
  const [copy, setCopy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const creating = useRef(false);
  const current = currentSave(game);
  const chosen = name.trim();

  const create = async () => {
    if (chosen === '' || busy || creating.current) return;
    creating.current = true;
    setError(null);
    const outcome = await onChange((api) =>
      api.putPlaythrough({ adapter: game.adapter, title_id: game.title_id, name: chosen, use: true, ...(copy ? { copy } : {}) }),
    );
    creating.current = false;
    if (outcome.ok) {
      const now = outcome.value.games.find((g) => g.adapter === game.adapter && g.title_id === game.title_id);
      onCreated(chosen, currentSave(now)?.here ?? false);
    } else if (outcome.code !== 'busy') setError(outcome.code);
  };

  const start = (value: boolean, title: string, body: string) => (
    <label className="slot slot--start">
      <input type="radio" name="start" className="visually-hidden" checked={copy === value} onChange={() => setCopy(value)} />
      <span className="gem" aria-hidden="true" />
      <span>
        <span className="slot__name">{title}</span>
        <span className="slot__meta">{body}</span>
      </span>
    </label>
  );
  return (
    <section className="new-save" aria-labelledby="new-save-title" data-testid="playthrough-new">
      <h2 id="new-save-title" data-view-title>
        {t('desktop.playthroughs.add')}
      </h2>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void create();
        }}
      >
        <label className="new-save__name">
          <span>{t('desktop.playthroughs.name_label')}</span>
          <input type="text" value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoComplete="off" required autoFocus />
        </label>
        {current?.started ? (
          <fieldset className="new-save__how">
            <legend>{t('desktop.playthroughs.how')}</legend>
            {start(false, t('desktop.playthroughs.from_zero'), t('desktop.playthroughs.from_zero_body'))}
            {start(true, t('desktop.playthroughs.from_copy', { name: playthroughName(current, t) }), t('desktop.playthroughs.from_copy_body'))}
          </fieldset>
        ) : null}
        <button type="submit" className="button button--primary" disabled={chosen === ''} aria-disabled={busy || undefined}>
          {t('desktop.playthroughs.create')}
        </button>
        <p className="slots__note" role="status">
          {busy
            ? t('desktop.playthroughs.busy')
            : current?.started
              ? t('desktop.playthroughs.kept', { name: playthroughName(current, t) })
              : ''}
        </p>
        <ErrorLine code={error} t={t} />
      </form>
    </section>
  );
}
