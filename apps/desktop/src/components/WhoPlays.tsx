// "Who's playing?": the players around the fire, the first screen of the
// window. The last player has the focus: Enter is enough. Nothing changes until
// one is chosen, and choosing the one who already plays changes nothing.
import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import type { LibraryProfile, LibraryResult } from '../api/client';
import type { Outcome } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { libraryErrorKey, mainId, maxPlayers, profileName } from '../model/library';
import { Traveller } from './Traveller';

/** The night before the players are known. */
export function WhoWaits({ t }: { t: Translate }) {
  return (
    <main className="who" data-testid="who-waits">
      <p className="who__wait" role="status">
        {t('desktop.games.loading')}
      </p>
    </main>
  );
}

export function WhoPlays({
  library,
  t,
  onPlay,
  onName,
  onBack,
}: {
  library: LibraryResult;
  t: Translate;
  /** This player plays on this device: an outcome that fails stays here. */
  onPlay: (id: string) => Promise<Outcome<unknown>>;
  /** Names a player, or adds one without an id. */
  onName: (player: { id?: string; name: string }) => Promise<Outcome<LibraryResult>>;
  /** Leaves with the player who already plays. */
  onBack: () => void;
}) {
  const [opening, setOpening] = useState<LibraryProfile | null>(null);
  /** The player being named; an empty id is a new one. */
  const [naming, setNaming] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const row = useRef<HTMLUListElement>(null);
  /** The player who takes the focus once shown: the last one, then the one just named. */
  const [focused, setFocused] = useState(library.profile);

  const players = library.profiles;
  const shown: (LibraryProfile | null)[] = players.length < maxPlayers ? [...players, null] : players;
  const left = Math.ceil(shown.length / 2);
  const crowd = shown.length <= 3 ? 'few' : shown.length <= 5 ? 'some' : 'many';

  useEffect(() => {
    if (naming === null) row.current?.querySelector<HTMLElement>(`[data-player="${focused}"]`)?.focus();
  }, [naming, focused]);

  const play = async (player: LibraryProfile) => {
    if (opening || saving) return;
    setError(null);
    setOpening(player);
    const outcome = await onPlay(player.id);
    if (outcome.ok) return; // the games are there
    setOpening(null);
    if (outcome.code !== 'busy') setError(outcome.code);
  };
  const edit = (id: string) => {
    if (opening) return;
    setError(null);
    setName('');
    setNaming(id);
  };
  const leaveForm = () => {
    setError(null);
    setNaming(null);
  };
  const save = async () => {
    const chosen = name.trim();
    if (naming === null || saving || chosen === '') return;
    setError(null);
    setSaving(true);
    const outcome = await onName(naming === '' ? { name: chosen } : { id: naming, name: chosen });
    setSaving(false);
    if (!outcome.ok) {
      if (outcome.code !== 'busy') setError(outcome.code);
      return;
    }
    const known = new Set(players.map((p) => p.id));
    setFocused(naming || (outcome.value.profiles.find((p) => !known.has(p.id))?.id ?? library.profile));
    setNaming(null);
  };
  /** The arrows go from one to the next, as around the fire. */
  const onArrow = (e: KeyboardEvent) => {
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (step === 0) return;
    const all = [...(row.current?.querySelectorAll<HTMLElement>('[data-player]') ?? [])];
    const at = all.findIndex((el) => el === document.activeElement);
    if (at < 0) return;
    e.preventDefault();
    all[(at + step + all.length) % all.length]?.focus();
  };

  return (
    <main
      className={`who who--${crowd}`}
      data-testid="who"
      aria-labelledby="who-title"
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || opening || saving) return;
        if (naming !== null) leaveForm();
        else onBack();
      }}
    >
      <div className="who__head">
        {naming === null ? (
          <>
            <h2 id="who-title">{t('desktop.profiles.who')}</h2>
            <p className="who__body" role="status">
              {opening ? t('desktop.profiles.opening', { name: profileName(opening, t) }) : t('desktop.profiles.who_body')}
            </p>
          </>
        ) : (
          <form
            className="who__form"
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
          >
            <h2 id="who-title">
              <label htmlFor="who-name">{t('desktop.profiles.name_title')}</label>
            </h2>
            <input
              id="who-name"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={64}
              autoComplete="off"
              autoFocus
            />
            <div className="who__actions">
              <button type="submit" className="button button--primary" disabled={name.trim() === ''} aria-disabled={saving || undefined}>
                {t(naming === '' ? 'desktop.playthroughs.create' : 'desktop.devices.save')}
              </button>
              <button type="button" className="button button--secondary" onClick={leaveForm} aria-disabled={saving || undefined}>
                {t('desktop.action.cancel')}
              </button>
            </div>
          </form>
        )}
        {error !== null ? (
          <p className="who__error" role="alert" data-testid="who-error">
            {t(libraryErrorKey(error))}
          </p>
        ) : null}
      </div>
      <ul
        className="who__camp"
        ref={row}
        onKeyDown={onArrow}
        style={{
          gridTemplateColumns: `repeat(${left}, minmax(0, ${1 / left}fr)) var(--fire) repeat(${shown.length - left}, minmax(0, ${1 / (shown.length - left)}fr))`,
          maxWidth: `calc(${2 * left} * var(--place) + var(--fire))`,
        }}
      >
        {shown.map((player, i) => (
          <li key={player?.id ?? 'new'} style={i === left ? { gridColumnStart: left + 2 } : undefined}>
            <button
              type="button"
              className="who__player"
              data-testid="player"
              data-player={player?.id ?? 'new'}
              aria-current={player?.id === library.profile || undefined}
              aria-busy={(player !== null && opening?.id === player.id) || undefined}
              aria-disabled={opening !== null || undefined}
              title={player?.name}
              onClick={() => (player ? void play(player) : edit(''))}
            >
              <Traveller player={player} />
              <span className="who__name">
                <span>{player ? profileName(player, t) : t('desktop.profiles.add')}</span>
              </span>
            </button>
            {player?.id === mainId && !player.name && naming === null ? (
              <button type="button" className="link-button who__rename" onClick={() => edit(mainId)}>
                {t('desktop.profiles.name_it')}
              </button>
            ) : null}
          </li>
        ))}
      </ul>
    </main>
  );
}
