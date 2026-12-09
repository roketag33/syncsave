// The local API does not answer (E04-REQ-05): syncing is stopped, and the
// player can restart it.
import type { Translate } from '../i18n';
import type { RestartState } from '../hooks/useDaemon';

export function DaemonStopped({ t, restart, onRestart }: { t: Translate; restart: RestartState; onRestart: () => void }) {
  return (
    <section className="stopped" aria-labelledby="stopped-title" data-testid="daemon-stopped">
      <h2 id="stopped-title">{t('desktop.stopped.title')}</h2>
      <p>{t('desktop.stopped.body')}</p>
      <button type="button" className="button button--primary" onClick={onRestart} disabled={restart === 'restarting'}>
        {t('desktop.action.restart_daemon')}
      </button>
      <p className="stopped__state" role="status" aria-live="polite">
        {restart === 'restarting' ? t('desktop.stopped.restarting') : restart === 'failed' ? t('desktop.stopped.failed') : ''}
      </p>
    </section>
  );
}
