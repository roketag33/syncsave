// The banner of a new version: one line and one button, then how far it is.
import type { AppUpdate } from '../hooks/useAppUpdate';
import type { Translate } from '../i18n';
import { updateCauseKey } from '../model/problems';
import { PillGlyph } from './StatusPill';

function message(update: Exclude<AppUpdate, { kind: 'none' }>, t: Translate): string {
  switch (update.kind) {
    case 'available':
      return t('desktop.update.available');
    case 'preparing':
      return t('desktop.update.preparing');
    case 'downloading':
      return t('desktop.update.downloading');
    case 'installing':
      return t('desktop.update.installing');
    case 'waiting':
      return t('desktop.update.waiting');
    case 'failed':
      return t(updateCauseKey(update.code));
  }
}

export function UpdateBanner({ update, t, onApply }: { update: AppUpdate; t: Translate; onApply: () => void }) {
  if (update.kind === 'none') return null;
  return (
    <div className="banners">
      <div className="banner banner--update" data-testid="banner-update" data-state={update.kind}>
        <PillGlyph icon="arrow-down" />
        <span role="status">{message(update, t)}</span>
        {update.kind === 'downloading' ? (
          <progress className="banner__progress" value={update.received} max={update.size} aria-label={t('desktop.update.downloading')} />
        ) : null}
        {update.kind === 'available' || update.kind === 'failed' ? (
          <button type="button" className="button button--primary" onClick={onApply}>
            {t('desktop.update.apply')}
          </button>
        ) : null}
      </div>
    </div>
  );
}
