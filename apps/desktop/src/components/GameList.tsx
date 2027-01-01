// The games of the player (ECR-16): one row per game (E04-REQ-09), how many
// saves it has, the one the game opens with its date and its device, and its
// state when something is not up to date (E04-REQ-10). A row opens the saves of
// its game (ECR-17); the row of Bindings without a key opens nothing.
import type { ReactNode } from 'react';
import type { LibraryGame } from '../api/client';
import type { Translate } from '../i18n';
import { pillOf, type GameRow } from '../model/games';
import { currentSave, playthroughName, savedText } from '../model/library';
import { PillGlyph, StatusPill } from './StatusPill';

export function GameList({
  rows,
  loading,
  t,
  lang,
  platform,
  title,
  onOpen,
  gameOf,
  missing = null,
}: {
  rows: readonly GameRow[];
  loading: boolean;
  t: Translate;
  lang: string;
  platform?: string;
  /** Whose games they are; absent while nobody knows. */
  title?: string;
  onOpen: (rowId: string) => void;
  /** The saves of a game; undefined while the library is not known. */
  gameOf: (row: GameRow) => LibraryGame | undefined;
  /** What to do when a game is not there, under the list. */
  missing?: ReactNode;
}) {
  if (loading) {
    return (
      <p className="games__message" role="status">
        {t('desktop.games.loading')}
      </p>
    );
  }
  const heading = title ? <h2 className="games__title">{title}</h2> : null;
  if (rows.length === 0) {
    return (
      <>
        {heading}
        <p className="games__message" data-testid="games-empty">
          {t('desktop.games.empty')}
        </p>
        {missing}
      </>
    );
  }
  return (
    <>
      {heading}
      <ul className="slots">
        {rows.map((row) => {
          const pill = pillOf(row);
          const game = gameOf(row);
          const save = currentSave(game);
          const notes = [
            row.notLaunched ? t('desktop.games.not_launched_body') : null,
            row.removed ? t('desktop.games.removed_body') : null,
            row.emulatorRunning ? t('desktop.games.emulator_running', { emulator: row.emulatorRunning }) : null,
          ].filter((note) => note !== null);
          const body = (
            <>
              <span className="slot__name" id={`game-${row.id}`}>
                {row.name}
              </span>
              <span className="slot__details" id={`game-${row.id}-details`}>
                <span className="slot__side">
                  {game ? <span className="slot__meta">{t('desktop.games.saves', { n: game.playthroughs.length })}</span> : null}
                  {row.state === 'up_to_date' ? null : <StatusPill icon={pill.icon} tone={pill.tone} label={t(pill.labelKey)} />}
                  {notes.map((note) => (
                    <span key={note} className="slot__note">
                      {note}
                    </span>
                  ))}
                </span>
                {save ? (
                  <span className="slot__current" data-testid="current-save">
                    <span className="gem" aria-hidden="true" />
                    <span>
                      <span className="slot__save">{playthroughName(save, t)}</span>
                      <span className="slot__meta">{savedText(save, t, lang, platform)}</span>
                    </span>
                  </span>
                ) : null}
              </span>
            </>
          );
          return (
            <li key={row.id} data-testid="game-row" data-state={row.state}>
              {row.keyless ? (
                <div className="slot slot--game">{body}</div>
              ) : (
                <button
                  type="button"
                  className="slot slot--game slot--open"
                  aria-labelledby={`game-${row.id}`}
                  aria-describedby={`game-${row.id}-details`}
                  onClick={() => onOpen(row.id)}
                >
                  {body}
                  <span className="slot__chevron">
                    <PillGlyph icon="chevron" />
                  </span>
                </button>
              )}
            </li>
          );
        })}
      </ul>
      {missing}
    </>
  );
}
