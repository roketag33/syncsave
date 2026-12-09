// The list of games (ECR-16): one row per game, its emulators, its status
// pill and its last activity (E04-REQ-09, E04-REQ-10); the waiting message
// before the first save (E04-REQ-15).
import type { Translate } from '../i18n';
import { formatActivity, pills, type GameRow } from '../model/games';
import { StatusPill } from './StatusPill';

export function GameList({
  rows,
  loading,
  t,
  activity,
  now,
}: {
  rows: readonly GameRow[];
  loading: boolean;
  t: Translate;
  activity: ReadonlyMap<string, number>;
  now: number;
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
      <p className="games__message" data-testid="games-empty">
        {t('desktop.games.empty')}
      </p>
    );
  }
  return (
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
          const pill = pills[row.state];
          return (
            <tr key={row.id} data-testid="game-row" data-state={row.state}>
              <th scope="row" className="games__name">
                {row.name}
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
  );
}
