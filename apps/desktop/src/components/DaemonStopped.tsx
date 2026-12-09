// The local API does not answer (E04-REQ-05): syncing is stopped, and the
// player can restart it.
import { useEffect, useRef } from 'react';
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
  // This screen replaces the window: the keyboard focus moves to its title (E04-REQ-20).
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);
  const restarting = restart === 'restarting';
  return (
    <section className="stopped" aria-labelledby="stopped-title" data-testid="daemon-stopped">
      <h2 id="stopped-title" tabIndex={-1} ref={title}>
        {t('desktop.stopped.title')}
      </h2>
      <p>{t('desktop.stopped.body')}</p>
      {/* aria-disabled, not disabled: the button keeps the focus while the Daemon restarts. */}
      <button
        type="button"
        className="button button--primary"
        onClick={() => {
          if (!restarting) onRestart();
        }}
        aria-disabled={restarting || undefined}
      >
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
