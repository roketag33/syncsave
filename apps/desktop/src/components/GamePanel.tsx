// Under the shelf, the game chosen (ECR-17): its name, its saves (AD-25) as the
// slots of an old game, the one it opens in yellow, and "Play". Taking a slot
// changes nothing by itself: "Play" puts that save in place, then opens the
// game. Where this device cannot open it, the save can still be chosen.
import { useEffect, useRef, useState, type ReactNode } from 'react';
import type { LibraryPlaythrough, LibraryResult, OpenGameRequest, OpenGameResult } from '../api/client';
import type { LibraryChange } from '../hooks/useLibrary';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { pillOf, programName } from '../model/games';
import { currentSave, maxSaves, playthroughName, savedText } from '../model/library';
import { playOf, type Look, type ShelfGame } from '../model/shelf';
import { ErrorLine } from './Playthroughs';
import { PillGlyph, StatusPill } from './StatusPill';

/** not_seen: the Daemon opened the emulator, and nothing of it came. */
type PlayOutcome = OpenGameResult['outcome'] | 'not_seen';

export function GamePanel({
  shelf,
  busy,
  offline,
  t,
  lang,
  platform,
  onChange,
  onOpen,
  onOpened,
  onChosen,
  onNew,
  onHistory,
  onDecide,
  onSync,
  look,
  question = null,
}: {
  shelf: ShelfGame;
  /** A change runs already. */
  busy: boolean;
  offline: boolean;
  t: Translate;
  lang: string;
  platform?: string;
  onChange: LibraryChange;
  onOpen: (request: OpenGameRequest) => Promise<Outcome<OpenGameResult>>;
  /** The emulator opens: whether it came, and took the place of the window. */
  onOpened: () => Promise<boolean>;
  /** The game opens another save; here: its folder holds it already. */
  onChosen: (name: string, here: boolean) => void;
  onNew: () => void;
  onHistory: () => void;
  onDecide: () => void;
  onSync: () => void;
  /** What the shelf shows: a cover can be removed where it is seen. */
  look: Look;
  /** Asked once, under "Play", which stays where it is. */
  question?: ReactNode;
}) {
  const { row, game } = shelf;
  /** The slot taken; the save the game opens until another one is. */
  const [taken, setTaken] = useState<string | null>(null);
  const [renaming, setRenaming] = useState(false);
  const [newName, setNewName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [opening, setOpening] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [told, setTold] = useState<{ outcome: PlayOutcome; emulator: string } | null>(null);
  const play = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLElement>(null);
  const acted = useRef(false);
  /** Counts what the player does here: a late answer tells nothing of another press. */
  const press = useRef(0);

  // The button just pressed may be gone, and the focus with it: it goes to the
  // save taken, never back to the top of the window.
  useEffect(() => {
    if (!acted.current || (document.activeElement !== null && document.activeElement !== document.body)) return;
    panel.current?.querySelector<HTMLElement>('[aria-pressed="true"]')?.focus();
  }, [told, renaming, removing, game]);

  const saves = game?.playthroughs ?? [];
  const current = currentSave(game);
  const held = saves.find((p) => p.here);
  const picked = saves.find((p) => p.id === taken) ?? current;
  const other = picked !== undefined && picked !== current;
  const name = picked ? playthroughName(picked, t) : '';
  const ref = game ? { adapter: game.adapter, title_id: game.title_id } : null;
  const binding = row.bindings.find((b) => b.adapter === game?.adapter);
  const emulator = told?.emulator || (binding?.display_name ? programName(binding.display_name) : (row.emulators[0] ?? ''));
  const pill = pillOf(row);
  const way = playOf(game);
  // This device never saw the emulator run: no button that would do nothing.
  const lost = told?.outcome === 'no_program';

  const take = (p: LibraryPlaythrough) => {
    press.current++;
    setTaken(p.id);
    setRenaming(false);
    setError(null);
    setTold(null);
  };
  const open = async (save: LibraryPlaythrough | undefined) => {
    if (busy || ref === null) return;
    setError(null);
    setTold(null);
    setOpening(true);
    const mine = ++press.current;
    const outcome = await onOpen({ ...ref, ...(save ? { playthrough: save.id } : {}) });
    setOpening(false);
    if (outcome.ok) {
      setTold(outcome.value);
      if (!outcome.value.outcome.startsWith('opened_') || (await onOpened()) || mine !== press.current) return;
      setTold({ outcome: 'not_seen', emulator: outcome.value.emulator });
    }
    else if (outcome.code !== 'busy') setTold({ outcome: 'failed', emulator: '' });
  };
  const done = (outcome: Outcome<LibraryResult>): outcome is { ok: true; value: LibraryResult } => {
    if (!outcome.ok && outcome.code !== 'busy') setError(outcome.code);
    return outcome.ok;
  };
  const use = async () => {
    if (busy || ref === null || !picked) return;
    setError(null);
    setTold(null);
    const outcome = await onChange((api) => api.putPlaythrough({ ...ref, id: picked.id, use: true }));
    if (!done(outcome)) return;
    const now = outcome.value.games.find((g) => g.adapter === ref.adapter && g.title_id === ref.title_id);
    setTaken(null);
    onChosen(name, now?.playthroughs.find((x) => x.id === picked.id)?.here ?? false);
  };
  const rename = async () => {
    const chosen = newName.trim();
    if (ref === null || !picked || chosen === '') return;
    setError(null);
    if (done(await onChange((api) => api.putPlaythrough({ ...ref, id: picked.id, name: chosen })))) setRenaming(false);
  };

  const notes = [
    row.notLaunched ? t('desktop.games.not_launched_body') : null,
    row.removed ? t('desktop.games.removed_body') : null,
    row.emulatorRunning && current?.here !== false ? t('desktop.games.emulator_running', { emulator: row.emulatorRunning }) : null,
    // The save chosen is not in place yet.
    current && !current.here && !other && !row.removed && !row.notLaunched
      ? row.emulatorRunning
        ? t('desktop.playthroughs.waiting_emulator', { emulator: row.emulatorRunning })
        : t(offline ? 'desktop.playthroughs.waiting_offline' : 'desktop.playthroughs.waiting')
      : null,
    game?.shared ? t('desktop.playthroughs.shared') : null,
    saves.length >= maxSaves ? t('desktop.library.error.too_many_playthroughs') : null,
  ].filter((note) => note !== null);

  /** What "Play" will do, when it is not plain. */
  let plan: string | null = null;
  /** In the place of the console: taking a save never moves the saves under the hand. */
  let keeps: string | null = null;
  if (told === null && !opening && !row.keyless && game) {
    if (way === null) plan = other ? null : t('desktop.play.by_hand', { name });
    else if (way === 'emulator') plan = t('desktop.play.in_list', { emulator, game: row.name });
    else if (other && current) keeps = t('desktop.play.keeps', { name, current: playthroughName(current, t) });
  }

  const message =
    told === null
      ? null
      : t(`desktop.play.${told.outcome}`, { emulator, game: row.name, name, held: held ? playthroughName(held, t) : '' });
  const opened = told?.outcome === 'opened_game' || told?.outcome === 'opened_emulator';

  return (
    <section className="played" aria-labelledby="played-title" data-testid="game-panel" ref={panel} onClick={() => (acted.current = true)}>
      <div className="played__head">
        <div className="played__who">
          <h2 id="played-title" className={row.name.length > 30 ? 'is-long' : undefined}>
            {row.name}
          </h2>
          <p className="played__meta">
            {row.keyless ? null : <span id="played-keeps">{keeps ?? shelf.console}</span>}
            {row.state === 'up_to_date' ? null : <StatusPill icon={pill.icon} tone={pill.tone} label={t(pill.labelKey)} />}
          </p>
        </div>
        {way !== null && !lost ? (
          <button
            type="button"
            ref={play}
            className={way === 'game' ? 'button button--primary played__play' : 'button button--primary played__play played__play--long'}
            data-play=""
            data-testid="play"
            aria-disabled={busy || undefined}
            aria-describedby={plan !== null ? 'played-plan' : keeps !== null ? 'played-keeps' : undefined}
            onClick={() => void open(picked)}
          >
            {opening ? t('desktop.play.opening') : way === 'game' ? t('desktop.play.play') : t('desktop.play.open_emulator', { emulator })}
          </button>
        ) : other ? (
          <button type="button" className="button button--primary played__play played__play--long" data-play="" aria-disabled={busy || undefined} onClick={() => void use()}>
            {t('desktop.playthroughs.use')}
          </button>
        ) : null}
      </div>

      {message === null ? null : (
        <div className={opened ? 'played__told' : 'played__told played__told--refused'} role={opened ? 'status' : 'alert'} data-testid="play-outcome" data-outcome={told?.outcome}>
          <p>{message}</p>
          {told?.outcome === 'offline' && held && held !== picked ? (
            <button
              type="button"
              className="button button--secondary"
              onClick={() => {
                take(held);
                play.current?.focus();
              }}
            >
              {t('desktop.play.take_held', { name: playthroughName(held, t) })}
            </button>
          ) : null}
          {told?.outcome === 'not_sent' ? (
            <button type="button" className="button button--secondary" onClick={onSync}>
              {t('desktop.action.sync_now')}
            </button>
          ) : null}
          {told?.outcome === 'conflict' ? (
            <button type="button" className="button button--secondary" onClick={onDecide}>
              {t('desktop.action.decide')}
            </button>
          ) : null}
          {lost ? (
            <button type="button" className="button button--secondary" aria-disabled={busy || undefined} onClick={() => void open(picked)}>
              {t('desktop.action.retry')}
            </button>
          ) : null}
        </div>
      )}
      {plan === null ? null : (
        <p className="played__plan" id="played-plan">
          {plan}
        </p>
      )}

      {question}
      {game ? (
        <ol className="saves" aria-label={t('desktop.playthroughs.title')} data-testid="playthroughs">
          {saves.map((p) => (
            <li key={p.id} data-testid="playthrough" data-id={p.id} aria-current={p.active || undefined}>
              <button
                type="button"
                className={p.active ? 'slot save save--current' : 'slot save'}
                aria-pressed={p === picked}
                onClick={() => take(p)}
              >
                <span className="save__name">
                  {p.active ? <span className="gem" aria-hidden="true" /> : null}
                  <span>{playthroughName(p, t)}</span>
                </span>
                <span className="save__when">{savedText(p, t, lang, platform)}</span>
                {p.active ? <span className="visually-hidden">{t('desktop.playthroughs.active')}</span> : null}
              </button>
            </li>
          ))}
          {game.shared || saves.length >= maxSaves ? null : (
            <li>
              <button type="button" className="slot save save--new" onClick={onNew} aria-label={t('desktop.playthroughs.add')}>
                <PillGlyph icon="plus" />
                <span>{t('desktop.playthroughs.add_short')}</span>
              </button>
            </li>
          )}
        </ol>
      ) : null}

      {notes.map((note) => (
        <p key={note} className="played__note">
          {note}
        </p>
      ))}
      <p className="played__note" role="status">
        {busy && !opening ? t('desktop.playthroughs.busy') : ''}
      </p>
      <ErrorLine code={error} t={t} />

      {removing && game?.cover_source !== undefined && look === 'covers' ? (
        <div className="played__told played__told--plain" data-testid="remove-cover">
          <p>{t('desktop.covers.remove_body')}</p>
          <button
            type="button"
            className="button button--secondary"
            aria-disabled={busy || undefined}
            onClick={() => {
              if (ref === null || busy) return;
              setError(null);
              void onChange((api) => api.removeCover(ref)).then((outcome) => {
                if (done(outcome)) setRemoving(false);
              });
            }}
          >
            {t('desktop.covers.remove_yes')}
          </button>
          <button type="button" className="link-button" onClick={() => setRemoving(false)}>
            {t('desktop.action.cancel')}
          </button>
        </div>
      ) : renaming && picked ? (
        <form
          className="played__rename"
          onSubmit={(e) => {
            e.preventDefault();
            void rename();
          }}
          onKeyDown={(e) => {
            if (e.key !== 'Escape') return;
            e.preventDefault();
            setRenaming(false);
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
          <button type="submit" className="button button--secondary" disabled={newName.trim() === ''} aria-disabled={busy || undefined}>
            {t('desktop.devices.save')}
          </button>
          <button type="button" className="link-button" onClick={() => setRenaming(false)}>
            {t('desktop.action.cancel')}
          </button>
        </form>
      ) : (
        <div className="played__more">
          {picked ? (
            <button
              type="button"
              className="link-button"
              onClick={() => {
                setNewName(picked.name ?? '');
                setError(null);
                setRenaming(true);
              }}
            >
              {t('desktop.playthroughs.rename_button', { name })}
            </button>
          ) : null}
          {/* The versions are those of the save this device holds. */}
          {row.saves.length > 0 && (!picked || picked === (held ?? current)) ? (
            <button type="button" className="link-button" onClick={onHistory}>
              {picked ? t('desktop.history.go_back', { name }) : t('desktop.history.title')}
            </button>
          ) : null}
          {other && way !== null && !lost ? (
            <button type="button" className="link-button" aria-disabled={busy || undefined} onClick={() => void use()}>
              {t('desktop.play.use_only')}
            </button>
          ) : null}
          {/* Only a cover that was downloaded: the others are files of the player. */}
          {game?.cover_source !== undefined && look === 'covers' ? (
            <button type="button" className="link-button" onClick={() => setRemoving(true)}>
              {t('desktop.covers.remove')}
            </button>
          ) : null}
        </div>
      )}
    </section>
  );
}
