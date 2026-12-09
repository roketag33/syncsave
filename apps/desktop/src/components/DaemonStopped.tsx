// The local API does not answer (E04-REQ-05): syncing is stopped, and the
// player can restart it.
import type { Translate } from '../i18n';
import type { RestartState } from '../hooks/useDaemon';

export function DaemonStopped({
  t,
  restart,
  onRestart,
  onQuit,
}: {
  t: Translate;
  restart: RestartState;
  onRestart: () => void;
  /** Set when there may be no tray menu to quit from (E04-REQ-08). */
  onQuit?: () => void;
}) {
  return (
    <section className="stopped" aria-labelledby="stopped-title" data-testid="daemon-stopped">
      <h2 id="stopped-title">{t('desktop.stopped.title')}</h2>
      <p>{t('desktop.stopped.body')}</p>
      <button type="button" className="button button--primary" onClick={onRestart} disabled={restart === 'restarting'}>
        {t('desktop.action.restart_daemon')}
      </button>
      {onQuit ? (
        <button type="button" className="button button--secondary" onClick={onQuit}>
          {t('desktop.action.quit')}
        </button>
      ) : null}
      <p className="stopped__state" role="status" aria-live="polite">
        {restart === 'restarting' ? t('desktop.stopped.restarting') : restart === 'failed' ? t('desktop.stopped.failed') : ''}
      </p>
    </section>
  );
}
