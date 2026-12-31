// Global status line and "Sync now" (ECR-16), plus the offline hint
// (E04-REQ-16): no modal, every game stays listed.
import type { ReactNode } from 'react';
import type { Translate } from '../i18n';
import type { GlobalState } from '../model/global';
import type { PillIcon, PillTone } from '../model/games';
import { StatusPill } from './StatusPill';

const globalPill: Record<GlobalState['icon'], { icon: PillIcon; tone: PillTone }> = {
  ok: { icon: 'check', tone: 'ok' },
  syncing: { icon: 'arrow-up', tone: 'sync' },
  attention: { icon: 'pages', tone: 'attention' },
  error: { icon: 'triangle', tone: 'error' },
  offline: { icon: 'cloud-off', tone: 'neutral' },
};

export function Header({
  global,
  t,
  onSyncNow,
  syncDisabled,
  onQuit,
  profile = null,
}: {
  global: GlobalState;
  t: Translate;
  onSyncNow: () => void;
  syncDisabled: boolean;
  /** Set when there may be no tray menu to quit from (E04-REQ-08). */
  onQuit?: () => void;
  /** Who is playing, once the account has two profiles. */
  profile?: ReactNode;
}) {
  const pill = global.animated
    ? { icon: 'spinner' as const, tone: 'sync' as const }
    : global.loading
      ? { icon: 'clock' as const, tone: 'neutral' as const }
      : globalPill[global.icon];
  const lost = global.offline || global.icon === 'error' || global.icon === 'offline';
  return (
    <header className="header">
      {/* A picture of the state the text says: at the camp, or lost. */}
      <div className={lost ? 'header__scene header__scene--lost' : 'header__scene'} aria-hidden="true" />
      <div className="header__status" role="status" aria-live="polite" data-testid="global-status">
        <StatusPill icon={pill.icon} tone={pill.tone} label={t(global.textKey, global.textArgs)} animated={global.animated} />
        {global.offline && global.textKey !== 'desktop.status.offline' ? (
          <StatusPill icon="cloud-off" tone="neutral" label={t('desktop.status.offline')} />
        ) : null}
      </div>
      {/* aria-disabled, not disabled: the button keeps the keyboard focus while a sync runs (E04-REQ-20). */}
      <button
        type="button"
        className="button button--primary"
        onClick={() => {
          if (!syncDisabled) onSyncNow();
        }}
        aria-disabled={syncDisabled || undefined}
      >
        {t('desktop.action.sync_now')}
      </button>
      {onQuit ? (
        <button type="button" className="button button--secondary" onClick={onQuit}>
          {t('desktop.action.quit')}
        </button>
      ) : null}
      {profile}
      {global.offline ? <p className="header__hint">{t('desktop.offline.hint')}</p> : null}
    </header>
  );
}
