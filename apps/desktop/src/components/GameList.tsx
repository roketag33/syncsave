// The list of games (ECR-16): one row per game, its emulators, its status
// pill and its last activity (E04-REQ-09, E04-REQ-10); the waiting message
// before the first save (E04-REQ-15). The name of a game opens its detail
// and history (ECR-17); the row of Bindings without a key has none.
import type { ReactNode } from 'react';
import type { Translate } from '../i18n';
import { formatActivity, pillOf, type GameRow } from '../model/games';
import { StatusPill } from './StatusPill';

export function GameList({
  rows,
  loading,
  t,
  activity,
  now,
  onOpen,
  openName = () => undefined,
  missing = null,
}: {
  rows: readonly GameRow[];
  loading: boolean;
  t: Translate;
  activity: ReadonlyMap<string, number>;
  now: number;
  onOpen: (rowId: string) => void;
  /** The name of the current playthrough of a game that has several. */
  openName?: (row: GameRow) => string | undefined;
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
  if (rows.length === 0) {
    return (
      <>
        <p className="games__message" data-testid="games-empty">
          {t('desktop.games.empty')}
        </p>
        {missing}
      </>
    );
  }
  return (
    <>
      <table className="games">
        <thead>
          <tr>
            <th scope="col">{t('desktop.games.col_game')}</th>
            <th scope="col">{t('desktop.games.col_emulators')}</th>
            <th scope="col">{t('desktop.games.col_state')}</th>
            <th scope="col">{t('desktop.games.col_activity')}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => {
            const pill = pillOf(row);
            return (
              <tr key={row.id} data-testid="game-row" data-state={row.state}>
                <th scope="row" className="games__name">
                  {row.keyless ? (
                    row.name
                  ) : (
                    <button type="button" className="link-button" onClick={() => onOpen(row.id)}>
                      {row.name}
                    </button>
                  )}
                  {openName(row) ? <span className="games__secondary">{openName(row)}</span> : null}
                  {row.notLaunched ? <span className="games__secondary">{t('desktop.games.not_launched_body')}</span> : null}
                  {row.removed ? <span className="games__secondary">{t('desktop.games.removed_body')}</span> : null}
                  {row.emulatorRunning ? (
                    <span className="games__secondary">{t('desktop.games.emulator_running', { emulator: row.emulatorRunning })}</span>
                  ) : null}
                </th>
                <td className="games__emulators">{row.emulators.join(', ')}</td>
                <td>
                  <StatusPill icon={pill.icon} tone={pill.tone} label={t(pill.labelKey)} />
                </td>
                <td className="games__activity">{formatActivity(activity.get(row.id), now, t)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {missing}
    </>
  );
}
