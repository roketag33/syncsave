// The saves of a game (AD-25), as the slots of an old game: the one it opens in
// yellow, "Choose" on the others, and a new one, which needs a name first. The
// Daemon decides everything; only "Choose" and "Create" change what a game
// opens, and one change runs at a time.
import { useRef, useState } from 'react';
import type { LibraryGame, LibraryPlaythrough, LibraryResult } from '../api/client';
import type { LibraryChange } from '../hooks/useLibrary';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { currentSave, libraryErrorKey, maxSaves, playthroughName, savedText } from '../model/library';
import { PillGlyph } from './StatusPill';

function ErrorLine({ code, t }: { code: string | null; t: Translate }) {
  if (code === null) return null;
  return (
    <p className="setup__error" role="alert" data-testid="playthrough-error">
      {t(libraryErrorKey(code))}
    </p>
  );
}

export function SaveSlots({
  game,
  busy,
  t,
  lang,
  platform,
  emulatorRunning,
  offline,
  onChange,
  onChosen,
  onNew,
}: {
  game: LibraryGame;
  busy: boolean;
  t: Translate;
  lang: string;
  platform?: string;
  /** The emulator whose closing the change waits for. */
  emulatorRunning?: string;
  offline: boolean;
  onChange: LibraryChange;
  /** The game opens another save; here: its folder holds it already. */
  onChosen: (name: string, here: boolean) => void;
  onNew: () => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const [renaming, setRenaming] = useState<string | null>(null);
  const [newName, setNewName] = useState('');
  const ref = { adapter: game.adapter, title_id: game.title_id };

  const done = (outcome: Outcome<LibraryResult>): outcome is { ok: true; value: LibraryResult } => {
    if (!outcome.ok && outcome.code !== 'busy') setError(outcome.code);
    return outcome.ok;
  };
  const choose = async (p: LibraryPlaythrough) => {
    if (busy) return;
    setError(null);
    const outcome = await onChange((api) => api.putPlaythrough({ ...ref, id: p.id, use: true }));
    if (!done(outcome)) return;
    const now = outcome.value.games.find((g) => g.adapter === game.adapter && g.title_id === game.title_id);
    onChosen(playthroughName(p, t), now?.playthroughs.find((x) => x.id === p.id)?.here ?? false);
  };
  const rename = async () => {
    const chosen = newName.trim();
    if (renaming === null || chosen === '') return;
    setError(null);
    if (done(await onChange((api) => api.putPlaythrough({ ...ref, id: renaming, name: chosen })))) setRenaming(null);
  };
  const waiting = emulatorRunning
    ? t('desktop.playthroughs.waiting_emulator', { emulator: emulatorRunning })
    : t(offline ? 'desktop.playthroughs.waiting_offline' : 'desktop.playthroughs.waiting');

  return (
    <div data-testid="playthroughs">
      <ol className="slots">
        {game.playthroughs.map((p, i) => (
          <li
            key={p.id}
            className={p.active ? 'slot slot--save slot--active' : 'slot slot--save'}
            data-testid="playthrough"
            data-id={p.id}
            aria-current={p.active || undefined}
          >
            <span className="slot__number" aria-hidden="true">
              {i + 1}
            </span>
            {renaming === p.id ? (
              <form
                className="slot__rename"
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
                <button type="submit" className="link-button" disabled={newName.trim() === ''} aria-disabled={busy || undefined}>
                  {t('desktop.devices.save')}
                </button>
                <button type="button" className="link-button" onClick={() => setRenaming(null)}>
                  {t('desktop.action.cancel')}
                </button>
              </form>
            ) : (
              <span className="slot__what">
                <span className="slot__name">{playthroughName(p, t)}</span>
                <span className="slot__meta">
                  {savedText(p, t, lang, platform) === '' ? null : <span>{savedText(p, t, lang, platform)}</span>}
                  <button
                    type="button"
                    className="link-button slot__link"
                    aria-label={t('desktop.playthroughs.rename_button', { name: playthroughName(p, t) })}
                    onClick={() => {
                      setNewName(p.name ?? '');
                      setError(null);
                      setRenaming(p.id);
                    }}
                  >
                    {t('desktop.devices.rename')}
                  </button>
                </span>
              </span>
            )}
            {p.active ? (
              <span className="slot__state">
                <span className="gem" aria-hidden="true" />
                <span>{p.here ? t('desktop.playthroughs.active') : waiting}</span>
              </span>
            ) : (
              <button
                type="button"
                className="button button--primary"
                aria-label={t('desktop.playthroughs.use_label', { name: playthroughName(p, t) })}
                onClick={() => void choose(p)}
                aria-disabled={busy || undefined}
              >
                {t('desktop.playthroughs.use')}
              </button>
            )}
          </li>
        ))}
        {game.shared || game.playthroughs.length >= maxSaves ? null : (
          <li>
            <button type="button" className="slot slot--save slot--new slot--open" onClick={onNew}>
              <span className="slot__number">
                <PillGlyph icon="plus" />
              </span>
              <span className="slot__name">{t('desktop.playthroughs.add')}</span>
            </button>
          </li>
        )}
      </ol>
      {game.shared ? <p className="slots__note">{t('desktop.playthroughs.shared')}</p> : null}
      {!game.shared && game.playthroughs.length >= maxSaves ? (
        <p className="slots__note">{t('desktop.library.error.too_many_playthroughs')}</p>
      ) : null}
      <p className="slots__note" role="status">
        {busy ? t('desktop.playthroughs.busy') : ''}
      </p>
      <ErrorLine code={error} t={t} />
    </div>
  );
}

/** The name first, then how it starts; nothing changes before "Create". */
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
