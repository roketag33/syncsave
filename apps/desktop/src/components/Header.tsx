// Who plays, or the way back from a game, the tabs, then the global status line
// and "Sync now" (ECR-16), plus the offline hint (E04-REQ-16): no modal, every game stays
// listed.
import type { ReactNode } from 'react';
import type { Translate } from '../i18n';
import type { GlobalState } from '../model/global';
import type { PillIcon, PillTone } from '../model/games';
import { PillGlyph, StatusPill } from './StatusPill';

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
  lead,
  tabs = null,
}: {
  global: GlobalState;
  t: Translate;
  /** Absent on the screens of one game. */
  onSyncNow?: () => void;
  syncDisabled: boolean;
  /** Set when there may be no tray menu to quit from (E04-REQ-08). */
  onQuit?: () => void;
  /** The top left: who plays, or the way back. */
  lead: ReactNode;
  tabs?: ReactNode;
}) {
  const pill = global.animated
    ? { icon: 'spinner' as const, tone: 'sync' as const }
    : global.loading
      ? { icon: 'clock' as const, tone: 'neutral' as const }
      : globalPill[global.icon];
  return (
    <header className="header">
      {lead ? <div className="header__lead">{lead}</div> : null}
      {tabs}
      <div className="header__status" role="status" aria-live="polite" data-testid="global-status">
        <StatusPill icon={pill.icon} tone={pill.tone} label={t(global.textKey, global.textArgs)} animated={global.animated} />
        {global.offline && global.textKey !== 'desktop.status.offline' ? (
          <StatusPill icon="cloud-off" tone="neutral" label={t('desktop.status.offline')} />
        ) : null}
      </div>
      {/* aria-disabled, not disabled: the button keeps the keyboard focus while a sync runs (E04-REQ-20). */}
      {onSyncNow ? (
        <button
          type="button"
          className="button button--secondary header__sync"
          title={t('desktop.action.sync_now')}
          onClick={() => {
            if (!syncDisabled) onSyncNow();
          }}
          aria-disabled={syncDisabled || undefined}
        >
          <PillGlyph icon="spinner" />
          <span>{t('desktop.action.sync_now')}</span>
        </button>
      ) : null}
      {onQuit ? (
        <button type="button" className="button button--secondary" onClick={onQuit}>
          {t('desktop.action.quit')}
        </button>
      ) : null}
      {global.offline ? <p className="header__hint">{t('desktop.offline.hint')}</p> : null}
    </header>
  );
}
