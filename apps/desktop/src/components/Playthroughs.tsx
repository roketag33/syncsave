// The playthroughs of a game (AD-25), in its detail. A game with one
// playthrough shows only the way to start another one: nothing to understand
// before it is of use.
import { useState } from 'react';
import type { LibraryGame, LibraryPlaythrough, LibraryResult, LocalApi } from '../api/client';
import type { LibraryChange } from '../hooks/useLibrary';
import type { Translate } from '../i18n';
import { libraryErrorKey, playthroughName } from '../model/library';

export function Playthroughs({
  game,
  busy,
  t,
  onChange,
  onOpened,
}: {
  game: LibraryGame;
  busy: boolean;
  t: Translate;
  onChange: LibraryChange;
  /** A playthrough became the current one. */
  onOpened: (name: string) => void;
}) {
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [renaming, setRenaming] = useState<string | null>(null);
  const [newName, setNewName] = useState('');
  const several = game.playthroughs.length > 1;
  const ref = { adapter: game.adapter, title_id: game.title_id };

  const change = async (opened: string, run: (api: LocalApi) => Promise<LibraryResult>) => {
    setError(null);
    const outcome = await onChange(run);
    if (outcome.ok) {
      setAdding(false);
      onOpened(opened);
    } else if (outcome.code !== 'busy') setError(outcome.code);
  };
  const rename = async () => {
    const chosen = newName.trim();
    if (renaming === null || chosen === '') return;
    setError(null);
    const outcome = await onChange((api) => api.putPlaythrough({ ...ref, id: renaming, name: chosen }));
    if (outcome.ok) setRenaming(null);
    else if (outcome.code !== 'busy') setError(outcome.code);
  };
  const create = (copy: boolean) => {
    const chosen = name.trim() || t('desktop.playthroughs.next', { n: game.playthroughs.length + 1 });
    void change(chosen, (api) => api.putPlaythrough({ ...ref, name: chosen, use: true, ...(copy ? { copy } : {}) }));
  };
  const use = (p: LibraryPlaythrough) => void change(playthroughName(p, t), (api) => api.putPlaythrough({ ...ref, id: p.id, use: true }));

  // A memory card holds several games: it starts no playthrough of its own.
  if (game.shared && !several) return null;
  return (
    <section className="playthroughs" aria-labelledby="playthroughs-title" data-testid="playthroughs">
      {several || adding ? <h3 id="playthroughs-title">{t('desktop.playthroughs.title')}</h3> : null}
      {several ? (
        <ul className="playthroughs__list">
          {game.playthroughs.map((p) => (
            <li key={p.id} className={p.active ? 'playthrough playthrough--active' : 'playthrough'} data-testid="playthrough" data-id={p.id}>
              {renaming === p.id ? (
                <form
                  className="playthrough__rename"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void rename();
                  }}
                >
                  <input
                    type="text"
                    aria-label={t('desktop.playthroughs.rename_label')}
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    maxLength={64}
                    autoComplete="off"
                    autoFocus
                  />
                  <button type="submit" className="link-button" aria-disabled={busy || undefined}>
                    {t('desktop.devices.save')}
                  </button>
                  <button type="button" className="link-button" onClick={() => setRenaming(null)}>
                    {t('desktop.action.cancel')}
                  </button>
                </form>
              ) : (
                <span className="playthrough__name">
                  {playthroughName(p, t)}
                  <button
                    type="button"
                    className="link-button"
                    onClick={() => {
                      setNewName(p.name ?? '');
                      setError(null);
                      setRenaming(p.id);
                    }}
                  >
                    {t('desktop.devices.rename')}
                  </button>
                </span>
              )}
              <span className="playthrough__state">
                {p.active ? t(p.here ? 'desktop.playthroughs.active' : 'desktop.playthroughs.waiting') : null}
                {!p.active && !p.started ? t('desktop.playthroughs.not_started') : null}
              </span>
              {p.active ? null : (
                <button type="button" className="button button--secondary" onClick={() => use(p)} aria-disabled={busy || undefined}>
                  {t('desktop.playthroughs.use')}
                </button>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      {adding ? (
        <div className="playthroughs__new" data-testid="playthrough-new">
          <p>{t('desktop.playthroughs.add_body')}</p>
          <label className="setup__name">
            <span>{t('desktop.playthroughs.name_label')}</span>
            <input
              type="text"
              value={name}
              placeholder={t('desktop.playthroughs.next', { n: game.playthroughs.length + 1 })}
              onChange={(e) => setName(e.target.value)}
              maxLength={64}
              autoComplete="off"
            />
          </label>
          <div className="setup__actions">
            <button type="button" className="button button--primary" onClick={() => create(false)} aria-disabled={busy || undefined}>
              {t('desktop.playthroughs.from_zero')}
            </button>
            <button type="button" className="button button--secondary" onClick={() => create(true)} aria-disabled={busy || undefined}>
              {t('desktop.playthroughs.from_copy')}
            </button>
            <button type="button" className="button button--ghost" onClick={() => setAdding(false)} disabled={busy}>
              {t('desktop.action.cancel')}
            </button>
          </div>
        </div>
      ) : game.shared ? null : (
        <button
          type="button"
          className="link-button"
          onClick={() => {
            setName('');
            setError(null);
            setAdding(true);
          }}
        >
          {t('desktop.playthroughs.add')}
        </button>
      )}
      <p className="setup__secondary" role="status">
        {busy ? t('desktop.playthroughs.busy') : ''}
      </p>
      {error !== null ? (
        <p className="setup__error" role="alert" data-testid="playthrough-error">
          {t(libraryErrorKey(error))}
        </p>
      ) : null}
    </section>
  );
}
